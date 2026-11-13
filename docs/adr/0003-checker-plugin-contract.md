# ADR 0003: Checker plugin contract

- Status: accepted
- Date: 2026-11-12

## Context

New protocols and integrations must be added without changing the scheduler, the API or the
dashboard. The same checker implementations should be reusable by a future out-of-process
agent, which must not depend on server internals.

## Decision

Define checkers in the self-contained `pkg/checkers` package. Every checker implements a small
interface:

- `Type`, `DisplayName`, `Description` for discovery.
- `Schema` returning a JSON Schema used by the backend for validation and by the frontend to
  render forms.
- `Validate` for schema and semantic validation.
- `Check` for execution, returning a `Result` with status, latency, error text and metadata.

`Check` returns a Go error only for invalid configuration or an internal checker failure.
Reachability failures are returned as `Result{Status: down, Err: ...}` with a nil error so the
scheduler can distinguish infrastructure errors from monitored-service failures.

The frontend only renders a documented subset of JSON Schema; anything else falls back to a
raw JSON editor.

## Consequences

- Adding a protocol means adding a checker and registering it.
- Checkers cannot import `apps/server/internal/**`.
- Schema compatibility is part of the public contract.
