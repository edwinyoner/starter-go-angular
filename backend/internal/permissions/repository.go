package permissions

import (
	"context"
	"errors"
	"fmt"

	sq "github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/apperr"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/database"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/database/db"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/pagination"
)

// Repository es el puerto de persistencia del módulo.
type Repository interface {
	List(ctx context.Context, f Filter, p pagination.Params) ([]Permission, int64, error)
	All(ctx context.Context) ([]Permission, error)
	Get(ctx context.Context, id int64) (Permission, error)
}

// Filter son los filtros opcionales de la lista.
type Filter struct {
	Search string // palabras en nombre o descripción
	Module string // prefijo, p. ej. "users"
}

type PostgresRepository struct {
	pool *pgxpool.Pool
	q    *db.Queries
}

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool, q: db.New(pool)}
}

// psql configura squirrel para PostgreSQL ($1, $2... en vez de ?).
var psql = sq.StatementBuilder.PlaceholderFormat(sq.Dollar)

// List usa squirrel porque los filtros son opcionales: con SQL fijo habría
// que escribir una consulta por cada combinación de filtros.
func (r *PostgresRepository) List(ctx context.Context, f Filter, p pagination.Params) ([]Permission, int64, error) {
	where := sq.And{}
	for _, term := range database.SearchTerms(f.Search) {
		where = append(where, sq.Expr(`search_normalize(name || ' ' || coalesce(description, '')) LIKE ?`, term))
	}
	if f.Module != "" {
		// El módulo se compara exacto contra el prefijo, sin comodines del usuario.
		where = append(where, sq.Expr(`split_part(name, '.', 1) = ?`, f.Module))
	}

	countSQL, countArgs, err := psql.Select("count(*)").From("permissions").Where(where).ToSql()
	if err != nil {
		return nil, 0, err
	}
	var total int64
	if err := r.pool.QueryRow(ctx, countSQL, countArgs...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("contando permisos: %w", err)
	}

	listSQL, args, err := psql.Select("id", "name", "description", "created_at").
		From("permissions").Where(where).OrderBy("name").
		Limit(uint64(p.Limit())).Offset(uint64(p.Offset())).ToSql()
	if err != nil {
		return nil, 0, err
	}
	rows, err := r.pool.Query(ctx, listSQL, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("listando permisos: %w", err)
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Permission, error) {
		var perm Permission
		err := row.Scan(&perm.ID, &perm.Name, &perm.Description, &perm.CreatedAt)
		return perm, err
	})
	if err != nil {
		return nil, 0, fmt.Errorf("leyendo permisos: %w", err)
	}
	return items, total, nil
}

func (r *PostgresRepository) All(ctx context.Context) ([]Permission, error) {
	rows, err := r.q.ListAllPermissions(ctx)
	if err != nil {
		return nil, fmt.Errorf("listando permisos: %w", err)
	}
	out := make([]Permission, len(rows))
	for i, row := range rows {
		out[i] = Permission(row)
	}
	return out, nil
}

func (r *PostgresRepository) Get(ctx context.Context, id int64) (Permission, error) {
	row, err := r.q.GetPermission(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Permission{}, apperr.NotFound("Permiso no encontrado")
	}
	if err != nil {
		return Permission{}, fmt.Errorf("obteniendo permiso: %w", err)
	}
	return Permission(row), nil
}
