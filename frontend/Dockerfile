# Imagen de producción del panel.
#
# Dos etapas:
#   1. build: compila Angular en modo producción y calcula los hashes de los
#      scripts en línea de index.html para la CSP.
#   2. final: nginx sin privilegios (usuario 101, puerto 8080) que entrega el
#      panel y pasa /api/ y /uploads/ a la API.
#
# Construir desde la carpeta frontend/:  docker build -t starter-web frontend

# --- 1. Compilación ---
FROM node:24-alpine AS build
WORKDIR /src

# Primero solo package.json y package-lock.json: si no cambian, Docker
# reutiliza la capa de node_modules.
COPY package.json package-lock.json ./
RUN npm ci --no-audit --no-fund

COPY . .
RUN npx ng build --configuration production \
 && node docker/csp-hashes.mjs dist/frontend/browser/index.html > /src/csp-hashes.txt

# --- 2. Imagen final ---
FROM nginxinc/nginx-unprivileged:1.29-alpine

# La imagen corre como usuario 101. Por un momento se vuelve root solo para
# preparar la carpeta donde el script de arranque escribe la configuración.
USER root
RUN mkdir -p /etc/nginx/runtime && chown 101:101 /etc/nginx/runtime \
 && rm -f /etc/nginx/conf.d/default.conf
USER 101

COPY docker/nginx.conf /etc/nginx/conf.d/panel.conf
COPY docker/proxy.inc /etc/nginx/proxy.inc
COPY docker/40-security-headers.sh /docker-entrypoint.d/40-security-headers.sh
COPY --from=build /src/csp-hashes.txt /etc/nginx/csp-hashes.txt
COPY --from=build /src/dist/frontend/browser /usr/share/nginx/html

EXPOSE 8080

HEALTHCHECK --interval=15s --timeout=5s --start-period=10s --retries=3 \
  CMD wget -q --spider http://127.0.0.1:8080/index.html || exit 1
