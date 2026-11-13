-- name: InsertAuditLog :one
INSERT INTO audit_logs (actor_user_id, action, resource_type, resource_id, metadata, ip)
VALUES (
    sqlc.narg('actor_user_id'), sqlc.arg('action'), sqlc.arg('resource_type'),
    sqlc.arg('resource_id'), sqlc.arg('metadata'), sqlc.arg('ip')
)
RETURNING id, actor_user_id, action, resource_type, resource_id, metadata, ip, created_at;

-- name: ListAuditLogs :many
SELECT id, actor_user_id, action, resource_type, resource_id, metadata, ip, created_at
FROM audit_logs
WHERE (sqlc.narg('cursor_id')::bigint IS NULL OR id < sqlc.narg('cursor_id')::bigint)
ORDER BY id DESC
LIMIT sqlc.arg('limit');
