-- Datos de la empresa dueña del sistema (una sola por instalación).
--
-- Por qué una sola fila: cada cliente tiene su propio despliegue, así que la
-- empresa es única. "id = 1" con CHECK lo garantiza en la base: aunque un
-- error de código intentara insertar otra, PostgreSQL lo rechaza.
--
-- No tiene deleted_at/deleted_by: la empresa no se elimina, solo se edita.
-- tax_id admite NULL solo para el primer arranque (el seeder puede no
-- conocer el RUC); la API lo exige al guardar desde el panel.
CREATE TABLE company (
    id             SMALLINT     PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    legal_name     VARCHAR(200) NOT NULL,             -- razón social
    trade_name     VARCHAR(100) NOT NULL,             -- nombre comercial (el que se ve)
    tax_id         CHAR(11),                          -- RUC (Perú)
    tagline        VARCHAR(150),                      -- eslogan
    -- Ubicación de lo general a lo particular.
    country        VARCHAR(100) NOT NULL DEFAULT 'Perú',
    department     VARCHAR(100),
    province       VARCHAR(100),
    district       VARCHAR(100),
    fiscal_address VARCHAR(255),                      -- domicilio fiscal
    email          VARCHAR(255),
    phone          VARCHAR(20),
    website        VARCHAR(255),
    logo           VARCHAR(500),                      -- clave del archivo, no la URL
    timezone       VARCHAR(64)  NOT NULL DEFAULT 'America/Lima',
    created_at     TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_by     BIGINT
);
