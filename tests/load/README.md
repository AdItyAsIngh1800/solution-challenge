# Load tests

`evaluate.k6.js` exercises `POST /v1/evaluate`. Two mutually-exclusive
modes, selected via the `MODE` env var.

## `MODE=sla` (default) — latency SLA

Steady-state at **10,000 RPS** for 5 min; asserts `http_req_duration p(99) < 50ms`
and `http_req_failed < 0.1%` (PRD §7).

```bash
brew install k6   # macOS

API_URL=https://api.bias-firewall.com \
API_KEY=bf_test_... \
k6 run tests/load/evaluate.k6.js
```

Knobs:

| Env | Default | Notes |
|---|---|---|
| `TARGET_RPS` | `10000` | Steady-state requests / second |
| `STEADY`     | `300`   | Seconds to hold steady state |
| `PIPELINE_ID`| `pipe_hiring_v2` | Must match a configured pipeline |

CI invokes this nightly against the staging cluster.

## `MODE=ratelimit` — limiter regression test

Bursts above the per-tenant cap (default 2000 req/s for 30s) and asserts
the exact 429 contract the Go middleware emits:

- status `429`
- `Retry-After: 1`
- `Content-Type: application/json`
- body `{"error":"rate_limit_exceeded"}`

A custom counter `rate_limited_responses` enforces that *at least* 10% of
requests get rate-limited, catching the silent-misconfig case where a
deploy ships with the limiter disabled.

```bash
MODE=ratelimit \
API_URL=https://api.bias-firewall.com \
API_KEY=bf_test_... \
k6 run tests/load/evaluate.k6.js
```

Knobs:

| Env | Default | Notes |
|---|---|---|
| `BURST_RPS`   | `2000` | Must exceed the server's per-tenant cap |
| `BURST_SECS`  | `30`   | Burst duration |
| `PIPELINE_ID` | `pipe_hiring_v2` | Same as above |

Run this against every deploy that touches `internal/middleware/ratelimit.go`,
`AuthMiddleware`, or the protected-route mounting in `main.go`.
