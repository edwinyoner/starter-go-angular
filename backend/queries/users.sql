-- Consultas del módulo users. La lista paginada con filtros y orden se arma
-- con squirrel en internal/users/repository.go.

-- name: GetUser :one
-- Incluye eliminados: el servicio decide si es "no encontrado" o "en la papelera".
SELECT * FROM users WHERE id = $1;

-- name: GetUserForUpdate :one
SELECT * FROM users WHERE id = $1 FOR UPDATE;

-- name: FindUserByEmail :one
-- Incluye eliminados: la unicidad de correo también los cubre.
SELECT id, (deleted_at IS NOT NULL)::boolean AS deleted
FROM users
WHERE lower(email) = lower(sqlc.arg(email));

-- name: ListRolesOfUsers :many
-- Roles de varios usuarios en una sola consulta (evita N+1 en las listas).
SELECT ur.user_id, r.id, r.name, r.description, r.status
FROM user_roles ur
JOIN roles r ON r.id = ur.role_id
WHERE ur.user_id = ANY(sqlc.arg(user_ids)::bigint[]) AND r.deleted_at IS NULL
ORDER BY r.id;

-- name: FindRolesByNamesForShare :many
-- FOR SHARE: mientras se asignan, nadie puede desactivar ni eliminar estos
-- roles (el módulo roles los bloquea con FOR UPDATE antes de comprobarlo).
SELECT id, name, status
FROM roles
WHERE lower(name) = ANY(sqlc.arg(names)::text[]) AND deleted_at IS NULL
FOR SHARE;

-- name: InsertUser :one
INSERT INTO users (first_name, last_name, email, password_hash, phone_number, profile_picture,
                   status, email_verified, created_by, updated_by)
VALUES (sqlc.arg(first_name), sqlc.arg(last_name), sqlc.arg(email), sqlc.arg(password_hash),
        sqlc.arg(phone_number), sqlc.arg(profile_picture), false, false, sqlc.arg(actor_id), sqlc.arg(actor_id))
RETURNING id;

-- name: UpdateUser :exec
UPDATE users
SET first_name = sqlc.arg(first_name), last_name = sqlc.arg(last_name), email = sqlc.arg(email),
    phone_number = sqlc.arg(phone_number), profile_picture = sqlc.arg(profile_picture),
    status = sqlc.arg(status), email_verified = sqlc.arg(email_verified),
    -- En SET, "status" es el valor ANTERIOR: se marca la fecha solo al pasar
    -- de activo a inactivo, y se limpia al reactivar.
    disabled_at = CASE WHEN sqlc.arg(status)::boolean THEN NULL
                       WHEN status THEN now()
                       ELSE disabled_at END,
    email_changed_at = sqlc.arg(email_changed_at), updated_by = sqlc.arg(actor_id)
WHERE id = sqlc.arg(id);

-- name: UpdateUserPassword :exec
-- password_changed_at invalida los access tokens emitidos antes (PASSWORD_CHANGED).
UPDATE users
SET password_hash = sqlc.arg(password_hash), password_changed_at = now(), updated_by = sqlc.arg(actor_id)
WHERE id = sqlc.arg(id);

-- name: DeleteUserRoles :exec
DELETE FROM user_roles WHERE user_id = $1;

-- name: InsertUserRoles :exec
INSERT INTO user_roles (user_id, role_id)
SELECT sqlc.arg(user_id), unnest(sqlc.arg(role_ids)::bigint[]);

-- name: SoftDeleteUser :exec
UPDATE users
SET deleted_at = now(), deleted_by = sqlc.arg(actor_id), status = false, updated_by = sqlc.arg(actor_id)
WHERE id = sqlc.arg(id);

-- name: RestoreUser :exec
UPDATE users
SET deleted_at = NULL, deleted_by = NULL, status = true, disabled_at = NULL, updated_by = sqlc.arg(actor_id)
WHERE id = sqlc.arg(id);

-- name: UpdateUserPicture :exec
-- Guarda la CLAVE del archivo (p. ej. "avatars/12-ab.jpg"), no la URL: si
-- cambia el dominio o el almacenamiento, las URLs se recalculan solas.
UPDATE users
SET profile_picture = sqlc.arg(picture), updated_by = sqlc.arg(actor_id)
WHERE id = sqlc.arg(id);
