# 08 — Scheduler y status engine (agente `scheduler-status`)

## 1. Misión

Ejecutar los monitores en el momento correcto, persistir resultados y calcular el estado con una
máquina de estados determinista. Es el corazón del producto: prioriza corrección y tests sobre
optimización prematura.

## 2. Depende de / bloquea

- **Depende de:** `backend-core` (dominio/puertos), `database` (store), `checkers` (registry).
- **Bloquea a:** `api` (resultados/uptime/manual check), `statuspage`, `qa`.

## 3. Propiedad (write scope)

```
apps/server/internal/scheduler/**
apps/server/internal/status/**
apps/server/internal/retention/**
```

No edites `internal/store`, `internal/api`, `pkg/checkers` ni migraciones.

## 4. Entregables

```
apps/server/internal/scheduler/scheduler.go   # tick + enqueue
apps/server/internal/scheduler/worker.go      # ejecución de checks
apps/server/internal/scheduler/jobs.go        # args River
apps/server/internal/status/engine.go         # evaluación (delegada a store atómico)
apps/server/internal/status/uptime.go         # helpers de uptime
apps/server/internal/status/engine_test.go
apps/server/internal/retention/job.go
apps/server/internal/scheduler/*_test.go
```

## 5. Scheduler

- Cola: **River** sobre PostgreSQL (`riverpgxv5`).
- Job periódico `ScheduleTick` cada `STATMAN_SCHEDULER_TICK_SECONDS` (default 5s).
- `ScheduleTick`:
  1. `MonitorRepository.ListDue(ctx, now, limit=500)` (implementado con `FOR UPDATE SKIP LOCKED`).
  2. Para cada monitor, encola `CheckMonitor{MonitorID, ScheduledAt}` con **unique key**
     `monitor_id + scheduled_at` para evitar duplicados.
  3. Actualiza `next_run_at = now + interval + jitter(0..10% intervalo)`.
  4. No bloquea el tick si un monitor falla al encolarse.
- `CheckMonitor` worker:
  1. Carga monitor; si `!enabled`, termina sin error.
  2. Adquiere lock por monitor (advisory lock `pg_try_advisory_lock(hash(monitor_id))`) para impedir
     solapamientos; si no lo obtiene, termina sin error (se reprograma en el siguiente tick).
  3. Valida `config` con el checker; config inválida → resultado `unknown` con error y auditoría.
  4. Aplica SSRF guard (el checker lo usa).
  5. Ejecuta con `context.WithTimeout(timeout_ms)`.
  6. Mapea `checkers.Status` → `domain.MonitorStatus`.
  7. Llama `MonitorStateRepository.ApplyResult(...)` (transacción: inserta resultado + estado).
  8. Si `status_changed`, llama `StatusChangePublisher` (no-op en MVP) sin romper el job si falla.
  9. Registra métricas Prometheus.
- Reintentos del job: máximo 2, backoff exponencial; nunca reintentar config inválida.
- Un fallo de ejecución del checker (error) se persiste como `unknown`, no como `down`.

## 6. Status engine

`ApplyResult` vive en `store` (contrato `04-database.md` §7). Tu paquete `status` aporta:

- `Decide(current domain.MonitorState, result domain.CheckResult, m domain.Monitor) (domain.MonitorStatus, bool)`
  pura y testeable, usada por los tests y como referencia del store.
- `NormalizeResult(checkers.Result) domain.CheckResult` (mapea estado, latencia, error, metadata).
- Reglas:
  - éxito + `degraded_latency_ms != nil` + `latency >= threshold` → `degraded`.
  - éxito sin umbral o por debajo → `up`.
  - fallo → incrementa fallos; `down` solo al alcanzar `failure_threshold`.
  - recuperación tras `recovery_threshold` éxitos.
  - `unknown` inicial no pasa a `down` sin alcanzar el umbral.
- `StatusChangePublisher` no-op en MVP; interfaz lista para notifier (fase 2).

## 7. Uptime

- `status.DailyUptime` delega en `CheckResultRepository.DailyUptime` y completa días sin datos con
  `0%`/`0` checks (o `nil` acordado con `statuspage`; documenta la elección en `STATUS.md`).
- `UptimePct = up_checks / total_checks * 100`, redondeado a 2 decimales.
- Ventana de 90 días por defecto; máximo 365.
- Solo cuentan checks `up`/`degraded` como disponibles; `down`/`unknown` como no disponibles
  (documenta la decisión).

## 8. Retención

- Job periódico diario `RetentionSweep`:
  - `check_results`: borra `checked_at < now - retention_days` (política `check_results`).
  - `sessions`: borra expiradas.
  - `audit_logs`: borra según política.
- Lee políticas de `retention_policies`; fallback a `STATMAN_RETENTION_DAYS` para `check_results`.
- Batches de 10 000 filas para no bloquear la DB.
- Métricas de filas borradas y duración.

## 9. Manual check

Expón un método `scheduler.RunOnce(ctx, monitorID) (domain.CheckResult, error)` que `api` usa en
`POST /monitors/{id}/check`. Debe ejecutar el mismo pipeline y persistir el resultado, pero **no**
modificar `next_run_at`.

## 10. Tests y Done

- [ ] `Decide` cubierto: unknown→up, up→degraded, up→down por umbral, down→up por recovery,
      unknown que no baja antes del umbral, sin cambio de estado.
- [ ] Worker con checker fake: éxito, fallo, timeout, config inválida, monitor deshabilitado.
- [ ] Idempotencia: dos jobs solapados no duplican resultados (lock/unique key).
- [ ] `ScheduleTick` respeta `enabled`, `next_run_at` y jitter.
- [ ] Retención borra por política y en batches.
- [ ] Métricas registradas sin panics.
- [ ] `go test ./...` y `go vet ./...` verdes.
- [ ] Fila actualizada en `STATUS.md` con handoff para `api`, `statuspage` y `qa`.
