# 04 — Base de datos (agente `database`)

## 1. Misión

Ser la única fuente de verdad del esquema, migraciones, queries y capa `store`. Nadie más edita
`db/**`, `sqlc.yaml` ni `apps/server/internal/store/**`.

## 2. Depende de / bloquea

- **Depende de:** `03-contracts.md` (nombres y tipos canónicos).
- **Bloquea a:** `auth`, `scheduler-status`, `statuspage`, `api` (handlers), `backend-core` (wiring).

## 3. Entregables

```
db/migrations/00001_init.sql
db/migrations/00002_seed_roles.sql
db/queries/auth.sql
db/queries/monitors.sql
db/queries/groups.sql
db/queries/results.sql
db/queries/state.sql
db/queries/statuspages.sql
db/queries/workspace.sql
db/queries/audit.sql
db/queries/incidents.sql
db/queries/maintenance.sql
db/queries/retention.sql
sqlc.yaml
apps/server/internal/store/**.go
```

## 4. Esquema DDL (PostgreSQL 16)

Reglas: `timestamptz`, `text` + `CHECK` para enums, UUID con `gen_random_uuid()`, sin extensiones
obligatorias. `email` se normaliza a minúsculas en la app y es `UNIQUE`.

```sql
-- +goose Up
CREATE TABLE roles (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name        text NOT NULL UNIQUE,
    permissions text[] NOT NULL DEFAULT '{}',
    is_system   boolean NOT NULL DEFAULT false,
    created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE users (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    email         text NOT NULL UNIQUE,
    password_hash text NOT NULL,
    name          text NOT NULL,
    role_id       uuid NOT NULL REFERENCES roles(id),
    is_active     boolean NOT NULL DEFAULT true,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    last_login_at timestamptz
);
CREATE INDEX idx_users_role ON users(role_id);

CREATE TABLE sessions (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash text NOT NULL UNIQUE,
    csrf_hash  text NOT NULL,
    user_agent text NOT NULL DEFAULT '',
    ip         text NOT NULL DEFAULT '',
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_sessions_user ON sessions(user_id);
CREATE INDEX idx_sessions_expires ON sessions(expires_at);

CREATE TABLE api_tokens (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name         text NOT NULL,
    prefix       text NOT NULL,
    token_hash   text NOT NULL UNIQUE,
    scopes       text[] NOT NULL DEFAULT '{}',
    expires_at   timestamptz,
    last_used_at timestamptz,
    revoked_at   timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_api_tokens_user ON api_tokens(user_id);

CREATE TABLE workspace_settings (
    id         integer PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    name       text NOT NULL DEFAULT 'Statman',
    timezone   text NOT NULL DEFAULT 'UTC',
    public_url text NOT NULL DEFAULT '',
    branding   jsonb NOT NULL DEFAULT '{}'::jsonb,
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE monitor_groups (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name        text NOT NULL,
    description text NOT NULL DEFAULT '',
    sort_order  integer NOT NULL DEFAULT 0,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE monitors (
    id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    group_id           uuid REFERENCES monitor_groups(id) ON DELETE SET NULL,
    name               text NOT NULL,
    description        text NOT NULL DEFAULT '',
    type               text NOT NULL CHECK (type IN ('http','tcp','icmp')),
    config             jsonb NOT NULL DEFAULT '{}'::jsonb,
    interval_seconds   integer NOT NULL DEFAULT 60 CHECK (interval_seconds >= 10),
    timeout_ms         integer NOT NULL DEFAULT 10000 CHECK (timeout_ms BETWEEN 100 AND 120000),
    failure_threshold  integer NOT NULL DEFAULT 3 CHECK (failure_threshold >= 1),
    recovery_threshold integer NOT NULL DEFAULT 1 CHECK (recovery_threshold >= 1),
    degraded_latency_ms integer CHECK (degraded_latency_ms IS NULL OR degraded_latency_ms > 0),
    enabled            boolean NOT NULL DEFAULT true,
    tags               text[] NOT NULL DEFAULT '{}',
    next_run_at        timestamptz NOT NULL DEFAULT now(),
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_monitors_due ON monitors(enabled, next_run_at);
CREATE INDEX idx_monitors_group ON monitors(group_id);
CREATE INDEX idx_monitors_tags ON monitors USING gin(tags);

CREATE TABLE monitor_state (
    monitor_id            uuid PRIMARY KEY REFERENCES monitors(id) ON DELETE CASCADE,
    status                text NOT NULL DEFAULT 'unknown'
                          CHECK (status IN ('unknown','up','degraded','down')),
    consecutive_failures  integer NOT NULL DEFAULT 0,
    consecutive_successes integer NOT NULL DEFAULT 0,
    last_checked_at       timestamptz,
    last_status_change_at timestamptz,
    last_latency_ms       integer,
    updated_at            timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE check_results (
    id          bigserial PRIMARY KEY,
    monitor_id  uuid NOT NULL REFERENCES monitors(id) ON DELETE CASCADE,
    location_id text NOT NULL DEFAULT 'local',
    status      text NOT NULL CHECK (status IN ('unknown','up','degraded','down')),
    latency_ms  integer NOT NULL DEFAULT 0,
    error       text NOT NULL DEFAULT '',
    metadata    jsonb NOT NULL DEFAULT '{}'::jsonb,
    checked_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_results_monitor_time ON check_results(monitor_id, checked_at DESC);
CREATE INDEX idx_results_checked_at ON check_results USING brin(checked_at);

CREATE TABLE incidents (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    title       text NOT NULL,
    status      text NOT NULL DEFAULT 'investigating'
                CHECK (status IN ('investigating','identified','monitoring','resolved')),
    severity    text NOT NULL DEFAULT 'minor'
                CHECK (severity IN ('minor','major','critical','maintenance')),
    started_at  timestamptz NOT NULL DEFAULT now(),
    resolved_at timestamptz,
    created_by  uuid REFERENCES users(id) ON DELETE SET NULL,
    is_auto     boolean NOT NULL DEFAULT false,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE incident_updates (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    incident_id uuid NOT NULL REFERENCES incidents(id) ON DELETE CASCADE,
    status      text NOT NULL
                CHECK (status IN ('investigating','identified','monitoring','resolved')),
    body        text NOT NULL,
    created_by  uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_incident_updates_incident ON incident_updates(incident_id, created_at DESC);

CREATE TABLE incident_components (
    incident_id uuid NOT NULL REFERENCES incidents(id) ON DELETE CASCADE,
    monitor_id  uuid NOT NULL REFERENCES monitors(id) ON DELETE CASCADE,
    PRIMARY KEY (incident_id, monitor_id)
);

CREATE TABLE maintenance_windows (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    title           text NOT NULL,
    description     text NOT NULL DEFAULT '',
    starts_at       timestamptz NOT NULL,
    ends_at         timestamptz NOT NULL,
    recurrence_rule text NOT NULL DEFAULT '',
    status          text NOT NULL DEFAULT 'scheduled'
                    CHECK (status IN ('scheduled','in_progress','completed','cancelled')),
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    CHECK (ends_at > starts_at)
);

CREATE TABLE maintenance_components (
    maintenance_id uuid NOT NULL REFERENCES maintenance_windows(id) ON DELETE CASCADE,
    monitor_id     uuid NOT NULL REFERENCES monitors(id) ON DELETE CASCADE,
    PRIMARY KEY (maintenance_id, monitor_id)
);

CREATE TABLE status_pages (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name       text NOT NULL,
    slug       text NOT NULL UNIQUE,
    is_public  boolean NOT NULL DEFAULT true,
    config     jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE status_page_components (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    status_page_id   uuid NOT NULL REFERENCES status_pages(id) ON DELETE CASCADE,
    name             text NOT NULL,
    description      text NOT NULL DEFAULT '',
    monitor_id       uuid REFERENCES monitors(id) ON DELETE SET NULL,
    monitor_group_id uuid REFERENCES monitor_groups(id) ON DELETE SET NULL,
    sort_order       integer NOT NULL DEFAULT 0,
    show_uptime      boolean NOT NULL DEFAULT true,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    CHECK (NOT (monitor_id IS NOT NULL AND monitor_group_id IS NOT NULL))
);
CREATE INDEX idx_sp_components_page ON status_page_components(status_page_id, sort_order);

CREATE TABLE notification_channels (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name       text NOT NULL,
    type       text NOT NULL,
    config     jsonb NOT NULL DEFAULT '{}'::jsonb,
    enabled    boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE notification_rules (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    channel_id uuid NOT NULL REFERENCES notification_channels(id) ON DELETE CASCADE,
    monitor_id uuid REFERENCES monitors(id) ON DELETE CASCADE,
    group_id   uuid REFERENCES monitor_groups(id) ON DELETE CASCADE,
    severity   text NOT NULL DEFAULT 'critical',
    enabled    boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE audit_logs (
    id            bigserial PRIMARY KEY,
    actor_user_id uuid REFERENCES users(id) ON DELETE SET NULL,
    action        text NOT NULL,
    resource_type text NOT NULL,
    resource_id   text NOT NULL DEFAULT '',
    metadata      jsonb NOT NULL DEFAULT '{}'::jsonb,
    ip            text NOT NULL DEFAULT '',
    created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_audit_created ON audit_logs(created_at DESC);
CREATE INDEX idx_audit_actor ON audit_logs(actor_user_id);

CREATE TABLE retention_policies (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    scope          text NOT NULL UNIQUE
                   CHECK (scope IN ('check_results','audit_logs','sessions')),
    retention_days integer NOT NULL CHECK (retention_days >= 1),
    updated_at     timestamptz NOT NULL DEFAULT now()
);

INSERT INTO workspace_settings (id) VALUES (1) ON CONFLICT DO NOTHING;
INSERT INTO retention_policies (scope, retention_days) VALUES
    ('check_results', 30), ('audit_logs', 90), ('sessions', 7)
ON CONFLICT (scope) DO NOTHING;
```

`-- +goose Down`: `DROP TABLE` en orden inverso respetando FKs.

### Migración 00002 — roles

```sql
-- +goose Up
INSERT INTO roles (name, permissions, is_system) VALUES
  ('owner',  ARRAY['*'], true),
  ('admin',  ARRAY[
     'monitor:read','monitor:write','group:read','group:write','result:read',
     'statuspage:read','statuspage:write','user:read','user:write','role:read',
     'audit:read','settings:read','settings:write','incident:read','incident:write',
     'maintenance:read','maintenance:write'], true),
  ('editor', ARRAY[
     'monitor:read','monitor:write','group:read','group:write','result:read',
     'statuspage:read','statuspage:write','incident:read','incident:write',
     'maintenance:read','maintenance:write'], true),
  ('viewer', ARRAY[
     'monitor:read','group:read','result:read','statuspage:read',
     'incident:read','maintenance:read'], true)
ON CONFLICT (name) DO NOTHING;
```

No se siembra el usuario admin en SQL: lo crea `auth` al arrancar si no hay usuarios y existen
`STATMAN_SEED_ADMIN_EMAIL`/`STATMAN_SEED_ADMIN_PASSWORD` (solo desarrollo).

## 5. sqlc

```yaml
version: "2"
sql:
  - engine: "postgresql"
    queries: "db/queries"
    schema: "db/migrations"
    gen:
      go:
        package: "store"
        out: "apps/server/internal/store"
        sql_package: "pgx/v5"
        emit_json_tags: true
        emit_pointers_for_null_types: true
        emit_empty_slices: true
        overrides:
          - db_type: "uuid"
            go_type: "github.com/google/uuid.UUID"
          - db_type: "uuid"
            nullable: true
            go_type: "github.com/google/uuid.UUID"
            pointer: true
          - db_type: "timestamptz"
            go_type: "time.Time"
          - db_type: "timestamptz"
            nullable: true
            go_type: "time.Time"
            pointer: true
          - db_type: "text"
            go_type: "string"
          - db_type: "text"
            nullable: true
            go_type: "string"
            pointer: true
          - db_type: "jsonb"
            go_type: "encoding/json.RawMessage"
```

Notas:

- Si sqlc no parsea correctamente las anotaciones de goose, añade `db/schema.sql` consolidado y apunta
  `schema` ahí; documenta la decisión en `STATUS.md`. Nunca dupliques queries.
- Genera con `sqlc generate`. No edites `internal/store/*.go` generado.
- Añade adaptadores manuales en `apps/server/internal/store/adapters.go` que implementen los puertos de
  `domain` (métodos con nombre exacto del contrato) y traduzcan errores de pgx a `domain.Err*`.

## 6. Queries mínimas por archivo

- `auth.sql`: `GetUserByEmail`, `GetUserByID`, `CreateUser`, `ListUsers`, `CountUsers`,
  `UpdateUser`, `DeleteUser`, `UpdateLastLogin`, `GetRoleByName`, `GetRoleByID`, `ListRoles`,
  `CreateSession`, `GetSessionByTokenHash`, `DeleteSession`, `DeleteExpiredSessions`,
  `CreateAPIToken`, `GetAPITokenByTokenHash`, `ListAPITokensByUser`, `RevokeAPIToken`,
  `TouchAPIToken`.
- `monitors.sql`: `CreateMonitor`, `UpdateMonitor`, `DeleteMonitor`, `GetMonitor`, `ListMonitors`,
  `ListDueMonitors`, `UpdateMonitorNextRun`.
- `groups.sql`: `CreateGroup`, `UpdateGroup`, `DeleteGroup`, `GetGroup`, `ListGroups`.
- `results.sql`: `InsertCheckResult`, `ListResultsByMonitor` (cursor por `id` descendente),
  `DailyUptime` (agrupa por día UTC), `DeleteOldResults`.
- `state.sql`: `GetMonitorState`, `ApplyCheckResult` (transacción: inserta resultado, actualiza
  `monitor_state`, devuelve estado y `status_changed`).
- `statuspages.sql`: CRUD de páginas y componentes, `GetStatusPageBySlug`.
- `workspace.sql`: `GetWorkspaceSettings`, `UpdateWorkspaceSettings`.
- `audit.sql`: `InsertAuditLog`, `ListAuditLogs`.
- `incidents.sql`, `maintenance.sql`: CRUD mínimo (fase 2 puede ampliar).
- `retention.sql`: `GetRetentionPolicy`, `UpsertRetentionPolicy`.

## 7. `ApplyCheckResult` (invariante crítica)

Debe ejecutarse en una transacción y calcular:

```
if result.status == 'up' or result.status == 'degraded':
    consecutive_successes += 1
    consecutive_failures = 0
    if consecutive_successes >= recovery_threshold:
        new_status = result.status
else (down):
    consecutive_failures += 1
    consecutive_successes = 0
    if consecutive_failures >= failure_threshold:
        new_status = 'down'
    else:
        new_status = current_status  (si era unknown, se mantiene unknown)
status_changed = (new_status != current_status)
last_checked_at = result.checked_at
last_latency_ms = result.latency_ms
if status_changed: last_status_change_at = result.checked_at
```

`degraded` se decide en el checker/executor comparando latencia con `degraded_latency_ms`; si el valor
es `NULL`, un check exitoso siempre es `up`.

## 8. TimescaleDB opcional

No incluir Timescale en la migración base. Añadir `db/migrations/optional/00010_timescale.sql`
(documentado, no automático) con:

```sql
CREATE EXTENSION IF NOT EXISTS timescaledb;
SELECT create_hypertable('check_results', 'checked_at', if_not_exists => TRUE,
                         migrate_data => TRUE);
```

El código no debe asumir Timescale. Documenta en `deploy/README` cómo activarlo (perfil compose).

## 9. Seed de desarrollo

Además de roles y workspace, un `deploy/seed.dev.sql` (propiedad de `devops`) puede insertar un grupo
y un monitor demo. El usuario admin lo crea `auth`, no SQL.

## 10. Tests y Done

- [ ] `goose up` desde cero y `goose down` hasta cero funcionan.
- [ ] `sqlc generate` sin errores ni diffs inesperados.
- [ ] Testcontainers: migrar, insertar, consultar y verificar constraints.
- [ ] `ApplyCheckResult` cubierto con casos: unknown→up, up→down tras umbral, down→up por recovery,
      degraded por latencia, sin cambio de estado.
- [ ] `ListDueMonitors` respeta `enabled` y `next_run_at`, con `FOR UPDATE SKIP LOCKED`.
- [ ] `DailyUptime` devuelve días UTC completos y porcentajes correctos.
- [ ] Adaptadores implementan **todos** los puertos de `domain` (compilación lo demuestra).
- [ ] Fila actualizada en `STATUS.md`.
