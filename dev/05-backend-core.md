# 05 — Backend core (agente `backend-core`)

## 1. Misión

Crear los cimientos compilables del servidor: módulo Go, dominio, configuración, plataforma y
composition root. Todo lo demás se apoya en tu trabajo, así que prioriza **interfaces estables** y
un `go build ./...` verde desde el primer commit.

## 2. Depende de / bloquea

- **Depende de:** nada (Wave 0).
- **Bloquea a:** todos los agentes del servidor.

## 3. Propiedad (write scope)

```
go.mod
go.sum
apps/server/cmd/statman/main.go
apps/server/internal/config/**
apps/server/internal/domain/**
apps/server/internal/platform/**
apps/server/internal/app/**
apps/server/web/embed.go
apps/server/web/dist/index.html   (placeholder)
docs/adr/0001..0005
```

No edites `internal/store`, `internal/api`, `internal/auth`, `pkg/checkers` ni migraciones.

## 4. Entregables y orden

### 4.1 `go.mod`

- `module statman`, Go 1.23.
- Añade **todas** las dependencias aprobadas de `03-contracts.md` §1 en Wave 0 para que ningún otro
  agente necesite tocar `go.mod`.
- `go mod tidy` y `go build ./...`.

### 4.2 `internal/domain`

- `entities.go`: todas las entidades y enums de `03-contracts.md` §2.
- `errors.go`: errores de `03-contracts.md` §3.
- `ports.go`: todas las interfaces de repositorio, `Clock`, `StatusChangePublisher`,
  `StatusChangeEvent` de §4.
- `validation.go`: helpers de validación puros (email, slug, intervalo, timeout, tags).
- Sin imports de infraestructura. Tests unitarios de validaciones.

### 4.3 `internal/config`

- Struct `Config` con todos los env vars de `03-contracts.md` §8.
- `Load() (*Config, error)` con defaults, parseo y validación (ej.: en producción
  `STATMAN_SESSION_SECRET` obligatorio y ≥32 bytes; `STATMAN_DATABASE_URL` obligatorio).
- `STATMAN_SEED_ADMIN_PASSWORD` solo se acepta si `STATMAN_ENV != production`.
- Tests de defaults y errores de validación.

### 4.4 `internal/platform`

- `logger`: constructor `slog` según `STATMAN_LOG_FORMAT`/`LEVEL`, con `request_id` y `monitor_id`.
- `db`: `pgxpool.New` con timeouts y ping; helper de transacción `WithTx`.
- `metrics`: registro Prometheus (contadores de checks, histograma de latencia, gauge de monitores).
- `httpserver`: servidor chi base con middleware `RequestID`, `RealIP`, `Recoverer`, logger,
  cabeceras de seguridad y timeouts (`ReadHeaderTimeout`, `ReadTimeout`, `WriteTimeout`, `IdleTimeout`).
- `clock`: `SystemClock` y `FakeClock` para tests.
- `migrate`: ejecuta goose sobre `db/migrations` si `STATMAN_AUTO_MIGRATE=true`.
- Tests de `httpserver` y `clock`.

### 4.5 `internal/app`

- Composition root: construye config → logger → pool → store (cuando exista) → servicios → router.
- En Wave 0 puede montar solo `/healthz`, `/readyz` y `/metrics`; deja funciones `buildX` preparadas
  para que Wave 2 conecte auth/scheduler/api sin reescribir.
- Expone `App` con `Run(ctx) error` y `Shutdown(ctx)`.

### 4.6 `cmd/statman`

- Comandos con `cobra` (o flags si se prefiere, pero estable):
  - `statman serve` (default): arranca todo.
  - `statman migrate up|down`.
  - `statman version`.
- Graceful shutdown con `signal.NotifyContext`, timeout de 10s.
- Nunca loguear `STATMAN_DATABASE_URL` ni secretos.

### 4.7 Frontend embebido

- `apps/server/web/embed.go` con `//go:embed all:dist` y `FS embed.FS`.
- `apps/server/web/dist/index.html` placeholder mínimo para que compile antes del build real.
- El router servirá el SPA en rutas no-API con fallback a `index.html` (lo conecta `api` en Wave 2;
  tú expones el FS).

### 4.8 ADRs

Redacta `docs/adr/0001-modular-monolith.md`, `0002-postgres-river-queue.md`,
`0003-checker-plugin-contract.md`, `0004-single-org-now.md`, `0005-ssr-status-page.md`.

## 5. Invariantes

- `internal/domain` sin dependencias de infraestructura.
- Nada de `os.Getenv` fuera de `internal/config`.
- Nada de `log.Fatal` salvo en `main`.
- Errores siempre envueltos con contexto.
- El servidor arranca sin frontend construido (placeholder) y sin DB en modo test unitario.

## 6. Tests y Done

- [ ] `go build ./...` verde.
- [ ] `go test ./...` verde.
- [ ] `go vet ./...` limpio.
- [ ] `statman serve` responde `/healthz` 200 y `/readyz` 503 sin DB.
- [ ] `config.Load` cubre defaults, producción sin secret y env inválidos.
- [ ] `go.mod` contiene todas las dependencias aprobadas.
- [ ] ADRs escritos.
- [ ] Fila actualizada en `STATUS.md` con handoff para `database`, `auth`, `scheduler-status`, `api`.
