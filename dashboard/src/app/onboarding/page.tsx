import { AppShell } from "@/components/layout/app-shell";
import { IntegrationStepper } from "@/components/feature/integration-stepper";

export default function OnboardingPage() {
  return (
    <AppShell>
      <header className="mb-3u">
        <h1 className="text-h1">Get started</h1>
        <p className="mt-1 text-body-sm text-neutral-500">
          Three steps to your first protected decision: copy your key, install the SDK, send a test
          payload.
        </p>
      </header>
      <IntegrationStepper />
    </AppShell>
  );
}
