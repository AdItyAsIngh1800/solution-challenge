/* ---------------------------------------------------------------------- *
 * In-memory store backing the tRPC procedures. The shape mirrors the
 * Postgres tables defined in api/schema/schema.sql so the screens and
 * mutations are exercising the same contract they'll see in production.
 *
 * Phase 7+ will replace this module with calls into the Go API (or
 * Supabase via @supabase/supabase-js) — every screen consumes the data
 * through the tRPC router, so the swap is local to this file.
 * ---------------------------------------------------------------------- */

import { randomUUID } from "node:crypto";

export type Verdict = "ALLOW" | "BLOCK" | "REVIEW";
export type Metric = "disparate_impact" | "demographic_parity" | "equalized_odds";
export type RuleAction = "BLOCK" | "REVIEW";

export type Pipeline = { id: string; name: string; createdAt: string };

export type Rule = {
  id: string;
  pipelineId: string;
  name: string;
  metric: Metric;
  protectedAttribute: string;
  privilegedClass: string;
  unprivilegedClass: string;
  threshold: number;
  action: RuleAction;
  active: boolean;
};

export type MetricResult = {
  ruleId: string;
  metric: Metric;
  threshold: number;
  actual: number;
  passed: boolean;
  reason?: string;
};

export type Decision = {
  id: string;
  pipelineId: string;
  verdict: Verdict;
  decision: string;
  failedRuleId?: string;
  reason?: string;
  attributes: Record<string, unknown>;
  modelOutput: Record<string, unknown>;
  metricResults: MetricResult[];
  createdAt: string;
};

export type ReviewItem = {
  id: string;
  decisionId: string;
  pipelineId: string;
  status: "PENDING" | "RESOLVED";
  resolution?: "APPROVED" | "REJECTED" | "ESCALATED";
  note?: string;
  reviewer?: string;
  createdAt: string;
  resolvedAt?: string;
};

const now = () => new Date().toISOString();

/* Seeded data so the screens demo correctly out of the box. */

const pipelines: Pipeline[] = [
  { id: "pipe_hiring_v2", name: "Hiring Pipeline v2.1", createdAt: now() },
  { id: "pipe_lending_main", name: "Lending Underwriting", createdAt: now() },
];

const rules: Rule[] = [
  {
    id: "rule_di_gender",
    pipelineId: "pipe_hiring_v2",
    name: "Disparate Impact — Gender",
    metric: "disparate_impact",
    protectedAttribute: "gender",
    privilegedClass: "M",
    unprivilegedClass: "F",
    threshold: 0.8,
    action: "BLOCK",
    active: true,
  },
  {
    id: "rule_dp_race",
    pipelineId: "pipe_hiring_v2",
    name: "Demographic Parity — Race",
    metric: "demographic_parity",
    protectedAttribute: "race",
    privilegedClass: "white",
    unprivilegedClass: "non_white",
    threshold: 0.05,
    action: "REVIEW",
    active: true,
  },
  {
    id: "rule_eo_age",
    pipelineId: "pipe_hiring_v2",
    name: "Equalized Odds — Age band",
    metric: "equalized_odds",
    protectedAttribute: "age_band",
    privilegedClass: "25_45",
    unprivilegedClass: "over_45",
    threshold: 0.1,
    action: "REVIEW",
    active: false,
  },
];

const decisions: Decision[] = seedDecisions();
const reviewQueue: ReviewItem[] = seedReviewQueue();

const apiKeys = new Map<string, string>();

function seedDecisions(): Decision[] {
  const out: Decision[] = [];
  const verdicts: Verdict[] = ["ALLOW", "ALLOW", "ALLOW", "REVIEW", "BLOCK", "ALLOW", "REVIEW"];
  for (let i = 0; i < 32; i++) {
    const v = verdicts[i % verdicts.length]!;
    const failed = v === "ALLOW" ? undefined : i % 2 === 0 ? "rule_di_gender" : "rule_dp_race";
    out.push({
      id: `dec_${i + 1000}`,
      pipelineId: "pipe_hiring_v2",
      verdict: v,
      decision: i % 2 === 0 ? "approve" : "reject",
      failedRuleId: failed,
      reason:
        v === "BLOCK"
          ? "disparate impact ratio 0.61 < threshold 0.800"
          : v === "REVIEW"
            ? "demographic parity difference 0.083 > threshold 0.050"
            : undefined,
      attributes: { gender: i % 3 === 0 ? "F" : "M", age: 20 + (i % 40), zip: "10001" },
      modelOutput: { score: 0.42 + (i % 10) / 100, recommendation: i % 2 === 0 ? "hire" : "skip" },
      metricResults: failed
        ? [
            {
              ruleId: failed,
              metric: failed === "rule_di_gender" ? "disparate_impact" : "demographic_parity",
              threshold: failed === "rule_di_gender" ? 0.8 : 0.05,
              actual: failed === "rule_di_gender" ? 0.61 : 0.083,
              passed: false,
              reason:
                failed === "rule_di_gender"
                  ? "ratio 0.61 < 0.80"
                  : "difference 0.083 > 0.05",
            },
          ]
        : [],
      createdAt: new Date(Date.now() - i * 60_000).toISOString(),
    });
  }
  return out;
}

function seedReviewQueue(): ReviewItem[] {
  return decisions
    .filter((d) => d.verdict !== "ALLOW")
    .slice(0, 8)
    .map((d, i) => ({
      id: `rev_${i + 1}`,
      decisionId: d.id,
      pipelineId: d.pipelineId,
      status: "PENDING",
      createdAt: d.createdAt,
    }));
}

/* ---------------- Onboarding ---------------- */

export function getOnboardingState(userId: string) {
  let key = apiKeys.get(userId);
  if (!key) {
    key = "bf_test_" + randomUUID().replace(/-/g, "");
    apiKeys.set(userId, key);
  }
  return {
    apiKey: key,
    apiUrl: process.env.NEXT_PUBLIC_BIAS_FIREWALL_API_URL ?? "https://api.bias-firewall.com",
    hasReceivedTraffic: decisions.length > 0,
    pipelineCount: pipelines.length,
    ruleCount: rules.length,
  };
}

export function rotateApiKey(userId: string) {
  const key = "bf_test_" + randomUUID().replace(/-/g, "");
  apiKeys.set(userId, key);
  return { apiKey: key };
}

/* ---------------- Pipelines ---------------- */

export function listPipelines(_userId: string) {
  return pipelines.slice();
}

export function createPipeline(_userId: string, name: string): Pipeline {
  const p: Pipeline = { id: `pipe_${randomUUID().slice(0, 8)}`, name, createdAt: now() };
  pipelines.push(p);
  return p;
}

/* ---------------- Rules ---------------- */

export function listRules(pipelineId: string) {
  return rules.filter((r) => r.pipelineId === pipelineId);
}

export function createRule(input: Omit<Rule, "id">): Rule {
  const r: Rule = { ...input, id: `rule_${randomUUID().slice(0, 8)}` };
  rules.push(r);
  return r;
}

export function updateRule(input: Rule): Rule {
  const idx = rules.findIndex((r) => r.id === input.id);
  if (idx >= 0) rules[idx] = input;
  return input;
}

export function toggleRule(id: string, active: boolean) {
  const r = rules.find((r) => r.id === id);
  if (r) r.active = active;
  return r;
}

export function deleteRule(id: string) {
  const idx = rules.findIndex((r) => r.id === id);
  if (idx >= 0) rules.splice(idx, 1);
  return { id };
}

/* ---------------- Decisions ---------------- */

export function countDecisions(pipelineId?: string) {
  const subset = pipelineId ? decisions.filter((d) => d.pipelineId === pipelineId) : decisions;
  const last24h = subset.filter((d) => Date.parse(d.createdAt) > Date.now() - 86_400_000);
  return {
    total: subset.length,
    last24h: last24h.length,
    blocked24h: last24h.filter((d) => d.verdict === "BLOCK").length,
    review24h: last24h.filter((d) => d.verdict === "REVIEW").length,
  };
}

export function listDecisionsFeed(input: {
  pipelineId?: string;
  verdict?: Verdict;
  limit: number;
}) {
  let out = decisions.slice();
  if (input.pipelineId) out = out.filter((d) => d.pipelineId === input.pipelineId);
  if (input.verdict) out = out.filter((d) => d.verdict === input.verdict);
  return out
    .sort((a, b) => Date.parse(b.createdAt) - Date.parse(a.createdAt))
    .slice(0, input.limit);
}

export function getDecision(id: string) {
  return decisions.find((d) => d.id === id);
}

/* ---------------- Review queue ---------------- */

export function listReviewQueue(limit: number) {
  return reviewQueue
    .filter((r) => r.status === "PENDING")
    .sort((a, b) => Date.parse(a.createdAt) - Date.parse(b.createdAt))
    .slice(0, limit)
    .map((r) => ({
      ...r,
      decision: decisions.find((d) => d.id === r.decisionId)!,
    }));
}

function resolveReview(
  reviewId: string,
  resolution: ReviewItem["resolution"],
  note: string,
  reviewer: string,
) {
  const r = reviewQueue.find((r) => r.id === reviewId);
  if (!r) throw new Error(`review ${reviewId} not found`);
  r.status = "RESOLVED";
  r.resolution = resolution;
  r.note = note;
  r.reviewer = reviewer;
  r.resolvedAt = now();
  return r;
}

export const approveReview = (i: { reviewId: string; note: string; reviewer: string }) =>
  resolveReview(i.reviewId, "APPROVED", i.note, i.reviewer);
export const rejectReview = (i: { reviewId: string; note: string; reviewer: string }) =>
  resolveReview(i.reviewId, "REJECTED", i.note, i.reviewer);
export const escalateReview = (i: { reviewId: string; note: string; reviewer: string }) =>
  resolveReview(i.reviewId, "ESCALATED", i.note, i.reviewer);

/* ---------------- Audit log ---------------- */

export type AuditFilter = {
  pipelineId?: string;
  verdict?: Verdict;
  q?: string;
};

export function applyAuditFilter(filter: AuditFilter): Decision[] {
  let out = decisions.slice();
  if (filter.pipelineId) out = out.filter((d) => d.pipelineId === filter.pipelineId);
  if (filter.verdict) out = out.filter((d) => d.verdict === filter.verdict);
  if (filter.q) {
    const q = filter.q.toLowerCase();
    out = out.filter(
      (d) =>
        d.id.toLowerCase().includes(q) ||
        d.decision.toLowerCase().includes(q) ||
        JSON.stringify(d.attributes).toLowerCase().includes(q),
    );
  }
  return out.sort((a, b) => Date.parse(b.createdAt) - Date.parse(a.createdAt));
}

export function listAuditLog(input: AuditFilter & { page: number; pageSize: number }) {
  const all = applyAuditFilter(input);
  const start = (input.page - 1) * input.pageSize;
  return {
    rows: all.slice(start, start + input.pageSize),
    total: all.length,
    page: input.page,
    pageSize: input.pageSize,
  };
}
