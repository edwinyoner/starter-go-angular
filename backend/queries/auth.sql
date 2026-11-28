-- Consultas del módulo auth. sqlc genera una función Go tipada por cada una.
-- Convención: el comentario "-- name: X :one|:many|:exec" define el nombre y
-- cuántas filas devuelve.

-- name: GetLoginAccountByEmail :one
-- Login: busca sin distinguir mayúsculas y excluye eliminados (un usuario en la
-- papelera no puede entrar).
SELECT id, first_name, last_name, email, password_hash, profile_picture,
       status, email_verified, password_changed_at, email_changed_at, deleted_at
FROM users
WHERE lower(email) = lower(sqlc.arg(email)) AND deleted_at IS NULL;

-- name: GetSessionAccount :one
-- Validación de sesión: incluye eliminados para poder responder ACCOUNT_DELETED
-- en lugar de un genérico "no encontrado".
SELECT id, first_name, last_name, email, password_hash, profile_picture,
       status, email_verified, password_changed_at, email_changed_at, deleted_at
FROM users
WHERE id = $1;

-- name: GetAssignedActiveRoleByName :one
SELECT r.id, r.name
FROM user_roles ur
JOIN roles r ON r.id = ur.role_id
WHERE ur.user_id = sqlc.arg(user_id)
  AND lower(r.name) = lower(sqlc.arg(role_name))
  AND r.status AND r.deleted_at IS NULL;

-- name: GetFirstAssignedActiveRole :one
-- Si el login no elige rol, se usa el primero asignado (por antigüedad), como auth-service.
SELECT r.id, r.name
FROM user_roles ur
JOIN roles r ON r.id = ur.role_id
WHERE ur.user_id = $1 AND r.status AND r.deleted_at IS NULL
ORDER BY r.id
LIMIT 1;

-- name: GetAssignedActiveRole :one
SELECT r.id, r.name
FROM user_roles ur
JOIN roles r ON r.id = ur.role_id
WHERE ur.user_id = sqlc.arg(user_id) AND r.id = sqlc.arg(role_id)
  AND r.status AND r.deleted_at IS NULL;

-- name: ListRolePermissionNames :many
SELECT p.name
FROM role_permissions rp
JOIN permissions p ON p.id = rp.permission_id
WHERE rp.role_id = $1
ORDER BY p.name;

-- name: ListLoginRoles :many
-- Endpoint público de la pantalla de login: solo nombres de roles activos.
SELECT name
FROM roles
WHERE status AND deleted_at IS NULL
ORDER BY id;

-- name: InsertRefreshToken :one
INSERT INTO refresh_tokens (user_id, family_id, token_hash, active_role_id, expires_at, user_agent, ip_address)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING id;

-- name: GetRefreshTokenByHashForUpdate :one
-- FOR UPDATE bloquea la fila durante la transacción de rotación: si llegan dos
-- refresh con el mismo token a la vez, el segundo espera y ve el token ya rotado.
SELECT id, user_id, family_id, active_role_id, expires_at, revoked_at, replaced_by_id, created_at
FROM refresh_tokens
WHERE token_hash = $1
FOR UPDATE;

-- name: IsRefreshTokenRevoked :one
SELECT (revoked_at IS NOT NULL)::boolean AS revoked
FROM refresh_tokens
WHERE id = $1;

-- name: MarkRefreshTokenRotated :exec
UPDATE refresh_tokens
SET revoked_at = now(), replaced_by_id = sqlc.arg(replaced_by_id)
WHERE id = sqlc.arg(id);

-- name: RevokeRefreshTokenFamily :exec
UPDATE refresh_tokens
SET revoked_at = now()
WHERE family_id = $1 AND revoked_at IS NULL;

-- name: DeleteStaleRefreshTokens :execrows
-- Limpieza periódica: borra tokens vencidos o revocados hace más de un día.
DELETE FROM refresh_tokens
WHERE expires_at < now() OR revoked_at < now() - interval '1 day';

-- name: RevokeUserRefreshTokens :exec
-- Cierra todas las sesiones de un usuario (cambio de contraseña, correo, estado...).
UPDATE refresh_tokens
SET revoked_at = now()
WHERE user_id = $1 AND revoked_at IS NULL;
