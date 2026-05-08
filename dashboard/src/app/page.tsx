import { AppShell } from "@/components/layout/app-shell";
import { KpiCard } from "@/components/ui/kpi-card";

// Phase 5 ships the empty/placeholder home so the shell, layout, and design
// tokens can be validated end-to-end. Real KPI/feed wiring lands in Phase 6.
export default function HomePage() {
  return (
    <AppShell>
      <header className="mb-3u">
        <h1 className="text-h1">Dashboard</h1>
        <p className="mt-1 text-body-sm text-neutral-500">
          No decisions evaluated yet. Once the SDK starts sending traffic,
          metrics and the live feed will appear here.
        </p>
      </header>
      <section
        aria-label="Top-line metrics"
        className="grid grid-cols-1 gap-2u sm:grid-cols-2 lg:grid-cols-4"
      >
        <KpiCard label="Decisions / 24h" value="0" />
        <KpiCard label="Blocked / 24h" value="0" />
        <KpiCard label="Pending review" value="0" />
        <KpiCard label="P99 latency" value="—" />
      </section>
    </AppShell>
  );
}
