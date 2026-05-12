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

-- name: EnqueueReview :one
INSERT INTO review_queue (decision_id, pipeline_id)
VALUES ($1, $2)
RETURNING *;

-- name: ClaimReviewItem :one
UPDATE review_queue
SET status = 'CLAIMED',
    claimed_by = $1,
    claimed_at = NOW()
WHERE id = (
    SELECT id FROM review_queue
    WHERE status = 'PENDING'
    ORDER BY created_at
    FOR UPDATE SKIP LOCKED
    LIMIT 1
)
RETURNING *;

-- name: ResolveReviewItem :one
UPDATE review_queue
SET status = 'RESOLVED',
    resolution = $2,
    note = $3,
    resolved_at = NOW()
WHERE id = $1
RETURNING *;

-- name: ListActiveWebhooksForPipeline :many
SELECT * FROM webhook_endpoints
WHERE pipeline_id = $1 AND active = TRUE;

-- name: CreateOverflow :one
-- Synchronous fallback when the in-memory persister channel is full.
INSERT INTO persister_overflow (payload)
VALUES ($1)
RETURNING *;

-- name: ClaimOverflowBatch :many
-- FIFO replay claim used by cmd/persister-drain. The drained rows are
-- DELETE'd by their ids only after a successful replay through the
-- normal persister pipeline, so a mid-run crash leaves them reclaimable.
SELECT * FROM persister_overflow
ORDER BY attempted_at
FOR UPDATE SKIP LOCKED
LIMIT $1;

-- name: DeleteOverflow :exec
DELETE FROM persister_overflow
WHERE id = ANY(@ids::uuid[]);
