import { z } from "zod";

import { protectedProcedure, publicProcedure, router } from "./init";

// Phase 5 ships the router skeleton. Real procedures (rules CRUD, audit
// log queries, review-queue actions) land in Phase 6.
export const appRouter = router({
  health: publicProcedure.query(() => ({ ok: true })),

  whoami: protectedProcedure.query(({ ctx }) => ({
    userId: ctx.userId,
  })),

  // Placeholder so the dashboard's empty state can call into tRPC and
  // exercise the wire end-to-end.
  decisionsCount: protectedProcedure
    .input(z.object({ pipelineId: z.string().optional() }).optional())
    .query(() => ({ count: 0 })),
});

export type AppRouter = typeof appRouter;
