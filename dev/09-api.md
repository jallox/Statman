# 09 — API HTTP (agente `api`)

## 1. Misión

Definir y servir el contrato HTTP: `api/openapi.yaml` como fuente de verdad, router, middleware,
handlers, DTOs y código generado. Eres el pegamento entre frontend, auth, scheduler y status page.

## 2. Depende de / bloquea

- **Depende de:** `backend-core` (dominio), `database` (store), `auth`, `scheduler-status`,
  `checkers`.
- **Bloquea a:** `frontend`, `statuspage` (solo rutas públicas), `qa` (contract tests).

## 3. Propiedad (write scope)

```
api/openapi.yaml
api/oapi-codegen.yaml
apps/server/internal/api/**
```

No edites `internal/auth/**`, `internal/scheduler/**`, `internal/status/**`, `pkg/checkers/**`,
`internal/store/**` ni migraciones.

## 4. Entregables

```
api/openapi.yaml
api/oapi-codegen.yaml
apps/server/internal/api/router.go
apps/server/internal/api/middleware.go
apps/server/internal/api/errors.go
apps/server/internal/api/dto.go
apps/server/internal/api/monitors.go
apps/server/internal/api/groups.go
apps/server/internal/api/statuspages.go
apps/server/internal/api/users.go
apps/server/internal/api/tokens.go
apps/server/internal/api/audit.go
apps/server/internal/api/settings.go
apps/server/internal/api/monitor_types.go
apps/server/internal/api/sse.go
apps/server/internal/api/oapi/**        # generado
apps/server/internal/api/*_test.go
```

## 5. OpenAPI (Wave 0)

- OpenAPI **3.1** completo para todos los endpoints de `03-contracts.md` §6.
- Schemas con `snake_case`, `format: uuid`, `format: date-time`, `nullable` correcto.
- Seguridad: `sessionCookie` y `bearerAuth`; permisos documentados en `description` y `x-permission`.
- Errores RFC 7807 como schema `Problem`.
- Paginación estándar `Paginated<T>`.
- `GET /monitor-types` devuelve `{ "items": [Descriptor] }`.
- Incluye ejemplos para login, monitor HTTP y status page.
- Genera con:

```yaml
# api/oapi-codegen.yaml
package: oapi
output: apps/server/internal/api/oapi/api.gen.go
generate:
  chi-server: true
  models: true
  embedded-spec: true
```

Comando: `oapi-codegen -config api/oapi-codegen.yaml api/openapi.yaml`.
El archivo generado **no se edita**.

## 6. Router y middleware

Orden del chain:

```
RequestID → RealIP → Recoverer → AccessLog → SecurityHeaders → CORS
→ RateLimit → Auth.Middleware → CSRF (mutaciones cookie) → RequirePermission → Handler
```

- `router.go` monta:
  - `/healthz`, `/readyz`, `/metrics` (desde `platform`).
  - `/api/v1/auth/*` → `auth.NewHandler(...)`.
  - resto de `/api/v1/*` con permisos.
  - `/status/*` y `/api/public/*` → `statuspage.Handler`.
  - SPA fallback con `web.FS` para rutas no-API (solo GET, `Accept: text/html`).
- No dupliques lógica de auth: usa `auth.Middleware` y `auth.RequirePermission`.
- CORS solo si `STATMAN_CORS_ALLOWED_ORIGINS` no está vacío; nunca `*` con credenciales.
- Body limit 1 MiB; JSON estricto (`DisallowUnknownFields` opcional, documenta).

## 7. Handlers y DTOs

- Handlers finos: parsear → validar → llamar servicio/repositorio → mapear DTO.
- DTOs separados de entidades de dominio; nunca serializar `PasswordHash`, `TokenHash`, `CSRFHash`.
- Monitores:
  - Validar `type` contra registry y `config` con `Checker.Validate`.
  - Defaults: `interval_seconds=60`, `timeout_ms=10000`, `failure_threshold=3`,
    `recovery_threshold=1`, `enabled=true`.
  - `POST /monitors` y `PATCH` devuelven el monitor con `state` incluido (o `state` en GET).
  - `POST /monitors/{id}/check` llama `scheduler.RunOnce`.
  - `GET /monitors/{id}/results` valida rango (`from`/`to`, default últimas 24h) y cursor.
  - `GET /monitors/{id}/uptime?days=90` valida 1..365.
- Grupos, status pages, componentes, usuarios, roles, tokens, auditoría y settings según contrato.
- Usuarios: normalizar email a minúsculas; no permitir borrar el último owner (usa helper de `auth`).
- API tokens: el POST devuelve el token en claro una sola vez.
- `GET /monitor-types` lee `checkers.Registry.Descriptors()`.
- Toda mutación de escritura registra `audit_logs` con actor, acción, recurso e IP.

## 8. Errores

- `errors.go` centraliza `WriteProblem(w, r, err)` y mapea `domain.Err*` a HTTP/RFC 7807.
- Nunca filtrar errores internos (SQL, rutas, stack). Loguea el detalle, devuelve mensaje genérico.
- Validación: mensaje por campo en `detail` o `errors` extra.

## 9. SSE (opcional MVP)

- `GET /api/v1/events` con `text/event-stream`, heartbeat cada 20s, cierre limpio al cancelar.
- Fuente de eventos: interfaz `StatusChangePublisher` + un `EventBus` interno (si `scheduler-status`
  no lo provee, implementa un bus en `api` y avisa en `STATUS.md`).
- Si no hay bus en MVP, responde 501 documentado y deja el endpoint en OpenAPI como opcional.

## 10. Contract tests

- Test que carga `api/openapi.yaml` y valida:
  - Todas las rutas registradas existen en el spec y viceversa.
  - Los schemas de request/response compilan.
  - Cada endpoint protegido devuelve 401 sin auth y 403 sin permiso.
- Tests de handlers con repositorios fake (sin DB) y con `httptest`.

## 11. Tests y Done

- [ ] `go build ./...` y `go test ./...` verdes.
- [ ] `oapi-codegen` reproducible (sin diff al regenerar).
- [ ] Auth 401/403, validación 422, not found 404, conflicto 409, rate limit 429.
- [ ] Paginación por cursor correcta en monitores, resultados, usuarios y auditoría.
- [ ] Nunca se filtran campos sensibles.
- [ ] Fila actualizada en `STATUS.md` con handoff para `frontend`, `statuspage` y `qa`.
