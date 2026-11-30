# Comandos frecuentes del proyecto. Ejecutar desde la raíz del repositorio.
# Ver todos:  make help

BACKEND := backend
PROD := docker compose -f docker-compose.prod.yml

.PHONY: help up down logs run build migrate-up migrate-down migrate-version migrate-new sqlc test test-unit vet fmt tidy prod-build prod-up prod-up-caddy prod-down prod-logs prod-ps

help: ## Muestra esta ayuda
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-18s %s\n", $$1, $$2}'

up: ## Levanta PostgreSQL y Mailpit
	docker compose up -d

down: ## Detiene PostgreSQL y Mailpit (conserva los datos)
	docker compose down

logs: ## Muestra los logs de la infraestructura
	docker compose logs -f

run: ## Ejecuta la API en modo desarrollo
	cd $(BACKEND) && go run ./cmd/api

build: ## Compila la API en backend/bin/api
	cd $(BACKEND) && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/api ./cmd/api

migrate-up: ## Aplica las migraciones pendientes
	cd $(BACKEND) && go run ./cmd/migrate up

migrate-down: ## Revierte la última migración (o n=3 para revertir 3)
	cd $(BACKEND) && go run ./cmd/migrate down $(or $(n),1)

migrate-version: ## Muestra la versión de migración actual
	cd $(BACKEND) && go run ./cmd/migrate version

migrate-new: ## Crea una migración nueva: make migrate-new name=create_users
	@test -n "$(name)" || (echo "uso: make migrate-new name=descripcion" && exit 1)
	cd $(BACKEND) && go run ./cmd/migrate new $(name)

sqlc: ## Genera el código Go de las consultas SQL
	cd $(BACKEND) && go tool sqlc generate

test: ## Ejecuta todas las pruebas (las de integración necesitan Docker)
	cd $(BACKEND) && go test ./...

test-unit: ## Ejecuta solo las pruebas unitarias (rápidas, sin Docker)
	cd $(BACKEND) && go test -short ./...

vet: ## Análisis estático
	cd $(BACKEND) && go vet ./...

fmt: ## Formatea el código
	cd $(BACKEND) && gofmt -w .

tidy: ## Ordena go.mod y go.sum
	cd $(BACKEND) && go mod tidy

# --- Producción con Docker (docker-compose.prod.yml, lee el .env de la raíz) ---

prod-build: ## Construye las imágenes de la API y el panel
	$(PROD) build

prod-up: ## Levanta producción sin Caddy (panel en WEB_BIND, HTTPS en otro proxy)
	$(PROD) up -d --build

prod-up-caddy: ## Levanta producción con Caddy (HTTPS automático para DOMAIN)
	$(PROD) --profile caddy up -d --build

prod-down: ## Detiene producción (conserva base, fotos y certificados)
	$(PROD) --profile caddy down

prod-logs: ## Muestra los logs de producción
	$(PROD) --profile caddy logs -f

prod-ps: ## Estado de los contenedores de producción
	$(PROD) --profile caddy ps
