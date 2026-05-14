# Real-Time Bias Firewall

Middleware that intercepts AI model decisions in real time, evaluates them
against configurable fairness metrics, and returns one of three verdicts
before the decision reaches end users or downstream systems:

```
Model output ─→  POST /v1/evaluate  ─→  ALLOW   (ship it)
                                        BLOCK   (refuse; webhook fires)
                                        REVIEW  (human queue)
```

Unlike post-hoc auditing tools (IBM AI Fairness 360, the What-If Tool),
the firewall stops biased decisions *before* they execute. P99 budget:
**< 50 ms**.

The full product brief is in [`PRD.md`](PRD.md); design system and screen
specs in [`DESIGN.md`](DESIGN.md); architecture decisions in
[`TECHSTACK.md`](TECHSTACK.md).

---

## Architecture

```
   Customer ML service
        │  (Python or Node SDK)
        ▼
   HTTPS / Clerk JWT
        │
        ▼
   AWS ALB ──→ ECS Fargate task (Go API)
                  ├─ Clerk auth middleware
                  ├─ Per-tenant rate limit (httprate)
                  ├─ Idempotency cache (Redis, 60s)
                  ├─ Rules cache (in-process + Redis pubsub invalidation)
                  └─ Engine.Evaluate  ────────────  ZERO I/O, ~250 ns/op
                                                    │
                          ┌─────────────────────────┘  (HTTP 200 + verdict)
                          │
                          ▼  (async, off the request path)
                    Persister  ──→  Postgres (Supabase)
                                     ├── decisions
                                     ├── audit_log     ← append-only (SOC 2 PI1.4)
                                     └── review_queue  (BLOCK + REVIEW)
                          │
            ┌─────────────┼─────────────────┐
            ▼             ▼                 ▼
   Webhook deliverer   SNS notifier   Review-queue worker
   (HMAC-signed)       (email/Slack)  (FOR UPDATE SKIP LOCKED)

   Hourly EventBridge → cmd/persister-drain      (drains persister_overflow)
   Daily  EventBridge → cmd/audit-archive        (>90d audit_log → S3 Glacier)
```

Regional deploys (`us-east-1`, `eu-west-1`) are independent — tenants are
pinned at signup and there is no cross-region replication, satisfying GDPR
data residency by construction.

---

## Repo layout

| Path | What's there |
|---|---|
| [`api/`](api) | Go 1.25 control plane. `cmd/server`, `cmd/audit-archive`, `cmd/persister-drain`. |
| [`api/internal/engine`](api/internal/engine) | Zero-I/O fairness engine (Disparate Impact, Demographic Parity, Equalized Odds). |
| [`api/internal/async`](api/internal/async) | Persister + webhook deliverer + overflow fallback. |
| [`api/internal/middleware`](api/internal/middleware) | Clerk auth + httprate per-tenant limiter. |
| [`api/schema/schema.sql`](api/schema/schema.sql) | Postgres schema. `audit_log` is append-only by GRANT *and* trigger. |
| [`dashboard/`](dashboard) | Next.js 14 dashboard (App Router, tRPC, Tailwind, Clerk). |
| [`sdk/python/`](sdk/python) | `bias-firewall` PyPI package (httpx + pydantic, sync + async). |
| [`sdk/node/`](sdk/node) | `@bias-firewall/sdk` npm package (axios + zod). |
| [`infra/`](infra) | Terraform: VPC, ALB, ECS, ElastiCache, Secrets Manager. |
| [`tests/load/`](tests/load) | k6 — 10K-RPS SLA mode + ratelimit-regression mode. |
| [`tests/e2e/`](tests/e2e) | End-to-end docker-compose stack + Go integration test. |
| [`docs/`](docs) | Public API reference, SDK guides, SOC 2 readiness checklist. |
| [`ROADMAP.md`](ROADMAP.md) | Post-launch remediation plan (status of every fix). |

---

## Quick start (local)

Requires Docker, Go 1.25+, Node 18+, Python 3.9+.

```bash
# 1. Stand up Postgres + Redis + API
docker compose -f tests/e2e/docker-compose.yml up -d postgres redis
psql "postgres://bias:bias@localhost:5432/bias_firewall?sslmode=disable" \
     -f api/schema/schema.sql

# 2. Run the API server against the local stack
cd api
DATABASE_URL=postgres://bias:bias@localhost:5432/bias_firewall?sslmode=disable \
REDIS_URL=redis://localhost:6379/0 \
CLERK_SECRET_KEY=sk_test_dummy \
OTEL_DISABLED=true \
go run ./cmd/server

# 3. Health-check it
curl -s http://localhost:8080/health
# → {"status":"ok"}

curl -s http://localhost:8080/ready
# → {"status":"ok","timestamp":"...","checks":{"postgres":"ok","redis":"ok"}}
```

`/health` is liveness (always 200); `/ready` is readiness (pings Postgres
and Redis, 503 on either failure). k8s probe wiring example in
[`docs/api.md`](docs/api.md#kubernetes-probe-wiring).

### Run the dashboard

```bash
cd dashboard
cp .env.example .env.local      # fill in Clerk keys + API URL
npm install
npm run dev                      # http://localhost:3000
```

### Use the SDKs

```python
# Python
from bias_firewall import BiasFirewall

with BiasFirewall(api_key="bf_test_…") as fw:
    result = fw.evaluate(
        pipeline_id="hiring_v2",
        decision="reject",
        attributes={"gender": "F", "age": 34},
        cohort_stats={"gender": {
            "M": {"n": 1000, "selection_rate": 0.62},
            "F": {"n": 1000, "selection_rate": 0.55},
        }},
    )
    if result.verdict == "BLOCK":
        raise FirewallBlocked(result.failed_rule_id, result.reason)
```

```ts
// Node
import { BiasFirewall } from "@bias-firewall/sdk";

const fw = new BiasFirewall({ apiKey: process.env.BF_API_KEY! });
const result = await fw.evaluate({
    pipelineId: "hiring_v2",
    decision: "reject",
    attributes: { gender: "F", age: 34 },
});
```

Both SDKs:
- default to a `BLOCK` fallback if the firewall is unreachable (safety
  default; configurable to `null`/throw),
- honour `Retry-After` on `429`,
- ship a circuit breaker (5 failures → 30 s open).

Full integration guide: [`docs/sdks.md`](docs/sdks.md).

---

## Testing

| Layer | Command | Notes |
|---|---|---|
| Go unit | `cd api && go test ./...` | ~25 tests across engine, async, middleware, handler, db. |
| Engine bench | `cd api && go test -bench=BenchmarkEvaluate -run=^$ ./internal/engine/` | Baseline: **~250 ns/op @ 3 rules**. Regression alert if > 500 ns/op. |
| Audit-log immutability | `BF_AUDIT_TEST_{ADMIN,APP,ARCHIVE}_URL=… go test -tags=audit_immutability …` | Live Postgres; gates SOC 2 PI1.4 in CI. |
| Persister integration | `BF_PERSISTER_TEST_DB=… go test -tags=persister_integration …` | Audit-details shape + overflow fallback. |
| Python SDK | `cd sdk/python && pip install -e ".[dev]" && pytest` | httpx-mocked retry + Retry-After tests. |
| Node SDK | `cd sdk/node && npm install && npx vitest run` | axios-stubbed retry tests. |
| E2E | `BF_E2E=1 go test -tags=e2e -count=1 ./tests/e2e/...` | Stands up the full stack; asserts BLOCK + HMAC webhook signature. |
| Load (SLA) | `MODE=sla k6 run tests/load/evaluate.k6.js` | 10K RPS, gates `http_req_duration p(99) < 50ms`. |
| Load (ratelimit) | `MODE=ratelimit k6 run tests/load/evaluate.k6.js` | Bursts above the cap; gates `429 + Retry-After: 1`. |

CI runs the unit + bench + audit-immutability tests on every PR; load
tests run nightly against staging.

---

## Operational hooks

| Concern | Where |
|---|---|
| **Latency** | OpenTelemetry traces on every request (`otel.Tracer` in `internal/observability`). OTLP gRPC → Datadog or any compatible collector. |
| **Audit durability** | Two OTel counters: `bias_firewall.persister.overflowed_total` (operational warn) and `bias_firewall.persister.dropped_total` (page — SOC 2 PI1.4). Per-`verdict` attribute. |
| **Rate limit visibility** | `429` body is `{"error":"rate_limit_exceeded"}` with `Retry-After: 1`; SDKs back off automatically. |
| **Audit archive** | `cmd/audit-archive` — daily EventBridge → ECS; >90d rows go to S3 Glacier. Idempotent via fingerprint-keyed PutObject. |
| **Overflow replay** | `cmd/persister-drain` — hourly; transactionally claims + replays + deletes `persister_overflow` rows. At-least-once. |

---

## Compliance

The system is SOC 2 Type II–targeted. The auditable controls + open gaps
are in [`docs/compliance/soc2-readiness.md`](docs/compliance/soc2-readiness.md);
data-flow boundaries and the personal-data inventory are in
[`docs/compliance/data-flows.md`](docs/compliance/data-flows.md).

Highlights of what's enforced today:

- **PI1.4 (append-only audit log)** — Postgres `REVOKE UPDATE, DELETE,
  TRUNCATE ON audit_log FROM PUBLIC` + a `BEFORE` trigger that raises
  even for the schema owner; only the dedicated `bias_archive` role
  (used exclusively by `cmd/audit-archive`) is exempt. Regression-tested
  in CI under the `audit_immutability` build tag.
- **PI1.2 (idempotency)** — 60 s Redis-keyed cache on `Idempotency-Key`.
- **CC6.1 (TLS everywhere, secrets in Secrets Manager)** — Terraform sets
  TLS on the ALB; `CLERK_SECRET_KEY` and DB URLs are injected from AWS
  Secrets Manager.
- **A1.3 (capacity testing)** — k6 load test gates the 10K-RPS / < 50 ms
  P99 SLA on every release branch.

---

## Roadmap

[`ROADMAP.md`](ROADMAP.md) tracks every post-launch fix with a
status column and commit hash. The Phase 8 smoke-test follow-ups
(23 atomic tasks across hotfix / security / reliability / cleanup sprints)
are all merged.

---

## License

Apache-2.0. See `LICENSE` (TODO — placeholder).

## Contributing

PRs welcome. Conventions worth knowing before you open one:

- Commit message style: `type(scope): summary` (e.g. `fix(api): …`).
- Don't commit the host-built Go binaries (`/api/{server,bias-firewall-api,audit-archive,persister-drain}` are gitignored — `api/Dockerfile` builds inside its own stage anyway).
- New SQL goes through `sqlc generate` after editing `api/query/query.sql` or `api/schema/schema.sql`.
- For changes that affect the documented API contract (status codes, headers, response shape), update `docs/api.md` in the same PR.
