import { cn } from "@/lib/utils";

// Per DESIGN.md §3 a verdict badge must convey state through color AND a
// glyph AND text — never color alone — for screen-reader and color-blind
// accessibility.
export type Verdict = "ALLOW" | "BLOCK" | "REVIEW";

const palette: Record<Verdict, { bg: string; fg: string; glyph: string; label: string }> = {
  ALLOW:  { bg: "bg-success-light",  fg: "text-[color:var(--bf-success-text)]",  glyph: "●", label: "Allow"  },
  BLOCK:  { bg: "bg-danger-light",   fg: "text-[color:var(--bf-danger-text)]",   glyph: "🔴", label: "Block"  },
  REVIEW: { bg: "bg-warning-light",  fg: "text-[color:var(--bf-warning-text)]",  glyph: "🟡", label: "Review" },
};

export function VerdictBadge({
  verdict,
  className,
}: {
  verdict: Verdict;
  className?: string;
}) {
  const { bg, fg, glyph, label } = palette[verdict];
  return (
    <span
      role="status"
      aria-label={`Decision verdict: ${verdict}`}
      className={cn(
        "inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-label uppercase tracking-[0.08em]",
        bg,
        fg,
        className,
      )}
    >
      <span aria-hidden="true">{glyph}</span>
      {label}
    </span>
  );
}
