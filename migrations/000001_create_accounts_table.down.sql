-- Migration: Drop accounts table
-- Reverses the creation of the accounts table and associated indexes/triggers

-- Drop trigger first
DROP TRIGGER IF EXISTS update_accounts_updated_at;

-- Drop indexes
DROP INDEX IF EXISTS idx_accounts_active;
DROP INDEX IF EXISTS idx_accounts_email;
DROP INDEX IF EXISTS idx_accounts_uuid;

-- Drop table
DROP TABLE IF EXISTS accounts;
