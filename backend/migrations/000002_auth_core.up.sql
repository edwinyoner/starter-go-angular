-- Núcleo de autenticación y autorización: permisos, roles, usuarios y sesiones.
--
-- Decisiones:
--  * IDs BIGINT (identity), igual que auth-service, para que el panel Angular
--    trabaje con los mismos tipos.
--  * Soft delete (deleted_at) en usuarios y roles: alimenta la papelera.
--  * Las unicidades (correo, nombre de rol) ignoran mayúsculas e INCLUYEN a los
--    eliminados: así restaurar desde la papelera nunca choca con otro registro.

-- Permisos: de solo lectura, nacen en el seeder (fase 3). Formato "<modulo>.<accion>".
CREATE TABLE permissions (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name        VARCHAR(100) NOT NULL,
    description VARCHAR(255),
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    CONSTRAINT uq_permissions_name UNIQUE (name)
);

-- Roles dinámicos. is_system marca los que no se renombran, desactivan ni eliminan (ADMIN).
CREATE TABLE roles (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name        VARCHAR(100) NOT NULL,
    description VARCHAR(255),
    is_system   BOOLEAN      NOT NULL DEFAULT false,
    status      BOOLEAN      NOT NULL DEFAULT true,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    created_by  BIGINT,
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_by  BIGINT,
    deleted_at  TIMESTAMPTZ,
    deleted_by  BIGINT
);
CREATE UNIQUE INDEX uq_roles_name_ci ON roles (lower(name));
CREATE TRIGGER trg_roles_updated_at BEFORE UPDATE ON roles
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE role_permissions (
    role_id       BIGINT NOT NULL REFERENCES roles (id) ON DELETE CASCADE,
    permission_id BIGINT NOT NULL REFERENCES permissions (id) ON DELETE CASCADE,
    PRIMARY KEY (role_id, permission_id)
);
CREATE INDEX idx_role_permissions_permission ON role_permissions (permission_id);

CREATE TABLE users (
    id                  BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    first_name          VARCHAR(100) NOT NULL,
    last_name           VARCHAR(100) NOT NULL,
    email               VARCHAR(255) NOT NULL,
    password_hash       VARCHAR(255) NOT NULL,
    phone_number        VARCHAR(20),
    profile_picture     VARCHAR(500),
    -- false hasta verificar el correo, como en auth-service.
    status              BOOLEAN      NOT NULL DEFAULT false,
    email_verified      BOOLEAN      NOT NULL DEFAULT false,
    -- Los access tokens emitidos antes de estas fechas dejan de valer, y la
    -- fecha que los invalidó define el motivo (PASSWORD_CHANGED o EMAIL_CHANGED).
    password_changed_at TIMESTAMPTZ,
    email_changed_at    TIMESTAMPTZ,
    created_at          TIMESTAMPTZ  NOT NULL DEFAULT now(),
    created_by          BIGINT,
    updated_at          TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_by          BIGINT,
    deleted_at          TIMESTAMPTZ,
    deleted_by          BIGINT
);
CREATE UNIQUE INDEX uq_users_email_ci ON users (lower(email));
CREATE TRIGGER trg_users_updated_at BEFORE UPDATE ON users
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE user_roles (
    user_id BIGINT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    role_id BIGINT NOT NULL REFERENCES roles (id) ON DELETE CASCADE,
    PRIMARY KEY (user_id, role_id)
);
CREATE INDEX idx_user_roles_role ON user_roles (role_id);

-- Refresh tokens con rotación.
--  * Solo se guarda el hash SHA-256: si alguien lee la tabla, no obtiene tokens usables.
--  * family_id agrupa todos los tokens nacidos de un mismo login. Si un token ya
--    rotado se vuelve a usar (posible robo), se revoca la familia entera.
--  * active_role_id conserva el rol elegido en el login al renovar la sesión.
--  * expires_at se hereda al rotar: la sesión dura lo mismo que el login original.
CREATE TABLE refresh_tokens (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id        BIGINT       NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    family_id      UUID         NOT NULL,
    token_hash     CHAR(64)     NOT NULL,
    active_role_id BIGINT       NOT NULL REFERENCES roles (id) ON DELETE CASCADE,
    expires_at     TIMESTAMPTZ  NOT NULL,
    revoked_at     TIMESTAMPTZ,
    replaced_by_id BIGINT REFERENCES refresh_tokens (id) ON DELETE SET NULL,
    user_agent     VARCHAR(500),
    ip_address     VARCHAR(45),
    created_at     TIMESTAMPTZ  NOT NULL DEFAULT now(),
    CONSTRAINT uq_refresh_tokens_hash UNIQUE (token_hash)
);
CREATE INDEX idx_refresh_tokens_user ON refresh_tokens (user_id);
CREATE INDEX idx_refresh_tokens_family ON refresh_tokens (family_id);
CREATE INDEX idx_refresh_tokens_expires ON refresh_tokens (expires_at);
