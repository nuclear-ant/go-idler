# Feature Specification: Dynamic Account Management

**Feature Branch**: `001-dynamic-account-management`
**Created**: 2025-10-25
**Status**: Approved
**Input**: Daemon should detect account changes (add/remove/update) without restart

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Add Active Account While Daemon Running (Priority: P1)

A developer adds a new email account and wants the daemon to immediately start monitoring it without restarting.

**Why this priority**: Core functionality - most common operation after initial setup

**Independent Test**: Start daemon with 1 account, run `idler add-account --active`, verify new watcher starts automatically

**Acceptance Scenarios**:

1. **Given** daemon is monitoring 1 account, **When** user runs `idler add-account --active`, **Then** daemon detects change and starts monitoring 2 accounts without restart
2. **Given** daemon is running, **When** user adds account via CLI, **Then** CLI output confirms daemon reloaded and shows watcher count
3. **Given** daemon is monitoring accounts A and B, **When** user adds account C, **Then** accounts A and B remain connected, only C establishes new connection

---

### User Story 2 - Activate/Deactivate Accounts Dynamically (Priority: P1)

A developer wants to temporarily disable monitoring for an account without deleting it.

**Why this priority**: Core functionality - enables flexible monitoring control

**Independent Test**: Start daemon with 2 accounts, deactivate 1, verify watcher stops but account remains in database

**Acceptance Scenarios**:

1. **Given** daemon is monitoring account X, **When** user runs `idler deactivate X`, **Then** watcher for X stops, daemon continues with other accounts
2. **Given** account X is inactive, **When** user runs `idler activate X`, **Then** daemon starts watcher for X without restarting
3. **Given** all accounts are deactivated, **When** last account is activated, **Then** daemon starts from 0 to 1 watcher without restart

---

### User Story 3 - Change Monitored Folder (Priority: P2)

A developer wants to change which folder is monitored (e.g., from INBOX to Sent) without recreating the account.

**Why this priority**: Important for flexibility, but less common than add/activate operations

**Independent Test**: Start daemon monitoring INBOX, change to "Sent" folder, verify watcher reconnects to new folder

**Acceptance Scenarios**:

1. **Given** daemon is monitoring account X (INBOX), **When** user runs `idler update-account X --folder "Sent"`, **Then** watcher reconnects to Sent folder
2. **Given** account X is being modified, **When** folder changes, **Then** other accounts remain unaffected
3. **Given** invalid folder specified, **When** daemon reloads, **Then** watcher attempts connection, logs error, retries with backoff

---

### User Story 4 - Remove Account (Priority: P2)

A developer wants to delete an account and stop monitoring it immediately.

**Why this priority**: Cleanup operation - important but less frequent

**Independent Test**: Start daemon with 2 accounts, remove 1, verify watcher stops and account deleted from database

**Acceptance Scenarios**:

1. **Given** daemon is monitoring accounts A and B, **When** user runs `idler remove-account B`, **Then** watcher for B stops, A continues monitoring
2. **Given** account X is being removed, **When** deletion completes, **Then** CLI confirms "Account removed" and daemon reloaded
3. **Given** only 1 account monitored, **When** account removed, **Then** daemon continues running with 0 watchers

---

### User Story 5 - Graceful Handling When Daemon Offline (Priority: P3)

A developer modifies accounts when the daemon is not running, expecting changes to apply on next startup.

**Why this priority**: Edge case - important for robustness but not core functionality

**Independent Test**: Stop daemon, add/modify accounts, start daemon, verify correct accounts monitored

**Acceptance Scenarios**:

1. **Given** daemon is stopped, **When** user runs `idler activate X`, **Then** CLI succeeds with note about daemon picking up change on next start
2. **Given** multiple account changes made offline, **When** daemon starts, **Then** all changes reflected in initial watcher set
3. **Given** daemon crashed with stale process marker, **When** CLI commands run, **Then** stale marker detected and cleaned up gracefully

---

### Edge Cases

- What happens when daemon receives reload signal while mid-reload? (Set "reload pending" flag, trigger one more reload after current completes)
- What happens when database is locked during reload? (Log error, keep running with old watcher set, retry on next signal)
- What happens when connection fails for new account during reload? (Watcher starts, enters reconnection loop with exponential backoff)
- What happens when user changes credentials? (Watcher detects change, restarts with new credentials)
- What happens when multiple CLI commands run concurrently? (Each sends SIGHUP, daemon uses "reload pending" flag to ensure one final reload after current completes)

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: Daemon MUST reload account configuration when receiving SIGHUP signal without process restart
- **FR-001a**: Daemon MUST use "reload pending" flag to handle concurrent SIGHUP signals, triggering one final reload after current completes
- **FR-002**: Daemon MUST create process marker on startup to enable CLI communication
- **FR-003**: Daemon MUST detect changes in account fields (Active status, Folder, Credentials, Connection config)
- **FR-004**: Daemon MUST restart only affected watchers when account details change
- **FR-005**: Daemon MUST maintain connections for unchanged accounts during reload
- **FR-006**: CLI commands MUST automatically trigger daemon reload after database modifications
- **FR-007**: CLI commands MUST gracefully handle daemon-not-running scenario
- **FR-008**: System MUST detect and clean up stale process markers by validating `/proc/<pid>/cmdline` contains "idler"
- **FR-009**: Reload operation MUST complete within 5 seconds for typical account sets (1-10 accounts)
- **FR-010**: System MUST log all reload operations with account counts and outcomes

### Non-Functional Requirements

- **NFR-001**: Reload operation MUST NOT cause downtime for unchanged watchers (0ms downtime)
- **NFR-002**: Reload MUST NOT interrupt existing connections unnecessarily
- **NFR-003**: Process marker MUST be stored at `~/.idler/daemon.pid` (or `/tmp/idler-$USER.pid` fallback) with 0600 permissions
- **NFR-004**: SIGHUP signal mechanism MUST work on target Unix-like platforms
- **NFR-005**: System MUST remain responsive during reload (health checks continue)

### Key Entities

- **Process Marker**: Identifier enabling inter-process communication
  - Location: `~/.idler/daemon.pid` (per-user, no root required) or `/tmp/idler-$USER.pid` as fallback
  - Format: Plain text integer containing process ID (e.g., "12345\n")
  - Lifecycle: Created on start, deleted on shutdown, cleaned up if stale detected
  - Permissions: User-readable/writable (0600), supports multi-user systems with per-user daemon instances

- **Reload Signal**: Notification mechanism for configuration changes
  - Signal Type: SIGHUP (signal 1) - standard Unix convention for configuration reload
  - Behavior: Non-terminating, triggers handler
  - Delivery: POSIX signal mechanism

- **Account Change Event**: Represents modification requiring reload
  - Types: Created, Updated, Deleted, Activated, Deactivated
  - Detection: Compare old vs new account state
  - Scope: Only active accounts affect watchers

## Success Criteria

### Functionality
- ✅ CLI commands trigger daemon reload automatically (95%+ success rate)
- ✅ Reload completes without dropping unchanged connections (100%)
- ✅ Changed accounts reconnect within 2 seconds (95th percentile)
- ✅ Stale process markers detected and handled gracefully (100%)

### Performance
- ✅ Reload operation completes within 5 seconds for 10 accounts
- ✅ Reload signal delivery latency < 10ms
- ✅ Memory usage unchanged during reload (no leaks)
- ✅ CPU spike during reload < 100ms

### User Experience
- ✅ CLI provides immediate feedback about daemon reload
- ✅ Daemon logs clear messages about reload status
- ✅ Zero user intervention required (automatic notification)
- ✅ Works offline (graceful degradation when daemon stopped)

### Reliability
- ✅ Concurrent CLI commands handled correctly (reload pending flag ensures eventual consistency)
- ✅ Database lock errors handled gracefully (retry on next signal)
- ✅ Invalid account changes logged without crashing daemon
- ✅ 99.9% uptime maintained during reload operations

## Out of Scope

- **Client notifications**: WebSocket clients not notified when accounts reload (future work)
- **Multi-daemon coordination**: Only single daemon supported (Phase 1)
- **Configuration file reload**: Only database changes trigger reload
- **Rollback mechanism**: Failed reload keeps old state, manual intervention required
- **Cross-platform support**: Focuses on Unix-like systems (Phase 1)
- **Distributed systems**: Multi-daemon pub/sub is Phase 4

## Security Considerations

**Process Marker Permissions**: File stored in user directory with 0600 permissions
- Risk: Low - per-user isolation prevents cross-user interference
- Mitigation: Restrict permissions to user-only (owner read/write)

**Signal Hijacking**: Malicious process sends reload signal
- Risk: Low - Reload is benign operation
- Mitigation: None required (no sensitive data exposure)

**Stale Process Reuse**: Daemon crashes, OS reuses process ID
- Risk: Medium - CLI sends signal to wrong process
- Mitigation: Validate process exists AND check `/proc/<pid>/cmdline` contains "idler" before sending signal

## Open Questions

1. **Q**: Should process marker location be configurable?
   - **A**: Start with hardcoded location, make configurable later if needed

2. **Q**: What if user runs two daemons simultaneously?
   - **A**: Document as unsupported in Phase 1, implement proper locking in Phase 2

3. **Q**: Should we retry failed reloads automatically?
   - **A**: No - log error and wait for next signal. Manual intervention required for persistent failures

4. **Q**: How to handle reload during long-running operations?
   - **A**: Signal interrupts wait, reload proceeds immediately

## Clarifications

### Session 2025-10-26

- Q: Which signal mechanism should be used for reload notification? → A: SIGHUP (signal 1)
- Q: What is the exact process marker location and format? → A: ~/.idler/daemon.pid (or /tmp/idler-$USER.pid fallback) containing just PID as integer
- Q: How should stale process markers be validated? → A: Check /proc/<pid>/cmdline contains "idler"
- Q: How should concurrent reload signals be handled? → A: Set "reload pending" flag, trigger one more reload after current completes
- Q: Should daemon require root permissions or use user-specific locations? → A: Use user-specific location: ~/.idler/daemon.pid or /tmp/idler-$USER.pid (per-user daemon)
