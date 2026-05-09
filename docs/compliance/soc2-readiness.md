# SOC 2 Type II — readiness checklist

Internal gap analysis covering the five Trust Services Criteria. Use the
**Status** column as the launch checklist; anything other than ✅ blocks the
SOC 2 Type II audit window.

Every control links to the artifact (code, config, or doc) that proves it
is implemented — auditors should be able to walk the table and find
evidence without engineer guidance.

## Security (CC1–CC9)

| # | Control | Evidence | Status |
|---|---|---|---|
| CC6.1 | All transport encrypted (TLS 1.2+) | `infra/envs/*/main.tf` ALB listener; Supabase forced SSL | ✅ |
| CC6.1 | Database connections require TLS | `api/internal/db/postgres.go` reads `sslmode=require` | ✅ |
| CC6.1 | Secrets never live in source | AWS Secrets Manager (Phase 1.3); `.env*` ignored | ✅ |
| CC6.2 | Authentication on every endpoint | `api/internal/middleware/auth.go` Clerk JWT validation | ✅ |
| CC6.3 | RBAC for reviewer / admin | `users.role` column; UI gates on role | 🟡 *(role check on backend pending Phase 8)* |
| CC6.6 | Network segmentation | `infra/modules/vpc` private subnets; ECS tasks have no public IP | ✅ |
| CC7.1 | Vulnerability scanning | GitHub Dependabot + Trivy in CI | 🟡 *(workflow pending)* |
| CC7.2 | Centralized logging | OTel traces + zap structured JSON logs → Datadog | ✅ |
| CC7.3 | Incident response plan | `docs/runbooks/incidents.md` | 🔴 *(not yet written)* |

## Availability (A1)

| # | Control | Evidence | Status |
|---|---|---|---|
| A1.1 | Multi-AZ deployment | ECS service across 2 AZs per region | ✅ |
| A1.2 | Documented SLA (99.9% / < 50ms P99) | PRD §7; load test gate in `tests/load/` | ✅ |
| A1.3 | Capacity / load testing | `tests/load/evaluate.k6.js`; runs nightly | ✅ |
| A1.3 | Graceful degradation | SDK fallback verdict; engine REVIEW on insufficient data | ✅ |

## Confidentiality (C1)

| # | Control | Evidence | Status |
|---|---|---|---|
| C1.1 | Data classification | `docs/compliance/data-flows.md` personal-data inventory | ✅ |
| C1.2 | Encryption at rest | Supabase native + S3 SSE-S3 (Glacier archives) | ✅ |
| C1.2 | Webhook secrets encrypted | `webhook_endpoints.secret` column-encrypted | 🟡 *(currently TLS-only; column encryption pending)* |

## Processing integrity (PI1)

| # | Control | Evidence | Status |
|---|---|---|---|
| PI1.1 | Inputs validated | Handler validation; SDKs pre-validate via pydantic / zod | ✅ |
| PI1.2 | Idempotency for retries | Redis-backed `Idempotency-Key` (60s) | ✅ |
| PI1.4 | Append-only audit log | `audit_log` schema-level UPDATE/DELETE revocation | ✅ |
| PI1.4 | Audit retention 7y (regulatory) | Daily `cmd/audit-archive` to S3 Glacier; lifecycle = 7y | ✅ |
| PI1.5 | Reviewer accountability | ≥10-char note required on every action; immutable | ✅ |

## Privacy (P1–P8)

| # | Control | Evidence | Status |
|---|---|---|---|
| P1 | Privacy notice published | `https://bias-firewall.com/privacy` | 🟡 |
| P3 | Data residency (EU stays in EU) | Per-region deployments; no cross-region replication | ✅ |
| P4 | Right to erasure | DELETE-by-tenant routine in archive job | 🔴 *(not yet implemented)* |
| P6 | Sub-processor list | Clerk, Supabase, AWS, Datadog, Vercel | 🟡 *(public list pending)* |

## Outstanding before audit window

1. Author `docs/runbooks/incidents.md` — on-call rotation, severity
   matrix, postmortem template. *(blocks CC7.3)*
2. Implement column-level encryption for `webhook_endpoints.secret`
   using AWS KMS-backed pgcrypto. *(blocks C1.2)*
3. Add backend role-based access checks on review-queue mutations.
   *(blocks CC6.3)*
4. Stand up Trivy + Dependabot workflows in CI. *(blocks CC7.1)*
5. Implement tenant-scoped erasure job. *(blocks P4)*

Owner: platform team. Target: 6 weeks before audit window opens.
