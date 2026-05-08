# Bias Firewall — Python SDK

Pre-execution fairness checks for ML decisions. Wraps the Bias Firewall
Intercept API (`POST /v1/evaluate`).

## Install

```bash
pip install bias-firewall
```

## Quickstart (sync)

```python
from bias_firewall import BiasFirewall

with BiasFirewall(api_key="bf_...") as fw:
    result = fw.evaluate(
        pipeline_id="hiring_v2",
        decision="reject",
        attributes={"gender": "F", "age": 34},
        cohort_stats={
            "gender": {
                "M": {"n": 1000, "selection_rate": 0.62},
                "F": {"n": 1000, "selection_rate": 0.38},
            }
        },
    )
    if result.verdict == "BLOCK":
        ...
```

## Quickstart (async)

```python
from bias_firewall import AsyncBiasFirewall

async def main():
    async with AsyncBiasFirewall(api_key="bf_...") as fw:
        result = await fw.evaluate(
            pipeline_id="hiring_v2",
            decision="reject",
            attributes={"gender": "F"},
        )
        print(result.verdict)
```

## Configuration

| Option | Default | Notes |
|---|---|---|
| `base_url` | `https://api.bias-firewall.com` | Override for staging |
| `timeout` | `0.250` (250 ms) | Per-request timeout |
| `max_retries` | `2` | Retries on 5xx and network errors |
| `circuit_fail_threshold` | `5` | Consecutive failures before opening |
| `circuit_reset_timeout` | `30.0` | Seconds before half-open probe |
| `fallback_verdict` | `Verdict.BLOCK` | `None` to raise instead |

## Fallback behavior

When the Intercept API is unreachable (network error, circuit open) the SDK
returns the configured `fallback_verdict` (default `BLOCK` per the safety
default in the design doc). Pass `fallback_verdict=None` to raise instead.
