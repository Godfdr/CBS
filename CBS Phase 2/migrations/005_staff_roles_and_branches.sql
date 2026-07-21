-- =============================================================================
-- Migration: 005_staff_roles_and_branches.sql
-- Replaces the generic admin/operator/viewer roles with a real Nigerian
-- commercial bank staff hierarchy, and introduces branches so staff roles
-- can be scoped to the branch they work at.
--
-- This system is strictly for internal bank staff. Customers are not, and
-- will never be, a role in this table — customer-facing access is a
-- separate mobile app built against its own auth path.
-- =============================================================================

-- ---------------------------------------------------------------------------
-- ORG — bank organisational structure (branches)
-- ---------------------------------------------------------------------------
CREATE SCHEMA IF NOT EXISTS org;

CREATE TABLE org.branches (
    id          UUID            PRIMARY KEY DEFAULT gen_random_uuid(),
    code        VARCHAR(10)     NOT NULL UNIQUE,
    name        VARCHAR(200)    NOT NULL,
    region      VARCHAR(100)    NOT NULL,
    address     TEXT,
    is_active   BOOLEAN         NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ     NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ     NOT NULL DEFAULT NOW()
);

COMMENT ON TABLE org.branches IS
    'Physical bank branches. Branch-scoped staff roles (branch_manager, second_signatory, '
    'teller, staff) are tied to exactly one branch via auth.api_clients.branch_id. '
    'Bank-wide roles (executive, head_of_operations, system) have branch_id = NULL.';

INSERT INTO org.branches (id, code, name, region, address) VALUES
    ('20000000-0000-0000-0000-000000000001', 'LAG-001', 'Lagos Head Office',       'Lagos',  'Marina, Lagos Island, Lagos'),
    ('20000000-0000-0000-0000-000000000002', 'ABJ-001', 'Abuja Branch',            'FCT',    'Central Business District, Abuja'),
    ('20000000-0000-0000-0000-000000000003', 'PHC-001', 'Port Harcourt Branch',    'Rivers', 'Aba Road, Port Harcourt')
ON CONFLICT DO NOTHING;

-- ---------------------------------------------------------------------------
-- AUTH — expand api_clients with the new staff role set + branch scoping
-- ---------------------------------------------------------------------------

-- Drop the old 4-role CHECK constraint, whatever Postgres auto-named it.
DO $$
DECLARE
    con_name text;
BEGIN
    SELECT conname INTO con_name
    FROM pg_constraint
    WHERE conrelid = 'auth.api_clients'::regclass
      AND contype = 'c'
      AND pg_get_constraintdef(oid) ILIKE '%role%IN%';
    IF con_name IS NOT NULL THEN
        EXECUTE format('ALTER TABLE auth.api_clients DROP CONSTRAINT %I', con_name);
    END IF;
END $$;

-- Remove the old generic demo clients — they're being replaced below.
-- Safe: nothing has an FK to auth.api_clients.id (checked — initiated_by /
-- caller_id columns elsewhere are plain UUIDs, not FK-constrained).
DELETE FROM auth.api_clients WHERE client_id IN ('cbs-admin', 'cbs-operator', 'cbs-viewer');

ALTER TABLE auth.api_clients
    ADD COLUMN branch_id UUID REFERENCES org.branches(id),
    ALTER COLUMN role DROP DEFAULT;

ALTER TABLE auth.api_clients
    ADD CONSTRAINT api_clients_role_check CHECK (role IN (
        'executive',            -- MD/CEO — full oversight, not a routine maker/checker
        'head_of_operations',   -- oversees all branches, high approval ceiling
        'branch_manager',       -- branch-level maker + checker up to a solo ceiling
        'second_signatory',     -- dedicated checker for dual-authorization
        'teller',               -- front desk — maker only, no approval rights
        'staff',                -- general internal staff — read-mostly
        'system'                -- internal service-to-service calls
    ));

CREATE INDEX idx_api_clients_branch_id ON auth.api_clients(branch_id);

COMMENT ON COLUMN auth.api_clients.branch_id IS
    'The branch this staff member works at. NULL for bank-wide roles '
    '(executive, head_of_operations, system).';

-- Seed one demo client per role, matching the role_limits below.
INSERT INTO auth.api_clients (client_id, client_secret_hash, role, branch_id, description)
VALUES
    ('cbs-executive',        crypt('demo_executive_secret',        gen_salt('bf')), 'executive',           NULL,
        'Demo executive (MD/CEO) client'),
    ('cbs-head-ops',         crypt('demo_head_ops_secret',         gen_salt('bf')), 'head_of_operations',  NULL,
        'Demo Head of Operations client'),
    ('cbs-branch-manager',   crypt('demo_branch_manager_secret',   gen_salt('bf')), 'branch_manager',      '20000000-0000-0000-0000-000000000001',
        'Demo Branch Manager client — Lagos Head Office'),
    ('cbs-second-signatory', crypt('demo_second_signatory_secret', gen_salt('bf')), 'second_signatory',    '20000000-0000-0000-0000-000000000001',
        'Demo Second Signatory client — Lagos Head Office'),
    ('cbs-teller',           crypt('demo_teller_secret',           gen_salt('bf')), 'teller',              '20000000-0000-0000-0000-000000000001',
        'Demo Front Desk/Teller client — Lagos Head Office'),
    ('cbs-staff',            crypt('demo_staff_secret',            gen_salt('bf')), 'staff',               '20000000-0000-0000-0000-000000000001',
        'Demo general staff client — Lagos Head Office')
ON CONFLICT DO NOTHING;

-- ---------------------------------------------------------------------------
-- AUTH — role_limits: data-driven maker/checker capability + ceilings
-- ---------------------------------------------------------------------------
CREATE TABLE auth.role_limits (
    role                        VARCHAR(20)  PRIMARY KEY,
    can_initiate                BOOLEAN      NOT NULL,
    can_approve                 BOOLEAN      NOT NULL,
    solo_approval_limit_kobo    BIGINT,      -- NULL = unlimited; 0 = no solo posting rights
    view_scope                  VARCHAR(20)  NOT NULL DEFAULT 'own_branch'
                                    CHECK (view_scope IN ('own_branch', 'all_branches')),
    description                 TEXT
);

COMMENT ON TABLE auth.role_limits IS
    'Data-driven maker/checker capability and solo-approval ceiling per role. '
    'Loaded into memory at API startup — see pkg/auth.Registry. Changing a row '
    'here takes effect on the next server restart, not on existing JWTs.';

INSERT INTO auth.role_limits (role, can_initiate, can_approve, solo_approval_limit_kobo, view_scope, description) VALUES
    ('executive',          FALSE, TRUE,  NULL,        'all_branches', 'MD/CEO — full oversight, emergency approver only, not a routine maker/checker'),
    ('head_of_operations', FALSE, TRUE,  5000000000,  'all_branches', 'Oversees all branches — checker up to NGN 50,000,000 solo'),
    ('branch_manager',     TRUE,  TRUE,  500000000,   'own_branch',   'Branch-level maker and checker up to NGN 5,000,000 solo'),
    ('second_signatory',   FALSE, TRUE,  500000000,   'own_branch',   'Dedicated checker — required second signer above the branch manager solo ceiling'),
    ('teller',             TRUE,  FALSE, 10000000,    'own_branch',   'Front desk — initiates only, up to NGN 100,000 solo before approval is required'),
    ('staff',              FALSE, FALSE, 0,           'own_branch',   'General internal staff — read-mostly access, no initiate or approve rights'),
    ('system',             TRUE,  TRUE,  NULL,        'all_branches', 'Internal service-to-service calls')
ON CONFLICT DO NOTHING;
