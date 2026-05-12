# Design Document: Real-Time Bias Firewall

---

## 1. Design Overview

**Design Philosophy**
- Style: **Professional-minimal with high-stakes clarity** — think Bloomberg Terminal meets Stripe Dashboard. Data-dense but never cluttered. Every pixel earns its place.
- Design mantra: *"Trust through transparency — every decision, visible and accountable."*

**Target User Experience**

| Persona | How They Should Feel | Primary Emotion |
|---|---|---|
| Priya (ML Engineer) | In control, unblocked, informed | **Confidence** — "I can see exactly what's happening and act on it fast" |
| Marcus (CCO) | Protected, prepared, authoritative | **Trust** — "I can demonstrate compliance without asking engineering for help" |

- **Priya's journey:** Fast integration → quiet background operation → precise signal when something needs attention. Zero noise, high fidelity.
- **Marcus's journey:** Login → instant health snapshot → drill into what matters → export and done. No technical translation required.

**Brand Personality**
- **Tone and voice:** Authoritative but not cold. Direct, precise, never alarmist. Uses plain language ("This decision was blocked" not "A fairness violation event was triggered").
- **Visual personality:** Deep navy + electric amber. High contrast. Serious energy — this is compliance infrastructure, not a consumer app. Confidence-inspiring, not anxiety-inducing.

---

## 2. Key Screens

---

### Screen 1: Dashboard (Home)

**Purpose:** Give both personas an at-a-glance health snapshot of the bias firewall across all active pipelines. Primary landing after login.

**Key Elements:**
- Top KPI bar (decisions today, blocked %, review queue depth, pipeline status)
- Real-time activity feed (last 50 decisions, color-coded by verdict)
- Blocked decisions trend chart (7d / 30d / 90d toggle)
- Open review queue widget with unresolved count
- Pipeline status cards (one per integration)

```
┌─────────────────────────────────────────────────────────────────────┐
│  🔵 BiasFirewall     [Dashboard] [Queue] [Audit Log] [Settings]  👤 │
├─────────────────────────────────────────────────────────────────────┤
│                                                                     │
│  ┌──────────────┐  ┌──────────────┐  ┌──────────────┐  ┌────────┐  │
│  │ 847,231      │  │ 0.8%         │  │ 12           │  │ 3/3 ✓  │  │
│  │ Decisions    │  │ Block Rate   │  │ In Review    │  │ Pipelines│ │
│  │ Today        │  │ (↓ vs avg)   │  │ Queue        │  │ Active │  │
│  └──────────────┘  └──────────────┘  └──────────────┘  └────────┘  │
│                                                                     │
│  ┌─────────────────────────────────┐  ┌──────────────────────────┐  │
│  │  Blocked Decisions (30d)        │  │  Open Review Queue       │  │
│  │                                 │  │                          │  │
│  │  ████▃▂▅▇▆▄▂▃▅▇▄▃▂▅            │  │  #2341  Hiring  3h ago   │  │
│  │                            ···  │  │  #2340  Lending 5h ago   │  │
│  │  [7d] [30d] [90d]               │  │  #2338  Hiring  6h ago   │  │
│  └─────────────────────────────────┘  │  + 9 more  [View All →] │  │
│                                       └──────────────────────────┘  │
│  ┌─────────────────────────────────────────────────────────────────┐ │
│  │  Live Decision Feed                              [Pause] [↓CSV]│ │
│  │  ● ALLOW  Hiring Pipeline · 847ms ago                          │ │
│  │  🔴 BLOCK  Lending Pipeline · 2.1s ago  · Gender · Disp. Impact│ │
│  │  ● ALLOW  Healthcare Triage · 2.4s ago                        │ │
│  │  🟡 REVIEW Hiring Pipeline · 3.1s ago  · Race · Dem. Parity   │ │
│  └─────────────────────────────────────────────────────────────────┘ │
└─────────────────────────────────────────────────────────────────────┘
```

**Responsive Notes:**
- Desktop: 4-column KPI bar, side-by-side chart + queue
- Tablet: 2×2 KPI grid, stacked chart/queue
- Mobile: Single KPI carousel (swipeable), stacked sections

---

### Screen 2: Decision Intercept Detail

**Purpose:** The highest-stakes view. Engineer or reviewer examines a single blocked/flagged decision — full context, rule violated, decision payload, and take action (approve/reject/escalate).

**Key Elements:**
- Decision header with verdict badge (BLOCK / REVIEW / ALLOW)
- Fairness violation breakdown (which metric, threshold, actual value)
- Original model payload (collapsible JSON)
- Protected attribute values submitted
- Action panel: Approve / Reject / Escalate + free-text note
- Audit trail of this specific decision

```
┌─────────────────────────────────────────────────────────────────────┐
│  ← Back to Queue           Decision #2341                           │
├─────────────────────────────────────────────────────────────────────┤
│  🔴 BLOCKED                     Hiring Pipeline · 3h 12m ago       │
│  ─────────────────────────────────────────────────────────────────  │
│                                                                     │
│  ┌───────────────────────────────────────────────────────────────┐  │
│  │  Fairness Violation                                           │  │
│  │                                                               │  │
│  │  Metric:    Disparate Impact Ratio                            │  │
│  │  Attribute: Gender                                            │  │
│  │  Threshold: ≥ 0.80  (4/5ths rule)                            │  │
│  │  Actual:    0.61  ━━━━━━━━━━━━━━░░░░░░░░░  🔴                │  │
│  │                   0.0          0.8   1.0                      │  │
│  └───────────────────────────────────────────────────────────────┘  │
│                                                                     │
│  ┌─────────────────────────┐  ┌──────────────────────────────────┐  │
│  │  Decision Context       │  │  Model Output                    │  │
│  │                         │  │                                  │  │
│  │  Type:    Screening     │  │  {                               │  │
│  │  Subject: [REDACTED]    │  │    "decision": "REJECT",         │  │
│  │  Pipeline: Hiring v2.1  │  │    "confidence": 0.84,           │  │
│  │  Latency: 31ms          │  │    "score": 42.1,                │  │
│  │                         │  │    "threshold": 65               │  │
│  │  Attributes submitted:  │  │  }              [Expand Full]    │  │
│  │  • gender: F            │  └──────────────────────────────────┘  │
│  │  • age: 34              │                                        │
│  │  • zip: 10001           │                                        │
│  └─────────────────────────┘                                        │
│                                                                     │
│  ─────────────────────────────────────────────────────────────────  │
│  Reviewer Action                                                    │
│                                                                     │
│  Note (required):  ┌──────────────────────────────────────────┐    │
│                    │ Add context for audit trail...           │    │
│                    └──────────────────────────────────────────┘    │
│                                                                     │
│  [✓ Approve Decision]  [✗ Reject Decision]  [↑ Escalate]          │
│                                                                     │
└─────────────────────────────────────────────────────────────────────┘
```

**Responsive Notes:**
- Mobile: Action panel sticks to bottom of screen (fixed footer)
- Tablet+: Side-by-side context + payload; action panel inline at bottom

---

### Screen 3: Rules Configuration

**Purpose:** ML engineers configure fairness rules per pipeline and decision type — which metrics, which thresholds, which attributes to evaluate.

**Key Elements:**
- Pipeline selector
- Rule list (metric, attribute, threshold, status)
- Add/edit rule drawer (slide-in panel)
- Last-modified timestamp + deployed indicator
- "Test Rule" sandbox with sample payload input

```
┌─────────────────────────────────────────────────────────────────────┐
│  Rules Configuration            Pipeline: [Hiring Pipeline v2.1 ▾] │
├─────────────────────────────────────────────────────────────────────┤
│  [+ Add Rule]                    Last deployed: 2 hours ago  ✓      │
│                                                                     │
│  ┌──────────────────────────────────────────────────────────────┐   │
│  │ #  Metric              Attribute   Threshold  Action  Status │   │
│  ├──────────────────────────────────────────────────────────────┤   │
│  │ 1  Disparate Impact    Gender      ≥ 0.80     BLOCK   ● On  │   │
│  │ 2  Demographic Parity  Race        ≤ 0.05     REVIEW  ● On  │   │
│  │ 3  Equalized Odds      Age         ≤ 0.10     REVIEW  ○ Off │   │
│  └──────────────────────────────────────────────────────────────┘   │
│                                                                     │
│  ┌───────────────────────┐  ┌──────────────────────────────────┐    │
│  │  Test Rule Sandbox    │  │  Fallback Behavior               │    │
│  │                       │  │                                  │    │
│  │  Paste sample payload │  │  When firewall unreachable:      │    │
│  │  ┌─────────────────┐  │  │  ○ ALLOW-all (availability)      │    │
│  │  │ { "decision":.. │  │  │  ● BLOCK-all (safety) ← default  │    │
│  │  └─────────────────┘  │  │                                  │    │
│  │  [▶ Run Test]         │  │  ⚠ Requires explicit override    │    │
│  └───────────────────────┘  └──────────────────────────────────┘    │
└─────────────────────────────────────────────────────────────────────┘
```

**Add/Edit Rule (Slide-in Drawer):**
```
┌──────────────────────────────────────┐
│  Edit Rule #1                    [×] │
│  ─────────────────────────────────── │
│  Fairness Metric                     │
│  [Disparate Impact Ratio         ▾]  │
│                                      │
│  Protected Attribute                 │
│  [Gender                         ▾]  │
│                                      │
│  Threshold  [0.80]  Direction [≥ ▾]  │
│                                      │
│  Action when violated                │
│  ○ ALLOW   ○ REVIEW   ● BLOCK        │
│                                      │
│  Legal rationale (optional)          │
│  ┌──────────────────────────────┐    │
│  │ EEOC 4/5ths rule (29 CFR     │    │
│  │ §1607.4)                     │    │
│  └──────────────────────────────┘    │
│                                      │
│  [Cancel]        [Save Rule]         │
└──────────────────────────────────────┘
```

---

### Screen 4: Audit Log

**Purpose:** Compliance officers query and export full immutable decision history. Regulators ask for this.

**Key Elements:**
- Filter bar (date range, pipeline, verdict, attribute, reviewer)
- Results table (decision ID, timestamp, verdict, metric, attribute, resolution)
- Export CTA (CSV, JSON)
- Integrity indicator (cryptographic hash visible per row)

```
┌─────────────────────────────────────────────────────────────────────┐
│  Audit Log                                        [↓ Export CSV]    │
├─────────────────────────────────────────────────────────────────────┤
│  [📅 Apr 1 – Apr 28]  [Pipeline: All ▾]  [Verdict: All ▾]  [Clear] │
│                                                                     │
│  4,821,047 decisions  ·  1.2% blocked  ·  0.3% reviewed            │
│                                                                     │
│  ┌─────────────────────────────────────────────────────────────────┐ │
│  │ ID      Timestamp         Pipeline  Verdict  Attribute  Resol. │ │
│  ├─────────────────────────────────────────────────────────────────┤ │
│  │ #2341   Apr 28, 14:22:01  Hiring    BLOCK    Gender     Open   │ │
│  │ #2340   Apr 28, 14:17:44  Lending   BLOCK    Race       Reject │ │
│  │ #2338   Apr 28, 14:11:02  Hiring    REVIEW   Race       Approv │ │
│  │ #2301   Apr 28, 12:01:19  Hiring    ALLOW    —          —      │ │
│  │ ...                                                            │ │
│  └─────────────────────────────────────────────────────────────────┘ │
│                                                                     │
│  [← 1 2 3 ... 4,822 →]                        SHA-256 verified ✓   │
└─────────────────────────────────────────────────────────────────────┘
```

---

### Screen 5: Integration / Onboarding

**Purpose:** Get engineers from sign-up to first decision evaluated in < 2 hours.

**Key Elements:**
- Progress stepper (4 steps)
- API key display with copy button
- SDK install snippet (tabbed: Python / Node.js)
- Live connection indicator ("Waiting for first decision...")
- Link to full docs

```
┌─────────────────────────────────────────────────────────────────────┐
│  Get Started                                                        │
│                                                                     │
│  ① Get API Key  →  ② Install SDK  →  ③ Send First Decision  →  ④ Done │
│  ●──────────────────────●──────────────────────○──────────────────  │
│                                                                     │
│  Step 2: Install the SDK                                            │
│                                                                     │
│  [Python]  [Node.js]                                                │
│                                                                     │
│  ┌─────────────────────────────────────────────────────────────┐    │
│  │ pip install bias-firewall                                   │    │
│  │                                                             │    │
│  │ from bias_firewall import BiasFirewall                      │    │
│  │                                                             │    │
│  │ fw = BiasFirewall(api_key="bfw_live_••••••••")              │    │
│  │ result = fw.evaluate(                                       │    │
│  │   decision=model_output,                                    │    │
│  │   attributes={"gender": "F", "age": 34},                   │    │
│  │   context={"type": "hiring", "pipeline": "screening"}      │    │
│  │ )                                                           │    │
│  │ # result.verdict → "ALLOW" | "BLOCK" | "REVIEW"            │    │
│  └─────────────────────────────────────────────────────────────┘    │
│                                                   [Copy]  [Docs →]  │
│                                                                     │
│  Connection status: ⏳ Waiting for first decision...                │
│                                                                     │
└─────────────────────────────────────────────────────────────────────┘
```

---

### Screen 6: Empty State

**Purpose:** First-time user who has an API key but no integrations sending decisions yet.

```
┌─────────────────────────────────────────────────────────────────────┐
│                                                                     │
│                       ┌────────────────┐                           │
│                       │  ⬡  ⬡  ⬡      │   (abstract shield graphic)│
│                       │    SHIELD      │                           │
│                       └────────────────┘                           │
│                                                                     │
│              No decisions evaluated yet.                           │
│                                                                     │
│     Your firewall is live and ready — it's just waiting            │
│     for your first decision to come through.                       │
│                                                                     │
│                  [→ Complete Integration Setup]                     │
│                  [  View API Documentation    ]                     │
│                                                                     │
│     Estimated setup time: under 2 hours                            │
│                                                                     │
└─────────────────────────────────────────────────────────────────────┘
```

---

### Screen 7: Error State

**Purpose:** Firewall API unreachable, or pipeline misconfigured.

```
┌─────────────────────────────────────────────────────────────────────┐
│                                                                     │
│   ┌──────────────────────────────────────────────────────────────┐  │
│   │  ⚠  Pipeline Unreachable                                     │  │
│   │                                                              │  │
│   │  Hiring Pipeline has not sent a decision in 14 minutes.      │  │
│   │  Your fallback behavior is active: BLOCK-all                 │  │
│   │                                                              │  │
│   │  Possible causes:                                            │  │
│   │  • SDK circuit breaker triggered (check SDK logs)            │  │
│   │  • Network partition between your service and our API        │  │
│   │  • API key revoked or rate limit exceeded                    │  │
│   │                                                              │  │
│   │  [Check Status Page]    [View SDK Logs]    [Contact Support] │  │
│   └──────────────────────────────────────────────────────────────┘  │
│                                                                     │
└─────────────────────────────────────────────────────────────────────┘
```

---

## 3. UI Components

**Component Library**

| Component | Description | States | Usage |
|---|---|---|---|
| **Verdict Badge** | Pill-shaped label for ALLOW/BLOCK/REVIEW | allow (green), block (red), review (amber) | Decision feed, detail view, audit log |
| **Primary Button** | Filled CTA button | default, hover, active, disabled, loading | Approve, Save Rule, Export |
| **Ghost Button** | Outline CTA | default, hover, active, disabled | Secondary actions, Cancel |
| **Danger Button** | Red filled | default, hover, active | Reject Decision, Delete Rule |
| **KPI Card** | Metric + label + delta | default, alert (red border), positive (green border) | Dashboard header |
| **Decision Row** | Table row with verdict indicator | default, hover, selected, blocked (red left-border), review (amber left-border) | Decision feed, audit log |
| **Rule Row** | Editable table row for fairness rules | default, hover, active, disabled | Rules config table |
| **Drawer** | Slide-in side panel | open (right), closed | Add/edit rules |
| **Threshold Gauge** | Horizontal bar showing metric vs threshold | safe, warning, violation | Decision intercept detail |
| **Code Block** | Syntax-highlighted snippet with copy | default, copied (checkmark) | Onboarding, API docs |
| **Toast** | Notification strip | success, error, warning, info | All action feedback |
| **Empty Pane** | Illustration + CTA | — | No data states |
| **Status Dot** | Inline pipeline health indicator | green (active), amber (degraded), red (unreachable) | Dashboard pipeline cards |

**Component Specifications**

**Primary Button**
- Size: Height 40px, padding 16px horizontal; Large variant: 48px height
- Typography: Inter Medium 14px, letter-spacing 0.01em
- Colors: bg `#F59E0B` (amber), text `#0F172A` (dark navy), border none
- Hover: bg `#D97706`, transition 150ms ease
- Active: bg `#B45309`, scale(0.98)
- Disabled: bg `#E2E8F0`, text `#94A3B8`, cursor not-allowed
- Loading: spinner replaces text, width locked to prevent layout shift
- ARIA: `role="button"`, `aria-disabled` when disabled, `aria-busy` when loading

**Verdict Badge**
- Size: Height 24px, padding 8px horizontal, border-radius 12px
- Typography: Inter SemiBold 12px, uppercase, letter-spacing 0.08em
- ALLOW: bg `#DCFCE7`, text `#166534`
- BLOCK: bg `#FEE2E2`, text `#991B1B`
- REVIEW: bg `#FEF9C3`, text `#854D0E`
- ARIA: `role="status"`, `aria-label="Decision verdict: BLOCK"`

**Threshold Gauge**
- Width: 100% of container, height 8px, border-radius 4px
- Track: `#E2E8F0`; Fill: green if safe, red if violation
- Threshold marker: vertical line at threshold position, color `#0F172A`
- Accessible: includes text value below gauge, not color-only

---

## 4. Color Palette & Typography

**Color Palette**

| Role | Color Name | Hex | Usage |
|---|---|---|---|
| **Primary** | Amber | `#F59E0B` | CTAs, highlights, active states, interactive elements |
| **Primary Dark** | Amber Dark | `#D97706` | Hover on primary, text on light bg |
| **Danger** | Red | `#EF4444` | BLOCK verdict, error states, reject actions |
| **Danger Light** | Red Tint | `#FEE2E2` | BLOCK badge bg, error alert bg |
| **Warning** | Yellow | `#EAB308` | REVIEW verdict, warning toasts |
| **Warning Light** | Yellow Tint | `#FEF9C3` | REVIEW badge bg |
| **Success** | Green | `#22C55E` | ALLOW verdict, success toasts, positive delta |
| **Success Light** | Green Tint | `#DCFCE7` | ALLOW badge bg |
| **Brand Dark** | Navy 950 | `#0F172A` | Sidebar, navbar bg, headings |
| **Brand Mid** | Navy 800 | `#1E293B` | Card backgrounds (dark mode), secondary text on dark |
| **Neutral 900** | Slate | `#1E293B` | Body text |
| **Neutral 500** | Slate Mid | `#64748B` | Secondary text, helper text |
| **Neutral 200** | Slate Light | `#E2E8F0` | Borders, dividers, disabled bg |
| **Neutral 50** | Slate Pale | `#F8FAFC` | Page background |
| **White** | White | `#FFFFFF` | Card surfaces, input backgrounds |

**Typography System**

| Type | Font | Weight | Size | Line Height | Usage |
|---|---|---|---|---|---|
| **H1** | Inter | 700 | 28px | 1.2 | Page titles |
| **H2** | Inter | 600 | 22px | 1.3 | Section headers |
| **H3** | Inter | 600 | 18px | 1.35 | Card headers, subsections |
| **H4** | Inter | 500 | 15px | 1.4 | Table headers, labels |
| **Body** | Inter | 400 | 15px | 1.6 | Main content text |
| **Body Small** | Inter | 400 | 13px | 1.5 | Secondary text, timestamps |
| **Label** | Inter | 500 | 12px | 1.4 | Form labels, UI tags |
| **Code** | JetBrains Mono | 400 | 13px | 1.6 | API payloads, code blocks |
| **Metric** | Inter | 700 | 32px | 1.0 | KPI numbers |
| **Metric Sub** | Inter | 400 | 13px | 1.4 | KPI label beneath number |

**Spacing System**
- Base unit: **8px**
- Scale: 4, 8, 12, 16, 24, 32, 40, 48, 64, 80px
- Component internal padding: 16px (cards), 12px (compact rows), 24px (modals)
- Section gaps: 32px between dashboard sections, 24px between card groups
- Page margin: 32px desktop, 20px tablet, 16px mobile

---

## 5. UX Principles Applied

**Simplicity**
- **One primary action per screen:** Dashboard → "View Queue." Review detail → "Approve/Reject." Rules config → "Add Rule." Never two competing primary actions.
- **Ruthless information hierarchy:** KPI cards show numbers only — no explanatory text unless hovered. Verdict badges communicate status without a word of prose.
- **Progressive disclosure:** Raw JSON payloads are collapsed by default. Full audit trail visible only on demand. Compliance officers never see API payloads unless they go looking.

**Accessibility**
- Minimum contrast ratio: **7:1** for body text (exceeds WCAG AA, meets AAA) — this is a compliance product and it must model the standards it enforces
- Touch targets: 44×44px minimum on all interactive elements
- Keyboard navigation: full Tab/Shift-Tab support, visible `:focus-visible` ring in amber (`#F59E0B`)
- No color-only indicators: every verdict badge includes text AND color AND icon prefix (●, 🔴, 🟡)
- ARIA live regions on the decision feed so screen readers announce new blocked decisions
- Skip-to-content link at top of every page

**Responsiveness**
- Breakpoints: mobile `< 640px`, tablet `640–1024px`, desktop `≥ 1024px`
- Desktop: Fixed left sidebar (240px) + main content area
- Tablet: Collapsible sidebar (icon-only when collapsed, expandable on tap)
- Mobile: Bottom tab nav (Dashboard, Queue, Audit Log, Settings); sidebar hidden entirely
- Tables: Horizontal scroll on mobile with sticky first column (decision ID), not collapsing to cards (compliance tables need all columns)

**Feedback & Affordance**
- Every destructive action (Reject, Delete Rule) requires a confirmation modal with consequence statement: *"This decision will be rejected and logged as permanently denied. This cannot be undone."*
- Approve/Reject buttons remain disabled until the reviewer note field has at least 10 characters — enforcing accountability
- Toast duration: success 3s (auto-dismiss), error 0s (manual dismiss only — errors require acknowledgment)
- Optimistic UI on rule saves: show change immediately, revert with error toast if API call fails
- Latency-degraded flag (`latency_degraded: true`) surfaces as amber warning on decision detail, not a blocking error — communicates honestly without alarming

---

## 6. User Flow Mapping

**Happy Path: Engineer integrates and handles first blocked decision**

```
Sign Up / API Key
    ↓
Onboarding Screen (Step 1 of 4: Get API Key)
    ↓ (copy key)
Step 2: Install SDK → copy pip/npm snippet
    ↓
Step 3: Send First Decision (waiting state → live pulse when received)
    ↓ (first ALLOW received)
Step 4: Done → "You're live!" → [Go to Dashboard]
    ↓
Dashboard (healthy state: low block rate, queue empty)
    ↓ (BLOCK decision fires)
Webhook fires to engineer's endpoint
    + Dashboard live feed updates (new red row)
    + Email/Slack notification to reviewer
    ↓ (engineer clicks row in feed)
Decision Intercept Detail
    ↓ (reviews context, violation, payload)
Reviewer enters note → clicks [Approve] or [Reject]
    ↓
Confirmation modal → [Confirm]
    ↓
Success toast: "Decision #2341 rejected and logged"
    ↓
Returns to Dashboard (queue count decremented)
```

**Alternative Flows**

```
Error Path — Missing Attributes:
Engineer sends payload without gender field
    → 400 response with field error: "attributes.gender is required by active Rule #1"
    → SDK surfaces error with field details
    → Engineer adds field, re-sends
    → ALLOW/BLOCK/REVIEW returned normally

Empty State Path:
New user, no decisions sent yet
    → Dashboard shows empty state with shield graphic
    → CTA: "Complete Integration Setup"
    → Onboarding flow (Step 1 of 4)

Firewall Unreachable Path:
API call from SDK times out (> 50ms budget exceeded)
    → SDK returns REVIEW verdict with latency_degraded flag
    → Decision routed to review queue automatically
    → Engineer receives webhook with degraded flag
    → Dashboard shows amber "Degraded" status on pipeline card
    → Alert fires to compliance admin if SLA threshold exceeded

Queue Backlog SLA Breach:
12+ decisions in queue, oldest > 4 hours
    → Compliance admin receives escalation email
    → Dashboard KPI card "In Review Queue" turns red
    → Unresolved items visually flagged with 🔴 age indicator
```

---

## 7. Mobile vs. Web Considerations

**Mobile (< 640px)**

| Element | Desktop | Mobile |
|---|---|---|
| Navigation | Fixed left sidebar | Bottom tab bar (5 tabs max) |
| Dashboard KPIs | 4 columns | 2×2 grid, then swipeable |
| Decision feed | Inline table with all columns | Card-style rows, swipe-to-review |
| Audit log table | Full table, horizontal scroll | Horizontal scroll + sticky ID column |
| Add rule | Slide-in drawer (right) | Full-screen bottom sheet |
| Decision detail | Side-by-side layout | Stacked, action panel pinned to bottom |
| Code blocks | Full width | Horizontal scroll, no wrapping |
| Buttons | Inline CTA | Full-width in forms, inline in tables |

**Web/Desktop**

- Sidebar navigation: persistent 240px left sidebar with icon + label
- Sidebar items: Dashboard, Review Queue, Audit Log, Rules Config, API Keys, Settings, Docs (external)
- Hover states throughout: row hover (`#F8FAFC` bg), button hover (color deepens), badge hover (tooltip with full metric name)
- Keyboard shortcuts: `R` to focus review queue, `A` to approve focused decision, `X` to reject, `E` to escalate, `?` to open shortcut reference
- Multi-column layouts: dashboard 2-up, decision detail 2-up (context + payload side by side)

**Specific Breakpoint Notes**

- **Mobile (< 640px):** Bottom nav, full-width inputs, swipe gestures on decision cards, bottom sheet drawers, no hover states
- **Tablet (640–1024px):** Collapsible icon sidebar, 2-column dashboard, drawer still slides in from right (40% width), tables scroll horizontally
- **Desktop (≥ 1024px):** Full sidebar, 4-column KPIs, side-by-side layouts, hover states active, keyboard shortcuts active

---

## 8. Improvements Over Inspiration

**What We're Learning From (Stripe Dashboard + Datadog)**

1. **Stripe's API key onboarding:** Clear, linear, copy-paste-ready. We adopt the exact same pattern — API key in a masked input field with one-click copy, SDK snippet with tabbed language selector.
2. **Datadog's live event feed:** High-density, color-coded, pauseable. We adopt the same architecture for the live decision feed — engineers feel at home immediately.
3. **Stripe's destructive action confirmation copy:** Specific, consequence-forward ("This will permanently delete..."). We adopt this verbatim in Reject and Delete Rule flows.

**What We'll Do Better**

1. **Compliance-first, not developer-first hierarchy:** Stripe and Datadog are built for engineers. We dual-track the UX — the same data is legible to a CCO who needs a policy narrative as it is to an engineer who needs a JSON payload. The compliance layer is not an afterthought tab; it's a first-class view with different information architecture.
2. **Fairness metric explainability built into the UI:** When a violation is flagged, we show not just the metric value and threshold, but a plain-English explanation of what the metric means and why it matters — inline, not buried in docs. Regulators don't know what "equalized odds difference" means; our UI closes that gap.
3. **Accountability as a design primitive:** The requirement for a reviewer note before approving/rejecting is a deliberate design constraint, not a nice-to-have. Most review tools treat the approval button as a pure action. We build a governance audit trail into the interaction design itself.

---

## Design Handoff Checklist

**For Developers**

- [ ] Figma file with component library, screen designs, and auto-layout frames
- [ ] CSS custom properties (design tokens):
  - `--color-primary: #F59E0B`
  - `--color-danger: #EF4444`
  - `--color-brand-dark: #0F172A`
  - `--color-bg: #F8FAFC`
  - `--font-sans: 'Inter', system-ui, sans-serif`
  - `--font-mono: 'JetBrains Mono', monospace`
  - `--radius-sm: 6px` / `--radius-md: 10px` / `--radius-lg: 16px`
- [ ] Typography scale as CSS variables
- [ ] Spacing scale as CSS variables (--space-1 through --space-10)
- [ ] Component specs: all states, dimensions, interactions
- [ ] Responsive breakpoints: 640px, 1024px
- [ ] Icon library: Lucide Icons (open source, consistent weight)
- [ ] Asset exports: logo SVG (light/dark), empty state illustration SVG

**For QA**

- [ ] Verdict badges display correct color + text + icon for all three states
- [ ] Approve/Reject buttons disabled until note field ≥ 10 chars
- [ ] Confirmation modal appears before Reject/Escalate — not Approve (lower-risk)
- [ ] Threshold gauge renders correctly at edge values (0.0, exactly at threshold, 1.0)
- [ ] Responsive: sidebar hidden on mobile, bottom nav appears
- [ ] Audit log table: ID column stays sticky on mobile horizontal scroll
- [ ] Live feed: new rows animate in from top without layout shift
- [ ] Error toast does not auto-dismiss; success toast dismisses at 3s
- [ ] Code blocks: copy button changes to checkmark for 2s after click
- [ ] All interactive elements: visible focus ring on keyboard navigation

**Unresolved Design Questions**

1. **Dark mode:** Given the navy brand palette, dark mode is natural and likely expected by ML engineers. Scoped to v2 unless design partners request early — requires full token audit to implement correctly.
2. **Animation timing:** Suggest `150ms ease` for micro-interactions (button hover, state changes) and `250ms ease-out` for panels/drawers. Needs motion design review — some reviewers may be sensitive to motion (prefers-reduced-motion must be respected).
3. **Internationalization:** EU AI Act relevance means EU customers are likely early adopters. RTL not required (no Arabic/Hebrew target market at launch), but text expansion (German, French) can add 30–40% string length — all UI strings should avoid fixed-width containers with truncation.
4. **Offline / degraded state UX:** When the customer's own connection is offline (not the firewall's), the dashboard should show a clear banner distinguishing *their* network issue from *our* API being down. Needs copy and visual treatment.
5. **Notification preferences:** Where does the compliance officer configure *how* they receive review queue alerts — email, Slack, PagerDuty? A notification settings screen is unspecced; needs a dedicated design pass before MVP.