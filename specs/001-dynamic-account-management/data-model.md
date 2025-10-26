# Data Model: Dynamic Account Management

**Feature**: Dynamic Account Management
**Date**: 2025-10-26
**Status**: Phase 1

## Overview

This document describes the data entities, state transitions, and validation rules for the dynamic account management feature. The feature primarily works with existing domain entities, adding new IPC-related entities for process management.

---

## Domain Entities

### 1. Account (Existing)

**Location**: `internal/account/account.go`

**Description**: Represents an email account to be monitored by the daemon.

**Fields**:

| Field | Type | Required | Validation | Notes |
|-------|------|----------|------------|-------|
| `UUID` | `string` | Yes | UUID v4 format | Immutable, primary key |
| `Email` | `string` | Yes | Valid email format | Immutable, unique |
| `Active` | `bool` | Yes | true/false | Determines if watcher should run |
| `Folder` | `string` | Yes | Non-empty string | IMAP mailbox name (e.g., "INBOX", "Sent") |
| `IMAPConfig` | `IMAPConfig` | Yes | Valid host:port | Connection details |
| `Credentials` | `Credentials` | Yes | Either password or OAuth2 token | Authentication method |
| `CreatedAt` | `time.Time` | Yes | Valid timestamp | Audit trail |
| `UpdatedAt` | `time.Time` | Yes | Valid timestamp | Triggers reload detection |

**Relationships**:
- **One-to-One**: Account ↔ Watcher (when Active=true)
- **Many-to-One**: Account → Repository (storage)

**State Transitions**:

```
[Created, Active=false]
        ↓ Activate
[Active=true] ←→ Update fields
        ↓ Deactivate
[Active=false]
        ↓ Delete
[Deleted]
```

**Validation Rules**:
1. Email must be unique across all accounts
2. UUID must be unique (enforced by database)
3. Folder must be non-empty string
4. At least one authentication method required (password XOR OAuth2)
5. UpdatedAt automatically set on any field change

**Change Impact on Watchers**:

| Field Changed | Watcher Action | Downtime |
|---------------|----------------|----------|
| `Active: false → true` | Start new watcher | N/A (new) |
| `Active: true → false` | Stop existing watcher | Immediate |
| `Folder` | Restart watcher (reconnect to new folder) | ~100ms |
| `IMAPConfig.*` | Restart watcher (reconnect to new server/port) | ~100ms |
| `Credentials.*` | Restart watcher (re-authenticate) | ~100ms |
| `Email` | Not allowed (immutable) | N/A |
| `UUID` | Not allowed (immutable) | N/A |

---

### 2. ProcessMarker (New)

**Location**: `internal/daemon/process_marker.go` (new file)

**Description**: Filesystem-based identifier enabling inter-process communication between CLI and daemon.

**Structure**:

```go
type ProcessMarker struct {
    PID      int    // Process ID of running daemon
    FilePath string // Location of PID file
}
```

**Fields**:

| Field | Type | Required | Validation | Notes |
|-------|------|----------|------------|-------|
| `PID` | `int` | Yes | > 0, valid process ID | Daemon's OS process identifier |
| `FilePath` | `string` | Yes | Absolute path | `~/.idler/daemon.pid` or `/tmp/idler-$USER.pid` |

**File Format**:
```
12345\n
```
- Plain text integer
- Single line with newline
- No JSON, no metadata
- Permissions: 0600 (user read/write only)

**Lifecycle**:

```
Daemon Start
    ↓
Write PID file
    ↓
[Running] ← Validate on CLI access
    ↓
Daemon Shutdown
    ↓
Delete PID file
    ↓
[Stopped]

(Alternative path)
Daemon Crash
    ↓
[Stale PID file] ← Detected by CLI
    ↓
CLI cleans up
    ↓
[Clean state]
```

**Validation Rules**:
1. PID must be positive integer
2. FilePath must be absolute path
3. File must be readable/writable by user only (0600)
4. Process with PID must exist (`/proc/<pid>` readable)
5. Process cmdline must contain "idler" string

**Operations**:

| Operation | Function | Validation | Error Handling |
|-----------|----------|------------|----------------|
| **Write** | `daemon.WritePIDFile(path, pid)` | Directory exists, permissions correct | Log warning, continue (non-fatal) |
| **Read** | `daemon.ReadPID(path)` | File exists, valid integer | Return error if missing/invalid |
| **Validate** | `daemon.IsRunning(pid)` | Check `/proc/<pid>/cmdline` | Return false if process dead or not idler |
| **Cleanup** | `os.Remove(path)` | File exists | Ignore error (best-effort) |

---

### 3. ReloadSignal (New Concept)

**Location**: `cmd/idler/commands/start.go` (signal handler)

**Description**: Operating system signal (SIGHUP) that triggers configuration reload without process restart.

**Properties**:

| Property | Value | Notes |
|----------|-------|-------|
| **Signal Type** | `syscall.SIGHUP` (signal 1) | Standard Unix hangup signal |
| **Delivery Mechanism** | OS kernel → Go runtime → Channel | Asynchronous, non-blocking |
| **Handler Type** | Goroutine with channel receiver | `signal.Notify(chan, syscall.SIGHUP)` |
| **Concurrency** | Serialized with "reload pending" flag | Prevents race conditions |
| **Latency** | < 1ms delivery + < 1ms wake-up | Negligible overhead |

**State Machine**:

```
[Idle]
    ↓ SIGHUP received
[Check reloading flag]
    ├─ reloading=false → [Start Reload] → Set reloading=true
    └─ reloading=true → Set reloadPending=true → [Continue]

[Reload in Progress]
    ↓ Complete
[Check reloadPending]
    ├─ reloadPending=false → [Idle]
    └─ reloadPending=true → Clear flag, send SIGHUP to self → [Start Reload]
```

**Concurrency Control**:

```go
type ReloadState struct {
    mu            sync.Mutex
    reloading     bool  // Is reload currently in progress?
    reloadPending bool  // Should reload again after current completes?
}
```

---

### 4. AccountChangeEvent (Conceptual)

**Location**: Domain logic in `internal/imap/manager.go:accountChanged()`

**Description**: Represents a detected change in account configuration requiring watcher adjustment.

**Types**:

| Event Type | Trigger | Watcher Action | Data Required |
|------------|---------|----------------|---------------|
| `AccountAdded` | New UUID in desired set | Start new watcher | Full Account |
| `AccountRemoved` | UUID removed from desired set | Stop existing watcher | UUID only |
| `AccountChanged` | Field mismatch (old ≠ new) | Restart watcher | Old + New Account |
| `AccountUnchanged` | All fields match | No action (keep running) | UUID only |

**Detection Logic**:

```go
func accountChanged(old, new *account.Account) bool {
    return old.Folder != new.Folder ||
           old.IMAPConfig.Host != new.IMAPConfig.Host ||
           old.IMAPConfig.Port != new.IMAPConfig.Port ||
           old.IMAPConfig.UseTLS != new.IMAPConfig.UseTLS ||
           old.Credentials.Password != new.Credentials.Password ||
           old.Credentials.OAuth2AccessToken != new.Credentials.OAuth2AccessToken
}
```

**Processing**:

```
Reload Triggered
    ↓
repo.GetActive() → List[Account]
    ↓
For each account in desired set:
    ├─ Not in current → AccountAdded → StartWatcher()
    ├─ In current, changed → AccountChanged → StopWatcher() + StartWatcher()
    └─ In current, unchanged → AccountUnchanged → NoOp
    ↓
For each watcher in current:
    └─ Not in desired → AccountRemoved → StopWatcher()
```

---

## Data Flows

### Flow 1: CLI Modification → Daemon Reload

```
[CLI Process]                      [Database]                    [Daemon Process]
     │                                  │                              │
     │ 1. User command                  │                              │
     ├─────────────────────────────────►│                              │
     │    repo.Update(account)          │                              │
     │                                  │                              │
     │ 2. Read PID file                 │                              │
     │ (~/.idler/daemon.pid)            │                              │
     │    → PID = 12345                 │                              │
     │                                  │                              │
     │ 3. Validate process              │                              │
     │    Read /proc/12345/cmdline      │                              │
     │    → "...idler..." ✓             │                              │
     │                                  │                              │
     │ 4. Send SIGHUP                   │                              │
     │─────────────────────────────────────────────────────────────────►│
     │    kill(12345, SIGHUP)           │                              │
     │                                  │                              │
     │                                  │    5. Receive SIGHUP         │
     │                                  │       (sigReload channel)    │
     │                                  │◄─────────────────────────────┤
     │                                  │                              │
     │                                  │    6. Check reloading flag   │
     │                                  │       reloading=false        │
     │                                  │       Set reloading=true     │
     │                                  │                              │
     │                                  │    7. Query database         │
     │                                  │       repo.GetActive()       │
     │                                  │◄─────────────────────────────┤
     │                                  │                              │
     │                                  ├─────────────────────────────►│
     │                                  │    List[Account] (updated)   │
     │                                  │                              │
     │                                  │    8. Sync watchers          │
     │                                  │       Compare old vs new     │
     │                                  │       Start/Stop/Restart     │
     │                                  │                              │
     │                                  │    9. Set reloading=false    │
     │                                  │       Check reloadPending    │
     │                                  │       (false) → Idle         │
```

### Flow 2: Concurrent CLI Commands

```
Time  [CLI 1]           [CLI 2]           [CLI 3]           [Daemon]
  0   Update DB         -                 -                 Idle
  1   Send SIGHUP ──────────────────────────────────────────► Receive SIGHUP
  2   -                 Update DB         -                 reloading=false → true
  3   -                 Send SIGHUP ──────────────────────────► Receive SIGHUP
  4   -                 -                 Update DB         reloading=true
  5   -                 -                 Send SIGHUP ────────► reloadPending=true
  6   -                 -                 -                 [Reload in progress]
  10  -                 -                 -                 Reload complete
  11  -                 -                 -                 reloading=false
  12  -                 -                 -                 reloadPending=true
  13  -                 -                 -                 Clear flag, self-signal
  14  -                 -                 -                 Receive SIGHUP
  15  -                 -                 -                 [Reload again]
  19  -                 -                 -                 Reload complete
  20  -                 -                 -                 reloadPending=false → Idle
```

**Result**: Two reloads performed, all three CLI changes applied (eventual consistency).

---

## Validation Rules Summary

### Account
1. ✅ Email unique across all accounts
2. ✅ UUID valid v4 format
3. ✅ Folder non-empty
4. ✅ Either password or OAuth2 token present
5. ✅ UpdatedAt automatically managed

### ProcessMarker
1. ✅ PID positive integer
2. ✅ File permissions 0600
3. ✅ Process exists in `/proc/<pid>`
4. ✅ Process cmdline contains "idler"
5. ✅ Stale files cleaned up automatically

### ReloadSignal
1. ✅ Concurrent signals serialized via mutex
2. ✅ Reload pending flag prevents signal loss
3. ✅ Maximum one reload in progress at any time
4. ✅ Final reload always reflects latest database state

---

## Invariants

### System-Wide Invariants

1. **One Watcher Per Active Account**
   - If `Account.Active=true`, exactly one Watcher exists for Account.UUID
   - If `Account.Active=false`, zero Watchers exist for Account.UUID

2. **Process Marker Uniqueness**
   - At most one valid ProcessMarker exists per user
   - Stale markers automatically detected and removed

3. **Reload Atomicity**
   - Reload either completes fully or leaves daemon in previous valid state
   - No partial watcher sets (all-or-nothing for unchanged accounts)

4. **Zero Downtime for Unchanged Accounts**
   - Watcher remains connected if `accountChanged(old, new) = false`
   - IMAP connection preserved across reload operation

5. **Eventual Consistency**
   - All CLI modifications eventually reflected in running daemon
   - Reload pending flag guarantees no changes missed

---

## Database Schema (Existing)

**Table**: `accounts`

```sql
CREATE TABLE accounts (
    uuid TEXT PRIMARY KEY,
    email TEXT UNIQUE NOT NULL,
    active INTEGER NOT NULL DEFAULT 0,  -- Boolean: 0=false, 1=true
    folder TEXT NOT NULL DEFAULT 'INBOX',
    imap_host TEXT NOT NULL,
    imap_port INTEGER NOT NULL,
    imap_use_tls INTEGER NOT NULL DEFAULT 1,
    password_encrypted BLOB,  -- AES-256-GCM encrypted
    oauth2_token_encrypted BLOB,  -- AES-256-GCM encrypted
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_accounts_active ON accounts(active);
CREATE INDEX idx_accounts_email ON accounts(email);
```

**Queries**:

| Query | Purpose | Frequency |
|-------|---------|-----------|
| `SELECT * FROM accounts WHERE active=1` | Get active accounts for monitoring | On daemon start + every reload |
| `UPDATE accounts SET active=?, updated_at=? WHERE uuid=?` | Activate/deactivate account | User-initiated (infrequent) |
| `UPDATE accounts SET folder=?, updated_at=? WHERE uuid=?` | Change monitored folder | User-initiated (infrequent) |
| `INSERT INTO accounts (...)` | Add new account | User-initiated (infrequent) |
| `DELETE FROM accounts WHERE uuid=?` | Remove account | User-initiated (infrequent) |

**No Schema Changes Required**: Existing schema sufficient for feature.

---

## Performance Characteristics

### Read Operations

| Operation | Latency | Frequency | Notes |
|-----------|---------|-----------|-------|
| `repo.GetActive()` | ~1ms | On reload (infrequent) | SQLite query with index |
| `ReadPID(pidFile)` | ~0.1ms | On CLI command | File system read |
| `IsRunning(pid)` | ~0.1ms | On CLI command | `/proc/<pid>/cmdline` read |
| `accountChanged()` | ~0.01ms per account | On reload | In-memory field comparison |

### Write Operations

| Operation | Latency | Frequency | Notes |
|-----------|---------|-----------|-------|
| `WritePIDFile()` | ~1ms | On daemon start | One-time operation |
| `repo.Update()` | ~5-10ms | User-initiated | SQLite write with WAL |
| `os.Remove(pidFile)` | ~1ms | On daemon shutdown | Best-effort cleanup |

### Concurrency

| Metric | Value | Enforcement |
|--------|-------|-------------|
| Max concurrent reloads | 1 | `reloading` flag + mutex |
| Max queued reloads | 1 (pending flag) | Boolean, not counter |
| Signal handler goroutines | 1 | Single handler registered |

---

## Future Extensions (Phase 4)

### Repository Change Subscription

```go
type AccountChangeEvent struct {
    Type      ChangeType  // Created, Updated, Deleted
    AccountID string      // UUID
    Account   *Account    // Full account data (for Created/Updated)
}

type ChangeType int

const (
    ChangeTypeCreated ChangeType = iota
    ChangeTypeUpdated
    ChangeTypeDeleted
)

// Optional repository method for push-based notifications
func (r *RedisRepository) SubscribeToChanges() (<-chan AccountChangeEvent, error) {
    // Redis pub/sub implementation
}
```

**Note**: SQLite repository will continue using SIGHUP (returns error for `SubscribeToChanges()`).

---

## Summary

The data model for dynamic account management leverages existing domain entities with minimal additions:

- **Existing**: Account entity with Active flag and UpdatedAt timestamp
- **New**: ProcessMarker for IPC, ReloadSignal for event-driven reload
- **Validation**: Strong process identity checks, concurrent signal handling
- **Performance**: < 5s reload for 10 accounts, 0ms downtime for unchanged watchers
- **Invariants**: One watcher per active account, eventual consistency, zero downtime

All entities align with clean architecture principles: domain layer unchanged, infrastructure layer adds IPC mechanisms.
