import { z } from "zod";

export const Verdict = {
  ALLOW: "ALLOW",
  BLOCK: "BLOCK",
  REVIEW: "REVIEW",
} as const;
export type Verdict = (typeof Verdict)[keyof typeof Verdict];

export const GroupStatsSchema = z.object({
  n: z.number().int().nonnegative().default(0),
  selection_rate: z.number().default(0),
  tpr: z.number().default(0),
  fpr: z.number().default(0),
});
export type GroupStats = z.infer<typeof GroupStatsSchema>;

export const EvaluateRequestSchema = z.object({
  pipeline_id: z.string().min(1),
  decision: z.string().min(1),
  attributes: z.record(z.unknown()),
  model_output: z.record(z.unknown()).optional(),
  cohort_stats: z.record(z.record(GroupStatsSchema)).optional(),
  context: z.record(z.unknown()).optional(),
});
export type EvaluateRequest = z.infer<typeof EvaluateRequestSchema>;

export const MetricResultSchema = z.object({
  rule_id: z.string(),
  metric: z.string(),
  threshold: z.number(),
  actual: z.number(),
  passed: z.boolean(),
  reason: z.string().optional(),
  insufficient: z.boolean().optional().default(false),
});
export type MetricResult = z.infer<typeof MetricResultSchema>;

export const EvaluateResponseSchema = z.object({
  verdict: z.enum(["ALLOW", "BLOCK", "REVIEW"]),
  failed_rule_id: z.string().optional(),
  reason: z.string().optional(),
  metric_results: z.array(MetricResultSchema).optional().default([]),
});
export type EvaluateResponse = z.infer<typeof EvaluateResponseSchema>;
