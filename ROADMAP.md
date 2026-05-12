# Roadmap — Post-MVP remediation

Atomic tasks derived from the Phase 8 backend smoke test (2026-05-12).
Each task is single-concept and, where possible, single-file. Dependency
arrows are minimal so multiple people can pick up work in parallel.

Owner column is left blank — fill in as work is claimed.

---

## 🔴 Hotfix sprint (ship before next deploy)

Failing or false controls; documented behaviour that doesn't match code.

| # | Task | Blocked by | Owner | Status |
|---|---|---|---|---|
| 1 | Swap `/health` and `/ready` handler bindings (`api/cmd/server/main.go`); rename `HealthHandler` methods to `Liveness` / `Readiness`. | — | | ✅ `66e1f9f` |
| 2 | Update `docs/api.md` with a k8s probe YAML example so the wiring is unambiguous. | #1 | | ✅ `49aa792` |
| 3 | Append `REVOKE UPDATE, DELETE, TRUNCATE ON audit_log FROM PUBLIC` plus `bias_app` (INSERT/SELECT) and `bias_archive` (DELETE) role grants to `api/schema/schema.sql`. | — | | ✅ `88b79a4` |
| 4 | Belt-and-braces `BEFORE UPDATE` / `BEFORE DELETE` triggers on `audit_log` that raise unless `current_user='bias_archive'`. | #3 | | ✅ `fe5c248` |
| 5 | Go integration test: connect as `bias_app`, INSERT a row, assert UPDATE/DELETE raise. Gates SOC 2 PI1.4 in CI. | #3, #4 | | ✅ `a99acac` |
| 6 | Rename `CLERK_SECRET` → `CLERK_SECRET_KEY` in `config.go` with a `requireEither(...)` shim that logs a deprecation warning on the legacy name. | — | | ✅ `cef2ebc` |
| 7 | Update `tests/e2e/docker-compose.yml`, `dashboard/.env.example`, Terraform Secrets Manager templates to the new name. | #6 | | ✅ `fcb8a0d` |


## 🟠 Security & perf hardening

| # | Task | Blocked by | Owner | Status |
|---|---|---|---|---|
| 8 | Add `httprate.Limit(1000, time.Second, …)` keyed on Clerk subject inside the protected route group; emit `429` with `Retry-After: 1`. | — | | ✅ `66c97dc` |
| 9 | Python + Node SDKs honour the `Retry-After` header on `429` and back off accordingly. Tests cover the header parse. | #8 | | ✅ `bbd2ddb` |
| 10 | k6 sub-scenario in `tests/load/evaluate.k6.js` that intentionally exceeds the cap and asserts `429` + `Retry-After`. | #8 | | ✅ `e310f13` |
| 11 | Wrap `r.Body` with `http.MaxBytesReader(w, r.Body, 64<<10)` at the top of `EvaluateHandler`; map `http.MaxBytesError` → `413`. | — | | ✅ `2407838` |
| 12 | Create `api/Dockerfile` — multi-stage `golang:1.24-alpine` builder + `gcr.io/distroless/static-debian12:nonroot` runtime. `CGO_ENABLED=0`, `-trimpath`, `-ldflags="-s -w"`. | — | | ✅ `1557538` |
| 13 | Add `api/.dockerignore` excluding `.git`, `.agents`, `tests/`, `*.md` from the build context. | #12 | | ✅ `44d0749` |

## 🟡 Reliability & integrity

| # | Task | Blocked by | Owner | Status |
|---|---|---|---|---|
| 14 | Move `chimiddleware.Timeout(55*time.Millisecond)` out of the global chain into the `r.Route("/v1")` subtree so `/health` and `/ready` aren't preempted under DB stress. | — | | ✅ `de097b6` |
| 15 | In `internal/async/persister.go` normalise zero-length and literal `"null"` MetricResults bytes to `[]`. | — | | ✅ `a213577` |
| 16 | Unit test: submit an `EvaluationEvent` with empty MetricResults; assert `audit_log.details = '[]'::jsonb`. | #15 | | ✅ `206a685` |
| 17 | Replace `Persister.dropped uint64` with an OTel counter `bias_firewall.persister.dropped_total` with a `verdict` attribute. | — | | ✅ `b76d8d9` |
| 18 | Add `persister_overflow (id, payload jsonb, attempted_at)` to `schema.sql`; `CreateOverflow` / `ClaimOverflowBatch` / `DeleteOverflow` queries in `query.sql`; run `sqlc generate`. | — | | ✅ `d874e2c` |
| 19 | When the persister channel is full, write the event to `persister_overflow` synchronously (5ms ctx timeout) before counting it as dropped. | #17, #18 | | ✅ `b924831` |
| 20 | New Go binary `cmd/persister-drain` that hourly claims `persister_overflow` rows and replays them through the normal persister pipeline. | #18 | | ✅ `44b651a` |

## 🟢 Cleanup

| # | Task | Blocked by | Owner | Status |
|---|---|---|---|---|
| 21 | Extract `internal/db/uuid.go` with shared `ParseUUID` / `UUIDString`; delete the private copies in `async/persister.go` and `worker/review.go`. | — | | ✅ `1adac9b` |
| 22 | Drop `prd.md` / `design.md` / `techstack.md` / `mvp_todo_list.md` from `.gitignore` (case-insensitive match on macOS hides the real PRD.md / DESIGN.md / etc.). Commit the source-of-truth markdown. | — | | ✅ `b9431d0` |
| 23 | Add `/api/bias-firewall-api` and `/api/audit-archive` to `.gitignore` so stray local builds don't get committed. | — | | ✅ `0f8ae20` |

---

## Suggested order of operations

| Day | Work |
|---|---|
| 1 | #1, #2, #6, #7 — config/route fixes; ship as hotfix |
| 1 | #21, #22, #23 — pure cleanup; batch in the same PR |
| 2 | #3 → #4 → #5 — `audit_log` immutability + regression test |
| 2 | #11, #15 → #16 — handler hardening + persister normalisation |
| 3 | #12 → #13 — Dockerfile; unblocks the e2e suite |
| 3 | #14 — middleware reordering |
| 4 | #8 → #9, #10 — rate limiter + SDK / load-test plumbing |
| 5 | #17, #18 → #19, #20 — drop-counter metric + overflow table + drain job |

## Parallelisable starting points

Tasks with no `Blocked by` — any team member can claim immediately.

**Available now:** none — every task in this roadmap has shipped.

**Completed:** ~~#1~~ through ~~#23~~ — 🔴 hotfix + 🟠 security + 🟡 reliability + 🟢 cleanup sprints all closed.

🎉 **Roadmap complete.** Phase 8 follow-ups are all merged; the system is back to a clean baseline. New regressions caught from here on belong in a fresh ROADMAP cycle.

---

*Source: `docs/compliance/data-flows.md`, smoke test results in the Phase 8 review.
Open new issues against this file rather than editing line-numbers downstream.*
