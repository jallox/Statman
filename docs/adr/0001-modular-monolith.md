# ADR 0001: Modular monolith first

- Status: accepted
- Date: 2026-11-12

## Context

Statman must be easy to self-host and easy to extend. Splitting the API, scheduler, status
page and notifier into separate deployable services in the MVP would add operational cost
(message broker, service discovery, distributed tracing) before the product has validated
its core workflows.

## Decision

Ship a single Go binary organised as a modular monolith. Packages are separated by
responsibility (`api`, `auth`, `scheduler`, `status`, `statuspage`, `store`, `domain`) and
communicate through domain ports. The composition root in `internal/app` wires the modules.

The process can later be split by role through `STATMAN_ROLE` without rewriting domain code,
because no module reaches into another module's concrete implementation.

## Consequences

- One container and one database in the reference deployment.
- Module boundaries are enforced by import direction, not by network boundaries.
- Features that need asynchronous background work use River (see ADR 0002).
- Splitting later requires extracting the relevant modules behind the same ports.
