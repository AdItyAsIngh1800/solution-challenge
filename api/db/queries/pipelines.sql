-- name: CreatePipeline :one
INSERT INTO pipelines (name, description, org_id, fallback_action, created_by)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: GetPipelineByID :one
SELECT * FROM pipelines WHERE id = $1 AND org_id = $2;

-- name: ListPipelines :many
SELECT * FROM pipelines
WHERE org_id = $1
ORDER BY created_at ASC;

-- name: UpdatePipeline :one
UPDATE pipelines
SET name            = $2,
    description     = $3,
    fallback_action = $4
WHERE id = $1 AND org_id = $5
RETURNING *;

-- name: SetPipelineActive :one
UPDATE pipelines SET active = $2 WHERE id = $1 AND org_id = $3 RETURNING *;
