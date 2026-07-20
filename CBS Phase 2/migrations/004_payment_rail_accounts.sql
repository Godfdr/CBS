-- =============================================================================
-- Migration: 004_payment_rail_accounts.sql
-- Seeds the system accounts required for Phase 7 interbank payment simulation.
-- =============================================================================

-- ---------------------------------------------------------------------------
-- Ensure a SYSTEM product exists for suspense/system accounts
-- (Phase 4 products are customer-facing; system accounts need their own product)
-- ---------------------------------------------------------------------------
INSERT INTO products.products (
    id, product_code, product_name, product_type, currency,
    min_kyc_tier, eligible_customer_types,
    min_opening_balance, min_operating_balance,
    status, version, event_stream_id, created_at, updated_at, last_event_id
)
SELECT
    gen_random_uuid(), 'SYS-001', 'System Suspense Account', 'CURRENT', 'NGN',
    1, '{CORPORATE}',
    0, 0,
    'ACTIVE', 1, 'product-system-suspense', NOW(), NOW(), gen_random_uuid()
WHERE NOT EXISTS (SELECT 1 FROM products.products WHERE product_code = 'SYS-001');

-- ---------------------------------------------------------------------------
-- Create a system "customer" record to own suspense accounts
-- (accounts.accounts requires a customer_id — system accounts are owned by
--  a dedicated internal system customer record, not a real person/business)
-- ---------------------------------------------------------------------------
INSERT INTO identity.customers (
    id, cif_number, customer_type, company_name,
    kyc_status, kyc_tier, status, risk_rating,
    version, event_stream_id, created_at, updated_at, last_event_id
)
SELECT
    '00000000-0000-0000-0000-000000000001'::uuid,
    'CIF-SYSTEM', 'CORPORATE', 'CBS Internal System Accounts',
    'VERIFIED', 3, 'ACTIVE', 'LOW',
    1, 'customer-system-internal', NOW(), NOW(), gen_random_uuid()
WHERE NOT EXISTS (
    SELECT 1 FROM identity.customers WHERE id = '00000000-0000-0000-0000-000000000001'::uuid
);

-- ---------------------------------------------------------------------------
-- Seed the actual suspense/nostro/vostro accounts
-- Fixed UUIDs so they can be referenced deterministically in .env config
-- and in the seed script used for demos.
-- ---------------------------------------------------------------------------

DO $$
DECLARE
    sys_customer_id UUID := '00000000-0000-0000-0000-000000000001';
    sys_product_id  UUID;
BEGIN
    SELECT id INTO sys_product_id FROM products.products WHERE product_code = 'SYS-001';

    -- Cash suspense account (used by Phase 6 deposits/withdrawals)
    INSERT INTO accounts.accounts (
        id, account_number, customer_id, product_id, account_type, currency,
        account_label, status, balance_floor,
        version, event_stream_id, opened_at, updated_at, last_event_id
    )
    SELECT
        '10000000-0000-0000-0000-000000000001'::uuid, '0000000001', sys_customer_id, sys_product_id,
        'ASSET', 'NGN', 'Cash Suspense', 'ACTIVE', -999999999999,
        1, 'account-cash-suspense', NOW(), NOW(), gen_random_uuid()
    WHERE NOT EXISTS (
        SELECT 1 FROM accounts.accounts WHERE id = '10000000-0000-0000-0000-000000000001'::uuid
    );

    -- Nostro account — our account "at the central bank" for outbound NIP payments
    INSERT INTO accounts.accounts (
        id, account_number, customer_id, product_id, account_type, currency,
        account_label, status, balance_floor,
        version, event_stream_id, opened_at, updated_at, last_event_id
    )
    SELECT
        '10000000-0000-0000-0000-000000000002'::uuid, '0000000002', sys_customer_id, sys_product_id,
        'ASSET', 'NGN', 'Nostro NGN (Outbound Rail Suspense)', 'ACTIVE', -999999999999,
        1, 'account-nostro-ngn', NOW(), NOW(), gen_random_uuid()
    WHERE NOT EXISTS (
        SELECT 1 FROM accounts.accounts WHERE id = '10000000-0000-0000-0000-000000000002'::uuid
    );

    -- Vostro account — simulated FirstBank's account held with us, for inbound payments
    INSERT INTO accounts.accounts (
        id, account_number, customer_id, product_id, account_type, currency,
        account_label, status, balance_floor,
        version, event_stream_id, opened_at, updated_at, last_event_id
    )
    SELECT
        '10000000-0000-0000-0000-000000000003'::uuid, '0000000003', sys_customer_id, sys_product_id,
        'LIABILITY', 'NGN', 'Vostro FirstBank (Inbound Rail Suspense)', 'ACTIVE', -999999999999,
        1, 'account-vostro-firstbank', NOW(), NOW(), gen_random_uuid()
    WHERE NOT EXISTS (
        SELECT 1 FROM accounts.accounts WHERE id = '10000000-0000-0000-0000-000000000003'::uuid
    );
END $$;

-- ---------------------------------------------------------------------------
-- Register these in system_accts.system_accounts for discoverability
-- ---------------------------------------------------------------------------
INSERT INTO system_accts.system_accounts (account_id, account_role, description)
SELECT '10000000-0000-0000-0000-000000000001'::uuid, 'CASH_SUSPENSE', 'Used by deposits and withdrawals (Phase 6)'
WHERE NOT EXISTS (SELECT 1 FROM system_accts.system_accounts WHERE account_role = 'CASH_SUSPENSE');

INSERT INTO system_accts.system_accounts (account_id, account_role, description)
SELECT '10000000-0000-0000-0000-000000000002'::uuid, 'NOSTRO_NGN', 'Outbound interbank payment suspense (Phase 7)'
WHERE NOT EXISTS (SELECT 1 FROM system_accts.system_accounts WHERE account_role = 'NOSTRO_NGN');

INSERT INTO system_accts.system_accounts (account_id, account_role, description)
SELECT '10000000-0000-0000-0000-000000000003'::uuid, 'VOSTRO_FIRSTBANK', 'Inbound interbank payment suspense — simulated FirstBank (Phase 7)'
WHERE NOT EXISTS (SELECT 1 FROM system_accts.system_accounts WHERE account_role = 'VOSTRO_FIRSTBANK');

COMMENT ON TABLE system_accts.system_accounts IS
    'Registry of system accounts. Account IDs are fixed UUIDs seeded by migration '
    '004_payment_rail_accounts.sql — reference these in .env as CBS_SYSTEM_* variables.';
