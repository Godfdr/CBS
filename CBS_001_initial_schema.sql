-- =============================================================================
-- CBS CORE BANKING SYSTEM — COMPLETE POSTGRESQL SCHEMA
-- =============================================================================
-- Migration: 001_initial_schema.sql
-- Description: Full schema for all 6 bounded contexts
-- Strategy: Event Sourcing + CQRS — these tables are READ PROJECTIONS only.
--           EventStoreDB is the source of truth. These tables are rebuilt
--           from events by the projection engine.
-- =============================================================================

-- ---------------------------------------------------------------------------
-- EXTENSIONS
-- ---------------------------------------------------------------------------
CREATE EXTENSION IF NOT EXISTS "uuid-ossp";      -- UUID generation
CREATE EXTENSION IF NOT EXISTS "pgcrypto";       -- gen_random_uuid()
CREATE EXTENSION IF NOT EXISTS "pg_trgm";        -- trigram indexes for search

-- ---------------------------------------------------------------------------
-- SCHEMA NAMESPACES (one per bounded context)
-- ---------------------------------------------------------------------------
CREATE SCHEMA IF NOT EXISTS identity;       -- Customer / CIF
CREATE SCHEMA IF NOT EXISTS accounts;       -- Account management
CREATE SCHEMA IF NOT EXISTS products;       -- Product catalogue
CREATE SCHEMA IF NOT EXISTS ledger;         -- Double-entry ledger
CREATE SCHEMA IF NOT EXISTS transactions;   -- Transaction orchestration
CREATE SCHEMA IF NOT EXISTS payments;       -- Payment rails
CREATE SCHEMA IF NOT EXISTS system_accts;   -- System / suspense accounts

-- ===========================================================================
-- BOUNDED CONTEXT: IDENTITY
-- Customer Information File (CIF)
-- ===========================================================================

CREATE TABLE identity.customers (
    id                  UUID            PRIMARY KEY DEFAULT gen_random_uuid(),
    cif_number          VARCHAR(20)     NOT NULL UNIQUE,    -- e.g. CIF-0000001
    customer_type       VARCHAR(20)     NOT NULL            -- INDIVIDUAL | CORPORATE
                            CHECK (customer_type IN ('INDIVIDUAL', 'CORPORATE')),

    -- Individual fields (null for corporate)
    first_name          VARCHAR(100),
    last_name           VARCHAR(100),
    middle_name         VARCHAR(100),
    date_of_birth       DATE,
    gender              VARCHAR(10)     CHECK (gender IN ('MALE', 'FEMALE', 'OTHER', NULL)),
    nationality         VARCHAR(3),                         -- ISO 3166-1 alpha-3

    -- Corporate fields (null for individual)
    company_name        VARCHAR(200),
    registration_number VARCHAR(100),
    incorporation_date  DATE,
    tax_id              VARCHAR(100),

    -- KYC
    kyc_status          VARCHAR(20)     NOT NULL DEFAULT 'PENDING'
                            CHECK (kyc_status IN ('PENDING', 'VERIFIED', 'REJECTED', 'EXPIRED', 'UNDER_REVIEW')),
    kyc_tier            SMALLINT        NOT NULL DEFAULT 1
                            CHECK (kyc_tier BETWEEN 1 AND 3),
    kyc_verified_at     TIMESTAMPTZ,
    kyc_expires_at      TIMESTAMPTZ,

    -- Status
    status              VARCHAR(20)     NOT NULL DEFAULT 'ACTIVE'
                            CHECK (status IN ('ACTIVE', 'FROZEN', 'CLOSED', 'DECEASED', 'SUSPENDED')),
    frozen_reason       TEXT,
    frozen_at           TIMESTAMPTZ,
    closed_at           TIMESTAMPTZ,
    closure_reason      TEXT,

    -- Risk
    risk_rating         VARCHAR(10)     NOT NULL DEFAULT 'LOW'
                            CHECK (risk_rating IN ('LOW', 'MEDIUM', 'HIGH', 'PROHIBITED')),
    pep_flag            BOOLEAN         NOT NULL DEFAULT FALSE,   -- politically exposed person
    sanctions_flag      BOOLEAN         NOT NULL DEFAULT FALSE,

    -- Optimistic concurrency (version from EventStoreDB stream)
    version             BIGINT          NOT NULL DEFAULT 0,
    event_stream_id     VARCHAR(200)    NOT NULL UNIQUE,   -- EventStoreDB stream name

    -- Audit
    created_at          TIMESTAMPTZ     NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ     NOT NULL DEFAULT NOW(),
    created_by          UUID,                               -- system actor or user ID
    last_event_id       UUID            NOT NULL            -- last applied event UUID
);

-- Contact information (1:many per customer)
CREATE TABLE identity.customer_contacts (
    id              UUID            PRIMARY KEY DEFAULT gen_random_uuid(),
    customer_id     UUID            NOT NULL REFERENCES identity.customers(id) ON DELETE CASCADE,
    contact_type    VARCHAR(20)     NOT NULL CHECK (contact_type IN ('EMAIL', 'PHONE', 'WHATSAPP')),
    value           VARCHAR(200)    NOT NULL,
    is_primary      BOOLEAN         NOT NULL DEFAULT FALSE,
    is_verified     BOOLEAN         NOT NULL DEFAULT FALSE,
    verified_at     TIMESTAMPTZ,
    created_at      TIMESTAMPTZ     NOT NULL DEFAULT NOW()
);

-- Addresses (1:many per customer)
CREATE TABLE identity.customer_addresses (
    id              UUID            PRIMARY KEY DEFAULT gen_random_uuid(),
    customer_id     UUID            NOT NULL REFERENCES identity.customers(id) ON DELETE CASCADE,
    address_type    VARCHAR(20)     NOT NULL CHECK (address_type IN ('HOME', 'WORK', 'REGISTERED', 'MAILING')),
    line_1          VARCHAR(200)    NOT NULL,
    line_2          VARCHAR(200),
    city            VARCHAR(100)    NOT NULL,
    state           VARCHAR(100)    NOT NULL,
    country         VARCHAR(3)      NOT NULL DEFAULT 'NGA',  -- ISO 3166-1 alpha-3
    postal_code     VARCHAR(20),
    is_primary      BOOLEAN         NOT NULL DEFAULT FALSE,
    created_at      TIMESTAMPTZ     NOT NULL DEFAULT NOW()
);

-- KYC documents
CREATE TABLE identity.kyc_documents (
    id              UUID            PRIMARY KEY DEFAULT gen_random_uuid(),
    customer_id     UUID            NOT NULL REFERENCES identity.customers(id) ON DELETE CASCADE,
    doc_type        VARCHAR(50)     NOT NULL
                        CHECK (doc_type IN ('NIN', 'BVN', 'PASSPORT', 'DRIVERS_LICENSE', 'VOTERS_CARD', 'CAC_CERT', 'TAX_CERT')),
    doc_number      VARCHAR(100)    NOT NULL,
    issued_by       VARCHAR(200),
    issued_date     DATE,
    expiry_date     DATE,
    verified        BOOLEAN         NOT NULL DEFAULT FALSE,
    verified_at     TIMESTAMPTZ,
    created_at      TIMESTAMPTZ     NOT NULL DEFAULT NOW(),
    UNIQUE (customer_id, doc_type)
);

-- ===========================================================================
-- BOUNDED CONTEXT: PRODUCTS
-- Product Catalogue — defines rules for all account behaviour
-- ===========================================================================

CREATE TABLE products.products (
    id                      UUID            PRIMARY KEY DEFAULT gen_random_uuid(),
    product_code            VARCHAR(30)     NOT NULL UNIQUE,    -- e.g. SAV-001
    product_name            VARCHAR(200)    NOT NULL,
    product_type            VARCHAR(30)     NOT NULL
                                CHECK (product_type IN ('SAVINGS', 'CURRENT', 'FIXED_DEPOSIT', 'LOAN', 'OVERDRAFT')),
    currency                VARCHAR(3)      NOT NULL DEFAULT 'NGN',
    description             TEXT,

    -- Eligibility
    min_kyc_tier            SMALLINT        NOT NULL DEFAULT 1,
    eligible_customer_types VARCHAR(20)[]   NOT NULL DEFAULT '{INDIVIDUAL,CORPORATE}',

    -- Balance limits
    min_opening_balance     BIGINT          NOT NULL DEFAULT 0,     -- kobo
    min_operating_balance   BIGINT          NOT NULL DEFAULT 0,     -- kobo (balance floor)
    max_balance             BIGINT,                                 -- kobo (NULL = no ceiling)

    -- Transaction limits
    daily_debit_limit       BIGINT,                                 -- kobo (NULL = no limit)
    single_txn_limit        BIGINT,                                 -- kobo (NULL = no limit)
    monthly_debit_limit     BIGINT,                                 -- kobo (NULL = no limit)

    -- Status
    status                  VARCHAR(20)     NOT NULL DEFAULT 'ACTIVE'
                                CHECK (status IN ('ACTIVE', 'INACTIVE', 'DISCONTINUED')),

    -- Concurrency
    version                 BIGINT          NOT NULL DEFAULT 0,
    event_stream_id         VARCHAR(200)    NOT NULL UNIQUE,

    created_at              TIMESTAMPTZ     NOT NULL DEFAULT NOW(),
    updated_at              TIMESTAMPTZ     NOT NULL DEFAULT NOW(),
    last_event_id           UUID            NOT NULL
);

-- Interest rules (1:many per product — different rates per tier/period)
CREATE TABLE products.interest_rules (
    id                  UUID            PRIMARY KEY DEFAULT gen_random_uuid(),
    product_id          UUID            NOT NULL REFERENCES products.products(id) ON DELETE CASCADE,
    rule_name           VARCHAR(100)    NOT NULL,
    rate_type           VARCHAR(20)     NOT NULL CHECK (rate_type IN ('FIXED', 'TIERED', 'VARIABLE')),
    annual_rate_bps     INT             NOT NULL,               -- basis points (450 = 4.50% p.a.)
    calculation_method  VARCHAR(20)     NOT NULL CHECK (calculation_method IN ('SIMPLE', 'COMPOUND')),
    accrual_frequency   VARCHAR(20)     NOT NULL CHECK (accrual_frequency IN ('DAILY', 'MONTHLY', 'QUARTERLY', 'ANNUALLY')),
    credit_frequency    VARCHAR(20)     NOT NULL CHECK (credit_frequency IN ('MONTHLY', 'QUARTERLY', 'ANNUALLY', 'AT_MATURITY')),
    applies_to          VARCHAR(10)     NOT NULL CHECK (applies_to IN ('CREDIT', 'DEBIT')),  -- interest earned or charged
    min_balance_kobo    BIGINT          NOT NULL DEFAULT 0,     -- minimum balance to earn interest
    effective_from      DATE            NOT NULL,
    effective_to        DATE,                                   -- NULL = currently active
    created_at          TIMESTAMPTZ     NOT NULL DEFAULT NOW()
);

-- Fee rules (1:many per product)
CREATE TABLE products.fee_rules (
    id                  UUID            PRIMARY KEY DEFAULT gen_random_uuid(),
    product_id          UUID            NOT NULL REFERENCES products.products(id) ON DELETE CASCADE,
    fee_name            VARCHAR(100)    NOT NULL,
    fee_code            VARCHAR(30)     NOT NULL,               -- e.g. MAINT_FEE, WITHDRAWAL_FEE
    fee_type            VARCHAR(20)     NOT NULL CHECK (fee_type IN ('FLAT', 'PERCENTAGE', 'TIERED')),
    trigger_event       VARCHAR(30)     NOT NULL
                            CHECK (trigger_event IN ('MONTHLY', 'PER_DEBIT', 'PER_CREDIT', 'PER_TRANSFER', 'ON_OPEN', 'ON_CLOSE', 'ANNUAL')),
    amount_kobo         BIGINT,                                 -- for FLAT fees
    rate_bps            INT,                                    -- for PERCENTAGE fees (basis points)
    min_fee_kobo        BIGINT,                                 -- minimum fee amount
    max_fee_kobo        BIGINT,                                 -- maximum fee amount (cap)
    waiver_min_balance  BIGINT,                                 -- waive fee if balance >= this
    is_vatable          BOOLEAN         NOT NULL DEFAULT FALSE,
    effective_from      DATE            NOT NULL,
    effective_to        DATE,
    created_at          TIMESTAMPTZ     NOT NULL DEFAULT NOW()
);

-- ===========================================================================
-- BOUNDED CONTEXT: ACCOUNTS
-- Account Management
-- ===========================================================================

CREATE TABLE accounts.accounts (
    id                  UUID            PRIMARY KEY DEFAULT gen_random_uuid(),
    account_number      VARCHAR(20)     NOT NULL UNIQUE,        -- 10-digit NUBAN format
    customer_id         UUID            NOT NULL REFERENCES identity.customers(id),
    product_id          UUID            NOT NULL REFERENCES products.products(id),

    -- Account classification
    account_type        VARCHAR(20)     NOT NULL
                            CHECK (account_type IN ('ASSET', 'LIABILITY', 'INCOME', 'EXPENSE', 'EQUITY', 'SYSTEM')),
    currency            VARCHAR(3)      NOT NULL DEFAULT 'NGN',
    account_label       VARCHAR(200),                           -- customer-facing name/alias

    -- Status
    status              VARCHAR(20)     NOT NULL DEFAULT 'ACTIVE'
                            CHECK (status IN ('ACTIVE', 'FROZEN', 'DORMANT', 'CLOSED', 'PENDING_ACTIVATION')),
    frozen_reason       TEXT,
    frozen_at           TIMESTAMPTZ,
    dormant_since       TIMESTAMPTZ,
    closed_at           TIMESTAMPTZ,
    closure_reason      TEXT,

    -- Limits (can be overridden per-account from product defaults)
    daily_debit_limit   BIGINT,                                 -- kobo (NULL = use product default)
    single_txn_limit    BIGINT,                                 -- kobo
    balance_floor       BIGINT          NOT NULL DEFAULT 0,     -- kobo (minimum operating balance)
    balance_ceiling     BIGINT,                                 -- kobo (NULL = no ceiling)

    -- Interest tracking
    interest_accrued    BIGINT          NOT NULL DEFAULT 0,     -- kobo (accrued but not yet credited)
    last_interest_date  DATE,

    -- Activity tracking
    last_credit_at      TIMESTAMPTZ,
    last_debit_at       TIMESTAMPTZ,
    total_credits_kobo  BIGINT          NOT NULL DEFAULT 0,     -- lifetime total credits
    total_debits_kobo   BIGINT          NOT NULL DEFAULT 0,     -- lifetime total debits

    -- Concurrency
    version             BIGINT          NOT NULL DEFAULT 0,
    event_stream_id     VARCHAR(200)    NOT NULL UNIQUE,

    opened_at           TIMESTAMPTZ     NOT NULL DEFAULT NOW(),
    opened_by           UUID,
    updated_at          TIMESTAMPTZ     NOT NULL DEFAULT NOW(),
    last_event_id       UUID            NOT NULL
);

-- ===========================================================================
-- BOUNDED CONTEXT: LEDGER
-- Double-entry ledger entries — the financial source of truth in PostgreSQL
-- (EventStoreDB holds the authoritative events; this is the read projection)
-- ===========================================================================

CREATE TABLE ledger.entries (
    id                  UUID            PRIMARY KEY DEFAULT gen_random_uuid(),
    transaction_id      UUID            NOT NULL,               -- FK to transactions.transactions
    account_id          UUID            NOT NULL REFERENCES accounts.accounts(id),

    -- Core double-entry fields
    direction           VARCHAR(6)      NOT NULL CHECK (direction IN ('DEBIT', 'CREDIT')),
    amount_kobo         BIGINT          NOT NULL CHECK (amount_kobo > 0),  -- NEVER zero, NEVER negative
    currency            VARCHAR(3)      NOT NULL DEFAULT 'NGN',

    -- Dates
    value_date          DATE            NOT NULL,               -- effective date for interest
    posting_date        TIMESTAMPTZ     NOT NULL DEFAULT NOW(), -- when system posted this entry

    -- Status
    status              VARCHAR(20)     NOT NULL DEFAULT 'PENDING'
                            CHECK (status IN ('PENDING', 'SETTLED', 'REVERSED', 'FAILED')),
    settled_at          TIMESTAMPTZ,

    -- Reversal linkage (immutable — reversals create new entries, never modify)
    is_reversal         BOOLEAN         NOT NULL DEFAULT FALSE,
    reversal_of         UUID            REFERENCES ledger.entries(id),  -- points to original entry

    -- Metadata
    description         VARCHAR(500),
    reference           VARCHAR(200),                           -- external payment reference
    entry_code          VARCHAR(30),                            -- standardised entry type code

    -- Audit
    posted_by           UUID,                                   -- system actor
    event_id            UUID            NOT NULL UNIQUE,        -- EventStoreDB event UUID
    created_at          TIMESTAMPTZ     NOT NULL DEFAULT NOW()
);

-- Computed balance view — balance is NEVER stored as a column
-- This view is the single correct way to get an account balance
CREATE VIEW ledger.account_balances AS
SELECT
    a.id                    AS account_id,
    a.account_number,
    a.account_type,
    a.currency,
    a.status,
    COUNT(e.id)             AS entry_count,
    COALESCE(
        SUM(
            CASE
                WHEN e.direction = 'CREDIT' THEN  e.amount_kobo
                WHEN e.direction = 'DEBIT'  THEN -e.amount_kobo
                ELSE 0
            END
        ), 0
    )                       AS balance_kobo,
    -- For DEBIT-normal accounts (ASSET, EXPENSE), flip the sign convention
    CASE a.account_type
        WHEN 'ASSET'    THEN COALESCE(SUM(CASE WHEN e.direction='DEBIT' THEN e.amount_kobo ELSE -e.amount_kobo END), 0)
        WHEN 'EXPENSE'  THEN COALESCE(SUM(CASE WHEN e.direction='DEBIT' THEN e.amount_kobo ELSE -e.amount_kobo END), 0)
        ELSE                 COALESCE(SUM(CASE WHEN e.direction='CREDIT' THEN e.amount_kobo ELSE -e.amount_kobo END), 0)
    END                     AS natural_balance_kobo,
    MAX(e.posting_date)     AS last_entry_at
FROM accounts.accounts a
LEFT JOIN ledger.entries e
    ON e.account_id = a.id
    AND e.status = 'SETTLED'
GROUP BY
    a.id, a.account_number, a.account_type, a.currency, a.status;

-- Trial balance view — SUM of all debits must always equal SUM of all credits
-- Difference must always be 0. This is verified continuously.
CREATE VIEW ledger.trial_balance AS
SELECT
    SUM(CASE WHEN direction = 'DEBIT'  THEN amount_kobo ELSE 0 END) AS total_debits_kobo,
    SUM(CASE WHEN direction = 'CREDIT' THEN amount_kobo ELSE 0 END) AS total_credits_kobo,
    SUM(CASE WHEN direction = 'DEBIT'  THEN amount_kobo ELSE 0 END) -
    SUM(CASE WHEN direction = 'CREDIT' THEN amount_kobo ELSE 0 END) AS difference_kobo,
    -- This must always be 0. If not, the system has a critical bug.
    CASE
        WHEN SUM(CASE WHEN direction='DEBIT' THEN amount_kobo ELSE 0 END) =
             SUM(CASE WHEN direction='CREDIT' THEN amount_kobo ELSE 0 END)
        THEN TRUE ELSE FALSE
    END                                                               AS is_balanced,
    COUNT(*)                                                          AS total_entries,
    MAX(posting_date)                                                 AS last_entry_at
FROM ledger.entries
WHERE status = 'SETTLED';

-- ===========================================================================
-- BOUNDED CONTEXT: TRANSACTIONS
-- Transaction orchestration — groups ledger entries into atomic units
-- ===========================================================================

CREATE TABLE transactions.transactions (
    id                  UUID            PRIMARY KEY DEFAULT gen_random_uuid(),
    idempotency_key     VARCHAR(200)    NOT NULL UNIQUE,        -- client-provided, enforced unique

    -- Classification
    transaction_type    VARCHAR(30)     NOT NULL
                            CHECK (transaction_type IN (
                                'DEPOSIT', 'WITHDRAWAL', 'TRANSFER',
                                'FEE', 'INTEREST_CREDIT', 'INTEREST_DEBIT',
                                'REVERSAL', 'ADJUSTMENT', 'PAYMENT_OUTBOUND', 'PAYMENT_INBOUND'
                            )),
    channel             VARCHAR(30)     NOT NULL DEFAULT 'API'
                            CHECK (channel IN ('API', 'DASHBOARD', 'MOBILE', 'ATM', 'AGENT', 'SYSTEM', 'BATCH')),

    -- Money
    amount_kobo         BIGINT          NOT NULL CHECK (amount_kobo > 0),
    currency            VARCHAR(3)      NOT NULL DEFAULT 'NGN',

    -- Parties (for transfers — both populated; for deposit/withdrawal — one may be system)
    debit_account_id    UUID            REFERENCES accounts.accounts(id),
    credit_account_id   UUID            REFERENCES accounts.accounts(id),

    -- Status lifecycle: PENDING → PROCESSING → SETTLED | FAILED | REVERSED
    status              VARCHAR(20)     NOT NULL DEFAULT 'PENDING'
                            CHECK (status IN ('PENDING', 'PROCESSING', 'SETTLED', 'FAILED', 'REVERSED', 'CANCELLED')),
    failure_reason      TEXT,
    failure_code        VARCHAR(50),

    -- Reversal linkage
    is_reversal         BOOLEAN         NOT NULL DEFAULT FALSE,
    reversal_of         UUID            REFERENCES transactions.transactions(id),
    reversed_by         UUID            REFERENCES transactions.transactions(id),

    -- Metadata
    narration           VARCHAR(500),
    reference           VARCHAR(200),                           -- external/payment reference
    initiated_by        UUID,                                   -- customer ID or system actor
    approved_by         UUID,                                   -- for transactions requiring approval
    metadata            JSONB           NOT NULL DEFAULT '{}',

    -- Timestamps
    initiated_at        TIMESTAMPTZ     NOT NULL DEFAULT NOW(),
    processing_at       TIMESTAMPTZ,
    settled_at          TIMESTAMPTZ,
    failed_at           TIMESTAMPTZ,
    reversed_at         TIMESTAMPTZ,

    -- Concurrency
    version             BIGINT          NOT NULL DEFAULT 0,
    event_stream_id     VARCHAR(200)    NOT NULL UNIQUE,
    last_event_id       UUID            NOT NULL
);

-- Idempotency log — separate table for fast idempotency checks
-- Redis is primary; this is the durable fallback
CREATE TABLE transactions.idempotency_log (
    idempotency_key     VARCHAR(200)    PRIMARY KEY,
    transaction_id      UUID            NOT NULL REFERENCES transactions.transactions(id),
    created_at          TIMESTAMPTZ     NOT NULL DEFAULT NOW(),
    expires_at          TIMESTAMPTZ     NOT NULL DEFAULT NOW() + INTERVAL '24 hours'
);

-- ===========================================================================
-- BOUNDED CONTEXT: PAYMENTS
-- Payment rail simulation
-- ===========================================================================

CREATE TABLE payments.payments (
    id                      UUID            PRIMARY KEY DEFAULT gen_random_uuid(),
    payment_reference       VARCHAR(100)    NOT NULL UNIQUE,    -- internal reference
    settlement_reference    VARCHAR(100),                       -- mock NIP/external ref

    -- Direction
    direction               VARCHAR(10)     NOT NULL CHECK (direction IN ('OUTBOUND', 'INBOUND')),
    rail_type               VARCHAR(20)     NOT NULL DEFAULT 'NIP_SIMULATED'
                                CHECK (rail_type IN ('NIP_SIMULATED', 'RTGS_SIMULATED', 'INTERNAL')),

    -- Money
    amount_kobo             BIGINT          NOT NULL CHECK (amount_kobo > 0),
    currency                VARCHAR(3)      NOT NULL DEFAULT 'NGN',

    -- Our side
    customer_account_id     UUID            REFERENCES accounts.accounts(id),
    suspense_account_id     UUID            REFERENCES accounts.accounts(id),  -- nostro/vostro
    linked_transaction_id   UUID            REFERENCES transactions.transactions(id),

    -- Counterparty (external — may not be in our system)
    counterparty_account_number VARCHAR(20) NOT NULL,
    counterparty_bank_code  VARCHAR(10)     NOT NULL,
    counterparty_bank_name  VARCHAR(200)    NOT NULL,
    counterparty_name       VARCHAR(200),

    -- Status
    status                  VARCHAR(20)     NOT NULL DEFAULT 'INSTRUCTED'
                                CHECK (status IN ('INSTRUCTED', 'PROCESSING', 'SETTLED', 'FAILED', 'RETURNED', 'CANCELLED')),
    failure_reason          TEXT,
    failure_code            VARCHAR(50),

    -- Simulation metadata
    simulated_latency_ms    INT,                                -- how long mock rail "took"
    mock_response_payload   JSONB,                              -- simulated rail response

    -- Timestamps
    instructed_at           TIMESTAMPTZ     NOT NULL DEFAULT NOW(),
    processing_at           TIMESTAMPTZ,
    settled_at              TIMESTAMPTZ,
    failed_at               TIMESTAMPTZ,

    -- Concurrency
    version                 BIGINT          NOT NULL DEFAULT 0,
    event_stream_id         VARCHAR(200)    NOT NULL UNIQUE,
    last_event_id           UUID            NOT NULL
);

-- Simulated bank registry (counterparties we know about)
CREATE TABLE payments.bank_registry (
    bank_code       VARCHAR(10)     PRIMARY KEY,
    bank_name       VARCHAR(200)    NOT NULL,
    nip_code        VARCHAR(10),
    is_active       BOOLEAN         NOT NULL DEFAULT TRUE,
    created_at      TIMESTAMPTZ     NOT NULL DEFAULT NOW()
);

-- ===========================================================================
-- SYSTEM ACCOUNTS
-- Internal accounts for suspense, nostro, vostro, income, expense tracking
-- ===========================================================================

CREATE TABLE system_accts.system_accounts (
    id              UUID            PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id      UUID            NOT NULL UNIQUE REFERENCES accounts.accounts(id),
    account_role    VARCHAR(50)     NOT NULL UNIQUE
                        CHECK (account_role IN (
                            'CASH_SUSPENSE',        -- physical/digital cash holding
                            'NOSTRO_NGN',           -- our account at central bank (NGN)
                            'VOSTRO_FIRSTBANK',     -- FirstBank's account held with us
                            'VOSTRO_GTBANK',        -- GTBank's account held with us
                            'VOSTRO_ZENITH',        -- Zenith Bank's account held with us
                            'FEE_INCOME',           -- fee income collection
                            'INTEREST_EXPENSE',     -- interest paid to customers
                            'INTEREST_INCOME',      -- interest charged on loans
                            'INTERBANK_SUSPENSE',   -- in-flight interbank settlements
                            'UNALLOCATED_CREDIT'    -- credits with no matching customer
                        )),
    description     TEXT,
    created_at      TIMESTAMPTZ     NOT NULL DEFAULT NOW()
);

-- ===========================================================================
-- PROJECTION TRACKING
-- Tracks which events have been applied to each projection
-- Ensures projections can resume from the correct position after restart
-- ===========================================================================

CREATE TABLE ledger.projection_checkpoints (
    projection_name     VARCHAR(100)    PRIMARY KEY,
    last_position       BIGINT          NOT NULL DEFAULT 0,    -- EventStoreDB global position
    last_event_id       UUID,
    last_applied_at     TIMESTAMPTZ     NOT NULL DEFAULT NOW(),
    events_processed    BIGINT          NOT NULL DEFAULT 0
);

-- Seed initial projections to track
INSERT INTO ledger.projection_checkpoints (projection_name, last_position) VALUES
    ('customer_projection',     0),
    ('account_projection',      0),
    ('ledger_projection',       0),
    ('transaction_projection',  0),
    ('payment_projection',      0);

-- ===========================================================================
-- INDEXES
-- Strategic indexes for query performance on the read side
-- ===========================================================================

-- identity
CREATE INDEX idx_customers_cif           ON identity.customers(cif_number);
CREATE INDEX idx_customers_status        ON identity.customers(status);
CREATE INDEX idx_customers_kyc_tier      ON identity.customers(kyc_tier);
CREATE INDEX idx_customers_created_at    ON identity.customers(created_at DESC);
CREATE INDEX idx_customers_name_trgm     ON identity.customers USING gin(last_name gin_trgm_ops);
CREATE INDEX idx_customers_company_trgm  ON identity.customers USING gin(company_name gin_trgm_ops);
CREATE INDEX idx_contacts_customer       ON identity.customer_contacts(customer_id);
CREATE INDEX idx_addresses_customer      ON identity.customer_addresses(customer_id);
CREATE INDEX idx_kyc_docs_customer       ON identity.kyc_documents(customer_id);

-- accounts
CREATE INDEX idx_accounts_customer       ON accounts.accounts(customer_id);
CREATE INDEX idx_accounts_product        ON accounts.accounts(product_id);
CREATE INDEX idx_accounts_status         ON accounts.accounts(status);
CREATE INDEX idx_accounts_number         ON accounts.accounts(account_number);
CREATE INDEX idx_accounts_opened_at      ON accounts.accounts(opened_at DESC);

-- ledger — most performance-critical indexes in the system
CREATE INDEX idx_entries_account         ON ledger.entries(account_id);
CREATE INDEX idx_entries_transaction     ON ledger.entries(transaction_id);
CREATE INDEX idx_entries_status          ON ledger.entries(status);
CREATE INDEX idx_entries_value_date      ON ledger.entries(value_date DESC);
CREATE INDEX idx_entries_posting_date    ON ledger.entries(posting_date DESC);
CREATE INDEX idx_entries_direction       ON ledger.entries(direction);
-- Composite: balance computation (most frequent query pattern)
CREATE INDEX idx_entries_balance_calc    ON ledger.entries(account_id, status, direction, amount_kobo)
    WHERE status = 'SETTLED';
-- Composite: account statement (account history ordered by date)
CREATE INDEX idx_entries_statement       ON ledger.entries(account_id, posting_date DESC)
    WHERE status IN ('SETTLED', 'REVERSED');

-- transactions
CREATE INDEX idx_txn_debit_account       ON transactions.transactions(debit_account_id);
CREATE INDEX idx_txn_credit_account      ON transactions.transactions(credit_account_id);
CREATE INDEX idx_txn_status              ON transactions.transactions(status);
CREATE INDEX idx_txn_type                ON transactions.transactions(transaction_type);
CREATE INDEX idx_txn_initiated_at        ON transactions.transactions(initiated_at DESC);
CREATE INDEX idx_txn_settled_at          ON transactions.transactions(settled_at DESC);
CREATE INDEX idx_txn_reference           ON transactions.transactions(reference);
CREATE UNIQUE INDEX idx_txn_idempotency  ON transactions.transactions(idempotency_key);

-- payments
CREATE INDEX idx_payments_customer_acct  ON payments.payments(customer_account_id);
CREATE INDEX idx_payments_status         ON payments.payments(status);
CREATE INDEX idx_payments_direction      ON payments.payments(direction);
CREATE INDEX idx_payments_instructed_at  ON payments.payments(instructed_at DESC);

-- ===========================================================================
-- ROW-LEVEL SECURITY STUBS
-- RLS policies will enforce that each API caller can only see their own data.
-- Enabled but policies defined at deployment time with actual auth roles.
-- ===========================================================================

ALTER TABLE identity.customers          ENABLE ROW LEVEL SECURITY;
ALTER TABLE accounts.accounts           ENABLE ROW LEVEL SECURITY;
ALTER TABLE ledger.entries              ENABLE ROW LEVEL SECURITY;
ALTER TABLE transactions.transactions   ENABLE ROW LEVEL SECURITY;
ALTER TABLE payments.payments           ENABLE ROW LEVEL SECURITY;

-- Bypass RLS for the CBS service role (internal — all access)
-- CREATE POLICY cbs_service_all ON identity.customers TO cbs_service USING (true);
-- (Uncomment and configure per deployment)

-- ===========================================================================
-- SEED DATA — Nigerian bank registry
-- ===========================================================================

INSERT INTO payments.bank_registry (bank_code, bank_name, nip_code) VALUES
    ('000014', 'Access Bank Nigeria',           '000014'),
    ('000016', 'Guaranty Trust Bank',           '000016'),
    ('000008', 'Wema Bank',                     '000008'),
    ('000013', 'GTBank',                        '000013'),
    ('000022', 'Sterling Bank',                 '000022'),
    ('000011', 'Unity Bank',                    '000011'),
    ('000026', 'Titan Trust Bank',              '000026'),
    ('000023', 'Citibank Nigeria',              '000023'),
    ('000002', 'Keystone Bank',                 '000002'),
    ('000005', 'Diamond Bank (Access)',         '000005'),
    ('000006', 'JAIZ Bank',                     '000006'),
    ('000007', 'Fidelity Bank',                 '000007'),
    ('000009', 'Citi Bank',                     '000009'),
    ('000010', 'Ecobank Nigeria',               '000010'),
    ('000017', 'Zenith Bank',                   '000017'),
    ('000018', 'Union Bank',                    '000018'),
    ('000019', 'United Bank for Africa',        '000019'),
    ('000020', 'Stanbic IBTC Bank',             '000020'),
    ('000033', 'First Bank of Nigeria',         '000033'),
    ('999999', 'CBS DEMO BANK',                 '999999');   -- our simulated bank

-- ===========================================================================
-- COMMENTS (documentation in the schema itself)
-- ===========================================================================

COMMENT ON SCHEMA identity       IS 'Customer Information File (CIF) — master identity records';
COMMENT ON SCHEMA accounts       IS 'Account management — lifecycle, limits, status';
COMMENT ON SCHEMA products       IS 'Product catalogue — financial product definitions and rules';
COMMENT ON SCHEMA ledger         IS 'Double-entry ledger — the mathematical source of truth';
COMMENT ON SCHEMA transactions   IS 'Transaction orchestration — atomic money movement';
COMMENT ON SCHEMA payments       IS 'Payment rails — simulated NIP/RTGS integration';
COMMENT ON SCHEMA system_accts   IS 'System accounts — suspense, nostro, vostro, income, expense';

COMMENT ON TABLE ledger.entries  IS 'Immutable ledger entries. Never UPDATE or DELETE. Corrections via reversal entries only.';
COMMENT ON COLUMN ledger.entries.amount_kobo IS 'Amount in kobo (smallest NGN unit). 1 NGN = 100 kobo. NEVER store floats.';
COMMENT ON VIEW ledger.account_balances IS 'Computed balance view. Balance is NEVER stored as a column — always derived from settled entries.';
COMMENT ON VIEW ledger.trial_balance    IS 'System-wide trial balance. difference_kobo MUST always be 0. If not, a critical bug exists.';
