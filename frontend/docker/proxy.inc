# Paso a la API (servicio "api" de docker-compose.prod.yml).
proxy_pass http://api:8080;
proxy_http_version 1.1;
proxy_set_header Host $host;
# Se REEMPLAZA X-Forwarded-For por la IP real ya resuelta (no se agrega a la
# lista recibida): así nadie puede inventarse una IP para saltar los límites.
proxy_set_header X-Forwarded-For $remote_addr;
proxy_read_timeout 30s;
