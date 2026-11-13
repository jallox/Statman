-- name: GetRetentionPolicy :one
SELECT id, scope, retention_days, updated_at
FROM retention_policies
WHERE scope = sqlc.arg('scope');

-- name: ListRetentionPolicies :many
SELECT id, scope, retention_days, updated_at
FROM retention_policies
ORDER BY scope;

-- name: UpsertRetentionPolicy :one
INSERT INTO retention_policies (scope, retention_days, updated_at)
VALUES (sqlc.arg('scope'), sqlc.arg('retention_days'), now())
ON CONFLICT (scope) DO UPDATE SET
    retention_days = EXCLUDED.retention_days,
    updated_at = now()
RETURNING id, scope, retention_days, updated_at;

-- name: DeleteOldAuditLogs :execrows
DELETE FROM audit_logs WHERE created_at < sqlc.arg('cutoff');
