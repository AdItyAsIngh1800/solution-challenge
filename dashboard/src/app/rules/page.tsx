"use client";

import { Pencil, Trash2 } from "lucide-react";
import { useState } from "react";

import { AppShell } from "@/components/layout/app-shell";
import { RuleForm } from "@/components/feature/rule-form";
import { Button } from "@/components/ui/button";
import { Drawer } from "@/components/ui/drawer";
import { useToast } from "@/components/ui/toast";
import { trpc } from "@/lib/trpc/client";
import { cn } from "@/lib/utils";

export default function RulesPage() {
  const { data: pipelines } = trpc.pipelines.list.useQuery();
  const [pipelineId, setPipelineId] = useState<string | null>(null);
  const activePipeline = pipelineId ?? pipelines?.[0]?.id ?? null;

  return (
    <AppShell>
      <header className="mb-3u flex items-end justify-between">
        <div>
          <h1 className="text-h1">Rules</h1>
          <p className="mt-1 text-body-sm text-neutral-500">
            Configure fairness rules per pipeline. Changes propagate to evaluators within 60s.
          </p>
        </div>
        {pipelines && pipelines.length > 0 && (
          <select
            className="rounded border border-neutral-200 bg-white px-3 py-2 text-h4"
            value={activePipeline ?? ""}
            onChange={(e) => setPipelineId(e.target.value)}
            aria-label="Select pipeline"
          >
            {pipelines.map((p) => (
              <option key={p.id} value={p.id}>{p.name}</option>
            ))}
          </select>
        )}
      </header>

      {activePipeline && <RulesTable pipelineId={activePipeline} />}
    </AppShell>
  );
}

function RulesTable({ pipelineId }: { pipelineId: string }) {
  const utils = trpc.useUtils();
  const toast = useToast();
  const { data, isLoading } = trpc.rules.list.useQuery({ pipelineId });
  const [editing, setEditing] = useState<null | { mode: "create" | "edit"; ruleId?: string }>(null);

  const toggle = trpc.rules.toggle.useMutation({
    onMutate: async ({ id, active }) => {
      await utils.rules.list.cancel({ pipelineId });
      const prev = utils.rules.list.getData({ pipelineId });
      utils.rules.list.setData({ pipelineId }, (old) =>
        old?.map((r) => (r.id === id ? { ...r, active } : r)),
      );
      return { prev };
    },
    onError: (_e, _i, ctx) => ctx?.prev && utils.rules.list.setData({ pipelineId }, ctx.prev),
    onSettled: () => utils.rules.list.invalidate({ pipelineId }),
  });

  const remove = trpc.rules.delete.useMutation({
    onSuccess: () => {
      toast({ title: "Rule deleted", intent: "warning" });
      utils.rules.list.invalidate({ pipelineId });
    },
  });

  const editingRule = data?.find((r) => r.id === editing?.ruleId);

  return (
    <div className="rounded-lg border border-neutral-200 bg-white shadow-card">
      <div className="flex items-center justify-between border-b border-neutral-200 px-3u py-2u">
        <h2 className="text-h3">Active rules</h2>
        <Button onClick={() => setEditing({ mode: "create" })}>+ Add rule</Button>
      </div>

      {isLoading ? (
        <div className="p-3u text-body-sm text-neutral-500">Loading…</div>
      ) : !data?.length ? (
        <div className="p-3u text-body-sm text-neutral-500">
          No rules yet. Add one to start enforcing fairness on this pipeline.
        </div>
      ) : (
        <table className="w-full text-h4">
          <thead className="bg-neutral-50 text-label uppercase tracking-[0.04em] text-neutral-500">
            <tr>
              <th className="px-3u py-2 text-left">Rule</th>
              <th className="px-3u py-2 text-left">Metric</th>
              <th className="px-3u py-2 text-left">Attribute</th>
              <th className="px-3u py-2 text-right">Threshold</th>
              <th className="px-3u py-2 text-left">Action</th>
              <th className="px-3u py-2 text-left">Status</th>
              <th className="px-3u py-2"></th>
            </tr>
          </thead>
          <tbody className="divide-y divide-neutral-200">
            {data.map((r) => (
              <tr key={r.id}>
                <td className="px-3u py-2">{r.name}</td>
                <td className="px-3u py-2 text-neutral-500">{r.metric}</td>
                <td className="px-3u py-2">{r.protectedAttribute}</td>
                <td className="px-3u py-2 text-right tabular-nums">{r.threshold}</td>
                <td className="px-3u py-2">{r.action}</td>
                <td className="px-3u py-2">
                  <button
                    type="button"
                    onClick={() => toggle.mutate({ id: r.id, active: !r.active })}
                    aria-pressed={r.active}
                    className={cn(
                      "inline-flex items-center gap-2 rounded-full px-2.5 py-0.5 text-label",
                      r.active
                        ? "bg-success-light text-[color:var(--bf-success-text)]"
                        : "bg-neutral-200 text-neutral-500",
                    )}
                  >
                    <span className="size-2 rounded-full bg-current" aria-hidden />
                    {r.active ? "On" : "Off"}
                  </button>
                </td>
                <td className="px-3u py-2 text-right">
                  <div className="flex justify-end gap-1">
                    <button
                      onClick={() => setEditing({ mode: "edit", ruleId: r.id })}
                      className="rounded p-1 text-neutral-500 hover:bg-neutral-200/60"
                      aria-label={`Edit ${r.name}`}
                    >
                      <Pencil size={16} />
                    </button>
                    <button
                      onClick={() => {
                        if (confirm(`Delete rule "${r.name}"? This cannot be undone.`)) {
                          remove.mutate({ id: r.id });
                        }
                      }}
                      className="rounded p-1 text-danger hover:bg-danger-light"
                      aria-label={`Delete ${r.name}`}
                    >
                      <Trash2 size={16} />
                    </button>
                  </div>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}

      <Drawer
        open={!!editing}
        onOpenChange={(open) => !open && setEditing(null)}
        title={editing?.mode === "edit" ? "Edit rule" : "Add rule"}
        description="Changes are applied to all evaluations within ~60s."
      >
        {editing && (
          <RuleForm
            initial={
              editing.mode === "edit" && editingRule
                ? { ...editingRule }
                : { pipelineId }
            }
            onClose={() => setEditing(null)}
          />
        )}
      </Drawer>
    </div>
  );
}
