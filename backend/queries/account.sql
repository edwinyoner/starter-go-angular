-- Consultas del módulo account: verificación de correo y recuperación de contraseña.

-- name: GetAccountUser :one
SELECT id, first_name, last_name, email, status, email_verified, deleted_at
FROM users WHERE id = $1;

-- name: GetAccountUserForUpdate :one
SELECT id, first_name, last_name, email, status, email_verified, deleted_at
FROM users WHERE id = $1 FOR UPDATE;

-- name: FindAccountUserByEmail :one
-- Solo usuarios vigentes: a uno en la papelera no se le envía nada.
SELECT id, first_name, last_name, email, status, email_verified, deleted_at
FROM users WHERE lower(email) = lower(sqlc.arg(email)) AND deleted_at IS NULL;

-- name: InsertAccountToken :exec
INSERT INTO account_tokens (purpose, user_id, email, token_hash, expires_at, created_by, ip_address, user_agent)
VALUES (sqlc.arg(purpose), sqlc.arg(user_id), lower(sqlc.arg(email)), sqlc.arg(token_hash), sqlc.arg(expires_at),
        sqlc.arg(created_by), sqlc.arg(ip_address), sqlc.arg(user_agent));

-- name: GetAccountTokenForUpdate :one
-- FOR UPDATE: si el enlace se abre dos veces a la vez, solo una gana.
SELECT * FROM account_tokens
WHERE token_hash = sqlc.arg(token_hash) AND purpose = sqlc.arg(purpose)
FOR UPDATE;

-- name: MarkAccountTokenUsed :exec
UPDATE account_tokens SET used_at = now() WHERE id = $1;

-- name: RevokePendingAccountTokens :exec
-- Al emitir un enlace nuevo, los anteriores pendientes dejan de servir.
UPDATE account_tokens
SET revoked_at = now()
WHERE user_id = sqlc.arg(user_id) AND purpose = sqlc.arg(purpose) AND used_at IS NULL AND revoked_at IS NULL;

-- name: CountRecentAccountTokens :one
SELECT count(*) FROM account_tokens
WHERE user_id = sqlc.arg(user_id) AND purpose = sqlc.arg(purpose) AND created_at > sqlc.arg(since);

-- name: MarkEmailVerified :exec
-- Verificar activa la cuenta SOLO si un administrador no la desactivó.
UPDATE users
SET email_verified = true, status = (status OR disabled_at IS NULL)
WHERE id = $1;

-- name: DeleteStaleAccountTokens :execrows
DELETE FROM account_tokens WHERE expires_at < sqlc.arg(before);
