"use client";

import { Check } from "lucide-react";
import { useState } from "react";

import { Button } from "@/components/ui/button";
import { CodeBlock } from "@/components/ui/code-block";
import { useToast } from "@/components/ui/toast";
import { trpc } from "@/lib/trpc/client";
import { cn } from "@/lib/utils";

const STEPS = ["Get API key", "Install SDK", "Send first decision"] as const;

export function IntegrationStepper() {
  const [step, setStep] = useState(0);
  const utils = trpc.useUtils();
  const { data, isLoading } = trpc.onboarding.state.useQuery();
  const rotate = trpc.onboarding.rotateKey.useMutation({
    onSuccess: () => utils.onboarding.state.invalidate(),
  });
  const toast = useToast();

  if (isLoading || !data) {
    return <div className="text-body-sm text-neutral-500">Loading…</div>;
  }

  const pythonSnippet = `from bias_firewall import BiasFirewall

fw = BiasFirewall(
    api_key="${data.apiKey}",
    base_url="${data.apiUrl}",
)

result = fw.evaluate(
    pipeline_id="hiring_v2",
    decision="reject",
    attributes={"gender": "F", "age": 34},
)
print(result.verdict)  # ALLOW | BLOCK | REVIEW`;

  const nodeSnippet = `import { BiasFirewall } from "@bias-firewall/sdk";

const fw = new BiasFirewall({
  apiKey: "${data.apiKey}",
  baseUrl: "${data.apiUrl}",
});

const result = await fw.evaluate({
  pipelineId: "hiring_v2",
  decision: "reject",
  attributes: { gender: "F", age: 34 },
});
console.log(result.verdict);`;

  return (
    <div className="rounded-lg border border-neutral-200 bg-white p-3u shadow-card">
      <ol className="mb-3u flex items-center gap-2u" aria-label="Onboarding progress">
        {STEPS.map((label, i) => {
          const done = i < step;
          const active = i === step;
          return (
            <li key={label} className="flex items-center gap-2">
              <span
                className={cn(
                  "inline-flex size-7 items-center justify-center rounded-full text-label",
                  done && "bg-success text-white",
                  active && "bg-primary text-brand-dark",
                  !done && !active && "bg-neutral-200 text-neutral-500",
                )}
                aria-current={active ? "step" : undefined}
              >
                {done ? <Check size={14} /> : i + 1}
              </span>
              <span className={cn("text-h4", active ? "text-neutral-900" : "text-neutral-500")}>
                {label}
              </span>
              {i < STEPS.length - 1 && <span aria-hidden className="mx-1 text-neutral-200">›</span>}
            </li>
          );
        })}
      </ol>

      {step === 0 && (
        <section aria-label="API key">
          <h2 className="text-h2">Your API key</h2>
          <p className="mt-1 text-body-sm text-neutral-500">
            Use this key as the <code className="font-mono">Authorization</code> bearer token. Treat it like a
            password — rotate immediately if it leaks.
          </p>
          <div className="mt-2u flex items-center gap-2">
            <code className="flex-1 truncate rounded border border-neutral-200 bg-neutral-50 px-3 py-2 font-mono text-code">
              {data.apiKey}
            </code>
            <Button
              variant="ghost"
              onClick={async () => {
                await navigator.clipboard.writeText(data.apiKey);
                toast({ title: "API key copied", intent: "success" });
              }}
            >
              Copy
            </Button>
            <Button
              variant="danger"
              onClick={() =>
                rotate.mutate(undefined, {
                  onSuccess: () => toast({ title: "Key rotated", intent: "warning" }),
                })
              }
            >
              Rotate
            </Button>
          </div>
          <div className="mt-3u flex justify-end">
            <Button onClick={() => setStep(1)}>Next</Button>
          </div>
        </section>
      )}

      {step === 1 && (
        <section aria-label="Install SDK" className="space-y-2u">
          <h2 className="text-h2">Install the SDK</h2>
          <CodeBlock language="bash" code={`pip install bias-firewall\n# or\nnpm install @bias-firewall/sdk`} />
          <div className="grid gap-2u md:grid-cols-2">
            <CodeBlock language="python" code={pythonSnippet} />
            <CodeBlock language="typescript" code={nodeSnippet} />
          </div>
          <div className="flex justify-between">
            <Button variant="ghost" onClick={() => setStep(0)}>Back</Button>
            <Button onClick={() => setStep(2)}>Next</Button>
          </div>
        </section>
      )}

      {step === 2 && (
        <section aria-label="Send first decision" className="space-y-2u">
          <h2 className="text-h2">Send a test decision</h2>
          <p className="text-body-sm text-neutral-500">
            Run the snippet above against your own pipeline. As soon as the firewall sees its first
            decision the dashboard home page will switch from the empty state to the live feed.
          </p>
          <p className="text-body-sm">
            Status: {data.hasReceivedTraffic ? (
              <span className="text-success">Decisions received ✓</span>
            ) : (
              <span className="text-neutral-500">Waiting for first decision…</span>
            )}
          </p>
          <div className="flex justify-between">
            <Button variant="ghost" onClick={() => setStep(1)}>Back</Button>
            <Button onClick={() => toast({ title: "Onboarding complete", intent: "success" })}>
              Finish
            </Button>
          </div>
        </section>
      )}
    </div>
  );
}
