"use client";

import Link from "next/link";
import { useState } from "react";

import { AppShell } from "@/components/layout/app-shell";
import { Button } from "@/components/ui/button";
import { VerdictBadge, type Verdict } from "@/components/ui/verdict-badge";
import { trpc } from "@/lib/trpc/client";

const VERDICTS: Verdict[] = ["ALLOW", "BLOCK", "REVIEW"];

export default function AuditLogPage() {
  const [verdict, setVerdict] = useState<Verdict | "">("");
  const [q, setQ] = useState("");
  const [page, setPage] = useState(1);
  const pageSize = 25;

  const { data, isLoading } = trpc.audit.list.useQuery({
    verdict: verdict || undefined,
    q: q || undefined,
    page,
    pageSize,
  });

  const exportHref = (format: "csv" | "json") => {
    const params = new URLSearchParams({ format });
    if (verdict) params.set("verdict", verdict);
    if (q) params.set("q", q);
    return `/api/audit/export?${params.toString()}`;
  };

  const total = data?.total ?? 0;
  const pages = Math.max(1, Math.ceil(total / pageSize));

  return (
    <AppShell>
      <header className="mb-3u flex flex-wrap items-end justify-between gap-2u">
        <div>
          <h1 className="text-h1">Audit log</h1>
          <p className="mt-1 text-body-sm text-neutral-500">
            Immutable record of every decision evaluated. Filter, then export for compliance.
          </p>
        </div>
        <div className="flex gap-2">
          <a href={exportHref("csv")} download>
            <Button variant="ghost">Export CSV</Button>
          </a>
          <a href={exportHref("json")} download>
            <Button variant="ghost">Export JSON</Button>
          </a>
        </div>
      </header>

      <div className="mb-2u flex flex-wrap gap-2u rounded-lg border border-neutral-200 bg-white p-2u shadow-card">
        <input
          aria-label="Search audit log"
          placeholder="Search by ID, decision, or attribute…"
          value={q}
          onChange={(e) => { setQ(e.target.value); setPage(1); }}
          className="flex-1 rounded border border-neutral-200 px-3 py-2 text-h4"
        />
        <select
          aria-label="Filter by verdict"
          value={verdict}
          onChange={(e) => { setVerdict(e.target.value as Verdict | ""); setPage(1); }}
          className="rounded border border-neutral-200 bg-white px-3 py-2 text-h4"
        >
          <option value="">All verdicts</option>
          {VERDICTS.map((v) => <option key={v} value={v}>{v}</option>)}
        </select>
      </div>

      <div className="overflow-x-auto rounded-lg border border-neutral-200 bg-white shadow-card">
        <table className="w-full text-h4">
          <thead className="bg-neutral-50 text-label uppercase tracking-[0.04em] text-neutral-500">
            <tr>
              <th className="sticky left-0 bg-neutral-50 px-3u py-2 text-left">Decision ID</th>
              <th className="px-3u py-2 text-left">Verdict</th>
              <th className="px-3u py-2 text-left">Decision</th>
              <th className="px-3u py-2 text-left">Reason</th>
              <th className="px-3u py-2 text-left">Pipeline</th>
              <th className="px-3u py-2 text-left">When</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-neutral-200">
            {isLoading && (
              <tr><td colSpan={6} className="px-3u py-3u text-body-sm text-neutral-500">Loading…</td></tr>
            )}
            {data?.rows.map((d) => (
              <tr key={d.id}>
                <td className="sticky left-0 bg-white px-3u py-2 font-mono text-code">
                  <Link href={`/queue/${d.id}`} className="hover:text-primary-dark">{d.id}</Link>
                </td>
                <td className="px-3u py-2"><VerdictBadge verdict={d.verdict as Verdict} /></td>
                <td className="px-3u py-2">{d.decision}</td>
                <td className="px-3u py-2 text-neutral-500">{d.reason ?? "—"}</td>
                <td className="px-3u py-2 font-mono text-code text-neutral-500">{d.pipelineId}</td>
                <td className="px-3u py-2 tabular-nums text-neutral-500">
                  {new Date(d.createdAt).toLocaleString()}
                </td>
              </tr>
            ))}
            {data && data.rows.length === 0 && (
              <tr><td colSpan={6} className="px-3u py-3u text-center text-body-sm text-neutral-500">
                No matching records.
              </td></tr>
            )}
          </tbody>
        </table>
      </div>

      <nav aria-label="Pagination" className="mt-2u flex items-center justify-between">
        <span className="text-body-sm text-neutral-500">
          Page {page} of {pages} · {total.toLocaleString()} record{total === 1 ? "" : "s"}
        </span>
        <div className="flex gap-2">
          <Button variant="ghost" disabled={page <= 1} onClick={() => setPage((p) => p - 1)}>Prev</Button>
          <Button variant="ghost" disabled={page >= pages} onClick={() => setPage((p) => p + 1)}>Next</Button>
        </div>
      </nav>
    </AppShell>
  );
}
