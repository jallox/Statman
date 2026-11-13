-- name: CreateIncident :one
INSERT INTO incidents (title, status, severity, started_at, resolved_at, created_by, is_auto)
VALUES (
    sqlc.arg('title'), sqlc.arg('status'), sqlc.arg('severity'), sqlc.arg('started_at'),
    sqlc.narg('resolved_at'), sqlc.narg('created_by'), sqlc.arg('is_auto')
)
RETURNING id, title, status, severity, started_at, resolved_at, created_by, is_auto, created_at, updated_at;

-- name: GetIncident :one
SELECT id, title, status, severity, started_at, resolved_at, created_by, is_auto, created_at, updated_at
FROM incidents
WHERE id = sqlc.arg('id');

-- name: ListIncidents :many
SELECT id, title, status, severity, started_at, resolved_at, created_by, is_auto, created_at, updated_at
FROM incidents
WHERE (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status')::text)
ORDER BY started_at DESC
LIMIT sqlc.arg('limit');

-- name: UpdateIncident :one
UPDATE incidents
SET title = sqlc.arg('title'),
    status = sqlc.arg('status'),
    severity = sqlc.arg('severity'),
    resolved_at = sqlc.narg('resolved_at'),
    updated_at = now()
WHERE id = sqlc.arg('id')
RETURNING id, title, status, severity, started_at, resolved_at, created_by, is_auto, created_at, updated_at;

-- name: DeleteIncident :execrows
DELETE FROM incidents WHERE id = sqlc.arg('id');

-- name: CreateIncidentUpdate :one
INSERT INTO incident_updates (incident_id, status, body, created_by)
VALUES (sqlc.arg('incident_id'), sqlc.arg('status'), sqlc.arg('body'), sqlc.narg('created_by'))
RETURNING id, incident_id, status, body, created_by, created_at;

-- name: ListIncidentUpdates :many
SELECT id, incident_id, status, body, created_by, created_at
FROM incident_updates
WHERE incident_id = sqlc.arg('incident_id')
ORDER BY created_at DESC;

-- name: AddIncidentComponent :execrows
INSERT INTO incident_components (incident_id, monitor_id)
VALUES (sqlc.arg('incident_id'), sqlc.arg('monitor_id'))
ON CONFLICT DO NOTHING;

-- name: RemoveIncidentComponent :execrows
DELETE FROM incident_components
WHERE incident_id = sqlc.arg('incident_id') AND monitor_id = sqlc.arg('monitor_id');

-- name: ListIncidentComponents :many
SELECT monitor_id
FROM incident_components
WHERE incident_id = sqlc.arg('incident_id');
