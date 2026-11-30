# Statmon

Statmon is a self-hosted, open-source platform for monitoring services and publishing their status. It combines multi-protocol checks with public status pages, role-based access control, API tokens, audit logging and scheduled uptime tracking in a single deployable service.

Statmon is licensed under the [GNU AGPL v3](LICENSE).

> Statmon is an MVP under active development. The module boundaries, contracts and deployment are stable; product features continue to land wave by wave. See [`dev/STATUS.md`](dev/STATUS.md) for current progress.

## Features

- HTTP, TCP and ICMP checks with JSON Schema-driven configuration and forms.
- PostgreSQL-backed scheduler and job queue (River), no Redis required.
- Dashboard for monitors, groups, status pages, users and audit logs.
- Public status pages rendered server-side with a JSON API.
- Argon2id passwords, opaque sessions, CSRF protection, scoped API tokens and RBAC.
- Structured JSON logs, Prometheus metrics, `/healthz` and `/readyz` endpoints.
- Automatic database migrations on startup (configurable).
- Single binary with the frontend embedded, plus a non-root distroless Docker image.
- Optional TimescaleDB profile for long-term check result retention.
- Configurable retention, SSRF guard, CORS and scheduler cadence.

## Quickstart with Docker Compose

Requirements: Docker with the Compose plugin.

```bash
cp .env.example .env
# Replace STATMAN_SESSION_SECRET with a random value of at least 32 bytes:
#   openssl rand -base64 48
docker compose --env-file .env -f deploy/docker-compose.yml up --build
```

The server listens on <http://localhost:8080>. Verify it with:

```bash
curl http://localhost:8080/healthz
```

Migrations run automatically on startup (`STATMAN_AUTO_MIGRATE=true`). To create the first owner, set `STATMAN_SEED_ADMIN_EMAIL` and `STATMAN_SEED_ADMIN_PASSWORD` in `.env` before the first start. The password seed is for development only and is rejected in production.

Load the demo group, monitor and status page:

```bash
docker compose --env-file .env -f deploy/docker-compose.yml --profile dev run --rm seed
```

Stop the stack:

```bash
docker compose --env-file .env -f deploy/docker-compose.yml down
```

### Production notes

Before exposing Statmon publicly:

- Set `STATMAN_ENV=production`, a random `STATMAN_SESSION_SECRET` of at least 32 bytes, a strong
  `STATMAN_POSTGRES_PASSWORD`, and `STATMAN_PUBLIC_URL` to the public HTTPS URL.
- Keep `STATMAN_COOKIE_SECURE=true` (the production default) and terminate TLS in a reverse proxy.
  Expose only the Statmon HTTP port; do not publish PostgreSQL.
- Bootstrap the first owner once with `STATMAN_ENV=development` and
  `STATMAN_SEED_ADMIN_EMAIL`/`STATMAN_SEED_ADMIN_PASSWORD`, then remove the seed variables and
  restart with `STATMAN_ENV=production`. The seed password is intentionally rejected in production.
- PostgreSQL and Timescale ports are bound to `127.0.0.1` in the reference compose file. Remove
  those mappings entirely if you do not need host access.
- Back up the `postgres-data` volume and keep `STATMAN_AUTO_MIGRATE=true` for normal upgrades.

### TimescaleDB

The base schema only needs PostgreSQL 16. To run the optional TimescaleDB image:

```bash
# Set STATMAN_DB_HOST=timescale in .env first.
docker compose --env-file .env -f deploy/docker-compose.yml --profile timescale up --build
```

The Timescale profile is additive and publishes its PostgreSQL port on `5433` by default. Enabling the hypertable migration is documented in [`dev/04-database.md`](dev/04-database.md).

## Configuration

All runtime configuration is supplied through environment variables. Start from [`.env.example`](.env.example); never commit a real `.env`.

| Variable | Default | Required | Description |
|---|---|---|---|
| `STATMAN_ENV` | `development` | no | `development` or `production` |
| `STATMAN_HTTP_ADDR` | `:8080` | no | HTTP listen address |
| `STATMAN_PUBLIC_URL` | `http://localhost:8080` | no | Public URL used in cookies and links |
| `STATMAN_DATABASE_URL` | — | yes | PostgreSQL DSN |
| `STATMAN_SESSION_SECRET` | — | yes in production | At least 32 bytes for session signing |
| `STATMAN_COOKIE_SECURE` | `true` in production | no | Mark cookies as `Secure` |
| `STATMAN_LOG_LEVEL` | `info` | no | `debug`, `info`, `warn` or `error` |
| `STATMAN_LOG_FORMAT` | `json` | no | `json` or `text` |
| `STATMAN_METRICS_ENABLED` | `true` | no | Expose `/metrics` |
| `STATMAN_CORS_ALLOWED_ORIGINS` | empty | no | Comma-separated allowed origins |
| `STATMAN_SCHEDULER_TICK_SECONDS` | `5` | no | Scheduler tick interval |
| `STATMAN_RETENTION_DAYS` | `30` | no | Retention for `check_results` |
| `STATMAN_SSRF_ALLOW_PRIVATE` | `false` | no | Allow checks against private ranges |
| `STATMAN_AUTO_MIGRATE` | `true` | no | Run migrations on startup |
| `STATMAN_SEED_ADMIN_EMAIL` | empty | no | Bootstrap the first owner |
| `STATMAN_SEED_ADMIN_PASSWORD` | empty | no | Development only; rejected in production |
| `STATMAN_ROLE` | `all-in-one` | no | `all-in-one`, `api` or `worker` (phase 2) |

Docker Compose also reads these helpers from `.env`:

| Variable | Default | Description |
|---|---|---|
| `STATMAN_HTTP_PORT` | `8080` | Host port for the server |
| `STATMAN_POSTGRES_USER` | `statman` | PostgreSQL user |
| `STATMAN_POSTGRES_PASSWORD` | `statman` | PostgreSQL password (development value) |
| `STATMAN_POSTGRES_DB` | `statman` | PostgreSQL database |
| `STATMAN_POSTGRES_PORT` | `5432` | Host port for PostgreSQL (bound to `127.0.0.1`) |
| `STATMAN_TIMESCALE_PORT` | `5433` | Host port for the Timescale profile (bound to `127.0.0.1`) |
| `STATMAN_DB_HOST` | `postgres` | Database host used by the server (`timescale` for the profile) |

## Architecture at a Glance

```
apps/web (React + TypeScript SPA)  ──embedded──►  apps/server (Go)
                                                     │
        ┌────────────────────────────────────────────┼───────────────────────────┐
        │ API (chi + OpenAPI)   Auth/RBAC   Scheduler (River)   Status page SSR │
        └────────────────────────────────────────────┴───────────────────────────┘
                                                     │
                                            internal/domain (ports)
                                                     │
                              pkg/checkers (HTTP/TCP/ICMP) + internal/store
                                                     │
                                               PostgreSQL 16
```

The backend is a modular monolith with hexagonal boundaries: `internal/domain` holds entities and ports, adapters implement them, and `internal/app` wires everything. `pkg/checkers` is self-contained so the future probe agent can reuse it. The frontend is built into `apps/server/web/dist` and embedded in the binary.

More detail:

- [`dev/01-architecture.md`](dev/01-architecture.md) — components, layers and dependency rules.
- [`dev/02-conventions.md`](dev/02-conventions.md) — code, API, database and testing conventions.
- [`dev/03-contracts.md`](dev/03-contracts.md) — frozen domain types, ports, endpoints and environment contract.
- [`docs/DEPLOYMENT.md`](docs/DEPLOYMENT.md) — local setup, production operations and deployment options.
- [`docs/adr/`](docs/adr) — architecture decision records.

## Repository Layout

```
apps/server/        Go server (API, auth, scheduler, status page, store)
apps/web/           React dashboard (Vite + Tailwind + shadcn/ui)
pkg/checkers/       Reusable checker registry and HTTP/TCP/ICMP implementations
db/                 Goose migrations and sqlc queries
api/                OpenAPI 3.1 contract and code generation config
deploy/             Docker Compose reference stack and development seed
dev/                Multi-agent development protocol and contracts
docs/adr/           Architecture decision records
tests/              Integration and end-to-end tests
```

## Local Development

Requirements: Go 1.23+, Node.js 22+, pnpm 12+, Docker (for PostgreSQL), and optionally [Task](https://taskfile.dev/) 3.

```bash
cp .env.example .env
go mod download
pnpm --dir apps/web install
task dev
```

`task dev` starts PostgreSQL from `deploy/docker-compose.yml` and runs the server with the environment from `.env`. When the frontend is available, `task web` builds it into `apps/server/web/dist`.

Useful tasks:

```bash
task build              # go build ./... and pnpm build
task build:server       # binary at bin/statman
task test               # Go and web unit tests
task test:integration   # integration tests
task lint               # golangci-lint and pnpm lint
task fmt                # gofmt and pnpm format
task generate           # sqlc, oapi-codegen and openapi-typescript
task migrate:up         # apply migrations
task migrate:down       # roll back the latest migration
task compose:up         # Docker Compose stack
task compose:down       # stop the stack
task seed:dev           # load deploy/seed.dev.sql
task ci                 # lint + test + build
```

## Testing

```bash
go test ./...
go test -tags=integration ./tests/integration/...
pnpm --dir apps/web test
```

Integration tests expect a PostgreSQL 16 instance and are guarded by the `integration` build tag. In CI, PostgreSQL runs as a service container. Testcontainers-based tests can be used locally; CI disables them through `TESTCONTAINERS=disabled`.

CI runs lint, unit tests, integration tests and builds on every push and pull request. See [`.github/workflows/ci.yml`](.github/workflows/ci.yml).

## Contributing

Read [`dev/README.md`](dev/README.md) and [`dev/00-master-agent.md`](dev/00-master-agent.md) before changing code. Shared types, endpoints, tables and environment variables are frozen in [`dev/03-contracts.md`](dev/03-contracts.md); propose changes instead of altering them unilaterally.

- Use Conventional Commits in English, for example `feat(api): add monitor results endpoint`.
- Keep changes inside the owning module and add tests for new behaviour.
- Never commit secrets, tokens or real `.env` files.
- Keep the documentation in `dev/` and `docs/adr/` in sync with structural changes.

## License

Statmon is distributed under the [GNU Affero General Public License v3.0](LICENSE). If you run a modified version as a network service, you must offer its corresponding source to users interacting with it.
