# Real-Time Bias Firewall: MVP To-Do List

This document breaks down the MVP development into sequential, atomic tasks with no overlapping dependencies, based on the PRD, Design, and Tech Stack documents.

## Phase 1: Infrastructure & Foundation (Weeks 1-2)

- [x] **Task 1.1: Repository & CI/CD Setup**
  - Initialize the Git repository.
  - Set up GitHub Actions workflows for continuous integration (linting, testing) for both Go and Next.js environments.
- [x] **Task 1.2: Infrastructure as Code (Terraform) & Managed Services**
  - Write Terraform scripts to provision AWS VPC, ECS Fargate clusters, ElastiCache Redis, and ALB across two regions (US/EU).
  - Provision and configure Supabase PostgreSQL as the primary database.
- [ ] **Task 1.3: Secrets Management**
  - Configure AWS Secrets Manager and Parameter Store for environment variables and credentials (including Supabase connection string).
- [x] **Task 1.4: Database Schema Definition (via Supabase)**
  - Define the PostgreSQL schema using Supabase migrations (tables: `users`, `pipelines`, `rules`, `decisions`, `audit_log`).
  - Configure `audit_log` table to be append-only (revoke UPDATE/DELETE privileges) and setup Row Level Security (RLS) if needed.
- [x] **Task 1.5: Database Access Layer**
  - Set up `sqlc` in Go to generate type-safe database queries from the defined SQL schema.
- [x] **Task 1.6: Go API Skeleton**
  - Initialize the Go 1.22 project with the `Chi` router.
  - Implement basic health check endpoint and application configuration loading.
- [x] **Task 1.7: Database & Cache Connections**
  - Implement PostgreSQL connection pooling and Redis connection logic in the Go application.

## Phase 2: Core Intercept API & Rules Engine (Weeks 3-4)

- [x] **Task 2.1: Authentication Middleware**
  - Integrate Clerk authentication SDK into the Go API to validate JWTs on incoming requests.
- [x] **Task 2.2: Endpoint Stubbing & Validation**
  - Create the `POST /v1/evaluate` endpoint.
  - Implement request payload validation (decision, attributes, context) using Go structs.
- [x] **Task 2.3: Idempotency Check**
  - Implement Redis-backed idempotency checking (60s key expiry) for incoming decision payloads.
- [x] **Task 2.4: Basic Rules Engine Structure**
  - Implement the in-process fairness rules engine core logic (zero I/O evaluation).
- [x] **Task 2.5: Rule Caching**
  - Implement logic to load rules from Redis into memory and handle cache invalidation upon rule updates.
- [x] **Task 2.6: Fairness Metric: Disparate Impact**
  - Implement the math and evaluation logic for the Disparate Impact Ratio metric in Go.
- [x] **Task 2.7: Fairness Metric: Demographic Parity**
  - Implement the math and evaluation logic for the Demographic Parity Difference metric in Go.
- [x] **Task 2.8: Fairness Metric: Equalized Odds**
  - Implement the math and evaluation logic for the Equalized Odds Difference metric in Go.
- [x] **Task 2.9: API Evaluation Integration**
  - Connect the `evaluate` endpoint to the rules engine to return actual `ALLOW`, `BLOCK`, or `REVIEW` verdicts.

## Phase 3: SDK Distribution (Weeks 5-6)

- [x] **Task 3.1: Python SDK Implementation**
  - Build the Python client using `httpx` and `pydantic`.
  - Implement retry logic, circuit breaking, and async support.
- [x] **Task 3.2: Python SDK Publishing**
  - Configure setup files and publish the Python SDK to PyPI.
- [x] **Task 3.3: Node.js SDK Implementation**
  - Build the Node.js client using `axios` and `zod`.
  - Implement retry logic, circuit breaking, and async support.
- [x] **Task 3.4: Node.js SDK Publishing**
  - Configure package.json and publish the Node.js SDK to npm.

## Phase 4: Async Processing & Webhooks (Weeks 7-8)

- [x] **Task 4.1: Audit Log Persistence**
  - Implement asynchronous Go routines to write every decision evaluation to the PostgreSQL `audit_log` table.
- [x] **Task 4.2: Review Queue Enqueueing**
  - Implement logic to insert `BLOCK` and `REVIEW` decisions into the PostgreSQL review queue.
- [x] **Task 4.3: Review Queue Processing**
  - Implement a Go worker using `SKIP LOCKED` to safely pull items from the review queue.
- [x] **Task 4.4: Webhook Delivery System**
  - Implement HTTP webhook delivery logic in Go for notifying customers' endpoints of blocked decisions.
- [x] **Task 4.5: External Notifications**
  - Integrate AWS SNS to fan out notifications to email and Slack for items entering the human review queue.

## Phase 5: Dashboard Frontend Foundation (Week 9)

- [x] **Task 5.1: Next.js Initialization**
  - Initialize the Next.js 14 App Router project with TypeScript, Tailwind CSS, and tRPC.
- [x] **Task 5.2: Frontend Authentication**
  - Integrate Clerk React components for dashboard login and session management.
- [x] **Task 5.3: Design System Tokens**
  - Implement CSS variables for the color palette (Navy/Amber), typography (Inter/JetBrains Mono), and spacing.
- [x] **Task 5.4: Base UI Components (Part 1)**
  - Build reusable components: Primary/Ghost/Danger Buttons, Verdict Badges, Toast notifications.
- [x] **Task 5.5: Base UI Components (Part 2)**
  - Build reusable components: KPI Cards, Threshold Gauges, Code Blocks, Drawers/Modals.
- [x] **Task 5.6: Application Layout**
  - Implement the responsive layout: fixed left sidebar for desktop, collapsible for tablet, bottom tab bar for mobile.

## Phase 6: Dashboard Core Features (Week 10)

- [x] **Task 6.1: Empty State & Onboarding Screens**
  - Build the empty state screen ("No decisions evaluated yet").
  - Build the Integration/Onboarding stepper (API keys, SDK snippets).
- [x] **Task 6.2: Rules Configuration Screen**
  - Build the UI to list active fairness rules per pipeline.
  - Implement the slide-in drawer for Adding/Editing rules with optimistic UI updates.
- [x] **Task 6.3: Dashboard Home Screen**
  - Implement the top KPI bar and the real-time, color-coded live decision feed.
- [x] **Task 6.4: Human Review Queue Screen**
  - Build the list view for pending human reviews.
- [x] **Task 6.5: Decision Intercept Detail Screen**
  - Build the detailed view showing fairness violation breakdown, model output (JSON), and submitted attributes.
- [x] **Task 6.6: Reviewer Actions**
  - Implement the Approve, Reject, and Escalate actions on the detail screen, enforcing the required >10 char note field.
  - Add destructive action confirmation modals.
- [x] **Task 6.7: Audit Log Screen**
  - Build the paginated, queryable audit log table.
- [x] **Task 6.8: Audit Log Export**
  - Implement the functionality to export the filtered audit log to CSV/JSON.

## Phase 7: Testing, Launch Prep & Compliance (Weeks 11-12)

- [x] **Task 7.1: Observability Setup**
  - Integrate Datadog APM (or OpenTelemetry) into the Go API for latency tracking.
- [x] **Task 7.2: Performance Load Testing**
  - Conduct load tests targeting 10K RPS to validate the < 50ms P99 latency SLA.
- [x] **Task 7.3: Performance Tuning**
  - Optimize Go rules engine, database pooling, or Redis caching based on load test results.
- [x] **Task 7.4: Audit Archive Job**
  - Implement automated daily export of old audit logs (>90 days) from Postgres to S3 Glacier.
- [x] **Task 7.5: Documentation**
  - Write public API documentation and SDK integration guides.
- [x] **Task 7.6: End-to-End Testing**
  - Conduct final E2E tests simulating the full flow: SDK -> Intercept API -> Rules Engine -> Webhook -> Dashboard UI.
- [x] **Task 7.7: SOC 2 Readiness Check**
  - Complete internal SOC 2 gap analysis and document system data flows for auditors.
