# ADR 0005: Server-rendered public status page

- Status: accepted
- Date: 2026-11-12

## Context

Public status pages are the most visited surface during an incident. They need to load fast,
be indexable and work even when the dashboard JavaScript fails or when the operator has not
built the SPA. The reference deployment should not require Node.js in production.

## Decision

Render the public status page on the server with Go templates. The dashboard remains a React
SPA embedded in the same binary, but `/status/{slug}` is produced by `internal/statuspage`
from repository data.

The same page is also available as JSON at `/status/{slug}.json` and
`/api/public/status-pages/{slug}` for integrations and client-side consumers.

## Consequences

- No Node.js runtime is required in production.
- Status pages are fast, cacheable and SEO-friendly.
- Templates live with the status page module and must be kept accessible.
- Interactive behaviour beyond refresh and theme stays minimal by design.
