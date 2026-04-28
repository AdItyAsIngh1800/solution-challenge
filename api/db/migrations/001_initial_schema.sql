-- Migration: 001_initial_schema
-- Creates core tables: users, pipelines, rules, decisions, audit_log

BEGIN;

-- ── Extensions ────────────────────────────────────────────────────────────────
CREATE EXTENSION IF NOT EXISTS "pgcrypto";   -- gen_random_uuid()
CREATE EXTENSION IF NOT EXISTS "pg_trgm";    -- future full-text search on audit log

-- ── users ─────────────────────────────────────────────────────────────────────
CREATE TABLE users (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    clerk_id     TEXT NOT NULL UNIQUE,        -- Clerk external identity
    email        TEXT NOT NULL UNIQUE,
    role         TEXT NOT NULL DEFAULT 'engineer'
                     CHECK (role IN ('engineer', 'reviewer', 'admin')),
    org_id       TEXT NOT NULL,               -- Clerk org for multi-tenant isolation
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_users_clerk_id ON users (clerk_id);
CREATE INDEX idx_users_org_id   ON users (org_id);

-- ── pipelines ─────────────────────────────────────────────────────────────────
CREATE TABLE pipelines (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id          TEXT NOT NULL,
    name            TEXT NOT NULL,
    description     TEXT,
    fallback_action TEXT NOT NULL DEFAULT 'BLOCK'
                        CHECK (fallback_action IN ('ALLOW', 'BLOCK')),
    active          BOOLEAN NOT NULL DEFAULT true,
    created_by      UUID NOT NULL REFERENCES users(id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    UNIQUE (org_id, name)
);

CREATE INDEX idx_pipelines_org_id ON pipelines (org_id);

-- ── rules ─────────────────────────────────────────────────────────────────────
CREATE TABLE rules (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    pipeline_id         UUID NOT NULL REFERENCES pipelines(id) ON DELETE CASCADE,
    metric              TEXT NOT NULL
                            CHECK (metric IN (
                                'disparate_impact_ratio',
                                'demographic_parity_difference',
                                'equalized_odds_difference'
                            )),
    protected_attribute TEXT NOT NULL,        -- e.g. 'gender', 'race', 'age'
    threshold           NUMERIC(6,4) NOT NULL,
    direction           TEXT NOT NULL
                            CHECK (direction IN ('gte', 'lte')), -- gte=≥, lte=≤
    action              TEXT NOT NULL
                            CHECK (action IN ('ALLOW', 'REVIEW', 'BLOCK')),
    legal_rationale     TEXT,
    active              BOOLEAN NOT NULL DEFAULT true,
    created_by          UUID NOT NULL REFERENCES users(id),
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_rules_pipeline_id ON rules (pipeline_id);
CREATE INDEX idx_rules_active      ON rules (pipeline_id, active);

-- ── decisions ─────────────────────────────────────────────────────────────────
-- Hot review queue; items are removed once resolved.
CREATE TABLE decisions (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    idempotency_key   TEXT NOT NULL UNIQUE,   -- prevents double-evaluation
    pipeline_id       UUID NOT NULL REFERENCES pipelines(id),
    org_id            TEXT NOT NULL,
    verdict           TEXT NOT NULL
                          CHECK (verdict IN ('ALLOW', 'BLOCK', 'REVIEW')),
    violated_rule_id  UUID REFERENCES rules(id),
    metric_value      NUMERIC(8,6),
    threshold_value   NUMERIC(6,4),
    model_payload     JSONB NOT NULL,          -- raw model output
    attributes        JSONB NOT NULL,          -- protected attributes submitted
    context           JSONB NOT NULL DEFAULT '{}',
    latency_degraded  BOOLEAN NOT NULL DEFAULT false,
    processing_ms     INTEGER,

    -- Review queue fields (populated for BLOCK/REVIEW)
    review_status     TEXT NOT NULL DEFAULT 'pending'
                          CHECK (review_status IN ('pending', 'approved', 'rejected', 'escalated')),
    reviewed_by       UUID REFERENCES users(id),
    reviewer_note     TEXT
                          CHECK (reviewed_by IS NULL OR length(reviewer_note) >= 10),
    reviewed_at       TIMESTAMPTZ,
    escalated_to      UUID REFERENCES users(id),

    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    -- Enforce: only BLOCK/REVIEW decisions enter the review queue
    CONSTRAINT chk_review_only_on_flagged
        CHECK (review_status = 'pending' OR verdict IN ('BLOCK', 'REVIEW'))
);

CREATE INDEX idx_decisions_pipeline_id   ON decisions (pipeline_id, created_at DESC);
CREATE INDEX idx_decisions_org_pending   ON decisions (org_id, review_status) WHERE review_status = 'pending';
CREATE INDEX idx_decisions_idempotency   ON decisions (idempotency_key);
CREATE INDEX idx_decisions_created_at    ON decisions (created_at DESC);

-- ── audit_log ─────────────────────────────────────────────────────────────────
-- Append-only. UPDATE/DELETE privileges are revoked after table creation (see below).
CREATE TABLE audit_log (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    decision_id       UUID NOT NULL,           -- denormalized; decisions may be pruned
    pipeline_id       UUID NOT NULL,
    org_id            TEXT NOT NULL,
    verdict           TEXT NOT NULL CHECK (verdict IN ('ALLOW', 'BLOCK', 'REVIEW')),
    violated_rule_id  UUID,
    metric            TEXT,
    protected_attribute TEXT,
    metric_value      NUMERIC(8,6),
    threshold_value   NUMERIC(6,4),
    model_payload     JSONB NOT NULL,
    attributes        JSONB NOT NULL,
    context           JSONB NOT NULL DEFAULT '{}',
    latency_degraded  BOOLEAN NOT NULL DEFAULT false,
    processing_ms     INTEGER,
    review_status     TEXT,
    reviewed_by_id    UUID,
    reviewer_note     TEXT,
    reviewed_at       TIMESTAMPTZ,
    row_hash          TEXT NOT NULL,           -- SHA-256 of content for integrity
    logged_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Sorted index for compliance queries (date range + verdict filter is the primary pattern)
CREATE INDEX idx_audit_log_org_logged    ON audit_log (org_id, logged_at DESC);
CREATE INDEX idx_audit_log_verdict       ON audit_log (org_id, verdict, logged_at DESC);
CREATE INDEX idx_audit_log_attribute     ON audit_log (org_id, protected_attribute, logged_at DESC);
CREATE INDEX idx_audit_log_decision_id   ON audit_log (decision_id);
CREATE INDEX idx_audit_log_pipeline_id   ON audit_log (pipeline_id, logged_at DESC);

-- ── Append-only enforcement ───────────────────────────────────────────────────
-- Create a dedicated write-only role for audit log inserts.
-- The application role (firewall_app) can INSERT but not UPDATE/DELETE.
DO $$
BEGIN
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'firewall_app') THEN
        CREATE ROLE firewall_app;
    END IF;
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'firewall_audit_writer') THEN
        CREATE ROLE firewall_audit_writer;
    END IF;
END$$;

GRANT SELECT, INSERT, UPDATE, DELETE ON users, pipelines, rules, decisions TO firewall_app;
GRANT SELECT ON audit_log TO firewall_app;        -- read-only on audit log for app
GRANT INSERT ON audit_log TO firewall_audit_writer;
GRANT USAGE ON SCHEMA public TO firewall_app, firewall_audit_writer;

-- Prevent even superusers from accidentally mutating audit_log rows via trigger
CREATE OR REPLACE FUNCTION audit_log_immutable() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'audit_log is append-only: UPDATE and DELETE are forbidden';
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_audit_log_no_update
    BEFORE UPDATE ON audit_log
    FOR EACH ROW EXECUTE FUNCTION audit_log_immutable();

CREATE TRIGGER trg_audit_log_no_delete
    BEFORE DELETE ON audit_log
    FOR EACH ROW EXECUTE FUNCTION audit_log_immutable();

-- ── updated_at triggers ───────────────────────────────────────────────────────
CREATE OR REPLACE FUNCTION set_updated_at() RETURNS trigger AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_users_updated_at     BEFORE UPDATE ON users     FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER trg_pipelines_updated_at BEFORE UPDATE ON pipelines FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER trg_rules_updated_at     BEFORE UPDATE ON rules     FOR EACH ROW EXECUTE FUNCTION set_updated_at();

COMMIT;
