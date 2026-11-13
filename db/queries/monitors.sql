-- name: CreateMonitor :one
INSERT INTO monitors (
    group_id, name, description, type, config, interval_seconds, timeout_ms,
    failure_threshold, recovery_threshold, degraded_latency_ms, enabled, tags, next_run_at
)
VALUES (
    sqlc.narg('group_id'), sqlc.arg('name'), sqlc.arg('description'), sqlc.arg('type'),
    sqlc.arg('config'), sqlc.arg('interval_seconds'), sqlc.arg('timeout_ms'),
    sqlc.arg('failure_threshold'), sqlc.arg('recovery_threshold'),
    sqlc.narg('degraded_latency_ms'), sqlc.arg('enabled'), sqlc.arg('tags'),
    COALESCE(sqlc.narg('next_run_at')::timestamptz, now())
)
RETURNING id, group_id, name, description, type, config, interval_seconds, timeout_ms,
          failure_threshold, recovery_threshold, degraded_latency_ms, enabled, tags,
          next_run_at, created_at, updated_at;

-- name: UpdateMonitor :one
UPDATE monitors
SET group_id = sqlc.narg('group_id'),
    name = sqlc.arg('name'),
    description = sqlc.arg('description'),
    type = sqlc.arg('type'),
    config = sqlc.arg('config'),
    interval_seconds = sqlc.arg('interval_seconds'),
    timeout_ms = sqlc.arg('timeout_ms'),
    failure_threshold = sqlc.arg('failure_threshold'),
    recovery_threshold = sqlc.arg('recovery_threshold'),
    degraded_latency_ms = sqlc.narg('degraded_latency_ms'),
    enabled = sqlc.arg('enabled'),
    tags = sqlc.arg('tags'),
    updated_at = now()
WHERE id = sqlc.arg('id')
RETURNING id, group_id, name, description, type, config, interval_seconds, timeout_ms,
          failure_threshold, recovery_threshold, degraded_latency_ms, enabled, tags,
          next_run_at, created_at, updated_at;

-- name: DeleteMonitor :execrows
DELETE FROM monitors WHERE id = sqlc.arg('id');

-- name: GetMonitor :one
SELECT id, group_id, name, description, type, config, interval_seconds, timeout_ms,
       failure_threshold, recovery_threshold, degraded_latency_ms, enabled, tags,
       next_run_at, created_at, updated_at
FROM monitors
WHERE id = sqlc.arg('id');

-- name: ListMonitors :many
SELECT id, group_id, name, description, type, config, interval_seconds, timeout_ms,
       failure_threshold, recovery_threshold, degraded_latency_ms, enabled, tags,
       next_run_at, created_at, updated_at
FROM monitors
WHERE (sqlc.narg('group_id')::uuid IS NULL OR group_id = sqlc.narg('group_id')::uuid)
  AND (sqlc.narg('enabled')::boolean IS NULL OR enabled = sqlc.narg('enabled')::boolean)
  AND (sqlc.narg('monitor_type')::text IS NULL OR type = sqlc.narg('monitor_type')::text)
  AND (sqlc.narg('query')::text IS NULL OR name ILIKE '%' || sqlc.narg('query')::text || '%')
  AND (
      sqlc.narg('cursor_created_at')::timestamptz IS NULL
      OR (created_at, id) < (sqlc.narg('cursor_created_at')::timestamptz, sqlc.narg('cursor_id')::uuid)
  )
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg('limit');

-- name: ListDueMonitors :many
SELECT id, group_id, name, description, type, config, interval_seconds, timeout_ms,
       failure_threshold, recovery_threshold, degraded_latency_ms, enabled, tags,
       next_run_at, created_at, updated_at
FROM monitors
WHERE enabled AND next_run_at <= sqlc.arg('now')
ORDER BY next_run_at
LIMIT sqlc.arg('limit')
FOR UPDATE SKIP LOCKED;

-- name: UpdateMonitorNextRun :execrows
UPDATE monitors
SET next_run_at = sqlc.arg('next_run_at'), updated_at = now()
WHERE id = sqlc.arg('id');
