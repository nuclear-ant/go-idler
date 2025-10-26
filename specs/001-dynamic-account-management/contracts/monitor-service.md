# Service Contract: internal/service/monitor.go

**Feature**: Dynamic Account Management
**Date**: 2025-10-26
**Service**: `MonitorService`

## Overview

The `MonitorService` coordinates account monitoring by orchestrating the repository (data access) and IMAP manager (connection management). This contract defines the new `Reload()` method added to support dynamic configuration changes.

---

## Existing Context

### Type: MonitorService

```go
type MonitorService struct {
    ctx         context.Context
    repo        account.Repository
    imapManager *imap.Manager
    // ... other fields ...
}
```

**Existing Methods**:
- `Start()` - Initial startup, load accounts and start watchers
- `Stop()` - Graceful shutdown, stop all watchers
- `ActiveWatcherCount()` - Returns number of active watchers

---

## New Method: Reload

### Signature

```go
func (s *MonitorService) Reload() error
```

**Purpose**: Re-read account configuration from database and synchronize watchers without process restart.

**Returns**:
- `nil` on successful reload
- `error` if database read or watcher sync fails

**Behavior**:
1. Query database for all active accounts via `repo.GetActive()`
2. Pass account list to IMAP manager via `imapManager.SyncWatchers()`
3. Manager compares desired state (from DB) with current state (running watchers)
4. Manager adjusts watchers: start new, stop removed, restart changed
5. Log reload outcome (account count, success/failure)

**Side Effects**:
- Watchers may be started, stopped, or restarted
- IMAP connections may be established or closed
- No effect on database (read-only operation)

---

## Implementation

### Code

```go
func (s *MonitorService) Reload() error {
    log.Println("========================================")
    log.Println("[MonitorService] Reloading configuration from database...")
    log.Println("========================================")

    // Re-read active accounts from database
    accounts, err := s.repo.GetActive(s.ctx)
    if err != nil {
        return fmt.Errorf("failed to load active accounts: %w", err)
    }

    log.Printf("[MonitorService] Loaded %d active accounts from database", len(accounts))

    // Delegate to IMAP manager to sync watchers
    if err := s.imapManager.SyncWatchers(accounts); err != nil {
        return fmt.Errorf("failed to sync watchers: %w", err)
    }

    activeCount := s.imapManager.ActiveWatcherCount()
    log.Printf("[MonitorService] Reload complete: %d watchers active", activeCount)

    return nil
}
```

### Logging

| Log Level | Message | When |
|-----------|---------|------|
| `Info` | `[MonitorService] Reloading configuration from database...` | Start of reload |
| `Info` | `[MonitorService] Loaded N active accounts from database` | After database query |
| `Info` | `[MonitorService] Reload complete: N watchers active` | After sync completes |
| `Error` | `[MonitorService] Failed to load active accounts: <error>` | Database query fails |
| `Error` | `[MonitorService] Failed to sync watchers: <error>` | Watcher sync fails |

---

## Error Handling

### Database Query Failure

**Scenario**: `repo.GetActive()` returns error (e.g., database locked, connection lost)

**Behavior**:
- Return error immediately, do not call `SyncWatchers()`
- Existing watchers continue running (fail-safe)
- Daemon remains in previous valid state

**Example**:
```go
if err := s.repo.GetActive(s.ctx); err != nil {
    log.Printf("[MonitorService] Failed to load accounts: %v", err)
    return fmt.Errorf("reload failed: %w", err)
}
// Watchers unchanged, daemon still operational
```

### Watcher Sync Failure

**Scenario**: `imapManager.SyncWatchers()` returns error (e.g., failed to start watcher for new account)

**Behavior**:
- Return error after partial sync attempt
- Successfully started/stopped watchers remain in new state
- Failed accounts logged by manager
- Daemon continues with partially updated watcher set

**Example**:
```go
if err := s.imapManager.SyncWatchers(accounts); err != nil {
    log.Printf("[MonitorService] Sync failed: %v", err)
    return fmt.Errorf("reload partial: %w", err)
}
// Some watchers updated, others unchanged
```

**Rationale**: Fail-safe design prioritizes availability. Partial updates better than rolling back successful changes.

---

## Concurrency

### Thread Safety

- **Safe**: `Reload()` can be called from signal handler goroutine
- **Protected**: IMAP manager uses internal mutex for watcher map access
- **Serialized**: Caller (signal handler) ensures only one reload at a time

### Coordination with Signal Handler

```go
// In cmd/idler/commands/start.go
var (
    reloadMu      sync.Mutex
    reloadPending bool
    reloading     bool
)

go func() {
    for range sigReload {
        reloadMu.Lock()
        if reloading {
            reloadPending = true
            reloadMu.Unlock()
            continue
        }
        reloading = true
        reloadMu.Unlock()

        // Call MonitorService.Reload()
        if err := monitorService.Reload(); err != nil {
            log.Printf("[Daemon] Reload failed: %v", err)
        }

        reloadMu.Lock()
        reloading = false
        needsReload := reloadPending
        reloadPending = false
        reloadMu.Unlock()

        if needsReload {
            syscall.Kill(syscall.Getpid(), syscall.SIGHUP)
        }
    }
}()
```

**Contract**: Service assumes caller handles concurrency control. Service itself is not responsible for preventing concurrent reloads.

---

## Performance

### Reload Cost

| Phase | Operation | Latency |
|-------|-----------|---------|
| 1 | Database query (`repo.GetActive()`) | ~1ms |
| 2 | Account comparison (O(N)) | ~0.1ms per account |
| 3 | Watcher start/stop/restart | ~100ms per changed watcher |

### Example Scenarios

**Scenario A**: 10 accounts, change 1 folder
- Database: 1ms
- Comparison: 1ms (10 accounts × 0.1ms)
- Restart: 100ms (1 changed watcher)
- **Total**: ~102ms

**Scenario B**: 10 accounts, add 1 new
- Database: 1ms
- Comparison: 1ms
- Start: 100ms (1 new watcher)
- **Total**: ~102ms

**Scenario C**: 100 accounts, no changes
- Database: 1ms
- Comparison: 10ms (100 accounts × 0.1ms)
- Watchers: 0ms (no changes)
- **Total**: ~11ms

### Meets Requirements

- ✅ **FR-009**: Reload < 5s for 10 accounts (actual: ~1s worst case)
- ✅ **NFR-001**: 0ms downtime for unchanged watchers (comparison doesn't affect running watchers)

---

## Dependencies

### Repository Interface

```go
type Repository interface {
    GetActive(ctx context.Context) ([]*account.Account, error)
    // ... other methods ...
}
```

**Required Method**: `GetActive()` - Returns all accounts where `Active=true`

**Contract**:
- Must return current database state
- Must handle context cancellation
- May return error if database unavailable

### IMAP Manager

```go
type Manager struct {
    // ... internal state ...
}

func (m *Manager) SyncWatchers(desired []*account.Account) error
func (m *Manager) ActiveWatcherCount() int
```

**Required Methods**:
- `SyncWatchers()` - Reconcile desired state with running watchers
- `ActiveWatcherCount()` - Return number of active watchers

**Contract**: Manager handles watcher lifecycle (start, stop, restart) internally.

---

## Usage Example

### From Signal Handler

```go
// Signal handler goroutine
go func() {
    for range sigReload {
        log.Println("[Daemon] Received SIGHUP signal")

        if err := monitorService.Reload(); err != nil {
            log.Printf("[Daemon] Reload failed: %v", err)
            // Daemon continues with old state
        } else {
            log.Printf("[Daemon] Reload successful")
        }
    }
}()
```

### From Test

```go
func TestMonitorServiceReload(t *testing.T) {
    // Setup mock repository and manager
    repo := &MockRepository{
        accounts: []*account.Account{
            {UUID: "1", Email: "test@example.com", Active: true},
        },
    }
    manager := imap.NewManager(/* ... */)
    service := service.NewMonitorService(ctx, repo, manager)

    // Trigger reload
    err := service.Reload()
    require.NoError(t, err)

    // Verify manager called with correct accounts
    assert.Equal(t, 1, manager.ActiveWatcherCount())
}
```

---

## Testing Contract

### Unit Tests Required

**File**: `internal/service/monitor_test.go`

```go
func TestMonitorService_Reload_Success(t *testing.T) {
    // Mock repo returns 3 active accounts
    // Mock manager accepts sync call
    // Verify Reload returns nil
    // Verify manager SyncWatchers called once
}

func TestMonitorService_Reload_DatabaseError(t *testing.T) {
    // Mock repo returns error
    // Verify Reload returns error
    // Verify manager SyncWatchers NOT called
}

func TestMonitorService_Reload_ManagerError(t *testing.T) {
    // Mock repo returns accounts
    // Mock manager returns error
    // Verify Reload returns error
    // Verify partial state acceptable
}

func TestMonitorService_Reload_EmptyAccounts(t *testing.T) {
    // Mock repo returns empty list
    // Verify Reload succeeds
    // Verify all watchers stopped
}
```

### Integration Tests

**File**: `internal/service/monitor_integration_test.go`

```go
func TestMonitorService_Reload_RealDatabase(t *testing.T) {
    // Use real SQLite database
    // Start service with 2 accounts
    // Add account to database
    // Call Reload()
    // Verify 3 watchers active
}
```

---

## Comparison with Existing Start() Method

### Start() Method (Existing)

```go
func (s *MonitorService) Start() error {
    // 1. Load active accounts
    accounts, err := s.repo.GetActive(s.ctx)
    if err != nil {
        return err
    }

    // 2. Start watchers (assumes empty initial state)
    return s.imapManager.StartAll(accounts)
}
```

**Assumptions**:
- No existing watchers (clean start)
- All accounts are new
- Fatal error if any failure

### Reload() Method (New)

```go
func (s *MonitorService) Reload() error {
    // 1. Load active accounts
    accounts, err := s.repo.GetActive(s.ctx)
    if err != nil {
        return err
    }

    // 2. Sync watchers (diff current vs desired)
    return s.imapManager.SyncWatchers(accounts)
}
```

**Assumptions**:
- Existing watchers may be running
- Accounts may be added/removed/changed
- Fail-safe on errors (keep old state)

### Key Differences

| Aspect | Start() | Reload() |
|--------|---------|----------|
| **Initial State** | Empty | May have watchers |
| **Operation** | StartAll() | SyncWatchers() |
| **Error Handling** | Fatal (daemon exits) | Non-fatal (daemon continues) |
| **Downtime** | N/A (startup) | 0ms for unchanged |
| **Use Case** | Daemon launch | Configuration change |

---

## Future Extensions

### Phase 2: Metrics

```go
type ReloadMetrics struct {
    TotalReloads      int64
    SuccessfulReloads int64
    FailedReloads     int64
    LastReloadTime    time.Time
    LastReloadError   error
}

func (s *MonitorService) Reload() error {
    s.metrics.TotalReloads++
    start := time.Now()

    // ... existing reload logic ...

    if err != nil {
        s.metrics.FailedReloads++
        s.metrics.LastReloadError = err
        return err
    }

    s.metrics.SuccessfulReloads++
    s.metrics.LastReloadTime = time.Now()
    s.metrics.LastReloadDuration = time.Since(start)
    return nil
}

func (s *MonitorService) GetReloadMetrics() ReloadMetrics {
    return s.metrics
}
```

**Use Case**: Monitoring, debugging, health checks

### Phase 4: Reload Hooks

```go
type ReloadHook func(before, after []*account.Account) error

func (s *MonitorService) RegisterReloadHook(hook ReloadHook) {
    s.reloadHooks = append(s.reloadHooks, hook)
}

func (s *MonitorService) Reload() error {
    before := s.imapManager.GetCurrentAccounts()

    // ... reload logic ...

    after, _ := s.repo.GetActive(s.ctx)
    for _, hook := range s.reloadHooks {
        if err := hook(before, after); err != nil {
            log.Printf("[MonitorService] Hook error: %v", err)
        }
    }

    return nil
}
```

**Use Case**: WebSocket notifications, audit logging, metrics collection

---

## Summary

The `MonitorService.Reload()` method provides a clean, fail-safe interface for dynamic configuration reload:

- **Orchestration**: Coordinates repository (data) and manager (connections)
- **Fail-Safe**: Errors preserve existing state, daemon remains operational
- **Logging**: Clear visibility into reload operations
- **Performance**: < 5s for typical account sets, 0ms downtime for unchanged
- **Thread-Safe**: Can be called from signal handler goroutine

**Contract**: Service is stateless coordinator. Actual watcher lifecycle managed by IMAP manager.
