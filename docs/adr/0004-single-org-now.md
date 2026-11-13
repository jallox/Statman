# ADR 0004: Single organisation for the MVP

- Status: accepted
- Date: 2026-11-12

## Context

Statman targets teams that self-host their own monitoring instance. Multi-tenancy adds
authorisation complexity, per-tenant isolation in every query and a heavier onboarding flow.
The product does not yet need to serve several independent organisations from one installation.

## Decision

One installation represents one organisation. Repositories still accept a context and are
kept behind domain ports so that a tenant identifier can be threaded through later without
rewriting handlers or domain rules.

## Consequences

- RBAC stays focused on roles and permissions inside a single workspace.
- Workspace settings are stored once, not per tenant.
- Future multi-org support will require schema changes, repository signature changes and
  request-scoped tenant resolution, but not a domain redesign.
