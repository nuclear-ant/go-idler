# Tasks: Dynamic Account Management

**Input**: [spec.md](./spec.md), [plan.md](./plan.md)
**Prerequisites**: MonitorService exists, Manager.SyncWatchers() exists, CLI commands exist

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: Which user story this task belongs to
- Exact file paths in descriptions

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Create signal helper package used by all user stories

- [ ] T001 Create `internal/daemon/signal.go` with ReadPID(), IsRunning(), SendReload() functions
- [ ] T002 [P] Add unit tests for daemon.ReadPID() - valid PID, invalid PID, missing file
- [ ] T003 [P] Add unit tests for daemon.IsRunning() - running process, dead process, invalid PID
- [ ] T004 [P] Add unit tests for daemon.SendReload() - running daemon, stopped daemon, stale PID file

**Checkpoint**: Signal helper package complete and tested

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Core reload mechanism that ALL user stories depend on

**⚠️ CRITICAL**: No user story work can begin until this phase is complete

- [ ] T005 Add MonitorService.Reload() method to `internal/service/monitor.go`
- [ ] T006 Add accountChanged() helper function to `internal/imap/manager.go`
- [ ] T007 Enhance Manager.SyncWatchers() in `internal/imap/manager.go` with change detection
- [ ] T008 Add SIGHUP handler to `cmd/idler/commands/start.go` (PID file write + signal listener)
- [ ] T009 Test: Start daemon, send `kill -HUP $(cat ./idler.pid)`, verify reload logs appear

**Checkpoint**: Foundation ready - user story implementation can now begin

---

## Phase 3: User Story 1 - Add Active Account (Priority: P1) 🎯 MVP

**Goal**: CLI adds active account, daemon automatically starts monitoring it

**Independent Test**: Start daemon with 1 account, run `idler add-account --active`, verify 2 watchers active

- [ ] T010 Verify `add-account.go` creates account with Active=true when `--active` flag used
- [ ] T011 Add `daemon.SendReload()` call to `cmd/idler/commands/add_account.go` after repo.Create()
- [ ] T012 Add success message "✓ Daemon reloaded" when reload succeeds
- [ ] T013 Add note message when daemon not running
- [ ] T014 Integration test: Start daemon (1 account), add active account, verify 2 watchers
- [ ] T015 Manual test: Add account while daemon running, verify new watcher connects to IMAP
- [ ] T016 Manual test: Add account while daemon stopped, start daemon, verify account monitored

**Acceptance**: Adding active account triggers reload, new watcher starts immediately

---

## Phase 4: User Story 2 - Activate/Deactivate (Priority: P1) 🎯 MVP

**Goal**: CLI activates/deactivates accounts, daemon adds/removes watchers dynamically

**Independent Test**: Start daemon (2 accounts), deactivate 1, verify 1 watcher active

- [ ] T017 Create `cmd/idler/commands/activate.go` command
- [ ] T018 - Interactive prompt or positional arg for email/UUID
- [ ] T019 - Load account from repo, call account.Activate(), repo.Update()
- [ ] T020 - Call daemon.SendReload() after update
- [ ] T021 - Success/error messages
- [ ] T022 Create `cmd/idler/commands/deactivate.go` command (mirror activate structure)
- [ ] T023 Register both commands in `cmd/idler/commands/root.go`
- [ ] T024 Integration test: Deactivate account, verify watcher stops
- [ ] T025 Integration test: Activate account, verify watcher starts
- [ ] T026 Manual test: Deactivate all accounts, verify daemon runs with 0 watchers
- [ ] T027 Manual test: Activate account, verify watcher connects and receives mail

**Acceptance**: Activate/deactivate adjusts watchers without restart

---

## Phase 5: User Story 3 - Change Folder (Priority: P2)

**Goal**: CLI changes monitored folder, daemon reconnects watcher to new folder

**Independent Test**: Start daemon monitoring INBOX, change to "Sent", verify watcher reconnects

- [ ] T028 Create `cmd/idler/commands/update_account.go` command
- [ ] T029 - Add `--folder` flag for folder changes
- [ ] T030 - Load account, update folder, validate folder name (non-empty, <255 chars)
- [ ] T031 - Call repo.Update(), then daemon.SendReload()
- [ ] T032 - Success/error messages
- [ ] T033 Register command in `cmd/idler/commands/root.go`
- [ ] T034 Integration test: Change folder, verify old watcher stops, new watcher starts
- [ ] T035 Manual test: Change from INBOX to Sent, verify messages from Sent folder arrive
- [ ] T036 Manual test: Change to invalid folder, verify watcher logs error and retries

**Acceptance**: Folder change reconnects watcher to new folder

---

## Phase 6: User Story 4 - Remove Account (Priority: P2)

**Goal**: CLI removes account, daemon stops watcher immediately

**Independent Test**: Start daemon (2 accounts), remove 1, verify 1 watcher active

- [ ] T037 Create `cmd/idler/commands/remove_account.go` command
- [ ] T038 - Interactive prompt or positional arg for email/UUID
- [ ] T039 - Show account details, ask for confirmation
- [ ] T040 - Add `--force` flag to skip confirmation
- [ ] T041 - Call repo.Delete(), then daemon.SendReload()
- [ ] T042 - Success/error messages
- [ ] T043 Register command in `cmd/idler/commands/root.go`
- [ ] T044 Integration test: Remove account, verify watcher stops
- [ ] T045 Manual test: Remove last account, verify daemon runs with 0 watchers
- [ ] T046 Manual test: Remove account while receiving mail, verify watcher stops immediately

**Acceptance**: Account removal stops watcher immediately

---

## Phase 7: User Story 5 - Graceful Offline Handling (Priority: P3)

**Goal**: CLI commands work when daemon stopped, changes apply on next startup

**Independent Test**: Stop daemon, activate account, start daemon, verify account monitored

- [ ] T047 Verify all CLI commands (activate, deactivate, update, remove) handle SendReload() errors gracefully
- [ ] T048 Update success messages to note when daemon not running
- [ ] T049 Integration test: Stop daemon, activate account, start daemon, verify watcher started
- [ ] T050 Integration test: Multiple changes offline, verify all applied on startup
- [ ] T051 Manual test: Kill daemon (leave stale PID file), run CLI command, verify stale PID cleaned up
- [ ] T052 Manual test: Crash daemon, run multiple CLI commands, start daemon, verify all changes applied

**Acceptance**: CLI commands succeed offline, changes applied on next daemon start

---

## Phase 8: Documentation & Polish

**Purpose**: Update docs and add examples

- [ ] T053 Update `docs/CLI.md` with new commands (activate, deactivate, update-account, remove-account)
- [ ] T054 Add "Hot Reload" section to README explaining SIGHUP mechanism
- [ ] T055 Update `cmd/idler/commands/start.go` help text to mention PID file location
- [ ] T056 Add logging for change detection (e.g., "Folder changed: INBOX → Sent")
- [ ] T057 Add metric logging for reload operations (duration, watcher count changes)

**Acceptance**: Documentation complete, logs helpful for debugging

---

## Phase 9: Future Preparation (Optional)

**Purpose**: Prepare for Redis pub/sub support

- [ ] T058 Add SubscribeToChanges() to account.Repository interface (returns error for now)
- [ ] T059 Implement SubscribeToChanges() for SQLite repository (returns "not supported" error)
- [ ] T060 Update MonitorService.Start() to check for SubscribeToChanges() support
- [ ] T061 Document: SQLite uses SIGHUP, Redis will use pub/sub

**Acceptance**: Repository abstraction ready for Redis pub/sub when implemented

---

## Manual Testing Checklist

Run through these scenarios before marking feature complete:

- [ ] **Add active account**: Start daemon (1 account), add active account, verify 2 watchers, no restart
- [ ] **Activate account**: Start daemon (1 inactive, 1 active), activate inactive, verify 2 watchers
- [ ] **Deactivate account**: Start daemon (2 active), deactivate 1, verify 1 watcher
- [ ] **Change folder**: Start daemon (INBOX), change to "Sent", verify watcher reconnects
- [ ] **Change credentials**: Start daemon, change password, verify watcher reconnects with new password
- [ ] **Remove account**: Start daemon (2 accounts), remove 1, verify 1 watcher
- [ ] **Offline changes**: Stop daemon, activate account, start daemon, verify watcher started
- [ ] **Stale PID**: Kill daemon leaving PID file, run CLI command, verify PID cleaned up gracefully
- [ ] **Concurrent commands**: Run 2 CLI commands simultaneously, verify both trigger reload without conflict
- [ ] **Invalid folder**: Change to invalid folder, verify watcher logs error and retries with backoff
- [ ] **Database locked**: Lock database (manually), trigger reload, verify daemon logs error and continues
- [ ] **Zero watchers**: Deactivate all accounts, verify daemon runs with 0 watchers

## Performance Validation

- [ ] Reload 10 accounts completes within 5 seconds
- [ ] Unchanged watchers have 0ms downtime during reload
- [ ] Changed watcher reconnects within 2 seconds (95th percentile)
- [ ] Memory usage stable during reload (no leaks)
- [ ] CPU spike during reload < 100ms

## Rollout Checklist

- [ ] All P1 user stories implemented and tested
- [ ] P2 user stories implemented and tested
- [ ] P3 user story implemented and tested (or documented as future work)
- [ ] Unit tests passing
- [ ] Integration tests passing
- [ ] Manual test checklist complete
- [ ] Documentation updated
- [ ] Constitution compliance verified
- [ ] Performance validation passed
