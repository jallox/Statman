-- name: CreateGroup :one
INSERT INTO monitor_groups (name, description, sort_order)
VALUES (sqlc.arg('name'), sqlc.arg('description'), sqlc.arg('sort_order'))
RETURNING id, name, description, sort_order, created_at, updated_at;

-- name: UpdateGroup :one
UPDATE monitor_groups
SET name = sqlc.arg('name'),
    description = sqlc.arg('description'),
    sort_order = sqlc.arg('sort_order'),
    updated_at = now()
WHERE id = sqlc.arg('id')
RETURNING id, name, description, sort_order, created_at, updated_at;

-- name: DeleteGroup :execrows
DELETE FROM monitor_groups WHERE id = sqlc.arg('id');

-- name: GetGroup :one
SELECT id, name, description, sort_order, created_at, updated_at
FROM monitor_groups
WHERE id = sqlc.arg('id');

-- name: ListGroups :many
SELECT id, name, description, sort_order, created_at, updated_at
FROM monitor_groups
ORDER BY sort_order, name;
