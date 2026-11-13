-- name: GetUserByEmail :one
SELECT id, email, password_hash, name, role_id, is_active, created_at, updated_at, last_login_at
FROM users
WHERE email = sqlc.arg('email');

-- name: GetUserByID :one
SELECT id, email, password_hash, name, role_id, is_active, created_at, updated_at, last_login_at
FROM users
WHERE id = sqlc.arg('id');

-- name: CreateUser :one
INSERT INTO users (email, password_hash, name, role_id, is_active)
VALUES (sqlc.arg('email'), sqlc.arg('password_hash'), sqlc.arg('name'), sqlc.arg('role_id'), sqlc.arg('is_active'))
RETURNING id, email, password_hash, name, role_id, is_active, created_at, updated_at, last_login_at;

-- name: UpdateUser :one
UPDATE users
SET email = sqlc.arg('email'),
    password_hash = sqlc.arg('password_hash'),
    name = sqlc.arg('name'),
    role_id = sqlc.arg('role_id'),
    is_active = sqlc.arg('is_active'),
    updated_at = now()
WHERE id = sqlc.arg('id')
RETURNING id, email, password_hash, name, role_id, is_active, created_at, updated_at, last_login_at;

-- name: ListUsers :many
SELECT id, email, password_hash, name, role_id, is_active, created_at, updated_at, last_login_at
FROM users
WHERE (
    sqlc.narg('cursor_created_at')::timestamptz IS NULL
    OR (created_at, id) < (sqlc.narg('cursor_created_at')::timestamptz, sqlc.narg('cursor_id')::uuid)
)
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg('limit');

-- name: CountUsers :one
SELECT count(*) FROM users;

-- name: DeleteUser :execrows
DELETE FROM users WHERE id = sqlc.arg('id');

-- name: UpdateLastLogin :execrows
UPDATE users
SET last_login_at = sqlc.arg('last_login_at'), updated_at = now()
WHERE id = sqlc.arg('id');

-- name: GetRoleByName :one
SELECT id, name, permissions, is_system
FROM roles
WHERE name = sqlc.arg('name');

-- name: GetRoleByID :one
SELECT id, name, permissions, is_system
FROM roles
WHERE id = sqlc.arg('id');

-- name: ListRoles :many
SELECT id, name, permissions, is_system
FROM roles
ORDER BY name;

-- name: CreateSession :one
INSERT INTO sessions (user_id, token_hash, csrf_hash, user_agent, ip, expires_at)
VALUES (
    sqlc.arg('user_id'), sqlc.arg('token_hash'), sqlc.arg('csrf_hash'),
    sqlc.arg('user_agent'), sqlc.arg('ip'), sqlc.arg('expires_at')
)
RETURNING id, user_id, token_hash, csrf_hash, user_agent, ip, expires_at, created_at;

-- name: GetSessionByTokenHash :one
SELECT id, user_id, token_hash, csrf_hash, user_agent, ip, expires_at, created_at
FROM sessions
WHERE token_hash = sqlc.arg('token_hash');

-- name: DeleteSession :execrows
DELETE FROM sessions WHERE id = sqlc.arg('id');

-- name: DeleteExpiredSessions :execrows
DELETE FROM sessions WHERE expires_at <= sqlc.arg('now');

-- name: CreateAPIToken :one
INSERT INTO api_tokens (user_id, name, prefix, token_hash, scopes, expires_at)
VALUES (
    sqlc.arg('user_id'), sqlc.arg('name'), sqlc.arg('prefix'),
    sqlc.arg('token_hash'), sqlc.arg('scopes'), sqlc.narg('expires_at')
)
RETURNING id, user_id, name, prefix, token_hash, scopes, expires_at, last_used_at, revoked_at, created_at;

-- name: GetAPITokenByTokenHash :one
SELECT id, user_id, name, prefix, token_hash, scopes, expires_at, last_used_at, revoked_at, created_at
FROM api_tokens
WHERE token_hash = sqlc.arg('token_hash');

-- name: ListAPITokensByUser :many
SELECT id, user_id, name, prefix, token_hash, scopes, expires_at, last_used_at, revoked_at, created_at
FROM api_tokens
WHERE user_id = sqlc.arg('user_id')
ORDER BY created_at DESC;

-- name: RevokeAPIToken :execrows
UPDATE api_tokens
SET revoked_at = now()
WHERE id = sqlc.arg('id') AND user_id = sqlc.arg('user_id') AND revoked_at IS NULL;

-- name: TouchAPIToken :execrows
UPDATE api_tokens
SET last_used_at = sqlc.arg('last_used_at')
WHERE id = sqlc.arg('id');
