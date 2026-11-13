-- name: GetMonitorState :one
SELECT monitor_id, status, consecutive_failures, consecutive_successes,
       last_checked_at, last_status_change_at, last_latency_ms, updated_at
FROM monitor_state
WHERE monitor_id = sqlc.arg('monitor_id');

-- name: EnsureMonitorState :execrows
INSERT INTO monitor_state (monitor_id)
VALUES (sqlc.arg('monitor_id'))
ON CONFLICT (monitor_id) DO NOTHING;

-- name: ApplyCheckResult :one
WITH current_state AS (
    SELECT monitor_state.monitor_id, monitor_state.status,
           monitor_state.consecutive_failures, monitor_state.consecutive_successes,
           monitor_state.last_status_change_at
    FROM monitor_state
    WHERE monitor_state.monitor_id = sqlc.arg('monitor_id')
    FOR UPDATE
),
base AS (
    SELECT
        sqlc.arg('monitor_id')::uuid AS monitor_id,
        COALESCE((SELECT status FROM current_state), 'unknown')::text AS current_status,
        COALESCE((SELECT consecutive_failures FROM current_state), 0)::int AS current_failures,
        COALESCE((SELECT consecutive_successes FROM current_state), 0)::int AS current_successes,
        (SELECT last_status_change_at FROM current_state) AS current_last_change
),
calc AS (
    SELECT
        monitor_id,
        current_status,
        current_last_change,
        CASE
            WHEN sqlc.arg('status')::text IN ('up', 'degraded') THEN
                CASE WHEN current_successes + 1 >= sqlc.arg('recovery_threshold')::int
                     THEN sqlc.arg('status')::text
                     ELSE current_status END
            WHEN sqlc.arg('status')::text = 'down' THEN
                CASE WHEN current_failures + 1 >= sqlc.arg('failure_threshold')::int
                     THEN 'down'
                     ELSE current_status END
            ELSE current_status
        END AS new_status,
        CASE
            WHEN sqlc.arg('status')::text IN ('up', 'degraded') THEN 0
            WHEN sqlc.arg('status')::text = 'down' THEN current_failures + 1
            ELSE current_failures
        END AS new_failures,
        CASE
            WHEN sqlc.arg('status')::text IN ('up', 'degraded') THEN current_successes + 1
            WHEN sqlc.arg('status')::text = 'down' THEN 0
            ELSE current_successes
        END AS new_successes
    FROM base
),
inserted AS (
    INSERT INTO check_results (monitor_id, location_id, status, latency_ms, error, metadata, checked_at)
    VALUES (
        sqlc.arg('monitor_id'), sqlc.arg('location_id'), sqlc.arg('status'),
        sqlc.arg('latency_ms'), sqlc.arg('error'), sqlc.arg('metadata'), sqlc.arg('checked_at')
    )
    RETURNING id
),
upserted AS (
    INSERT INTO monitor_state (
        monitor_id, status, consecutive_failures, consecutive_successes,
        last_checked_at, last_status_change_at, last_latency_ms, updated_at
    )
    SELECT
        calc.monitor_id,
        calc.new_status,
        calc.new_failures,
        calc.new_successes,
        sqlc.arg('checked_at')::timestamptz,
        CASE WHEN calc.new_status <> calc.current_status
             THEN sqlc.arg('checked_at')::timestamptz
             ELSE calc.current_last_change END,
        sqlc.arg('latency_ms')::int,
        now()
    FROM calc
    ON CONFLICT (monitor_id) DO UPDATE SET
        status = EXCLUDED.status,
        consecutive_failures = EXCLUDED.consecutive_failures,
        consecutive_successes = EXCLUDED.consecutive_successes,
        last_checked_at = EXCLUDED.last_checked_at,
        last_status_change_at = EXCLUDED.last_status_change_at,
        last_latency_ms = EXCLUDED.last_latency_ms,
        updated_at = now()
    RETURNING monitor_id, status, consecutive_failures, consecutive_successes,
              last_checked_at, last_status_change_at, last_latency_ms, updated_at
)
SELECT upserted.monitor_id, upserted.status, upserted.consecutive_failures,
       upserted.consecutive_successes, upserted.last_checked_at,
       upserted.last_status_change_at, upserted.last_latency_ms, upserted.updated_at,
       (calc.new_status <> calc.current_status)::boolean AS status_changed
FROM upserted, calc;
