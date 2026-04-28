-- name: InsertAuditLog :one
INSERT INTO audit_log (
    decision_id,
    pipeline_id,
    org_id,
    verdict,
    violated_rule_id,
    metric,
    protected_attribute,
    metric_value,
    threshold_value,
    model_payload,
    attributes,
    context,
    latency_degraded,
    processing_ms,
    review_status,
    reviewed_by_id,
    reviewer_note,
    reviewed_at,
    row_hash
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14,
    $15, $16, $17, $18, $19
)
RETURNING id, logged_at;

-- name: ListAuditLog :many
SELECT * FROM audit_log
WHERE org_id = $1
  AND logged_at >= $2
  AND logged_at <  $3
  AND ($4::text IS NULL OR verdict = $4)
  AND ($5::uuid IS NULL OR pipeline_id = $5)
  AND ($6::text IS NULL OR protected_attribute = $6)
ORDER BY logged_at DESC
LIMIT $7 OFFSET $8;

-- name: CountAuditLog :one
SELECT COUNT(*) FROM audit_log
WHERE org_id = $1
  AND logged_at >= $2
  AND logged_at <  $3
  AND ($4::text IS NULL OR verdict = $4)
  AND ($5::uuid IS NULL OR pipeline_id = $5)
  AND ($6::text IS NULL OR protected_attribute = $6);

-- name: GetAuditLogEntry :one
SELECT * FROM audit_log WHERE id = $1 AND org_id = $2;
