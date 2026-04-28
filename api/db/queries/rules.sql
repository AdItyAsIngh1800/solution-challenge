-- name: ListActiveRules :many
SELECT * FROM rules
WHERE pipeline_id = $1
  AND active = true
ORDER BY created_at ASC;

-- name: GetRule :one
SELECT * FROM rules
WHERE id = $1;

-- name: CreateRule :one
INSERT INTO rules (
    pipeline_id,
    metric,
    protected_attribute,
    threshold,
    direction,
    action,
    legal_rationale,
    created_by
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING *;

-- name: UpdateRule :one
UPDATE rules
SET metric              = $2,
    protected_attribute = $3,
    threshold           = $4,
    direction           = $5,
    action              = $6,
    legal_rationale     = $7
WHERE id = $1
RETURNING *;

-- name: SetRuleActive :one
UPDATE rules SET active = $2 WHERE id = $1 RETURNING *;
