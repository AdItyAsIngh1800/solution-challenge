import { auth } from "@clerk/nextjs/server";
import { NextResponse, type NextRequest } from "next/server";

import { applyAuditFilter, type Verdict } from "@/lib/trpc/store";

// Server-side export endpoint. The same filters that drive the audit table
// are re-applied here so the CSV / JSON file matches what the user is looking
// at in the UI. Streamed straight to a download via Content-Disposition.
export async function GET(req: NextRequest) {
  const { userId } = auth();
  if (!userId) {
    return NextResponse.json({ error: "unauthorized" }, { status: 401 });
  }

  const params = req.nextUrl.searchParams;
  const format = params.get("format") === "csv" ? "csv" : "json";
  const verdict = (params.get("verdict") as Verdict) || undefined;
  const q = params.get("q") || undefined;
  const pipelineId = params.get("pipelineId") || undefined;

  const rows = applyAuditFilter({ verdict, q, pipelineId });
  const stamp = new Date().toISOString().replace(/[:.]/g, "-");

  if (format === "csv") {
    const csv = toCSV(rows);
    return new NextResponse(csv, {
      headers: {
        "Content-Type": "text/csv; charset=utf-8",
        "Content-Disposition": `attachment; filename="audit_${stamp}.csv"`,
        "Cache-Control": "no-store",
      },
    });
  }

  return new NextResponse(JSON.stringify(rows, null, 2), {
    headers: {
      "Content-Type": "application/json",
      "Content-Disposition": `attachment; filename="audit_${stamp}.json"`,
      "Cache-Control": "no-store",
    },
  });
}

function toCSV(rows: ReturnType<typeof applyAuditFilter>): string {
  const headers = ["id", "createdAt", "pipelineId", "verdict", "decision", "failedRuleId", "reason", "attributes"];
  const escape = (v: unknown) => {
    const s = v == null ? "" : typeof v === "string" ? v : JSON.stringify(v);
    return `"${s.replace(/"/g, '""')}"`;
  };
  const lines = [headers.join(",")];
  for (const r of rows) {
    lines.push(
      [
        r.id,
        r.createdAt,
        r.pipelineId,
        r.verdict,
        r.decision,
        r.failedRuleId ?? "",
        r.reason ?? "",
        r.attributes,
      ]
        .map(escape)
        .join(","),
    );
  }
  return lines.join("\n");
}
