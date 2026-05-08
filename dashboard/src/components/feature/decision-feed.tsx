"use client";

import Link from "next/link";

import { VerdictBadge, type Verdict } from "@/components/ui/verdict-badge";
import { trpc } from "@/lib/trpc/client";

const fmt = (iso: string) => {
  const ms = Date.now() - Date.parse(iso);
  if (ms < 60_000) return `${Math.floor(ms / 1000)}s ago`;
  if (ms < 3_600_000) return `${Math.floor(ms / 60_000)}m ago`;
  return `${Math.floor(ms / 3_600_000)}h ago`;
};

export function DecisionFeed({ pipelineId }: { pipelineId?: string }) {
  // Polling at 5s gives a "live feel" without a websocket; the production
  // path will swap this for an SSE endpoint that streams from Postgres LISTEN.
  const { data, isLoading } = trpc.decisions.feed.useQuery(
    { pipelineId, limit: 25 },
    { refetchInterval: 5000 },
  );

  if (isLoading) return <div className="text-body-sm text-neutral-500">Loading feed…</div>;
  if (!data?.length) {
    return (
      <div className="rounded-md border border-dashed border-neutral-200 bg-white p-3u text-center text-body-sm text-neutral-500">
        No decisions yet. Run a test payload through the SDK to populate the feed.
      </div>
    );
  }

  return (
    <ul
      aria-live="polite"
      aria-label="Live decision feed"
      className="divide-y divide-neutral-200 rounded-lg border border-neutral-200 bg-white shadow-card"
    >
      {data.map((d) => (
        <li key={d.id} className="flex items-center gap-3 px-3u py-2u">
          <VerdictBadge verdict={d.verdict as Verdict} />
          <div className="min-w-0 flex-1">
            <Link
              href={`/queue/${d.id}`}
              className="font-mono text-code text-neutral-900 hover:text-primary-dark"
            >
              {d.id}
            </Link>
            <div className="truncate text-body-sm text-neutral-500">
              {d.reason ?? `decision: ${d.decision}`}
            </div>
          </div>
          <span className="shrink-0 text-label tabular-nums text-neutral-500">
            {fmt(d.createdAt)}
          </span>
        </li>
      ))}
    </ul>
  );
}
