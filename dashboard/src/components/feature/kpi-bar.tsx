"use client";

import { KpiCard } from "@/components/ui/kpi-card";
import { trpc } from "@/lib/trpc/client";

export function KpiBar({ pipelineId }: { pipelineId?: string }) {
  const { data } = trpc.decisions.count.useQuery({ pipelineId });
  const totals = data ?? { last24h: 0, blocked24h: 0, review24h: 0, total: 0 };

  return (
    <section
      aria-label="Top-line metrics"
      className="grid grid-cols-1 gap-2u sm:grid-cols-2 lg:grid-cols-4"
    >
      <KpiCard label="Decisions / 24h" value={totals.last24h.toLocaleString()} />
      <KpiCard label="Blocked / 24h" value={totals.blocked24h.toLocaleString()} />
      <KpiCard label="Pending review" value={totals.review24h.toLocaleString()} />
      <KpiCard label="Total decisions" value={totals.total.toLocaleString()} />
    </section>
  );
}
