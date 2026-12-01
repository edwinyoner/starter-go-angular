# starter-go-angular-classic

Plantilla de Winner Systems para arrancar sistemas a medida: **autenticación,
usuarios, roles, permisos y un panel administrativo propio**, listos para
producción. Cada proyecto nuevo de un cliente parte de aquí y se le agregan sus
módulos de negocio.

- **Backend:** Go + Gin, PostgreSQL (sqlc + pgx), migraciones con golang-migrate, JWT, `log/slog`.
- **Frontend:** Angular 22 (standalone, signals, TypeScript estricto), CSS puro con modo oscuro, Angular CDK, Font Awesome.
- **Infraestructura local:** Docker Compose con PostgreSQL y Mailpit (correo de prueba).

## Qué incluye

**Autenticación**
- Login con JWT: token de acceso corto y refresh con rotación, detección de reuso y revocación.
- **Recordarme:** sin marcarlo, la sesión termina al cerrar el navegador; marcado, dura `JWT_REFRESH_REMEMBER_TTL` y el login recuerda el correo y el perfil (rol).
- **Inactividad:** tras 15 minutos sin usar el panel (en ninguna pestaña), la sesión se cierra sola y en silencio, también con Recordarme. Al volver de una PC suspendida o un navegador cerrado pasado ese tiempo, la sesión no se recupera. Se ajusta por proyecto en `IDLE_TIMEOUT_MS` (`frontend/src/app/core/auth/idle.ts`).
- Elección del **rol activo** al ingresar. Los permisos son los del rol activo y se leen en cada petición, así que un cambio se aplica sin volver a entrar.
- **Cambio de perfil sin salir del panel**: quien tiene varios roles elige otro desde la barra superior (con uno solo, se muestra sin desplegable). La API cierra la sesión anterior y abre otra con el rol elegido, con el mismo vencimiento, y lo registra en la auditoría.
- Verificación de correo, recuperación de contraseña, cambio de contraseña y reenvío de credenciales por el administrador.
- Cierre de sesión con motivo (cuenta desactivada o eliminada, contraseña o correo cambiados, rol quitado, sesión vencida). El panel muestra el mensaje que corresponde.
- Límites de intentos por IP en login y en los correos públicos.

**Usuarios, roles y permisos**
- No hay registro público: los usuarios los crea un administrador.
- Papelera (eliminación lógica y restauración) en usuarios y roles.
- Roles dinámicos creados desde el panel. ADMIN es rol del sistema: no se renombra, desactiva ni elimina. Sus permisos sí se editan (solo con ADMIN como rol activo), salvo los de usuarios, roles y permisos, que son fijos para no perder el control del acceso. Nace con todos y el seeder solo le suma los permisos nuevos: no repone los que se le quitaron.
- Protecciones:
  - Nadie cambia su propio estado ni se elimina a sí mismo. Los roles propios solo los cambia quien tiene ADMIN como rol activo, y nunca puede quitarse ADMIN. El correo propio lo cambia cualquiera desde Mi perfil (queda sin verificar y se cierra la sesión).
  - A un ADMIN solo lo administra quien entró con ADMIN.
  - Sin ADMIN activo solo se conceden permisos propios (anti-escalada).
- Permisos de solo lectura, definidos en el código. Las rutas se protegen por **permiso**, nunca por nombre de rol.
- Foto de perfil (JPG, PNG o WebP hasta 2 MB), que solo cambia o quita su dueño desde Mi perfil: se valida el contenido real del archivo, se re-codifica y se le quitan los metadatos EXIF.

**Empresa**
- Una sola empresa por instalación (la base no admite una segunda): razón social, nombre comercial, nombre del sistema, RUC validado con el dígito verificador de SUNAT, eslogan, ubicación (país, departamento, provincia, distrito y domicilio fiscal), contacto, logo y zona horaria.
- El nombre del sistema (por defecto "System") y el logo se usan solos en el login, el menú lateral, el título de la pestaña y los correos; las iniciales se calculan de ese nombre. El nombre comercial queda para lo legal: el pie con los derechos y los datos de la empresa.
- `GET /company/public` entrega solo la marca (sin sesión, para el login); los demás datos piden `company.read` y editarlos `company.update`.
- En el panel: Configuración > Empresa (ver y editar, con las mismas validaciones que la API) y subida del logo. Al guardar, el login, el menú y el título de la pestaña cambian sin recargar.

**Auditoría**
- Tabla `audit_logs`: quién hizo qué, cuándo, con qué perfil y desde qué IP y navegador, con el antes y el después de cada campo que cambió.
- Registra altas, ediciones, eliminaciones y restauraciones de usuarios y roles (con los permisos agregados y quitados), envío de credenciales, cambios del propio perfil, foto y contraseña, cambios de la empresa y del logo, inicios y cierres de sesión, verificación de correo y restablecimiento de contraseña. Los logins fallidos no se registran.
- Cada registro se guarda en la misma transacción que el cambio: no hay cambios sin rastro ni rastros de algo que no pasó. Nunca guarda contraseñas, hashes ni tokens, y guardar sin cambios no deja registro.
- Permanente y de solo lectura: un trigger de la base rechaza cualquier `UPDATE` o `DELETE`, también desde un cliente SQL.
- `GET /audit` con el permiso `audit.read` (filtros por persona, módulo, acción, fechas y registro). En el panel: la vista Auditoría (con el antes -> después desplegable) y el "Historial de cambios" en el detalle de cada usuario y de cada rol.

**Panel**
- Dashboard, usuarios, roles, permisos (por módulo y por rol), empresa, auditoría y mi perfil.
- Menú, botones y rutas filtrados por permiso, y recalculados en vivo: la sesión se sincroniza cada 10 s y al volver a la pestaña.
- Listas y detalles que se refrescan solos cada 5 s, con los filtros guardados en la URL.
- Menú lateral minimizable, modo claro, oscuro o del sistema, y diseño adaptable a celular.

## Estructura

```text
backend/
  cmd/api/            arranque de la API
  cmd/migrate/        migraciones por línea de comandos
  internal/
    app/              cableado de módulos (lo usan main y las pruebas de integración)
    auth/ account/ users/ roles/ permissions/ notify/ seed/
    platform/         configuración, base de datos, JWT, correo, errores, paginación, archivos...
  migrations/         SQL de las migraciones (también es el esquema que lee sqlc)
  queries/            consultas SQL; sqlc genera el código Go en internal/platform/database/db
frontend/
  src/app/
    core/             lo que se carga una sola vez: auth/ (sesión, guards, interceptor, modelos), http/, config/, theme/
    layout/           Shell, menú lateral, barra superior
    shared/           componentes y utilidades reutilizables
    views/            una carpeta por módulo: <modulo>.service.ts, <modulo>.models.ts e index/, show/, create/, edit/
  src/styles/         tokens (colores y modo oscuro), base y componentes
  docker/             nginx del panel y CSP de la imagen de producción
deploy/Caddyfile      HTTPS automático (perfil caddy de docker-compose.prod.yml)
docker-compose.yml        desarrollo: PostgreSQL y Mailpit
docker-compose.prod.yml   producción: PostgreSQL, API, panel y Caddy opcional
```

Cada módulo del backend es una carpeta con `domain.go` (reglas), `service.go`
(casos de uso), `repository.go` (acceso a datos) y `handler.go` (HTTP).

## Arranque local

Requisitos: **Go 1.26**, **Node 24** (`nvm use` toma la versión de `.nvmrc`) y **Docker**.

```bash
# 1. Configuración
cp .env.example .env
```

En `.env`, como mínimo:

- `POSTGRES_PASSWORD`, y la misma clave dentro de `DATABASE_URL`.
- `JWT_SECRET`: generar con `openssl rand -base64 48`.
- `ADMIN_EMAIL` y `ADMIN_PASSWORD` del administrador inicial (de 8 a 72 caracteres, con mayúscula, minúscula, número y uno de `@$!%*?&`).
- Si el puerto 5432 está ocupado, cambiar `POSTGRES_PORT` y el puerto de `DATABASE_URL`.

```bash
# 2. PostgreSQL y Mailpit
make up

# 3. API en http://localhost:8080 (aplica migraciones y crea permisos y ADMIN al arrancar)
make run

# 4. Panel en http://localhost:4200 (en otra terminal)
cd frontend
nvm use
npm install
npm start
```

**Primer ingreso:** el ADMIN inicial nace sin verificar y recibe un correo de
bienvenida con su contraseña (`ADMIN_PASSWORD`) y el enlace para activar la
cuenta. Abre Mailpit en <http://localhost:8025> (o tu bandeja, si configuraste
un SMTP real), sigue el enlace e ingresa al panel. El correo se envía solo
cuando el seeder crea al ADMIN, es decir, con la base vacía. Cambia esa
contraseña desde Mi perfil después de entrar.

En desarrollo, `/design-system` muestra todos los componentes del panel en el
tema actual.

## Comandos

Desde la raíz (`make help` los lista todos):

| Comando | Qué hace |
|---|---|
| `make up` / `make down` | Levanta o detiene PostgreSQL y Mailpit (los datos se conservan) |
| `make run` | API en modo desarrollo |
| `make build` | Compila la API en `backend/bin/api` |
| `make test` | Todas las pruebas del backend (las de integración levantan PostgreSQL con Docker) |
| `make test-unit` | Solo las pruebas unitarias, sin Docker |
| `make migrate-new name=...` | Crea una migración nueva |
| `make migrate-up` / `make migrate-down` | Aplica o revierte migraciones |
| `make sqlc` | Regenera el código Go de las consultas SQL |
| `make vet` / `make fmt` | Análisis estático y formato |
| `make prod-up` / `make prod-up-caddy` | Producción con Docker, sin o con HTTPS automático (ver "Despliegue con Docker") |
| `make prod-down` / `make prod-logs` / `make prod-ps` | Detiene, muestra logs o estado de producción |

Frontend (dentro de `frontend/`): `npm start`, `npm run build`, `npm test`.

## Nuevo proyecto de cliente

1. **Repositorio nuevo, sin el historial de la plantilla:**
   ```bash
   git clone <url-de-esta-plantilla> proyecto-cliente
   cd proyecto-cliente
   rm -rf .git
   git init
   ```
2. **Ruta del módulo Go.** Reemplazar `github.com/edwinyoner/starter-go-angular-classic/backend` por la del proyecto en `go.mod` y en los imports:
   ```bash
   cd backend
   grep -rl 'github.com/edwinyoner/starter-go-angular-classic/backend' --include='*.go' --include=go.mod . \
     | xargs perl -pi -e 's#github.com/edwinyoner/starter-go-angular-classic/backend#github.com/<cuenta>/<proyecto>/backend#g'
   go build ./...
   ```
3. **Marca del panel:**
   - El nombre, el eslogan y el logo salen de la empresa (punto 4), no del código.
   - `frontend/src/app/core/config/brand.ts`: marca de respaldo (si la API no responde al arrancar) y quién desarrolla el sistema ("Desarrollado por ...", visible en el pie solo si la empresa es otra).
   - `frontend/package.json` (`version`): versión que muestra el pie de página.
   - `frontend/src/styles/tokens.css`: colores del bloque "Marca", y su versión en modo oscuro.
   - `frontend/src/index.html`: título inicial de la pestaña.
4. **Empresa:** `COMPANY_LEGAL_NAME`, `COMPANY_TRADE_NAME`, `COMPANY_SYSTEM_NAME` y `COMPANY_TAX_ID` en `.env` para el primer arranque; luego todo se edita en el panel, incluido el logo, que también usan los correos.
5. **Correos** (en `.env`): `MAIL_FROM`, `MAIL_FROM_NAME` y `BRAND_COLOR`. `APP_NAME` es el nombre inicial de la empresa y del remitente; `BRAND_LOGO_URL` solo se usa mientras la empresa no tenga logo.
6. **Identificadores:**
   - `JWT_ISSUER` en `.env`.
   - `name:` en `docker-compose.yml`, para que el contenedor no choque con otro proyecto.
   - Titular en `LICENSE`, si corresponde.
7. **Módulos de negocio:** se agregan con el procedimiento de la sección siguiente.

## Agregar un módulo de negocio

Ejemplo con `productos`:

**Backend**
1. **Permisos.**
   - En `internal/permissions/catalog.go`, agregar `productos.read`, `productos.create`, `productos.update` y `productos.delete`, más `productos.restore` si el módulo tiene papelera.
   - Al reiniciar la API, el seeder los crea y se los concede a ADMIN (solo los nuevos).
2. **Tabla:** `make migrate-new name=create_productos` y escribir el SQL `up` y `down`.
3. **Consultas:** crear `queries/productos.sql` y ejecutar `make sqlc`.
4. **Código del módulo.**
   - Crear `internal/productos/` con `domain.go`, `service.go`, `repository.go` y `handler.go`.
   - Proteger cada ruta con `authz.Require(permissions.ProductosRead)` (y los demás permisos).
5. **Auditoría:** agregar `Audit(ctx, audit.Entry)` al repositorio (como en `internal/users/repository.go`) y, dentro de la transacción de cada cambio, registrar la acción (`producto.create`, `producto.update`...) con `audit.Changes{}.Set(campo, antes, después)`. Solo los campos que se quieran auditar; nunca contraseñas ni tokens.
6. **Cableado:** crear el handler en `internal/app/app.go` y pasarlo a `server.NewRouter` (recibe los módulos como lista).
7. **Pruebas:** agregar las de integración en `internal/app/productos_test.go`.

**Frontend**
1. **Pantallas:** `src/app/views/productos/` con:
   - `productos.models.ts`: las interfaces (solo tipos, sin lógica).
   - `productos.service.ts`: las llamadas HTTP a la API.
   - Una subcarpeta por pantalla del CRUD:
     - `producto-index/`: la lista.
     - `producto-show/`: un registro.
     - `producto-create/`: el alta.
     - `producto-edit/`: la edición.
   - Create y edit son independientes, cada una con su formulario completo; usuarios y roles sirven de modelo.
   - Reglas del panel, si las hay, en `producto-rules.ts`.
   - No se crean carpetas globales por tipo (`services/`, `models/`): cada módulo queda completo en su carpeta, como pide la guía de estilo de Angular.
   - Las de usuarios y roles sirven de modelo: `liveQuery` para el refresco, filtros en la URL, `ConfirmService` y `ToastService`.
2. **Rutas:** en `src/app/app.routes.ts`, envolver cada una con `withPermissions(ruta, 'productos.read')`.
3. **Menú:** agregar la opción en `src/app/layout/nav.ts` con sus permisos.
4. **Vista de permisos:** agregar nombre e ícono del módulo en `src/app/views/permissions/permission-groups.ts`. Si se omite, igual aparece, con un nombre genérico.
5. **Auditoría:** agregar sus acciones, su entidad y sus campos en `src/app/views/audit/audit-labels.ts` para verlos con textos legibles (si se omiten, se ven con el nombre técnico). Para el historial en su detalle: `<app-audit-history entity="productos" [entityId]="p.id" />`.

Convenciones del panel:
- **Botones según la acción:** verde (`#28a745`) para crear, guardar y restaurar; rojo (`#dc3545`) para eliminar; ámbar (`#ffc107`) para editar; turquesa (`#17a2b8`) para ver; gris (`#6c757d`) con ícono de cerrar para cancelar, nunca rojo, para no confundirlo con eliminar (paleta de Bootstrap 4.1). Los colores son los mismos en ambos temas; solo cambian el texto y el ícono: blancos en claro, oscuros en oscuro. El botón principal (azul marino) siempre lleva texto blanco.
- **Colores:** siempre mediante variables de `tokens.css`, nunca fijos, para que el modo oscuro funcione.

## Pruebas

- **Backend:**
  - Unitarias de dominio y plataforma.
  - Integración de servicios y handlers con testcontainers: una base PostgreSQL real por ejecución y un correo falso en memoria.
- **Frontend:** Vitest (`npm test`) para el interceptor, los guards, el refresco en vivo, el selector de permisos y la agrupación de permisos.

## Producción

- `APP_ENV=production`. La API se niega a arrancar si:
  - `JWT_SECRET` es el valor de ejemplo;
  - `MAIL_DRIVER` no es `smtp`;
  - el correo sale sin TLS hacia un servidor remoto;
  - `FRONTEND_URL` o algún origen de `CORS_ALLOWED_ORIGINS` no es `https` o apunta a `localhost`.
- **Protecciones de la API:**
  - Intentos de login limitados por IP (`RATE_LIMIT_LOGIN_PER_MINUTE`) y por cuenta: tras `RATE_LIMIT_LOGIN_FAILURES_PER_ACCOUNT` contraseñas fallidas, esa cuenta queda bloqueada 15 minutos aunque los intentos lleguen desde IPs distintas.
  - Peticiones de más de 1 MB rechazadas con 413 (las fotos y el logo tienen su propio tope de 2 MB).
  - Cabeceras de seguridad en todas las respuestas, incluida HSTS (el navegador usa solo HTTPS).
  - Límite general por IP a toda la API (`RATE_LIMIT_API_PER_MINUTE`, 1200 por minuto). Un usuario con el panel abierto hace unas 20 o 30 por minuto; el margen es para oficinas donde muchos salen por la misma IP.
  - Tope de logins simultáneos (`LOGIN_MAX_CONCURRENT`, por defecto el doble de los núcleos): comprobar una contraseña cuesta CPU a propósito, y así un ataque al login no deja sin servicio a quienes ya están dentro. El excedente recibe 503 `SERVER_BUSY`.
  - Tope de tiempo por consulta en PostgreSQL (`DATABASE_STATEMENT_TIMEOUT`, 10 s).
- **Captcha en el login** (`CAPTCHA_PROVIDER`). Turnstile se muestra en el login ("Verificando..." y luego "Correcto", con el logo de Cloudflare) para dar confianza; en modo Gestionado pide un clic solo al tráfico de riesgo. reCAPTCHA v3 es invisible. La API valida el token con el proveedor antes de comprobar la contraseña: un bot sin token válido recibe 403 `CAPTCHA_FAILED` sin gastar CPU. Si el proveedor no responde, el login se rechaza (503 `CAPTCHA_UNAVAILABLE`) en lugar de dejar pasar sin verificar.
  - **Cloudflare Turnstile** (`turnstile`), gratis y sin límite de uso: en el panel de Cloudflare, Turnstile > Add widget, con el dominio del panel (y `localhost` para desarrollo) y modo "Invisible" o "Managed". Copiar la Site Key a `CAPTCHA_SITE_KEY` y la Secret Key a `CAPTCHA_SECRET_KEY`.
  - La API solo acepta tokens resueltos en los dominios del panel: por defecto el de `FRONTEND_URL`, o los de `CAPTCHA_HOSTNAMES`. Así nadie puede resolver captchas en otra página y usarlos aquí. Los resultados de las claves de prueba se aceptan en desarrollo y se rechazan en producción.
  - **reCAPTCHA de Google Cloud** (`recaptcha`, v3 con puntaje): en Google Cloud, Security > reCAPTCHA > Create key, tipo "Website" con el dominio del panel (sin desafío de casilla). Luego crear una API key restringida a la "reCAPTCHA Enterprise API". `CAPTCHA_SITE_KEY` = la clave del sitio, `CAPTCHA_SECRET_KEY` = la API key, `RECAPTCHA_PROJECT_ID` = el id del proyecto, `RECAPTCHA_MIN_SCORE` = 0.5 (subirlo si pasan bots, bajarlo si se rechaza a personas). Revisar la cuota gratuita vigente en la página de precios de Google.
  - Para probar Turnstile en local sin cuenta: `CAPTCHA_SITE_KEY=1x00000000000000000000AA` y `CAPTCHA_SECRET_KEY=1x0000000000000000000000000000000AA` (claves de prueba de Cloudflare que siempre aprueban; con `2x0000000000000000000000000000000AA` siempre rechaza).
- **HTTPS obligatorio:** la API y el panel se publican solo por HTTPS, con el certificado en el proxy inverso; el puerto HTTP solo redirige a HTTPS.
- **Base de datos:** PostgreSQL no se expone a Internet (en `docker-compose.yml` escucha solo en `127.0.0.1`). Si la base está en otro servidor, usar `sslmode=require` o `verify-full` en `DATABASE_URL`.
- **Cabeceras del panel:** el servidor web que entrega el panel debe enviar estas cabeceras (ejemplo para nginx):

  ```nginx
  add_header Strict-Transport-Security "max-age=31536000; includeSubDomains" always;
  add_header X-Content-Type-Options "nosniff" always;
  add_header X-Frame-Options "DENY" always;
  add_header Referrer-Policy "strict-origin-when-cross-origin" always;
  add_header Content-Security-Policy "default-src 'self'; script-src 'self' <hashes>; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'" always;
  ```

  Con captcha, la CSP debe permitir al proveedor:
  - Turnstile: agregar `https://challenges.cloudflare.com` a `script-src` y añadir `frame-src https://challenges.cloudflare.com`.
  - reCAPTCHA: agregar `https://www.google.com https://www.gstatic.com` a `script-src`, añadir `frame-src https://www.google.com` y agregar `https://www.google.com` a `connect-src`.

  `<hashes>` son los de los dos scripts en línea de `index.html` (evitan el destello del tema y revisan la sesión). Se obtienen tras compilar con:

  ```bash
  python3 -c "import re,hashlib,base64;s=open('frontend/dist/frontend/browser/index.html').read();print(' '.join(\"'sha256-%s'\"%base64.b64encode(hashlib.sha256(m.encode()).digest()).decode() for m in re.findall(r'<script>(.*?)</script>',s,re.S)))"
  ```

  La CSP es la defensa principal contra XSS: los tokens de sesión viven en `localStorage`.
- **Dependencias al día:** antes de cada despliegue, `govulncheck ./...` en `backend/` y `npm audit --omit=dev` en `frontend/`. Actualizar Go cuando salga un parche de seguridad (`go get go@<versión>`).
- **Secretos** (`JWT_SECRET`, `POSTGRES_PASSWORD`, `SMTP_PASSWORD`, `ADMIN_PASSWORD`): se configuran como variables de entorno del servidor. El `.env` nunca se versiona.
- **Despliegue del panel:**
  - El panel se compila con `npm run build` y llama a la API en la ruta relativa `/api/v1`.
  - Se sirve el contenido de `frontend/dist/frontend/browser` y se redirige `/api/` y `/uploads/` a la API, en el mismo dominio.
  - `CORS_ALLOWED_ORIGINS`, `FRONTEND_URL` y `PUBLIC_BASE_URL` deben apuntar a ese dominio.
- **`STORAGE_DIR`:** debe ser una carpeta persistente, porque ahí se guardan las fotos de perfil.
- **Detrás de un proxy inverso** (nginx, balanceador), poner su IP o red en `TRUSTED_PROXIES`, por ejemplo `TRUSTED_PROXIES=10.0.0.5` o `10.0.0.0/24`.
  - Solo a esas IPs se les acepta `X-Forwarded-For` para conocer la IP real del cliente; a cualquier otra se le ignora, así nadie puede inventarse la IP.
  - Sin esa variable, todos los clientes compartirían la IP del proxy y los límites de intentos serían globales: los fallos de uno bloquearían a todos.
  - La API no arranca con un valor inválido ni con un rango que abarque todo Internet (`0.0.0.0/0`).
- **Protección contra ataques masivos (DDoS): Cloudflare delante del dominio.** Ningún código detiene un ataque que satura la red del servidor; hay que absorberlo antes. El plan gratuito de Cloudflare ya incluye protección DDoS sin límite de volumen.
  1. Agregar el dominio en Cloudflare y cambiar sus servidores DNS por los que indica.
  2. Registros del panel y la API con la nube naranja (proxy) activada; SSL/TLS en modo "Full (strict)".
  3. Cerrar el firewall del servidor a todo lo que no venga de los rangos de Cloudflare (https://www.cloudflare.com/ips/): así nadie llega directo a su IP.
  4. Si llega un ataque, activar "Under Attack Mode" mientras dure.
  5. nginx debe tomar la IP real del visitante de Cloudflare y limitar antes de la API:

     ```nginx
     # http { ... }
     # Un set_real_ip_from por cada rango de https://www.cloudflare.com/ips/
     set_real_ip_from 173.245.48.0/20;
     real_ip_header CF-Connecting-IP;
     limit_req_zone $binary_remote_addr zone=api:10m rate=30r/s;
     limit_conn_zone $binary_remote_addr zone=conn:10m;

     # server { ... }
     client_max_body_size 3m;
     location /api/ {
       limit_req zone=api burst=60 nodelay;
       limit_conn conn 30;
       proxy_set_header X-Forwarded-For $remote_addr;
       proxy_pass http://127.0.0.1:8080;
     }
     ```

     Y en la API, `TRUSTED_PROXIES=127.0.0.1` (la IP de nginx).
- **Varias instancias:** los límites de intentos se guardan en memoria. Con varias instancias de la API, cada una cuenta por separado.

## Despliegue con Docker

`docker-compose.prod.yml` levanta todo en un servidor con Docker:

```text
navegador -> [Caddy :443] -> web (nginx) -> /api/ y /uploads/ -> api -> postgres
```

| Servicio | Imagen | Qué hace |
|---|---|---|
| `postgres` | `postgres:18-alpine` | Base de datos. Sin puerto hacia afuera. |
| `api` | `backend/Dockerfile` (distroless, sin shell, usuario sin privilegios) | Migra al arrancar, siembra el ADMIN y atiende la API. Fotos y logo en el volumen `storage`. |
| `web` | `frontend/Dockerfile` (nginx sin privilegios) | Entrega el panel con cabeceras de seguridad y CSP, y pasa `/api/` y `/uploads/` a la API. Límite por IP (30 peticiones por segundo, ráfaga de 60). |
| `caddy` | `caddy:2-alpine` (opcional, perfil `caddy`) | Certificado HTTPS de Let's Encrypt automático y redirección de HTTP a HTTPS. |

**Pasos en el servidor:**

1. Instalar Docker y clonar el repositorio.
2. `cp .env.prod.example .env` y completar los valores. Las contraseñas y claves se generan con los comandos indicados en el archivo. El `.env` nunca se versiona.
3. Elegir cómo se publica el HTTPS:
   - **Con Caddy:** el registro DNS de `DOMAIN` debe apuntar al servidor y los puertos 80 y 443 deben estar abiertos. Luego `make prod-up-caddy`. Caddy pide el certificado solo y lo renueva antes de que venza.
   - **Con otro proxy** (nginx del servidor, balanceador, Cloudflare Tunnel): `make prod-up`. El panel queda en HTTP en `WEB_BIND` (por defecto `127.0.0.1:8080`), y el proxy debe apuntar ahí y enviar `X-Forwarded-For`. Si el proxy está en otra máquina, poner su IP en `REAL_IP_FROM`.
4. Revisar con `make prod-ps` que todo esté `healthy`. El ADMIN recibe sus credenciales por correo.

**Cosas a saber:**

- `DATABASE_URL`, `STORAGE_DIR`, `HTTP_PORT` y `TRUSTED_PROXIES` los fija el compose, no el `.env`.
- La red interna usa la subred `10.250.0.0/24` para que las IPs de confianza sean fijas. Si choca con otra red del servidor, cambiarla en el compose junto con esas IPs.
- **IP real del visitante:** Caddy (o el proxy) la envía en `X-Forwarded-For`. nginx solo la acepta de `REAL_IP_FROM` y la pasa a la API, reemplazando lo que traiga el visitante, así nadie puede inventarse una IP. Con Cloudflare delante de Caddy, poner sus rangos en `CADDY_TRUSTED_PROXIES`.
- **CSP:** la imagen del panel calcula al compilar los hashes de los scripts en línea de `index.html`. Al arrancar agrega los dominios del captcha según `CAPTCHA_PROVIDER`. No hay que tocar nada a mano.
- **Actualizar** a una versión nueva: `git pull` y `make prod-up` (o `make prod-up-caddy`). Las migraciones pendientes se aplican al arrancar la API.
- **Migraciones a mano:** `docker compose -f docker-compose.prod.yml run --rm --entrypoint /app/migrate api version`.
- **Respaldo:** la base con `docker compose -f docker-compose.prod.yml exec postgres pg_dump -U starter starter > respaldo.sql`, y el volumen `starter-classic-prod_storage` (fotos y logo).
- `make prod-down` conserva los datos. `docker compose -f docker-compose.prod.yml down -v` los BORRA (base, fotos y certificados).
- Para varios clientes en un mismo servidor, cambiar `name:` y la subred en el compose de cada uno.

## Licencia

MIT. Ver [LICENSE](LICENSE).
