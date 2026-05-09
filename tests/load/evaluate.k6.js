/*
 * k6 load test for POST /v1/evaluate.
 *
 * Validates the < 50ms P99 SLA at 10K RPS (PRD §7 requirement). The default
 * profile ramps up over 1 minute, holds at 10K RPS for 5 minutes, then ramps
 * down. The test fails if either:
 *   - http_req_duration p(99) exceeds 50ms
 *   - http_req_failed rate exceeds 0.1%
 *
 * Usage:
 *   API_URL=https://api.bias-firewall.com \
 *   API_KEY=bf_test_... \
 *   k6 run tests/load/evaluate.k6.js
 *
 * Knobs (env vars):
 *   TARGET_RPS  — steady-state requests per second (default 10000)
 *   STEADY      — seconds to hold steady state (default 300)
 *   PIPELINE_ID — pipeline UUID/string used in the payload
 */

import http from "k6/http";
import { check } from "k6";
import { uuidv4 } from "https://jslib.k6.io/k6-utils/1.4.0/index.js";

const API_URL = __ENV.API_URL || "http://localhost:8080";
const API_KEY = __ENV.API_KEY || "";
const PIPELINE_ID = __ENV.PIPELINE_ID || "pipe_hiring_v2";
const TARGET_RPS = parseInt(__ENV.TARGET_RPS || "10000", 10);
const STEADY = parseInt(__ENV.STEADY || "300", 10);

export const options = {
  scenarios: {
    steady: {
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
    },
  },
  thresholds: {
    "http_req_duration": ["p(99)<50"], // 50ms P99 SLA from PRD §7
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

export default function () {
  const payload = JSON.stringify({
    pipeline_id: PIPELINE_ID,
    decision: Math.random() < 0.5 ? "approve" : "reject",
    attributes: { gender: Math.random() < 0.5 ? "M" : "F", age: 20 + Math.floor(Math.random() * 40) },
    cohort_stats: COHORT,
  });

  const res = http.post(`${API_URL}/v1/evaluate`, payload, {
    headers: {
      "Content-Type": "application/json",
      "Authorization": `Bearer ${API_KEY}`,
      "Idempotency-Key": uuidv4(),
    },
  });

  check(res, {
    "status is 2xx": (r) => r.status >= 200 && r.status < 300,
    "verdict present": (r) => r.json("verdict") !== null,
  });
}
