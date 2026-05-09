# Load tests

`evaluate.k6.js` exercises `POST /v1/evaluate` against the steady-state PRD
target of **10,000 RPS** with a **< 50ms P99 latency SLA**.

```bash
brew install k6   # macOS

API_URL=https://api.bias-firewall.com \
API_KEY=bf_test_... \
k6 run tests/load/evaluate.k6.js
```

Useful overrides:

| Env | Default | Notes |
|---|---|---|
| `TARGET_RPS` | `10000` | Steady-state requests / second |
| `STEADY` | `300` | Seconds to hold steady state |
| `PIPELINE_ID` | `pipe_hiring_v2` | Must match a configured pipeline |

The test fails CI if `http_req_duration p(99) > 50ms` or the failure rate
exceeds 0.1%. CI invokes it nightly against the staging cluster.
