"use client";

import Link from "next/link";

import { AppShell } from "@/components/layout/app-shell";
import { VerdictBadge, type Verdict } from "@/components/ui/verdict-badge";
import { trpc } from "@/lib/trpc/client";

const ageMs = (iso: string) => Date.now() - Date.parse(iso);
const fmtAge = (iso: string) => {
  const ms = ageMs(iso);
  if (ms < 60_000) return `${Math.floor(ms / 1000)}s`;
  if (ms < 3_600_000) return `${Math.floor(ms / 60_000)}m`;
  return `${Math.floor(ms / 3_600_000)}h`;
};

export default function ReviewQueuePage() {
  const { data, isLoading } = trpc.reviewQueue.list.useQuery(undefined, {
    refetchInterval: 5000,
  });

  return (
    <AppShell>
      <header className="mb-3u">
        <h1 className="text-h1">Review queue</h1>
        <p className="mt-1 text-body-sm text-neutral-500">
          Decisions awaiting human review. SLA: respond within 30 seconds of block.
        </p>
      </header>

      {isLoading ? (
        <div className="text-body-sm text-neutral-500">Loading…</div>
      ) : !data?.length ? (
        <div className="rounded-md border border-dashed border-neutral-200 bg-white p-3u text-center text-body-sm text-neutral-500">
          The queue is empty. New BLOCK or REVIEW verdicts will appear here.
        </div>
      ) : (
        <ul className="divide-y divide-neutral-200 overflow-hidden rounded-lg border border-neutral-200 bg-white shadow-card">
          {data.map((item) => {
            const stale = ageMs(item.createdAt) > 60_000;
            return (
              <li key={item.id}>
                <Link
                  href={`/queue/${item.decisionId}`}
                  className="flex items-center gap-3u px-3u py-2u hover:bg-neutral-50"
                >
                  <VerdictBadge verdict={item.decision.verdict as Verdict} />
                  <div className="min-w-0 flex-1">
                    <div className="font-mono text-code text-neutral-900">{item.decisionId}</div>
                    <div className="truncate text-body-sm text-neutral-500">
                      {item.decision.reason ?? `decision: ${item.decision.decision}`}
                    </div>
                  </div>
                  <span
                    className={
                      stale
                        ? "shrink-0 rounded bg-danger-light px-2 py-0.5 text-label text-[color:var(--bf-danger-text)] tabular-nums"
                        : "shrink-0 text-label tabular-nums text-neutral-500"
                    }
                    aria-label={stale ? "Past SLA" : undefined}
                  >
                    {fmtAge(item.createdAt)}
                  </span>
                </Link>
              </li>
            );
          })}
        </ul>
      )}
    </AppShell>
  );
}
