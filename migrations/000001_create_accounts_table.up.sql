-- Migration: Create accounts table
-- This table stores email account configurations and credentials
-- Credentials are stored encrypted in JSON format

CREATE TABLE IF NOT EXISTS accounts (
    -- Internal primary key (never exposed externally)
    id INTEGER PRIMARY KEY AUTOINCREMENT,

    -- Public UUID identifier (used in APIs and logs for security)
    uuid TEXT UNIQUE NOT NULL,

    -- Email address (unique identifier for the account)
    email TEXT UNIQUE NOT NULL,

    -- IMAP server configuration
    imap_host TEXT NOT NULL,
    imap_port INTEGER NOT NULL,
    imap_use_tls BOOLEAN NOT NULL DEFAULT 1,
    imap_username TEXT NOT NULL,

    -- IMAP folder/mailbox to monitor (e.g., INBOX, Sent, [Gmail]/All Mail)
    folder TEXT NOT NULL DEFAULT 'INBOX',

    -- Authentication type: 'password', 'app_password', or 'oauth2'
    auth_type TEXT NOT NULL CHECK(auth_type IN ('password', 'app_password', 'oauth2')),

    -- Encrypted credentials stored as JSON
    -- Structure varies by auth_type:
    --   password/app_password: {"password": "encrypted_value"}
    --   oauth2: {"access_token": "...", "refresh_token": "...", "expiry": "...", "token_type": "..."}
    credentials TEXT NOT NULL,

    -- Whether this account is active and should be monitored
    active BOOLEAN NOT NULL DEFAULT 1,

    -- Timestamps
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- Index on UUID for fast lookups by public identifier
CREATE INDEX IF NOT EXISTS idx_accounts_uuid ON accounts(uuid);

-- Index on email for fast lookups by email address
CREATE INDEX IF NOT EXISTS idx_accounts_email ON accounts(email);

-- Index on active status for efficiently fetching active accounts
CREATE INDEX IF NOT EXISTS idx_accounts_active ON accounts(active);

-- Trigger to automatically update updated_at timestamp
CREATE TRIGGER IF NOT EXISTS update_accounts_updated_at
AFTER UPDATE ON accounts
FOR EACH ROW
BEGIN
    UPDATE accounts SET updated_at = CURRENT_TIMESTAMP WHERE id = OLD.id;
END;
