-- Consultas del módulo roles. La lista paginada con filtros se arma con
-- squirrel en internal/roles/repository.go.

-- name: GetRole :one
-- Incluye eliminados: el servicio decide si eso es "no encontrado" o "está en la papelera".
SELECT id, name, description, is_system, status, created_at, created_by,
       updated_at, updated_by, deleted_at, deleted_by
FROM roles
WHERE id = $1;

-- name: GetRoleForUpdate :one
-- Bloquea el rol durante la transacción, para que nadie le asigne usuarios
-- mientras se comprueba si se puede desactivar o eliminar.
SELECT id, name, description, is_system, status, created_at, created_by,
       updated_at, updated_by, deleted_at, deleted_by
FROM roles
WHERE id = $1
FOR UPDATE;

-- name: FindRoleIDByName :one
-- Incluye eliminados: la unicidad del nombre también los cubre.
SELECT id, (deleted_at IS NOT NULL)::boolean AS deleted
FROM roles
WHERE lower(name) = lower(sqlc.arg(name));

-- name: InsertRole :one
INSERT INTO roles (name, description, status, created_by, updated_by)
VALUES (sqlc.arg(name), sqlc.arg(description), sqlc.arg(status), sqlc.arg(actor_id), sqlc.arg(actor_id))
RETURNING id;

-- name: UpdateRole :exec
UPDATE roles
SET name = $2, description = $3, status = $4, updated_by = $5
WHERE id = $1;

-- name: SoftDeleteRole :exec
UPDATE roles
SET deleted_at = now(), deleted_by = sqlc.arg(actor_id), status = false, updated_by = sqlc.arg(actor_id)
WHERE id = sqlc.arg(id);

-- name: RestoreRole :exec
UPDATE roles
SET deleted_at = NULL, deleted_by = NULL, status = true, updated_by = sqlc.arg(actor_id)
WHERE id = sqlc.arg(id);

-- name: CountUsersWithRole :one
-- Solo usuarios vigentes: los de la papelera no impiden eliminar un rol.
SELECT count(*)
FROM user_roles ur
JOIN users u ON u.id = ur.user_id
WHERE ur.role_id = $1 AND u.deleted_at IS NULL;

-- name: CountUsersByRoles :many
SELECT ur.role_id, count(*) AS users
FROM user_roles ur
JOIN users u ON u.id = ur.user_id
WHERE ur.role_id = ANY(sqlc.arg(role_ids)::bigint[]) AND u.deleted_at IS NULL
GROUP BY ur.role_id;

-- name: ListPermissionsByRoles :many
SELECT rp.role_id, p.id, p.name, p.description, p.created_at
FROM role_permissions rp
JOIN permissions p ON p.id = rp.permission_id
WHERE rp.role_id = ANY(sqlc.arg(role_ids)::bigint[])
ORDER BY p.name;

-- name: ListPermissionNamesByIDs :many
-- Valida que los ids existan y devuelve su nombre (para la regla anti-escalada).
SELECT id, name FROM permissions WHERE id = ANY(sqlc.arg(ids)::bigint[]);

-- name: DeleteRolePermissions :exec
DELETE FROM role_permissions WHERE role_id = $1;

-- name: InsertRolePermissions :exec
INSERT INTO role_permissions (role_id, permission_id)
SELECT sqlc.arg(role_id), unnest(sqlc.arg(permission_ids)::bigint[]);

-- name: ListActiveRoles :many
-- Para selectores (p. ej. asignar roles a un usuario).
SELECT id, name, description, is_system, status, created_at, created_by,
       updated_at, updated_by, deleted_at, deleted_by
FROM roles
WHERE status AND deleted_at IS NULL
ORDER BY id;
