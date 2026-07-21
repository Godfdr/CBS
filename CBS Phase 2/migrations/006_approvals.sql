-- =============================================================================
-- Migration: 006_approvals.sql
-- Maker-checker: when a transaction exceeds the initiator's solo approval
-- ceiling (see auth.role_limits), it is queued here instead of posting
-- immediately. A checker approves or rejects it; approval executes the
-- original command through the normal transaction/payment pipeline.
-- =============================================================================

CREATE SCHEMA IF NOT EXISTS approvals;

CREATE TABLE approvals.pending_approvals (
    id                       UUID          PRIMARY KEY DEFAULT gen_random_uuid(),
    transaction_type         VARCHAR(30)   NOT NULL
                                CHECK (transaction_type IN ('TRANSFER', 'DEPOSIT', 'WITHDRAWAL', 'SEND_PAYMENT', 'RECEIVE_PAYMENT')),
    amount_kobo              BIGINT        NOT NULL CHECK (amount_kobo > 0),
    currency                 VARCHAR(3)    NOT NULL,
    command_payload          JSONB         NOT NULL,   -- serialized original command, re-executed on approval
    initiated_by             UUID          NOT NULL,
    initiator_role           VARCHAR(20)   NOT NULL,
    branch_id                UUID          REFERENCES org.branches(id),
    narration                TEXT,
    reference                VARCHAR(200),
    required_approvals       SMALLINT      NOT NULL DEFAULT 1 CHECK (required_approvals IN (1, 2)),
    status                   VARCHAR(20)   NOT NULL DEFAULT 'PENDING'
                                CHECK (status IN ('PENDING', 'APPROVED', 'REJECTED', 'FAILED')),
    resulting_transaction_id UUID,        -- populated once approved and executed
    failure_reason           TEXT,        -- populated if approved but execution failed (e.g. balance moved)
    created_at               TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    decided_at                TIMESTAMPTZ
);

COMMENT ON TABLE approvals.pending_approvals IS
    'Transactions that exceeded the initiator solo ceiling. required_approvals is 2 '
    '(dual control) when amount_kobo exceeds the branch_manager solo ceiling in '
    'auth.role_limits, otherwise 1. The transaction does not exist in its own '
    'bounded context (transactions/payments) until this record is APPROVED.';

CREATE INDEX idx_pending_approvals_status      ON approvals.pending_approvals(status, created_at);
CREATE INDEX idx_pending_approvals_branch      ON approvals.pending_approvals(branch_id);
CREATE INDEX idx_pending_approvals_initiated_by ON approvals.pending_approvals(initiated_by);

CREATE TABLE approvals.approval_signoffs (
    id            UUID          PRIMARY KEY DEFAULT gen_random_uuid(),
    approval_id   UUID          NOT NULL REFERENCES approvals.pending_approvals(id),
    approver_id   UUID          NOT NULL,
    approver_role VARCHAR(20)   NOT NULL,
    decision      VARCHAR(10)   NOT NULL CHECK (decision IN ('APPROVE', 'REJECT')),
    comment       TEXT,
    decided_at    TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    UNIQUE (approval_id, approver_id)  -- one decision per approver per request — no double-voting
);

CREATE INDEX idx_approval_signoffs_approval_id ON approvals.approval_signoffs(approval_id);

COMMENT ON TABLE approvals.approval_signoffs IS
    'One row per checker decision. A single REJECT immediately rejects the request. '
    'A request needing dual control (required_approvals = 2) needs two distinct '
    'APPROVE rows, from two different approver_id values, before it executes.';
