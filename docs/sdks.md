# SDK integration guide

Both SDKs ship the same defaults — 250 ms timeout, two retries with full
jitter, in-process circuit breaker, and a `BLOCK` fallback when the
firewall is unreachable (configurable). Most teams change zero defaults.

## Python

```bash
pip install bias-firewall
```

```python
from bias_firewall import BiasFirewall, Verdict

fw = BiasFirewall(api_key="bf_test_…")  # or AsyncBiasFirewall

result = fw.evaluate(
    pipeline_id="hiring_v2",
    decision="reject",
    attributes={"gender": "F", "age": 34},
    cohort_stats={
        "gender": {
            "M": {"n": 1000, "selection_rate": 0.62},
            "F": {"n": 1000, "selection_rate": 0.55},
        }
    },
)
if result.verdict == Verdict.BLOCK:
    raise FirewallBlocked(result.failed_rule_id, result.reason)
```

`AsyncBiasFirewall` is API-compatible and exposes `await fw.evaluate(...)`.

## Node.js

```bash
npm install @bias-firewall/sdk
```

```ts
import { BiasFirewall } from "@bias-firewall/sdk";

const fw = new BiasFirewall({ apiKey: process.env.BF_API_KEY! });

const result = await fw.evaluate({
  pipelineId: "hiring_v2",
  decision: "reject",
  attributes: { gender: "F", age: 34 },
});

if (result.verdict === "BLOCK") {
  throw new FirewallBlocked(result.failed_rule_id, result.reason);
}
```

## When the firewall is unreachable

Both SDKs default to `BLOCK` when the request times out or the local
circuit breaker is open. This is the **safety default** — flip to `null`
(throw) only if your application has an explicit "fail open" requirement
documented and reviewed by your CCO:

```python
fw = BiasFirewall(api_key="…", fallback_verdict=None)  # raises on outage
```

```ts
new BiasFirewall({ apiKey: "…", fallbackVerdict: null });
```

## Production checklist

- [ ] API key is loaded from your secrets manager (not source-controlled)
- [ ] `pipeline_id` matches a pipeline configured in the dashboard
- [ ] Active rules cover the protected attributes you submit
- [ ] Webhook receiver verifies `X-BiasFirewall-Signature`
- [ ] `cohort_stats` aggregates are refreshed on a schedule that matches
      your model-monitoring cadence
