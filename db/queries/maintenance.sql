-- name: CreateMaintenanceWindow :one
INSERT INTO maintenance_windows (
    title, description, starts_at, ends_at, recurrence_rule, status
)
VALUES (
    sqlc.arg('title'), sqlc.arg('description'), sqlc.arg('starts_at'),
    sqlc.arg('ends_at'), sqlc.arg('recurrence_rule'), sqlc.arg('status')
)
RETURNING id, title, description, starts_at, ends_at, recurrence_rule, status, created_at, updated_at;

-- name: GetMaintenanceWindow :one
SELECT id, title, description, starts_at, ends_at, recurrence_rule, status, created_at, updated_at
FROM maintenance_windows
WHERE id = sqlc.arg('id');

-- name: ListMaintenanceWindows :many
SELECT id, title, description, starts_at, ends_at, recurrence_rule, status, created_at, updated_at
FROM maintenance_windows
WHERE (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status')::text)
ORDER BY starts_at DESC
LIMIT sqlc.arg('limit');

-- name: UpdateMaintenanceWindow :one
UPDATE maintenance_windows
SET title = sqlc.arg('title'),
    description = sqlc.arg('description'),
    starts_at = sqlc.arg('starts_at'),
    ends_at = sqlc.arg('ends_at'),
    recurrence_rule = sqlc.arg('recurrence_rule'),
    status = sqlc.arg('status'),
    updated_at = now()
WHERE id = sqlc.arg('id')
RETURNING id, title, description, starts_at, ends_at, recurrence_rule, status, created_at, updated_at;

-- name: DeleteMaintenanceWindow :execrows
DELETE FROM maintenance_windows WHERE id = sqlc.arg('id');

-- name: AddMaintenanceComponent :execrows
INSERT INTO maintenance_components (maintenance_id, monitor_id)
VALUES (sqlc.arg('maintenance_id'), sqlc.arg('monitor_id'))
ON CONFLICT DO NOTHING;

-- name: RemoveMaintenanceComponent :execrows
DELETE FROM maintenance_components
WHERE maintenance_id = sqlc.arg('maintenance_id') AND monitor_id = sqlc.arg('monitor_id');

-- name: ListMaintenanceComponents :many
SELECT monitor_id
FROM maintenance_components
WHERE maintenance_id = sqlc.arg('maintenance_id');
