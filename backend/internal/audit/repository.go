// Package audit expone la CONSULTA de la auditoría (GET /audit). La escritura
// vive en platform/audit, porque la usan todos los módulos dentro de sus
// propias transacciones.
//
// Es de solo lectura y sin reglas de negocio: no tiene service.go (como el
// módulo permissions).
package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/database"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/pagination"
)

// Log es una fila de audit_logs, con el nombre ACTUAL del actor si sigue
// existiendo (el correo que se guardó es el de ese momento).
type Log struct {
	ID         int64
	OccurredAt time.Time
	ActorID    *int64
	ActorEmail *string
	ActorName  *string
	ActiveRole *string
	Action     string
	Entity     string
	EntityID   *int64
	Changes    json.RawMessage
	IPAddress  *string
	UserAgent  *string
}

// Filter son los filtros opcionales de la lista.
type Filter struct {
	ActorID  *int64
	Entity   string
	EntityID *int64
	Action   string     // exacta (user.update) o un prefijo terminado en punto (user.)
	From, To *time.Time // [From, To)
	Search   string     // correo o nombre del actor
	Asc      bool       // por defecto, lo más reciente primero
}

type Repository interface {
	List(ctx context.Context, f Filter, p pagination.Params) ([]Log, int64, error)
}

type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

var psql = sq.StatementBuilder.PlaceholderFormat(sq.Dollar)

func (r *PostgresRepository) List(ctx context.Context, f Filter, p pagination.Params) ([]Log, int64, error) {
	where := sq.And{}
	if f.ActorID != nil {
		where = append(where, sq.Eq{"a.actor_id": *f.ActorID})
	}
	if f.Entity != "" {
		where = append(where, sq.Eq{"a.entity": f.Entity})
	}
	if f.EntityID != nil {
		where = append(where, sq.Eq{"a.entity_id": *f.EntityID})
	}
	if f.Action != "" {
		if f.Action[len(f.Action)-1] == '.' {
			// Prefijo: "user." trae todas las acciones sobre usuarios. El
			// valor ya se validó (solo letras, puntos y guiones bajos), así
			// que no trae comodines de LIKE.
			where = append(where, sq.Like{"a.action": f.Action + "%"})
		} else {
			where = append(where, sq.Eq{"a.action": f.Action})
		}
	}
	if f.From != nil {
		where = append(where, sq.GtOrEq{"a.occurred_at": *f.From})
	}
	if f.To != nil {
		where = append(where, sq.Lt{"a.occurred_at": *f.To})
	}
	for _, term := range database.SearchTerms(f.Search) {
		where = append(where, sq.Expr(
			`search_normalize(coalesce(a.actor_email, '') || ' ' || coalesce(u.first_name || ' ' || u.last_name, '')) LIKE ?`, term))
	}

	from := "audit_logs a LEFT JOIN users u ON u.id = a.actor_id"
	countSQL, countArgs, err := psql.Select("count(*)").From(from).Where(where).ToSql()
	if err != nil {
		return nil, 0, err
	}
	var total int64
	if err := r.pool.QueryRow(ctx, countSQL, countArgs...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("contando auditoría: %w", err)
	}

	order := []string{"a.occurred_at DESC", "a.id DESC"}
	if f.Asc {
		order = []string{"a.occurred_at", "a.id"}
	}
	listSQL, args, err := psql.Select(
		"a.id, a.occurred_at, a.actor_id, a.actor_email, u.first_name || ' ' || u.last_name, a.active_role, " +
			"a.action, a.entity, a.entity_id, a.changes, a.ip_address, a.user_agent").
		From(from).Where(where).OrderBy(order...).
		Limit(uint64(p.Limit())).Offset(uint64(p.Offset())).ToSql()
	if err != nil {
		return nil, 0, err
	}
	rows, err := r.pool.Query(ctx, listSQL, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("listando auditoría: %w", err)
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Log, error) {
		var l Log
		var changes []byte
		err := row.Scan(&l.ID, &l.OccurredAt, &l.ActorID, &l.ActorEmail, &l.ActorName, &l.ActiveRole,
			&l.Action, &l.Entity, &l.EntityID, &changes, &l.IPAddress, &l.UserAgent)
		if len(changes) > 0 {
			l.Changes = changes
		}
		return l, err
	})
	if err != nil {
		return nil, 0, fmt.Errorf("leyendo auditoría: %w", err)
	}
	return items, total, nil
}
