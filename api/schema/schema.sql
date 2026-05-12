CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    clerk_id TEXT UNIQUE NOT NULL,
    email TEXT NOT NULL,
    role TEXT NOT NULL DEFAULT 'user',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE pipelines (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    description TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE rules (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    pipeline_id UUID NOT NULL REFERENCES pipelines(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    metric_type TEXT NOT NULL,
    protected_attribute TEXT NOT NULL,
    threshold FLOAT NOT NULL,
    action TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE decisions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    pipeline_id UUID NOT NULL REFERENCES pipelines(id) ON DELETE CASCADE,
    verdict TEXT NOT NULL,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE audit_log (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    decision_id UUID NOT NULL REFERENCES decisions(id) ON DELETE RESTRICT,
    details JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE review_queue (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    decision_id UUID NOT NULL REFERENCES decisions(id) ON DELETE RESTRICT,
    pipeline_id UUID NOT NULL REFERENCES pipelines(id) ON DELETE CASCADE,
    status TEXT NOT NULL DEFAULT 'PENDING',
    claimed_by TEXT,
    claimed_at TIMESTAMPTZ,
    resolved_at TIMESTAMPTZ,
    resolution TEXT,
    note TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_review_queue_pending ON review_queue (created_at) WHERE status = 'PENDING';

CREATE TABLE webhook_endpoints (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    pipeline_id UUID NOT NULL REFERENCES pipelines(id) ON DELETE CASCADE,
    url TEXT NOT NULL,
    secret TEXT NOT NULL,
    active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_webhook_endpoints_pipeline_active ON webhook_endpoints (pipeline_id) WHERE active;

-- persister_overflow is the durable fallback for EvaluationEvents that
-- couldn't be enqueued onto the in-memory async channel (channel full).
-- A SOC 2 PI1.4 hedge: under sustained back-pressure the application
-- writes the event here synchronously (5ms ctx budget) before counting
-- it as dropped. cmd/persister-drain claims rows from this table and
-- replays them through the normal persister pipeline.
--
-- payload holds the JSON-encoded EvaluationEvent verbatim; the drain
-- job decodes it back into the same struct the request handler emits.
CREATE TABLE persister_overflow (
    id           UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    payload      JSONB       NOT NULL,
    attempted_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Indexed on attempted_at for FIFO replay order during drain.
CREATE INDEX idx_persister_overflow_attempted_at ON persister_overflow (attempted_at);

-- ============================================================================
-- audit_log append-only enforcement (SOC 2 PI1.4)
--
-- audit_log is the immutable record of every decision evaluated. The application
-- role can INSERT and SELECT only; UPDATE / DELETE / TRUNCATE are revoked at
-- the role-grant level. A dedicated bias_archive role (used exclusively by
-- cmd/audit-archive) is the only principal granted DELETE so >90d rows can be
-- moved to S3 Glacier.
--
-- In production, the application MUST connect as bias_app (not as the schema
-- owner, whose privileges bypass GRANT/REVOKE). The companion BEFORE triggers
-- defined alongside this block are belt-and-braces protection against an
-- accidental owner-connection.
-- ============================================================================

DO $$ BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'bias_app') THEN
        CREATE ROLE bias_app NOLOGIN;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'bias_archive') THEN
        CREATE ROLE bias_archive NOLOGIN;
    END IF;
END $$;

-- Application role: full RW on operational tables, INSERT-only on audit_log.
GRANT SELECT, INSERT, UPDATE, DELETE ON
    users, pipelines, rules, decisions, review_queue, webhook_endpoints
TO bias_app;
GRANT SELECT, INSERT ON audit_log TO bias_app;
GRANT USAGE ON SCHEMA public TO bias_app;

-- Archive role: read + delete on audit_log only.
GRANT SELECT, DELETE ON audit_log TO bias_archive;
GRANT USAGE ON SCHEMA public TO bias_archive;

-- Nail it shut for everyone else.
REVOKE UPDATE, DELETE, TRUNCATE ON audit_log FROM PUBLIC;

-- Belt-and-braces immutability triggers. GRANT/REVOKE alone is insufficient
-- because a Postgres table owner (or a superuser) bypasses all privilege
-- checks. The BEFORE triggers below still fire for owners and superusers —
-- the only escape is SESSION_REPLICATION_ROLE = replica or an explicit
-- ALTER TABLE ... DISABLE TRIGGER ALL, neither of which the application
-- runtime should ever issue. The DELETE trigger allows the bias_archive
-- role through so cmd/audit-archive can still move >90d rows to Glacier.

CREATE OR REPLACE FUNCTION audit_log_immutable() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'audit_log is append-only (current_user=%, op=%)',
        current_user, TG_OP
        USING ERRCODE = 'insufficient_privilege';
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS audit_log_no_update ON audit_log;
CREATE TRIGGER audit_log_no_update
    BEFORE UPDATE ON audit_log
    FOR EACH ROW
    EXECUTE FUNCTION audit_log_immutable();

DROP TRIGGER IF EXISTS audit_log_no_delete ON audit_log;
CREATE TRIGGER audit_log_no_delete
    BEFORE DELETE ON audit_log
    FOR EACH ROW
    WHEN (current_user <> 'bias_archive')
    EXECUTE FUNCTION audit_log_immutable();
