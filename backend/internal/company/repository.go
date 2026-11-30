package company

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/audit"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/database/db"
)

// Repository es el puerto de persistencia del módulo.
type Repository interface {
	Get(ctx context.Context) (Company, error)
	// GetForUpdate bloquea la fila hasta el fin de la transacción (para
	// comparar el antes y el después sin que otro cambio se cruce).
	GetForUpdate(ctx context.Context) (Company, error)
	Update(ctx context.Context, c Company, actorID int64) (Company, error)
	// ReplaceLogo guarda la clave nueva (nil = sin logo) y devuelve la anterior.
	ReplaceLogo(ctx context.Context, key *string, actorID int64) (old *string, err error)
	// Audit registra una acción en la auditoría (audit_logs).
	Audit(ctx context.Context, e audit.Entry) error
	WithTx(ctx context.Context, fn func(tx Repository) error) error
}

type PostgresRepository struct {
	pool *pgxpool.Pool // nil dentro de una transacción
	q    *db.Queries
}

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool, q: db.New(pool)}
}

func (r *PostgresRepository) WithTx(ctx context.Context, fn func(tx Repository) error) error {
	if r.pool == nil {
		return fn(r)
	}
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		return fn(&PostgresRepository{q: r.q.WithTx(tx)})
	})
}

func (r *PostgresRepository) GetForUpdate(ctx context.Context) (Company, error) {
	row, err := r.q.GetCompanyForUpdate(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return Company{}, errMissing
	}
	if err != nil {
		return Company{}, fmt.Errorf("obteniendo empresa: %w", err)
	}
	return fromRow(row), nil
}

// errMissing no debería ocurrir nunca: el seeder crea la fila al arrancar.
var errMissing = errors.New("no existe la fila de la empresa: el seeder debe crearla al arrancar")

func (r *PostgresRepository) Get(ctx context.Context) (Company, error) {
	row, err := r.q.GetCompany(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return Company{}, errMissing
	}
	if err != nil {
		return Company{}, fmt.Errorf("obteniendo empresa: %w", err)
	}
	return fromRow(row), nil
}

func (r *PostgresRepository) Update(ctx context.Context, c Company, actorID int64) (Company, error) {
	row, err := r.q.UpdateCompany(ctx, db.UpdateCompanyParams{
		LegalName: c.LegalName, TradeName: c.TradeName, SystemName: c.SystemName, TaxID: c.TaxID, Tagline: c.Tagline,
		Country: c.Country, Department: c.Department, Province: c.Province, District: c.District,
		FiscalAddress: c.FiscalAddress, Email: c.Email, Phone: c.Phone, Website: c.Website,
		Timezone: c.Timezone, UpdatedBy: &actorID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Company{}, errMissing
	}
	if err != nil {
		return Company{}, fmt.Errorf("actualizando empresa: %w", err)
	}
	return fromRow(row), nil
}

func (r *PostgresRepository) ReplaceLogo(ctx context.Context, key *string, actorID int64) (*string, error) {
	old, err := r.q.ReplaceCompanyLogo(ctx, db.ReplaceCompanyLogoParams{Logo: key, UpdatedBy: &actorID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errMissing
	}
	if err != nil {
		return nil, fmt.Errorf("cambiando logo: %w", err)
	}
	return old, nil
}

func fromRow(r db.Company) Company {
	return Company{
		LegalName: r.LegalName, TradeName: r.TradeName, SystemName: r.SystemName, TaxID: r.TaxID, Tagline: r.Tagline,
		Country: r.Country, Department: r.Department, Province: r.Province, District: r.District,
		FiscalAddress: r.FiscalAddress, Email: r.Email, Phone: r.Phone, Website: r.Website, Logo: r.Logo,
		Timezone:  r.Timezone,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, UpdatedBy: r.UpdatedBy,
	}
}

// Audit registra una acción en la auditoría. Dentro de WithTx usa la misma
// transacción que el cambio.
func (r *PostgresRepository) Audit(ctx context.Context, e audit.Entry) error {
	return audit.Record(ctx, r.q, e)
}
