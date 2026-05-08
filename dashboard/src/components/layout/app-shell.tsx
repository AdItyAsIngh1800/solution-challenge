import type { ReactNode } from "react";

import { BottomNav } from "./bottom-nav";
import { Sidebar } from "./sidebar";

// Responsive shell. Breakpoints (DESIGN.md §7):
//   < 640px  → BottomNav, Sidebar hidden
//   640-1024 → Sidebar collapses to icons (md: shows full)
//   >= 1024  → Full sidebar
export function AppShell({ children }: { children: ReactNode }) {
  return (
    <div className="flex min-h-screen bg-neutral-50">
      <a href="#main" className="skip-link">
        Skip to main content
      </a>
      <div className="hidden md:block">
        <Sidebar />
      </div>
      <div className="hidden sm:block md:hidden">
        <Sidebar collapsed />
      </div>
      <main
        id="main"
        className="flex-1 px-2u py-3u pb-[calc(var(--bf-bottomnav-height)+16px)] sm:px-3u sm:pb-3u"
      >
        {children}
      </main>
      <BottomNav />
    </div>
  );
}
