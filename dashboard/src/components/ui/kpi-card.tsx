import { cn } from "@/lib/utils";

export function KpiCard({
  label,
  value,
  delta,
  className,
}: {
  label: string;
  value: string;
  delta?: { value: string; positive?: boolean };
  className?: string;
}) {
  return (
    <div
      className={cn(
        "rounded-lg border border-neutral-200 bg-white p-3u shadow-card",
        className,
      )}
    >
      <div className="text-metric tabular-nums">{value}</div>
      <div className="mt-1 flex items-center justify-between">
        <span className="text-[13px] text-neutral-500">{label}</span>
        {delta && (
          <span
            className={cn(
              "text-label tabular-nums",
              delta.positive ? "text-success" : "text-danger",
            )}
          >
            {delta.positive ? "▲" : "▼"} {delta.value}
          </span>
        )}
      </div>
    </div>
  );
}
