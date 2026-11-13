-- name: InsertCheckResult :one
INSERT INTO check_results (monitor_id, location_id, status, latency_ms, error, metadata, checked_at)
VALUES (
    sqlc.arg('monitor_id'), sqlc.arg('location_id'), sqlc.arg('status'),
    sqlc.arg('latency_ms'), sqlc.arg('error'), sqlc.arg('metadata'), sqlc.arg('checked_at')
)
RETURNING id, monitor_id, location_id, status, latency_ms, error, metadata, checked_at;

-- name: ListResultsByMonitor :many
SELECT id, monitor_id, location_id, status, latency_ms, error, metadata, checked_at
FROM check_results
WHERE monitor_id = sqlc.arg('monitor_id')
  AND checked_at >= sqlc.arg('from')
  AND checked_at <= sqlc.arg('to')
  AND (sqlc.narg('cursor_id')::bigint IS NULL OR id < sqlc.narg('cursor_id')::bigint)
ORDER BY id DESC
LIMIT sqlc.arg('limit');

-- name: DailyUptime :many
SELECT
    date_trunc('day', checked_at, 'UTC')::timestamptz AS day,
    count(*) FILTER (WHERE status IN ('up','degraded'))::int AS up_checks,
    count(*)::int AS total_checks,
    COALESCE(avg(latency_ms), 0)::float8 AS avg_latency_ms
FROM check_results
WHERE monitor_id = sqlc.arg('monitor_id')
  AND checked_at >= sqlc.arg('from')
  AND checked_at < sqlc.arg('to')
GROUP BY day
ORDER BY day;

-- name: DeleteOldResults :execrows
DELETE FROM check_results WHERE checked_at < sqlc.arg('cutoff');
