# Command-Line Interface

## Overview

go-idler provides a command-line interface for managing the daemon and email accounts. Built with Cobra, it offers interactive prompts for account setup and provider presets for easy configuration.

**Binary**: `idler`

**Framework**: [spf13/cobra](https://github.com/spf13/cobra)

## Commands

### idler start

Start the monitoring daemon.

**Usage**:
```bash
idler start [--config <path>]
```

**Flags**:
- `--config, -c` - Config file path (default: `./config.yaml`)

**Behavior**:
- Loads configuration from YAML file
- Loads encryption key from `.env` file
- Initializes SQLite repository
- Creates stdout broadcaster (format from env)
- Starts IMAP monitoring for active accounts
- Runs until interrupted (Ctrl+C)

**Example**:
```bash
# Start with default config
./bin/idler start

# Start with custom config
./bin/idler start --config /etc/idler/config.yaml
```

**Output**:
- Logs to stdout
- Message format: JSON or pretty (set via `BROADCASTER_FORMAT`)
- Graceful shutdown on SIGINT/SIGTERM

### idler add-account

Interactively add a new email account.

**Usage**:
```bash
idler add-account [--config <path>] [--active]
```

**Flags**:
- `--config, -c` - Config file path (default: `./config.yaml`)
- `--active` - Mark account as active immediately (default: false)

**Interactive Prompts**:
1. **Provider Selection**:
   - Gmail
   - Outlook/Office365
   - Yahoo Mail
   - Zoho Mail (Free/Standard)
   - Custom IMAP server (for Zoho Pro, regional servers)

2. **Email Address**: Your email address

3. **Custom Server Details** (if "Custom" selected):
   - IMAP host (e.g., `imappro.zoho.eu`)
   - IMAP port (default: 993)
   - Use TLS (default: yes)
   - Username (default: email address)

4. **Folder**: Folder to monitor (default: `INBOX`)

5. **Password**: App-specific password or regular password

**Provider Presets**:
- **Gmail**: `imap.gmail.com:993`, requires app password
- **Outlook**: `outlook.office365.com:993`, requires app password
- **Yahoo**: `imap.mail.yahoo.com:993`, requires app password
- **Zoho**: `imap.zoho.com:993` (Free/Standard only), requires app password
- **Custom**: Specify all details (use for Zoho Pro, regional servers, etc.)

**Output**:
- Account UUID
- Account status (active/inactive)
- Activation instructions if inactive

**Example**:
```bash
# Add account (inactive by default)
./bin/idler add-account

# Add account and activate immediately
./bin/idler add-account --active
```

**Security Notes**:
- Password visible during input (terminal limitation)
- Use app-specific passwords for Gmail, Outlook, Yahoo, Zoho
- Credentials encrypted with AES-256-GCM before storage

### idler activate

Activate an inactive email account to start monitoring it.

**Usage**:
```bash
idler activate [email or UUID] [--config <path>]
```

**Arguments**:
- `email or UUID` - Account identifier (optional, prompts if not provided)

**Flags**:
- `--config, -c` - Config file path (default: `./config.yaml`)

**Behavior**:
- Loads account from database by email or UUID
- Sets account status to ACTIVE
- Notifies daemon to start monitoring (if running)
- Works offline (changes apply on next daemon start)

**Hot Reload**:
- If daemon is running, sends SIGHUP signal
- Daemon starts new IMAP watcher immediately
- No daemon restart required

**Example**:
```bash
# Activate by email
./bin/idler activate user@example.com

# Activate by UUID
./bin/idler activate 550e8400-e29b-41d4-a716-446655440000

# Interactive prompt
./bin/idler activate
```

**Output**:
```
✓ Account activated successfully!
  Email: user@example.com
  Status: ACTIVE (will be monitored)
✓ Daemon reloaded - account monitoring started
```

### idler deactivate

Deactivate an active email account to stop monitoring it.

**Usage**:
```bash
idler deactivate [email or UUID] [--config <path>]
```

**Arguments**:
- `email or UUID` - Account identifier (optional, prompts if not provided)

**Flags**:
- `--config, -c` - Config file path (default: `./config.yaml`)

**Behavior**:
- Loads account from database by email or UUID
- Sets account status to INACTIVE
- Notifies daemon to stop monitoring (if running)
- Account remains in database (can be reactivated)
- Works offline (changes apply on next daemon start)

**Hot Reload**:
- If daemon is running, sends SIGHUP signal
- Daemon stops IMAP watcher immediately
- Other watchers continue without interruption

**Example**:
```bash
# Deactivate by email
./bin/idler deactivate user@example.com

# Interactive prompt
./bin/idler deactivate
```

**Output**:
```
✓ Account deactivated successfully!
  Email: user@example.com
  Status: INACTIVE (will not be monitored)
✓ Daemon reloaded - account monitoring stopped

To reactivate this account:
  idler activate user@example.com
```

### idler update-account

Update settings for an existing email account.

**Usage**:
```bash
idler update-account [email or UUID] --folder <name> [--config <path>]
```

**Arguments**:
- `email or UUID` - Account identifier (optional, prompts if not provided)

**Flags**:
- `--config, -c` - Config file path (default: `./config.yaml`)
- `--folder` - Change monitored folder (e.g., INBOX, Sent, Archive)

**Behavior**:
- Loads account from database by email or UUID
- Updates specified settings
- Validates changes before saving
- Notifies daemon to restart watcher with new settings (if active and running)
- Works offline (changes apply on next daemon start)

**Hot Reload**:
- If daemon is running and account is active, sends SIGHUP signal
- Daemon restarts watcher with new folder
- Other watchers continue without interruption
- Connection to new folder typically completes within 2 seconds

**Example**:
```bash
# Change monitored folder
./bin/idler update-account user@example.com --folder Sent

# Interactive prompt
./bin/idler update-account

# Change to Gmail "All Mail" folder
./bin/idler update-account user@gmail.com --folder "[Gmail]/All Mail"
```

**Output**:
```
✓ Account updated successfully!
  Email: user@example.com

Changes:
  • Folder: INBOX → Sent
✓ Daemon reloaded - watcher restarted with new settings
```

**Common Folders**:
- Standard: `INBOX`, `Sent`, `Drafts`, `Trash`, `Archive`
- Gmail: `[Gmail]/All Mail`, `[Gmail]/Sent Mail`, `[Gmail]/Trash`
- Outlook: `Sent Items`, `Deleted Items`

**Error Handling**:
- Invalid folder names trigger IMAP connection errors
- Watcher automatically retries with exponential backoff
- Daemon logs clear error messages

### idler remove-account

Permanently remove an email account from the database.

**Usage**:
```bash
idler remove-account [email or UUID] [--config <path>] [--force]
```

**Arguments**:
- `email or UUID` - Account identifier (optional, prompts if not provided)

**Flags**:
- `--config, -c` - Config file path (default: `./config.yaml`)
- `--force` - Skip confirmation prompt

**Behavior**:
- Loads account from database by email or UUID
- Displays account details
- Prompts for confirmation (unless `--force`)
- Permanently deletes account from database
- Notifies daemon to stop monitoring (if active and running)
- Works offline (changes apply on next daemon start)

**Hot Reload**:
- If daemon is running and account is active, sends SIGHUP signal
- Daemon stops IMAP watcher immediately
- Other watchers continue without interruption

**Example**:
```bash
# Remove with confirmation prompt
./bin/idler remove-account user@example.com

# Skip confirmation
./bin/idler remove-account user@example.com --force

# Interactive prompt
./bin/idler remove-account
```

**Output**:
```
⚠️  Account to be removed:
  Email: user@example.com
  UUID: 550e8400-e29b-41d4-a716-446655440000
  Folder: INBOX
  Status: ACTIVE (currently monitored)
  IMAP: imap.gmail.com:993

This will permanently delete the account. Continue? [y/N]: y

✓ Account removed successfully!
  Email: user@example.com
✓ Daemon reloaded - account monitoring stopped
```

**Warning**: Permanent deletion, cannot be undone. The account can be re-added with `idler add-account`.

### idler truncate-accounts

Delete all accounts from database.

**Usage**:
```bash
idler truncate-accounts [--config <path>] [--force]
```

**Flags**:
- `--config, -c` - Config file path (default: `./config.yaml`)
- `--force, -f` - Skip confirmation prompt

**Behavior**:
- Shows account count
- Prompts for confirmation (unless `--force`)
- Deletes all accounts from database
- Reports deletion status

**Example**:
```bash
# With confirmation
./bin/idler truncate-accounts

# Skip confirmation
./bin/idler truncate-accounts --force
```

**Warning**: Destructive operation, cannot be undone.

## Configuration

### config.yaml

YAML configuration file for application settings.

**Location**: `./config.yaml` (default) or specified via `--config`

**Structure**:
```yaml
repository:
  type: sqlite
  sqlite:
    path: ./data/accounts.db
    migrations_path: ./migrations

log:
  level: info
  format: text

app:
  name: go-idler
  version: v0.1.0
  environment: development
```

See [Config Package](./packages/config.md) for details.

### .env

Environment variables for sensitive configuration.

**Location**: `.env` in project root

**Required Variables**:
```bash
# Encryption key for credentials (REQUIRED)
# Generate with: openssl rand -base64 32
ENCRYPTION_KEY=your-32-byte-base64-key-here

# Optional: Broadcaster output format
BROADCASTER_FORMAT=pretty  # "pretty" or "json"
```

**Loading**: Automatically loaded via godotenv in all commands

## Setup

### Prerequisites

- Go 1.21+
- SQLite support

### Installation

**Build**:
```bash
make build
```

**Binary Location**: `./bin/idler`

### Initial Setup

1. **Create config**:
```bash
cp config.yaml.example config.yaml
```

2. **Generate encryption key**:
```bash
openssl rand -base64 32 > .env
echo "ENCRYPTION_KEY=$(cat .env)" > .env
```

3. **Add account**:
```bash
./bin/idler add-account
```

4. **Start daemon**:
```bash
./bin/idler start
```

## Account Management

### Provider-Specific Notes

**Gmail**:
- IMAP: `imap.gmail.com:993`
- Requires: App-specific password
- Generate: Google Account → Security → 2-Step Verification → App passwords

**Outlook/Office365**:
- IMAP: `outlook.office365.com:993`
- Requires: App-specific password
- Generate: Microsoft Account → Security → App passwords

**Yahoo**:
- IMAP: `imap.mail.yahoo.com:993`
- Requires: App-specific password
- Generate: Yahoo Account → Security → Generate app password

**Zoho Free/Standard**:
- IMAP: `imap.zoho.com:993`
- Requires: App-specific password
- Generate: Settings → Security → App Passwords

**Zoho Pro**:
- Use "Custom IMAP server" option
- IMAP varies by region:
  - US: `imappro.zoho.com:993`
  - EU: `imappro.zoho.eu:993`
  - India: `imappro.zoho.in:993`

### Account Status

**Inactive** (default):
- Added to database but not monitored
- Must be activated manually
- Use case: Pre-configure accounts

**Active**:
- Monitored when daemon starts
- Receives real-time notifications
- Set via `--active` flag or activate later

### Common Workflows

**Add and test**:
```bash
# Add account (inactive)
./bin/idler add-account

# Start daemon to test (won't monitor inactive account)
./bin/idler start

# Activate account manually in database or recreate with --active
```

**Reset and reconfigure**:
```bash
# Remove all accounts
./bin/idler truncate-accounts --force

# Add accounts again
./bin/idler add-account --active
```

## Troubleshooting

**Authentication Failed**:
- Check: Using app-specific password, not regular password
- Check: 2FA enabled and app password generated
- Gmail: Must enable "less secure apps" if using password auth
- Zoho Pro: Using correct regional IMAP server

**ENCRYPTION_KEY Error**:
- Check: `.env` file exists in project root
- Check: Key is base64-encoded 32-byte value
- Generate: `openssl rand -base64 32`

**No Messages Detected**:
- Check: Account status is "ACTIVE"
- Check: Folder name correct (case-sensitive)
- Check: Test email sent after daemon started (not before)
- Check: IMAP IDLE supported by provider

**Database Locked**:
- Check: Only one `idler` process running
- Check: No other applications using database file
- Solution: Stop all instances, restart

## Exit Codes

- `0` - Success
- `1` - Error (check stderr for details)

## Logging

**Log Levels** (via `log.level` in config):
- `debug` - Verbose logging
- `info` - Standard logging (default)
- `warn` - Warnings only
- `error` - Errors only

**Log Format** (via `log.format` in config):
- `text` - Human-readable (default)
- `json` - Machine-readable

**Message Output**:
- Controlled by `BROADCASTER_FORMAT` env var
- `pretty` - Colored, with emojis
- `json` - JSON lines
