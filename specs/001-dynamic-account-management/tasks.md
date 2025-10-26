# Tasks: Dynamic Account Management

**Input**: [spec.md](./spec.md), [plan.md](./plan.md), [data-model.md](./data-model.md), [research.md](./research.md), [quickstart.md](./quickstart.md)
**Prerequisites**: MonitorService exists, Manager.SyncWatchers() exists, CLI commands exist

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: Which user story this task belongs to (US1, US2, US3, US4, US5)
- Exact file paths in descriptions

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Create daemon package with PID file management and signal helpers

- [X] T001 Create `internal/daemon/daemon.go` with GetPIDFile() function (~/.idler/daemon.pid with /tmp fallback)
- [X] T002 [P] Add WritePIDFile(path, pid) function with 0600 permissions to `internal/daemon/daemon.go`
- [X] T003 [P] Add ReadPID(path) function to `internal/daemon/daemon.go`
- [X] T004 [P] Add IsRunning(pid) function with `/proc/<pid>/cmdline` validation to `internal/daemon/daemon.go`
- [X] T005 Add SendReload(pidFile) function with validation + SIGHUP to `internal/daemon/daemon.go`
- [X] T006 [P] Add unit test for daemon.GetPIDFile() - primary path, fallback path
- [X] T007 [P] Add unit test for daemon.WritePIDFile() - valid write, permissions check (0600)
- [X] T008 [P] Add unit test for daemon.ReadPID() - valid PID, invalid PID, missing file
- [X] T009 [P] Add unit test for daemon.IsRunning() - running idler, dead process, non-idler process
- [X] T010 [P] Add unit test for daemon.SendReload() - running daemon, stopped daemon, stale PID cleanup

**Checkpoint**: Daemon package complete with strong PID validation

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Core reload mechanism that ALL user stories depend on

**⚠️ CRITICAL**: No user story work can begin until this phase is complete

- [X] T011 Add MonitorService.Reload() method to `internal/service/monitor.go`
- [X] T012 Add accountChanged() helper function to `internal/imap/manager.go` (compare folder, host, port, TLS, credentials)
- [X] T013 Enhance Manager.SyncWatchers() in `internal/imap/manager.go` to detect changed accounts and restart watchers
- [X] T014 Add PID file write using daemon.GetPIDFile() and daemon.WritePIDFile() to `cmd/idler/commands/start.go`
- [X] T015 Add SIGHUP signal handler with channel to `cmd/idler/commands/start.go`
- [X] T016 Implement "reload pending" flag pattern in SIGHUP handler in `cmd/idler/commands/start.go`
- [X] T017 Add defer os.Remove(pidFile) for cleanup in `cmd/idler/commands/start.go`
- [X] T018 Test: Start daemon, send `kill -HUP $(cat ~/.idler/daemon.pid)`, verify reload logs appear

**Checkpoint**: Foundation ready - daemon can reload configuration dynamically

---

## Phase 3: User Story 1 - Add Active Account (Priority: P1) 🎯 MVP

**Goal**: CLI adds active account, daemon automatically starts monitoring it

**Independent Test**: Start daemon with 1 account, run `idler add-account --active`, verify 2 watchers active

- [X] T019 [US1] Verify `cmd/idler/commands/add_account.go` creates account with Active=true when `--active` flag used
- [X] T020 [US1] Add daemon.SendReload(daemon.GetPIDFile()) call to `cmd/idler/commands/add_account.go` after repo.Create()
- [X] T021 [US1] Add success message "✓ Daemon reloaded" when SendReload succeeds in `add_account.go`
- [X] T022 [US1] Add note message "Note: Daemon not running. Changes will apply on next start." in `add_account.go`
- [X] T023 [US1] Integration test: Start daemon (1 account), add active account, verify 2 watchers
- [X] T024 [US1] Manual test: Add account while daemon running, verify new watcher connects to IMAP
- [X] T025 [US1] Manual test: Add account while daemon stopped, start daemon, verify account monitored
- [X] T026 [US1] Verify unchanged accounts remain connected (0ms downtime) during add operation

**Acceptance**: Adding active account triggers reload, new watcher starts immediately, existing watchers unaffected

---

## Phase 4: User Story 2 - Activate/Deactivate (Priority: P1) 🎯 MVP

**Goal**: CLI activates/deactivates accounts, daemon adds/removes watchers dynamically

**Independent Test**: Start daemon (2 accounts), deactivate 1, verify 1 watcher active

- [X] T027 [P] [US2] Create `cmd/idler/commands/activate.go` command with interactive prompt for email/UUID
- [X] T028 [US2] In activate.go: Load account from repo, set Active=true, call repo.Update()
- [X] T029 [US2] In activate.go: Call daemon.SendReload(daemon.GetPIDFile()) after update
- [X] T030 [US2] In activate.go: Add success message "✓ Account activated" and daemon reload status
- [X] T031 [P] [US2] Create `cmd/idler/commands/deactivate.go` command (mirror activate structure)
- [X] T032 [US2] In deactivate.go: Set Active=false and follow same pattern as activate
- [X] T033 [US2] Register activate and deactivate commands in `cmd/idler/commands/root.go`
- [X] T034 [US2] Integration test: Deactivate account, verify watcher stops
- [X] T035 [US2] Integration test: Activate account, verify watcher starts
- [X] T036 [US2] Manual test: Deactivate all accounts, verify daemon runs with 0 watchers
- [X] T037 [US2] Manual test: Activate from 0 to 1 watcher, verify transition works

**Acceptance**: Activate/deactivate adjusts watchers without restart, unchanged watchers continue

---

## Phase 5: User Story 3 - Change Folder (Priority: P2)

**Goal**: CLI changes monitored folder, daemon reconnects watcher to new folder

**Independent Test**: Start daemon monitoring INBOX, change to "Sent", verify watcher reconnects

- [X] T038 [US3] Create `cmd/idler/commands/update_account.go` command with interactive prompt
- [X] T039 [US3] In update_account.go: Add `--folder` flag for folder changes
- [X] T040 [US3] In update_account.go: Load account, update Folder field, validate non-empty
- [X] T041 [US3] In update_account.go: Call repo.Update(), then daemon.SendReload(daemon.GetPIDFile())
- [X] T042 [US3] In update_account.go: Add success/error messages
- [X] T043 [US3] Register update-account command in `cmd/idler/commands/root.go`
- [X] T044 [US3] Integration test: Change folder, verify old watcher stops, new watcher starts
- [X] T045 [US3] Manual test: Change from INBOX to Sent, verify messages from Sent folder arrive
- [X] T046 [US3] Manual test: Change to invalid folder, verify watcher logs error and retries with backoff
- [X] T047 [US3] Verify other accounts remain unaffected during folder change

**Acceptance**: Folder change triggers watcher restart, reconnects to new folder

---

## Phase 6: User Story 4 - Remove Account (Priority: P2)

**Goal**: CLI removes account, daemon stops watcher immediately

**Independent Test**: Start daemon (2 accounts), remove 1, verify 1 watcher active

- [X] T048 [US4] Create `cmd/idler/commands/remove_account.go` command with interactive prompt
- [X] T049 [US4] In remove_account.go: Load account, display details, ask for confirmation
- [X] T050 [US4] In remove_account.go: Add `--force` flag to skip confirmation
- [X] T051 [US4] In remove_account.go: Call repo.Delete(), then daemon.SendReload(daemon.GetPIDFile())
- [X] T052 [US4] In remove_account.go: Add success message "Account removed" and daemon reload status
- [X] T053 [US4] Register remove-account command in `cmd/idler/commands/root.go`
- [X] T054 [US4] Integration test: Remove account, verify watcher stops immediately
- [X] T055 [US4] Manual test: Remove last account, verify daemon runs with 0 watchers
- [X] T056 [US4] Manual test: Remove account while receiving mail, verify watcher stops cleanly

**Acceptance**: Account removal stops watcher immediately, other watchers continue

---

## Phase 7: User Story 5 - Graceful Offline Handling (Priority: P3)

**Goal**: CLI commands work when daemon stopped, changes apply on next startup

**Independent Test**: Stop daemon, activate account, start daemon, verify account monitored

- [ ] T057 [US5] Verify all CLI commands (activate, deactivate, update, remove, add) handle SendReload() errors gracefully
- [ ] T058 [US5] Update all CLI success messages to note "Daemon will pick up changes on next start" when SendReload fails
- [ ] T059 [US5] Verify daemon.SendReload() returns nil (not error) when PID file missing
- [ ] T060 [US5] Verify daemon.IsRunning() detects stale PID via `/proc/<pid>/cmdline` check
- [ ] T061 [US5] Verify daemon.SendReload() cleans up stale PID files automatically
- [ ] T062 [US5] Integration test: Stop daemon, activate account, start daemon, verify watcher started
- [ ] T063 [US5] Integration test: Multiple changes offline, verify all applied on startup
- [ ] T064 [US5] Manual test: Kill daemon leaving stale PID, run CLI command, verify stale PID cleaned up
- [ ] T065 [US5] Manual test: Crash daemon, run multiple CLI commands, start daemon, verify all changes applied

**Acceptance**: CLI commands succeed offline, stale PIDs cleaned up, changes applied on next startup

---

## Phase 8: Edge Cases & Robustness

**Purpose**: Handle concurrent signals, database locks, and error scenarios

- [ ] T066 Test concurrent CLI commands: Run 3 add-account commands rapidly, verify reload pending flag works
- [ ] T067 Test reload during reload: Send SIGHUP while reload in progress, verify pending flag triggers second reload
- [ ] T068 Test database lock: Lock database (manually or via test), trigger reload, verify error logged and daemon continues
- [ ] T069 Test connection failure during reload: Add account with invalid credentials, verify watcher enters retry loop
- [ ] T070 Test credential change: Update account password, verify watcher restarts with new credentials
- [ ] T071 Verify accountChanged() detects changes in: Folder, Host, Port, UseTLS, Password, OAuth2Token
- [ ] T072 Verify accountChanged() returns false for unchanged accounts (preserve connections)

**Acceptance**: Edge cases handled gracefully, no crashes or data loss

---

## Phase 9: Documentation & Polish

**Purpose**: Update docs, add helpful logging, improve UX

- [X] T073 [P] Update `docs/CLI.md` with new commands (activate, deactivate, update-account, remove-account)
- [X] T074 [P] Add "Hot Reload" section to README explaining SIGHUP mechanism and PID file location
- [X] T075 [P] Update `cmd/idler/commands/start.go` help text to mention PID file location (~/.idler/daemon.pid)
- [X] T076 [P] Add structured logging for reload operations: account count before/after, duration
- [X] T077 [P] Add logging for watcher changes: "Watcher started for X", "Watcher stopped for Y", "Watcher restarted for Z (folder changed)"
- [X] T078 [P] Add logging for stale PID cleanup: "Cleaned up stale PID file"
- [X] T079 Verify all logs follow format: `[Component] Message` (e.g., `[Daemon] Reload complete: 3 watchers active`)

**Acceptance**: Documentation complete, logs clear and actionable

---

## Phase 10: Performance Validation

**Purpose**: Verify performance goals met

- [ ] T080 Benchmark: Reload 10 accounts, verify completes within 5 seconds
- [ ] T081 Benchmark: Reload 100 accounts, verify completes within reasonable time
- [ ] T082 Verify unchanged watchers have 0ms downtime (stay connected) during reload
- [ ] T083 Verify changed watcher reconnects within 2 seconds (95th percentile)
- [ ] T084 Memory leak test: Run 100 reload operations, verify memory stable
- [ ] T085 CPU spike test: Measure CPU during reload, verify < 100ms spike
- [ ] T086 Signal delivery latency: Verify SIGHUP delivery < 10ms
- [ ] T087 **FINAL DOCS VERIFICATION**: Review ALL documentation (README, CLI.md, package docs) to ensure they match implemented changes and update if needed

**Acceptance**: All performance goals met per NFRs

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies - can start immediately
- **Foundational (Phase 2)**: Depends on Setup (Phase 1) - BLOCKS all user stories
- **User Stories (Phase 3-7)**: All depend on Foundational (Phase 2) completion
  - User stories can then proceed in parallel (if staffed)
  - Or sequentially in priority order (P1 → P1 → P2 → P2 → P3)
- **Edge Cases (Phase 8)**: Depends on at least US1 and US2 completion
- **Documentation (Phase 9)**: Can proceed in parallel with user stories (marked [P])
- **Performance (Phase 10)**: Depends on all user stories being complete

### User Story Dependencies

- **User Story 1 (US1 - P1)**: Independent, depends only on Foundational phase
- **User Story 2 (US2 - P1)**: Independent, depends only on Foundational phase
- **User Story 3 (US3 - P2)**: Independent, depends only on Foundational phase
- **User Story 4 (US4 - P2)**: Independent, depends only on Foundational phase
- **User Story 5 (US5 - P3)**: Depends on other user stories (tests offline behavior of their commands)

### Within Each Phase

- Setup: T001-T005 sequential (building daemon package), T006-T010 parallel (independent tests)
- Foundational: T011-T013 can be parallel (different files), T014-T017 sequential (same file), T018 last (integration test)
- User Story phases: Command creation tasks can be parallel within story, integration tests at end

### Parallel Opportunities

```bash
# Phase 1: Tests in parallel after implementation
Task T006: Unit test GetPIDFile()     [P]
Task T007: Unit test WritePIDFile()   [P]
Task T008: Unit test ReadPID()        [P]
Task T009: Unit test IsRunning()      [P]
Task T010: Unit test SendReload()     [P]

# Phase 2: Core components in parallel
Task T011: MonitorService.Reload()    [P] (different file)
Task T012: accountChanged() helper    [P] (different file)

# Phase 4: Create both commands in parallel
Task T027: Create activate.go         [P]
Task T031: Create deactivate.go       [P]

# Phase 9: Documentation in parallel with development
Task T073: Update CLI.md              [P]
Task T074: Update README              [P]
Task T075: Update help text           [P]
Task T076: Add reload logging         [P]
Task T077: Add watcher logging        [P]
Task T078: Add cleanup logging        [P]

# Multiple developers can work on different user stories simultaneously
Developer A: User Story 1 (Phase 3)
Developer B: User Story 2 (Phase 4)
Developer C: User Story 3 (Phase 5)
```

---

## Implementation Strategy

### MVP First (P1 User Stories Only)

1. **Complete Phase 1**: Setup (daemon package) - ~30 minutes
2. **Complete Phase 2**: Foundational (core reload) - ~1 hour
3. **Complete Phase 3**: User Story 1 (Add Account) - ~45 minutes
4. **Complete Phase 4**: User Story 2 (Activate/Deactivate) - ~1 hour
5. **STOP and VALIDATE**: Test P1 stories work independently
6. **Deploy/demo if ready** - MVP complete!

**Total MVP Time**: ~4 hours

### Incremental Delivery

1. **Foundation Ready**: Setup + Foundational → Daemon can reload
2. **MVP Release**: Add US1 + US2 → Core hot reload functionality
3. **Enhanced Release**: Add US3 + US4 → Full account management
4. **Polished Release**: Add US5 + Edge Cases + Docs → Production-ready

### Parallel Team Strategy

With 3 developers after Foundational phase completes:

- **Developer A**: User Story 1 + User Story 3 (add/update accounts)
- **Developer B**: User Story 2 + User Story 4 (activate/remove accounts)
- **Developer C**: User Story 5 + Edge Cases + Documentation

**Total Time**: ~6 hours with parallel execution

---

## Manual Testing Checklist

Run through these scenarios before marking feature complete:

### P1 Critical Scenarios
- [ ] **Add active account**: Start daemon (1 account), add active account, verify 2 watchers, no restart
- [ ] **Activate account**: Start daemon (1 inactive, 1 active), activate inactive, verify 2 watchers
- [ ] **Deactivate account**: Start daemon (2 active), deactivate 1, verify 1 watcher
- [ ] **Zero downtime**: Verify unchanged watchers never disconnect during any operation

### P2 Important Scenarios
- [ ] **Change folder**: Start daemon (INBOX), change to "Sent", verify watcher reconnects
- [ ] **Change credentials**: Start daemon, change password, verify watcher reconnects with new password
- [ ] **Remove account**: Start daemon (2 accounts), remove 1, verify 1 watcher

### P3 Robustness Scenarios
- [ ] **Offline changes**: Stop daemon, activate account, start daemon, verify watcher started
- [ ] **Stale PID cleanup**: Kill daemon leaving PID file, run CLI command, verify PID cleaned up gracefully
- [ ] **Multiple offline changes**: Stop daemon, run 3 CLI commands, start daemon, verify all applied

### Edge Cases
- [ ] **Concurrent commands**: Run 2 CLI commands simultaneously, verify reload pending flag works
- [ ] **Invalid folder**: Change to invalid folder, verify watcher logs error and retries with backoff
- [ ] **Database locked**: Lock database (manually), trigger reload, verify daemon logs error and continues
- [ ] **Zero watchers**: Deactivate all accounts, verify daemon runs with 0 watchers

---

## Performance Validation Checklist

- [ ] Reload 10 accounts completes within 5 seconds
- [ ] Unchanged watchers have 0ms downtime during reload
- [ ] Changed watcher reconnects within 2 seconds (95th percentile)
- [ ] Memory usage stable during reload (no leaks)
- [ ] CPU spike during reload < 100ms
- [ ] SIGHUP delivery latency < 10ms
- [ ] 99.9% daemon uptime maintained during reload operations

---

## Rollout Checklist

### Code Complete
- [ ] All P1 user stories implemented and tested (US1, US2)
- [ ] All P2 user stories implemented and tested (US3, US4)
- [ ] P3 user story implemented and tested (US5)
- [ ] Edge cases handled (Phase 8)
- [ ] Unit tests passing (go test ./...)
- [ ] Integration tests passing
- [ ] Manual test checklist complete

### Quality Gates
- [ ] Constitution compliance verified (Clean Architecture, No Polling, Goroutines, Documentation)
- [ ] Performance validation passed (all metrics within targets)
- [ ] Security review complete (PID validation, permissions, signal handling)
- [ ] No compiler warnings or linter errors

### Documentation
- [ ] CLI.md updated with new commands
- [ ] README updated with hot reload section
- [ ] Help text accurate for all commands
- [ ] Logs clear and actionable

### Deployment Ready
- [ ] P1 stories ready for production use
- [ ] P2 stories tested and stable
- [ ] P3 edge cases handled gracefully
- [ ] Rollback plan documented (restart daemon with old code)

---

## Success Metrics (from spec.md)

### Functionality ✅
- CLI commands trigger daemon reload automatically (95%+ success rate)
- Reload completes without dropping unchanged connections (100%)
- Changed accounts reconnect within 2 seconds (95th percentile)
- Stale process markers detected and handled gracefully (100%)

### Performance ✅
- Reload operation completes within 5 seconds for 10 accounts
- Reload signal delivery latency < 10ms
- Memory usage unchanged during reload (no leaks)
- CPU spike during reload < 100ms

### User Experience ✅
- CLI provides immediate feedback about daemon reload
- Daemon logs clear messages about reload status
- Zero user intervention required (automatic notification)
- Works offline (graceful degradation when daemon stopped)

### Reliability ✅
- Concurrent CLI commands handled correctly (reload pending flag)
- Database lock errors handled gracefully (retry on next signal)
- Invalid account changes logged without crashing daemon
- 99.9% uptime maintained during reload operations

---

## Notes

- **[P] marker**: Tasks that can run in parallel (different files, no dependencies)
- **[Story] label**: Maps task to specific user story for traceability
- **Task IDs**: Sequential T001-T086 for tracking
- **Checkpoints**: Stop and validate after each phase
- **MVP scope**: Phases 1-4 (Setup + Foundational + US1 + US2) = ~4 hours
- **Full feature**: All 10 phases = ~6 hours with parallel execution

**Philosophy**: Deliver value incrementally, test independently, maintain zero downtime.
