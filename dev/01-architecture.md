# 01 — Arquitectura compartida

> Documento **congelado**. Cambios solo con aprobación del master y registro en `STATUS.md`.

## 1. Visión

Statmon es una plataforma open source, self-hosted y altamente configurable para monitorizar el
estado de servicios. Combina lo mejor de Atlassian Statuspage (páginas públicas, incidencias,
mantenimientos, suscriptores) con HetrixTools (checks multi-protocolo, agentes, uptime y alertas).

- **Licencia:** AGPL-3.0.
- **Tenancy:** single-org (una instalación = una organización). La capa de repositorios se mantiene
  aislada para poder añadir multi-org en el futuro sin reescribir el dominio.
- **Despliegue:** Docker Compose de referencia, Helm chart y binario único opcional con frontend
  embebido.
- **Extensible:** añadir un protocolo o un canal de notificación no debe tocar el núcleo.

## 2. Principios

1. **Modular monolith primero.** Un proceso `all-in-one`; separable en API, scheduler, worker y
   notifier sin cambiar el dominio.
2. **Hexagonal.** El dominio no conoce HTTP, SQL ni proveedores. Los adaptadores implementan puertos.
3. **Configuración como datos.** Intervalos, timeouts, umbrales, retención, roles, plantillas y
   branding viven en DB/env, nunca hardcodeados.
4. **Plugins declarativos.** Cada tipo de check declara un JSON Schema que valida el backend y genera
   el formulario del frontend.
5. **Seguro por defecto.** Sesiones httpOnly, CSRF, RBAC, API tokens con scopes, SSRF guard, mTLS
   para agentes, secretos cifrados, audit log.
6. **Observable.** Logs estructurados, métricas Prometheus, health checks y trazas OTel (fase 2).
7. **Self-hosted de verdad.** Sin dependencias externas obligatorias (Redis opcional, Timescale
   opcional, SMTP opcional).

## 3. Diagrama de componentes

```
                         ┌──────────────────────────────┐
                         │        apps/web              │
                         │  Dashboard React + TS        │
                         │  (SPA embebida en el binario)│
                         └───────────────┬──────────────┘
                                         │ HTTPS / SSE
┌────────────────────────────────────────┴──────────────────────────────────────┐
│                              apps/server (Go)                                  │
│                                                                                │
│  ┌────────────┐ ┌────────────┐ ┌────────────┐ ┌───────────┐ ┌───────────────┐  │
│  │ API (chi)  │ │ Auth/RBAC  │ │ Scheduler  │ │ Status    │ │ Status Page   │  │
│  │ OpenAPI    │ │ sessions   │ │ (River)    │ │ Engine    │ │ SSR (Go)      │  │
│  └─────┬──────┘ └─────┬──────┘ └─────┬──────┘ └─────┬─────┘ └───────┬───────┘  │
│        └──────────────┴──────────────┴──────────────┴───────────────┘          │
│                              internal/domain (puertos)                         │
│  ┌──────────────────────────────────────────────────────────────────────────┐  │
│  │ pkg/checkers: registry + HTTP + TCP + ICMP (reutilizable por el agente)  │  │
│  └──────────────────────────────────────────────────────────────────────────┘  │
└───────────────┬───────────────────────────────┬───────────────────────────────┘
                │                               │
        ┌───────┴────────┐              ┌───────┴────────┐
        │  PostgreSQL    │              │  Redis (opt.)  │
        │ + Timescale    │              │ cache/ratelimit│
        │   (opt.)       │              │ pubsub         │
        └────────────────┘              └────────────────┘
```

Componentes futuros (no MVP): `services/agent` (daemon Go), `services/probe-worker` (multi-región),
`internal/notifier`, `internal/incidents`, `internal/maintenance`.

## 4. Capas y reglas de dependencia

```
cmd/statman
   │
   ▼
internal/app (wiring / composition root)
   │
   ├──► internal/api ──────────► internal/auth
   │         │                        │
   │         ▼                        ▼
   ├──► internal/scheduler ───► internal/status
   │         │                        │
   │         ▼                        ▼
   ├──► internal/statuspage ──► internal/domain (entidades + puertos)
   │                                  ▲
   └──► internal/store ───────────────┘ (implementa puertos)
              │
              ▼
          PostgreSQL
```

Reglas:

- `internal/domain` **no importa** nada de `internal/*` ni de librerías de infraestructura.
- `pkg/checkers` es autocontenido: **no importa** `apps/server/internal/**`.
- `internal/store` implementa los puertos de `domain`; nadie más conoce sqlc.
- `internal/api` depende de puertos y servicios, nunca de `store` directamente.
- `internal/scheduler` depende de `domain` y `pkg/checkers`.
- Prohibidos los ciclos de imports. `go vet`/CI lo detecta.
- El agente maestro puede añadir reglas de `depguard` si detecta violaciones.

## 5. Flujo de un check

```
Scheduler tick (River)
  → selecciona monitores con next_run_at <= now (SKIP LOCKED)
  → encola job CheckMonitor{monitor_id, scheduled_at} (unique key)
  → worker:
      1. carga monitor + config
      2. valida config contra JSON Schema
      3. aplica SSRF guard
      4. ejecuta checker con timeout
      5. persiste check_result
      6. aplica transición de estado atómica (monitor_state)
      7. si cambia el estado, publica StatusChange (no-op en MVP)
      8. calcula next_run_at (intervalo + jitter)
```

Garantías:

- Un monitor nunca tiene dos checks simultáneos (unique key + advisory lock).
- Un fallo de infraestructura del checker no marca el servicio como caído: produce `Result` con error
  de ejecución y el scheduler decide (estado `unknown` o reintento).
- Los resultados son inmutables y solo se borran por política de retención.

## 6. Flujo de estado

Estados: `unknown` → `up` / `degraded` / `down`.

- `up`: check exitoso y latencia por debajo del umbral degradado (si existe).
- `degraded`: check exitoso pero latencia >= `degraded_latency_ms`.
- `down`: `consecutive_failures >= failure_threshold`.
- `unknown`: sin datos suficientes o error interno de ejecución.
- Recuperación: `consecutive_successes >= recovery_threshold` vuelve a `up`/`degraded`.
- Cambio de estado actualiza `last_status_change_at` y genera evento interno.
- Mantenimientos e incidencias podrán suprimir notificaciones (fase 2), no el check.

## 7. Persistencia

- PostgreSQL 16 como fuente de verdad.
- `check_results` en tabla normal con índice `(monitor_id, checked_at DESC)`.
- TimescaleDB **opcional**: migración aditiva que convierte `check_results` en hypertable. El código
  debe funcionar igual sin la extensión.
- Redis **opcional**: solo cache, rate limiting distribuido y pub/sub. El MVP no lo requiere.
- Cola de trabajos: **River** sobre PostgreSQL (sin Redis).
- Migraciones: **goose**. Acceso: **sqlc + pgx**.

## 8. Seguridad

- Contraseñas Argon2id; sesiones opacas httpOnly + SameSite=Lax; CSRF token por sesión.
- API tokens hasheados (nunca en claro), con scopes y expiración opcional.
- RBAC por permisos; roles built-in + custom (custom en fase 2).
- SSRF guard configurable para checks HTTP/TCP (bloquea rangos privados por defecto).
- Secretos de canales de notificación cifrados en reposo (fase 2).
- mTLS y enrolamiento por token para agentes (fase 3).
- Audit log inmutable para acciones sensibles.
- Cabeceras de seguridad, CORS restringido y rate limiting.

## 9. Despliegue

- **All-in-one:** un contenedor con API + scheduler + status page + frontend embebido.
- **Split (fase 2):** contenedores separados por rol mediante `STATMAN_ROLE`.
- Compose de referencia: `server` + `postgres` (+ perfil `timescale`).
- Migraciones automáticas al arrancar (configurable) o comando `statman migrate`.
- Healthchecks: `/healthz` (liveness) y `/readyz` (DB).
- Imagen multi-stage, usuario no root, binario estático.

## 10. Evolución prevista

| Fase | Capacidad |
|---|---|
| MVP | Auth, monitores HTTP/TCP/ICMP, scheduler, resultados, dashboard, status page |
| F6 | Incidencias, mantenimientos, notificaciones, suscriptores, SLA |
| F7 | Agente Go, métricas de host, multi-ubicación, probe workers |
| F8 | Plugins out-of-process, OIDC/SSO, MFA, GitOps/Terraform, HA |

## 11. ADRs previstos

- `docs/adr/0001-modular-monolith.md`
- `docs/adr/0002-postgres-river-queue.md`
- `docs/adr/0003-checker-plugin-contract.md`
- `docs/adr/0004-single-org-now.md`
- `docs/adr/0005-ssr-status-page.md`

Los redacta `backend-core` en Wave 0 y los revisa el master.
