-- name: GetWorkspaceSettings :one
SELECT name, timezone, public_url, branding, updated_at
FROM workspace_settings
WHERE id = 1;

-- name: UpdateWorkspaceSettings :one
INSERT INTO workspace_settings (id, name, timezone, public_url, branding, updated_at)
VALUES (
    1, sqlc.arg('name'), sqlc.arg('timezone'), sqlc.arg('public_url'),
    sqlc.arg('branding'), now()
)
ON CONFLICT (id) DO UPDATE SET
    name = EXCLUDED.name,
    timezone = EXCLUDED.timezone,
    public_url = EXCLUDED.public_url,
    branding = EXCLUDED.branding,
    updated_at = now()
RETURNING name, timezone, public_url, branding, updated_at;
