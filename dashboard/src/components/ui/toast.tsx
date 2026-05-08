"use client";

import * as ToastPrimitive from "@radix-ui/react-toast";
import {
  createContext,
  useCallback,
  useContext,
  useState,
  type ReactNode,
} from "react";

import { cn } from "@/lib/utils";

type ToastIntent = "success" | "error" | "warning" | "info";
type ToastInput = { title: string; description?: string; intent?: ToastIntent };
type ToastItem = ToastInput & { id: number };

const ToastContext = createContext<((t: ToastInput) => void) | null>(null);

export function useToast() {
  const ctx = useContext(ToastContext);
  if (!ctx) throw new Error("useToast must be used within <ToastProvider>");
  return ctx;
}

const intentStyles: Record<ToastIntent, string> = {
  success: "border-success bg-success-light text-[color:var(--bf-success-text)]",
  error:   "border-danger bg-danger-light text-[color:var(--bf-danger-text)]",
  warning: "border-warning bg-warning-light text-[color:var(--bf-warning-text)]",
  info:    "border-neutral-200 bg-white text-neutral-900",
};

export function ToastProvider({ children }: { children: ReactNode }) {
  const [items, setItems] = useState<ToastItem[]>([]);

  const push = useCallback((t: ToastInput) => {
    setItems((prev) => [...prev, { id: Date.now() + Math.random(), ...t }]);
  }, []);

  return (
    <ToastContext.Provider value={push}>
      <ToastPrimitive.Provider swipeDirection="right" duration={4000}>
        {children}
        {items.map((item) => (
          <ToastPrimitive.Root
            key={item.id}
            onOpenChange={(open) => {
              if (!open) setItems((prev) => prev.filter((i) => i.id !== item.id));
            }}
            className={cn(
              "rounded-md border-l-4 p-3u shadow-card",
              intentStyles[item.intent ?? "info"],
            )}
          >
            <ToastPrimitive.Title className="text-h4">{item.title}</ToastPrimitive.Title>
            {item.description && (
              <ToastPrimitive.Description className="text-body-sm mt-1">
                {item.description}
              </ToastPrimitive.Description>
            )}
          </ToastPrimitive.Root>
        ))}
        <ToastPrimitive.Viewport className="fixed bottom-4 right-4 z-50 flex w-96 max-w-[100vw] flex-col gap-2 p-2u" />
      </ToastPrimitive.Provider>
    </ToastContext.Provider>
  );
}
