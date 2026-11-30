package account

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/audit"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/database/db"
)

// errNotFound es interno: el servicio lo traduce según el caso (enlace
// inválido, o silencio en "olvidé mi contraseña").
var errNotFound = errors.New("no encontrado")

// Repository es el puerto de persistencia del módulo.
type Repository interface {
	GetAccount(ctx context.Context, id int64) (Account, error)
	GetAccountForUpdate(ctx context.Context, id int64) (Account, error)
	// FindByEmail solo devuelve cuentas vigentes (no en la papelera).
	FindByEmail(ctx context.Context, email string) (Account, error)
	InsertToken(ctx context.Context, t NewToken) error
	GetTokenForUpdate(ctx context.Context, hash string, p Purpose) (Token, error)
	MarkTokenUsed(ctx context.Context, id int64) error
	RevokePending(ctx context.Context, userID int64, p Purpose) error
	CountRecent(ctx context.Context, userID int64, p Purpose, since time.Time) (int64, error)
	MarkEmailVerified(ctx context.Context, userID int64) error
	UpdatePassword(ctx context.Context, userID int64, hash string) error
	DeleteStale(ctx context.Context, before time.Time) (int64, error)
	// Audit registra una acción en la auditoría (audit_logs).
	Audit(ctx context.Context, e audit.Entry) error
	WithTx(ctx context.Context, fn func(tx Repository) error) error
}

// NewToken son los datos para guardar un enlace nuevo.
type NewToken struct {
	Purpose   Purpose
	UserID    int64
	Email     string
	Hash      string
	ExpiresAt time.Time
	CreatedBy *int64
	IP        string
	UserAgent string
}

type PostgresRepository struct {
	pool *pgxpool.Pool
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

func toAccount(id int64, first, last, email string, status, verified bool, deleted *time.Time) Account {
	return Account{ID: id, FirstName: first, LastName: last, Email: email, Active: status, EmailVerified: verified, DeletedAt: deleted}
}

func notFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return errNotFound
	}
	return err
}

func (r *PostgresRepository) GetAccount(ctx context.Context, id int64) (Account, error) {
	m, err := r.q.GetAccountUser(ctx, id)
	if err != nil {
		return Account{}, notFound(err)
	}
	return toAccount(m.ID, m.FirstName, m.LastName, m.Email, m.Status, m.EmailVerified, m.DeletedAt), nil
}

func (r *PostgresRepository) GetAccountForUpdate(ctx context.Context, id int64) (Account, error) {
	m, err := r.q.GetAccountUserForUpdate(ctx, id)
	if err != nil {
		return Account{}, notFound(err)
	}
	return toAccount(m.ID, m.FirstName, m.LastName, m.Email, m.Status, m.EmailVerified, m.DeletedAt), nil
}

func (r *PostgresRepository) FindByEmail(ctx context.Context, email string) (Account, error) {
	m, err := r.q.FindAccountUserByEmail(ctx, email)
	if err != nil {
		return Account{}, notFound(err)
	}
	return toAccount(m.ID, m.FirstName, m.LastName, m.Email, m.Status, m.EmailVerified, m.DeletedAt), nil
}

func (r *PostgresRepository) InsertToken(ctx context.Context, t NewToken) error {
	return r.q.InsertAccountToken(ctx, db.InsertAccountTokenParams{
		Purpose: string(t.Purpose), UserID: t.UserID, Email: t.Email, TokenHash: t.Hash,
		ExpiresAt: t.ExpiresAt, CreatedBy: t.CreatedBy, IpAddress: optional(t.IP, 45), UserAgent: optional(t.UserAgent, 500),
	})
}

func (r *PostgresRepository) GetTokenForUpdate(ctx context.Context, hash string, p Purpose) (Token, error) {
	m, err := r.q.GetAccountTokenForUpdate(ctx, db.GetAccountTokenForUpdateParams{TokenHash: hash, Purpose: string(p)})
	if err != nil {
		return Token{}, notFound(err)
	}
	return Token{ID: m.ID, Purpose: Purpose(m.Purpose), UserID: m.UserID, Email: m.Email,
		ExpiresAt: m.ExpiresAt, UsedAt: m.UsedAt, RevokedAt: m.RevokedAt}, nil
}

func (r *PostgresRepository) MarkTokenUsed(ctx context.Context, id int64) error {
	return r.q.MarkAccountTokenUsed(ctx, id)
}

func (r *PostgresRepository) RevokePending(ctx context.Context, userID int64, p Purpose) error {
	return r.q.RevokePendingAccountTokens(ctx, db.RevokePendingAccountTokensParams{UserID: userID, Purpose: string(p)})
}

func (r *PostgresRepository) CountRecent(ctx context.Context, userID int64, p Purpose, since time.Time) (int64, error) {
	return r.q.CountRecentAccountTokens(ctx, db.CountRecentAccountTokensParams{UserID: userID, Purpose: string(p), Since: since})
}

func (r *PostgresRepository) MarkEmailVerified(ctx context.Context, userID int64) error {
	return r.q.MarkEmailVerified(ctx, userID)
}

func (r *PostgresRepository) UpdatePassword(ctx context.Context, userID int64, hash string) error {
	return r.q.UpdateUserPassword(ctx, db.UpdateUserPasswordParams{ID: userID, PasswordHash: hash, ActorID: &userID})
}

func (r *PostgresRepository) DeleteStale(ctx context.Context, before time.Time) (int64, error) {
	return r.q.DeleteStaleAccountTokens(ctx, before)
}

// optional recorta y convierte "" en NULL (la IP o el navegador pueden faltar).
func optional(s string, max int) *string {
	if s == "" {
		return nil
	}
	if len(s) > max {
		// Recortar por bytes puede partir un carácter UTF-8 y PostgreSQL
		// rechazaría el texto; ToValidUTF8 quita el pedazo suelto.
		s = strings.ToValidUTF8(s[:max], "")
	}
	return &s
}

// Audit registra una acción en la auditoría. Dentro de WithTx usa la misma
// transacción que el cambio.
func (r *PostgresRepository) Audit(ctx context.Context, e audit.Entry) error {
	return audit.Record(ctx, r.q, e)
}
