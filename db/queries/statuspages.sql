-- name: CreateStatusPage :one
INSERT INTO status_pages (name, slug, is_public, config)
VALUES (sqlc.arg('name'), sqlc.arg('slug'), sqlc.arg('is_public'), sqlc.arg('config'))
RETURNING id, name, slug, is_public, config, created_at, updated_at;

-- name: UpdateStatusPage :one
UPDATE status_pages
SET name = sqlc.arg('name'),
    slug = sqlc.arg('slug'),
    is_public = sqlc.arg('is_public'),
    config = sqlc.arg('config'),
    updated_at = now()
WHERE id = sqlc.arg('id')
RETURNING id, name, slug, is_public, config, created_at, updated_at;

-- name: DeleteStatusPage :execrows
DELETE FROM status_pages WHERE id = sqlc.arg('id');

-- name: GetStatusPage :one
SELECT id, name, slug, is_public, config, created_at, updated_at
FROM status_pages
WHERE id = sqlc.arg('id');

-- name: GetStatusPageBySlug :one
SELECT id, name, slug, is_public, config, created_at, updated_at
FROM status_pages
WHERE slug = sqlc.arg('slug');

-- name: ListStatusPages :many
SELECT id, name, slug, is_public, config, created_at, updated_at
FROM status_pages
ORDER BY name;

-- name: ListStatusPageComponents :many
SELECT id, status_page_id, name, description, monitor_id, monitor_group_id,
       sort_order, show_uptime, created_at, updated_at
FROM status_page_components
WHERE status_page_id = sqlc.arg('status_page_id')
ORDER BY sort_order, name;

-- name: CreateStatusPageComponent :one
INSERT INTO status_page_components (
    status_page_id, name, description, monitor_id, monitor_group_id, sort_order, show_uptime
)
VALUES (
    sqlc.arg('status_page_id'), sqlc.arg('name'), sqlc.arg('description'),
    sqlc.narg('monitor_id'), sqlc.narg('monitor_group_id'), sqlc.arg('sort_order'), sqlc.arg('show_uptime')
)
RETURNING id, status_page_id, name, description, monitor_id, monitor_group_id,
          sort_order, show_uptime, created_at, updated_at;

-- name: UpdateStatusPageComponent :one
UPDATE status_page_components
SET name = sqlc.arg('name'),
    description = sqlc.arg('description'),
    monitor_id = sqlc.narg('monitor_id'),
    monitor_group_id = sqlc.narg('monitor_group_id'),
    sort_order = sqlc.arg('sort_order'),
    show_uptime = sqlc.arg('show_uptime'),
    updated_at = now()
WHERE id = sqlc.arg('id') AND status_page_id = sqlc.arg('status_page_id')
RETURNING id, status_page_id, name, description, monitor_id, monitor_group_id,
          sort_order, show_uptime, created_at, updated_at;

-- name: DeleteStatusPageComponent :execrows
DELETE FROM status_page_components
WHERE id = sqlc.arg('id') AND status_page_id = sqlc.arg('status_page_id');
