# Statmon QA suites

This directory owns the cross-module verification for Statmon. Product packages keep their unit
tests; these suites cover the seams: database migrations, store transitions, auth, scheduler,
retention, status page rendering, the HTTP contract, browser flows and load.

The reusable integration harness lives in [`apps/server/qa`](../apps/server/qa) because
`tests/integration` cannot import `apps/server/internal/**`. `apps/server/qa` is public and may
import internal packages, so integration tests only import `statman/apps/server/qa`.

## Prerequisites

| Suite | Requires |
|---|---|
| Contract | Go toolchain only |
| Integration | Go toolchain + a working Docker daemon (testcontainers runs `postgres:16-alpine`) |
| E2E | Node.js 20+, `npm`, Playwright browsers, a running Statmon server and a seeded admin |
| Load | [`k6`](https://k6.io/docs/get-started/installation/) |

If Docker is unavailable, integration tests call `testcontainers.SkipIfProviderIsNotHealthy` and
skip with the provider error instead of failing. `TESTCONTAINERS=disabled` also forces a clean skip.

## Commands

### Contract (no Docker)

```bash
go test ./tests/contract/... -v
```

The test loads the embedded spec with `oapi.GetSwagger()` through `qa.OpenAPIDocument()`, then
asserts that every path/method in `dev/03-contracts.md` §6 exists, that each operation declares
`security` and `x-permission`, that the cookie/bearer schemes are present, and that no schema exposes
`password_hash`, `token_hash` or `csrf_hash`.

### Integration (Docker)

```bash
go test -tags=integration ./tests/integration/... -v
```

Each test starts its own PostgreSQL 16 container. The harness applies goose migrations from
`db/migrations`, then builds the real components directly (no dependency on the unfinished
`internal/app` wiring):

- `store.NewRepositories(pool)`
- `auth.NewService(...)`
- `scheduler.NewRunner(...)`
- `statuspage.NewHandler(...)`
- `api.NewRouter(...)` exposed through `httptest.NewServer`

Suites cover migrations up/down/up from zero, `ApplyResult` state transitions, login/session/CSRF
and RBAC, `Runner.RunOnce` with a scripted checker, batched retention, public status page HTML/JSON,
and the monitor lifecycle through the HTTP API.

### E2E (Playwright)

The suite has its own `package.json`; it does not modify `apps/web`.

```bash
cd tests/e2e
npm install
npm run install:browsers
npm run typecheck
npm test
```

By default run from `tests/e2e` (so relative paths in `playwright.config.ts` resolve correctly).
The config starts the local fixture server and, unless `STATMAN_E2E_AUTOSTART=0`, starts the Statmon
server with `go run ./apps/server/cmd/statman serve`. Existing servers are reused.

Environment variables:

| Variable | Default | Purpose |
|---|---|---|
| `STATMAN_E2E_BASE_URL` | `http://127.0.0.1:8080` | Dashboard base URL |
| `STATMAN_E2E_EMAIL` | `admin@example.com` | Seeded admin email |
| `STATMAN_E2E_PASSWORD` | `statman-e2e-password` | Seeded admin password |
| `STATMAN_E2E_VIEWER_EMAIL` | unset | Seeded viewer email; enables the RBAC scenario |
| `STATMAN_E2E_VIEWER_PASSWORD` | unset | Seeded viewer password |
| `STATMAN_E2E_FIXTURE_PORT` | `8099` | Fixture HTTP server port |
| `STATMAN_E2E_STATUS_SLUG` | `status` | Public status page slug to verify |
| `STATMAN_E2E_SKIP_STATUSPAGE` | unset | Set to `1` when no public page exists |
| `STATMAN_E2E_AUTOSTART` | `1` | Set to `0` when the server is already running |
| `STATMAN_E2E_SERVER_CMD` | `go run ./apps/server/cmd/statman serve` | Alternative server command |
| `STATMAN_DATABASE_URL` | unset | Database used when autostarting the server; required unless the server is managed externally |

Autostart also sets `STATMAN_SSRF_ALLOW_PRIVATE=true` so the `127.0.0.1` fixture is reachable. Keep
the SSRF-safe default when running the server outside this suite.

Scenarios: login → create an HTTP monitor against the fixture → run a check and read the result;
invalid configuration surfaces a 422; logout clears the session; public status page HTML and JSON.

### Load (k6)

Start the fixture server first (`cd tests/e2e && npm run fixture`), then create an API token in the
dashboard and run:

```bash
k6 run tests/load/k6_monitors.js \
  -e STATMAN_BASE_URL=http://127.0.0.1:8080 \
  -e STATMAN_API_TOKEN=stm_xxxxxxxx_yyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyy \
  -e MONITOR_COUNT=500 \
  -e TARGET_URL=http://127.0.0.1:8099/health \
  -e CLEANUP=true
```

`setup` creates `MONITOR_COUNT` HTTP monitors, the VU loop measures monitor/result API latency, and
`teardown` deletes them. To validate scheduler throughput, keep monitors alive (`CLEANUP=false`),
wait for the configured interval, and compare result counts in `GET /monitors/{id}/results` or the
`statman_checks_total` metric. The MVP target is 500 monitors at a 60s interval without overlapping
checks or lost results.

## Notes

- The harness creates one container per test for isolation. It is slower than one container per
  package, but failures stay reproducible and schema state is never shared.
- Network checkers in the harness run with `checkers.NewGuard(true)` so fixtures on `127.0.0.1` are
  reachable. Production wiring must keep the SSRF-safe default.
- Tests never touch `dev/STATUS.md`; the `qa` agent reports results to the master instead.
