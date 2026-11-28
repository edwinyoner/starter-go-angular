-- Normaliza texto para búsquedas: minúsculas y sin tildes ("José Núñez" -> "jose nunez").
--
-- Por qué una función propia y no la extensión unaccent: unaccent requiere
-- permisos de superusuario para instalarse, y en bases administradas (RDS,
-- Cloud SQL) no siempre está disponible. translate() es estándar y suficiente
-- para el español. IMMUTABLE permite usarla en índices si alguna lista crece.
CREATE OR REPLACE FUNCTION search_normalize(input TEXT) RETURNS TEXT AS $$
    SELECT translate(lower(coalesce(input, '')),
                     'áàäâãéèëêíìïîóòöôõúùüûñç',
                     'aaaaaeeeeiiiiooooouuuunc');
$$ LANGUAGE sql IMMUTABLE PARALLEL SAFE;
