"use client";

import { useState } from "react";

import { Button } from "@/components/ui/button";
import { useToast } from "@/components/ui/toast";
import { trpc } from "@/lib/trpc/client";
import { cn } from "@/lib/utils";

const METRICS = [
  { value: "disparate_impact", label: "Disparate Impact Ratio" },
  { value: "demographic_parity", label: "Demographic Parity Difference" },
  { value: "equalized_odds", label: "Equalized Odds Difference" },
] as const;

type Initial = {
  id?: string;
  pipelineId: string;
  name?: string;
  metric?: (typeof METRICS)[number]["value"];
  protectedAttribute?: string;
  privilegedClass?: string;
  unprivilegedClass?: string;
  threshold?: number;
  action?: "BLOCK" | "REVIEW";
  active?: boolean;
};

export function RuleForm({
  initial,
  onClose,
}: {
  initial: Initial;
  onClose: () => void;
}) {
  const utils = trpc.useUtils();
  const toast = useToast();
  const isEdit = !!initial.id;

  const [name, setName] = useState(initial.name ?? "");
  const [metric, setMetric] = useState<(typeof METRICS)[number]["value"]>(
    initial.metric ?? "disparate_impact",
  );
  const [protectedAttribute, setAttr] = useState(initial.protectedAttribute ?? "");
  const [privilegedClass, setPriv] = useState(initial.privilegedClass ?? "");
  const [unprivilegedClass, setUnpriv] = useState(initial.unprivilegedClass ?? "");
  const [threshold, setThreshold] = useState(initial.threshold ?? 0.8);
  const [action, setAction] = useState<"BLOCK" | "REVIEW">(initial.action ?? "BLOCK");
  const [active, setActive] = useState(initial.active ?? true);

  const create = trpc.rules.create.useMutation({
    onMutate: async (input) => {
      // Optimistic insert: drop the new rule into the cached list immediately.
      await utils.rules.list.cancel({ pipelineId: input.pipelineId });
      const prev = utils.rules.list.getData({ pipelineId: input.pipelineId });
      utils.rules.list.setData({ pipelineId: input.pipelineId }, (old) => [
        ...(old ?? []),
        { ...input, id: `tmp_${Date.now()}` },
      ]);
      return { prev };
    },
    onError: (_err, input, ctx) => {
      if (ctx?.prev) utils.rules.list.setData({ pipelineId: input.pipelineId }, ctx.prev);
      toast({ title: "Failed to create rule", intent: "error" });
    },
    onSettled: (_data, _err, input) =>
      utils.rules.list.invalidate({ pipelineId: input.pipelineId }),
  });

  const update = trpc.rules.update.useMutation({
    onSettled: (_d, _e, input) =>
      utils.rules.list.invalidate({ pipelineId: input.pipelineId }),
  });

  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    const payload = {
      pipelineId: initial.pipelineId,
      name,
      metric,
      protectedAttribute,
      privilegedClass,
      unprivilegedClass,
      threshold,
      action,
      active,
    };
    if (isEdit && initial.id) {
      update.mutate({ ...payload, id: initial.id }, { onSuccess: () => { toast({ title: "Rule updated", intent: "success" }); onClose(); } });
    } else {
      create.mutate(payload, { onSuccess: () => { toast({ title: "Rule created", intent: "success" }); onClose(); } });
    }
  };

  const fieldCls = "w-full rounded border border-neutral-200 bg-white px-3 py-2 text-h4";

  return (
    <form onSubmit={submit} className="space-y-2u">
      <Field label="Rule name">
        <input className={fieldCls} required value={name} onChange={(e) => setName(e.target.value)} />
      </Field>
      <Field label="Fairness metric">
        <select className={fieldCls} value={metric} onChange={(e) => setMetric(e.target.value as typeof metric)}>
          {METRICS.map((m) => <option key={m.value} value={m.value}>{m.label}</option>)}
        </select>
      </Field>
      <div className="grid grid-cols-2 gap-2u">
        <Field label="Protected attribute">
          <input className={fieldCls} required value={protectedAttribute} onChange={(e) => setAttr(e.target.value)} />
        </Field>
        <Field label={metric === "disparate_impact" ? "Threshold (≥)" : "Threshold (≤)"}>
          <input
            className={cn(fieldCls, "tabular-nums")}
            required
            type="number"
            step="0.01"
            value={threshold}
            onChange={(e) => setThreshold(Number(e.target.value))}
          />
        </Field>
      </div>
      <div className="grid grid-cols-2 gap-2u">
        <Field label="Privileged class">
          <input className={fieldCls} required value={privilegedClass} onChange={(e) => setPriv(e.target.value)} />
        </Field>
        <Field label="Unprivileged class">
          <input className={fieldCls} required value={unprivilegedClass} onChange={(e) => setUnpriv(e.target.value)} />
        </Field>
      </div>
      <Field label="Action on failure">
        <div className="flex gap-2u">
          {(["BLOCK", "REVIEW"] as const).map((a) => (
            <label key={a} className="flex items-center gap-1 text-h4">
              <input type="radio" name="action" checked={action === a} onChange={() => setAction(a)} />
              {a}
            </label>
          ))}
        </div>
      </Field>
      <Field label="Active">
        <label className="flex items-center gap-2 text-h4">
          <input type="checkbox" checked={active} onChange={(e) => setActive(e.target.checked)} />
          Enable evaluation
        </label>
      </Field>
      <div className="flex justify-end gap-2 pt-2u">
        <Button type="button" variant="ghost" onClick={onClose}>Cancel</Button>
        <Button type="submit">{isEdit ? "Save changes" : "Create rule"}</Button>
      </div>
    </form>
  );
}

function Field({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <label className="block">
      <span className="mb-1 block text-label uppercase tracking-[0.04em] text-neutral-500">
        {label}
      </span>
      {children}
    </label>
  );
}
