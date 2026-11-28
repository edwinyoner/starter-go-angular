-- Base común para todas las tablas del sistema.

-- Función reutilizable que mantiene updated_at al día en cada UPDATE.
-- Por qué en la base y no en Go: así se cumple aunque alguien actualice una
-- fila con SQL manual o desde otro servicio.
-- Uso en cada tabla:
--   CREATE TRIGGER trg_<tabla>_updated_at BEFORE UPDATE ON <tabla>
--   FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE OR REPLACE FUNCTION set_updated_at() RETURNS trigger AS $$
BEGIN
    NEW.updated_at = now();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
