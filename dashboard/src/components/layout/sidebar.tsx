"use client";

import { UserButton } from "@clerk/nextjs";
import Link from "next/link";
import { usePathname } from "next/navigation";

import { cn } from "@/lib/utils";

import { NAV_ITEMS } from "./nav-items";

// Fixed left sidebar (240px). On tablet (640-1024px) the parent shell
// switches to icon-only via the `collapsed` prop; on mobile it's hidden
// entirely and BottomNav takes over.
export function Sidebar({ collapsed = false }: { collapsed?: boolean }) {
  const pathname = usePathname();
  return (
    <aside
      className={cn(
        "hidden h-screen flex-col border-r border-white/10 bg-brand-dark text-white sm:flex",
        collapsed ? "w-16" : "w-[var(--bf-sidebar-width)]",
      )}
      aria-label="Primary"
    >
      <div className={cn("flex items-center gap-2 px-3u py-3u", collapsed && "justify-center px-2")}>
        <div className="size-8 rounded bg-primary" aria-hidden />
        {!collapsed && <span className="text-h3 text-white">Bias Firewall</span>}
      </div>
      <nav className="flex-1 px-2 py-2">
        <ul className="flex flex-col gap-1">
          {NAV_ITEMS.map(({ href, label, icon: Icon }) => {
            const active = pathname === href || (href !== "/" && pathname.startsWith(href));
            return (
              <li key={href}>
                <Link
                  href={href}
                  aria-current={active ? "page" : undefined}
                  className={cn(
                    "flex items-center gap-3 rounded-md px-3 py-2 text-h4 text-white/80 hover:bg-white/10",
                    active && "bg-primary text-brand-dark hover:bg-primary",
                    collapsed && "justify-center px-2",
                  )}
                >
                  <Icon className="size-5 shrink-0" aria-hidden />
                  {!collapsed && <span>{label}</span>}
                </Link>
              </li>
            );
          })}
        </ul>
      </nav>
      <div className={cn("border-t border-white/10 px-3u py-3u", collapsed && "px-2")}>
        <UserButton afterSignOutUrl="/sign-in" />
      </div>
    </aside>
  );
}
