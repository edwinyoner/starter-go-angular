-- Nombre del sistema: cómo se llama el producto que usa la empresa (p. ej.
-- "FlotaPro"), distinto de su nombre comercial. Lo muestran el login cuando
-- no hay logo, el menú lateral, el título de la pestaña y los correos; el
-- nombre comercial queda para lo legal (pie con los derechos, datos de la
-- empresa).
--
-- Columna aparte en una migración nueva (y no editando la 000005) porque las
-- bases que ya aplicaron la 000005 no la volverían a correr.
ALTER TABLE company
    ADD COLUMN system_name VARCHAR(100) NOT NULL DEFAULT 'System';
