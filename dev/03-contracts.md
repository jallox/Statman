# 03 — Contratos compartidos (congelados)

> Fuente de verdad para todos los agentes. **No modificar sin aprobación del master.**
> Cualquier discrepancia entre código y este documento es un bug de integración.

## 1. Módulo y dependencias

- Módulo Go raíz: `module statman` (un solo `go.mod` en la raíz del repo).
- Go 1.23+.
- Dependencias **aprobadas** (nadie añade otras sin propuesta):
  - `github.com/go-chi/chi/v5`
  - `github.com/jackc/pgx/v5`
  - `github.com/riverqueue/river` + `github.com/riverqueue/river/riverdriver/riverpgxv5`
  - `github.com/pressly/goose/v3`
  - `github.com/google/uuid`
  - `golang.org/x/crypto` (argon2)
  - `golang.org/x/net` (icmp)
  - `github.com/santhosh-tekuri/jsonschema/v5`
  - `github.com/stretchr/testify`
  - `github.com/testcontainers/testcontainers-go` (+ `/modules/postgres`)
  - `github.com/prometheus/client_golang`
  - `github.com/oapi-codegen/oapi-codegen/v2` (tool) + `github.com/oapi-codegen/runtime`
  - `github.com/spf13/cobra` (CLI, opcional)
- Frontend aprobado: React 18, TypeScript, Vite, Tailwind, shadcn/ui (Radix), TanStack Query,
  React Router, React Hook Form, Zod, openapi-typescript, Vitest, Testing Library, Playwright.

## 2. Entidades de dominio (`apps/server/internal/domain`)

Todas las entidades viven en `package domain`. IDs `github.com/google/uuid.UUID`.
JSON tags en `snake_case`. Timestamps `time.Time` (UTC).

```go
type MonitorType string
const (
    MonitorTypeHTTP MonitorType = "http"
    MonitorTypeTCP  MonitorType = "tcp"
    MonitorTypeICMP MonitorType = "icmp"
)

type MonitorStatus string
const (
    StatusUnknown  MonitorStatus = "unknown"
    StatusUp       MonitorStatus = "up"
    StatusDegraded MonitorStatus = "degraded"
    StatusDown     MonitorStatus = "down"
)

type Monitor struct {
    ID                uuid.UUID       `json:"id"`
    GroupID           *uuid.UUID      `json:"group_id"`
    Name              string          `json:"name"`
    Description       string          `json:"description"`
    Type              MonitorType     `json:"type"`
    Config            json.RawMessage `json:"config"`
    IntervalSeconds   int             `json:"interval_seconds"`
    TimeoutMS         int             `json:"timeout_ms"`
    FailureThreshold  int             `json:"failure_threshold"`
    RecoveryThreshold int             `json:"recovery_threshold"`
    DegradedLatencyMS *int            `json:"degraded_latency_ms"`
    Enabled           bool            `json:"enabled"`
    Tags              []string        `json:"tags"`
    NextRunAt         time.Time       `json:"next_run_at"`
    CreatedAt         time.Time       `json:"created_at"`
    UpdatedAt         time.Time       `json:"updated_at"`
}

type CheckResult struct {
    ID         int64          `json:"id"`
    MonitorID  uuid.UUID      `json:"monitor_id"`
    LocationID string         `json:"location_id"` // "local" en MVP
    Status     MonitorStatus  `json:"status"`
    LatencyMS  int            `json:"latency_ms"`
    Error      string         `json:"error"`
    Metadata   map[string]any `json:"metadata"`
    CheckedAt  time.Time      `json:"checked_at"`
}

type MonitorState struct {
    MonitorID           uuid.UUID     `json:"monitor_id"`
    Status              MonitorStatus `json:"status"`
    ConsecutiveFailures int           `json:"consecutive_failures"`
    ConsecutiveSuccess  int           `json:"consecutive_successes"`
    LastCheckedAt       *time.Time    `json:"last_checked_at"`
    LastStatusChangeAt  *time.Time    `json:"last_status_change_at"`
    LastLatencyMS       *int          `json:"last_latency_ms"`
    UpdatedAt           time.Time     `json:"updated_at"`
}

type UptimeDay struct {
    Day          time.Time `json:"day"` // medianoche UTC
    UpChecks     int       `json:"up_checks"`
    TotalChecks  int       `json:"total_checks"`
    UptimePct    float64   `json:"uptime_pct"`
    AvgLatencyMS float64   `json:"avg_latency_ms"`
}

type MonitorGroup struct {
    ID          uuid.UUID `json:"id"`
    Name        string    `json:"name"`
    Description string    `json:"description"`
    SortOrder   int       `json:"sort_order"`
    CreatedAt   time.Time `json:"created_at"`
    UpdatedAt   time.Time `json:"updated_at"`
}

type User struct {
    ID           uuid.UUID  `json:"id"`
    Email        string     `json:"email"`
    PasswordHash string     `json:"-"` // nunca serializar
    Name         string     `json:"name"`
    RoleID       uuid.UUID  `json:"role_id"`
    IsActive     bool       `json:"is_active"`
    CreatedAt    time.Time  `json:"created_at"`
    UpdatedAt    time.Time  `json:"updated_at"`
    LastLoginAt  *time.Time `json:"last_login_at"`
}

type Role struct {
    ID          uuid.UUID `json:"id"`
    Name        string    `json:"name"`
    Permissions []string  `json:"permissions"`
    IsSystem    bool      `json:"is_system"`
}

type Session struct {
    ID        uuid.UUID `json:"id"`
    UserID    uuid.UUID `json:"user_id"`
    TokenHash string    `json:"-"`
    CSRFHash  string    `json:"-"`
    UserAgent string    `json:"user_agent"`
    IP        string    `json:"ip"`
    ExpiresAt time.Time `json:"expires_at"`
    CreatedAt time.Time `json:"created_at"`
}

type APIToken struct {
    ID         uuid.UUID  `json:"id"`
    UserID     uuid.UUID  `json:"user_id"`
    Name       string     `json:"name"`
    Prefix     string     `json:"prefix"`
    TokenHash  string     `json:"-"`
    Scopes     []string   `json:"scopes"`
    ExpiresAt  *time.Time `json:"expires_at"`
    LastUsedAt *time.Time `json:"last_used_at"`
    RevokedAt  *time.Time `json:"revoked_at"`
    CreatedAt  time.Time  `json:"created_at"`
}

type AuditLog struct {
    ID           int64          `json:"id"`
    ActorUserID  *uuid.UUID     `json:"actor_user_id"`
    Action       string         `json:"action"`
    ResourceType string         `json:"resource_type"`
    ResourceID   string         `json:"resource_id"`
    Metadata     map[string]any `json:"metadata"`
    IP           string         `json:"ip"`
    CreatedAt    time.Time      `json:"created_at"`
}

type StatusPage struct {
    ID        uuid.UUID        `json:"id"`
    Name      string           `json:"name"`
    Slug      string           `json:"slug"`
    IsPublic  bool             `json:"is_public"`
    Config    StatusPageConfig `json:"config"`
    CreatedAt time.Time        `json:"created_at"`
    UpdatedAt time.Time        `json:"updated_at"`
}

type StatusPageConfig struct {
    Title        string `json:"title"`
    Description  string `json:"description"`
    LogoURL      string `json:"logo_url"`
    PrimaryColor string `json:"primary_color"`
    ShowUptime   bool   `json:"show_uptime"`
    UptimeDays   int    `json:"uptime_days"`
}

type StatusPageComponent struct {
    ID             uuid.UUID  `json:"id"`
    StatusPageID   uuid.UUID  `json:"status_page_id"`
    Name           string     `json:"name"`
    Description    string     `json:"description"`
    MonitorID      *uuid.UUID `json:"monitor_id"`
    MonitorGroupID *uuid.UUID `json:"monitor_group_id"`
    SortOrder      int        `json:"sort_order"`
    ShowUptime     bool       `json:"show_uptime"`
    CreatedAt      time.Time  `json:"created_at"`
    UpdatedAt      time.Time  `json:"updated_at"`
}

type WorkspaceSettings struct {
    Name      string         `json:"name"`
    Timezone  string         `json:"timezone"`
    PublicURL string         `json:"public_url"`
    Branding  map[string]any `json:"branding"`
    UpdatedAt time.Time      `json:"updated_at"`
}
```

Entidades listas para fase 2 (definir en el mismo paquete, sin endpoints aún):

```go
type IncidentStatus string   // investigating | identified | monitoring | resolved
type IncidentSeverity string // minor | major | critical | maintenance

type Incident struct {
    ID          uuid.UUID
    Title       string
    Status      IncidentStatus
    Severity    IncidentSeverity
    StartedAt   time.Time
    ResolvedAt  *time.Time
    CreatedBy   *uuid.UUID
    IsAuto      bool
    CreatedAt   time.Time
    UpdatedAt   time.Time
}

type IncidentUpdate struct {
    ID         uuid.UUID
    IncidentID uuid.UUID
    Status     IncidentStatus
    Body       string
    CreatedBy  *uuid.UUID
    CreatedAt  time.Time
}

type MaintenanceWindow struct {
    ID             uuid.UUID
    Title          string
    Description    string
    StartsAt       time.Time
    EndsAt         time.Time
    RecurrenceRule string // RFC 5545 (RRULE), vacío = único
    Status         string // scheduled | in_progress | completed | cancelled
    CreatedAt      time.Time
    UpdatedAt      time.Time
}
```

## 3. Errores de dominio y mapeo HTTP

```go
var (
    ErrNotFound     = errors.New("not found")
    ErrConflict     = errors.New("conflict")
    ErrValidation   = errors.New("validation failed")
    ErrUnauthorized = errors.New("unauthorized")
    ErrForbidden    = errors.New("forbidden")
    ErrRateLimited  = errors.New("rate limited")
)
```

| Error | HTTP | `type` |
|---|---|---|
| `ErrValidation` | 422 | `https://statman.dev/errors/validation` |
| `ErrUnauthorized` | 401 | `.../unauthorized` |
| `ErrForbidden` | 403 | `.../forbidden` |
| `ErrNotFound` | 404 | `.../not-found` |
| `ErrConflict` | 409 | `.../conflict` |
| `ErrRateLimited` | 429 | `.../rate-limited` |
| resto | 500 | `.../internal` (sin filtrar detalle interno) |

Formato RFC 7807 (`application/problem+json`): `type`, `title`, `status`, `detail`, `instance`.

## 4. Puertos de repositorio (`internal/domain/ports.go`)

```go
type Clock interface{ Now() time.Time }

type MonitorFilter struct {
    GroupID *uuid.UUID
    Enabled *bool
    Type    *MonitorType
    Query   string
    Limit   int
    Cursor  string
}

type MonitorRepository interface {
    Create(ctx context.Context, m *Monitor) error
    Update(ctx context.Context, m *Monitor) error
    Delete(ctx context.Context, id uuid.UUID) error
    Get(ctx context.Context, id uuid.UUID) (*Monitor, error)
    List(ctx context.Context, f MonitorFilter) ([]Monitor, error)
    ListDue(ctx context.Context, now time.Time, limit int) ([]Monitor, error)
    UpdateNextRun(ctx context.Context, id uuid.UUID, next time.Time) error
}

type MonitorGroupRepository interface {
    Create(ctx context.Context, g *MonitorGroup) error
    Update(ctx context.Context, g *MonitorGroup) error
    Delete(ctx context.Context, id uuid.UUID) error
    Get(ctx context.Context, id uuid.UUID) (*MonitorGroup, error)
    List(ctx context.Context) ([]MonitorGroup, error)
}

type CheckResultRepository interface {
    Insert(ctx context.Context, r *CheckResult) error
    ListByMonitor(ctx context.Context, monitorID uuid.UUID, from, to time.Time, limit int, cursor string) ([]CheckResult, string, error)
    DailyUptime(ctx context.Context, monitorID uuid.UUID, days int, now time.Time) ([]UptimeDay, error)
    DeleteOlderThan(ctx context.Context, cutoff time.Time) (int64, error)
}

type MonitorStateRepository interface {
    Get(ctx context.Context, monitorID uuid.UUID) (*MonitorState, error)
    // ApplyResult es atómica (transacción): inserta resultado, actualiza estado y devuelve si cambió.
    ApplyResult(ctx context.Context, monitorID uuid.UUID, result CheckResult, failureThreshold, recoveryThreshold int, degradedLatencyMS *int) (MonitorState, bool, error)
}

type UserRepository interface {
    Create(ctx context.Context, u *User) error
    Update(ctx context.Context, u *User) error
    Delete(ctx context.Context, id uuid.UUID) error
    Get(ctx context.Context, id uuid.UUID) (*User, error)
    GetByEmail(ctx context.Context, email string) (*User, error)
    List(ctx context.Context, limit int, cursor string) ([]User, error)
    Count(ctx context.Context) (int64, error)
}

type RoleRepository interface {
    GetByName(ctx context.Context, name string) (*Role, error)
    GetByID(ctx context.Context, id uuid.UUID) (*Role, error)
    List(ctx context.Context) ([]Role, error)
}

type SessionRepository interface {
    Create(ctx context.Context, s *Session) error
    GetByTokenHash(ctx context.Context, hash string) (*Session, error)
    Delete(ctx context.Context, id uuid.UUID) error
    DeleteExpired(ctx context.Context, now time.Time) (int64, error)
}

type APITokenRepository interface {
    Create(ctx context.Context, t *APIToken) error
    GetByTokenHash(ctx context.Context, hash string) (*APIToken, error)
    ListByUser(ctx context.Context, userID uuid.UUID) ([]APIToken, error)
    Revoke(ctx context.Context, id, userID uuid.UUID) error
    Touch(ctx context.Context, id uuid.UUID, at time.Time) error
}

type AuditRepository interface {
    Insert(ctx context.Context, a *AuditLog) error
    List(ctx context.Context, limit int, cursor string) ([]AuditLog, error)
}

type StatusPageRepository interface {
    Create(ctx context.Context, p *StatusPage) error
    Update(ctx context.Context, p *StatusPage) error
    Delete(ctx context.Context, id uuid.UUID) error
    Get(ctx context.Context, id uuid.UUID) (*StatusPage, error)
    GetBySlug(ctx context.Context, slug string) (*StatusPage, error)
    List(ctx context.Context) ([]StatusPage, error)
    ListComponents(ctx context.Context, pageID uuid.UUID) ([]StatusPageComponent, error)
    CreateComponent(ctx context.Context, c *StatusPageComponent) error
    UpdateComponent(ctx context.Context, c *StatusPageComponent) error
    DeleteComponent(ctx context.Context, id, pageID uuid.UUID) error
}

type WorkspaceRepository interface {
    Get(ctx context.Context) (*WorkspaceSettings, error)
    Update(ctx context.Context, w *WorkspaceSettings) error
}

type StatusChangeEvent struct {
    MonitorID uuid.UUID
    From      MonitorStatus
    To        MonitorStatus
    At        time.Time
    Result    CheckResult
}

type StatusChangePublisher interface {
    PublishStatusChange(ctx context.Context, ev StatusChangeEvent) error
}
```

## 5. Contrato de checkers (`pkg/checkers`)

`pkg/checkers` es **autocontenido**: no importa `apps/server/internal/**`.

```go
package checkers

type Status string
const (
    StatusUp       Status = "up"
    StatusDegraded Status = "degraded"
    StatusDown     Status = "down"
)

type Result struct {
    Status   Status
    Latency  time.Duration
    Err      string
    Metadata map[string]any
}

type Checker interface {
    Type() string
    DisplayName() string
    Description() string
    Schema() json.RawMessage
    Validate(config json.RawMessage) error
    Check(ctx context.Context, config json.RawMessage) (Result, error)
}

type Descriptor struct {
    Type        string          `json:"type"`
    DisplayName string          `json:"display_name"`
    Description string          `json:"description"`
    Schema      json.RawMessage `json:"schema"`
}

type Registry interface {
    Register(c Checker) error
    Get(typeName string) (Checker, bool)
    Descriptors() []Descriptor
}

func NewRegistry() Registry
```

Semántica obligatoria:

- `Check` devuelve `error` **solo** por configuración inválida o fallo interno del checker.
- Un check fallido (timeout, conexión rechazada, status inesperado) es
  `Result{Status: StatusDown, Err: "<motivo>"}` con `error == nil`.
- `Validate` valida contra el JSON Schema y reglas semánticas; devuelve error de validación.
- `Result.Latency` mide el tiempo de la operación de red.
- `Metadata` es libre pero debe ser JSON-serializable y no contener secretos.

### 5.1 Config HTTP

```json
{
  "url": "https://example.com/health",
  "method": "GET",
  "headers": { "Accept": "application/json" },
  "body": "",
  "expected_status": [200],
  "body_contains": "\"status\":\"ok\"",
  "body_regex": "",
  "follow_redirects": true,
  "skip_tls_verify": false
}
```

Reglas: `url` requerida (http/https); `method` ∈ {GET, HEAD, POST}; `expected_status` default `[200]`;
timeout del contexto manda; `skip_tls_verify` deshabilitado por defecto; metadata incluye
`status_code`, `tls_expiry_days` si aplica y `redirects`.

### 5.2 Config TCP

```json
{ "host": "db.internal", "port": 5432, "send": "", "expect": "" }
```

Reglas: `host` requerido; `port` 1–65535; si `send` no está vacío se envía y, si `expect` no está
vacío, se espera esa subcadena.

### 5.3 Config ICMP

```json
{ "host": "1.1.1.1", "count": 1, "privileged": false }
```

Reglas: `host` requerido; `count` 1–10; `privileged=false` usa ICMP no privilegiado (UDP) con fallback
documentado; en contenedor puede requerir `CAP_NET_RAW` si `privileged=true`.

### 5.4 Subconjunto de JSON Schema soportado por el frontend

El frontend renderiza formularios para este subconjunto. Los checkers **no** pueden usar más:

- `type`: `object`, `string`, `integer`, `number`, `boolean`, `array`.
- `properties`, `required`, `title`, `description`, `default`.
- `enum`, `minimum`, `maximum`, `minLength`, `maxLength`, `pattern`, `format`
  (`uri`, `hostname`, `ipv4`).
- `array` con `items` de tipo `string` o `integer`.
- `object` anidado **solo** para `headers` con `additionalProperties: { "type": "string" }`.
- Cualquier otra cosa debe usar el editor JSON avanzado (fallback de la UI).

## 6. API HTTP (resumen; detalle en `api/openapi.yaml`)

Base `/api/v1`. Auth: cookie de sesión o `Authorization: Bearer <token>`.
Mutaciones con cookie requieren `X-CSRF-Token`.

### Auth
| Método | Ruta | Permiso |
|---|---|---|
| POST | `/auth/login` | público |
| POST | `/auth/logout` | sesión |
| GET | `/auth/me` | autenticado |
| POST | `/auth/change-password` | autenticado |

### Monitores
| Método | Ruta | Permiso |
|---|---|---|
| GET | `/monitors` | `monitor:read` |
| POST | `/monitors` | `monitor:write` |
| GET | `/monitors/{id}` | `monitor:read` |
| PATCH | `/monitors/{id}` | `monitor:write` |
| DELETE | `/monitors/{id}` | `monitor:write` |
| POST | `/monitors/{id}/check` | `monitor:write` |
| GET | `/monitors/{id}/results` | `result:read` |
| GET | `/monitors/{id}/uptime` | `result:read` |
| GET | `/monitor-types` | `monitor:read` |

### Grupos
| Método | Ruta | Permiso |
|---|---|---|
| GET | `/monitor-groups` | `group:read` |
| POST | `/monitor-groups` | `group:write` |
| GET | `/monitor-groups/{id}` | `group:read` |
| PATCH | `/monitor-groups/{id}` | `group:write` |
| DELETE | `/monitor-groups/{id}` | `group:write` |

### Status pages
| Método | Ruta | Permiso |
|---|---|---|
| GET | `/status-pages` | `statuspage:read` |
| POST | `/status-pages` | `statuspage:write` |
| GET | `/status-pages/{id}` | `statuspage:read` |
| PATCH | `/status-pages/{id}` | `statuspage:write` |
| DELETE | `/status-pages/{id}` | `statuspage:write` |
| GET | `/status-pages/{id}/components` | `statuspage:read` |
| POST | `/status-pages/{id}/components` | `statuspage:write` |
| PATCH | `/status-pages/{id}/components/{componentId}` | `statuspage:write` |
| DELETE | `/status-pages/{id}/components/{componentId}` | `statuspage:write` |

### Usuarios, roles, tokens, auditoría, ajustes
| Método | Ruta | Permiso |
|---|---|---|
| GET | `/users` | `user:read` |
| POST | `/users` | `user:write` |
| GET | `/users/{id}` | `user:read` |
| PATCH | `/users/{id}` | `user:write` |
| DELETE | `/users/{id}` | `user:write` |
| GET | `/roles` | `role:read` |
| GET | `/api-tokens` | autenticado (propios) |
| POST | `/api-tokens` | autenticado (propios) |
| DELETE | `/api-tokens/{id}` | autenticado (propios) |
| GET | `/audit-logs` | `audit:read` |
| GET | `/settings` | `settings:read` |
| PATCH | `/settings` | `settings:write` |
| GET | `/events` | autenticado (SSE, opcional MVP) |

### Público
| Método | Ruta | Auth |
|---|---|---|
| GET | `/status/{slug}` | público (HTML SSR) |
| GET | `/status/{slug}.json` | público (JSON) |
| GET | `/api/public/status-pages/{slug}` | público (JSON) |
| GET | `/healthz` | público |
| GET | `/readyz` | público |
| GET | `/metrics` | público (configurable) |

### Paginación
`?limit=50&cursor=<opaque>` → `{ "items": [...], "next_cursor": "..." | null }`.

### SSE (opcional MVP)
`GET /api/v1/events` → `text/event-stream`. Eventos:

```
event: monitor.status
data: {"monitor_id":"...","status":"down","at":"2026-01-01T00:00:00Z"}
```

Nombres: `monitor.status`, `check.result`, `incident.updated`, `maintenance.updated`.

## 7. RBAC: permisos y roles

Permisos:

```
monitor:read      monitor:write
group:read        group:write
result:read
statuspage:read   statuspage:write
user:read         user:write
role:read
audit:read
settings:read     settings:write
incident:read     incident:write
maintenance:read  maintenance:write
```

Roles built-in (seed):

| Rol | Permisos |
|---|---|
| `owner` | `*` |
| `admin` | todos excepto `*` |
| `editor` | `monitor:*`, `group:*`, `result:read`, `statuspage:*`, `incident:*`, `maintenance:*` |
| `viewer` | `monitor:read`, `group:read`, `result:read`, `statuspage:read`, `incident:read`, `maintenance:read` |

`*` concede todos los permisos. Un usuario con `owner` no puede ser eliminado si es el último owner.

## 8. Contrato de configuración (env vars)

| Variable | Default | Obligatoria | Descripción |
|---|---|---|---|
| `STATMAN_ENV` | `development` | no | `development` / `production` |
| `STATMAN_HTTP_ADDR` | `:8080` | no | Dirección HTTP |
| `STATMAN_PUBLIC_URL` | `http://localhost:8080` | no | URL pública para cookies/links |
| `STATMAN_DATABASE_URL` | — | **sí** | DSN PostgreSQL |
| `STATMAN_SESSION_SECRET` | — | **sí** (prod) | ≥32 bytes para firmar/derivar |
| `STATMAN_COOKIE_SECURE` | `true` en prod | no | Cookies `Secure` |
| `STATMAN_LOG_LEVEL` | `info` | no | `debug`/`info`/`warn`/`error` |
| `STATMAN_LOG_FORMAT` | `json` | no | `json`/`text` |
| `STATMAN_METRICS_ENABLED` | `true` | no | Expone `/metrics` |
| `STATMAN_CORS_ALLOWED_ORIGINS` | vacío | no | Lista separada por comas |
| `STATMAN_SCHEDULER_TICK_SECONDS` | `5` | no | Tick del scheduler |
| `STATMAN_RETENTION_DAYS` | `30` | no | Retención de `check_results` |
| `STATMAN_SSRF_ALLOW_PRIVATE` | `false` | no | Permite checks a rangos privados |
| `STATMAN_AUTO_MIGRATE` | `true` | no | Migraciones al arrancar |
| `STATMAN_SEED_ADMIN_EMAIL` | vacío | no | Bootstrap del primer owner |
| `STATMAN_SEED_ADMIN_PASSWORD` | vacío | no | Solo dev; nunca en prod |
| `STATMAN_ROLE` | `all-in-one` | no | `all-in-one` / `api` / `worker` (fase 2) |
| `STATMAN_LOGIN_RATE_LIMIT_ATTEMPTS` | `5` | no | Intentos de login por IP dentro de la ventana antes de 429 |
| `STATMAN_LOGIN_RATE_LIMIT_WINDOW_SECONDS` | `60` | no | Ventana deslizante del límite de login |

Puertos: HTTP `8080`. Métricas en el mismo servidor (`/metrics`).

## 9. Parámetros de seguridad fijos

- Argon2id: `memory=64*1024 KiB`, `iterations=3`, `parallelism=2`, `salt=16 bytes`, `key=32 bytes`.
- Sesión: token aleatorio 32 bytes (base64url), hash SHA-256 en DB, cookie `statman_session`,
  `HttpOnly`, `SameSite=Lax`, `Path=/`, TTL 7 días.
- CSRF: token aleatorio 32 bytes por sesión; cabecera `X-CSRF-Token`; comparación en tiempo constante.
- API token: `stm_<8-char-prefix>_<32-byte-base64url>`; se guarda solo SHA-256 y el prefijo.
- Login rate limit: 5 intentos / 15 min por IP+email (en memoria; documentar limitación multi-instancia).

## 10. Contrato de datos (nombres de tablas y columnas)

Ver `04-database.md`. Nombres canónicos que todos deben respetar:

```
roles(id, name, permissions, is_system, created_at)
users(id, email, password_hash, name, role_id, is_active, created_at, updated_at, last_login_at)
sessions(id, user_id, token_hash, csrf_hash, user_agent, ip, expires_at, created_at)
api_tokens(id, user_id, name, prefix, token_hash, scopes, expires_at, last_used_at, revoked_at, created_at)
workspace_settings(id, name, timezone, public_url, branding, updated_at)
monitor_groups(id, name, description, sort_order, created_at, updated_at)
monitors(id, group_id, name, description, type, config, interval_seconds, timeout_ms,
         failure_threshold, recovery_threshold, degraded_latency_ms, enabled, tags,
         next_run_at, created_at, updated_at)
monitor_state(monitor_id, status, consecutive_failures, consecutive_successes,
              last_checked_at, last_status_change_at, last_latency_ms, updated_at)
check_results(id, monitor_id, location_id, status, latency_ms, error, metadata, checked_at)
incidents(id, title, status, severity, started_at, resolved_at, created_by, is_auto, created_at, updated_at)
incident_updates(id, incident_id, status, body, created_by, created_at)
incident_components(incident_id, monitor_id)
maintenance_windows(id, title, description, starts_at, ends_at, recurrence_rule, status, created_at, updated_at)
maintenance_components(maintenance_id, monitor_id)
status_pages(id, name, slug, is_public, config, created_at, updated_at)
status_page_components(id, status_page_id, name, description, monitor_id, monitor_group_id,
                       sort_order, show_uptime, created_at, updated_at)
notification_channels(id, name, type, config, enabled, created_at, updated_at)
notification_rules(id, channel_id, monitor_id, group_id, severity, enabled, created_at)
audit_logs(id, actor_user_id, action, resource_type, resource_id, metadata, ip, created_at)
retention_policies(id, scope, retention_days, updated_at)
```

## 11. Contrato frontend ↔ API

- Tipos generados desde `api/openapi.yaml` con `openapi-typescript`.
- Cliente HTTP central en `apps/web/src/lib/api.ts`: base `/api/v1`, credenciales `include`,
  cabecera CSRF desde el estado de sesión, parseo RFC 7807, refresh de sesión en 401.
- Rutas del dashboard: `/login`, `/`, `/monitors`, `/monitors/new`, `/monitors/:id`, `/groups`,
  `/status-pages`, `/status-pages/:id`, `/users`, `/audit`, `/settings`.
- El formulario de monitor se genera desde `GET /monitor-types`; fallback a editor JSON si el schema
  excede el subconjunto soportado.
- La UI nunca inventa campos: usa los nombres exactos de este contrato.
