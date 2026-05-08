# Bias Firewall — Dashboard

Next.js 14 (App Router) dashboard for the Bias Firewall control plane.

## Stack

- Next.js 14, React 18, TypeScript (strict)
- Tailwind CSS, design tokens in `src/app/globals.css` (mirrors `DESIGN.md` §4)
- Clerk for authentication (frontend + middleware route protection)
- tRPC + TanStack Query for typed end-to-end API calls
- Radix UI primitives for accessibility-grade Dialog and Toast

## Run

```bash
cd dashboard
cp .env.example .env.local      # fill in Clerk keys + API URL
npm install
npm run dev
```

## Layout (`AppShell`)

| Breakpoint | Treatment |
|---|---|
| `< 640px` | Bottom tab nav, sidebar hidden |
| `640–1024px` | Icon-only collapsed sidebar |
| `≥ 1024px` | Full 240px sidebar |

## Phase 5 scope

Foundation only — empty-state home, design tokens, base UI primitives
(`Button`, `VerdictBadge`, toast `useToast`, `KpiCard`, `ThresholdGauge`,
`CodeBlock`, `Drawer`), and the responsive shell. Feature screens (Rules,
Queue, Decision Detail, Audit Log) ship in Phase 6.
