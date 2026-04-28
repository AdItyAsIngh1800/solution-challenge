-- name: UpsertUser :one
INSERT INTO users (clerk_id, email, role, org_id)
VALUES ($1, $2, $3, $4)
ON CONFLICT (clerk_id) DO UPDATE
    SET email      = EXCLUDED.email,
        updated_at = NOW()
RETURNING *;

-- name: GetUserByClerkID :one
SELECT * FROM users WHERE clerk_id = $1;

-- name: GetUserByID :one
SELECT * FROM users WHERE id = $1;

-- name: ListUsersByOrg :many
SELECT * FROM users WHERE org_id = $1 ORDER BY created_at ASC;

-- name: UpdateUserRole :one
UPDATE users SET role = $2 WHERE id = $1 AND org_id = $3 RETURNING *;
