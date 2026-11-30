# Statmon — guía de montaje, operación y despliegue

Statmon es un binario Go con el dashboard React embebido. PostgreSQL es la fuente de verdad y River
usa la misma base de datos para programar los checks. No hay Redis obligatorio.

El nombre comercial del producto es **Statmon**. Los identificadores técnicos (`statman`,
`STATMAN_*`, rutas del módulo Go y rutas HTTP) se conservan por contrato.

## 1. Arquitectura de ejecución

| Proceso | Responsabilidad |
|---|---|
| `statman serve` | API, auth, scheduler River, status page SSR y SPA embebida |
| PostgreSQL 16 | Datos de monitores, resultados, sesiones, status pages y trabajos River |
| TimescaleDB | Perfil opcional para retención larga de `check_results` |
| Reverse proxy | TLS público y cabeceras de seguridad en producción |

El proceso expone:

- `GET /healthz`: liveness, no depende de PostgreSQL.
- `GET /readyz`: readiness, comprueba PostgreSQL.
- `GET /metrics`: métricas Prometheus.
- `GET /`: dashboard autenticado o status page pública por defecto sin sesión.
- `GET /status/{slug}` y `GET /status/{slug}.json`: status page pública.

## 2. Requisitos

- Docker con Compose para el despliegue de referencia.
- Go 1.23+ y Node.js 22+ con pnpm 12 si se compila desde el repositorio.
- [Task](https://taskfile.dev/) 3, opcional.
- `psql` y `pg_dump` para backups manuales.

## 3. Arranque local con Docker Compose

```bash
cp .env.example .env
```

Genera un secreto real y rellena el bootstrap del primer owner:

```bash
openssl rand -base64 48
```

Edita `.env`:

```env
STATMAN_SESSION_SECRET=<secreto-generado>
STATMAN_SEED_ADMIN_EMAIL=admin@example.com
STATMAN_SEED_ADMIN_PASSWORD=<contraseña-fuerte>
```

Arranca el stack:

```bash
docker compose --env-file .env -f deploy/docker-compose.yml up --build
```

Verifica:

```bash
curl http://localhost:8080/healthz
curl http://localhost:8080/readyz
```

Carga los datos de demostración:

```bash
docker compose --env-file .env -f deploy/docker-compose.yml --profile dev run --rm seed
```

Detén el stack:

```bash
docker compose --env-file .env -f deploy/docker-compose.yml down
```

Si necesitas PostgreSQL o Timescale en el host, los puertos por defecto están enlazados a
`127.0.0.1`. Puedes cambiarlos con `STATMAN_POSTGRES_PORT` y `STATMAN_TIMESCALE_PORT`.

## 4. Arranque local desde el binario

Necesitas un PostgreSQL 16 accesible y las migraciones del repositorio:

```bash
cp .env.example .env
docker compose --env-file .env -f deploy/docker-compose.yml up -d postgres
pnpm --dir apps/web install --frozen-lockfile
pnpm --dir apps/web build
go build -o bin/statman ./apps/server/cmd/statman
set -a
. ./.env
set +a
./bin/statman migrate up
./bin/statman serve
```

`pnpm --dir apps/web build` genera `apps/server/web/dist`, que queda embebido en el binario.
Ejecuta el binario desde la raíz del repositorio para que `db/migrations` esté disponible.

Con Task:

```bash
task dev
task build
task test
task ci
```

## 5. Configuración mínima en producción

La fuente completa de variables es [`.env.example`](../.env.example) y
[`dev/03-contracts.md`](../dev/03-contracts.md). No cambies los nombres de las variables.

| Variable | Producción |
|---|---|
| `STATMAN_ENV` | `production` |
| `STATMAN_DATABASE_URL` | DSN PostgreSQL con TLS |
| `STATMAN_SESSION_SECRET` | Valor aleatorio de al menos 32 bytes |
| `STATMAN_PUBLIC_URL` | URL HTTPS pública, sin barra final |
| `STATMAN_COOKIE_SECURE` | `true` |
| `STATMAN_AUTO_MIGRATE` | `true` durante despliegues normales |
| `STATMAN_SSRF_ALLOW_PRIVATE` | `false` salvo una red privada controlada |
| `STATMAN_SEED_ADMIN_EMAIL` | Vacío |
| `STATMAN_SEED_ADMIN_PASSWORD` | Vacío |

El seed de administrador está prohibido con `STATMAN_ENV=production`. Para crear el primer owner:

1. Arranca una vez en `development` con las dos variables de seed.
2. Comprueba que puedes iniciar sesión.
3. Retira las variables de seed.
4. Reinicia con `STATMAN_ENV=production`.

Termina TLS en un reverse proxy y publica solo el puerto HTTP de Statmon. No expongas PostgreSQL
directamente a Internet.

## 6. Verificación

```bash
go build ./...
go test ./...
go vet ./...
pnpm --dir apps/web build
pnpm --dir apps/web test
pnpm --dir apps/web lint
```

Con Docker disponible:

```bash
go test -tags=integration ./tests/integration/...
pnpm --dir tests/e2e test
```

La suite e2e necesita un servidor en marcha, un owner sembrado y `STATMAN_DATABASE_URL` cuando
arranca el servidor por sí misma. Consulta [`tests/README.md`](../tests/README.md) para las variables
`STATMAN_E2E_*`. Los checks de prueba usan `127.0.0.1`; por eso la suite habilita
`STATMAN_SSRF_ALLOW_PRIVATE=true` de forma aislada. No lo habilites en producción.

## 7. Actualizaciones, migraciones y backups

Las migraciones goose se ejecutan al arrancar cuando `STATMAN_AUTO_MIGRATE=true`. Para actualizar:

```bash
docker compose --env-file .env -f deploy/docker-compose.yml pull
docker compose --env-file .env -f deploy/docker-compose.yml up --build -d
curl http://localhost:8080/readyz
```

Antes de una actualización con cambios de esquema, haz un backup:

```bash
set -a
. ./.env
set +a
pg_dump "$STATMAN_DATABASE_URL" > "statmon-$(date +%Y%m%d-%H%M%S).sql"
```

Para restaurar en una base de datos vacía:

```bash
set -a
. ./.env
set +a
psql "$STATMAN_DATABASE_URL" -f backup.sql
```

Guarda los backups fuera del repositorio y comprueba que el fichero no contiene secretos en claro.

## 8. Despliegue en Render

Render es la opción PaaS más directa porque soporta un servicio Docker de larga duración y
PostgreSQL gestionado. Crea un `render.yaml` en la raíz del repositorio:

```yaml
databases:
  - name: statmon-postgres
    databaseName: statmon
    user: statmon
    plan: starter

services:
  - type: web
    name: statmon
    runtime: docker
    plan: starter
    healthCheckPath: /healthz
    envVars:
      - key: STATMAN_ENV
        value: production
      - key: STATMAN_DATABASE_URL
        fromDatabase:
          name: statmon-postgres
          property: connectionString
      - key: STATMAN_SESSION_SECRET
        generateValue: true
      - key: STATMAN_PUBLIC_URL
        value: https://statmon.onrender.com
      - key: STATMAN_COOKIE_SECURE
        value: "true"
      - key: STATMAN_SSRF_ALLOW_PRIVATE
        value: "false"
      - key: STATMAN_AUTO_MIGRATE
        value: "true"
```

Sustituye `STATMAN_PUBLIC_URL` por tu dominio real. La documentación oficial del formato está en
<https://render.com/docs/blueprint-spec>.

Usa un plan siempre activo. El scheduler River vive dentro del proceso; si el plan suspende el
servicio por inactividad, los checks programados también se detienen.

El primer owner se crea con el procedimiento de arranque en `development` descrito arriba. Después
se retiran las variables de seed y se despliega en `production`.

## 9. CI y CD

La canalización actual en [`.github/workflows/ci.yml`](../.github/workflows/ci.yml) ejecuta lint,
tests unitarios, integración y build del binario y de la imagen Docker en cada push y pull request.

Para publicar automáticamente en Render:

1. Copia el deploy hook del servicio de Render.
2. Crea el secreto de GitHub `RENDER_DEPLOY_HOOK_URL` con ese valor.
3. Añade un job que dependa de los jobs de CI y se ejecute solo en `master`.

```yaml
deploy:
  needs: [lint, test, integration, build]
  if: github.ref == 'refs/heads/master' && github.event_name == 'push'
  runs-on: ubuntu-latest
  steps:
    - name: Trigger Render deploy
      env:
        RENDER_DEPLOY_HOOK_URL: ${{ secrets.RENDER_DEPLOY_HOOK_URL }}
      run: curl --fail --silent --show-error --request POST "$RENDER_DEPLOY_HOOK_URL"
```

Nunca escribas el deploy hook en el repositorio.

## 10. Vercel y Cloudflare

| Plataforma | Encaje con Statmon |
|---|---|
| Vercel | No es un despliegue directo. El runtime Go está en beta, detecta `main.go` en la raíz o `cmd/api`/`cmd/server`, y este repo usa `apps/server/cmd/statman`. Además, Statmon necesita un proceso siempre activo para River; una función serverless no sustituye al scheduler. |
| Cloudflare Workers | No es un despliegue directo. Workers puede conectar a PostgreSQL con Hyperdrive, pero la app usa un pool `pgx` y un scheduler River de larga duración. D1 y Durable Objects son SQLite, no PostgreSQL. |
| Render | Servicio Docker siempre activo más PostgreSQL gestionado: opción recomendada de las tres. |

Referencias oficiales:

- <https://vercel.com/docs/functions/runtimes/go>
- <https://developers.cloudflare.com/workers/databases/connecting-to-databases>
- <https://render.com/docs/blueprint-spec>

Si quieres usar Vercel o Cloudflare, hazlo delante del servicio real: CDN, dominio, TLS, proxy o
Cloudflare Tunnel. La API, el scheduler y la base de datos deben seguir ejecutándose en un entorno
de proceso persistente.

## 11. Resolución de problemas

| Síntoma | Comprobación |
|---|---|
| `/healthz` responde 200 y `/readyz` 503 | PostgreSQL no está accesible o las migraciones no han terminado |
| El arranque falla con error de migración | Revisa `STATMAN_DATABASE_URL`, permisos del usuario y versión de PostgreSQL |
| Login no funciona en producción | El seed está deshabilitado; crea el owner en `development` y reinicia en `production` |
| Un check a IP privada marca error | El SSRF guard está activo por defecto; habilita `STATMAN_SSRF_ALLOW_PRIVATE` solo en una red controlada |
| La UI no muestra el build reciente | Ejecuta `pnpm --dir apps/web build` y reconstruye la imagen Docker |
| El status page no muestra datos | Verifica que la página sea pública y que exista al menos un componente o monitor asociado |
