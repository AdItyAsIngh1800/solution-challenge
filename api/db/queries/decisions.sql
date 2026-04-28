-- name: CreateDecision :one
INSERT INTO decisions (
    idempotency_key,
    pipeline_id,
    org_id,
    verdict,
    violated_rule_id,
    metric_value,
    threshold_value,
    model_payload,
    attributes,
    context,
    latency_degraded,
    processing_ms
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12
)
RETURNING *;

-- name: GetDecisionByIdempotencyKey :one
SELECT * FROM decisions
WHERE idempotency_key = $1;

-- name: GetDecisionByID :one
SELECT * FROM decisions
WHERE id = $1;

-- name: ListPendingDecisions :many
SELECT * FROM decisions
WHERE org_id = $1
  AND review_status = 'pending'
  AND verdict IN ('BLOCK', 'REVIEW')
ORDER BY created_at ASC
LIMIT $2 OFFSET $3;

-- name: CountPendingDecisions :one
SELECT COUNT(*) FROM decisions
WHERE org_id = $1
  AND review_status = 'pending';

-- name: ResolveDecision :one
UPDATE decisions
SET review_status = $2,
    reviewed_by   = $3,
    reviewer_note = $4,
    reviewed_at   = NOW()
WHERE id = $1
  AND review_status = 'pending'
RETURNING *;

-- name: EscalateDecision :one
UPDATE decisions
SET review_status = 'escalated',
    escalated_to  = $2,
    reviewer_note = $3,
    reviewed_by   = $4,
    reviewed_at   = NOW()
WHERE id = $1
  AND review_status = 'pending'
RETURNING *;

-- name: GetNextReviewItem :one
SELECT * FROM decisions
WHERE org_id = $1
  AND review_status = 'pending'
  AND verdict IN ('BLOCK', 'REVIEW')
ORDER BY created_at ASC
LIMIT 1
FOR UPDATE SKIP LOCKED;
