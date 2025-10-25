# go-idler

A daemon that monitors multiple email accounts via IMAP IDLE and outputs real-time notifications.

## Features

- **Real-time Monitoring**: IMAP IDLE for instant email notifications
- **Multi-Account**: Monitor multiple email accounts simultaneously
- **Provider Presets**: Easy setup for Gmail, Outlook, Yahoo, Zoho
- **Secure Storage**: AES-256-GCM encryption for credentials
- **Flexible Output**: JSON or pretty-printed format to stdout
- **CLI Management**: Interactive account setup and management

## Documentation

**Guidelines**: See [Documentation Guidelines](./docs/DOCUMENTATION_GUIDELINES.md) for contribution standards

### Domains
- [Account Domain](./docs/domains/account.md) - Email account management, authentication, and IMAP configuration
- [Message Domain](./docs/domains/message.md) - Email message metadata for real-time notifications

### Packages
- [IMAP Package](./docs/packages/imap.md) - IMAP IDLE monitoring, multi-account management, OAuth2 support
- [Repository Package](./docs/packages/repository.md) - SQLite storage with AES-256-GCM encryption
- [Config Package](./docs/packages/config.md) - Viper-based configuration management
- [Broadcaster Package](./docs/packages/broadcaster.md) - Abstraction for message output (stdout, WebSocket)
- [Service Package](./docs/packages/service.md) - Business logic coordination

### Command-Line Interface
- [CLI Documentation](./docs/CLI.md) - Commands, setup, and usage

## Quick Start

### Prerequisites
- Go 1.21+
- SQLite support

### Installation

1. **Build**:
```bash
make build
```

2. **Generate encryption key**:
```bash
openssl rand -base64 32 > .env
echo "ENCRYPTION_KEY=$(cat .env)" > .env
```

3. **Add email account**:
```bash
./bin/idler add-account
```
Select provider, enter email and app-specific password.

4. **Start monitoring**:
```bash
./bin/idler start
```

### Output Formats

**Pretty** (default):
```
📧 [a1b2c3] New email from sender@example.com: Important Update
   Received: 2025-10-25 20:30:15
```

**JSON**:
```bash
BROADCASTER_FORMAT=json ./bin/idler start
```
```json
{"account_uuid":"a1b2c3","sender":"sender@example.com","subject":"Important Update","received_at":"2025-10-25T20:30:15Z"}
```

## Configuration

### config.yaml

```yaml
repository:
  type: sqlite
  sqlite:
    path: ./data/accounts.db
    migrations_path: ./migrations

log:
  level: info
  format: text
```

### .env

```bash
# Required: 32-byte base64 encryption key
ENCRYPTION_KEY=your-key-here

# Optional: Output format (pretty or json)
BROADCASTER_FORMAT=pretty
```

## CLI Commands

### idler start
Start the monitoring daemon:
```bash
idler start [--config <path>]
```

### idler add-account
Interactively add email account:
```bash
idler add-account [--active]
```

Provider presets:
- Gmail: `imap.gmail.com:993`
- Outlook: `outlook.office365.com:993`
- Yahoo: `imap.mail.yahoo.com:993`
- Zoho: `imap.zoho.com:993` (Free/Standard)
- Custom: Specify any IMAP server (for Zoho Pro, regional servers)

### idler truncate-accounts
Delete all accounts:
```bash
idler truncate-accounts [--force]
```

See [CLI Documentation](./docs/CLI.md) for details.

## Project Structure

```
go-idler/
├── cmd/idler/           # CLI application
│   ├── main.go          # Entry point
│   └── commands/        # Cobra commands (start, add-account, etc.)
├── internal/
│   ├── domain/          # Entities, value objects, interfaces
│   │   ├── account/     # Account entity with IMAP config
│   │   └── message/     # EmailMessage value object
│   ├── service/         # Business logic coordination
│   │   └── monitor.go   # MonitorService (orchestrates IMAP + broadcaster)
│   ├── repository/      # Data persistence
│   │   └── sqlite/      # SQLite with AES-256-GCM encryption
│   ├── imap/            # IMAP IDLE monitoring
│   │   ├── manager.go   # Multi-account coordinator
│   │   ├── watcher.go   # Single-account monitor
│   │   └── client.go    # IMAP protocol client
│   ├── broadcaster/     # Message output abstraction
│   │   ├── broadcaster.go   # Interface
│   │   └── stdout.go        # Stdout implementation
│   └── config/          # Configuration loading (Viper)
├── migrations/          # Database migrations
└── docs/                # Documentation
```

## Provider-Specific Setup

### Gmail
1. Enable 2FA
2. Generate app password: [Google Account Security](https://myaccount.google.com/security)
3. Use app password in `idler add-account`

### Outlook/Office365
1. Enable 2FA
2. Generate app password: [Microsoft Account Security](https://account.microsoft.com/security)
3. Use app password in `idler add-account`

### Yahoo
1. Enable 2FA
2. Generate app password: Yahoo Account → Security → Generate app password
3. Use app password in `idler add-account`

### Zoho Free/Standard
1. Settings → Security → App Passwords
2. Generate password
3. Use preset option in `idler add-account`

### Zoho Pro
1. Use "Custom IMAP server" option
2. IMAP server varies by region:
   - US: `imappro.zoho.com:993`
   - EU: `imappro.zoho.eu:993`
   - India: `imappro.zoho.in:993`

## Architecture

```
┌─────────────────────────────────────────────┐
│             MonitorService                   │
│  (Coordinates everything)                    │
└───┬─────────────────┬───────────────────┬───┘
    │                 │                   │
    ▼                 ▼                   ▼
┌────────────┐  ┌──────────────┐  ┌─────────────┐
│ Repository │  │ IMAP Manager │  │ Broadcaster │
│  (SQLite)  │  │  (Watchers)  │  │  (Stdout)   │
└────────────┘  └──────────────┘  └─────────────┘
                       │
           ┌───────────┼───────────┐
           ▼           ▼           ▼
      ┌────────┐  ┌────────┐  ┌────────┐
      │Watcher │  │Watcher │  │Watcher │
      │(Gmail) │  │(Outlook)│  │(Yahoo) │
      └────────┘  └────────┘  └────────┘
```

## Roadmap

- [x] IMAP IDLE monitoring
- [x] Multi-account support
- [x] SQLite storage with encryption
- [x] CLI for account management
- [x] Stdout broadcaster
- [x] Provider presets
- [ ] OAuth2 token refresh
- [ ] WebSocket broadcaster
- [ ] HTTP API for account management
- [ ] Web UI
- [ ] Docker deployment

## License

TBD
