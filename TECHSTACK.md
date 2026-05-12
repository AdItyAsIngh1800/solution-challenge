# Tech Stack Recommendation: Real-Time Bias Firewall

---

## 1. Understanding the Project

**Type:** B2B SaaS middleware API — a latency-sensitive decision intercept layer with a compliance dashboard frontend, human review queue, and SDK distribution.

**Core problem:** Intercept AI model outputs in < 50ms P99, evaluate for fairness violations, route to human review, and maintain a tamper-proof 7-year audit trail — all at 10,000 concurrent decisions/second.

**Expected Scale**

| Horizon | Decisions/day | Concurrent eval/sec | Storage |
|---|---|---|---|
| Month 6 | 1M | ~12 peak | ~50GB audit logs |
| Year 1 | 10M | ~120 peak | ~500GB |
| Year 3 | 500M+ | ~6,000 peak | ~25TB |

**Core constraints that drive all decisions:**
- **Hard latency SLA:** < 50ms P99 added overhead — this is the non-negotiable constraint that eliminates several otherwise reasonable choices
- **10K RPS throughput at launch** — must be horizontally scalable from day 1
- **3-person team, 12-week MVP** — cannot afford an exotic stack
- **Immutable audit logs, 7-year retention** — needs append-only storage with cryptographic integrity
- **US + EU data residency separation** — multi-region deployment required; not optional
- **SOC 2 Type II path** — managed services with compliance certifications preferred

---

## 2. Requirements Matrix

**Performance Needs**

| Metric | Target | Critical? |
|---|---|---|
| Firewall API P99 latency | < 50ms | Hard constraint |
| Firewall API P50 latency | < 15ms | Target |
| Webhook delivery latency | < 30s | High |
| Dashboard page load | < 2s | Medium |
| Rules config propagation | < 60s | High |
| Throughput at launch | 10K RPS | Hard constraint |

**Key architectural implications of the 50ms P99 SLA:**
The fairness rules engine must be compute-bounded (in-memory, no I/O in the hot path). This means: no database queries during evaluation, rules cached in-process, and the evaluation layer must be written in a language where a median request completes in ~5ms to leave budget for network transit.

---

## 3. Tech Stack Options

---

### Option 1: "The Latency-First Stack" — Go + React/Next.js

**Full Stack Breakdown**

| Layer | Technology | Why |
|---|---|---|
| **Intercept API** | Go + Chi router | Compiled, ~1ms/req median, goroutines for 10K concurrent RPS with minimal memory |
| **Rules Engine** | Go (in-process, zero I/O) | Rules loaded into memory at startup; evaluation is pure CPU — Go's speed is decisive here |
| **Dashboard Frontend** | Next.js 14 + TypeScript | App Router for server components, great for data tables, strong TypeScript ecosystem |
| **Dashboard Backend** | Next.js API Routes + tRPC | Type-safe API between frontend and Postgres; thin layer, no extra service |
| **Primary Database** | PostgreSQL 16 (RDS) | Audit log, user data, rule configs; mature, SOC 2 compliant managed options |
| **Audit Log Storage** | PostgreSQL (append-only) + S3 Glacier | Hot data in Postgres; archive to S3 Glacier for 7-year retention at ~$0.004/GB/mo |
| **Review Queue** | PostgreSQL SKIP LOCKED + pg_notify | Eliminates a separate queue service; SKIP LOCKED pattern handles concurrent reviewer reads cleanly |
| **Real-time notifications** | Webhooks (Go) + AWS SNS → email/Slack | Go handles webhook delivery; SNS handles fan-out to email/Slack/PagerDuty |
| **Caching / Rule Store** | Redis (ElastiCache) | Rule configs cached; idempotency keys; circuit breaker state |
| **SDK distribution** | Python (PyPI) + Node.js (npm) | Thin HTTP clients wrapping the Go API; easy to ship in week 2 |
| **Auth** | Auth0 or Clerk | Managed auth removes a compliance surface area risk |
| **Deployment** | AWS ECS Fargate (US + EU regions) | Managed containers; data residency via VPC + region separation; SOC 2 ready |
| **CI/CD** | GitHub Actions | Standard, integrates with ECS; handles PyPI/npm publish too |
| **Observability** | Datadog (APM + Logs + RUM) | Single pane for latency SLA monitoring, error tracking, audit |
| **IaC** | Terraform | Reproducible multi-region infra |

**Architecture Diagram**

```
                          ┌─────────────────────────────────────────┐
                          │         Customer ML Pipeline            │
                          │   Python SDK / Node SDK / Raw REST      │
                          └──────────────────┬──────────────────────┘
                                             │ POST /v1/evaluate
                                             ▼
                    ┌────────────────────────────────────────┐
                    │     AWS ALB (US-EAST or EU-WEST)       │
                    └──────────────┬─────────────────────────┘
                                   │
              ┌────────────────────▼───────────────────────┐
              │        Go Intercept API (ECS Fargate)       │
              │   • Rules loaded from Redis cache           │
              │   • Fairness engine: pure in-process Go     │
              │   • Idempotency check via Redis             │
              │   • Verdict: ALLOW / BLOCK / REVIEW         │
              └────┬──────────────┬──────────────┬──────────┘
                   │              │              │
            ALLOW: │      BLOCK/  │              │ async
            return │      REVIEW: │              │ always
                   │      write   │              ▼
                   │      to DB   │      ┌──────────────────┐
                   │              │      │  Audit Log Write  │
                   │              │      │  (Postgres,       │
                   │              │      │  append-only)     │
                   │              │      └──────────────────┘
                   │              ▼
                   │    ┌──────────────────────────┐
                   │    │  Review Queue (Postgres   │
                   │    │  SKIP LOCKED + pg_notify) │
                   │    └──────────┬───────────────┘
                   │               │
                   │               ▼
                   │    ┌──────────────────────────┐
                   │    │  Webhook Worker (Go)      │
                   │    │  + AWS SNS               │
                   │    │  → Email / Slack / PD     │
                   │    └──────────────────────────┘
                   │
                   ▼
        ┌──────────────────────────────────┐
        │  Next.js Dashboard               │
        │  (Compliance + Engineering UI)   │
        │  tRPC → Postgres (read side)     │
        └──────────────────────────────────┘
```

**Why this satisfies the 50ms SLA:**
- Go median request: ~1–3ms processing time
- Redis cache hit for rule lookup: ~0.5ms
- Network round-trip (within AWS region): ~1–2ms
- Total budget used: ~5–6ms → **44ms of headroom** for customer network transit

**Pros**
- Go is the only mainstream language where 10K RPS at < 50ms P99 is *easy*, not an engineering achievement
- ECS Fargate handles horizontal scaling transparently — no cluster management
- PostgreSQL SKIP LOCKED eliminates Redis/SQS for the queue (one less service to operate for a 3-person team)
- Postgres append-only + S3 Glacier is the most cost-effective path to 7-year audit retention
- AWS has SOC 2, GDPR, and data residency controls already certified — inherits into your compliance posture
- Auth0/Clerk removes auth from your SOC 2 audit surface

**Cons**
- Go has a steeper learning curve — if none of your 3 engineers know it, factor in 2–4 weeks ramp
- More moving parts than a pure-Next.js monolith — but each part is justified by a hard requirement
- Terraform takes time to set up properly for multi-region; budget a week
- Datadog is expensive ($15–40K/year at scale) — can substitute Grafana + OpenTelemetry for cost savings, but harder to set up

---

### Option 2: "The Python-Native Stack" — FastAPI + React/Next.js

**Full Stack Breakdown**

| Layer | Technology | Why |
|---|---|---|
| **Intercept API** | FastAPI (async) + Uvicorn + Gunicorn | Python async, fast for I/O-bound, familiar to ML engineers |
| **Rules Engine** | Python in-process + NumPy | Fairness metric math in NumPy; runs fast enough if kept in-process |
| **Dashboard Frontend** | Next.js 14 + TypeScript | Same as Option 1 |
| **Dashboard Backend** | FastAPI (same service or separate) | Reuse Python backend for dashboard API |
| **Primary Database** | PostgreSQL (RDS) | Same as Option 1 |
| **Audit Log** | PostgreSQL + S3 Glacier | Same pattern |
| **Review Queue** | Celery + Redis | Mature Python task queue ecosystem |
| **Notifications** | Celery worker → AWS SNS | Background task handles webhook delivery |
| **Caching** | Redis | Same as Option 1 |
| **Auth** | Auth0 or Clerk | Same |
| **Deployment** | AWS ECS Fargate | Same |
| **Observability** | Datadog or Grafana | Same |

**Performance Reality Check for 50ms SLA:**

FastAPI with Uvicorn (async) benchmarks at ~30K RPS for hello-world, but:
- Python GIL limits true parallelism — you scale via multiple processes (Gunicorn workers), not goroutines
- NumPy fairness metric math: ~0.5–2ms per decision (fast enough)
- Python median request with async: ~5–15ms processing time
- Redis lookup: ~0.5ms
- **Tighter, but achievable** — at P50. P99 under Python is spikier due to GC and GIL; you'll need more instances to hold the P99 SLA

**Pros**
- Python is what ML engineers already know — Priya writes Python all day; SDK and API code feel natural
- FastAPI is genuinely fast for a Python framework; async removes I/O blocking
- NumPy fairness metric implementations are trivially available
- Celery is battle-tested for queue processing
- Hiring Python engineers is easy; Go is harder

**Cons**
- 50ms P99 is achievable but requires careful tuning and over-provisioning (~2× more instances vs. Go for the same RPS)
- Python memory footprint per worker is ~50–100MB — Go is ~20MB; matters at 10K+ RPS
- Celery + Redis is another operational dependency vs. Postgres SKIP LOCKED
- GIL means CPU-bound fairness computation doesn't parallelize within a single process

---

### Option 3: "The TypeScript-Unified Stack" — Node.js/Bun + Next.js

**Full Stack Breakdown**

| Layer | Technology | Why |
|---|---|---|
| **Intercept API** | Bun + Hono (or Node.js + Fastify) | Bun is 3× faster than Node.js; Hono is minimal overhead |
| **Rules Engine** | TypeScript in-process | Simple metric math; no NumPy but fine for 3–5 metrics |
| **Dashboard Frontend** | Next.js 14 + TypeScript | One language everywhere |
| **Dashboard Backend** | Next.js API Routes / tRPC | Shared types, zero duplication |
| **Primary Database** | PostgreSQL + Drizzle ORM | Type-safe Postgres queries |
| **Queue** | BullMQ + Redis | Solid Node.js queue library |
| **Notifications** | BullMQ worker → webhooks | |
| **Auth** | Clerk | Best DX in the TypeScript ecosystem |
| **Deployment** | Railway or Fly.io (initial) → AWS ECS | Fly.io has multi-region built in; easier to start, migrates later |
| **Observability** | Better Stack or Axiom | Cheaper than Datadog, TypeScript-native SDKs |

**Performance Reality:**
- Bun + Hono: ~100K RPS hello-world; real decisions ~15–25ms processing P50
- Node.js + Fastify: ~60K RPS; ~20–35ms processing P50
- 50ms SLA is achievable, but Bun is still maturing (edge cases in production)
- TypeScript has no goroutines — high concurrency via async/await, which works well for this I/O pattern

**Pros**
- One language across frontend, backend, and SDKs — massive simplicity win for a 3-person team
- Bun is legitimately fast and has been production-proven at medium scale
- Clerk + tRPC + Drizzle is an excellent DX stack — fastest iteration of any option
- Easiest hiring (TypeScript engineers are everywhere)
- Cheapest to start (Railway/Fly.io vs. full AWS setup)

**Cons**
- Bun in production is still a risk — less battle-tested than Go or Python FastAPI for mission-critical latency
- Node.js/Bun memory usage is higher than Go at sustained 10K RPS
- No NumPy — fairness metric math must be hand-implemented in TS (doable but more work)
- Multi-region data residency on Railway/Fly.io is less mature than AWS ECS for GDPR compliance documentation (regulators want AWS/GCP certifications)
- BullMQ + Redis is another service vs. Postgres SKIP LOCKED

---

## 4. Comparison Table

| Criteria | Option 1 (Go + Next.js) | Option 2 (FastAPI + Next.js) | Option 3 (Bun/Node + Next.js) |
|---|---|---|---|
| **50ms P99 SLA (hardest req)** | ★★★★★ Easiest to hold | ★★★★ Achievable, needs tuning | ★★★★ Achievable, Bun risk |
| **10K RPS throughput** | ★★★★★ Native | ★★★★ Needs more instances | ★★★★ Good |
| **Dev speed (12-week MVP)** | ★★★ Go ramp if new | ★★★★ Fast if team knows Python | ★★★★★ Fastest (one language) |
| **ML engineer familiarity** | ★★★ Go is foreign | ★★★★★ Python is their world | ★★★ TS okay but JS bias |
| **SOC 2 / GDPR posture** | ★★★★★ AWS native | ★★★★★ AWS native | ★★★ Railway/Fly less documented |
| **Operational complexity** | ★★★★ Manageable | ★★★ Celery adds complexity | ★★★★ BullMQ is simple |
| **Audit log (7yr retention)** | ★★★★★ Postgres + S3 Glacier | ★★★★★ Same | ★★★★ Same (if on AWS) |
| **Hiring engineers** | ★★★ Harder | ★★★★ Easy | ★★★★★ Easiest |
| **Cost at scale** | ★★★★★ Lowest infra cost | ★★★★ Moderate | ★★★★ Moderate |
| **SDK distribution (Python + Node)** | ★★★★ SDK is thin wrapper | ★★★★★ SDK shares Go logic | ★★★★ Node SDK is native |
| **Long-term maintainability** | ★★★★★ Compiled, fast, stable | ★★★★ Strong ecosystem | ★★★★ TS ecosystem strong |

---

## 5. Final Recommendation

### Best Stack Overall: **Option 1 — Go + Next.js**

**Reasoning:**

The 50ms P99 SLA at 10K RPS is not a soft goal — it is the literal product value proposition. If the firewall degrades inference pipelines, customers churn. Go is the only reasonable choice for the intercept API under these constraints:

1. **Go holds the P99 without heroics.** At 10K RPS with Go, you have 44ms of headroom after processing. With Python FastAPI, you're down to ~30ms and the P99 spikes on GC. With Bun, you're in the same range as Python but betting on a runtime that isn't 5-year production-hardened.

2. **The rules engine must be zero-I/O in the hot path.** Go's startup time and memory model make it trivial to load rules into a struct at boot and evaluate them in pure in-process memory. This is harder to enforce discipline around in Python, where developers will reach for database lookups.

3. **3 services, not 5.** By using Postgres SKIP LOCKED for the review queue instead of Celery + Redis or BullMQ + Redis, you reduce the operational surface to: Go API + Postgres + Redis (for caching/idempotency). That's exactly what a 3-person team can operate reliably.

4. **AWS ECS Fargate is the right deployment target for SOC 2.** AWS has pre-existing compliance certifications your auditor will accept. Railway/Fly.io does not. Fargate removes cluster management entirely — one of your 3 engineers doesn't need to be a Kubernetes specialist.

5. **The dashboard doesn't need Go.** Next.js for the compliance dashboard is the right choice regardless of stack — it's the best-in-class for the data-dense, server-rendered table UIs that Marcus and Priya need. Keep Go for the hot path; Next.js for the human-facing layer.

**Hiring consideration:** If none of your 3 engineers know Go, it's still the right call — budget 2–3 weeks for ramp. Go is designed to be learned quickly (small language surface area), and the performance dividend starts paying immediately. Python developers pick up Go in ~2 weeks. The alternative — betting the 50ms SLA on Python — is a product risk that compounds at scale.

---

### Most Practical Alternative: **Option 2 — FastAPI + Next.js**

Choose this if:
- All 3 engineers are Python engineers with no Go exposure and no time to ramp
- Your design partners are willing to validate the 50ms SLA is soft (shadow mode first)
- You ship shadow mode in MVP (no enforcement), so the latency constraint is relaxed until you've tuned it

With FastAPI, your path to the SLA is: start with shadow mode, tune with real traffic, enable enforcement once you've profiled and right-sized.

---

## 6. Recommended MVP Stack — Detailed Breakdown

```
Intercept API:   Go 1.22 + Chi router
Rules Engine:    Go in-process (pure functions, zero I/O)
Rule Cache:      Redis (ElastiCache) — TTL 60s, invalidated on rule save
Idempotency:     Redis (60s key expiry)
Review Queue:    PostgreSQL + SKIP LOCKED (single table: decisions)
Audit Log:       PostgreSQL (append-only, no UPDATE/DELETE grants on table)
Audit Archive:   S3 Glacier (daily export after 90 days hot)
Notifications:   Go goroutine → HTTP webhook + AWS SES email + Slack webhooks
Auth:            Clerk (JWT validation in Go middleware)
Dashboard:       Next.js 14 App Router + TypeScript + tRPC + Drizzle ORM
Database ORM:    sqlc (Go, type-safe, no runtime reflection)
Deployment:      AWS ECS Fargate (us-east-1 + eu-west-1)
Load Balancer:   AWS ALB (one per region, separate DNS)
Secrets:         AWS Secrets Manager
Config:          AWS Parameter Store
CI/CD:           GitHub Actions (build → ECR → Fargate deploy)
Python SDK:      httpx + pydantic, published to PyPI
Node SDK:        axios + zod, published to npm
Observability:   Datadog APM (or OpenTelemetry → Grafana Cloud if cost-sensitive)
IaC:             Terraform (modules for US + EU, identical except region)
```

**12-Week MVP Timeline**

| Week | Milestone |
|---|---|
| 1–2 | Go API skeleton + `/v1/evaluate` endpoint + Redis integration + basic rules engine |
| 3–4 | PostgreSQL schema (decisions, audit log, rules, users) + Clerk auth |
| 5–6 | Python SDK (PyPI) + Node SDK (npm) + full rules engine (3 fairness metrics) |
| 7–8 | Human review queue UI (Next.js) + webhook delivery worker |
| 9–10 | Audit log query/export + compliance dashboard (KPIs, feed, audit log) |
| 11 | Load testing (10K RPS target, P99 validation) + multi-region Terraform |
| 12 | SOC 2 gap analysis, docs, onboarding flow, design partner pilot |

**Cost Estimate (MVP, ~1M decisions/day)**

| Service | Monthly Cost |
|---|---|
| ECS Fargate (Go API, 2 regions, 2 tasks each) | ~$120 |
| RDS PostgreSQL (db.t3.medium, 2 regions) | ~$180 |
| ElastiCache Redis (cache.t3.micro, 2 regions) | ~$60 |
| ALB | ~$30 |
| S3 + Glacier (audit logs) | ~$20 |
| Datadog (Basic APM) | ~$300 |
| Auth0/Clerk | ~$100 |
| **Total** | **~$810/month** |

At $5K/customer/month, this is comfortably profitable from customer 1.

---

## Next Steps

Before diving into schema design and API spec, answer these:

1. **What's your team's current language split?** (Go / Python / TypeScript — this validates or adjusts the stack choice)
2. **Are you starting in shadow mode** (no blocking) or enforcement mode from pilot day 1? (Affects how hard the P99 SLA bites in week 1)
3. **Which design partner vertical are you targeting first** — hiring, lending, or healthcare? (Shapes which fairness metrics to implement first and which regulatory framework to spec against)
4. **Managed Postgres (RDS) or self-managed?** RDS is the right call for a 3-person team — worth confirming this is acceptable given the cost

Once confirmed, I can produce the full database schema, API contract (OpenAPI spec), Go project structure, and Terraform module layout.