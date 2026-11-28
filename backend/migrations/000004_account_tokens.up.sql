-- Fase 3c: verificación de correo y recuperación de contraseña.

-- disabled_at distingue "pendiente de activar" (usuario nuevo) de "desactivado
-- por un administrador". Verificar el correo activa al primero, nunca al
-- segundo: sin esto, un usuario desactivado podría reactivarse solo pidiendo
-- un enlace de verificación nuevo.
ALTER TABLE users ADD COLUMN disabled_at TIMESTAMPTZ;

-- Una sola tabla para los dos enlaces que se envían por correo.
--   * Se guarda el HASH SHA-256, no el token: quien lea la base (o un respaldo)
--     no puede usar los enlaces pendientes.
--   * email: el enlace vale solo para el correo al que se envió. Si el correo
--     de la cuenta cambia, los enlaces anteriores dejan de servir.
--   * used_at / revoked_at: usado (409 al reabrirlo) o reemplazado por uno
--     nuevo (400). Se conservan las filas para contar solicitudes recientes.
CREATE TABLE account_tokens (
    id         BIGSERIAL PRIMARY KEY,
    purpose    VARCHAR(30)  NOT NULL CHECK (purpose IN ('EMAIL_VERIFICATION', 'PASSWORD_RESET')),
    user_id    BIGINT       NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    email      VARCHAR(255) NOT NULL,
    token_hash CHAR(64)     NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ  NOT NULL,
    used_at    TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ  NOT NULL DEFAULT now(),
    created_by BIGINT,
    ip_address VARCHAR(45),
    user_agent VARCHAR(500)
);
CREATE INDEX idx_account_tokens_user ON account_tokens (user_id, purpose, created_at);
