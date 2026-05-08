import { cn } from "@/lib/utils";

// Horizontal bar with a threshold marker. Per DESIGN.md §3, the gauge must
// expose its value as text (not color alone) for accessibility.
export function ThresholdGauge({
  value,
  threshold,
  min = 0,
  max = 1,
  label,
  className,
}: {
  value: number;
  threshold: number;
  min?: number;
  max?: number;
  label?: string;
  className?: string;
}) {
  const range = max - min;
  const clamp = (n: number) => Math.max(0, Math.min(100, ((n - min) / range) * 100));
  const valuePct = clamp(value);
  const thresholdPct = clamp(threshold);
  const failing = value < threshold;

  return (
    <div className={cn("w-full", className)}>
      <div
        role="meter"
        aria-valuenow={value}
        aria-valuemin={min}
        aria-valuemax={max}
        aria-label={label ?? "Fairness metric"}
        className="relative h-2 w-full rounded-full bg-neutral-200"
      >
        <div
          className={cn(
            "absolute inset-y-0 left-0 rounded-full transition-all",
            failing ? "bg-danger" : "bg-success",
          )}
          style={{ width: `${valuePct}%` }}
        />
        <div
          aria-hidden="true"
          className="absolute inset-y-[-4px] w-[2px] bg-brand-dark"
          style={{ left: `${thresholdPct}%` }}
        />
      </div>
      <div className="mt-1 flex justify-between text-label tabular-nums text-neutral-500">
        <span>{min.toFixed(2)}</span>
        <span>
          actual {value.toFixed(3)} · threshold {threshold.toFixed(3)}
        </span>
        <span>{max.toFixed(2)}</span>
      </div>
    </div>
  );
}
