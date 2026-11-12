# 02 — Convenciones compartidas

> Documento **congelado**. Aplica a todos los agentes y a todo el código.

## 1. Idioma y nombres

- Código, identificadores, nombres de tablas, columnas, endpoints, commits y mensajes de error:
  **inglés**.
- Documentación de producto y comentarios de negocio: español permitido.
- Sin comentarios obvios. Solo se documenta lo no evidente (decisiones, workarounds, invariantes).

## 2. Go

- Versión: **Go 1.23+**. Módulo raíz: `statman` (un solo `go.mod` en la raíz).
- Formato: `gofmt` + `goimports`. Lint: `golangci-lint` (config de `devops`).
- Paquetes pequeños, con una responsabilidad. Evita `util`, `common`, `helpers`.
- Errores:
  - Envolver con contexto: `fmt.Errorf("load monitor %s: %w", id, err)`.
  - Errores de dominio en `internal/domain/errors.go` (`ErrNotFound`, `ErrConflict`,
    `ErrValidation`, `ErrUnauthorized`, `ErrForbidden`).
  - No usar `panic` fuera de `main`/init. No silenciar errores.
- Contexto: toda función de I/O recibe `ctx context.Context` como primer parámetro.
- Logging: `log/slog` con campos estructurados. Nunca loguear secretos, tokens ni contraseñas.
- Configuración: struct validado en `internal/config`; nada de `os.Getenv` fuera de ahí.
- Tiempo: inyectar un `Clock` (`Now() time.Time`) para tests deterministas.
- Concurrencia: `errgroup`/`sync` estándar; no goroutines sin cancelación y recuperación de panic en
  workers de fondo.
- JSON: tags `snake_case`; timestamps RFC3339 UTC; IDs UUID como string.

## 3. Estructura de paquetes

```
apps/server/
  cmd/statman/main.go
  internal/config/
  internal/domain/          # entidades, enums, errores, puertos (interfaces)
  internal/platform/        # logger, db pool, metrics, http server, clock
  internal/store/           # sqlc + adaptadores de repositorio
  internal/auth/
  internal/scheduler/
  internal/status/
  internal/retention/
  internal/api/             # router, middleware, handlers, dto, oapi generado
  internal/statuspage/
  internal/app/             # composition root
  web/embed.go              # //go:embed dist
pkg/checkers/               # interfaz + implementaciones + schemas
db/migrations/
db/queries/
api/openapi.yaml
```

## 4. Base de datos

- Migraciones con **goose**, numeradas y reversibles (`-- +goose Up` / `-- +goose Down`).
- Nombres: tablas en plural `snake_case`; columnas `snake_case`; PK `id`; FK `<entidad>_id`.
- Timestamps `timestamptz NOT NULL DEFAULT now()`; nunca `timestamp` sin zona.
- Enums como `text` + `CHECK` (más fácil de migrar que tipos enum de Postgres).
- Arrays para listas simples (`tags text[]`, `scopes text[]`); JSONB para configuración flexible.
- Índices explícitos para FKs y consultas de listado. Nada de `SELECT *` en queries sqlc.
- Transacciones para invariantes (resultado + estado). Usar `pgx.Tx`.
- `NULL` semántico, no strings vacíos. Usar `*T` o `sql.Null*` según sqlc.
- No borrar datos en cascada salvo que el contrato lo indique.

## 5. API HTTP

- Base: `/api/v1`. Contrato único: `api/openapi.yaml` (OpenAPI 3.1).
- JSON con `snake_case`. Errores con **RFC 7807** (`application/problem+json`):
  ```json
  { "type": "https://statman.dev/errors/validation", "title": "Validation failed",
    "status": 422, "detail": "interval_seconds must be >= 10", "instance": "/api/v1/monitors" }
  ```
- Códigos: 200, 201, 204, 400, 401, 403, 404, 409, 422, 429, 500.
- Paginación por cursor: `?limit=50&cursor=<opaque>` → `{ "items": [], "next_cursor": null }`.
- Idempotencia en POST críticos: cabecera `Idempotency-Key` (fase 2).
- Fechas RFC3339 UTC. IDs UUID v4/v7 como string.
- Auth: cookie de sesión o `Authorization: Bearer <api_token>`.
- Mutaciones con cookie requieren `X-CSRF-Token`.
- Rate limit: cabeceras `X-RateLimit-Limit/Remaining/Reset`; 429 con `Retry-After`.
- Versionado: cambios incompatibles → `/api/v2`, nunca romper `/v1`.

## 6. Frontend

- React 18 + TypeScript **strict** + Vite + Tailwind + shadcn/ui.
- Estado servidor: TanStack Query. Estado local: React state/context. Sin Redux.
- Rutas: React Router. Rutas protegidas por sesión + permisos.
- Formularios: React Hook Form + Zod. Formularios de monitores generados desde JSON Schema.
- Cliente API generado desde OpenAPI (`openapi-typescript`). No escribir tipos a mano.
- Componentes accesibles (Radix), foco visible, labels, contraste AA.
- Sin lógica de negocio en componentes; hooks/servicios en `src/lib` y `src/features`.
- Manejo de errores: toasts + estados vacíos + skeletons. Nunca pantallas en blanco.
- i18n: `en` y `es` desde el inicio (claves planas, sin concatenar strings).

## 7. Tests

- Go: `testing` + `testify`. Unitarios junto al paquete; integración en `tests/integration`.
- Cada checker: tests con `httptest`/listeners locales; casos éxito, timeout, error, redirect, TLS.
- Auth: hashing, sesión, CSRF, matriz de permisos.
- Scheduler/status: reloj falso, repositorios fake, transiciones y concurrencia.
- API: contract tests validando respuestas contra OpenAPI.
- DB: testcontainers Postgres en integración.
- Frontend: Vitest + Testing Library; Playwright e2e en `tests/e2e`.
- Cobertura mínima orientativa: 70% en dominio, auth, checkers y status engine.
- Tests deterministas: nada de `sleep` largos; usar relojes y canales.

## 8. Seguridad

- Nunca commitear secretos, tokens ni `.env` reales.
- Contraseñas: Argon2id (parámetros en `03-contracts.md`).
- Comparaciones de tokens en tiempo constante (`subtle.ConstantTimeCompare`).
- Validar y normalizar toda entrada; límites de tamaño de body.
- SSRF guard obligatorio en checks de red.
- CORS explícito; no `*` con credenciales.
- Cabeceras: `X-Content-Type-Options`, `X-Frame-Options`, `Referrer-Policy`, CSP en status page.
- Logs sin PII sensible; audit log para acciones de escritura.

## 9. Git

- Conventional Commits en inglés:
  `feat(scope): ...`, `fix(scope): ...`, `refactor(scope): ...`, `test(scope): ...`,
  `docs(scope): ...`, `chore(scope): ...`.
- Un commit por unidad lógica. No mezclar refactor y feature.
- No `push` sin autorización. No `--force`, no reescribir historia.
- Durante olas paralelas, **solo el orquestador/master** ejecuta git.

## 10. Documentación

- ADRs en `docs/adr/` para decisiones estructurales.
- Cada paquete exportado con doc comment breve.
- `README.md` raíz: qué es, cómo arrancar, variables, arquitectura de un vistazo.
- Mantener `dev/STATUS.md` al día es parte del Done.
