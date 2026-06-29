-- Migration: 002_identity_sequence.sql
-- Adds the CIF number sequence used by CIFGenerator

CREATE SEQUENCE IF NOT EXISTS identity.cif_sequence
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

-- Account number sequence (used in Phase 3)
CREATE SEQUENCE IF NOT EXISTS accounts.account_number_sequence
    START WITH 2000000001   -- starts at 2,000,000,001 (10 digits, NUBAN-style)
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

-- Additional trigram index for CIF search
CREATE INDEX IF NOT EXISTS idx_customers_cif_trgm
    ON identity.customers USING gin(cif_number gin_trgm_ops);
