package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/audit"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/database/db"
)

// Repository es el puerto de persistencia del módulo auth. El servicio solo
// conoce esta interfaz; la implementación de PostgreSQL está más abajo.
type Repository interface {
	FindAccountByEmail(ctx context.Context, email string) (Account, error)
	FindAccountByID(ctx context.Context, id int64) (Account, error)
	FindAssignedRoleByName(ctx context.Context, userID int64, name string) (Role, error)
	FindAssignedRole(ctx context.Context, userID, roleID int64) (Role, error)
	RolePermissions(ctx context.Context, roleID int64) ([]string, error)
	ListLoginRoles(ctx context.Context) ([]string, error)

	CreateRefreshToken(ctx context.Context, t NewRefreshToken) (int64, error)
	FindRefreshTokenForUpdate(ctx context.Context, tokenHash string) (RefreshToken, error)
	IsRefreshTokenRevoked(ctx context.Context, id int64) (bool, error)
	MarkRotated(ctx context.Context, id, replacedByID int64) error
	RevokeFamily(ctx context.Context, familyID uuid.UUID) error
	DeleteStaleRefreshTokens(ctx context.Context) (int64, error)
	RevokeUserRefreshTokens(ctx context.Context, userID int64) error

	// WithTx ejecuta fn dentro de una transacción: si fn devuelve error, se
	// deshace todo; si no, se confirma.
	// Audit registra una acción en la auditoría (audit_logs).
	Audit(ctx context.Context, e audit.Entry) error
	WithTx(ctx context.Context, fn func(tx Repository) error) error
}

// NewRefreshToken son los datos para insertar un refresh token.
type NewRefreshToken struct {
	UserID    int64
	FamilyID  uuid.UUID
	TokenHash string
	RoleID    int64
	ExpiresAt time.Time
	UserAgent string
	IP        string
}

// PostgresRepository implementa Repository con el código generado por sqlc.
type PostgresRepository struct {
	pool *pgxpool.Pool // nil dentro de una transacción
	q    *db.Queries
}

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool, q: db.New(pool)}
}

func (r *PostgresRepository) WithTx(ctx context.Context, fn func(tx Repository) error) error {
	if r.pool == nil {
		// Ya estamos dentro de una transacción: se reutiliza.
		return fn(r)
	}
	// pgx.BeginFunc confirma si fn devuelve nil y hace rollback si no (o si hay panic).
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		return fn(&PostgresRepository{q: r.q.WithTx(tx)})
	})
}

func (r *PostgresRepository) FindAccountByEmail(ctx context.Context, email string) (Account, error) {
	row, err := r.q.GetLoginAccountByEmail(ctx, email)
	if err != nil {
		return Account{}, mapErr(err)
	}
	// Ambas consultas devuelven las mismas columnas, así que Go permite convertir
	// un tipo de fila en el otro; si alguien cambia una sola, deja de compilar.
	return toAccount(db.GetSessionAccountRow(row)), nil
}

func (r *PostgresRepository) FindAccountByID(ctx context.Context, id int64) (Account, error) {
	row, err := r.q.GetSessionAccount(ctx, id)
	if err != nil {
		return Account{}, mapErr(err)
	}
	return toAccount(row), nil
}

func toAccount(r db.GetSessionAccountRow) Account {
	return Account{
		ID:                r.ID,
		FirstName:         r.FirstName,
		LastName:          r.LastName,
		Email:             r.Email,
		PasswordHash:      r.PasswordHash,
		ProfilePicture:    r.ProfilePicture,
		Active:            r.Status,
		EmailVerified:     r.EmailVerified,
		PasswordChangedAt: r.PasswordChangedAt,
		EmailChangedAt:    r.EmailChangedAt,
		DeletedAt:         r.DeletedAt,
		CreatedAt:         r.CreatedAt,
	}
}

func (r *PostgresRepository) FindAssignedRoleByName(ctx context.Context, userID int64, name string) (Role, error) {
	row, err := r.q.GetAssignedActiveRoleByName(ctx, db.GetAssignedActiveRoleByNameParams{UserID: userID, RoleName: name})
	if err != nil {
		return Role{}, mapErr(err)
	}
	return Role{ID: row.ID, Name: row.Name}, nil
}

func (r *PostgresRepository) FindAssignedRole(ctx context.Context, userID, roleID int64) (Role, error) {
	row, err := r.q.GetAssignedActiveRole(ctx, db.GetAssignedActiveRoleParams{UserID: userID, RoleID: roleID})
	if err != nil {
		return Role{}, mapErr(err)
	}
	return Role{ID: row.ID, Name: row.Name}, nil
}

func (r *PostgresRepository) RolePermissions(ctx context.Context, roleID int64) ([]string, error) {
	perms, err := r.q.ListRolePermissionNames(ctx, roleID)
	return perms, mapErr(err)
}

func (r *PostgresRepository) ListLoginRoles(ctx context.Context) ([]string, error) {
	roles, err := r.q.ListLoginRoles(ctx)
	return roles, mapErr(err)
}

func (r *PostgresRepository) CreateRefreshToken(ctx context.Context, t NewRefreshToken) (int64, error) {
	id, err := r.q.InsertRefreshToken(ctx, db.InsertRefreshTokenParams{
		UserID:       t.UserID,
		FamilyID:     t.FamilyID,
		TokenHash:    t.TokenHash,
		ActiveRoleID: t.RoleID,
		ExpiresAt:    t.ExpiresAt,
		UserAgent:    nullable(t.UserAgent),
		IpAddress:    nullable(t.IP),
	})
	return id, mapErr(err)
}

func (r *PostgresRepository) FindRefreshTokenForUpdate(ctx context.Context, tokenHash string) (RefreshToken, error) {
	row, err := r.q.GetRefreshTokenByHashForUpdate(ctx, tokenHash)
	if err != nil {
		return RefreshToken{}, mapErr(err)
	}
	return RefreshToken{
		ID:           row.ID,
		UserID:       row.UserID,
		FamilyID:     row.FamilyID,
		RoleID:       row.ActiveRoleID,
		ExpiresAt:    row.ExpiresAt,
		RevokedAt:    row.RevokedAt,
		ReplacedByID: row.ReplacedByID,
		CreatedAt:    row.CreatedAt,
	}, nil
}

func (r *PostgresRepository) IsRefreshTokenRevoked(ctx context.Context, id int64) (bool, error) {
	revoked, err := r.q.IsRefreshTokenRevoked(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		// El reemplazo ya fue borrado por la limpieza: se trata como revocado.
		return true, nil
	}
	return revoked, mapErr(err)
}

func (r *PostgresRepository) MarkRotated(ctx context.Context, id, replacedByID int64) error {
	return mapErr(r.q.MarkRefreshTokenRotated(ctx, db.MarkRefreshTokenRotatedParams{ID: id, ReplacedByID: &replacedByID}))
}

func (r *PostgresRepository) RevokeFamily(ctx context.Context, familyID uuid.UUID) error {
	return mapErr(r.q.RevokeRefreshTokenFamily(ctx, familyID))
}

func (r *PostgresRepository) DeleteStaleRefreshTokens(ctx context.Context) (int64, error) {
	n, err := r.q.DeleteStaleRefreshTokens(ctx)
	return n, mapErr(err)
}

func (r *PostgresRepository) RevokeUserRefreshTokens(ctx context.Context, userID int64) error {
	return mapErr(r.q.RevokeUserRefreshTokens(ctx, userID))
}

// mapErr traduce "sin filas" al error de dominio y agrega contexto al resto.
// Así el servicio nunca depende de pgx.
func mapErr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, pgx.ErrNoRows):
		return ErrNotFound
	default:
		return fmt.Errorf("auth repository: %w", err)
	}
}

func nullable(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// Audit registra una acción en la auditoría. Dentro de WithTx usa la misma
// transacción que el cambio.
func (r *PostgresRepository) Audit(ctx context.Context, e audit.Entry) error {
	return audit.Record(ctx, r.q, e)
}
