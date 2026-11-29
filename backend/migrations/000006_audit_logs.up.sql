-- Auditoría: quién hizo qué, cuándo y desde dónde.
--
-- Por qué una tabla aparte y no las columnas created_by/updated_by: esas solo
-- guardan el ÚLTIMO cambio de cada registro. Aquí queda el historial completo,
-- con el antes y el después de cada campo.
--
-- Reglas:
--   - Solo se agregan filas. Un trigger rechaza UPDATE y DELETE: ni un error
--     de código ni alguien con acceso a la API puede reescribir la historia.
--   - Se conserva para siempre, como cualquier otra tabla (decisión del proyecto).
--   - Sin claves foráneas: el registro debe seguir legible aunque el usuario,
--     el rol o lo que sea se elimine. Por eso también se copia actor_email y
--     active_role tal como eran en ese momento.
--   - changes nunca lleva contraseñas, hashes ni tokens.
CREATE TABLE audit_logs (
    id          BIGINT       GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    occurred_at TIMESTAMPTZ  NOT NULL DEFAULT now(),
    actor_id    BIGINT,                 -- NULL: lo hizo el sistema
    actor_email VARCHAR(255),
    active_role VARCHAR(100),           -- perfil con el que actuaba
    action      VARCHAR(60)  NOT NULL,  -- user.create, role.update, auth.login...
    entity      VARCHAR(60)  NOT NULL,  -- users, roles, company...
    entity_id   BIGINT,
    changes     JSONB,                  -- {"campo": [antes, después]}
    ip_address  VARCHAR(45),
    user_agent  VARCHAR(500)
);

-- Consultas típicas: lo más reciente, lo que hizo una persona y el historial
-- de un registro.
CREATE INDEX audit_logs_occurred_at_idx ON audit_logs (occurred_at DESC);
CREATE INDEX audit_logs_actor_idx       ON audit_logs (actor_id, occurred_at DESC);
CREATE INDEX audit_logs_entity_idx      ON audit_logs (entity, entity_id, occurred_at DESC);

CREATE FUNCTION audit_logs_read_only() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'audit_logs solo admite INSERT';
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER audit_logs_read_only
    BEFORE UPDATE OR DELETE ON audit_logs
    FOR EACH ROW EXECUTE FUNCTION audit_logs_read_only();
