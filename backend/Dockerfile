# Imagen de producción de la API.
#
# Dos etapas:
#   1. build: compila los binarios con la versión de Go de go.mod.
#   2. final: distroless "static" sin shell ni gestor de paquetes. Solo están los
#      binarios, los certificados raíz (para SMTP con TLS y el captcha) y un
#      usuario sin privilegios. Menos superficie de ataque y unos 20 MB.
#
# Construir desde la carpeta backend/:  docker build -t starter-api backend

# --- 1. Compilación ---
FROM golang:1.26.11-alpine AS build
WORKDIR /src

# Primero solo go.mod y go.sum: si las dependencias no cambian, Docker
# reutiliza esta capa y no las vuelve a descargar en cada compilación.
COPY go.mod go.sum ./
RUN go mod download

COPY . .

# CGO_ENABLED=0: binario estático, no necesita libc en la imagen final.
# -trimpath y -s -w: sin rutas locales ni símbolos de depuración.
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/migrate ./cmd/migrate

# Carpeta de archivos subidos. Se crea aquí con el dueño correcto (65532 es el
# usuario "nonroot" de distroless): al montar un volumen nuevo, Docker copia
# estos permisos y la API puede escribir sin correr como root.
RUN mkdir -p /out/data/storage

# --- 2. Imagen final ---
FROM gcr.io/distroless/static-debian12:nonroot

WORKDIR /app
COPY --from=build /out/api /out/migrate /app/
COPY --from=build --chown=65532:65532 /out/data /data

# Valores propios del contenedor. El resto llega por variables de entorno
# (docker-compose.prod.yml). Las migraciones van dentro del binario.
ENV HTTP_PORT=8080 \
    STORAGE_DIR=/data/storage

USER nonroot:nonroot
EXPOSE 8080
VOLUME ["/data/storage"]

HEALTHCHECK --interval=15s --timeout=5s --start-period=20s --retries=3 \
  CMD ["/app/api", "healthcheck"]

ENTRYPOINT ["/app/api"]
