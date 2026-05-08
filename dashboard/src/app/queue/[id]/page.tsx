"use client";

import { use } from "react";

import { AppShell } from "@/components/layout/app-shell";
import { ReviewerActions } from "@/components/feature/reviewer-actions";
import { CodeBlock } from "@/components/ui/code-block";
import { ThresholdGauge } from "@/components/ui/threshold-gauge";
import { VerdictBadge, type Verdict } from "@/components/ui/verdict-badge";
import { trpc } from "@/lib/trpc/client";

const fmt = (iso: string) => new Date(iso).toLocaleString();

export default function DecisionDetailPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = use(params);
  const { data: decision, isLoading } = trpc.decisions.detail.useQuery({ id });
  const { data: queue } = trpc.reviewQueue.list.useQuery();
  const reviewItem = queue?.find((r) => r.decisionId === id);

  if (isLoading) {
    return <AppShell><p className="text-body-sm text-neutral-500">Loading decision…</p></AppShell>;
  }
  if (!decision) {
    return <AppShell><p className="text-body-sm">Decision not found.</p></AppShell>;
  }

  return (
    <AppShell>
      <header className="mb-3u flex flex-wrap items-center gap-3u">
        <VerdictBadge verdict={decision.verdict as Verdict} />
        <h1 className="font-mono text-h2 text-neutral-900">{decision.id}</h1>
        <span className="text-body-sm text-neutral-500">{fmt(decision.createdAt)}</span>
      </header>

      <div className="grid gap-3u lg:grid-cols-[2fr_1fr]">
        <div className="space-y-3u">
          <section
            aria-label="Fairness violation"
            className="rounded-lg border border-neutral-200 bg-white p-3u shadow-card"
          >
            <h2 className="text-h3">Fairness violation</h2>
            {decision.metricResults.length === 0 ? (
              <p className="mt-2 text-body-sm text-neutral-500">
                No fairness rules were triggered.
              </p>
            ) : (
              <ul className="mt-2u space-y-3u">
                {decision.metricResults.map((m) => (
                  <li key={m.ruleId}>
                    <div className="flex items-center justify-between">
                      <span className="text-h4">{m.metric}</span>
                      <span className={m.passed ? "text-success" : "text-danger"}>
                        {m.passed ? "Passed" : "Failed"}
                      </span>
                    </div>
                    <ThresholdGauge
                      value={m.actual}
                      threshold={m.threshold}
                      label={m.metric}
                    />
                    {m.reason && <p className="mt-1 text-body-sm text-neutral-500">{m.reason}</p>}
                  </li>
                ))}
              </ul>
            )}
          </section>

          <section aria-label="Submitted attributes" className="rounded-lg border border-neutral-200 bg-white p-3u shadow-card">
            <h2 className="text-h3">Attributes submitted</h2>
            <dl className="mt-2 grid grid-cols-[120px_1fr] gap-y-1 text-body-sm">
              {Object.entries(decision.attributes).map(([k, v]) => (
                <div key={k} className="contents">
                  <dt className="text-neutral-500">{k}</dt>
                  <dd className="font-mono">{String(v)}</dd>
                </div>
              ))}
            </dl>
          </section>

          <section aria-label="Model output">
            <h2 className="mb-2 text-h3">Model output</h2>
            <CodeBlock language="json" code={JSON.stringify(decision.modelOutput, null, 2)} />
          </section>
        </div>

        <ReviewerActions reviewId={reviewItem?.id ?? null} />
      </div>
    </AppShell>
  );
}
