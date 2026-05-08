import { TRPCError } from "@trpc/server";
import { z } from "zod";

import { protectedProcedure, publicProcedure, router } from "./init";
import {
  applyAuditFilter,
  approveReview,
  countDecisions,
  createPipeline,
  createRule,
  deleteRule,
  escalateReview,
  getDecision,
  getOnboardingState,
  listAuditLog,
  listDecisionsFeed,
  listPipelines,
  listReviewQueue,
  listRules,
  rejectReview,
  rotateApiKey,
  toggleRule,
  updateRule,
} from "./store";

/* ---------------------------------------------------------------------- *
 * Phase 6 ships the full procedure surface used by the dashboard screens.
 * The implementations live in ./store and currently keep state in-memory
 * with realistic seed data; Phase 7+ will swap the store for calls into
 * the Go API / Supabase.
 * ---------------------------------------------------------------------- */

const verdictEnum = z.enum(["ALLOW", "BLOCK", "REVIEW"]);
const metricEnum = z.enum(["disparate_impact", "demographic_parity", "equalized_odds"]);
const ruleActionEnum = z.enum(["BLOCK", "REVIEW"]);

const ruleInput = z.object({
  pipelineId: z.string(),
  name: z.string().min(1).max(80),
  metric: metricEnum,
  protectedAttribute: z.string().min(1).max(40),
  privilegedClass: z.string().min(1).max(40),
  unprivilegedClass: z.string().min(1).max(40),
  threshold: z.number().finite(),
  action: ruleActionEnum,
  active: z.boolean().default(true),
});

const reviewActionInput = z.object({
  reviewId: z.string(),
  note: z.string().min(10, "Note must be at least 10 characters"),
});

export const appRouter = router({
  health: publicProcedure.query(() => ({ ok: true })),

  whoami: protectedProcedure.query(({ ctx }) => ({ userId: ctx.userId })),

  /* Onboarding ------------------------------------------------------- */
  onboarding: router({
    state: protectedProcedure.query(({ ctx }) => getOnboardingState(ctx.userId)),
    rotateKey: protectedProcedure.mutation(({ ctx }) => rotateApiKey(ctx.userId)),
  }),

  /* Pipelines -------------------------------------------------------- */
  pipelines: router({
    list: protectedProcedure.query(({ ctx }) => listPipelines(ctx.userId)),
    create: protectedProcedure
      .input(z.object({ name: z.string().min(1).max(80) }))
      .mutation(({ ctx, input }) => createPipeline(ctx.userId, input.name)),
  }),

  /* Rules ------------------------------------------------------------ */
  rules: router({
    list: protectedProcedure
      .input(z.object({ pipelineId: z.string() }))
      .query(({ input }) => listRules(input.pipelineId)),
    create: protectedProcedure.input(ruleInput).mutation(({ input }) => createRule(input)),
    update: protectedProcedure
      .input(ruleInput.extend({ id: z.string() }))
      .mutation(({ input }) => updateRule(input)),
    toggle: protectedProcedure
      .input(z.object({ id: z.string(), active: z.boolean() }))
      .mutation(({ input }) => toggleRule(input.id, input.active)),
    delete: protectedProcedure
      .input(z.object({ id: z.string() }))
      .mutation(({ input }) => deleteRule(input.id)),
  }),

  /* Decisions feed --------------------------------------------------- */
  decisions: router({
    count: protectedProcedure
      .input(z.object({ pipelineId: z.string().optional() }).optional())
      .query(({ input }) => countDecisions(input?.pipelineId)),
    feed: protectedProcedure
      .input(
        z.object({
          pipelineId: z.string().optional(),
          verdict: verdictEnum.optional(),
          limit: z.number().int().min(1).max(100).default(50),
        }),
      )
      .query(({ input }) => listDecisionsFeed(input)),
    detail: protectedProcedure
      .input(z.object({ id: z.string() }))
      .query(({ input }) => {
        const d = getDecision(input.id);
        if (!d) throw new TRPCError({ code: "NOT_FOUND" });
        return d;
      }),
  }),

  /* Review queue ----------------------------------------------------- */
  reviewQueue: router({
    list: protectedProcedure
      .input(z.object({ limit: z.number().int().min(1).max(200).default(50) }).optional())
      .query(({ input }) => listReviewQueue(input?.limit ?? 50)),
    approve: protectedProcedure.input(reviewActionInput).mutation(({ ctx, input }) =>
      approveReview({ ...input, reviewer: ctx.userId }),
    ),
    reject: protectedProcedure.input(reviewActionInput).mutation(({ ctx, input }) =>
      rejectReview({ ...input, reviewer: ctx.userId }),
    ),
    escalate: protectedProcedure.input(reviewActionInput).mutation(({ ctx, input }) =>
      escalateReview({ ...input, reviewer: ctx.userId }),
    ),
  }),

  /* Audit log -------------------------------------------------------- */
  audit: router({
    list: protectedProcedure
      .input(
        z.object({
          pipelineId: z.string().optional(),
          verdict: verdictEnum.optional(),
          q: z.string().optional(),
          page: z.number().int().min(1).default(1),
          pageSize: z.number().int().min(1).max(200).default(50),
        }),
      )
      .query(({ input }) => listAuditLog(input)),
    // Used by the export route to apply the same filters server-side.
    snapshot: protectedProcedure
      .input(
        z.object({
          pipelineId: z.string().optional(),
          verdict: verdictEnum.optional(),
          q: z.string().optional(),
        }),
      )
      .query(({ input }) => applyAuditFilter(input)),
  }),
});

export type AppRouter = typeof appRouter;
