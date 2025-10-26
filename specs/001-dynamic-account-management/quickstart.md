# Quickstart: Dynamic Account Management

**Feature**: Dynamic Account Management
**For**: Developers implementing this feature
**Date**: 2025-10-26

## Overview

This quickstart guide helps you implement hot reload of account configuration without daemon restart. Follow these steps in order to build the feature incrementally with tests at each stage.

**Estimated Time**: 4-6 hours for P1 implementation

---

## Prerequisites

Before starting, ensure you understand:

1. **Existing codebase**:
   - `internal/account/account.go` - Account domain model
   - `internal/imap/manager.go` - Watcher lifecycle management
   - `internal/service/monitor.go` - Service coordination
   - `cmd/idler/commands/` - CLI command structure

2. **Go concepts**:
   - Signal handling (`os/signal`, `syscall`)
   - Goroutines and channels
   - Mutexes for concurrency control
   - Error wrapping with `fmt.Errorf`

3. **System concepts**:
   - Unix signals (SIGHUP)
   - PID files and `/proc` filesystem
   - File permissions (0600, 0700)

---

## Implementation Steps

### Step 1: Create daemon package (30 minutes)

**Goal**: Implement PID file management and signal helper functions.

**File**: `internal/daemon/daemon.go` (new file)

**Tasks**:
1. Create `GetPIDFile()` - Returns `~/.idler/daemon.pid` with fallback
2. Create `WritePIDFile(path, pid)` - Writes PID with 0600 permissions
3. Create `ReadPID(path)` - Reads and parses PID from file
4. Create `IsRunning(pid)` - Validates process via `/proc/<pid>/cmdline`
5. Create `SendReload(path)` - Sends SIGHUP after validation

**Reference**: See `contracts/daemon-package.md` for full API specification.

**Test**:
```bash
go test ./internal/daemon -v
```

**Validation**:
- [ ] `GetPIDFile()` returns primary path if home dir accessible
- [ ] `GetPIDFile()` falls back to `/tmp` if home dir unavailable
- [ ] `WritePIDFile()` creates file with 0600 permissions
- [ ] `ReadPID()` returns correct PID from file
- [ ] `IsRunning()` returns true for current process
- [ ] `IsRunning()` returns false for non-existent PID
- [ ] `SendReload()` returns nil when PID file missing

---

### Step 2: Enhance IMAP Manager (45 minutes)

**Goal**: Add account change detection and watcher restart logic.

**File**: `internal/imap/manager.go` (modify existing)

**Tasks**:
1. Create `accountChanged(old, new *account.Account) bool` helper
2. Enhance `SyncWatchers()` to detect changed accounts
3. Add restart logic: `Stop()` existing, `Start()` new with updated config
4. Add logging for watcher restart events

**Current behavior**:
```go
// Only starts new watchers
for uuid, acc := range desired {
    if _, ok := m.watchers[uuid]; !ok {
        m.StartWatcher(acc)
    }
}
```

**Enhanced behavior**:
```go
// Start new AND restart changed watchers
for uuid, acc := range desired {
    existing, exists := m.watchers[uuid]

    if !exists {
        // New account
        m.StartWatcher(acc)
    } else if accountChanged(existing.account, acc) {
        // Changed account
        log.Printf("[Manager] Account %s changed, restarting", acc.Email)
        existing.Stop()
        delete(m.watchers, uuid)
        m.StartWatcher(acc)
    }
}
```

**Reference**: See `plan.md` section "Manager.SyncWatchers() Enhancement".

**Test**:
```bash
go test ./internal/imap -v -run TestManager_SyncWatchers
```

**Validation**:
- [ ] New accounts start watchers
- [ ] Removed accounts stop watchers
- [ ] Changed folder restarts watcher
- [ ] Changed credentials restart watcher
- [ ] Unchanged accounts keep running (0ms downtime)

---

### Step 3: Add MonitorService.Reload() (20 minutes)

**Goal**: Create service-layer reload method.

**File**: `internal/service/monitor.go` (modify existing)

**Tasks**:
1. Add `Reload()` method to `MonitorService`
2. Call `repo.GetActive()` to fetch current accounts
3. Call `imapManager.SyncWatchers()` to reconcile
4. Add logging for reload start/complete/error

**Implementation**:
```go
func (s *MonitorService) Reload() error {
    log.Println("[MonitorService] Reloading configuration...")

    accounts, err := s.repo.GetActive(s.ctx)
    if err != nil {
        return fmt.Errorf("failed to load active accounts: %w", err)
    }

    log.Printf("[MonitorService] Loaded %d active accounts", len(accounts))

    if err := s.imapManager.SyncWatchers(accounts); err != nil {
        return fmt.Errorf("failed to sync watchers: %w", err)
    }

    log.Printf("[MonitorService] Reload complete: %d watchers active",
        s.imapManager.ActiveWatcherCount())

    return nil
}
```

**Reference**: See `contracts/monitor-service.md` for full specification.

**Test**:
```bash
go test ./internal/service -v -run TestMonitorService_Reload
```

**Validation**:
- [ ] Success case returns nil
- [ ] Database error returns error (watchers unchanged)
- [ ] Manager error returns error (partial update acceptable)
- [ ] Correct log messages emitted

---

### Step 4: Add signal handler to daemon (30 minutes)

**Goal**: Register SIGHUP handler and implement reload state machine.

**File**: `cmd/idler/commands/start.go` (modify existing)

**Tasks**:
1. Write PID file on daemon startup
2. Register SIGHUP handler with `signal.Notify()`
3. Implement "reload pending" flag pattern
4. Call `monitorService.Reload()` from handler
5. Clean up PID file on shutdown

**Implementation**:
```go
// Write PID file
pidFile := daemon.GetPIDFile()
if err := daemon.WritePIDFile(pidFile, os.Getpid()); err != nil {
    log.Printf("[Daemon] Warning: Could not write PID file: %v", err)
} else {
    log.Printf("[Daemon] PID file: %s (PID: %d)", pidFile, os.Getpid())
}
defer os.Remove(pidFile)

// Setup signal handler
sigReload := make(chan os.Signal, 1)
signal.Notify(sigReload, syscall.SIGHUP)

// Reload state
var (
    reloadMu      sync.Mutex
    reloadPending bool
    reloading     bool
)

// Handler goroutine
go func() {
    for range sigReload {
        reloadMu.Lock()
        if reloading {
            reloadPending = true
            reloadMu.Unlock()
            log.Println("[Daemon] Reload pending...")
            continue
        }
        reloading = true
        reloadMu.Unlock()

        log.Println("[Daemon] Received SIGHUP, reloading...")

        if err := monitorService.Reload(); err != nil {
            log.Printf("[Daemon] Reload failed: %v", err)
        }

        reloadMu.Lock()
        reloading = false
        needsReload := reloadPending
        reloadPending = false
        reloadMu.Unlock()

        if needsReload {
            log.Println("[Daemon] Triggering pending reload...")
            syscall.Kill(syscall.Getpid(), syscall.SIGHUP)
        }
    }
}()
```

**Reference**: See `plan.md` section "SIGHUP Handler".

**Test (Manual)**:
```bash
# Terminal 1: Start daemon
go run cmd/idler/main.go start

# Terminal 2: Send signal
kill -HUP $(cat ~/.idler/daemon.pid)

# Verify reload logs in Terminal 1
```

**Validation**:
- [ ] PID file created on startup
- [ ] SIGHUP triggers reload
- [ ] Concurrent signals handled (reload pending flag)
- [ ] PID file deleted on shutdown

---

### Step 5: Integrate with CLI commands (30 minutes)

**Goal**: Add `daemon.SendReload()` calls to all account-modifying commands.

**Files**: `cmd/idler/commands/{activate,deactivate,add_account,remove_account,update_account}.go`

**Pattern** (add after database modification):
```go
// After repo.Update() or repo.Create() or repo.Delete()
fmt.Println("✓ Account updated")

// Notify daemon
pidFile := daemon.GetPIDFile()
if err := daemon.SendReload(pidFile); err != nil {
    fmt.Printf("Note: Daemon not running. Changes will apply on next start.\n")
} else {
    fmt.Println("✓ Daemon reloaded")
}
```

**Commands to update**:
1. `activate.go` - After setting `Active=true`
2. `deactivate.go` - After setting `Active=false`
3. `add_account.go` - After `repo.Create()`
4. `remove_account.go` - After `repo.Delete()`
5. `update_account.go` - After `repo.Update()` (if folder/credentials changed)

**Test (Manual)**:
```bash
# Start daemon
go run cmd/idler/main.go start &

# Modify account
go run cmd/idler/main.go activate test@example.com

# Verify output shows "✓ Daemon reloaded"
```

**Validation**:
- [ ] All commands send reload signal after DB changes
- [ ] Commands show "✓ Daemon reloaded" when daemon running
- [ ] Commands show note when daemon not running (graceful)

---

### Step 6: Integration testing (45 minutes)

**Goal**: Verify end-to-end functionality with real daemon.

**File**: `test/integration/reload_test.go` (new file)

**Test Cases**:
1. **Add active account** - Start daemon with 1 account, add 2nd, verify 2 watchers
2. **Deactivate account** - Deactivate account, verify watcher stops
3. **Change folder** - Update folder, verify watcher reconnects
4. **Concurrent commands** - Run 3 CLI commands rapidly, verify all applied
5. **Daemon offline** - Modify accounts with daemon stopped, start daemon, verify changes

**Example Test**:
```go
func TestReload_AddActiveAccount(t *testing.T) {
    // 1. Setup test database with 1 account
    // 2. Start daemon subprocess
    // 3. Wait for daemon ready
    // 4. Add 2nd active account via CLI
    // 5. Send SIGHUP
    // 6. Verify daemon logs show 2 watchers active
    // 7. Stop daemon
}
```

**Run**:
```bash
go test ./test/integration -v -run TestReload
```

**Validation**:
- [ ] All integration tests pass
- [ ] Real IMAP connections handled correctly
- [ ] No race conditions detected
- [ ] Logs show expected reload behavior

---

### Step 7: Manual testing with real accounts (30 minutes)

**Goal**: Verify behavior with actual email accounts.

**Setup**:
1. Configure 2 real email accounts in database
2. Start daemon: `go run cmd/idler/main.go start`
3. Verify both accounts monitored

**Test Scenarios**:

| Scenario | Command | Expected Behavior |
|----------|---------|-------------------|
| **Add account** | `idler add-account --active` | Daemon logs "+1 watcher", shows 3 total |
| **Deactivate** | `idler deactivate test@example.com` | Daemon logs "watcher stopped", shows 2 total |
| **Activate** | `idler activate test@example.com` | Daemon logs "watcher started", shows 3 total |
| **Change folder** | `idler update-account test@example.com --folder Sent` | Daemon logs "watcher restarted", stays 3 total |
| **Remove** | `idler remove-account test@example.com` | Daemon logs "watcher stopped", shows 2 total |
| **Concurrent** | Run 3 add-account commands quickly | Daemon shows "reload pending", final count correct |

**Validation**:
- [ ] All scenarios work as expected
- [ ] Daemon logs are clear and actionable
- [ ] No crashes or hangs
- [ ] IMAP connections stable

---

## Development Tips

### Debugging Signal Handling

**Problem**: SIGHUP not triggering reload

**Debug**:
```bash
# Check PID file exists
cat ~/.idler/daemon.pid

# Check process running
ps aux | grep $(cat ~/.idler/daemon.pid)

# Check process cmdline
cat /proc/$(cat ~/.idler/daemon.pid)/cmdline

# Manually send signal
kill -HUP $(cat ~/.idler/daemon.pid)

# Check daemon logs for signal receipt
```

### Testing Concurrent Signals

```bash
# Send 5 signals rapidly
for i in {1..5}; do kill -HUP $(cat ~/.idler/daemon.pid); done

# Check logs show reload pending behavior
# Should see max 2 reloads (one immediate, one pending)
```

### Testing Stale PID Cleanup

```bash
# Start daemon, note PID
go run cmd/idler/main.go start &
PID=$(cat ~/.idler/daemon.pid)

# Kill daemon without cleanup
kill -9 $PID

# PID file still exists (stale)
cat ~/.idler/daemon.pid  # Shows dead PID

# Run CLI command
go run cmd/idler/main.go activate test@example.com

# Verify stale file cleaned up
# Verify command shows "Daemon not running" (graceful)
```

---

## Common Issues

### Issue: PID file permission denied

**Symptom**: Daemon logs "Warning: Could not write PID file"

**Cause**: `~/.idler/` directory missing or wrong permissions

**Fix**:
```bash
mkdir -p ~/.idler
chmod 700 ~/.idler
```

### Issue: Signal not delivered

**Symptom**: CLI shows "✓ Daemon reloaded" but no reload happens

**Cause**: PID file contains wrong PID or process not running

**Debug**:
```bash
# Check PID validity
ps -p $(cat ~/.idler/daemon.pid)

# Check cmdline validation
cat /proc/$(cat ~/.idler/daemon.pid)/cmdline | grep idler
```

**Fix**: Restart daemon, ensure clean startup

### Issue: Watcher not restarting on folder change

**Symptom**: Folder changed in DB but watcher still monitoring old folder

**Cause**: `accountChanged()` not comparing folder field

**Fix**: Verify `accountChanged()` includes:
```go
return old.Folder != new.Folder || ...
```

### Issue: Reload fails with database locked

**Symptom**: Daemon logs "failed to load active accounts: database locked"

**Cause**: WAL mode not enabled, or concurrent write in progress

**Fix**: Ensure WAL mode enabled in database initialization:
```go
db.Exec("PRAGMA journal_mode=WAL")
```

---

## Performance Validation

After implementation, verify performance goals:

### Test: Reload latency (10 accounts)

```bash
# Add 10 accounts to database
# Start daemon
# Measure reload time
time kill -HUP $(cat ~/.idler/daemon.pid)
```

**Expected**: < 5 seconds total reload time

### Test: Downtime for unchanged watchers

```bash
# Start daemon with 10 accounts
# Change 1 account's folder
# Verify other 9 watchers never disconnect
```

**Expected**: 0ms downtime for 9 unchanged accounts

### Test: Memory leak check

```bash
# Start daemon
# Run 100 reload operations
# Check memory usage before/after
```

**Expected**: No memory growth (no leaks)

---

## Next Steps

After completing P1 implementation:

1. **Run full test suite**: `go test ./...`
2. **Update documentation**: Add reload section to `docs/CLI.md` and `docs/DAEMON.md`
3. **Performance profiling**: Run `go test -bench` to measure reload latency
4. **Code review**: Review changes against constitution principles
5. **Commit**: Use semantic commit format: `feat(daemon): Add hot reload support`

### Future Enhancements (P2+)

- [ ] Configurable PID file location via environment variable
- [ ] Reload metrics endpoint (`/metrics` HTTP)
- [ ] WebSocket notifications to clients on reload
- [ ] Redis pub/sub support (repository abstraction)

---

## Reference Materials

- **Spec**: `spec.md` - User stories and requirements
- **Plan**: `plan.md` - Architecture and design decisions
- **Research**: `research.md` - Technology choices and alternatives
- **Data Model**: `data-model.md` - Entities and state transitions
- **Contracts**: `contracts/` - API specifications for daemon package and services

---

## Success Criteria

Feature is complete when:

- ✅ All unit tests pass (`go test ./...`)
- ✅ All integration tests pass
- ✅ Manual test scenarios verified with real accounts
- ✅ Performance goals met (< 5s reload, 0ms downtime)
- ✅ Documentation updated
- ✅ Code follows go-idler constitution
- ✅ No compiler warnings or linter errors

**Estimated completion**: 4-6 hours for experienced Go developer.

Good luck! 🚀
