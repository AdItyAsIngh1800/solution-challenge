import type { Config } from "tailwindcss";

// Bias Firewall design tokens. Color values come from DESIGN.md §4 and are
// mirrored as CSS variables in src/app/globals.css so the same palette is
// available to vanilla CSS and to Tailwind utility classes.
const config: Config = {
  content: ["./src/**/*.{ts,tsx}"],
  theme: {
    extend: {
      colors: {
        // Brand
        brand: {
          DEFAULT: "var(--bf-brand-dark)",
          dark: "var(--bf-brand-dark)",
          mid: "var(--bf-brand-mid)",
        },
        // Primary (amber)
        primary: {
          DEFAULT: "var(--bf-primary)",
          dark: "var(--bf-primary-dark)",
        },
        // Verdict semantics
        danger: {
          DEFAULT: "var(--bf-danger)",
          light: "var(--bf-danger-light)",
        },
        warning: {
          DEFAULT: "var(--bf-warning)",
          light: "var(--bf-warning-light)",
        },
        success: {
          DEFAULT: "var(--bf-success)",
          light: "var(--bf-success-light)",
        },
        // Neutrals
        neutral: {
          50: "var(--bf-neutral-50)",
          200: "var(--bf-neutral-200)",
          500: "var(--bf-neutral-500)",
          900: "var(--bf-neutral-900)",
        },
      },
      fontFamily: {
        sans: ["var(--bf-font-sans)", "system-ui", "sans-serif"],
        mono: ["var(--bf-font-mono)", "ui-monospace", "monospace"],
      },
      fontSize: {
        // DESIGN.md §4 typography scale
        h1: ["28px", { lineHeight: "1.2", fontWeight: "700" }],
        h2: ["22px", { lineHeight: "1.3", fontWeight: "600" }],
        h3: ["18px", { lineHeight: "1.35", fontWeight: "600" }],
        h4: ["15px", { lineHeight: "1.4", fontWeight: "500" }],
        body: ["15px", { lineHeight: "1.6", fontWeight: "400" }],
        "body-sm": ["13px", { lineHeight: "1.5", fontWeight: "400" }],
        label: ["12px", { lineHeight: "1.4", fontWeight: "500" }],
        code: ["13px", { lineHeight: "1.6", fontWeight: "400" }],
        metric: ["32px", { lineHeight: "1.0", fontWeight: "700" }],
      },
      spacing: {
        // 8px base unit
        "1u": "8px",
        "2u": "16px",
        "3u": "24px",
        "4u": "32px",
        "6u": "48px",
        "8u": "64px",
      },
      boxShadow: {
        card: "0 1px 2px 0 rgb(15 23 42 / 0.04), 0 1px 3px 0 rgb(15 23 42 / 0.06)",
        drawer: "0 16px 40px -12px rgb(15 23 42 / 0.25)",
      },
      transitionDuration: {
        DEFAULT: "150ms",
      },
    },
  },
  plugins: [],
};

export default config;
