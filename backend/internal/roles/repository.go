package roles

import (
	"context"
	"errors"
	"fmt"

	sq "github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/permissions"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/apperr"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/audit"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/database"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/database/db"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/pagination"
)

// Repository es el puerto de persistencia del módulo roles.
type Repository interface {
	List(ctx context.Context, f Filter, p pagination.Params) ([]Role, int64, error)
	ListActive(ctx context.Context) ([]Role, error)
	// Get incluye roles eliminados; el servicio decide qué hacer con ellos.
	Get(ctx context.Context, id int64) (Role, error)
	GetForUpdate(ctx context.Context, id int64) (Role, error)
	FindByName(ctx context.Context, name string) (id int64, deleted bool, err error)
	Create(ctx context.Context, r Role, actorID int64) (int64, error)
	Update(ctx context.Context, r Role, actorID int64) error
	ReplacePermissions(ctx context.Context, roleID int64, permissionIDs []int64) error
	SoftDelete(ctx context.Context, id, actorID int64) error
	Restore(ctx context.Context, id, actorID int64) error
	CountUsers(ctx context.Context, roleID int64) (int64, error)
	UserCounts(ctx context.Context, roleIDs []int64) (map[int64]int64, error)
	PermissionsOf(ctx context.Context, roleIDs []int64) (map[int64][]permissions.Permission, error)
	PermissionNames(ctx context.Context, ids []int64) (map[int64]string, error)
	// Audit registra una acción en la auditoría (audit_logs).
	Audit(ctx context.Context, e audit.Entry) error
	WithTx(ctx context.Context, fn func(tx Repository) error) error
}

// Filter son los filtros opcionales de la lista.
type Filter struct {
	Search  string
	Status  *bool // nil = todos
	Deleted bool  // true = papelera
	// Order es el sentido por id: "asc" o "desc". Vacío = por defecto (id
	// ascendente; en la papelera, lo último eliminado primero).
	Order string
}

type PostgresRepository struct {
	pool *pgxpool.Pool // nil dentro de una transacción
	db   db.DBTX       // pool o transacción, para las consultas de squirrel
	q    *db.Queries
}

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool, db: pool, q: db.New(pool)}
}

func (r *PostgresRepository) WithTx(ctx context.Context, fn func(tx Repository) error) error {
	if r.pool == nil {
		return fn(r)
	}
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		return fn(&PostgresRepository{db: tx, q: r.q.WithTx(tx)})
	})
}

var psql = sq.StatementBuilder.PlaceholderFormat(sq.Dollar)

const roleColumns = "id, name, description, is_system, status, created_at, created_by, updated_at, updated_by, deleted_at, deleted_by"

func (r *PostgresRepository) List(ctx context.Context, f Filter, p pagination.Params) ([]Role, int64, error) {
	where := sq.And{}
	if f.Deleted {
		where = append(where, sq.Expr("deleted_at IS NOT NULL"))
	} else {
		where = append(where, sq.Expr("deleted_at IS NULL"))
	}
	if f.Status != nil {
		where = append(where, sq.Eq{"status": *f.Status})
	}
	for _, term := range database.SearchTerms(f.Search) {
		where = append(where, sq.Expr(`search_normalize(name || ' ' || coalesce(description, '')) LIKE ?`, term))
	}

	countSQL, countArgs, err := psql.Select("count(*)").From("roles").Where(where).ToSql()
	if err != nil {
		return nil, 0, err
	}
	var total int64
	if err := r.db.QueryRow(ctx, countSQL, countArgs...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("contando roles: %w", err)
	}

	// Por id ascendente (el primero arriba), igual que la tabla de usuarios;
	// el panel puede invertirlo. Sin sentido pedido, la papelera muestra
	// primero lo último eliminado. Order solo puede ser "asc" o "desc" (lo
	// valida el handler): nunca llega texto libre al SQL.
	order := "id"
	switch {
	case f.Order == "desc":
		order = "id DESC"
	case f.Order == "asc":
		order = "id"
	case f.Deleted:
		order = "deleted_at DESC, id"
	}
	listSQL, args, err := psql.Select(roleColumns).From("roles").Where(where).OrderBy(order).
		Limit(uint64(p.Limit())).Offset(uint64(p.Offset())).ToSql()
	if err != nil {
		return nil, 0, err
	}
	rows, err := r.db.Query(ctx, listSQL, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("listando roles: %w", err)
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Role, error) {
		var m db.Role
		err := row.Scan(&m.ID, &m.Name, &m.Description, &m.IsSystem, &m.Status, &m.CreatedAt, &m.CreatedBy,
			&m.UpdatedAt, &m.UpdatedBy, &m.DeletedAt, &m.DeletedBy)
		return fromModel(m), err
	})
	if err != nil {
		return nil, 0, fmt.Errorf("leyendo roles: %w", err)
	}
	return items, total, nil
}

func (r *PostgresRepository) ListActive(ctx context.Context) ([]Role, error) {
	rows, err := r.q.ListActiveRoles(ctx)
	if err != nil {
		return nil, fmt.Errorf("listando roles activos: %w", err)
	}
	out := make([]Role, len(rows))
	for i, m := range rows {
		out[i] = fromModel(m)
	}
	return out, nil
}

func (r *PostgresRepository) Get(ctx context.Context, id int64) (Role, error) {
	m, err := r.q.GetRole(ctx, id)
	return r.withPermissionIDs(ctx, m, err)
}

func (r *PostgresRepository) GetForUpdate(ctx context.Context, id int64) (Role, error) {
	m, err := r.q.GetRoleForUpdate(ctx, id)
	return r.withPermissionIDs(ctx, db.Role(m), err)
}

func (r *PostgresRepository) withPermissionIDs(ctx context.Context, m db.Role, err error) (Role, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return Role{}, errRoleNotFound
	}
	if err != nil {
		return Role{}, fmt.Errorf("obteniendo rol: %w", err)
	}
	role := fromModel(m)
	perms, err := r.PermissionsOf(ctx, []int64{role.ID})
	if err != nil {
		return Role{}, err
	}
	for _, p := range perms[role.ID] {
		role.PermissionIDs = append(role.PermissionIDs, p.ID)
	}
	return role, nil
}

func (r *PostgresRepository) FindByName(ctx context.Context, name string) (int64, bool, error) {
	row, err := r.q.FindRoleIDByName(ctx, name)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, errRoleNotFound
	}
	if err != nil {
		return 0, false, fmt.Errorf("buscando rol por nombre: %w", err)
	}
	return row.ID, row.Deleted, nil
}

func (r *PostgresRepository) Create(ctx context.Context, role Role, actorID int64) (int64, error) {
	id, err := r.q.InsertRole(ctx, db.InsertRoleParams{
		Name: role.Name, Description: role.Description, Status: role.Active, ActorID: &actorID,
	})
	return id, mapWriteErr(err)
}

func (r *PostgresRepository) Update(ctx context.Context, role Role, actorID int64) error {
	return mapWriteErr(r.q.UpdateRole(ctx, db.UpdateRoleParams{
		ID: role.ID, Name: role.Name, Description: role.Description, Status: role.Active, UpdatedBy: &actorID,
	}))
}

// ReplacePermissions borra y vuelve a insertar: es lo más simple y, dentro de
// la transacción, nadie ve el rol sin permisos a mitad de camino.
func (r *PostgresRepository) ReplacePermissions(ctx context.Context, roleID int64, ids []int64) error {
	if err := r.q.DeleteRolePermissions(ctx, roleID); err != nil {
		return fmt.Errorf("quitando permisos del rol: %w", err)
	}
	if len(ids) == 0 {
		return nil
	}
	if err := r.q.InsertRolePermissions(ctx, db.InsertRolePermissionsParams{RoleID: roleID, PermissionIds: ids}); err != nil {
		return fmt.Errorf("asignando permisos al rol: %w", err)
	}
	return nil
}

func (r *PostgresRepository) SoftDelete(ctx context.Context, id, actorID int64) error {
	return mapWriteErr(r.q.SoftDeleteRole(ctx, db.SoftDeleteRoleParams{ID: id, ActorID: &actorID}))
}

func (r *PostgresRepository) Restore(ctx context.Context, id, actorID int64) error {
	return mapWriteErr(r.q.RestoreRole(ctx, db.RestoreRoleParams{ID: id, ActorID: &actorID}))
}

func (r *PostgresRepository) CountUsers(ctx context.Context, roleID int64) (int64, error) {
	n, err := r.q.CountUsersWithRole(ctx, roleID)
	if err != nil {
		return 0, fmt.Errorf("contando usuarios del rol: %w", err)
	}
	return n, nil
}

// UserCounts y PermissionsOf cargan los datos de TODA la página en una sola
// consulta cada una, en vez de una consulta por rol (el problema "N+1").
func (r *PostgresRepository) UserCounts(ctx context.Context, roleIDs []int64) (map[int64]int64, error) {
	out := make(map[int64]int64, len(roleIDs))
	if len(roleIDs) == 0 {
		return out, nil
	}
	rows, err := r.q.CountUsersByRoles(ctx, roleIDs)
	if err != nil {
		return nil, fmt.Errorf("contando usuarios por rol: %w", err)
	}
	for _, row := range rows {
		out[row.RoleID] = row.Users
	}
	return out, nil
}

func (r *PostgresRepository) PermissionsOf(ctx context.Context, roleIDs []int64) (map[int64][]permissions.Permission, error) {
	out := make(map[int64][]permissions.Permission, len(roleIDs))
	if len(roleIDs) == 0 {
		return out, nil
	}
	rows, err := r.q.ListPermissionsByRoles(ctx, roleIDs)
	if err != nil {
		return nil, fmt.Errorf("listando permisos por rol: %w", err)
	}
	for _, row := range rows {
		out[row.RoleID] = append(out[row.RoleID], permissions.Permission{
			ID: row.ID, Name: row.Name, Description: row.Description, CreatedAt: row.CreatedAt,
		})
	}
	return out, nil
}

func (r *PostgresRepository) PermissionNames(ctx context.Context, ids []int64) (map[int64]string, error) {
	out := make(map[int64]string, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := r.q.ListPermissionNamesByIDs(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("validando permisos: %w", err)
	}
	for _, row := range rows {
		out[row.ID] = row.Name
	}
	return out, nil
}

func fromModel(m db.Role) Role {
	return Role{
		ID: m.ID, Name: m.Name, Description: m.Description, IsSystem: m.IsSystem, Active: m.Status,
		CreatedAt: m.CreatedAt, CreatedBy: m.CreatedBy, UpdatedAt: m.UpdatedAt, UpdatedBy: m.UpdatedBy,
		DeletedAt: m.DeletedAt, DeletedBy: m.DeletedBy,
	}
}

var errRoleNotFound = apperr.NotFound("Rol no encontrado")

// mapWriteErr convierte la violación del índice único de nombre (dos
// creaciones simultáneas con el mismo nombre) en un 409 entendible.
func mapWriteErr(err error) error {
	var pgErr *pgconn.PgError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &pgErr) && pgErr.Code == "23505":
		return apperr.Conflict("Ya existe un rol con ese nombre").WithCode("ROLE_NAME_TAKEN")
	default:
		return fmt.Errorf("guardando rol: %w", err)
	}
}

// Audit registra una acción en la auditoría. Dentro de WithTx usa la misma
// transacción que el cambio.
func (r *PostgresRepository) Audit(ctx context.Context, e audit.Entry) error {
	return audit.Record(ctx, r.q, e)
}
