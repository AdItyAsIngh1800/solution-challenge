"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";

import { cn } from "@/lib/utils";

import { NAV_ITEMS } from "./nav-items";

// Bottom tab nav for < 640px. Mirrors the same primary destinations as the
// sidebar so users moving between mobile and desktop find the same map.
export function BottomNav() {
  const pathname = usePathname();
  return (
    <nav
      aria-label="Primary"
      className="fixed inset-x-0 bottom-0 z-30 flex h-[var(--bf-bottomnav-height)] items-stretch border-t border-neutral-200 bg-white sm:hidden"
    >
      {NAV_ITEMS.slice(0, 4).map(({ href, label, icon: Icon }) => {
        const active = pathname === href || (href !== "/" && pathname.startsWith(href));
        return (
          <Link
            key={href}
            href={href}
            aria-current={active ? "page" : undefined}
            className={cn(
              "flex flex-1 flex-col items-center justify-center gap-1 text-label",
              active ? "text-primary-dark" : "text-neutral-500",
            )}
          >
            <Icon className="size-5" aria-hidden />
            <span className="text-[10px]">{label}</span>
          </Link>
        );
      })}
    </nav>
  );
}
