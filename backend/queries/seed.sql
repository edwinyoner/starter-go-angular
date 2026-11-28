-- Consultas del seeder (internal/seed). Todas son idempotentes: se pueden
-- ejecutar en cada arranque sin duplicar nada.

-- name: UpsertPermission :one
-- La descripción se actualiza desde el catálogo; así corregir un texto en el
-- código se refleja en la base en el siguiente arranque.
-- inserted = true si el permiso es nuevo (xmax = 0 solo en filas insertadas).
INSERT INTO permissions (name, description)
VALUES ($1, $2)
ON CONFLICT (name) DO UPDATE SET description = EXCLUDED.description
RETURNING id, (xmax = 0)::boolean AS inserted;

-- name: EnsureSystemRole :one
INSERT INTO roles (name, description, is_system, status)
VALUES ($1, $2, true, true)
ON CONFLICT ((lower(name))) DO UPDATE SET is_system = true
RETURNING id, (xmax = 0)::boolean AS inserted;

-- name: GrantAllPermissions :exec
-- Al crear el rol ADMIN por primera vez: todos los permisos.
INSERT INTO role_permissions (role_id, permission_id)
SELECT sqlc.arg(role_id), id FROM permissions
ON CONFLICT DO NOTHING;

-- name: GrantPermission :exec
-- Concede un permiso (si ya lo tenía, no hace nada).
INSERT INTO role_permissions (role_id, permission_id)
VALUES (sqlc.arg(role_id), sqlc.arg(permission_id))
ON CONFLICT DO NOTHING;

-- name: FindUserIDByEmail :one
-- Incluye eliminados, por la regla de unicidad de correo.
SELECT id FROM users WHERE lower(email) = lower($1);

-- name: InsertSeedUser :one
-- El ADMIN inicial nace activo y SIN verificar, como en auth-service: al
-- arrancar recibe el correo de verificación y debe confirmarlo para entrar.
INSERT INTO users (first_name, last_name, email, password_hash, status, email_verified)
VALUES (sqlc.arg(first_name), sqlc.arg(last_name), lower(sqlc.arg(email)), sqlc.arg(password_hash), true, false)
RETURNING id;

-- name: AssignRole :exec
INSERT INTO user_roles (user_id, role_id)
VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: CountActiveAdmins :one
-- Usuarios vigentes y activos con el rol ADMIN (activo). Si es 0, nadie podría
-- administrar el sistema.
SELECT count(*)
FROM user_roles ur
JOIN users u ON u.id = ur.user_id
WHERE ur.role_id = $1 AND u.deleted_at IS NULL AND u.status;
