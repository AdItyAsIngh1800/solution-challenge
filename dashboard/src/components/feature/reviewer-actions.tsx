"use client";

import { useRouter } from "next/navigation";
import { useState } from "react";

import { Button } from "@/components/ui/button";
import { Drawer } from "@/components/ui/drawer";
import { useToast } from "@/components/ui/toast";
import { trpc } from "@/lib/trpc/client";

type Action = "approve" | "reject" | "escalate";

const labels: Record<Action, { title: string; verb: string; intent: "success" | "error" | "warning" }> = {
  approve:  { title: "Approve decision", verb: "approve", intent: "success" },
  reject:   { title: "Reject decision",  verb: "reject",  intent: "error"   },
  escalate: { title: "Escalate decision", verb: "escalate", intent: "warning" },
};

export function ReviewerActions({ reviewId }: { reviewId: string | null }) {
  const router = useRouter();
  const toast = useToast();
  const [pending, setPending] = useState<Action | null>(null);
  const [note, setNote] = useState("");

  const approve = trpc.reviewQueue.approve.useMutation();
  const reject = trpc.reviewQueue.reject.useMutation();
  const escalate = trpc.reviewQueue.escalate.useMutation();

  if (!reviewId) {
    return (
      <div className="rounded-lg border border-neutral-200 bg-white p-3u text-body-sm text-neutral-500 shadow-card">
        This decision is not in the review queue. No action available.
      </div>
    );
  }

  const noteValid = note.trim().length >= 10;
  const action = pending ? labels[pending] : null;

  const fire = () => {
    if (!pending || !noteValid) return;
    const opts = {
      onSuccess: () => {
        toast({ title: `Decision ${pending}d`, intent: action!.intent });
        setPending(null);
        setNote("");
        router.push("/queue");
      },
      onError: () => toast({ title: "Action failed", intent: "error" }),
    };
    const payload = { reviewId, note: note.trim() };
    if (pending === "approve") approve.mutate(payload, opts);
    else if (pending === "reject") reject.mutate(payload, opts);
    else escalate.mutate(payload, opts);
  };

  return (
    <div className="rounded-lg border border-neutral-200 bg-white p-3u shadow-card">
      <h2 className="text-h3">Reviewer action</h2>
      <p className="mt-1 text-body-sm text-neutral-500">
        Every action requires a note (≥ 10 characters). Notes are persisted to the audit log and
        cannot be edited later.
      </p>

      <label className="mt-2u block">
        <span className="mb-1 block text-label uppercase tracking-[0.04em] text-neutral-500">
          Reviewer note
        </span>
        <textarea
          value={note}
          onChange={(e) => setNote(e.target.value)}
          rows={4}
          className="w-full rounded border border-neutral-200 bg-white px-3 py-2 text-body-sm"
          placeholder="Why are you approving / rejecting / escalating this decision?"
        />
        <span
          className={
            noteValid
              ? "mt-1 block text-label text-success"
              : "mt-1 block text-label text-neutral-500"
          }
        >
          {note.trim().length}/10
        </span>
      </label>

      <div className="mt-3u flex flex-wrap justify-end gap-2">
        <Button variant="ghost" disabled={!noteValid} onClick={() => setPending("escalate")}>
          Escalate
        </Button>
        <Button variant="danger" disabled={!noteValid} onClick={() => setPending("reject")}>
          Reject
        </Button>
        <Button disabled={!noteValid} onClick={() => setPending("approve")}>
          Approve
        </Button>
      </div>

      <Drawer
        variant="modal"
        open={!!pending}
        onOpenChange={(o) => !o && setPending(null)}
        title={action?.title ?? ""}
        description="This action is final and recorded in the immutable audit log."
        footer={
          <>
            <Button variant="ghost" onClick={() => setPending(null)}>Cancel</Button>
            <Button variant={pending === "reject" ? "danger" : "primary"} onClick={fire}>
              Confirm {action?.verb}
            </Button>
          </>
        }
      >
        <p className="text-body-sm">
          You are about to {action?.verb} this decision. The reviewer note will be permanently
          attached to the audit record.
        </p>
        <blockquote className="mt-2u rounded border-l-4 border-neutral-200 bg-neutral-50 px-3 py-2 text-body-sm">
          {note}
        </blockquote>
      </Drawer>
    </div>
  );
}
