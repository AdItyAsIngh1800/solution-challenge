-- name: CreateUser :one
INSERT INTO users (clerk_id, email, role)
VALUES ($1, $2, $3)
RETURNING *;

-- name: GetUserByClerkID :one
SELECT * FROM users
WHERE clerk_id = $1 LIMIT 1;

-- name: CreatePipeline :one
INSERT INTO pipelines (user_id, name, description)
VALUES ($1, $2, $3)
RETURNING *;

-- name: GetPipeline :one
SELECT * FROM pipelines
WHERE id = $1 LIMIT 1;

-- name: ListPipelinesForUser :many
SELECT * FROM pipelines
WHERE user_id = $1
ORDER BY created_at DESC;

-- name: CreateRule :one
INSERT INTO rules (pipeline_id, name, metric_type, protected_attribute, threshold, action)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: ListRulesForPipeline :many
SELECT * FROM rules
WHERE pipeline_id = $1
ORDER BY created_at DESC;

-- name: CreateDecision :one
INSERT INTO decisions (pipeline_id, verdict, metadata)
VALUES ($1, $2, $3)
RETURNING *;

-- name: CreateAuditLog :one
INSERT INTO audit_log (decision_id, details)
VALUES ($1, $2)
RETURNING *;
