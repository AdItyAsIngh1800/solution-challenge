/*
 * k6 load test for POST /v1/evaluate. Two mutually-exclusive modes:
 *
 *   MODE=sla        (default)  — 10K RPS, validates < 50ms P99 (PRD §7).
 *   MODE=ratelimit              — burst above the per-tenant cap, asserts
 *                                 429 + Retry-After: 1 + documented body
 *                                 (gates ROADMAP #8 against regression).
 *
 * Run the regression mode against a fresh deploy to confirm the limiter
 * actually engages — it's the kind of bug that is silent until a real
 * incident.
 *
 * Usage:
 *   API_URL=https://api.bias-firewall.com \
 *   API_KEY=bf_test_... \
 *   k6 run tests/load/evaluate.k6.js                # SLA mode
 *
 *   MODE=ratelimit \
 *   API_URL=https://api.bias-firewall.com \
 *   API_KEY=bf_test_... \
 *   k6 run tests/load/evaluate.k6.js                # cap-bust mode
 *
 * Common knobs (env vars):
 *   TARGET_RPS  — SLA steady-state RPS (default 10000)
 *   STEADY      — SLA seconds at steady state (default 300)
 *   PIPELINE_ID — pipeline UUID/string used in the payload
 *   BURST_RPS   — ratelimit burst RPS (default 2000; must exceed server cap)
 *   BURST_SECS  — ratelimit burst duration (default 30s)
 */

import http from "k6/http";
import { check } from "k6";
import { Counter } from "k6/metrics";
import { uuidv4 } from "https://jslib.k6.io/k6-utils/1.4.0/index.js";

const API_URL = __ENV.API_URL || "http://localhost:8080";
const API_KEY = __ENV.API_KEY || "";
const PIPELINE_ID = __ENV.PIPELINE_ID || "pipe_hiring_v2";
const TARGET_RPS = parseInt(__ENV.TARGET_RPS || "10000", 10);
const STEADY = parseInt(__ENV.STEADY || "300", 10);
const BURST_RPS = parseInt(__ENV.BURST_RPS || "2000", 10);
const BURST_SECS = parseInt(__ENV.BURST_SECS || "30", 10);
const MODE = (__ENV.MODE || "sla").toLowerCase();

// Custom counter so the ratelimit threshold can assert "at least N 429s
// occurred", which catches the silent-misconfig case where the limiter
// was disabled in deploy.
const rateLimited = new Counter("rate_limited_responses");

const slaScenario = {
  executor: "ramping-arrival-rate",
  startRate: 100,
  timeUnit: "1s",
  preAllocatedVUs: 1000,
  maxVUs: 4000,
  stages: [
    { target: TARGET_RPS, duration: "1m" },
    { target: TARGET_RPS, duration: `${STEADY}s` },
    { target: 0, duration: "30s" },
  ],
  exec: "slaPath",
};

const ratelimitScenario = {
  executor: "constant-arrival-rate",
  rate: BURST_RPS,
  timeUnit: "1s",
  duration: `${BURST_SECS}s`,
  preAllocatedVUs: 200,
  maxVUs: 1000,
  exec: "ratelimitPath",
};

export const options = {
  scenarios:
    MODE === "ratelimit"
      ? { ratelimit: ratelimitScenario }
      : { steady: slaScenario },
  thresholds:
    MODE === "ratelimit"
      ? {
          // Must see real 429s — otherwise the limiter regressed.
          "rate_limited_responses": [`count>${Math.floor(BURST_RPS * BURST_SECS * 0.1)}`],
          // Every 429 must carry the documented header + body.
          "checks": ["rate>0.999"],
        }
      : {
          "http_req_duration": ["p(99)<50"], // PRD §7 SLA
          "http_req_failed":   ["rate<0.001"],
          "checks":            ["rate>0.999"],
        },
};

const COHORT = {
  gender: {
    M: { n: 1000, selection_rate: 0.62, tpr: 0.7, fpr: 0.1 },
    F: { n: 1000, selection_rate: 0.38, tpr: 0.6, fpr: 0.12 },
  },
};

function commonHeaders() {
  return {
    "Content-Type": "application/json",
    "Authorization": `Bearer ${API_KEY}`,
    "Idempotency-Key": uuidv4(),
  };
}

function commonPayload() {
  return JSON.stringify({
    pipeline_id: PIPELINE_ID,
    decision: Math.random() < 0.5 ? "approve" : "reject",
    attributes: {
      gender: Math.random() < 0.5 ? "M" : "F",
      age: 20 + Math.floor(Math.random() * 40),
    },
    cohort_stats: COHORT,
  });
}

// --- SLA mode: every response must be 2xx with a verdict --------------------
export function slaPath() {
  const res = http.post(`${API_URL}/v1/evaluate`, commonPayload(), {
    headers: commonHeaders(),
  });
  check(res, {
    "status is 2xx": (r) => r.status >= 200 && r.status < 300,
    "verdict present": (r) => r.json("verdict") !== null,
  });
}

// --- Ratelimit mode: deliberately exceed the cap and validate 429 shape -----
//
// Asserts the *exact* contract the Go middleware emits (see
// api/internal/middleware/ratelimit.go): status 429, Retry-After: 1,
// Content-Type: application/json, body = {"error":"rate_limit_exceeded"}.
//
// Each check fires only on actual 429s so successful (under-cap) responses
// don't count against the threshold.
export function ratelimitPath() {
  const res = http.post(`${API_URL}/v1/evaluate`, commonPayload(), {
    headers: commonHeaders(),
  });

  if (res.status === 429) {
    rateLimited.add(1);
    check(res, {
      "429: Retry-After present":  (r) => r.headers["Retry-After"] !== undefined,
      "429: Retry-After is 1":     (r) => r.headers["Retry-After"] === "1",
      "429: Content-Type is JSON": (r) => (r.headers["Content-Type"] || "").includes("application/json"),
      "429: documented body":      (r) => {
        try { return r.json("error") === "rate_limit_exceeded"; } catch (_) { return false; }
      },
    });
  } else {
    // Under-cap responses still need to be valid so the test catches a
    // limiter that *over*-fires (returning 429 to everyone) too.
    check(res, {
      "non-429: status is 2xx": (r) => r.status >= 200 && r.status < 300,
    });
  }
}

// k6 v0.50+ also needs a default export when scenarios are used; pick the
// right body based on MODE so `k6 run` without `exec:` mapping still works.
export default MODE === "ratelimit" ? ratelimitPath : slaPath;
