# Implementation Plan: Dynamic Account Management

**Branch**: `001-dynamic-account-management` | **Date**: 2025-10-25 | **Spec**: [spec.md](./spec.md)

## Summary

Enable hot reload of account configuration without daemon restart. Use SIGHUP signal for reload notification, with per-user daemon model (`~/.idler/daemon.pid` or `/tmp/idler-$USER.pid` fallback). Daemon detects database changes and adjusts watchers dynamically using "reload pending" flag for concurrent signals, maintaining zero downtime for unchanged accounts. Validate process identity via `/proc/<pid>/cmdline` to prevent stale PID reuse attacks.

## Technical Context

**Language/Version**: Go 1.21+
**Primary Dependencies**: github.com/spf13/cobra, github.com/emersion/go-imap/v2
**Storage**: SQLite with WAL mode
**Testing**: Go standard testing, integration tests with real accounts
**Target Platform**: Unix-like systems (Linux, macOS, BSD)
**Project Type**: Single project (CLI daemon)
**Performance Goals**: Reload <5s for 10 accounts, 0ms downtime for unchanged watchers
**Constraints**: <100ms CPU spike during reload, no memory leaks
**Scale/Scope**: 1-100 accounts per daemon instance

## Constitution Check

*GATE: Must pass before implementation*

- [x] **Clean Architecture**: Service layer coordinates repository + IMAP + daemon communication
- [x] **Documentation Mandatory**: Will update CLI docs and add daemon communication docs
- [x] **Goroutines Over Processes**: Watchers remain as goroutines, signals for IPC
- [x] **Database Agnostic**: Repository abstraction supports SQLite (SIGHUP) and future Redis (pub/sub)
- [x] **No Polling**: Event-driven via signals

## Architecture

### Overview

```
CLI Process                    Daemon Process
───────────                    ──────────────
1. Modify database             [Startup: Write PID file]
   repo.Update(account)        [Listen: Register SIGHUP handler]

2. Read PID file
   pid = ReadPID()

3. Send SIGHUP     ────────►   4. Receive SIGHUP
   kill -HUP <pid>                sigReload channel

                               5. Reload()
                                  - repo.GetActive()
                                  - manager.SyncWatchers()

                               6. Manager adjusts watchers
                                  - Stop removed
                                  - Start new
                                  - Restart changed
```

**Key Insight**: SIGHUP triggers handler within running process, no restart. Process keeps running, PID unchanged, unchanged watchers stay connected.

### Components

#### 1. MonitorService.Reload() (New Method)

**File**: `internal/service/monitor.go`

**Purpose**: Re-read database and sync watchers

```go
func (s *MonitorService) Reload() error {
    log.Println("[MonitorService] Reloading configuration from database...")

    // Re-read active accounts from database
    accounts, err := s.repo.GetActive(s.ctx)
    if err != nil {
        return fmt.Errorf("failed to load active accounts: %w", err)
    }

    log.Printf("[MonitorService] Loaded %d active accounts", len(accounts))

    // Use existing mechanism to sync watchers
    if err := s.imapManager.SyncWatchers(accounts); err != nil {
        return fmt.Errorf("failed to sync watchers: %w", err)
    }

    log.Printf("[MonitorService] Reload complete: %d watchers active",
        s.imapManager.ActiveWatcherCount())

    return nil
}
```

#### 2. Manager.SyncWatchers() Enhancement (Modify Existing)

**File**: `internal/imap/manager.go`

**Current Behavior** (line 165-175):
```go
// Only starts watcher if UUID doesn't exist
for uuid, acc := range desired {
    if _, ok := m.watchers[uuid]; !ok {
        m.StartWatcher(acc)
    }
}
```

**Enhanced Behavior** (add change detection):
```go
for uuid, acc := range desired {
    existing, exists := m.watchers[uuid]

    if !exists {
        // New account, start watcher
        m.mu.Unlock()
        if err := m.StartWatcher(acc); err != nil {
            m.mu.Lock()
            return fmt.Errorf("failed to start watcher for %s: %w", acc.Email, err)
        }
        m.mu.Lock()
    } else if accountChanged(existing.account, acc) {
        // Account details changed, restart watcher
        log.Printf("[Manager] Account %s changed, restarting watcher", acc.Email)
        existing.Stop()
        delete(m.watchers, uuid)

        m.mu.Unlock()
        if err := m.StartWatcher(acc); err != nil {
            m.mu.Lock()
            return fmt.Errorf("failed to restart watcher for %s: %w", acc.Email, err)
        }
        m.mu.Lock()
    }
}

// Helper function
func accountChanged(old, new *account.Account) bool {
    return old.Folder != new.Folder ||
           old.IMAPConfig.Host != new.IMAPConfig.Host ||
           old.IMAPConfig.Port != new.IMAPConfig.Port ||
           old.IMAPConfig.UseTLS != new.IMAPConfig.UseTLS ||
           old.Credentials.Password != new.Credentials.Password ||
           old.Credentials.OAuth2AccessToken != new.Credentials.OAuth2AccessToken
}
```

#### 3. SIGHUP Handler (New Code)

**File**: `cmd/idler/commands/start.go`

**Purpose**: Write PID file and listen for SIGHUP

```go
// Write PID file
pidFile := daemon.GetPIDFile()
if err := os.WriteFile(pidFile, []byte(fmt.Sprint(os.Getpid())), 0600); err != nil {
    log.Printf("Warning: could not write PID file: %v", err)
} else {
    log.Printf("PID file written: %s (PID: %d)", pidFile, os.Getpid())
}
defer os.Remove(pidFile)

// Create channel for SIGHUP
sigReload := make(chan os.Signal, 1)
signal.Notify(sigReload, syscall.SIGHUP)

// Reload state management
var (
    reloadMu      sync.Mutex
    reloadPending bool
    reloading     bool
)

// Handle SIGHUP in goroutine
go func() {
    for range sigReload {
        reloadMu.Lock()
        if reloading {
            // Already reloading, set pending flag
            reloadPending = true
            reloadMu.Unlock()
            log.Println("[Daemon] Reload already in progress, marked as pending")
            continue
        }
        reloading = true
        reloadMu.Unlock()

        log.Println("========================================")
        log.Println("[Daemon] Received SIGHUP signal")
        log.Println("[Daemon] Reloading account configuration...")
        log.Println("========================================")

        if err := monitorService.Reload(); err != nil {
            log.Printf("[Daemon] Reload failed: %v", err)
        } else {
            log.Printf("[Daemon] Reload complete: %d watchers active",
                monitorService.ActiveWatcherCount())
        }

        // Check if another reload is needed
        reloadMu.Lock()
        reloading = false
        needsReload := reloadPending
        reloadPending = false
        reloadMu.Unlock()

        if needsReload {
            log.Println("[Daemon] Triggering pending reload...")
            // Send signal to self to trigger reload
            syscall.Kill(syscall.Getpid(), syscall.SIGHUP)
        }
    }
}()
```

#### 4. Signal Helper Package (New)

**File**: `internal/daemon/signal.go`

**Purpose**: PID file management and signal sending

```go
package daemon

import (
    "fmt"
    "os"
    "strconv"
    "strings"
    "syscall"
)

// GetPIDFile returns the PID file path with fallback logic
func GetPIDFile() string {
    homeDir, err := os.UserHomeDir()
    if err == nil {
        idlerDir := filepath.Join(homeDir, ".idler")
        if err := os.MkdirAll(idlerDir, 0700); err == nil {
            return filepath.Join(idlerDir, "daemon.pid")
        }
    }
    // Fallback to /tmp if home directory unavailable
    return filepath.Join("/tmp", fmt.Sprintf("idler-%s.pid", os.Getenv("USER")))
}

// ReadPID reads the PID from the PID file
func ReadPID(pidFile string) (int, error) {
    data, err := os.ReadFile(pidFile)
    if err != nil {
        return 0, err
    }

    pidStr := strings.TrimSpace(string(data))
    pid, err := strconv.Atoi(pidStr)
    if err != nil {
        return 0, fmt.Errorf("invalid PID in file: %s", pidStr)
    }

    return pid, nil
}

// IsRunning checks if a process with the given PID is running and is idler daemon
func IsRunning(pid int) bool {
    // Read /proc/<pid>/cmdline to validate it's our process
    cmdlinePath := fmt.Sprintf("/proc/%d/cmdline", pid)
    data, err := os.ReadFile(cmdlinePath)
    if err != nil {
        return false // Process doesn't exist or not accessible
    }

    // Check if cmdline contains "idler"
    cmdline := string(data)
    return strings.Contains(cmdline, "idler")
}

// SendReload sends SIGHUP to the daemon process
// Returns nil if daemon not running (graceful)
func SendReload(pidFile string) error {
    pid, err := ReadPID(pidFile)
    if err != nil {
        if os.IsNotExist(err) {
            return nil  // Daemon not running, silent success
        }
        return fmt.Errorf("failed to read PID file: %w", err)
    }

    if !IsRunning(pid) {
        os.Remove(pidFile)  // Clean up stale PID file
        return nil
    }

    process, err := os.FindProcess(pid)
    if err != nil {
        return fmt.Errorf("failed to find process: %w", err)
    }

    if err := process.Signal(syscall.SIGHUP); err != nil {
        return fmt.Errorf("failed to send SIGHUP: %w", err)
    }

    return nil
}
```

#### 5. CLI Commands Integration (Modify Existing)

**Files**: `cmd/idler/commands/activate.go`, `deactivate.go`, `remove_account.go`, `add_account.go`

**Pattern**: All commands that modify accounts call `daemon.SendReload()` after database changes

```go
// After database modification
if err := repo.Update(ctx, account); err != nil {
    log.Fatalf("Failed to update account: %v", err)
}

fmt.Println("✓ Account updated")

// Trigger daemon reload
pidFile := daemon.GetPIDFile()
if err := daemon.SendReload(pidFile); err != nil {
    fmt.Printf("Note: Daemon not running or failed to reload: %v\n", err)
} else {
    fmt.Println("✓ Daemon reloaded")
}
```

## Data Flow Examples

### Adding Active Account

1. User runs: `idler add-account --active`
2. CLI creates account in database (Active=true)
3. CLI reads PID from `~/.idler/daemon.pid` → 12345
4. CLI validates process: reads `/proc/12345/cmdline`, confirms "idler"
5. CLI sends: `kill(12345, SIGHUP)`
6. OS kernel delivers SIGHUP to process 12345
7. Go runtime sends to sigReload channel
8. Handler goroutine receives signal, checks reloading flag (false)
9. Handler sets reloading=true, calls `monitorService.Reload()`
10. Reload calls `repo.GetActive()` → gets new account
11. Reload calls `manager.SyncWatchers(accounts)`
12. Manager detects new UUID
13. Manager starts new watcher goroutine
14. Watcher connects to IMAP server
15. Handler sets reloading=false, checks reloadPending (false)
16. Logs: "Monitoring 2 accounts"

### Changing Folder

1. User runs: `idler update-account user@example.com --folder "Sent"`
2. CLI updates folder in database
3. CLI sends SIGHUP (steps 3-8 same as above)
4. Manager compares accounts: `old.Folder != new.Folder`
5. Manager stops existing watcher (closes IMAP to INBOX)
6. Manager starts new watcher (connects to Sent)
7. Logs: "Watcher restarted for user@example.com"

## Alternatives Considered

### Alternative 1: HTTP API Reload

**Approach**: Daemon exposes `/reload` endpoint, CLI sends POST

**Pros**: No PID file, works over network, easy to test with curl

**Cons**: Requires HTTP server running, authentication needed, overkill for local daemon

**Decision**: Rejected. Too heavy. Revisit for multi-daemon distributed system.

### Alternative 2: File System Watching (inotify)

**Approach**: Watch SQLite WAL file for changes

**Pros**: Automatic detection, no CLI changes

**Cons**: Fires on every write (noisy), no change info, platform-specific, race conditions

**Decision**: Rejected. Too unreliable and platform-specific.

### Alternative 3: Polling Database

**Approach**: Check `MAX(updated_at)` every N seconds

**Pros**: Simple, no signal handling

**Cons**: Wastes CPU, delay up to N seconds, user explicitly rejected

**Decision**: Rejected. Against project principle: no polling.

### Alternative 4: Subprocess Architecture

**Approach**: Master spawns worker per account, IPC via Unix socket

**Pros**: Isolation, per-account resource limits

**Cons**: 100x more memory (goroutines: 2-8 KB, subprocesses: 5-10 MB)

**Decision**: Rejected. Against constitution: goroutines over processes.

## Future: Redis Pub/Sub Support

**Phase 4 Enhancement**: When Redis repository is implemented

```go
// Repository interface addition (optional method)
type Repository interface {
    // ... existing methods ...

    // SubscribeToChanges returns channel receiving change events
    // Returns error if not supported (e.g., SQLite)
    SubscribeToChanges() (<-chan AccountChangeEvent, error)
}

// SQLite implementation
func (r *SQLiteRepository) SubscribeToChanges() (<-chan AccountChangeEvent, error) {
    return nil, errors.New("change subscriptions not supported by SQLite, use SIGHUP reload")
}

// Redis implementation (future)
func (r *RedisRepository) SubscribeToChanges() (<-chan AccountChangeEvent, error) {
    ch := make(chan AccountChangeEvent, 10)

    pubsub := r.client.Subscribe(ctx, "accounts:changed")
    go func() {
        defer close(ch)
        for msg := range pubsub.Channel() {
            event := parseEvent(msg.Payload)
            ch <- event
        }
    }()

    return ch, nil
}

// MonitorService auto-detects
func (s *MonitorService) Start() error {
    // ... load accounts ...

    if eventCh, err := s.repo.SubscribeToChanges(); err == nil {
        log.Println("[MonitorService] Using native change notifications (Redis)")
        go s.handleChangeEvents(eventCh)
    } else {
        log.Println("[MonitorService] Using SIGHUP for reload notifications")
    }

    return nil
}
```

## Performance Analysis

**Reload Cost Breakdown**:
- Database query: `SELECT * FROM accounts WHERE active=true` → ~1ms
- Watcher comparison: O(N) where N = accounts → ~0.1ms per account
- Watcher restart: Only changed watchers → ~100ms IMAP reconnect each

**Example Scenario**: 10 accounts, change 1 folder
- Total: ~101ms (1ms DB + 0ms comparison + 100ms reconnect)
- Unchanged: 9 watchers uninterrupted, 0ms downtime
- Changed: 1 watcher reconnects, 100ms downtime

**SIGHUP Overhead**:
- Signal delivery: < 1ms (kernel operation)
- Goroutine wake-up: < 1ms
- Negligible impact

## Security Analysis

**PID File**: `~/.idler/daemon.pid` or `/tmp/idler-$USER.pid` with 0600 permissions
- Per-user isolation prevents cross-user interference
- User-only read/write permissions
- No mitigation needed

**Signal Hijacking**: Malicious user process sends SIGHUP
- Low risk: Benign operation (just re-reads database)
- Per-user PID files limit attack surface
- No mitigation needed

**Stale PID Reuse**: Daemon crashes, OS reuses PID for different process
- Risk: CLI sends signal to wrong process (could be unrelated process)
- Mitigation: `IsRunning()` validates `/proc/<pid>/cmdline` contains "idler" before sending
- Strong protection against this attack vector

## Testing Strategy

**Unit Tests**:
- `daemon.ReadPID()` - valid, invalid, missing file
- `daemon.IsRunning()` - running, dead, invalid PID
- `daemon.SendReload()` - running, stopped, stale PID
- `accountChanged()` - folder, credentials, IMAP config changes

**Integration Tests**:
- Start daemon, send `kill -HUP`, verify reload
- CLI command → SIGHUP → watcher adjustment
- Change folder → watcher reconnects
- Deactivate → watcher stops

**Manual Test Checklist** (see tasks.md)

## Configuration

No new configuration options. Uses existing:
- Database path from `config.yaml`
- PID file location: Auto-determined by `daemon.GetPIDFile()`
  - Primary: `~/.idler/daemon.pid` (per-user, 0600 permissions)
  - Fallback: `/tmp/idler-$USER.pid` (if home directory unavailable)

Future: Make PID file configurable via `config.yaml` or environment variable if needed.

## References

- [SIGHUP Wikipedia](https://en.wikipedia.org/wiki/SIGHUP)
- [nginx reload](https://nginx.org/en/docs/control.html) - Industry example
- [systemd reload](https://www.freedesktop.org/software/systemd/man/systemctl.html) - Another example
- Constitution: `.specify/memory/constitution.md`
- Internal: `internal/imap/manager.go` - Existing watcher management
- Internal: `internal/service/monitor.go` - Service coordination
