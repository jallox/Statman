# Statmon — Protocolo de desarrollo multiagente

Este directorio es el **contrato de trabajo** entre los agentes que construyen Statmon en paralelo.
Ningún agente debe improvisar arquitectura: si algo no está aquí, se propone en `STATUS.md` y lo
aprueba el agente maestro.

## 1. Lectura obligatoria (en este orden)

1. `01-architecture.md` — arquitectura y reglas de dependencia.
2. `02-conventions.md` — estilo, errores, tests, commits.
3. `03-contracts.md` — tipos, interfaces, endpoints, env vars y esquemas **congelados**.
4. Tu documento de tarea (`04-*` … `13-*`).
5. `STATUS.md` — estado actual, bloqueos y propuestas de cambio de contrato.

## 2. Mapa de documentos

| Documento | Contenido |
|---|---|
| `00-master-agent.md` | Rol, checklist y criterios de aceptación del revisor final |
| `01-architecture.md` | Visión, componentes, capas, flujos, despliegue y evolución |
| `02-conventions.md` | Convenciones de código, API, DB, frontend, tests y git |
| `03-contracts.md` | Contrato compartido: tipos Go, puertos, checker API, OpenAPI, env, eventos |
| `04-database.md` | Esquema, migraciones, sqlc, queries, seed y retención |
| `05-backend-core.md` | Scaffold, config, dominio, plataforma, wiring y arranque |
| `06-auth-rbac.md` | Contraseñas, sesiones, API tokens, CSRF y permisos |
| `07-checkers.md` | Motor de checks, registry y plugins HTTP/TCP/ICMP |
| `08-scheduler-status.md` | Scheduler River, ejecución, máquina de estados y uptime |
| `09-api.md` | OpenAPI, handlers, middleware, DTOs y SSE |
| `10-frontend.md` | Dashboard React, formularios dinámicos y cliente API |
| `11-statuspage.md` | Status page pública SSR, JSON público y branding |
| `12-devops-ci.md` | Docker, compose, Taskfile, CI, lint y releases |
| `13-qa.md` | Integración, contrato, e2e, carga y matriz de aceptación |
| `STATUS.md` | Tablero de coordinación (única fuente de estado) |

## 3. Propiedad de archivos (write scope)

Cada agente **solo escribe** en su scope. Todo lo demás es de solo lectura.

| Agente | Escribe |
|---|---|
| `backend-core` | `go.mod`, `go.sum`, `apps/server/cmd/**`, `apps/server/internal/config/**`, `apps/server/internal/domain/**`, `apps/server/internal/platform/**`, `apps/server/internal/app/**`, `apps/server/web/embed.go`, `apps/server/web/dist/index.html` (placeholder) |
| `database` | `db/**`, `sqlc.yaml`, `apps/server/internal/store/**` |
| `auth` | `apps/server/internal/auth/**` |
| `checkers` | `pkg/checkers/**` |
| `scheduler-status` | `apps/server/internal/scheduler/**`, `apps/server/internal/status/**`, `apps/server/internal/retention/**` |
| `api` | `api/**`, `apps/server/internal/api/**` (incluye código generado `internal/api/oapi/**`) |
| `frontend` | `apps/web/**` (fuente y configuración); el build escribe en `apps/server/web/dist/**` (artefacto generado) |
| `statuspage` | `apps/server/internal/statuspage/**`, `apps/server/internal/statuspage/templates/**` |
| `devops` | `Taskfile.yml`, `.github/**`, `deploy/**`, `Dockerfile*`, `.golangci.yml`, `.editorconfig`, `.gitignore`, `.dockerignore`, `.env.example`, `LICENSE`, `README.md` raíz |
| `qa` | `tests/**`, `apps/server/qa/**` |
| `master` | Todo (solo en fase de revisión/corrección) |

Reglas adicionales:

- Solo `backend-core` edita `go.mod`/`go.sum`. Las dependencias aprobadas están en `03-contracts.md`.
- Solo `api` edita `api/openapi.yaml`. Es la fuente de verdad del contrato HTTP.
- Solo `database` edita migraciones y queries. Nadie más ejecuta `sqlc generate`.
- Los artefactos generados (`internal/api/oapi`, `internal/store`, `apps/web/src/api/schema.d.ts`,
  `apps/server/web/dist`) no se editan a mano.
- `LICENSE` será **AGPL-3.0**.

## 4. Reglas de convivencia

1. **No cruces scopes.** Si necesitas algo de otro módulo, consúmelo por su interfaz pública o deja
   una nota de handoff en `STATUS.md`.
2. **No añadas dependencias.** Usa la lista aprobada de `03-contracts.md`. Si falta una, propónla.
3. **No ejecutes `git` durante las olas paralelas.** El orquestador/master hace los commits para
   evitar conflictos de `.git/index.lock`. En trabajo individual, commitea por cambio.
4. **No cambies contratos compartidos** (`01`, `02`, `03`, esquema DB, OpenAPI, interfaces).
   Propón el cambio en `STATUS.md` → sección “Propuestas de contrato”.
5. **No hardcodees** secretos, URLs, puertos, intervalos ni permisos. Usa config/env y constantes
   del contrato.
6. **Todo cambio compila y tiene tests** de su scope antes de darse por terminado.
7. **Sin comentarios innecesarios.** El código debe explicarse solo; documenta solo lo no obvio.

## 5. Olas de ejecución

```
Wave 0 (paralelo, sin dependencias entre sí)
  ├─ backend-core   scaffold + go.mod + dominio + config + plataforma
  ├─ database       esquema + migraciones + queries + sqlc
  ├─ api            OpenAPI 3.1 completo del MVP
  └─ devops         Taskfile + CI + Docker + compose + env example

Wave 1 (paralelo, requiere Wave 0)
  ├─ auth              (requiere dominio + store)
  ├─ checkers          (requiere go.mod)
  ├─ scheduler-status  (requiere dominio + store + checkers)
  ├─ frontend          (requiere OpenAPI)
  ├─ statuspage        (requiere dominio + store)
  └─ qa                (harness de integración)

Wave 2 (integración, requiere Wave 1)
  ├─ api               handlers + middleware + generación
  ├─ backend-core      wiring final del contenedor de dependencias
  ├─ frontend          datos reales + e2e con backend
  └─ statuspage        datos reales

Wave 3
  └─ master            build, lint, tests, contrato, seguridad, correcciones y commit final
```

Si un agente termina antes que sus dependencias, puede dejar tests con fakes y marcar
`blocked_by` en `STATUS.md`.

## 6. Definición de Done (por agente)

- [ ] Código compila: `go build ./...` y/o `pnpm build`.
- [ ] Tests del scope pasan: `go test ./...` y/o `pnpm test`.
- [ ] Lint limpio en su scope: `golangci-lint run ./...` / `pnpm lint`.
- [ ] Cero escrituras fuera de su scope.
- [ ] Cero dependencias nuevas no aprobadas.
- [ ] Cero secretos o credenciales en el repo.
- [ ] Contratos respetados (tipos, endpoints, env, tablas, errores).
- [ ] Fila actualizada en `STATUS.md` con handoff y notas.

## 7. Commits

- Formato **Conventional Commits** en inglés: `feat(api): add monitor results endpoint`.
- Un commit por unidad lógica completada.
- Durante olas paralelas, el orquestador commitea el trabajo de cada agente por separado.
- No se hace `push` sin autorización.

## 8. Cambios de contrato

Un cambio de contrato es cualquier modificación de:

- Tipos o interfaces de `03-contracts.md`.
- Esquema de base de datos o nombres de columnas.
- Endpoints, códigos de error o payloads de `api/openapi.yaml`.
- Interfaz `Checker`, descriptores JSON Schema o config de monitores.
- Variables de entorno o puertos.

Procedimiento:

1. Añade una entrada en `STATUS.md` → “Propuestas de contrato” con: qué, por qué, impacto, alternativa.
2. No implementes el cambio en archivos compartidos.
3. El master aprueba/rechaza, actualiza `03-contracts.md` y avisa.
4. Si es no disruptivo, puedes implementarlo detrás de un adaptador mientras se aprueba.

## 9. Cómo reportar al master

Al terminar, escribe en `STATUS.md`:

- Estado: `done` / `blocked` / `partial`.
- Archivos y paquetes entregados.
- Comandos ejecutados y resultado (build/test/lint).
- Decisiones tomadas dentro de tu scope.
- Handoff: qué debe saber el siguiente agente.
- Riesgos o deuda técnica.

El master usará `00-master-agent.md` como checklist de aceptación.
