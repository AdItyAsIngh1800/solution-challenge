"use client";

import * as Dialog from "@radix-ui/react-dialog";
import { X } from "lucide-react";
import type { ReactNode } from "react";

import { cn } from "@/lib/utils";

// Right-side slide-in drawer (also serves as the modal primitive). The same
// component covers Add/Edit Rule (DESIGN.md §3 Rules Configuration) and the
// destructive-action confirmation modal (DESIGN.md §6 Reviewer Actions).
export function Drawer({
  open,
  onOpenChange,
  title,
  description,
  children,
  footer,
  variant = "drawer",
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  description?: string;
  children: ReactNode;
  footer?: ReactNode;
  variant?: "drawer" | "modal";
}) {
  return (
    <Dialog.Root open={open} onOpenChange={onOpenChange}>
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-40 bg-brand-dark/40 data-[state=open]:animate-in data-[state=open]:fade-in" />
        <Dialog.Content
          className={cn(
            "fixed z-50 bg-white shadow-drawer focus:outline-none",
            variant === "drawer"
              ? "right-0 top-0 h-full w-full max-w-md"
              : "left-1/2 top-1/2 w-[min(560px,92vw)] -translate-x-1/2 -translate-y-1/2 rounded-lg",
          )}
        >
          <header className="flex items-start justify-between border-b border-neutral-200 px-3u py-3u">
            <div>
              <Dialog.Title className="text-h3 text-neutral-900">{title}</Dialog.Title>
              {description && (
                <Dialog.Description className="mt-1 text-body-sm text-neutral-500">
                  {description}
                </Dialog.Description>
              )}
            </div>
            <Dialog.Close
              aria-label="Close"
              className="rounded p-1 text-neutral-500 hover:bg-neutral-200/60"
            >
              <X size={18} />
            </Dialog.Close>
          </header>
          <div className="px-3u py-3u">{children}</div>
          {footer && (
            <footer className="flex justify-end gap-2 border-t border-neutral-200 px-3u py-2u">
              {footer}
            </footer>
          )}
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
