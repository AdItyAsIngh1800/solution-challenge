"use client";

import { cva, type VariantProps } from "class-variance-authority";
import { forwardRef, type ButtonHTMLAttributes } from "react";

import { cn } from "@/lib/utils";

// Token sources are DESIGN.md §5 — Primary, Ghost, Danger button specs.
const buttonStyles = cva(
  "inline-flex items-center justify-center font-medium transition active:scale-[0.98] disabled:cursor-not-allowed disabled:bg-neutral-200 disabled:text-neutral-500",
  {
    variants: {
      variant: {
        primary:
          "bg-primary text-brand-dark hover:bg-primary-dark focus-visible:ring-2 focus-visible:ring-primary",
        ghost:
          "bg-transparent text-neutral-900 hover:bg-neutral-200/60",
        danger:
          "bg-danger text-white hover:bg-[color:var(--bf-danger-text)]",
      },
      size: {
        sm: "h-8 px-3 text-label rounded-md tracking-wide",
        md: "h-10 px-4 text-h4 rounded-md",
        lg: "h-12 px-6 text-h3 rounded-lg",
      },
    },
    defaultVariants: { variant: "primary", size: "md" },
  },
);

export interface ButtonProps
  extends ButtonHTMLAttributes<HTMLButtonElement>,
    VariantProps<typeof buttonStyles> {}

export const Button = forwardRef<HTMLButtonElement, ButtonProps>(
  ({ className, variant, size, ...props }, ref) => (
    <button
      ref={ref}
      className={cn(buttonStyles({ variant, size }), className)}
      {...props}
    />
  ),
);
Button.displayName = "Button";
