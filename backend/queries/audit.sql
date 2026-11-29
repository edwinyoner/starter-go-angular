-- Consultas de la auditoría (internal/platform/audit y internal/audit).
-- Solo INSERT y SELECT: la tabla no se edita ni se borra (ver la migración).

-- name: InsertAuditLog :exec
INSERT INTO audit_logs (actor_id, actor_email, active_role, action, entity, entity_id, changes, ip_address, user_agent)
VALUES (sqlc.narg(actor_id), sqlc.narg(actor_email), sqlc.narg(active_role), sqlc.arg(action), sqlc.arg(entity),
        sqlc.narg(entity_id), sqlc.narg(changes), sqlc.narg(ip_address), sqlc.narg(user_agent));
