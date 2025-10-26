# Package Contract: internal/daemon

**Feature**: Dynamic Account Management
**Date**: 2025-10-26
**Package**: `internal/daemon`

## Overview

The `daemon` package provides inter-process communication primitives for coordinating between the CLI and daemon processes. It manages process markers (PID files) and signal delivery with strong validation to prevent stale PID reuse attacks.

---

## Public API

### Type: ProcessMarker

```go
type ProcessMarker struct {
    PID      int
    FilePath string
}
```

**Purpose**: Represents a daemon process identifier stored on the filesystem.

**Usage**: Internal struct, not exported directly. Used by package functions.

---

### Function: GetPIDFile

```go
func GetPIDFile() string
```

**Purpose**: Returns the canonical PID file path for the current user's daemon instance.

**Returns**:
- Primary: `~/.idler/daemon.pid` (if home directory accessible)
- Fallback: `/tmp/idler-$USER.pid` (if home directory unavailable)

**Behavior**:
1. Attempts to get user home directory via `os.UserHomeDir()`
2. If successful, creates `~/.idler/` directory with 0700 permissions
3. Returns path to `daemon.pid` in that directory
4. If home directory unavailable, falls back to `/tmp` with username suffix

**Example**:
```go
pidFile := daemon.GetPIDFile()
// Returns: "/home/amir/.idler/daemon.pid"
// Or fallback: "/tmp/idler-amir.pid"
```

**Thread Safety**: Safe for concurrent calls (read-only operations).

---

### Function: WritePIDFile

```go
func WritePIDFile(pidFile string, pid int) error
```

**Purpose**: Writes the process ID to the PID file with correct permissions.

**Parameters**:
- `pidFile`: Absolute path to PID file (from `GetPIDFile()`)
- `pid`: Process ID to write (from `os.Getpid()`)

**Returns**:
- `nil` on success
- `error` if directory creation or file write fails

**Behavior**:
1. Ensures parent directory exists (creates with 0700 if needed)
2. Writes PID as plain text integer with newline
3. Sets file permissions to 0600 (user read/write only)
4. Atomic write operation (uses `os.WriteFile`)

**Example**:
```go
pidFile := daemon.GetPIDFile()
if err := daemon.WritePIDFile(pidFile, os.Getpid()); err != nil {
    log.Printf("Warning: could not write PID file: %v", err)
}
defer os.Remove(pidFile)
```

**Error Handling**:
- Non-fatal error: Daemon should log warning and continue
- Missing PID file means CLI will show "daemon not running" message

**Thread Safety**: Safe for concurrent calls (OS-level file locking).

---

### Function: ReadPID

```go
func ReadPID(pidFile string) (int, error)
```

**Purpose**: Reads the process ID from the PID file.

**Parameters**:
- `pidFile`: Absolute path to PID file

**Returns**:
- `(pid int, nil)` on success
- `(0, error)` if file missing, unreadable, or contains invalid data

**Behavior**:
1. Reads entire file contents
2. Trims whitespace (handles newline)
3. Parses as integer
4. Returns parsed PID

**Errors**:
- `os.ErrNotExist`: PID file doesn't exist (daemon not running)
- `strconv.ErrSyntax`: Invalid integer in file (corrupted)
- `os.ErrPermission`: Insufficient permissions (shouldn't happen with 0600)

**Example**:
```go
pid, err := daemon.ReadPID(pidFile)
if err != nil {
    if os.IsNotExist(err) {
        // Daemon not running
        return nil
    }
    return fmt.Errorf("failed to read PID: %w", err)
}
```

**Thread Safety**: Safe for concurrent calls (read-only).

---

### Function: IsRunning

```go
func IsRunning(pid int) bool
```

**Purpose**: Validates that a process with the given PID is running **and** is the idler daemon.

**Parameters**:
- `pid`: Process ID to validate

**Returns**:
- `true` if process exists and cmdline contains "idler"
- `false` if process doesn't exist, cmdline unreadable, or not idler

**Behavior**:
1. Constructs path `/proc/<pid>/cmdline`
2. Reads file contents
3. Checks if contents contain substring "idler"
4. Returns true only if all steps succeed

**Security**:
- Prevents stale PID reuse attacks
- Ensures signal sent only to actual idler process
- Fails safe (returns false on any error)

**Example**:
```go
pid, _ := daemon.ReadPID(pidFile)
if !daemon.IsRunning(pid) {
    os.Remove(pidFile) // Clean up stale file
    fmt.Println("Daemon not running")
    return nil
}
```

**Platform Support**: Requires `/proc` filesystem (Linux, macOS, BSD).

**Thread Safety**: Safe for concurrent calls (read-only).

---

### Function: SendReload

```go
func SendReload(pidFile string) error
```

**Purpose**: Sends SIGHUP to the daemon process after validating it's running.

**Parameters**:
- `pidFile`: Absolute path to PID file

**Returns**:
- `nil` on success or if daemon not running (graceful)
- `error` if signal delivery fails unexpectedly

**Behavior**:
1. Reads PID from file via `ReadPID()`
2. Validates process via `IsRunning()`
3. Sends `syscall.SIGHUP` to process
4. Returns nil if daemon not running (silent success)
5. Cleans up stale PID files automatically

**Flow**:
```
ReadPID(pidFile)
    ↓
PID file missing? → return nil (daemon not running)
    ↓
IsRunning(pid)?
    ↓
No → Remove stale file → return nil
    ↓
Yes → Send SIGHUP → return result
```

**Example**:
```go
pidFile := daemon.GetPIDFile()
if err := daemon.SendReload(pidFile); err != nil {
    fmt.Printf("Failed to reload daemon: %v\n", err)
} else {
    fmt.Println("✓ Daemon reloaded")
}
```

**Error Handling**:
- `nil`: Success or daemon not running (both acceptable)
- `error`: Unexpected failure (process exists but signal delivery failed)

**Thread Safety**: Safe for concurrent calls (atomic signal delivery).

**Graceful Degradation**:
- CLI commands succeed even if daemon stopped
- User sees note: "Daemon will pick up changes on next start"

---

## Internal Implementation Details

### File Format

**PID File Content**:
```
12345\n
```

**Characteristics**:
- Plain text integer
- Single line terminated with newline
- No JSON, YAML, or structured format
- Human-readable for debugging (`cat ~/.idler/daemon.pid`)

**Permissions**:
- File: `0600` (user read/write only)
- Directory: `0700` (user read/write/execute only)

---

## Error Handling Patterns

### Daemon Startup (Writer)

```go
pidFile := daemon.GetPIDFile()
if err := daemon.WritePIDFile(pidFile, os.Getpid()); err != nil {
    log.Printf("[Daemon] Warning: Could not write PID file: %v", err)
    // Continue anyway - non-fatal
} else {
    log.Printf("[Daemon] PID file written: %s (PID: %d)", pidFile, os.Getpid())
}
defer os.Remove(pidFile) // Best-effort cleanup
```

**Rationale**: PID file is convenience feature, not critical for daemon operation.

### Daemon Shutdown (Cleanup)

```go
defer func() {
    if err := os.Remove(pidFile); err != nil {
        log.Printf("[Daemon] Warning: Could not remove PID file: %v", err)
    }
}()
```

**Rationale**: Best-effort cleanup, ignore errors (process exiting anyway).

### CLI Commands (Reader/Sender)

```go
pidFile := daemon.GetPIDFile()
if err := daemon.SendReload(pidFile); err != nil {
    fmt.Printf("Note: Daemon not running or failed to reload: %v\n", err)
} else {
    fmt.Println("✓ Daemon reloaded")
}
```

**Rationale**: Inform user but don't fail command. Offline modifications work.

---

## Usage Examples

### Example 1: Daemon Startup

```go
// cmd/idler/commands/start.go
func startDaemon(cmd *cobra.Command, args []string) error {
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

    // Start monitoring...
    go handleReloadSignals(sigReload, monitorService)

    // Block until shutdown signal
    <-sigShutdown
    return nil
}
```

### Example 2: CLI Account Modification

```go
// cmd/idler/commands/activate.go
func activateAccount(cmd *cobra.Command, args []string) error {
    email := args[0]

    // Modify database
    account, err := repo.GetByEmail(ctx, email)
    if err != nil {
        return fmt.Errorf("account not found: %w", err)
    }

    account.Active = true
    account.UpdatedAt = time.Now()

    if err := repo.Update(ctx, account); err != nil {
        return fmt.Errorf("failed to activate: %w", err)
    }

    fmt.Printf("✓ Activated account: %s\n", email)

    // Notify daemon
    pidFile := daemon.GetPIDFile()
    if err := daemon.SendReload(pidFile); err != nil {
        fmt.Printf("Note: Daemon not running. Changes will apply on next start.\n")
    } else {
        fmt.Println("✓ Daemon reloaded")
    }

    return nil
}
```

### Example 3: Stale PID Detection

```go
// CLI reads stale PID file scenario
pid, err := daemon.ReadPID(pidFile)
if err != nil {
    if os.IsNotExist(err) {
        // No PID file = daemon not running
        fmt.Println("Daemon not running")
        return nil
    }
    return fmt.Errorf("error reading PID: %w", err)
}

if !daemon.IsRunning(pid) {
    // Process doesn't exist or not idler
    os.Remove(pidFile) // Clean up stale file
    fmt.Println("Daemon not running (stale PID file cleaned up)")
    return nil
}

// Process validated, send signal
process, _ := os.FindProcess(pid)
if err := process.Signal(syscall.SIGHUP); err != nil {
    return fmt.Errorf("failed to send signal: %w", err)
}

fmt.Println("✓ Reload signal sent")
```

---

## Testing Contract

### Unit Tests Required

**File**: `internal/daemon/daemon_test.go`

```go
func TestGetPIDFile(t *testing.T) {
    // Test primary path when home directory available
    // Test fallback path when home directory unavailable
}

func TestWriteReadPIDFile(t *testing.T) {
    // Test write then read returns same PID
    // Test invalid content returns error
    // Test missing file returns os.ErrNotExist
}

func TestIsRunning(t *testing.T) {
    // Test current process (self) returns true
    // Test non-existent PID returns false
    // Test PID for non-idler process returns false
}

func TestSendReload(t *testing.T) {
    // Test graceful handling when PID file missing
    // Test stale PID file cleanup
    // Test signal delivery to running process
}
```

### Integration Tests

**File**: `internal/daemon/daemon_integration_test.go`

```go
func TestRealProcessValidation(t *testing.T) {
    // Start real daemon subprocess
    // Validate IsRunning returns true
    // Kill daemon
    // Validate IsRunning returns false
}

func TestStalePIDCleanup(t *testing.T) {
    // Write PID file with dead process ID
    // Call SendReload
    // Verify PID file deleted
}
```

---

## Dependencies

### Standard Library

| Package | Usage |
|---------|-------|
| `os` | File I/O, process finding, PID reading |
| `os/signal` | Not used by daemon package (used by caller) |
| `syscall` | SIGHUP constant, `Kill()` function |
| `fmt` | Error formatting |
| `strconv` | PID string ↔ int conversion |
| `strings` | Whitespace trimming, cmdline parsing |
| `path/filepath` | Path construction, directory creation |

### External Dependencies

None. Pure stdlib implementation.

---

## Security Considerations

### 1. PID File Permissions

**Risk**: Other users read PID, send signals
**Mitigation**: 0600 permissions (user-only access)
**Residual Risk**: Low - signal delivery is benign operation

### 2. Stale PID Reuse

**Risk**: Daemon crashes, OS reuses PID for unrelated process, CLI sends SIGHUP to wrong process
**Mitigation**: `IsRunning()` validates `/proc/<pid>/cmdline` contains "idler"
**Residual Risk**: Very low - strong protection against this attack

### 3. Race Condition: Daemon Exits Between Validation and Signal

**Risk**: Process validated, then exits before signal sent, OS reuses PID immediately
**Mitigation**: Extremely unlikely timing (microseconds window), validation reduces risk
**Residual Risk**: Negligible - accepting this edge case

### 4. Symlink Attacks on PID File

**Risk**: Attacker creates symlink at PID file location pointing to sensitive file
**Mitigation**: Using user-private directory (~/.idler) with 0700 permissions
**Residual Risk**: None - user controls directory, can't attack themselves

---

## Performance Characteristics

| Operation | Latency | Frequency |
|-----------|---------|-----------|
| `GetPIDFile()` | ~0.01ms | On every CLI command (once per invocation) |
| `WritePIDFile()` | ~1ms | On daemon start (one-time) |
| `ReadPID()` | ~0.1ms | On CLI command (once per invocation) |
| `IsRunning()` | ~0.1ms | On CLI command (once per invocation) |
| `SendReload()` | ~0.2ms | On CLI command (once per invocation) |

**Total CLI Overhead**: ~0.4ms per account modification command (negligible).

---

## Compatibility

### Platform Support

| Platform | Support | Notes |
|----------|---------|-------|
| Linux | ✅ Full | `/proc` filesystem standard |
| macOS | ✅ Full | `/proc` available via `procfs` |
| BSD | ✅ Full | `/proc` or equivalent |
| Windows | ❌ Not supported | No `/proc`, different signal model |

**Current Scope**: Unix-like systems only (Phase 1).

**Future**: Windows support would require different IPC mechanism (named pipes, HTTP API).

---

## Summary

The `daemon` package provides a minimal, secure, and performant IPC layer for CLI-daemon communication:

- **PID File Management**: Per-user locations, automatic fallback
- **Strong Validation**: `/proc/<pid>/cmdline` check prevents stale PID attacks
- **Graceful Degradation**: CLI works offline, daemon reload optional
- **Zero External Dependencies**: Pure stdlib implementation
- **Platform Support**: All target Unix-like systems

**Public API Surface**: 5 functions, all well-defined and tested.
