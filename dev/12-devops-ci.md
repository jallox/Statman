# 12 — DevOps y CI (agente `devops`)

## 1. Misión

Hacer que el proyecto se construya, se pruebe y se despliegue con un comando. Eres el dueño de la
experiencia self-hosted.

## 2. Depende de / bloquea

- **Depende de:** nada para configurar (Wave 0); se valida cuando exista código.
- **Bloquea a:** `qa` (CI), despliegue y verificación del master.

## 3. Propiedad (write scope)

```
Taskfile.yml
.github/**
deploy/**
Dockerfile
Dockerfile.agent          # placeholder fase 3
.dockerignore
.golangci.yml
.editorconfig
.gitignore
.env.example
LICENSE
README.md                 # raíz del repo
```

No edites código Go, `go.mod`, migraciones ni el frontend.

## 4. Entregables

### 4.1 `Taskfile.yml`

Comandos (nombres estables, usados por CI y agentes):

```yaml
tasks:
  build:        # go build ./... + pnpm --dir apps/web build
  build:server: # go build -o bin/statman ./apps/server/cmd/statman
  web:          # pnpm --dir apps/web build
  dev:          # docker compose up postgres + go run
  test:         # go test ./... + pnpm --dir apps/web test
  test:integration: # go test -tags=integration ./tests/integration/...
  lint:         # golangci-lint run ./... + pnpm --dir apps/web lint
  fmt:          # gofmt -w . + pnpm --dir apps/web format
  generate:     # sqlc generate + oapi-codegen + openapi-typescript
  migrate:up:   # go run ./apps/server/cmd/statman migrate up
  migrate:down: # ...
  compose:up:   # docker compose -f deploy/docker-compose.yml up --build
  compose:down: # ...
  seed:dev:     # psql -f deploy/seed.dev.sql
  ci:           # lint + test + build
```

### 4.2 Dockerfile (multi-stage)

- Stage `web`: Node 22, `pnpm install --frozen-lockfile`, `pnpm build`, salida a `/out/dist`.
- Stage `go`: Go 1.23, `CGO_ENABLED=0`, build estático de `statman`.
- Stage final: `gcr.io/distroless/static-debian12:nonroot` (o `alpine` si se necesita shell),
  binario + frontend embebido (ya va en el binario), `USER nonroot`, `EXPOSE 8080`,
  `ENTRYPOINT ["/statman", "serve"]`.
- `HEALTHCHECK` con `/healthz`.
- Sin secretos en capas. `.dockerignore` excluye `.git`, `node_modules`, `dist`, `bin`, tests.

### 4.3 Compose (`deploy/docker-compose.yml`)

- Servicios: `postgres:16-alpine` (volumen, healthcheck), `server` (build, depends_on healthy,
  env desde `.env`, puerto `8080:8080`).
- Perfil `timescale`: `timescale/timescaledb:latest-pg16` en lugar de postgres (documenta que el
  esquema base no lo requiere).
- Perfil `dev`: monta `./deploy/seed.dev.sql` (opcional).
- `restart: unless-stopped`, límites de memoria razonables.
- `.env.example` con todas las variables de `03-contracts.md` §8 y valores seguros de ejemplo
  (nunca secretos reales).

### 4.4 CI (`.github/workflows/ci.yml`)

- Trigger: push y PR.
- Jobs:
  1. `lint`: `golangci-lint`, `gofmt -l`, `pnpm lint`.
  2. `test`: `go test ./...` + `pnpm test`, con servicio Postgres 16 y `TESTCONTAINERS` deshabilitado
     si se usa el servicio.
  3. `integration`: `go test -tags=integration ./tests/integration/...` con Postgres.
  4. `build`: `go build ./...`, `pnpm build`, `docker build`.
- Cache: Go modules, pnpm store, Docker layers.
- Sin secretos reales. `STATMAN_SEED_ADMIN_PASSWORD` solo en tests.

### 4.5 Lint

- `.golangci.yml`: `govet`, `errcheck`, `staticcheck`, `ineffassign`, `unused`, `gosimple`,
  `revive` (reglas suaves), `gosec`, `bodyclose`, `noctx`, `sqlclosecheck`, `depguard` con reglas de
  `01-architecture.md` §4 (prohibir que `internal/domain` importe infraestructura y que
  `pkg/checkers` importe `apps/server/internal`).
- `.editorconfig`: LF, UTF-8, 2 espacios TS/JSON/YAML, tabs Go (gofmt).
- `.gitignore`: `bin/`, `dist/`, `node_modules/`, `.env`, `*.local`, `coverage/`, `.DS_Store`.

### 4.6 Licencia y README

- `LICENSE`: **AGPL-3.0** completa.
- `README.md` raíz: qué es, features, quickstart con Docker Compose, variables, arquitectura de un
  vistazo, enlaces a `dev/` y `docs/adr/`, cómo contribuir y cómo correr tests.

### 4.7 Seed de desarrollo (`deploy/seed.dev.sql`)

- Grupo “Demo”, monitor HTTP a `https://example.com` cada 60s, status page `demo` con componente.
- No crear usuarios (los crea `auth` con el seed de env).

## 5. Tests y Done

- [ ] `task ci` verde cuando el código exista.
- [ ] `docker compose -f deploy/docker-compose.yml up --build` levanta server + postgres y `/healthz`
      responde 200.
- [ ] Migraciones automáticas al arrancar.
- [ ] CI cachea y no filtra secretos.
- [ ] `LICENSE` AGPL-3.0 presente.
- [ ] `.env.example` completo y sin valores reales.
- [ ] Fila actualizada en `STATUS.md` con handoff para `qa` y `master`.
