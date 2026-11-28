-- Consultas del módulo permissions (solo lectura).

-- name: ListAllPermissions :many
SELECT id, name, description, created_at
FROM permissions
ORDER BY name;

-- name: GetPermission :one
SELECT id, name, description, created_at
FROM permissions
WHERE id = $1;
