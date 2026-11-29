-- Consultas del módulo company (internal/company). La tabla tiene una sola
-- fila (id = 1), por eso ninguna consulta recibe id.

-- name: EnsureCompany :exec
-- Solo en el primer arranque: si la fila ya existe, no se toca (los datos
-- editados desde el panel nunca se sobrescriben con los del entorno).
INSERT INTO company (id, legal_name, trade_name, system_name, tax_id)
VALUES (1, $1, $2, $3, $4)
ON CONFLICT (id) DO NOTHING;

-- name: GetCompany :one
SELECT * FROM company WHERE id = 1;

-- name: GetCompanyForUpdate :one
SELECT * FROM company WHERE id = 1 FOR UPDATE;

-- name: UpdateCompany :one
-- Reemplaza todos los datos editables. El logo se cambia aparte.
UPDATE company SET
    legal_name     = sqlc.arg(legal_name),
    trade_name     = sqlc.arg(trade_name),
    system_name    = sqlc.arg(system_name),
    tax_id         = sqlc.arg(tax_id),
    tagline        = sqlc.narg(tagline),
    country        = sqlc.arg(country),
    department     = sqlc.narg(department),
    province       = sqlc.narg(province),
    district       = sqlc.narg(district),
    fiscal_address = sqlc.narg(fiscal_address),
    email          = sqlc.narg(email),
    phone          = sqlc.narg(phone),
    website        = sqlc.narg(website),
    timezone       = sqlc.arg(timezone),
    updated_at     = now(),
    updated_by     = sqlc.arg(updated_by)
WHERE id = 1
RETURNING *;

-- name: ReplaceCompanyLogo :one
-- Cambia el logo y devuelve el ANTERIOR en una sola sentencia: la subconsulta
-- bloquea la fila (FOR UPDATE), así dos cambios simultáneos no pierden el
-- archivo viejo de ninguno y se puede borrar del disco después.
UPDATE company c SET
    logo       = sqlc.narg(logo),
    updated_at = now(),
    updated_by = sqlc.arg(updated_by)
FROM (SELECT logo FROM company WHERE id = 1 FOR UPDATE) AS old
WHERE c.id = 1
RETURNING old.logo AS old_logo;
