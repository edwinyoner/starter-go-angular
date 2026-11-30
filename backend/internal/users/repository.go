package users

import (
	"context"
	"errors"
	"fmt"
	"strings"

	sq "github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/apperr"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/audit"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/database"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/database/db"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/pagination"
)

// Repository es el puerto de persistencia del módulo users.
type Repository interface {
	List(ctx context.Context, f Filter, p pagination.Params) ([]User, int64, error)
	// Get incluye eliminados; el servicio decide qué hacer con ellos.
	Get(ctx context.Context, id int64) (User, error)
	GetForUpdate(ctx context.Context, id int64) (User, error)
	FindByEmail(ctx context.Context, email string) (id int64, deleted bool, err error)
	// RolesByNames devuelve los roles vigentes con esos nombres, bloqueados en
	// modo compartido hasta el fin de la transacción.
	RolesByNames(ctx context.Context, names []string) ([]RoleRef, error)
	Create(ctx context.Context, u User, actorID int64) (int64, error)
	Update(ctx context.Context, u User, actorID int64) error
	UpdatePassword(ctx context.Context, id int64, hash string, actorID int64) error
	UpdatePicture(ctx context.Context, id int64, key *string, actorID int64) error
	ReplaceRoles(ctx context.Context, userID int64, roleIDs []int64) error
	SoftDelete(ctx context.Context, id, actorID int64) error
	Restore(ctx context.Context, id, actorID int64) error
	// Audit registra una acción en la auditoría (audit_logs).
	Audit(ctx context.Context, e audit.Entry) error
	WithTx(ctx context.Context, fn func(tx Repository) error) error
}

// Filter son los filtros opcionales de la lista (los de UserSearchCriteria).
type Filter struct {
	Search        string // nombre, apellido, correo o teléfono
	RoleID        *int64
	Status        *bool
	EmailVerified *bool
	Deleted       bool
	SortBy        string // id | firstName | lastName | email | createdAt
	SortDesc      bool
}

// sortColumns es una lista blanca: el nombre de columna NUNCA viene directo
// del cliente, porque iría pegado en el SQL (inyección SQL).
var sortColumns = map[string]string{
	"id":        "id",
	"firstName": "first_name",
	"lastName":  "last_name",
	"email":     "lower(email)",
	"createdAt": "created_at",
}

// ValidSortBy indica si el campo de orden está permitido.
func ValidSortBy(s string) bool { _, ok := sortColumns[s]; return ok }

type PostgresRepository struct {
	pool *pgxpool.Pool
	db   db.DBTX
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

const userColumns = "id, first_name, last_name, email, password_hash, phone_number, profile_picture, " +
	"status, email_verified, email_changed_at, created_at, updated_at, deleted_at, deleted_by"

func (r *PostgresRepository) List(ctx context.Context, f Filter, p pagination.Params) ([]User, int64, error) {
	where := sq.And{}
	if f.Deleted {
		where = append(where, sq.Expr("deleted_at IS NOT NULL"))
	} else {
		where = append(where, sq.Expr("deleted_at IS NULL"))
	}
	if f.Status != nil {
		where = append(where, sq.Eq{"status": *f.Status})
	}
	if f.EmailVerified != nil {
		where = append(where, sq.Eq{"email_verified": *f.EmailVerified})
	}
	if f.RoleID != nil {
		where = append(where, sq.Expr("EXISTS (SELECT 1 FROM user_roles ur WHERE ur.user_id = users.id AND ur.role_id = ?)", *f.RoleID))
	}
	for _, term := range database.SearchTerms(f.Search) {
		where = append(where, sq.Expr(
			`search_normalize(first_name || ' ' || last_name || ' ' || email || ' ' || coalesce(phone_number, '')) LIKE ?`, term))
	}

	countSQL, countArgs, err := psql.Select("count(*)").From("users").Where(where).ToSql()
	if err != nil {
		return nil, 0, err
	}
	var total int64
	if err := r.db.QueryRow(ctx, countSQL, countArgs...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("contando usuarios: %w", err)
	}

	order := orderBy(f)
	listSQL, args, err := psql.Select(userColumns).From("users").Where(where).OrderBy(order...).
		Limit(uint64(p.Limit())).Offset(uint64(p.Offset())).ToSql()
	if err != nil {
		return nil, 0, err
	}
	rows, err := r.db.Query(ctx, listSQL, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("listando usuarios: %w", err)
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (User, error) {
		var u User
		err := row.Scan(&u.ID, &u.FirstName, &u.LastName, &u.Email, &u.PasswordHash, &u.PhoneNumber, &u.ProfilePicture,
			&u.Active, &u.EmailVerified, &u.EmailChangedAt, &u.CreatedAt, &u.UpdatedAt, &u.DeletedAt, &u.DeletedBy)
		return u, err
	})
	if err != nil {
		return nil, 0, fmt.Errorf("leyendo usuarios: %w", err)
	}
	if err := r.attachRoles(ctx, items); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// orderBy arma el ORDER BY desde la lista blanca. Siempre termina en id para
// que el orden sea estable entre páginas (sin eso, dos filas con el mismo
// apellido podrían aparecer en dos páginas o en ninguna).
func orderBy(f Filter) []string {
	dir := "ASC"
	if f.SortDesc {
		dir = "DESC"
	}
	if f.Deleted && f.SortBy == "" {
		return []string{"deleted_at DESC", "id DESC"}
	}
	col, ok := sortColumns[f.SortBy]
	if !ok {
		col, dir = "id", "DESC"
	}
	if col == "id" {
		return []string{"id " + dir}
	}
	return []string{col + " " + dir, "id " + dir}
}

func (r *PostgresRepository) Get(ctx context.Context, id int64) (User, error) {
	m, err := r.q.GetUser(ctx, id)
	return r.withRoles(ctx, m, err)
}

func (r *PostgresRepository) GetForUpdate(ctx context.Context, id int64) (User, error) {
	m, err := r.q.GetUserForUpdate(ctx, id)
	return r.withRoles(ctx, m, err)
}

func (r *PostgresRepository) withRoles(ctx context.Context, m db.User, err error) (User, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, errUserNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("obteniendo usuario: %w", err)
	}
	items := []User{fromModel(m)}
	if err := r.attachRoles(ctx, items); err != nil {
		return User{}, err
	}
	return items[0], nil
}

// attachRoles carga los roles de todos los usuarios en una sola consulta.
func (r *PostgresRepository) attachRoles(ctx context.Context, items []User) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]int64, len(items))
	index := make(map[int64]int, len(items))
	for i, u := range items {
		ids[i] = u.ID
		index[u.ID] = i
	}
	rows, err := r.q.ListRolesOfUsers(ctx, ids)
	if err != nil {
		return fmt.Errorf("cargando roles de usuarios: %w", err)
	}
	for _, row := range rows {
		i := index[row.UserID]
		items[i].Roles = append(items[i].Roles, RoleRef{ID: row.ID, Name: row.Name, Description: row.Description, Active: row.Status})
	}
	return nil
}

func (r *PostgresRepository) FindByEmail(ctx context.Context, email string) (int64, bool, error) {
	row, err := r.q.FindUserByEmail(ctx, email)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, errUserNotFound
	}
	if err != nil {
		return 0, false, fmt.Errorf("buscando usuario por correo: %w", err)
	}
	return row.ID, row.Deleted, nil
}

func (r *PostgresRepository) RolesByNames(ctx context.Context, names []string) ([]RoleRef, error) {
	lower := make([]string, len(names))
	for i, n := range names {
		lower[i] = strings.ToLower(strings.TrimSpace(n))
	}
	rows, err := r.q.FindRolesByNamesForShare(ctx, lower)
	if err != nil {
		return nil, fmt.Errorf("buscando roles: %w", err)
	}
	out := make([]RoleRef, len(rows))
	for i, row := range rows {
		out[i] = RoleRef{ID: row.ID, Name: row.Name, Active: row.Status}
	}
	return out, nil
}

func (r *PostgresRepository) Create(ctx context.Context, u User, actorID int64) (int64, error) {
	id, err := r.q.InsertUser(ctx, db.InsertUserParams{
		FirstName: u.FirstName, LastName: u.LastName, Email: u.Email, PasswordHash: u.PasswordHash,
		PhoneNumber: u.PhoneNumber, ProfilePicture: u.ProfilePicture, ActorID: &actorID,
	})
	return id, mapWriteErr(err)
}

func (r *PostgresRepository) Update(ctx context.Context, u User, actorID int64) error {
	return mapWriteErr(r.q.UpdateUser(ctx, db.UpdateUserParams{
		ID: u.ID, FirstName: u.FirstName, LastName: u.LastName, Email: u.Email,
		PhoneNumber: u.PhoneNumber, ProfilePicture: u.ProfilePicture,
		Status: u.Active, EmailVerified: u.EmailVerified, EmailChangedAt: u.EmailChangedAt, ActorID: &actorID,
	}))
}

func (r *PostgresRepository) UpdatePassword(ctx context.Context, id int64, hash string, actorID int64) error {
	return mapWriteErr(r.q.UpdateUserPassword(ctx, db.UpdateUserPasswordParams{ID: id, PasswordHash: hash, ActorID: &actorID}))
}

func (r *PostgresRepository) UpdatePicture(ctx context.Context, id int64, key *string, actorID int64) error {
	return mapWriteErr(r.q.UpdateUserPicture(ctx, db.UpdateUserPictureParams{ID: id, Picture: key, ActorID: &actorID}))
}

func (r *PostgresRepository) ReplaceRoles(ctx context.Context, userID int64, roleIDs []int64) error {
	if err := r.q.DeleteUserRoles(ctx, userID); err != nil {
		return fmt.Errorf("quitando roles: %w", err)
	}
	if len(roleIDs) == 0 {
		return nil
	}
	if err := r.q.InsertUserRoles(ctx, db.InsertUserRolesParams{UserID: userID, RoleIds: roleIDs}); err != nil {
		return fmt.Errorf("asignando roles: %w", err)
	}
	return nil
}

func (r *PostgresRepository) SoftDelete(ctx context.Context, id, actorID int64) error {
	return mapWriteErr(r.q.SoftDeleteUser(ctx, db.SoftDeleteUserParams{ID: id, ActorID: &actorID}))
}

func (r *PostgresRepository) Restore(ctx context.Context, id, actorID int64) error {
	return mapWriteErr(r.q.RestoreUser(ctx, db.RestoreUserParams{ID: id, ActorID: &actorID}))
}

func fromModel(m db.User) User {
	return User{
		ID: m.ID, FirstName: m.FirstName, LastName: m.LastName, Email: m.Email, PasswordHash: m.PasswordHash,
		PhoneNumber: m.PhoneNumber, ProfilePicture: m.ProfilePicture, Active: m.Status, EmailVerified: m.EmailVerified,
		EmailChangedAt: m.EmailChangedAt, CreatedAt: m.CreatedAt, UpdatedAt: m.UpdatedAt,
		DeletedAt: m.DeletedAt, DeletedBy: m.DeletedBy,
	}
}

var errUserNotFound = apperr.NotFound("Usuario no encontrado")

// mapWriteErr: la violación del índice único de correo (dos altas simultáneas
// con el mismo correo) se responde como 409 y no como 500.
func mapWriteErr(err error) error {
	var pgErr *pgconn.PgError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &pgErr) && pgErr.Code == "23505":
		return apperr.Conflict("El correo ya está registrado en el sistema").WithCode("EMAIL_TAKEN")
	default:
		return fmt.Errorf("guardando usuario: %w", err)
	}
}

// Audit registra una acción en la auditoría. Dentro de WithTx usa la misma
// transacción que el cambio.
func (r *PostgresRepository) Audit(ctx context.Context, e audit.Entry) error {
	return audit.Record(ctx, r.q, e)
}
