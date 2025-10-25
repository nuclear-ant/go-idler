# Dynamic Account Management with Hot Reload

**Status**: Approved
**Author**: Amir (with Claude Code assistance)
**Created**: 2025-10-25
**Updated**: 2025-10-25

## Context

Currently, the daemon (`idler start`) loads active accounts once at startup. When accounts are added, removed, activated, deactivated, or modified via CLI commands, the daemon has no way to detect these changes. The daemon would need a full restart to pick up database changes.

This creates poor UX:
- User activates account → Must manually restart daemon
- User changes folder → Must manually restart daemon
- Unnecessary downtime and connection drops

We need a mechanism for the daemon to hot-reload account configuration when the database changes, without restarting the entire process.

## Goals

1. **Hot Reload**: Daemon detects database changes and reloads configuration without process restart
2. **Zero Downtime**: Unchanged watchers stay connected, only affected watchers restart
3. **Change Detection**: Daemon restarts watchers when account details change (folder, credentials, IMAP config)
4. **Automatic Notification**: CLI commands automatically notify daemon after database changes
5. **Database Agnostic**: Design works with SQLite now, Redis pub/sub later

## Non-Goals

- Full process restart (configuration file reload)
- Real-time streaming of individual field changes
- Rollback mechanisms for failed reloads
- Multi-daemon coordination (Phase 1)
- WebSocket notifications to clients about reload status

## Design

### Overview

Use Unix signals (SIGHUP) for SQLite, with future Redis pub/sub support through repository abstraction.

**Architecture**:
```
CLI Command → Modifies Database → Sends SIGHUP → Daemon Receives → Reloads → Adjusts Watchers
```

**Key Insight**: SIGHUP doesn't restart the process, it triggers a reload handler within the running process.

### Components

#### 1. MonitorService.Reload() (New Method)

Re-reads database and syncs watchers.

```go
func (s *MonitorService) Reload() error {
    // 1. Re-read active accounts from database
    accounts, err := s.repo.GetActive(s.ctx)
    if err != nil {
        return fmt.Errorf("failed to load active accounts: %w", err)
    }

    // 2. Use existing Manager.SyncWatchers() to adjust goroutines
    if err := s.imapManager.SyncWatchers(accounts); err != nil {
        return fmt.Errorf("failed to sync watchers: %w", err)
    }

    log.Printf("[MonitorService] Reload complete: %d watchers active",
        s.imapManager.ActiveWatcherCount())

    return nil
}
```

#### 2. Manager.SyncWatchers() Enhancement (Modify Existing)

Add change detection to restart watchers when account details change.

**Current behavior** (line 166 in manager.go):
```go
if _, ok := m.watchers[uuid]; !ok {
    // Only starts watcher if UUID doesn't exist
    m.StartWatcher(acc)
}
```

**New behavior** (enhanced):
```go
existing, exists := m.watchers[uuid]

if !exists {
    // New account, start watcher
    m.StartWatcher(acc)
} else if accountChanged(existing.account, acc) {
    // Account details changed, restart watcher
    existing.Stop()
    delete(m.watchers, uuid)
    m.StartWatcher(acc)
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

#### 3. SIGHUP Handler in start.go (New Code)

Daemon writes PID file and listens for SIGHUP signal.

```go
// Write PID file
pidFile := "./idler.pid"
if err := os.WriteFile(pidFile, []byte(fmt.Sprint(os.Getpid())), 0644); err != nil {
    log.Printf("Warning: could not write PID file: %v", err)
} else {
    log.Printf("PID file written: %s (PID: %d)", pidFile, os.Getpid())
}
defer os.Remove(pidFile)

// Listen for SIGHUP
sigReload := make(chan os.Signal, 1)
signal.Notify(sigReload, syscall.SIGHUP)

go func() {
    for range sigReload {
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
    }
}()
```

#### 4. Signal Helper Package (New)

`internal/daemon/signal.go` - Helper functions for PID management and signal sending.

```go
package daemon

const DefaultPIDFile = "./idler.pid"

// ReadPID reads the PID from the PID file
func ReadPID(pidFile string) (int, error)

// IsRunning checks if a process with the given PID is running
func IsRunning(pid int) bool

// SendReload sends SIGHUP to the daemon process
// Returns nil if daemon not running (graceful)
func SendReload(pidFile string) error {
    pid, err := ReadPID(pidFile)
    if err != nil {
        if os.IsNotExist(err) {
            return nil  // Daemon not running, silent success
        }
        return err
    }

    if !IsRunning(pid) {
        os.Remove(pidFile)  // Clean up stale PID file
        return nil
    }

    process, _ := os.FindProcess(pid)
    return process.Signal(syscall.SIGHUP)
}
```

#### 5. CLI Commands Use Signal Helper (Modify Existing)

All CLI commands that modify accounts call `daemon.SendReload()` after database changes.

```go
// In activate.go, deactivate.go, remove_account.go, add_account.go, etc.

// ... modify database ...

fmt.Println("✓ Account updated")

// Notify daemon
if err := daemon.SendReload(daemon.DefaultPIDFile); err != nil {
    fmt.Printf("Note: Daemon not running or failed to reload: %v\n", err)
} else {
    fmt.Println("✓ Daemon reloaded")
}
```

### Data Flow

**Adding an active account**:
```
1. User runs: idler add-account --active
2. CLI creates account in database (Active=true)
3. CLI reads PID from ./idler.pid (e.g., 12345)
4. CLI sends: kill -HUP 12345
5. OS kernel delivers SIGHUP to process 12345
6. Go runtime sends signal to sigReload channel
7. Handler goroutine receives signal
8. Handler calls monitorService.Reload()
9. Reload calls repo.GetActive() - gets new account
10. Reload calls manager.SyncWatchers(accounts)
11. Manager detects new account UUID
12. Manager starts new watcher goroutine
13. New watcher connects to IMAP server
14. User sees: "Monitoring 2 accounts"
```

**Changing folder**:
```
1. User runs: idler update-account email@example.com --folder "Sent"
2. CLI updates folder in database
3. CLI sends SIGHUP (steps 3-8 same as above)
9. Reload calls repo.GetActive() - gets updated account
10. Reload calls manager.SyncWatchers(accounts)
11. Manager detects account changed (old.Folder != new.Folder)
12. Manager stops existing watcher (closes IMAP connection to INBOX)
13. Manager starts new watcher (connects to Sent folder)
14. User sees: "Watcher restarted for email@example.com"
```

### Configuration

No new configuration options. Uses existing:
- Database path from `config.yaml`
- PID file location: `./idler.pid` (hardcoded, can be made configurable later)

## Implementation Plan

### Phase 1: Core SIGHUP Support

- [ ] Create `internal/daemon/signal.go` with PID and signal helpers
- [ ] Add `MonitorService.Reload()` method to `internal/service/monitor.go`
- [ ] Add change detection to `Manager.SyncWatchers()` in `internal/imap/manager.go`
- [ ] Add SIGHUP handler to `cmd/idler/commands/start.go`
- [ ] Test: Start daemon, send `kill -HUP`, verify reload works

### Phase 2: CLI Commands

- [ ] Add `idler remove-account <email|uuid>` command
- [ ] Add `idler activate <email|uuid>` command
- [ ] Add `idler deactivate <email|uuid>` command
- [ ] Add `idler update-account <email|uuid> --folder <folder>` command
- [ ] Modify `add-account.go` to call `daemon.SendReload()` when `--active`
- [ ] All commands should call `daemon.SendReload()` after database changes

### Phase 3: Testing & Documentation

- [ ] Unit tests for `daemon.SendReload()` and PID helpers
- [ ] Integration test: CLI command → SIGHUP → Reload
- [ ] Test change detection (folder, credentials, IMAP config)
- [ ] Update CLI documentation with new commands
- [ ] Update README with reload behavior

### Phase 4: Redis Pub/Sub Support (Future)

- [ ] Add `SubscribeToChanges()` to `account.Repository` interface (optional method)
- [ ] Implement `SubscribeToChanges()` for SQLite (returns error)
- [ ] Implement Redis repository with pub/sub support
- [ ] Modify `MonitorService.Start()` to auto-detect pub/sub support
- [ ] Document: SQLite uses SIGHUP, Redis uses pub/sub

## Alternatives Considered

### Alternative 1: HTTP API Reload

**Description**: Daemon exposes `/reload` endpoint, CLI sends HTTP POST

```
CLI → HTTP POST http://localhost:8080/reload → Daemon reloads
```

**Pros**:
- No PID file management
- Can work over network
- Easy to test with curl

**Cons**:
- Requires HTTP server to be running (adds dependency)
- Need to handle authentication/authorization
- Overkill for single-machine local daemon
- Adds network layer complexity

**Decision**: Rejected. Too heavy for local daemon. Revisit when building multi-daemon distributed system.

### Alternative 2: File System Watching (inotify)

**Description**: Daemon watches SQLite WAL file for changes

```
Daemon → inotify on accounts.db-wal → File changes → Reload
```

**Pros**:
- Automatic detection
- No CLI changes needed

**Cons**:
- Fires on EVERY database write (too noisy)
- No information about what changed
- Platform-specific (Linux only)
- Race conditions with SQLite locking
- Can't distinguish account changes from other tables

**Decision**: Rejected. Too unreliable and platform-specific.

### Alternative 3: Polling Database

**Description**: Daemon checks `MAX(updated_at)` every N seconds

```
Daemon → Every 5s: SELECT MAX(updated_at) FROM accounts → Reload if changed
```

**Pros**:
- Simple to implement
- No signal handling

**Cons**:
- Wastes CPU (continuous polling)
- Delay (up to N seconds before detection)
- Database load (constant queries)
- User explicitly rejected polling approach

**Decision**: Rejected. User requirement: "Polling wastes resources."

### Alternative 4: Subprocess Architecture

**Description**: Master process spawns subprocess per account, uses IPC

```
Master Process → Worker Process (Gmail) → IPC via Unix socket
              → Worker Process (Outlook)
```

**Pros**:
- Isolation (one account crash doesn't affect others)
- Can set per-account resource limits
- Easy to add/remove (just spawn/kill subprocess)

**Cons**:
- Much higher memory (5-10 MB per subprocess vs 2-8 KB per goroutine)
- Complex IPC (serialize all data)
- Zombie process management
- Platform-specific (Windows requires different APIs)

**Decision**: Rejected for Phase 1. Goroutines sufficient for this use case. Revisit if managing 100+ accounts or need strict isolation.

## Security Considerations

**PID File Security**:
- PID file location: `./idler.pid` in current directory
- Permissions: 0644 (readable by all, writable by owner)
- Risk: Low. PID is public information, not sensitive
- Mitigation: None needed

**Signal Hijacking**:
- Risk: Malicious process sends SIGHUP to daemon
- Impact: Daemon reloads (benign operation)
- Mitigation: None needed. SIGHUP is safe, just triggers re-reading database

**Stale PID Files**:
- Risk: Daemon crashes, PID file remains, PID reused by different process
- Impact: CLI sends SIGHUP to wrong process
- Mitigation: `IsRunning()` checks process exists before sending signal. Clean up stale PID files.

## Performance Considerations

**Reload Cost**:
- Database query: `SELECT * FROM accounts WHERE active=true` (~1ms)
- Watcher comparison: O(N) where N = number of accounts (~0.1ms per account)
- Watcher restart: Only changed watchers affected (~100ms IMAP reconnect)

**Example**: 10 accounts, change 1 folder
- Total reload time: ~101ms
- Only 1 IMAP connection dropped/reconnected
- Other 9 watchers: uninterrupted

**SIGHUP Overhead**:
- Signal delivery: ~microseconds (kernel operation)
- Goroutine wake-up: ~microseconds
- No measurable overhead

**Downtime**:
- Unchanged watchers: 0ms downtime
- Changed watcher: ~100ms reconnection time
- Overall daemon: 0ms downtime (process keeps running)

## Testing Strategy

### Unit Tests

- `daemon.ReadPID()` - Valid PID, invalid PID, missing file
- `daemon.IsRunning()` - Running process, dead process, invalid PID
- `daemon.SendReload()` - Running daemon, stopped daemon, stale PID file
- `accountChanged()` - Detect folder change, credential change, no change

### Integration Tests

- Start daemon, send SIGHUP manually, verify reload
- Start daemon, add account via CLI, verify watcher added
- Start daemon, change folder via CLI, verify watcher restarted
- Start daemon, deactivate account via CLI, verify watcher stopped

### Manual Testing Checklist

- [ ] Start daemon, add active account, verify auto-reload
- [ ] Start daemon, activate inactive account, verify watcher started
- [ ] Start daemon, deactivate active account, verify watcher stopped
- [ ] Start daemon, change folder, verify watcher reconnects to new folder
- [ ] Start daemon, change password, verify watcher reconnects with new credentials
- [ ] Start daemon, remove account, verify watcher stopped
- [ ] Kill daemon, run CLI command, verify no error (graceful)
- [ ] Start daemon, kill PID file, run CLI command, verify detects stale PID

## Rollout Plan

**Phase 1**: Internal testing with SQLite + SIGHUP
- Implement core functionality
- Test manually with local daemon

**Phase 2**: Documentation and CLI commands
- Add all CLI commands
- Update documentation
- Add examples to README

**Phase 3**: Future Redis support
- Add repository abstraction
- Implement Redis pub/sub (when Redis repository is added)
- Document automatic detection behavior

## Open Questions

1. **PID file location**: Should it be configurable via config.yaml? Or environment variable?
   - Current: Hardcoded `./idler.pid`
   - Alternative: `/var/run/idler.pid` for system-wide daemon
   - Decision: Start with `./idler.pid`, make configurable later if needed

2. **Multiple daemon instances**: What if user runs two daemons?
   - Current: Last daemon wins (overwrites PID file)
   - Alternative: Detect existing daemon, refuse to start
   - Decision: Document as "don't do this", implement proper locking in Phase 2

3. **Reload failure handling**: What if reload fails (database locked, etc.)?
   - Current: Log error, keep running with old watcher set
   - Alternative: Retry N times, then give up
   - Decision: Log error and continue. Manual intervention required.

## References

- [SIGHUP Wikipedia](https://en.wikipedia.org/wiki/SIGHUP) - Signal background
- [nginx reload](https://nginx.org/en/docs/control.html) - Industry example of SIGHUP usage
- [systemd reload](https://www.freedesktop.org/software/systemd/man/systemctl.html) - Another example
- [Internal: IMAP Manager](../internal/imap/manager.go) - Existing watcher management
- [Internal: MonitorService](../internal/service/monitor.go) - Service coordination
