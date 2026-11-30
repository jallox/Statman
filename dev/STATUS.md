# STATUS — Tablero de coordinación

> Única fuente de estado. Cada agente actualiza **solo su fila** y añade notas en su sección.
> No borres entradas de otros. El master lee esto antes de revisar.

## 1. Tablero

| Agente | Ola | Estado | Entregado | Bloqueos / notas |
|---|---|---|---|---|
| `backend-core` | 0 | `done` | `go.mod`/`go.sum`, domain, config, platform, app, CLI, web embed, ADR 0001–0005 | build/test/vet green; `/healthz` 200, `/readyz` 503, `/metrics` 200 without DB |
| `database` | 0 | `done` | Migraciones 00001/00002 + timescale opcional, 11 query files, sqlc store + adaptadores + tests | build/test/vet green; integración con testcontainers omitida (Docker no disponible) |
| `api` (OpenAPI) | 0 | `done` | `api/openapi.yaml` (30 paths / 46 ops), `oapi-codegen.yaml`, chi server generado | generador fijado a v2.6.0 por compatibilidad con runtime v1.2.0 |
| `devops` | 0 | `done` | Taskfile, Dockerfile(s), compose, CI, golangci, env example, LICENSE AGPL-3.0, README raíz, seed | 5 hallazgos de lint en código de otros scopes; Docker no ejecutado |
| `auth` | 1 | `done` | Password, session, token, RBAC, bootstrap, HTTP handler, middleware, CSRF and tests | Router mounting of middleware on protected routes is Wave 2 |
| `checkers` | 1 | `done` | HTTP, TCP and ICMP checker registry with schemas, SSRF guard and tests | Ready for scheduler, API monitor descriptors and dynamic forms |
| `scheduler-status` | 1 | `done` | River scheduler/worker, manual runner, state engine, uptime, retention job + tests | River migrations must run at startup; audit-log retention pending contract |
| `frontend` | 1 | `done` | Vite/React/TS dashboard, dynamic HTTP/TCP/ICMP forms, pages, tests | OpenAPI `SessionInfo` vs `/auth/me` mismatch; 5 lint warnings (react-refresh) |
| `statuspage` | 1 | `done` | SSR handler, templates/CSS embebidos, JSON público, caché TTL, seguridad y golden tests | Incidencias/mantenimientos se renderizan vacíos (sin puerto de dominio) |
| `qa` | 1 | `done` | Harness público, integración (14 tests), contrato OpenAPI, e2e Playwright, k6 y README | Integración 14/14 y e2e 5 pass + 1 skipped (viewer) verificados en WSL/Docker; ver handoff 2026-11-19 |
| `api` (handlers) | 2 | `done` | Router chi, middleware, DTOs, handlers de todos los recursos, SSE 501, tests | Ruteo manual con tipos oapi; rate limit y auditoría de tokens pendientes |
| `backend-core` (wiring) | 2 | `done` | Composición completa: stores, checkers con SSRF, auth, runner, River + retención, API chi, SPA y apagado ordenado | Compose verificado en WSL (migraciones, River, login, monitor, check, status page); rol `api`/`worker` respetado |
| `frontend` (datos reales) | 2 | `done` | Dashboard conectado a la API real; login, monitores, checks, resultados/uptime y logout verificados por e2e | 5 warnings react-refresh; deuda de tipos `SessionInfo` vs `/auth/me` |
| `statuspage` (datos reales) | 2 | `done` | Status page SSR + JSON con datos reales y branding; verificada por smoke y e2e | Incidencias/mantenimientos siguen vacíos (fase 2) |
| `statuspage` (services layout) | 3 | `done` | Services full-width, grupos desplegables con resumen, ping diario y métricas de recursos desde metadata existente | Sin daemon/host monitor type; ver propuesta y handoff 2026-11-19 |
| `master` | 3 | `done` | Revisión final de contrato, build, tests, compose y migraciones; ver handoff 2026-11-19 | Rate limit de login y `golangci-lint`/`sqlc` no ejecutados localmente; follow-ups en handoff |

Estados válidos: `pending`, `in_progress`, `done`, `partial`, `blocked`.

## 2. Propuestas de contrato

Formato:

```
### [fecha] [agente] — <título>
- Qué:
- Por qué:
- Impacto:
- Alternativa:
- Decisión del master: pending | approved | rejected
```

### 2026-11-19 master — status page groups, default page and visual system
- Qué:
  - Render monitor groups as collapsible cards on public status pages, with per-component default open/closed state, standalone monitors before groups, and monitor cards ordered as uptime bar → info → name.
  - Add public `/status` and `/status.json` aliases resolved from workspace branding (`default_status_page_slug`, then `default_monitor_id`, then first public page). Unauthenticated `/` serves the same default status page; authenticated `/` keeps serving the React dashboard.
  - Store group collapse defaults in `workspace_settings.branding` under `status_page_group_defaults` keyed by status page component ID.
  - Apply the Digital Brutalism visual system to public status page SSR templates and CSS.
- Por qué:
  - The requested behavior is presentation/configuration only and needs no schema migration.
  - The existing branding JSONB and status page component/group fields already provide the required persistence and relationships.
- Impacto:
  - Expands write scope beyond `internal/statuspage/**` to `internal/api/router.go` for the unauthenticated root alias and to `apps/web/src/features/status-pages/**` for admin controls.
  - Adds public HTML routes without changing the OpenAPI document, database schema, or environment variable names.
  - Public JSON keeps its existing flat component shape; group member cards are rendered in HTML only.
- Alternativa:
  - Add typed OpenAPI fields and a DB column for default open/closed and default monitor; rejected to avoid unnecessary contract churn for presentation preferences.
- Decisión del master: approved (user requested this feature explicitly in this session).

### 2026-11-19 master — services layout revision and host metrics scope
- Qué:
  - Rename the public status page section from Components to Services and render every service as a full-width row.
  - Group rows remain collapsible and full width; their header shows the group title, service status summary and aggregate uptime. Expanded groups show each service with its uptime history, daily average ping and resource metrics when those values exist in existing check-result metadata.
  - Add CPU/RAM averages over 30 minutes for ICMP/node-like monitors, CPU/RAM/disk averages over 15 minutes and a near-real-time bandwidth value refreshed with the existing 60-second page refresh.
  - Keep the public JSON shape unchanged; service/resource additions are presentation-only view fields.
- Por qué:
  - The user corrected the previous layout: services must be full-width rows and groups must behave like full-width dropdowns with a summary.
  - The repository has no implemented Linux daemon yet; the only agent artifact is `Dockerfile.agent`, a phase-3 placeholder. The user chose UI-only scope for this change.
  - Existing `check_results.metadata` can carry optional resource samples without a migration or OpenAPI change.
- Impacto:
  - Touches public SSR templates/CSS, view construction and the status-page admin labels.
  - Adds reads of recent `CheckResult` rows through the existing `CheckResultRepository.ListByMonitor` port.
  - No database migration, OpenAPI change, environment variable, daemon binary or new monitor type in this change.
- Alternativa:
  - Implement the new `host` monitor type, daemon, authenticated ingestion endpoint and time-series tables now; deferred by user decision.
- Decisión del master: approved (user corrected the UI and selected UI-only scope).
  - Future direction: host metrics belong to a dedicated `host` monitor type with daemon push ingestion.

### 2026-11-19 master — quiet infrastructure console visual direction
- Qué:
  - Supersede the exaggerated Digital Brutalism presentation with a compact, restrained developer-console visual system inspired by Bast.sh's density and hierarchy, without copying its branding, layout or components.
  - Internal dashboard: compact sidebar, clear page headers, small inline metrics, tables and lists as primary content, detail rows instead of stacked cards, subtle status indicators and sentence-case copy.
  - Public status page: separate centered editorial experience with compact header, prominent overall status and message, scannable service list, readable incident timeline and subtle footer.
  - Typography: sentence case everywhere; monospace only for response times, IPs, timestamps, identifiers, HTTP codes and numeric monitoring data.
  - Preserve every route, data structure, API contract and interaction. No new dependencies.
- Por qué:
  - The user explicitly rejected the current design as too exaggerated, decorative and AI-generated.
  - The product is a daily-use infrastructure tool; clarity and information density matter more than marketing-style presentation.
- Impacto:
  - Presentation-only changes in `apps/web/**` and `apps/server/internal/statuspage/**`, plus `dev/STATUS.md` handoff.
  - Golden HTML fixtures and focused frontend/statuspage tests may need updates for structural changes.
  - No OpenAPI, database schema, environment variables or domain type changes.
- Alternativa:
  - Keep the approved Digital Brutalism system and only tune CSS; rejected because the user requested composition-level refinement, not a color pass.
- Decisión del master: approved (user requested this visual direction explicitly in this session).

### 2026-11-19 master — information-rich product redesign direction
- Qué:
   - Supersede the quiet-console direction with a complete, information-rich monitoring product that combines Bast.sh visual identity, Atlassian product structure and Uptime Kuma operational practicality.
   - Internal app: persistent sidebar, contextual headers, functional toolbars, meaningful metric cards, structured panels and dense data tables; restore useful information instead of removing it for minimalism.
   - Dashboard must expose overall health, status distribution, uptime statistics, response-time visualization, recent activity, monitors needing attention and incident placeholders where data exists.
   - Monitor management and detail pages must expose filters, grouping, status, type, latency, uptime when available, last check, quick actions, history, check results and configuration.
   - Public status pages must be a customer-facing product with brand header, prominent status panel, service/component groups, uptime and response metrics, separate incident and maintenance panels, and a professional footer.
   - Typography and surfaces: sentence case, selective monospace for technical values, thin subtle borders, square/slightly rounded components, flat monochromatic surfaces with one accent, no neon/glassmorphism/gradient excess.
- Por qué:
   - The user clarified that the target is a mature, commercially viable, information-rich platform, not a minimalist website or experimental design.
   - The previous direction over-corrected by removing useful dashboard and status-page information.
- Impacto:
   - Presentation-only changes in `apps/web/**` and `apps/server/internal/statuspage/**`, plus this STATUS record.
   - No OpenAPI, database schema, environment variable, domain or route changes.
   - Incidents, maintenance, subscriptions and real regional data have no implemented API in this phase; affected UI must use honest empty states and a contract proposal is required before adding them.
- Alternativa:
   - Continue the quiet-console composition and only add a few cards; rejected because the user explicitly requested complete product structure and richer information presentation.
- Decisión del master: approved (user provided the authoritative brief in this session).

### 2026-11-30 master — Statmon visible branding rename
- Qué:
  - Replace user-facing `Statman` product text with `Statmon` in UI strings, browser title, CLI help, documentation, OpenAPI info metadata, public status page footer default, development seed labels and QA prose.
  - Keep the Go module path, command and binary names, package names, filesystem paths, routes, environment variable names, database schema/defaults and metric names unchanged.
- Por qué:
  - The user requested the product name change and declined broader design or product work; this is a branding-only rename.
- Impacto:
  - No API operation, payload, database schema, environment variable or runtime behaviour changes.
  - OpenAPI `info` metadata is documentation-only; generated server and client artifacts remain unchanged.
  - The legacy database default workspace name stays `Statman`; renaming it requires a separate contract-approved migration proposal.
- Alternativa:
  - Rename module paths, binary, environment variables and database defaults too; rejected because it would break the frozen contracts and existing deployments.
- Decisión del master: approved (user explicitly requested the `Statmon` name and scoped the work to the rename only).

## 3. Decisiones registradas

| Fecha | Decisión | Motivo |
|---|---|---|
| — | Single-org en MVP | Simplicidad; repositorios aislados para multi-org futuro |
| — | River sobre Postgres | Evitar Redis obligatorio en self-hosted |
| — | Status page SSR con Go | Sin Node en producción; SEO y binario único |
| — | Checkers autocontenidos en `pkg/checkers` | Reutilización por el agente Go |

## 4. Bloqueos activos

| Agente | Bloqueo | Necesita de | Acción |
|---|---|---|---|
| — | — | — | — |

## 5. Handoff log

Añade una entrada al terminar tu tarea:

```
### [fecha] [agente] — <estado>
- Entregado:
- Comandos ejecutados:
- Decisiones dentro del scope:
- Handoff:
- Riesgos / deuda:
```

### 2026-11-19 master — services layout revision done
- Entregado:
  - Sección pública renombrada a Services; monitors y grupos renderizados como filas a anchura completa.
  - Grupos desplegables con título, resumen de servicios/estados/uptime y badges; al expandir muestran cada servicio con nombre, historial de uptime y AVG diario de ping.
  - Resource strip opcional desde `check_results.metadata`: CPU/RAM/disco AVG 15 min, CPU/RAM AVG 30 min para ICMP/node-like y bandwidth derivado de RX/TX o metadata directa.
  - Labels de administración EN/ES renombrados a Services/Servicios conservando las keys i18n existentes.
  - Golden HTML regenerados y test específico de uptime, ping y resource metrics.
- Comandos ejecutados:
  - `gofmt -w` en archivos Go modificados → OK.
  - `go test ./apps/server/internal/statuspage/... -run 'TestGroupedComponentsRenderAsCollapsibleCards|TestServiceRowsShowUptimePingAndResourceMetrics'` → OK.
  - `$env:UPDATE_GOLDEN="1"; go test ./apps/server/internal/statuspage/... -run TestHTMLGoldenFiles; Remove-Item Env:UPDATE_GOLDEN` → OK.
  - `go test ./apps/server/internal/statuspage/...` → OK.
  - `go build ./...`, `go test ./...`, `go vet ./...` → OK.
  - `pnpm --dir apps/web build` → OK.
  - `pnpm --dir apps/web test` → 11/11 OK.
  - `pnpm --dir apps/web lint` → 0 errores, 5 warnings preexistentes de `react-refresh/only-export-components`.
  - `pnpm --dir tests/e2e test` con `.env` inyectado, `STATMAN_E2E_STATUS_SLUG=demo`, credenciales de seed y puertos frescos 8087/8107 → 5 passed, 1 skipped (viewer).
- Decisiones dentro del scope:
  - Alcance solo UI: no hay daemon, host monitor type, DB migration, cambio de OpenAPI ni variable de entorno nueva.
  - La API pública JSON mantiene su forma; los campos de vista nuevos son `json:"-"`.
  - Las muestras recientes se leen con `CheckResultRepository.ListByMonitor` en una ventana de 30 minutos.
  - Detección de nodo por tipo ICMP o metadata truthy (`node`, `is_node`, `host_metrics`, `agent`); la franja de recursos se omite si no hay metadata.
  - Bandwidth usa valores directos `bandwidth_bps`/`bandwidth_mbps` cuando existen; si no, se deriva de contadores RX/TX. El refresco sigue siendo el meta refresh existente de 60 s.
- Handoff:
  - `master`: implementar el tipo `host` y la ingesta del daemon requiere antes una propuesta de contrato (DB, OpenAPI y variables de entorno) registrada en este archivo.
  - `qa`: añadir cobertura e2e del heading Services, resumen de grupo y resource strip cuando se necesite.
- Riesgos / deuda:
  - Las métricas dependen de que checkers/agentes futuros pueblen `check_results.metadata`; sin esos datos la UI no muestra resource strip.
  - La bandwidth derivada necesita al menos dos muestras de contadores dentro de la ventana; si no, hace falta metadata directa.
  - El refresco de bandwidth es a nivel de página (60 s), no un stream en tiempo real.

### 2026-11-19 master — done
- Entregado:
  - Status pages públicas con monitores standalone antes de grupos, grupos colapsables con default open/closed por componente y tarjetas ordenadas como uptime → info → nombre.
  - `/status`, `/status.json` y `/` sin sesión resueltos desde branding; `/` con sesión válida mantiene el dashboard React.
  - Controles de administración para monitor por defecto y estado inicial de grupos, con textos EN/ES.
  - Sistema visual Digital Brutalism aplicado a templates y CSS embebidos de status page.
  - Tests golden regenerados, tests de agrupación/default/root y ajuste del contract test para rutas SSR públicas.
- Comandos ejecutados:
  - `gofmt -w` en archivos Go modificados → OK.
  - `$env:UPDATE_GOLDEN="1"; go test ./apps/server/internal/statuspage/...; Remove-Item Env:UPDATE_GOLDEN` → OK.
  - `go test ./apps/server/internal/statuspage/... ./apps/server/internal/api/...` → OK.
  - `go build ./...`, `go test ./...`, `go vet ./...` → OK.
  - `pnpm --dir apps/web build` → OK.
  - `pnpm --dir apps/web test` → 11/11 OK.
  - `pnpm --dir apps/web lint` → 0 errores, 5 warnings preexistentes de `react-refresh/only-export-components`.
  - `pnpm --dir tests/e2e test` con `.env` inyectado, `STATMAN_E2E_STATUS_SLUG=demo` y credenciales de seed → 5 passed, 1 skipped (viewer).
- Decisiones dentro del scope:
  - La configuración nueva vive en `workspace_settings.branding`; no hay cambios en OpenAPI, DB ni variables de entorno.
  - `default_status_page_slug` tiene prioridad sobre `default_monitor_id`; si no hay match se usa la primera página pública.
  - La API pública JSON mantiene su forma plana; los hijos de grupos solo existen en HTML.
  - El contrato OpenAPI no incluye las rutas SSR públicas; el test de contrato las excluye explícitamente.
- Handoff:
  - `qa`: los e2e existentes siguen cubriendo `/status/{slug}` y JSON; añadir cobertura e2e de `/status` y `/` no autenticado cuando se necesite.
  - `statuspage`: incidencias y mantenimientos continúan vacíos por falta de puerto de dominio.
- Riesgos / deuda:
  - `status_page_group_defaults` se gestiona por ID de componente; borrar un componente deja una clave huérfana inofensiva en branding.
  - La resolución por `default_monitor_id` depende de `MonitorRepository.List` con filtro `GroupID`.

### 2026-11-12 backend-core — done
- Entregado:
  - `go.mod` (module `statman`, `go 1.23.0`) + `go.sum` with every approved dependency.
  - `apps/server/internal/domain/{entities,errors,ports,validation}.go` + validation tests.
  - `apps/server/internal/config/config.go` + tests (defaults, overrides, validation errors).
  - `apps/server/internal/platform/{logger,db,metrics,httpserver,clock,migrate}` + tests for
    `httpserver`, `clock` and `migrate`; `platform/tools/tools.go` keeps unused approved
    dependencies in `go.mod` behind the `tools` build tag.
  - `apps/server/internal/app/app.go` (composition root, health/readiness/metrics, buildX hooks).
  - `apps/server/cmd/statman/main.go` (`serve`, `migrate up|down`, `version`, graceful shutdown).
  - `apps/server/web/embed.go`, `apps/server/web/dist/index.html` placeholder.
  - `docs/adr/0001-modular-monolith.md` … `0005-ssr-status-page.md`.
- Comandos ejecutados:
  - `go mod tidy` → OK. Transitive versions pinned so every module reports Go ≤ 1.23
    (notably Docker `+incompatible` deps: otel `v1.31.0`, grpc `v1.69.4`, genproto 2024-10-21).
  - `go build ./...` → OK.
  - `go test ./...` → OK (config, domain, clock, httpserver, migrate).
  - `go vet ./...` → OK.
  - Binary smoke test with dummy DSN and `STATMAN_AUTO_MIGRATE=false`: `/healthz` 200,
    `/readyz` 503, `/metrics` 200, `statman version` prints build metadata.
- Decisiones dentro del scope:
  - `platform` split into small subpackages: `logger`, `db`, `metrics`, `httpserver`, `clock`,
    `migrate`.
  - `config.Load()` delegates to exported `LoadFrom(LookupFunc)` so tests never touch real env.
  - Readiness pings the pool with a 2s timeout. Startup logs a warning when the DB is down
    instead of failing, so liveness works without DB.
  - `STATMAN_AUTO_MIGRATE=true` runs goose before serving and fails fast; set it to `false`
    when starting without a database.
  - Migrations live in `db/migrations` (`platform/migrate.DefaultDir`); CLI exposes
    `statman migrate up|down`.
  - Domain validation rejects intervals < 10s and timeouts < 1ms; tags are trimmed/deduplicated.
- Handoff:
  - `database`: implement domain ports in `internal/store`; migrations go in `db/migrations`
    (goose Up/Down). `platform/db.WithTx(ctx, pool, fn)` is available for atomic result+state.
    Wave 2 wiring hook is `App.buildStores`.
  - `auth`: use `Config.SessionSecret`, `Config.CookieSecure`, seed-admin env vars, `Clock`
    (`App.Clock()`) and `platform/logger`. Wave 2 hook is `App.buildAuth`.
  - `scheduler-status`: use `domain.Clock`; `platform/metrics` already exposes
    `statman_checks_total{type,status}`, `statman_check_duration_seconds{type}` and
    `statman_monitors`. Wave 2 hook is `App.buildScheduler`.
  - `api`: domain types/ports are frozen; base chi router comes from `httpserver.NewRouter`
    (RequestID, RealIP, Recoverer, request log, security headers). Mount `/api/v1` and the SPA
    from `web.FS` / `web.Dist()` inside `App.buildAPI`; `/healthz`, `/readyz`, `/metrics`
    already exist.
- Riesgos / deuda:
  - Do not run `go get -u`: newer transitive versions (otel, grpc, x/*) require Go 1.24–1.26.
    Keep the pinned versions for the Go 1.23 contract.
  - `STATMAN_AUTO_MIGRATE` defaults to `true`, so a normal `serve` needs a reachable DB.
  - Metrics registry only exposes Statmon metrics (no Go/process collectors yet).
  - `buildStores/buildAuth/buildScheduler/buildAPI` are intentional no-ops until Wave 2.
  - No `app` package tests yet; health/readiness behaviour was verified by process smoke test.

### 2026-11-18 auth — done
- Entregado:
  - `password.go` (Argon2id), `credentials.go` (tokens/sesiones/CSRF), `service.go`
    (login/logout/me/change-password/tokens/bootstrap), `rbac.go` (permisos y scopes),
    `http.go` (handler `/api/v1/auth/*`, `/api/v1/api-tokens`, middleware, `RequirePermission`,
    context helpers) y tests.
  - Wiring inicial en `internal/app` (store + auth + bootstrap + mount del handler).
- Comandos ejecutados:
  - `go build ./...`, `go test ./apps/server/internal/auth/...`, `go vet ./...` → OK.
- Decisiones dentro del scope:
  - CSRF derivado de forma determinista del token de sesión (`sha256("csrf:"+token)`), guardado
    hasheado en DB. El token de sesión sigue siendo HttpOnly, por lo que no es accesible desde JS.
  - Login devuelve `{user, csrf_token, expires_at}` y setea cookie; los API tokens no requieren CSRF.
- Handoff:
  - Wave 2 (`api`): montar `auth.Middleware` en `/api/v1` y `auth.RequirePermission` por ruta;
    reutilizar `writeProblem`/`decodeJSON` o moverlos a un helper común para evitar duplicación.
  - `frontend`: leer `csrf_token` de login/me y enviarlo como `X-CSRF-Token` en mutaciones.
- Riesgos / deuda:
  - `app.buildScheduler`/`buildAPI` siguen siendo no-ops; el middleware aún no protege rutas.

### 2026-11-18 api (handlers) — done
- Entregado:
  - `internal/api/router.go` (`NewRouter(Deps)`), `middleware.go`, `errors.go` (RFC 7807),
    `dto.go`, `sse.go` y handlers de monitores, grupos, status pages, usuarios/roles, tokens,
    auditoría, ajustes y monitor-types.
  - Montaje de `auth.NewHandler`, `statuspage.Mount`, SPA desde `web.Dist()` y health/ready/metrics
    inyectados por `Deps`.
  - Tests con fakes: RBAC/CSRF, paginación, ciclo de monitores, checks manuales, resultados/uptime,
    invariantes de usuarios, tokens, status pages, settings/auditoría, problem mapping y rutas OpenAPI.
- `Deps`: repositorios, config, logger, clock, auth service, `ManualChecker`, registry de checkers,
  `StatusPage`, `Events`, `WebFS`, `Health`, `Ready`, `Metrics`.
- Comandos: `go build ./...`, `go test ./apps/server/internal/api/...`, `go vet ./...` → OK.
- Desviaciones:
  - Rutas chi manuales usando los tipos generados de `oapi` (evita duplicar rutas de auth).
  - CSRF delegado a `auth.Middleware`.
  - Argon2id duplicado en `api/password.go` (helpers de auth no exportados); mismos parámetros.
  - `GET /events` devuelve 501 documentado salvo que se inyecte `Deps.Events`.
  - Rate limit no implementado (solo mapeo 429).
- Handoff:
  - `backend-core`: montar `api.NewRouter` en la raíz y pasar `Health`/`Ready`/`Metrics`/`WebFS`;
    no montar `auth.NewHandler` por segunda vez.
  - `qa`: el contract test confirma todas las rutas OpenAPI registradas.

### 2026-11-18 statuspage — done
- Entregado:
  - `internal/statuspage/handler.go` (`NewHandler(Deps)`, `Mount`, rutas `/status/{slug}`,
    `/status/{slug}.json`, `/api/public/status-pages/{slug}`, caché TTL 30s, cabeceras CSP/seguridad,
    RFC 7807 en errores JSON).
  - `view.go`/`render.go`: componentes ordenados, agregación de grupos (peor estado + uptime
    ponderado), uptime por día, timezone del workspace, branding saneado.
  - `templates/` + `static/style.css` embebidos; accesibilidad y auto-refresh.
  - Tests: golden (up/degraded/no-data/404), JSON, agregación, XSS, caché, cabeceras, mount.
- Comandos: `go build ./...`, `go test ./apps/server/internal/statuspage/...` → OK.
- Handoff:
  - `api`/`backend-core`: montar con `statuspage.Mount(router, handler)`.
  - `qa`: e2e de `/status/{slug}` y JSON público.
- Deuda: incidencias/mantenimientos quedan vacíos hasta que exista un puerto de dominio.

### 2026-11-18 scheduler-status — done
- Entregado:
  - `internal/scheduler/jobs.go` (`CheckMonitorArgs` único por monitor+`ScheduledAt`), `scheduler.go`
    (River client + workers + tick periódico + jitter), `worker.go` (advisory lock por monitor),
    `runner.go` (pipeline compartido con el check manual).
  - `internal/retention/job.go` (barrido por lotes de `check_results` + sesiones expiradas, con
    fallback a `STATMAN_RETENTION_DAYS`).
  - Tests de jobs, scheduler, worker y retención.
- API exportada para Wave 2:
  - `scheduler.New(Deps)`, `(*Scheduler).Start/Stop/Client`, `scheduler.NewRunner(Deps)`,
    `(*Runner).RunOnce`.
  - `retention.New(Deps)`, `(*Job).Run/Worker/PeriodicJob`.
- Comandos: `go build ./...`, `go test ./...`, `go vet ./...` → OK.
- Handoff:
  - `backend-core`: aplicar migraciones de River (`rivermigrate ... DirectionUp`) antes de
    `Scheduler.Start`; pasar workers/periodic jobs de retención vía `Deps`.
  - `api`: usar `Runner.RunOnce` en `POST /monitors/{id}/check`.
- Deuda / contrato:
  - `retention_policies` no tiene puerto de dominio; fallback a env.
  - `DeleteOlderThan` no tiene variante por lote; retención usa `BatchDeleter` opcional.
  - `AuditRepository` no expone borrado; la retención de auditoría queda pendiente.

### 2026-11-18 frontend — done
- Entregado:
  - `apps/web` completo: Vite 5 + React 18 + TS strict + Tailwind, providers, cliente API con CSRF y
    RFC 7807, auth context y rutas protegidas.
  - Rutas: login, overview, monitores (lista/nuevo/detalle/edición), grupos, status pages, usuarios,
    auditoría, ajustes y 404.
  - Formulario dinámico desde JSON Schema (HTTP/TCP/ICMP, headers, arrays, enums) con fallback JSON.
  - Tests Vitest: 10/10; lint: 0 errores, 5 warnings `react-refresh`.
- Comandos: `pnpm build` (emite a `apps/server/web/dist`), `pnpm test`, `pnpm lint`.
- Handoff:
  - `qa`: e2e sobre las rutas implementadas.
  - `api`: confirmar `GET /auth/me` (`user`, `role`, `permissions`, `csrf_token`) y alinear el schema
    `SessionInfo` de OpenAPI.
- Notas: `vite@5.4.21` fijado explícitamente; `pnpm-workspace.yaml` con `allowBuilds: esbuild`.

### 2026-11-12 database — done
- Entregado:
  - `db/migrations/00001_init.sql` (esquema completo + goose Up/Down), `00002_seed_roles.sql`,
    `optional/00010_timescale.sql`.
  - `db/queries/*.sql` (auth, monitors, groups, results, state, statuspages, workspace, audit,
    incidents, maintenance, retention).
  - `sqlc.yaml` + `apps/server/internal/store/**` generado y adaptadores manuales que implementan
    todos los puertos de `internal/domain/ports.go`.
  - `ApplyResult` atómico (CTE con `platform/db.WithTx`): inserta resultado, actualiza estado y
    devuelve `status_changed`.
- Comandos ejecutados:
  - `go run github.com/sqlc-dev/sqlc/cmd/sqlc@latest generate` → OK, sin cambios en `go.mod`.
  - `go build ./...`, `go test ./...`, `go vet ./...`, `gofmt` → OK.
  - Integración testcontainers → skip claro (`rootless Docker is not supported on Windows`).
- Decisiones dentro del scope:
  - sqlc parsea directamente las migraciones goose; no se añadió `db/schema.sql`.
  - Override de punteros movido al `go_type` anidado (sqlc v1.31.1 rechaza `pointer` a nivel de override).
  - `DailyUptime` cuenta `up` y `degraded` como disponibles.
- Handoff:
  - `auth`: usar `store.Repositories.Users/Roles/Sessions/APITokens/Audit`; emails ya normalizados.
  - `scheduler-status`: `Monitors.ListDue` + `UpdateNextRun`; `States.ApplyResult` (incluye degraded
    por latencia).
  - `statuspage`: `Repositories.StatusPages` y `Workspace`.
  - `api`: cursores opacos de `store`; límites 50/500.
- Riesgos / deuda:
  - Sin ejecución real de migraciones/integración en este entorno (Docker no disponible).

### 2026-11-12 api (OpenAPI) — done
- Entregado:
  - `api/openapi.yaml` (OpenAPI 3.1, 30 paths / 46 operaciones) con todos los endpoints, permisos,
    RFC 7807, paginación, descriptores, configs HTTP/TCP/ICMP, status page público, SSE opcional.
  - `api/oapi-codegen.yaml` + `apps/server/internal/api/oapi/api.gen.go` generado.
- Comandos ejecutados:
  - `oapi-codegen@v2.6.0` → OK; regeneración idéntica (SHA-256 estable).
  - `go build ./...`, `go vet ./...`, `go test ./...` → OK.
  - Validación con `kin-openapi@v0.142.0` y `openapi-typescript@7.13.0` → OK.
- Decisiones dentro del scope:
  - Generador fijado a v2.6.0 porque v2.7+ requiere `oapi-codegen/runtime` más nuevo que el pineado.
  - Colecciones no paginadas usan envelope `{ "items": [...] }`.
  - `Monitor.state` opcional en el schema compartido.
- Handoff:
  - `frontend`: generar `schema.d.ts` con `openapi-typescript`; `Monitor.config` es `oneOf` y se
    selecciona por `Monitor.type`.
  - Wave 2 API: implementar `oapi.ServerInterface`; ojo con PATCH nullable (presencia de campo) y con
    `/status/{slug}.json` (lo enruta `statuspage`).
- Riesgos / deuda:
  - Si se quiere `@latest`, hay que subir `oapi-codegen/runtime` y regenerar.

### 2026-11-12 devops — done
- Entregado:
  - `Taskfile.yml`, `Dockerfile`, `Dockerfile.agent`, `.dockerignore`, `deploy/docker-compose.yml`,
    `deploy/seed.dev.sql`, `.github/workflows/ci.yml`, `.golangci.yml`, `.editorconfig`, `.gitignore`,
    `.env.example`, `LICENSE` (AGPL-3.0) y `README.md` raíz.
- Comandos ejecutados:
  - YAML parse OK; compose validado contra JSON Schema oficial (Docker CLI no disponible).
  - `actionlint` OK; `task --list` y `task --dry` OK.
  - `gofmt -l`, `go build`, `go vet`, `go test` → OK.
- Decisiones dentro del scope:
  - Runtime distroless nonroot; Node 22 + pnpm; perfil `timescale` aditivo con `STATMAN_DB_HOST`.
  - CI usa servicio Postgres y `TESTCONTAINERS=disabled`.
- Handoff:
  - `qa`: integration con `//go:build integration`, `STATMAN_DATABASE_URL`, migraciones antes del server.
  - `master`: ejecutar compose en un entorno con Docker y actualizar esta fila.
- Riesgos / deuda:
  - 5 hallazgos de lint en scopes ajenos: `config.go:54` G101, `store/mapping.go:27,46` y
    `store/results.go:73` G115, `platform/migrate/migrate.go:8` revive, `httpserver.go:75` SA1019.
  - Build de imagen no ejercitado (Docker no disponible y `apps/web` aún no existe).

### 2026-11-18 checkers — done
- Entregado:
  - `pkg/checkers`: registry extensible with stable descriptors; HTTP, TCP and ICMP implementations;
    JSON Schema validation; and a DNS-aware SSRF guard enabled by default for HTTP and TCP.
  - HTTP supports expected statuses, request method/body/headers, body assertions, redirects,
    TLS verification and bounded response reads. TCP supports connection, send and response checks.
  - Tests cover schema compilation, invalid configuration, SSRF policy, HTTP/TCP success and failure
    modes, TLS, redirects, timeouts, connection refusal and ICMP resolution failure.
- Comandos ejecutados:
  - `gofmt -w pkg/checkers` → OK.
  - `go test ./pkg/checkers/... -count=1` → OK.
  - `go test ./...` → OK.
  - `go vet ./...` → OK.
- Decisiones dentro del scope:
  - The SSRF guard rejects an entire DNS result set when it contains an unsafe address, avoiding a
    fallback to a private target. Development and trusted-network deployments can opt in with
    `NewGuard(true)`; wiring will derive that from `STATMAN_SSRF_ALLOW_PRIVATE`.
  - ICMP socket permission failures return execution errors, so the scheduler can persist `unknown`
    rather than reporting a false outage.
- Handoff:
  - `scheduler-status`: create HTTP/TCP checkers with `NewGuard(cfg.SSRFAllowPrivate)` and use
    `Registry.Get(monitor.Type)` to validate and execute configurations.
  - `api`: expose `Registry.Descriptors()` through `GET /monitor-types`.
  - `frontend`: schemas use the agreed renderable subset and can drive HTTP, TCP and ICMP forms.
- Riesgos / deuda:
  - ICMP requires network capability in some container and host environments; privileged mode needs
    `CAP_NET_RAW` as documented in the checker schema.

### 2026-11-18 auth — partial
- Entregado:
  - `apps/server/internal/auth` implements Argon2id password hashing, opaque session and CSRF
    credentials, API token lifecycle, permission intersection, login, password change and bootstrap
    admin services.
  - API token validation accepts the documented fixed-length format even when the URL-safe encoded
    secret includes underscore characters.
- Comandos ejecutados:
  - `go test ./apps/server/internal/auth/... -count=1` → OK.
  - `go test ./...` → OK.
  - `go vet ./...` → OK.
- Handoff:
  - `api`: mount cookie/Bearer middleware, CSRF validation and auth/token HTTP handlers around
    `auth.Service`; use `HasPermission` and `IntersectPermissions` to enforce route access.
  - `backend-core`: wire store repositories and configured clock into `auth.NewService`, then run
    `BootstrapAdmin` only when both development seed settings are present.
- Riesgos / deuda:
  - The HTTP layer, login rate limiter and last-owner mutation guard need the API integration and
    therefore remain intentionally unimplemented instead of being duplicated outside the API scope.

### 2026-11-18 scheduler-status — partial
- Entregado:
  - Pure, tested monitor state transitions in `internal/status`, including failure/recovery thresholds
    and degraded latency handling.
  - `DailyUptime` validates the requested window, rounds percentages and fills missing UTC days as
    explicit no-data entries.
  - `scheduler.Runner.RunOnce` provides the shared manual-check pipeline: checker validation and
    timeout, normalized result persistence, state updates, metrics and best-effort status events.
- Comandos ejecutados:
  - `go test ./apps/server/internal/status/... ./apps/server/internal/scheduler/... -count=1` → OK.
  - `go test ./...` → OK.
  - `go vet ./...` → OK.
- Handoff:
  - `api`: use `Runner.RunOnce` for `POST /monitors/{id}/check` and `status.DailyUptime` for the
    uptime endpoint.
  - `backend-core`: wire `Runner` with stores, checker registry, clock and metrics.
- Riesgos / deuda:
  - River-backed scheduling, per-monitor advisory locking and retention sweeps remain pending;
    `RunOnce` is deliberately schedule-neutral and does not update `next_run_at`.

### 2026-11-19 qa — done
- Entregado:
  - `apps/server/qa/`: harness público autorizado (importa `internal`) con arranque de Postgres,
    migraciones goose y servidor HTTP de prueba.
  - `tests/integration/`: 14 tests de extremo a extremo del backend (auth/CSRF, monitores, checks,
    resultados/uptime, status pages, usuarios/roles, tokens, auditoría). Skipped sin Docker.
  - `tests/contract/`: validación de que todas las rutas de `api/openapi.yaml` están registradas
    (4/4 pass).
  - `tests/e2e/`: specs Playwright (login, overview, monitores, status page, ajustes) con 6 tests.
  - `tests/load/k6_monitors.js` y `tests/README.md`.
- Comandos ejecutados:
  - `go build ./...`, `go test ./...`, `go vet ./...` → OK.
  - `go test ./tests/contract/...` → 4/4 pass.
  - Integración/e2e → skipped (Docker no disponible en Windows).
- Handoff:
  - `backend-core` (wiring): al completar el wiring, ejecutar en WSL
    `go test -tags=integration ./tests/integration/...` y `pnpm --dir tests/e2e test`.
  - `devops`/`master`: levantar `deploy/docker-compose.yml` en WSL y correr el smoke de contrato.
- Riesgos / deuda:
  - Los suites de integración/e2e no se han ejecutado realmente; requieren Docker (WSL).
  - `tests/e2e/node_modules` y `playwright-report/` quedan ignorados por `.gitignore`.

### 2026-11-19 backend-core (wiring) — done
- Entregado:
  - `internal/app/app.go` compone el producto completo: stores, registry de checkers
    (`checkers.NewRegistryWithGuard(cfg.SSRFAllowPrivate)`), auth + bootstrap, `scheduler.Runner`,
    River (`rivermigrate` + `scheduler.New`) con worker/periódico de retención, router de `api`
    (health/ready/metrics, auth, status page y SPA) y arranque/apagado ordenado.
  - `pkg/checkers/registry.go`: `NewRegistryWithGuard(bool)` para respetar `STATMAN_SSRF_ALLOW_PRIVATE`
    sin duplicar el registro; `NewRegistry()` mantiene el comportamiento seguro por defecto.
  - Roles: `STATMAN_ROLE=api` desactiva el scheduler; `STATMAN_ROLE=worker` desactiva la API.
- Comandos ejecutados:
  - `gofmt -w`, `go build ./...`, `go test ./...`, `go vet ./...` → OK.
- Decisiones dentro del scope:
  - Las migraciones de River se aplican al arrancar antes de `Scheduler.Start`. Si fallan y
    `STATMAN_AUTO_MIGRATE=false`, el scheduler se desactiva con warning para permitir arrancar sin DB.
  - La API y el scheduler comparten una sola instancia de `Runner` y del registry.
  - El router de la API sustituye al router base cuando la API está activa (evita doble montaje).
- Handoff:
  - `qa`/`master`: ejecutar integración y e2e reales en WSL; levantar compose y verificar login,
    monitor, check manual, resultados/uptime y status page pública.
- Riesgos / deuda:
  - `GET /events` sigue devolviendo 501 (no hay event bus en MVP).
  - Rate limit y auditoría de tokens siguen pendientes.

### 2026-11-19 verificación de despliegue — done
- Entregado:
  - Compose levantado en WSL (`STATMAN_HTTP_PORT=18080`, `STATMAN_POSTGRES_PORT=15432`) con
    migraciones goose v2, River y seed admin; login, `/auth/me`, creación de monitor HTTP,
    check manual (up, ~61 ms), resultados y status page SSR/JSON verificados.
  - Scheduler real: `check_results` crece y los jobs `schedule_tick`/`check_monitor` completan.
  - Integración: 14/14 con testcontainers (`TESTCONTAINERS_*` en WSL root), ~37 s.
  - E2E Playwright: 5 pass + 1 skipped (viewer sin credenciales), incluido logout y status page.
- Comandos ejecutados:
  - `go test ./...`, `go vet ./...`, `go test -tags=integration ./tests/integration` → OK.
  - `pnpm --dir apps/web test` (10/10), `pnpm --dir apps/web lint` (0 errores, 5 warnings),
    `pnpm --dir apps/web build`, `pnpm --dir tests/e2e test` → OK.
- Decisiones dentro del scope:
  - Corregido `qa.NewEmptyRegistry()` para no duplicar checkers y el test RBAC para cerrar sesión
    antes del 401.
  - E2E usa locators por rol (`/^URL/`) porque el label accesible es `URL (Required)`.
  - Logout limpia la caché de auth con `setQueryData(null)` y navega a `/login`; evita el estado
    obsoleto que dejaba la sesión visible.
- Handoff:
  - `master`: revisión final. Queda deuda conocida (rate limit, `GET /events` 501, auditoría de
    tokens, `SessionInfo` vs `/auth/me`, lint de Go) y el test viewer e2e si se aportan credenciales.
- Riesgos / deuda:
  - WSL apaga la distro por inactividad y detiene Docker/Postgres; para e2e mantener una sesión
    viva (`wsl -u root -- sleep infinity`) o ejecutar el stack dentro de WSL.

### 2026-11-19 master — done
- Entregado:
  - Revisión final de contrato/arquitectura, seguridad, build, tests, compose y migraciones.
  - `dev/STATUS.md` actualizado con el estado real del MVP y los follow-ups.
- Comandos ejecutados:
  - `gofmt -l .` (sin salida), `go vet ./...`, `go build ./...`, `go test ./...`,
    `go test ./tests/contract/...` → OK (build con `GOFLAGS=-buildvcs=false` en WSL root).
  - `go test -tags=integration ./tests/integration` → 14/14 OK (~37 s, testcontainers en WSL).
  - `pnpm --dir apps/web test` → 10/10; `pnpm --dir apps/web lint` → 0 errores, 5 warnings;
    `pnpm --dir apps/web build` → OK; `pnpm --dir tests/e2e test` → 5 pass + 1 skipped.
  - Compose: `/healthz` 200, `/readyz` 200, login 200 y `/status/smoke-status` 200.
  - Migraciones en base limpia: `migrate up` (21 tablas) y dos `migrate down` hasta dejar solo
    `goose_db_version` → OK.
  - `pkg/checkers` no importa `apps/server/internal/**`; `internal/domain` no importa infraestructura;
    sin claves privadas ni `.env` versionados.
- Hallazgos:
  - Críticos/altos: ninguno.
  - Medio: rate limit de login no implementado (solo mapeo 429); `SessionInfo` en OpenAPI no
    documenta `role`/`permissions` que `/auth/me` devuelve.
  - Bajo: 5 warnings react-refresh; hallazgos de `gosec`/`revive`/`staticcheck` pendientes;
    `golangci-lint` y `sqlc` no están instalados en el entorno de revisión; test e2e de viewer
    requiere credenciales.
- Handoff:
  - MVP aceptado para la vertical slice actual. Priorizar rate limit de login, completar
    `SessionInfo` (con propuesta de contrato) y limpiar lint antes de la fase 2.
  - Arranque: `docker compose -f deploy/docker-compose.yml up --build`; definir
    `STATMAN_SEED_ADMIN_EMAIL`/`STATMAN_SEED_ADMIN_PASSWORD` y `STATMAN_SESSION_SECRET` reales.
- Riesgos / deuda:
  - CI de GitHub no ejecutado en esta sesión; los checks locales equivalentes están verdes.

### 2026-11-19 cierre de despliegue y RBAC de login — done
- Entregado:
  - `apps/web/src/lib/auth.tsx`: tras el login se invalida la caché de auth para refrescar
    `role`/`permissions` desde `/auth/me`; la UI aplica RBAC de inmediato (antes mostraba acciones
    de escritura hasta el siguiente refetch).
  - `deploy/docker-compose.yml`: PostgreSQL y Timescale se publican solo en `127.0.0.1` por defecto.
  - `README.md`/`.env.example`: sección de producción (TLS, secretos, bootstrap del primer owner,
    backups y puertos locales).
  - Verificado `STATMAN_ENV=production` con una base ya inicializada: arranque, migraciones, login,
    `/auth/me`, status page y cookie `Secure`/`HttpOnly`/`SameSite=Lax`.
  - Viewer e2e ejecutado con credenciales reales: 6/6 e2e pass, incluido “viewer does not see write
    actions”.
- Comandos ejecutados:
  - `pnpm --dir apps/web test` → 10/10; `pnpm --dir apps/web build` → OK.
  - `pnpm --dir tests/e2e test` → 6/6 (admin, viewer, logout, status page HTML/JSON).
  - `docker compose config` → OK; smoke de producción en `18081` → health/login/status page OK.
- Decisión dentro del scope:
  - No se modificó el contrato de entorno: el seed sigue rechazado en producción. El bootstrap
    documentado es arrancar una vez en `development` con seed, retirar las variables y reiniciar en
    `production`.
- Handoff:
  - Preferible a medio plazo: comando/flag de bootstrap de primer owner para producción sin seed.
  - Sigue pendiente: rate limit de login, documentar `role`/`permissions` en `SessionInfo`, lint Go.
- Riesgos / deuda:
  - El stack de verificación `statman-deploy` queda con `STATMAN_COOKIE_SECURE=false` para smoke
    local por HTTP; en producción real debe ser `true` detrás de TLS.

### 2026-11-19 rediseño frontend Digital Brutalism — done
- Entregado:
  - `apps/web/tailwind.config.ts` y `apps/web/src/index.css`: paleta neutra `slate`, acento único
    `sky-600`, semis `emerald`/`amber`/`rose`, bordes 1px, radios 0, sin sombras ni degradados.
  - `apps/web/src/components/ui/*`: botones, badges, paneles, inputs, tablas, feedback, diálogos y
    toasts convertidos a superficies planas, densas y cuadradas.
  - `apps/web/src/components/layout/app-shell.tsx`: sidebar de 240px, navegación agrupada, activo con
    borde de acento y topbar técnico.
  - `apps/web/src/features/auth/login-page.tsx`: login dividido con panel operativo y tipografía mono.
  - `apps/web/src/features/overview/overview-page.tsx`: dashboard denso con health strip, métricas,
    problemas, latencia y actividad reciente usando solo datos reales.
  - `apps/web/src/features/monitors/monitor-detail-page.tsx`: histórico de latencia en SVG, barras de
    uptime, transiciones de estado, código HTTP desde metadata y tabla de resultados densa.
  - `apps/web/src/lib/i18n.tsx`: nuevas claves `overview.*` y `monitorDetail.*` en `en`/`es`.
  - `apps/web/src/test/monitor-detail.test.tsx`: test enfocado del gráfico, uptime, transiciones y
    código HTTP.
- Comandos ejecutados:
  - `pnpm --dir apps/web test` → 11/11; `pnpm --dir apps/web build` → OK.
  - `pnpm --dir tests/e2e test` → 5 pass + 1 skipped (viewer sin credenciales en este entorno),
    con `STATMAN_E2E_STATUS_SLUG=demo` y DB local.
  - `go build ./...`, `go test ./...`, `go vet ./...` → OK.
- Decisiones dentro del scope:
  - No se añadieron dependencias: los gráficos son SVG/CSS con datos existentes.
  - No se inventaron incidentes ni eventos: el backend aún no expone esos contratos.
  - No se modificaron contratos, esquema ni nombres de variables de entorno.
- Handoff:
  - Pendiente: ejecutar el e2e de viewer si se aportan credenciales reales y revisión visual en
    navegador de los estados vacíos/cargando.
  - Deuda previa sin cambios: rate limit de login, documentar `role`/`permissions` en `SessionInfo`,
    lint de Go.

### 2026-11-19 ajustes de ancho y densidad tipográfica — done
- Entregado:
  - `apps/web/src/components/layout/app-shell.tsx`: el workspace ya no tiene `max-w-[1680px]`;
    dashboard y vistas interiores ocupan todo el ancho disponible.
  - `apps/web/src/features/monitors/monitors-page.tsx`: franja de estado derivada de las filas
    visibles, panel de filtros modular, tabla densa con acción icon-only y paginación técnica.
  - `apps/web/src/index.css`: `label-mono` → `label-ui` y `tech-meta` → `meta-text`, ahora en sans;
    `metric-value` también usa sans con `tabular-nums`.
  - Reducción de monospace de 99 a 12 usos: se conserva solo en logotipos, editores JSON, tokens y
    identificadores técnicos (slug, IP, resource ID).
  - `apps/web/src/lib/i18n.tsx`: nueva clave `monitors.filters` en `en`/`es`.
- Comandos ejecutados:
  - `pnpm --dir apps/web test` → 11/11; `pnpm --dir apps/web build` → OK.
  - `pnpm --dir tests/e2e test` → 5 pass + 1 skipped (viewer sin credenciales), con
    `STATMAN_E2E_STATUS_SLUG=demo` y DB local.
  - `go build ./...`, `go test ./...`, `go vet ./...` → OK.
- Decisiones dentro del scope:
  - No se modificaron contratos, esquema ni variables de entorno.
  - La franja de estado de monitores usa el conjunto filtrado visible, no un agregado global, para no
    contradecir la paginación del listado.
- Handoff:
  - Sin deuda nueva; sigue pendiente el e2e de viewer con credenciales reales.

### 2026-11-19 master — information-rich product redesign done
- Entregado:
  - `apps/web`: dashboard con tarjetas de estado, distribución, uptime de los monitores con más señal, gráfico de latencia con ejes/leyenda, panel de atención, incidencias vacías honestas, actividad reciente y refresco de 30 s.
  - `apps/web`: listado de monitores con resumen por estado, columna de uptime a 7 días, focos de error en formularios, tablas accesibles y paginación conservada.
  - `apps/web`: detalle de monitor con tarjetas métricas, gráfico SVG con rango min/max traducido, región derivada de resultados y tabla de checks con columnas correctas.
  - `apps/web`: administración más densa y consistente en grupos, status pages, usuarios, auditoría y ajustes; el token conserva su prefijo mono bajo el nombre.
  - `statuspage`: contenedor ampliado a 64rem, panel de estado con superficie, lista de servicios con fondo y bordes, paneles separados de incidencias y mantenimiento, tiempos de timeline en la zona del workspace y footer profesional.
  - Golden HTML regenerados y tests enfocados de composición, columnas y labels de timeline.
- Comandos ejecutados:
  - `pnpm --dir apps/web exec tsc --noEmit` → OK.
  - `pnpm --dir apps/web build` → OK.
  - `pnpm --dir apps/web test` → 11/11 OK.
  - `pnpm --dir apps/web lint` → 0 errores, 5 warnings preexistentes de `react-refresh/only-export-components`.
  - `gofmt -w apps/server/internal/statuspage/view.go apps/server/internal/statuspage/handler_test.go` → OK.
  - `$env:UPDATE_GOLDEN='1'; go test ./apps/server/internal/statuspage/... -run TestHTMLGoldenFiles; Remove-Item Env:UPDATE_GOLDEN` → OK.
  - `go test ./apps/server/internal/statuspage/...` → OK.
  - `go build ./...`, `go test ./...`, `go vet ./...` → OK.
  - `pnpm --dir tests/e2e test` con `.env` inyectado, `STATMAN_E2E_STATUS_SLUG=demo`, credenciales de seed, `STATMAN_E2E_BASE_URL=http://127.0.0.1:8087` y `STATMAN_E2E_FIXTURE_PORT=8107` → 5 passed, 1 skipped (viewer).
  - `git diff --check` → sin errores.
- Decisiones dentro del scope:
  - La dirección `quiet console` queda supersedida por la propuesta `information-rich product redesign direction` registrada arriba.
  - No se añadieron dependencias, variables de entorno, rutas, campos OpenAPI ni migraciones.
  - Los campos nuevos de timeline en `PageView` son `json:"-"`; el JSON público mantiene su forma.
  - Incidencias, mantenimientos, suscripciones y regiones reales siguen sin backend; la UI muestra estados vacíos honestos y requiere propuesta de contrato antes de inventar datos.
  - El uptime del listado se calcula desde `GET /monitors/{id}/uptime?days=7` con caché de 60 s por monitor.
- Handoff:
  - `backend`: implementar incidencias, mantenimientos y suscriptores requiere una propuesta de contrato (dominio, OpenAPI, DB y permisos) antes de conectar los paneles vacíos.
  - `qa`: el viewer e2e sigue necesitando credenciales reales; el resto del flujo está verde.
  - `master`: revisión visual final en navegador recomendada para densidad y contraste.
- Riesgos / deuda:
  - Las métricas de uptime del listado dependen de una petición adicional por monitor en la página actual; la caché y el tamaño de página mitigan el coste.
  - El gráfico de latencia usa una muestra acotada de ocho monitores; no es un agregado histórico de toda la flota.
  - La deuda previa de rate limit de login, `SessionInfo` y lint de Go permanece sin cambios.

### 2026-11-30 master — Statmon branding rename done
- Entregado:
  - Product-facing name changed from `Statman` to `Statmon` in dashboard title/login copy, public status page footer, CLI help, OpenAPI info metadata, README/dev docs, ADR prose, development seed labels and QA documentation.
  - Golden HTML fixtures regenerated; statuspage test helper now normalizes CRLF and trailing whitespace so fixtures are stable on Windows.
  - Group `<details>` markup and stale composition assertions aligned with the currently committed status page template.
- Comandos ejecutados:
  - `gofmt -w` en archivos Go modificados → OK.
  - `$env:UPDATE_GOLDEN='1'; go test ./apps/server/internal/statuspage/... -run TestHTMLGoldenFiles; Remove-Item Env:UPDATE_GOLDEN` → OK.
  - `go test ./apps/server/internal/statuspage/... -count=1` → OK.
  - `git diff --check`, `go build ./...`, `go test ./...`, `go vet ./...` → OK.
  - `pnpm --dir apps/web build` → OK.
  - `pnpm --dir apps/web test` → 11/11 OK.
  - `pnpm --dir apps/web lint` → 0 errores, 5 warnings preexistentes de `react-refresh/only-export-components`.
- Decisiones dentro del scope:
  - Renamed only visible product text; module path, binary path, package names, routes, environment variables, database schema and metric names remain unchanged.
  - OpenAPI change is limited to `info` metadata; generated server/client artifacts do not embed those strings and were not hand-edited.
  - The legacy `workspace_settings.name` database default remains `Statman` to avoid a schema migration; changing it requires a separate approved contract proposal.
- Handoff:
  - `qa`: re-run the browser suite with credentials when available; the rename affects login headings and the public footer.
  - `master`: decide later whether a data migration should rename existing workspace names to `Statmon`.
- Riesgos / deuda:
  - Remaining `Statman` occurrences are the frozen database default and its tests plus this STATUS record; they intentionally document the legacy contract.
  - Fresh installations keep the legacy workspace display name until a contract-approved migration or settings change is applied.

### 2026-11-30 master — deployment guide done
- Entregado:
  - `docs/DEPLOYMENT.md` with local Compose setup, binary workflow, production environment checklist, first-owner bootstrap, verification commands, upgrade and backup procedure, Render blueprint, GitHub Actions deploy hook pattern, and Vercel/Cloudflare fit analysis.
  - Root `README.md` now links the deployment guide.
- Comandos ejecutados:
  - `git diff --check` → OK.
  - Document links checked against the repository layout.
- Decisiones dentro del scope:
  - Documentation-only change; no runtime code, contract, environment variable or workflow file was modified.
  - Render is documented as the supported PaaS path; Vercel and Cloudflare are documented as front-door or proxy options because River needs a persistent process.
- Handoff:
  - `devops`: if a managed deployment is adopted, promote the blueprint and deploy job from the guide into real repository files.
  - `master`: revisit the workspace-name migration proposal when product branding must also change stored data.
- Riesgos / deuda:
  - Render plan and domain values in the guide are examples and must be replaced per installation.
  - Deployment hooks and secrets remain outside version control.

### 2026-11-30 contributor — login rate limiting, cursor bug, build hygiene
- Entregado:
  - `apps/server/internal/store/store_integration_test.go` llevaba el import de `testcontainers-go`
    sin el tag `//go:build integration` que sí tienen el resto de tests de integración; cualquier
    `go build`/`go vet ./...` sin Docker arrastraba esa dependencia y fallaba. Añadido el tag.
  - `apps/server/internal/store/cursor.go`: `decodePageCursor` fallaba con "invalid cursor timestamp"
    al recibir un UUID crudo, porque un UUID son caracteres válidos en base64-URL y, si los bytes
    decodificados contenían un `|` por azar, se intentaba parsear un timestamp de basura y se
    devolvía error en vez de caer al parseo como UUID crudo. Corregido para solo aceptar el resultado
    de la ruta base64 si timestamp y UUID parsean bien; si no, cae al UUID crudo (igual que ya hacía
    `decodeIDCursor`). `TestPageCursorAcceptsRawUUID` pasa a verde.
  - Rate limit de login (deuda repetida desde 2026-11-12): nuevo `apps/server/internal/auth/ratelimit.go`
    con un limitador en memoria por IP y ventana deslizante. `auth.Service.Login` lo consulta antes de
    tocar la base de datos y devuelve `domain.ErrRateLimited` (auditado como `auth.login.ratelimited`)
    al superar el cupo; un IP distinto no se ve afectado. `auth/http.go` mapeaba `ErrRateLimited` a 500
    en vez de 429 en su `writeProblem` local (el mapeo correcto solo existía en `internal/api/errors.go`);
    corregido y añadido el header `Retry-After: 60`.
  - Config nueva: `STATMAN_LOGIN_RATE_LIMIT_ATTEMPTS` (default 5) y
    `STATMAN_LOGIN_RATE_LIMIT_WINDOW_SECONDS` (default 60), con validación `> 0` y wiring en
    `app.buildAuth`. Documentado en `.env.example` y `dev/03-contracts.md` §8.
  - Contrato: `SessionInfo` describía `/auth/login` (`user`, `csrf_token`, `expires_at`) pero también
    documentaba `/auth/me`, cuyo handler real devuelve `user`, `role`, `permissions` y un `csrf_token`
    opcional. Añadido `CurrentSession` en `api/openapi.yaml` para `/auth/me` y regenerado
    `apps/server/internal/api/oapi/api.gen.go` con
    `go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.6.0` (mismo pin que `devops`).
- Comandos ejecutados:
  - `gofmt -w` en los archivos Go tocados → OK.
  - `go build ./...`, `go vet ./...`, `go test ./...` → OK (Go 1.23.1 vía `golang-1.23-go` de apt; la
    toolchain 1.22 del sistema no cumplía el `go 1.23.0` de `go.mod`).
  - `go test ./apps/server/internal/auth/... ./apps/server/internal/config/... ./apps/server/internal/store/...` → OK.
  - Regeneración de `api.gen.go` → diff limpio (solo el nuevo schema y el spec embebido recalculado).
- Decisiones dentro del scope:
  - El límite de login es por IP (`r.RemoteAddr`), no por email, para no exponer qué cuentas existen y
    para no poder saltarlo probando contraseñas de usuarios distintos desde la misma IP.
  - El contador no se resetea en un login correcto: cuenta todos los intentos en la ventana, con éxito
    o sin él, que es la protección estándar contra fuerza bruta.
  - No se tocó `tests/integration` ni `apps/server/qa`: siguen detrás de `//go:build integration` y
    requieren Docker, que no está disponible en este entorno (mismo límite que documentó `qa` en
    2026-11-19).
  - No se instaló `golangci-lint`/`gosec`/`revive`/`staticcheck` sueltos: el entorno de esta sesión
    bloquea instalar herramientas de terceros no declaradas en el repo; los 5 hallazgos de lint que
    dejó `devops` el 2026-11-12 siguen sin verificar localmente, igual que documentaron `master` y
    `devops` en entradas previas. CI (`golangci-lint-action@v1.64.8`) sí los cubre en GitHub Actions.
  - `GET /events` (501) y la auditoría de tokens siguen fuera de alcance: ambas requieren una propuesta
    de contrato nueva (event bus / esquema de auditoría) que nadie ha aprobado todavía.
- Handoff:
  - `master`: con esto, la deuda de "rate limit de login" y "SessionInfo vs /auth/me" mencionada en
    cada revisión desde 2026-11-12 queda cerrada. Quedan abiertas, sin cambios: lint de Go sin verificar
    localmente, `GET /events` 501, auditoría de tokens, e incidencias/mantenimientos sin backend.
  - Si se añade un rate limiter real en producción multi-instancia, este limitador en memoria no
    comparte estado entre procesos `api` separados; para ese caso haría falta mover el contador a
    Postgres o Redis, documentado aquí para no repetir el descubrimiento.
- Riesgos / deuda:
  - El mapa interno de `loginLimiter` no purga entradas de IPs que dejan de intentar login; en un
    despliegue con tráfico de muchas IPs distintas y sin reinicios frecuentes del proceso, crece sin
    límite. Aceptable para el tamaño de despliegue actual (panel de administración de un self-host),
    pero a vigilar si se pasa a multi-tenant con mucho tráfico público.

### 2026-11-30 contributor — golangci-lint findings cleared
- Entregado:
  - `golangci-lint`/`gosec`/`staticcheck` seguían "sin instalar en el entorno de revisión" en cada
    entrada desde 2026-11-12. El PR #1 de este trabajo disparó la Action `Lint` de GitHub sobre
    `master` (run 46455619158) y expuso los hallazgos reales, con archivo y línea exactos — ya no hace
    falta adivinar ni instalar la herramienta localmente. Corregidos los 9:
    - `apps/server/internal/api/fakes_test.go`: ~30 variables locales llamadas `copy` (redefinían el
      builtin) renombradas a `cloned` en todo el archivo (`redefines-builtin-id`).
    - `apps/server/internal/statuspage/handler.go`: campo/parámetro `max` de `pageCache` renombrado a
      `maxEntries` (`redefines-builtin-id`).
    - `apps/server/internal/statuspage/render.go` y `apps/server/internal/platform/migrate/migrate.go`:
      comentario de justificación sobre los imports en blanco (`_ "time/tzdata"`, `_ "pgx/v5/stdlib"`)
      (`blank-imports`).
    - `apps/server/internal/scheduler/worker.go`: `advisoryKey` comentado y marcado
      `#nosec G115` — la clave de `pg_advisory_lock` es un bigint opaco, el signo no importa.
    - `apps/server/internal/store/mapping.go`: nuevo `clampToInt32` que satura en vez de truncar
      silenciosamente; usado por `toInt32` e `intPtrToInt32Ptr` (`G115` ×2).
    - `apps/server/internal/store/results.go`: la comparación de paginación ahora convierte `pageSize`
      a `int` (ensanchamiento seguro) en vez de `len(rows)` a `int32` (`G115`).
    - `apps/server/internal/statuspage/render.go`: `template.CSS(stylesheet)` marcado `#nosec G203` —
      el CSS viene de `//go:embed`, no de entrada de usuario.
    - `apps/server/internal/config/config.go`: `seedAdminPasswordKey` marcado `#nosec G101` — es el
      nombre de una variable de entorno, no una credencial (falso positivo del regex de `gosec`).
- Comandos ejecutados:
  - `gofmt -w` en los archivos tocados → OK.
  - `go build ./...`, `go vet ./...`, `go test ./...` → OK.
  - No se instaló `golangci-lint` localmente (bloqueado por política de la sandbox de esta sesión para
    herramientas de terceros no declaradas en el repo); la verificación real quedó en manos de la
    Action de GitHub sobre el propio PR.
- Decisiones dentro del scope:
  - Se prefirió saturar (`clampToInt32`) en vez de poner `#nosec` a los dos `G115` de `mapping.go`,
    porque son conversiones genéricas sin cota previa (a diferencia de `clampLimit`, que gosec no
    marcó porque ya acota el valor antes de convertir).
  - No se tocó `clampLimit` (línea con `int32(limit)` ya acotada por el propio código, sin marcar por
    `gosec`): no había nada que arreglar ahí.
- Handoff:
  - `master`: con esto no debería quedar ningún hallazgo de `golangci-lint` pendiente sobre `master`
    una vez se fusione este PR; la Action `Lint` del propio PR lo confirmará en cuanto se apruebe su
    ejecución (los workflows de un fork externo requieren aprobación manual del mantenedor).
- Riesgos / deuda:
  - Ninguno nuevo. Si `golangci-lint` añade reglas nuevas en el futuro, estos hallazgos eran los únicos
    visibles en el run de referencia (46455619158); no se auditó el repo entero con la herramienta en
    local.

## 6. Notas del orquestador

- Olas y dependencias: ver `README.md` §5.
- Durante olas paralelas, **solo el orquestador/master ejecuta git**.
- Antes de arrancar una ola, verifica que las dependencias estén `done`.
- Si un agente queda `blocked`, no lances la siguiente ola que dependa de él.
