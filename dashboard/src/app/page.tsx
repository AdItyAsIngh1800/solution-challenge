"use client";

import Link from "next/link";

import { AppShell } from "@/components/layout/app-shell";
import { DecisionFeed } from "@/components/feature/decision-feed";
import { KpiBar } from "@/components/feature/kpi-bar";
import { Button } from "@/components/ui/button";
import { trpc } from "@/lib/trpc/client";

export default function HomePage() {
  const { data } = trpc.decisions.count.useQuery();
  const isEmpty = (data?.total ?? 0) === 0;

  return (
    <AppShell>
      <header className="mb-3u flex items-end justify-between">
        <div>
          <h1 className="text-h1">Dashboard</h1>
          <p className="mt-1 text-body-sm text-neutral-500">
            Live view of decisions flowing through the firewall.
          </p>
        </div>
        {isEmpty && (
          <Link href="/onboarding">
            <Button>Set up integration</Button>
          </Link>
        )}
      </header>

      {isEmpty ? (
        <div className="rounded-lg border border-dashed border-neutral-200 bg-white p-6u text-center shadow-card">
          <h2 className="text-h2">No decisions evaluated yet</h2>
          <p className="mx-auto mt-1 max-w-md text-body-sm text-neutral-500">
            Once your SDK starts sending traffic to the Intercept API, the live feed and KPIs
            will populate here.
          </p>
          <Link href="/onboarding" className="mt-3u inline-block">
            <Button>Open onboarding</Button>
          </Link>
        </div>
      ) : (
        <div className="space-y-3u">
          <KpiBar />
          <section aria-label="Live feed">
            <h2 className="mb-2u text-h2">Live feed</h2>
            <DecisionFeed />
          </section>
        </div>
      )}
    </AppShell>
  );
}
