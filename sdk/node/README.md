# Bias Firewall — Node.js SDK

Pre-execution fairness checks for ML decisions. Wraps the Bias Firewall
Intercept API (`POST /v1/evaluate`).

## Install

```bash
npm install @bias-firewall/sdk
```

## Quickstart

```ts
import { BiasFirewall } from "@bias-firewall/sdk";

const fw = new BiasFirewall({ apiKey: process.env.BIAS_FIREWALL_KEY! });

const result = await fw.evaluate({
  pipelineId: "hiring_v2",
  decision: "reject",
  attributes: { gender: "F", age: 34 },
  cohortStats: {
    gender: {
      M: { n: 1000, selection_rate: 0.62, tpr: 0, fpr: 0 },
      F: { n: 1000, selection_rate: 0.38, tpr: 0, fpr: 0 },
    },
  },
});

if (result.verdict === "BLOCK") {
  // Don't ship the decision; route to review.
}
```

## Configuration

| Option | Default | Notes |
|---|---|---|
| `baseUrl` | `https://api.bias-firewall.com` | Override for staging |
| `timeoutMs` | `250` | Per-request timeout |
| `maxRetries` | `2` | Retries on 5xx and network errors |
| `failThreshold` | `5` | Consecutive failures before opening |
| `resetTimeoutMs` | `30000` | Time before half-open probe |
| `fallbackVerdict` | `"BLOCK"` | Pass `null` to throw instead |

## Fallback behavior

When the Intercept API is unreachable (network error, circuit open) the SDK
returns the configured `fallbackVerdict` (default `BLOCK` per the safety
default in the design doc). Pass `fallbackVerdict: null` to surface errors.
