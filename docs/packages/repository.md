# Repository Package

## Overview

Persistent storage for email account configurations. Implements the Repository interface defined in the Account domain.

**Location**: `internal/repository/`

**Current Implementation**: SQLite with AES-256-GCM encryption

## SQLite Repository

**Location**: `internal/repository/sqlite/`

### Key Features
- Pure Go SQLite (modernc.org/sqlite, no CGO)
- AES-256-GCM authenticated encryption for credentials
- Write-Ahead Logging (WAL) for better concurrency
- Automatic migrations

### Components

#### Repository (`sqlite.go`)

**Constructor**:
```go
NewRepository(dbPath string, encryptionKey []byte) (*Repository, error)
```
- `encryptionKey` must be exactly 32 bytes

**Connection Settings**:
- WAL mode enabled
- 5-second busy timeout
- Foreign keys enabled
- Single writer (SQLite limitation)

**Methods**: Implements full `account.Repository` interface
- `Create`, `GetByID`, `GetByUUID`, `GetByEmail`, `GetAll`, `GetActive`, `GetInactive`
- `Update`, `UpdateCredentials`
- `Delete`, `DeleteByUUID`

#### Encryption (`crypto.go`)

**Algorithm**: AES-256-GCM
- Provides confidentiality and authenticity
- Random 12-byte nonce per encryption
- Base64-encoded for TEXT storage
- Credentials stored as encrypted JSON

**Methods**:
- `encryptCredentials(creds)` - Encrypt and encode
- `decryptCredentials(encrypted, authType)` - Decode and decrypt

#### Migrations (`migrate.go`)

Creates `accounts` table with indexes on:
- `uuid` (unique, public identifier)
- `email` (unique)
- `active` (for filtering)

See migration files for schema details.

## Configuration

From [Config Package](../packages/config.md):
```go
RepositoryConfig {
    Type: "sqlite"  // or "api" (future)
    SQLite: {
        Path: "./data/accounts.db"
        MigrationsPath: "./migrations"  // optional
    }
}
```

**Encryption Key**: Load from environment variable (32 bytes)
```bash
export ENCRYPTION_KEY="your-32-byte-key-here-exactly"
```

## Usage Example

```go
// Initialize
repo, err := sqlite.NewRepository("./data/accounts.db", encryptionKey)
defer repo.Close()

// Create account (credentials encrypted automatically)
acc, err := repo.Create(ctx, account)

// Query active accounts for monitoring
accounts, err := repo.GetActive(ctx)

// Update credentials (e.g., after OAuth2 refresh)
err := repo.UpdateCredentials(ctx, acc.ID, newCreds)
```

## Security

**Encryption Key Management**:
- Store in environment variable or secrets manager
- Never commit to version control
- Rotate periodically

**Database File Permissions**:
- File: 600 (rw-------)
- Directory: 700 (rwx------)

**Protection**:
- Credentials encrypted at rest (AES-256-GCM)
- Parameterized queries (no SQL injection)
- UUID prevents enumeration attacks

## Performance

**Typical Operation Times** (SSD):
- Create/Update: 2-5ms (with encryption)
- Indexed reads: 0.5-1ms
- AES-GCM is hardware-accelerated

## Future: API Repository

**Purpose**: Read-only integration with external systems

**Location**: `internal/repository/api/` (planned)

**Limitations**: No Create/Update/Delete operations

## Integration

**Account Domain**: See [Account Domain](../domains/account.md)
- Implements `account.Repository` interface
- Generates UUIDs on Create
- Manages timestamps automatically

**IMAP Package**: See [IMAP Package](../packages/imap.md)
- Queries active accounts: `GetActive()`
- Updates credentials after OAuth2 refresh: `UpdateCredentials()`
