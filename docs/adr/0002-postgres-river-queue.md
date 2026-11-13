# ADR 0002: PostgreSQL and River for job scheduling

- Status: accepted
- Date: 2026-11-12

## Context

Statman needs durable, concurrent check execution with a guarantee that a monitor never has
two checks in flight at the same time. Adding Redis as a mandatory dependency would increase
the self-hosted footprint and the number of failure modes.

## Decision

Use PostgreSQL 16 as the single source of truth and River on top of PostgreSQL as the job
queue. The scheduler selects due monitors with `FOR UPDATE SKIP LOCKED`, enqueues
`CheckMonitor` jobs with a unique key per monitor and scheduled time, and workers apply
results and state transitions inside transactions.

Redis remains optional and is limited to cache, distributed rate limiting and pub/sub.

## Consequences

- No extra broker is required for the MVP.
- Job durability and monitor state share the same transactional store.
- Scheduler throughput is bounded by PostgreSQL capacity, which is acceptable for the
  expected self-hosted deployments.
- River tables must be migrated together with the application schema.
