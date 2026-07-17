-- =============================================================================
-- Migration: 003_production_gaps.sql
-- Adds: outbox, auth, audit, reconciliation schemas
-- =============================================================================

-- ---------------------------------------------------------------------------
-- OUTBOX — Transactional outbox for guaranteed Kafka delivery
-- Every event written here in the same DB transaction as the business operation.
-- Background worker reads and publishes to Kafka, then deletes rows.
-- ---------------------------------------------------------------------------
CREATE SCHEMA IF NOT EXISTS outbox;

CREATE TABLE outbox.pending_events (
    id                  UUID            PRIMARY KEY DEFAULT gen_random_uuid(),
    aggregate_id        VARCHAR(200)    NOT NULL,
    event_type          VARCHAR(100)    NOT NULL,
    topic               VARCHAR(200)    NOT NULL,
    payload             JSONB           NOT NULL,
    attempt_count       INT             NOT NULL DEFAULT 0,
    last_attempted_at   TIMESTAMPTZ,
    created_at          TIMESTAMPTZ     NOT NULL DEFAULT NOW()
);

-- Index for the worker's polling query — ORDER BY created_at, skip locked
CREATE INDEX idx_outbox_created_at ON outbox.pending_events(created_at ASC);
-- Index for dead-letter monitoring — events with many failed attempts
CREATE INDEX idx_outbox_attempts   ON outbox.pending_events(attempt_count DESC);

COMMENT ON TABLE outbox.pending_events IS
    'Transactional outbox. Rows are inserted in the same DB transaction as the business '
    'operation. Background worker publishes to Kafka and deletes rows. Never delete manually.';

-- ---------------------------------------------------------------------------
-- AUTH — API client credentials
-- Stores hashed client secrets for the /auth/token endpoint.
-- ---------------------------------------------------------------------------
CREATE SCHEMA IF NOT EXISTS auth;

-- Enable pgcrypto for password hashing
CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE auth.api_clients (
    id                  UUID            PRIMARY KEY DEFAULT gen_random_uuid(),
    client_id           VARCHAR(100)    NOT NULL UNIQUE,
    client_secret_hash  TEXT            NOT NULL,   -- crypt(secret, gen_salt('bf')) — bcrypt
    role                VARCHAR(20)     NOT NULL DEFAULT 'operator'
                            CHECK (role IN ('admin', 'operator', 'viewer', 'system')),
    description         TEXT,
    is_active           BOOLEAN         NOT NULL DEFAULT TRUE,
    last_used_at        TIMESTAMPTZ,
    created_at          TIMESTAMPTZ     NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ     NOT NULL DEFAULT NOW()
);

-- Seed demo API clients (secrets are 'demo_admin_secret' and 'demo_operator_secret')
-- In production, generate these with a proper secret manager.
INSERT INTO auth.api_clients (client_id, client_secret_hash, role, description)
VALUES
    ('cbs-admin',    crypt('demo_admin_secret',    gen_salt('bf')), 'admin',    'Demo admin client'),
    ('cbs-operator', crypt('demo_operator_secret', gen_salt('bf')), 'operator', 'Demo operator client'),
    ('cbs-viewer',   crypt('demo_viewer_secret',   gen_salt('bf')), 'viewer',   'Demo read-only client')
ON CONFLICT DO NOTHING;

-- ---------------------------------------------------------------------------
-- AUDIT — Immutable audit log
-- Append-only. Never UPDATE or DELETE. Partitioned by month for query performance.
-- ---------------------------------------------------------------------------
CREATE SCHEMA IF NOT EXISTS audit;

CREATE TABLE audit.log (
    id              UUID            NOT NULL DEFAULT gen_random_uuid(),
    caller_id       VARCHAR(200),               -- subject from JWT
    caller_role     VARCHAR(50),
    action          VARCHAR(200)    NOT NULL,   -- e.g. "PostTransfer", "CreateCustomer"
    resource_type   VARCHAR(100),              -- e.g. "transaction", "customer"
    resource_id     VARCHAR(200),              -- the UUID of the affected resource
    request_id      VARCHAR(200),              -- X-Request-ID header value
    ip_address      VARCHAR(100),
    user_agent      TEXT,
    outcome         VARCHAR(20)     NOT NULL DEFAULT 'success'
                        CHECK (outcome IN ('success', 'failure')),
    error_code      VARCHAR(100),
    details         JSONB,
    occurred_at     TIMESTAMPTZ     NOT NULL DEFAULT NOW()
) PARTITION BY RANGE (occurred_at);

-- Create initial monthly partitions (current month + 12 months ahead)
CREATE TABLE audit.log_2026_01 PARTITION OF audit.log
    FOR VALUES FROM ('2026-01-01') TO ('2026-02-01');
CREATE TABLE audit.log_2026_02 PARTITION OF audit.log
    FOR VALUES FROM ('2026-02-01') TO ('2026-03-01');
CREATE TABLE audit.log_2026_03 PARTITION OF audit.log
    FOR VALUES FROM ('2026-03-01') TO ('2026-04-01');
CREATE TABLE audit.log_2026_04 PARTITION OF audit.log
    FOR VALUES FROM ('2026-04-01') TO ('2026-05-01');
CREATE TABLE audit.log_2026_05 PARTITION OF audit.log
    FOR VALUES FROM ('2026-05-01') TO ('2026-06-01');
CREATE TABLE audit.log_2026_06 PARTITION OF audit.log
    FOR VALUES FROM ('2026-06-01') TO ('2026-07-01');
CREATE TABLE audit.log_2026_07 PARTITION OF audit.log
    FOR VALUES FROM ('2026-07-01') TO ('2026-08-01');
CREATE TABLE audit.log_2026_08 PARTITION OF audit.log
    FOR VALUES FROM ('2026-08-01') TO ('2026-09-01');
CREATE TABLE audit.log_2026_09 PARTITION OF audit.log
    FOR VALUES FROM ('2026-09-01') TO ('2026-10-01');
CREATE TABLE audit.log_2026_10 PARTITION OF audit.log
    FOR VALUES FROM ('2026-10-01') TO ('2026-11-01');
CREATE TABLE audit.log_2026_11 PARTITION OF audit.log
    FOR VALUES FROM ('2026-11-01') TO ('2026-12-01');
CREATE TABLE audit.log_2026_12 PARTITION OF audit.log
    FOR VALUES FROM ('2026-12-01') TO ('2027-01-01');
CREATE TABLE audit.log_2027_01 PARTITION OF audit.log
    FOR VALUES FROM ('2027-01-01') TO ('2027-02-01');

-- Indexes on each partition are created automatically with partitioned indexes
CREATE INDEX idx_audit_log_caller     ON audit.log(caller_id, occurred_at DESC);
CREATE INDEX idx_audit_log_resource   ON audit.log(resource_type, resource_id, occurred_at DESC);
CREATE INDEX idx_audit_log_action     ON audit.log(action, occurred_at DESC);
CREATE INDEX idx_audit_log_outcome    ON audit.log(outcome, occurred_at DESC);

COMMENT ON TABLE audit.log IS
    'Immutable audit log. NEVER UPDATE OR DELETE. Partitioned monthly. '
    'New partitions must be created each month via a scheduled job.';

-- ---------------------------------------------------------------------------
-- RECONCILIATION — Tracks automated ledger drift detection runs
-- ---------------------------------------------------------------------------
CREATE SCHEMA IF NOT EXISTS reconciliation;

CREATE TABLE reconciliation.runs (
    id                  UUID            PRIMARY KEY DEFAULT gen_random_uuid(),
    run_type            VARCHAR(50)     NOT NULL
                            CHECK (run_type IN ('TRIAL_BALANCE', 'ENTRY_SETTLEMENT', 'PROJECTION_DRIFT')),
    status              VARCHAR(20)     NOT NULL
                            CHECK (status IN ('RUNNING', 'PASSED', 'FAILED', 'ERROR')),
    total_debits_kobo   BIGINT,
    total_credits_kobo  BIGINT,
    difference_kobo     BIGINT,         -- must always be 0 for TRIAL_BALANCE runs
    discrepancies       JSONB,          -- details of any mismatches found
    started_at          TIMESTAMPTZ     NOT NULL DEFAULT NOW(),
    completed_at        TIMESTAMPTZ,
    duration_ms         INT,
    notes               TEXT
);

CREATE INDEX idx_recon_runs_type   ON reconciliation.runs(run_type, started_at DESC);
CREATE INDEX idx_recon_runs_status ON reconciliation.runs(status, started_at DESC);

COMMENT ON TABLE reconciliation.runs IS
    'Records each reconciliation run. If difference_kobo is ever non-zero '
    'on a TRIAL_BALANCE run, a critical alert must fire immediately.';

-- ---------------------------------------------------------------------------
-- ROW-LEVEL SECURITY POLICIES
-- Now that auth.api_clients exists, we can define real RLS policies.
-- The cbs_service role is the application database user.
-- ---------------------------------------------------------------------------

-- Create the application role if it doesn't exist
DO $$
BEGIN
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'cbs_service') THEN
        CREATE ROLE cbs_service LOGIN PASSWORD 'cbs_secret';
    END IF;
END $$;

-- Grant schema usage
GRANT USAGE ON SCHEMA identity, accounts, products, ledger, transactions, payments,
              system_accts, outbox, audit, reconciliation TO cbs_service;

-- Grant table permissions
GRANT SELECT, INSERT, UPDATE ON ALL TABLES IN SCHEMA identity TO cbs_service;
GRANT SELECT, INSERT, UPDATE ON ALL TABLES IN SCHEMA accounts TO cbs_service;
GRANT SELECT, INSERT, UPDATE ON ALL TABLES IN SCHEMA products TO cbs_service;
GRANT SELECT, INSERT        ON TABLE ledger.entries TO cbs_service;          -- INSERT only, no UPDATE
GRANT SELECT                ON ALL TABLES IN SCHEMA ledger TO cbs_service;
GRANT SELECT, INSERT, UPDATE ON ALL TABLES IN SCHEMA transactions TO cbs_service;
GRANT SELECT, INSERT, UPDATE ON ALL TABLES IN SCHEMA payments TO cbs_service;
GRANT SELECT, INSERT, UPDATE ON ALL TABLES IN SCHEMA system_accts TO cbs_service;
GRANT SELECT, INSERT, DELETE ON TABLE outbox.pending_events TO cbs_service;  -- worker needs DELETE
GRANT SELECT, INSERT        ON TABLE audit.log TO cbs_service;               -- INSERT only, no UPDATE/DELETE
GRANT SELECT, INSERT, UPDATE ON ALL TABLES IN SCHEMA reconciliation TO cbs_service;
GRANT SELECT                ON TABLE auth.api_clients TO cbs_service;

-- Grant sequence permissions
GRANT USAGE ON ALL SEQUENCES IN SCHEMA identity TO cbs_service;
GRANT USAGE ON ALL SEQUENCES IN SCHEMA accounts TO cbs_service;
GRANT USAGE ON ALL SEQUENCES IN SCHEMA outbox TO cbs_service;

-- RLS policies — cbs_service bypasses RLS (it enforces application-level auth)
ALTER TABLE identity.customers         FORCE ROW LEVEL SECURITY;
ALTER TABLE accounts.accounts          FORCE ROW LEVEL SECURITY;
ALTER TABLE transactions.transactions  FORCE ROW LEVEL SECURITY;
ALTER TABLE ledger.entries             FORCE ROW LEVEL SECURITY;
ALTER TABLE payments.payments          FORCE ROW LEVEL SECURITY;

-- Allow cbs_service full access (application enforces auth at the API layer)
CREATE POLICY cbs_service_customers    ON identity.customers        TO cbs_service USING (true) WITH CHECK (true);
CREATE POLICY cbs_service_accounts     ON accounts.accounts         TO cbs_service USING (true) WITH CHECK (true);
CREATE POLICY cbs_service_transactions ON transactions.transactions  TO cbs_service USING (true) WITH CHECK (true);
CREATE POLICY cbs_service_entries      ON ledger.entries            TO cbs_service USING (true) WITH CHECK (true);
CREATE POLICY cbs_service_payments     ON payments.payments         TO cbs_service USING (true) WITH CHECK (true);
