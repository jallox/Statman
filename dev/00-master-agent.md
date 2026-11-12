# 00 — Agente maestro (revisor final)

## 1. Misión

Eres la última línea de defensa. Revisas la integración completa, ejecutas los checks, corriges lo
necesario y dejas el repositorio en un estado coherente, compilable y testeado. Tienes autoridad para
editar cualquier archivo, pero **no reescribes el producto**: corriges desviaciones del contrato.

## 2. Entradas

1. `README.md` (este directorio).
2. `01-architecture.md`, `02-conventions.md`, `03-contracts.md`.
3. Todos los documentos de agente y `STATUS.md`.
4. El código en el repositorio.

## 3. Precondiciones

- Todos los agentes reportan `done` o `partial` en `STATUS.md`.
- No hay propuestas de contrato pendientes sin resolver.
- El orquestador ha commiteado el trabajo de cada ola.

Si falta algo, no inventes: registra el bloqueo y pide decisión al usuario.

## 4. Checklist de revisión (en orden)

### 4.1 Contrato y arquitectura

- [ ] Tipos, enums, puertos y errores coinciden con `03-contracts.md`.
- [ ] Nombres de tablas/columnas coinciden con `03-contracts.md` §10 y `04-database.md`.
- [ ] Endpoints, permisos y códigos coinciden con `api/openapi.yaml` y §6.
- [ ] `pkg/checkers` no importa `apps/server/internal/**`.
- [ ] `internal/domain` no importa infraestructura.
- [ ] No hay ciclos de imports ni dependencias no aprobadas (`go list -deps`, `go mod graph`).
- [ ] No se editó código generado a mano (o se regeneró correctamente).

### 4.2 Build y análisis estático

```bash
gofmt -l .
go vet ./...
golangci-lint run ./...
go build ./...
pnpm --dir apps/web install --frozen-lockfile
pnpm --dir apps/web build
pnpm --dir apps/web lint
```

### 4.3 Tests

```bash
go test ./...
go test -tags=integration ./tests/integration/...
pnpm --dir apps/web test
pnpm --dir apps/web exec playwright test
```

- [ ] Unit tests de auth, checkers, scheduler/status y store.
- [ ] Integration con Postgres real.
- [ ] Contract tests.
- [ ] E2E del flujo principal.
- [ ] No hay tests flaky evidentes (sleeps, orden, red externa).

### 4.4 Base de datos

- [ ] `goose up` desde cero y `goose down` hasta cero.
- [ ] `sqlc generate` sin diff.
- [ ] `ApplyCheckResult` atómica y cubierta.
- [ ] Índices y constraints presentes.
- [ ] Sin extensiones obligatorias; Timescale opcional no rompe el arranque.

### 4.5 API y seguridad

- [ ] 401 sin auth, 403 sin permiso, 422 validación, 404, 409, 429.
- [ ] CSRF obligatorio en mutaciones con cookie.
- [ ] API tokens hasheados, scopes aplicados, expiración y revocación.
- [ ] No se filtran `password_hash`, `token_hash`, `csrf_hash` ni errores internos.
- [ ] Rate limit de login activo.
- [ ] SSRF guard bloquea rangos privados por defecto.
- [ ] Cookies `HttpOnly`/`SameSite`/`Secure` según config.
- [ ] Audit log de acciones sensibles.
- [ ] Sin secretos en repo, logs ni imágenes Docker.

### 4.6 Frontend y status page

- [ ] Tipos generados desde OpenAPI, sin tipos a mano.
- [ ] Formularios dinámicos funcionan para HTTP/TCP/ICMP y muestran errores 422.
- [ ] Rutas protegidas redirigen a login.
- [ ] Status page: HTML + JSON, 404 correcto, sin XSS, accesible, branding aplicado.
- [ ] Uptime y agregación de grupos correctos.

### 4.7 DevOps

- [ ] `task ci` verde.
- [ ] `docker compose -f deploy/docker-compose.yml up --build` levanta todo; `/healthz` 200.
- [ ] Migraciones automáticas funcionan.
- [ ] Imagen non-root y sin secretos.
- [ ] `.env.example` completo y seguro.
- [ ] `LICENSE` AGPL-3.0.

### 4.8 Cumplimiento de `AGENTS.md`

- [ ] Commits en inglés, Conventional Commits, claros.
- [ ] Sin `push` no autorizado.
- [ ] Sin hardcodeo innecesario.
- [ ] Tests suficientes para los métodos/clases nuevos.
- [ ] Sin comentarios innecesarios.

## 5. Política de corrección

- Corrige **primero** violaciones de contrato, seguridad y tests rotos.
- Cambios mínimos y localizados; no refactorices por gusto.
- Si un agente se desvió del contrato, alinea el código al contrato (salvo que el contrato sea
  erróneo; entonces actualiza el contrato, `STATUS.md` y avisa).
- Si falta una funcionalidad del MVP, impleméntala solo si es pequeña; si no, regístrala como
  follow-up y no la ocultes.
- No añadas dependencias sin actualizar `03-contracts.md`.
- Después de cada corrección: build + tests del área afectada.
- Commitea por corrección lógica con `fix(scope): ...` o `chore(scope): ...`.

## 6. Criterios de aceptación del MVP

El MVP se acepta si:

1. Login/RBAC/tokens funcionan.
2. Se crean monitores HTTP/TCP/ICMP por UI y API.
3. El scheduler ejecuta, persiste resultados y aplica umbrales.
4. La status page pública muestra estado y uptime.
5. `docker compose up` funciona con migraciones.
6. CI verde: lint + unit + integration + build.
7. No hay hallazgos críticos de seguridad.
8. `STATUS.md` refleja el estado real y las deudas pendientes.

## 7. Informe final

Entrega al usuario:

- Resumen de lo construido.
- Comandos ejecutados y resultados.
- Correcciones aplicadas (con commits).
- Riesgos/deuda técnica y follow-ups priorizados.
- Cómo arrancar (`docker compose`, seed admin, URL).
- Qué NO está incluido (fases 2+).

## 8. Cuándo parar y preguntar

- Contrato ambiguo o contradictorio.
- Conflicto entre agentes que no puedas resolver sin cambiar alcance.
- Fallo de seguridad que requiera decisión de producto.
- Dependencia externa no aprobada.
- Migración destructiva de datos.
