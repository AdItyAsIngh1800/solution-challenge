# Data flow reference

This document is the authoritative system-wide data-flow diagram for SOC 2
auditors and for engineers onboarding to the platform. It enumerates every
trust boundary the firewall crosses.

## 1. Decision-evaluation flow (synchronous, P99 < 50ms)

```
Customer ML Service
   │  HTTPS (TLS 1.2+, mTLS optional via ALB)
   ▼
SDK (Python or Node)  ──Authorization: Bearer <Clerk JWT>──▶  AWS ALB
                                                                │
                                                                ▼
                                                ECS Fargate task — Go API
                                                  ├── Clerk middleware
                                                  ├── Idempotency cache (Redis)
                                                  ├── Rules cache (in-process + Redis)
                                                  └── Engine.Evaluate (zero I/O)
                                                                │
                       ┌────────────────────────────────────────┘
                       ▼  HTTP 200 (verdict in body)
                  SDK returns to caller

(Async, off the request path)
                       ├──▶ Persister  ──▶  Postgres: decisions + audit_log + review_queue
                       ├──▶ Webhook deliverer (BLOCK only)  ──▶  Customer webhook (HMAC-SHA256 signed)
                       └──▶ SNS notifier (REVIEW)  ──▶  Email / Slack subscribers
```

Boundaries crossed:

| # | From → To | Protocol | Auth | Encryption |
|---|---|---|---|---|
| 1 | Customer → ALB | HTTPS | Clerk JWT | TLS 1.2+ |
| 2 | ALB → ECS task | TCP | VPC-internal | TLS to task |
| 3 | ECS task → Postgres (Supabase) | TCP/TLS | IAM-signed connection string | TLS 1.2+ |
| 4 | ECS task → ElastiCache Redis | TCP/TLS | AUTH token | TLS in transit |
| 5 | ECS task → Customer webhook | HTTPS | HMAC-SHA256 signature header | TLS 1.2+ |
| 6 | ECS task → SNS | HTTPS | IAM (instance role) | TLS 1.2+ |

## 2. Audit archive flow (daily, scheduled)

```
EventBridge schedule (cron) ──▶ ECS scheduled task: cmd/audit-archive
                                     │
                                     ├──▶ Postgres: SELECT … WHERE created_at < NOW() - 90d
                                     ├──▶ S3 bucket (Glacier storage class)
                                     └──▶ Postgres: DELETE the archived rows
```

The archive role is the only role granted DELETE on `audit_log`. Normal
application roles have UPDATE/DELETE revoked at the schema level so the
table is append-only by construction.

## 3. Dashboard control plane

```
Reviewer browser
   │  HTTPS
   ▼
Vercel / Next.js edge  ──Clerk session cookie──▶  Next.js Route Handlers + tRPC
                                                                │
                                                                ▼
                                                  Postgres (Supabase) read-only
                                                  Postgres write for review actions
```

Reviewer notes are persisted with the user's Clerk subject; once written
to `audit_log` they are immutable.

## Personal data inventory

| Element | Source | Location | Retention |
|---|---|---|---|
| Reviewer email | Clerk | Postgres `users.email` | Lifetime of account |
| Reviewer Clerk ID | Clerk | Postgres `audit_log.details` | Indefinite (audit) |
| Submitted attributes | Customer SDK | Postgres `decisions.metadata` | 90d hot, then S3 Glacier |
| Model output | Customer SDK | Postgres `decisions.metadata` | 90d hot, then S3 Glacier |
| Webhook secret | Customer config | Postgres `webhook_endpoints.secret` (encrypted) | Rotated on demand |
| API keys | Generated | AWS Secrets Manager | Rotated quarterly |

## Regions

| Region | Purpose | Tenant data residency |
|---|---|---|
| `us-east-1` | US tenants | All US data stays here |
| `eu-west-1` | EU tenants (GDPR) | All EU data stays here |

Tenants are pinned to a region at signup; cross-region replication is
disabled by design so a single region is the system of record per tenant.
