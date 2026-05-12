# Bias Firewall — API Reference

Base URL (production): `https://api.bias-firewall.com`

All requests must include a Clerk-issued JWT as a bearer token:

```
Authorization: Bearer <token>
```

The Intercept API is regional (`us-east-1`, `eu-west-1`). Pick the region
that matches your data-residency obligations; the GDPR-compliant path is
`https://eu.api.bias-firewall.com`.

---

## `POST /v1/evaluate`

Evaluates a model decision against the configured fairness rules and
returns a verdict synchronously. P99 latency target: **< 50 ms**.

### Headers

| Header | Required | Notes |
|---|---|---|
| `Authorization` | yes | `Bearer <Clerk JWT>` |
| `Content-Type` | yes | `application/json` |
| `Idempotency-Key` | recommended | Any string ≤ 256 chars; cached for 60s |

### Request body

```jsonc
{
  "pipeline_id": "pipe_hiring_v2",
  "decision":    "reject",
  "attributes":  { "gender": "F", "age": 34, "zip": "10001" },

  // Optional — included verbatim in the audit log
  "model_output": { "score": 0.42, "recommendation": "skip" },
  "context":      { "source": "applicant_screening_v3" },

  // Optional — required for fairness metrics that need cohort aggregates.
  // The keys are the protected attribute names; the inner keys are
  // group values; values are caller-supplied recent statistics.
  "cohort_stats": {
    "gender": {
      "M": { "n": 1000, "selection_rate": 0.62, "tpr": 0.7,  "fpr": 0.10 },
      "F": { "n": 1000, "selection_rate": 0.55, "tpr": 0.65, "fpr": 0.11 }
    }
  }
}
```

### Response

```jsonc
{
  "verdict":         "BLOCK",                  // ALLOW | BLOCK | REVIEW
  "failed_rule_id":  "rule_di_gender",         // optional
  "reason":          "disparate impact ratio 0.61 < threshold 0.800",
  "metric_results": [
    {
      "rule_id":   "rule_di_gender",
      "metric":    "disparate_impact",
      "threshold": 0.80,
      "actual":    0.61,
      "passed":    false,
      "reason":    "ratio 0.61 < 0.80"
    }
  ]
}
```

### Status codes

| Code | When |
|---|---|
| `200` | Verdict returned (including BLOCK and REVIEW) |
| `400` | Malformed JSON or missing required field |
| `401` | Missing or invalid bearer token |
| `413` | Request body exceeds 64 KiB |
| `429` | Per-tenant rate limit exceeded |
| `5xx` | Transient upstream — SDKs retry these |

### Idempotency

Requests with the same `Idempotency-Key` within 60 seconds receive the
cached response and the response carries `X-Idempotency-Cache: HIT`.

### Insufficient cohort data

When a configured rule references a protected attribute or group not
present in the request's `cohort_stats`, the affected metric returns
`insufficient: true` and the verdict is downgraded to `REVIEW` per the
PRD §8 fallback policy — the firewall never silently allows.

---

## Health endpoints

- `GET /health` — **liveness**; the process is up. Always `200 {"status":"ok"}`.
  No downstream dependencies are checked, so a transient Postgres or Redis
  blip never causes a pod restart.
- `GET /ready` — **readiness**; the process is ready to serve traffic. Pings
  Postgres and Redis with a 3-second timeout each. Returns `503` with a
  `{"status":"degraded","checks":{…}}` body if either dependency is
  unavailable, so the load balancer can pull the pod out of rotation without
  killing the process.

### Kubernetes probe wiring

Copy-paste into a Deployment spec. The mapping is intentional: liveness must
**not** depend on Postgres/Redis (a database outage shouldn't bounce every
pod), but readiness **must**, so unhealthy pods stop receiving traffic.

```yaml
livenessProbe:
  httpGet:
    path: /health
    port: 8080
  initialDelaySeconds: 5
  periodSeconds: 10
  failureThreshold: 3      # ~30s before restart
readinessProbe:
  httpGet:
    path: /ready
    port: 8080
  initialDelaySeconds: 2
  periodSeconds: 5
  failureThreshold: 2      # ~10s before pulling from LB
```

> **Common mistake:** swapping the two paths. If `livenessProbe` hits
> `/ready`, every Redis hiccup will restart every pod simultaneously.

---

## Webhook contract (outbound)

When a decision is `BLOCK`ed, the firewall POSTs to every active webhook
endpoint configured for the originating pipeline:

```jsonc
{
  "decision_id":    "dec_…",
  "pipeline_id":    "pipe_…",
  "verdict":        "BLOCK",
  "failed_rule_id": "rule_…",
  "reason":         "…",
  "decision":       "reject",
  "delivered_at":   "2026-05-09T12:34:56Z"
}
```

Headers:

```
Content-Type: application/json
User-Agent: bias-firewall-webhook/1
X-BiasFirewall-Signature: sha256=<hex HMAC of body using the endpoint secret>
```

Verify the signature in your handler — never trust the payload otherwise.
