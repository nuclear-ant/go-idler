# Service Package

## Overview

The Service package provides business logic coordination between domain entities and infrastructure components. It implements application use cases by orchestrating repository, IMAP, and broadcaster operations.

**Location**: `internal/service/`

**Key Features**:
- Coordinates repository, IMAP manager, and broadcaster
- Manages service lifecycle (start, stop)
- Handles OAuth2 token refresh (placeholder)
- Graceful shutdown with resource cleanup

## Components

### MonitorService (`monitor.go`)

Coordinates IMAP monitoring for all active accounts.

**Responsibilities**:
- Load active accounts from repository
- Start IMAP watchers via manager
- Consume messages from IMAP manager
- Broadcast messages via configured broadcaster
- Handle errors without stopping service

**Architecture**:
```
Repository → MonitorService → IMAP Manager → Broadcaster
             (orchestrates)    (watchers)     (output)
```

**Key Methods**:
- `NewMonitorService(repo, broadcaster)` - Create service
- `Start()` - Load accounts and start monitoring
- `Stop()` - Graceful shutdown
- `ActiveWatcherCount()` - Get active watcher count

**Example Usage**:
```go
// Create service
service := NewMonitorService(repo, broadcaster)

// Start monitoring
if err := service.Start(); err != nil {
    log.Fatalf("Failed to start: %v", err)
}

// Service runs in background
log.Printf("Monitoring %d accounts", service.ActiveWatcherCount())

// Graceful shutdown
service.Stop()
```

## Lifecycle

**Startup**:
1. Service created with repository and broadcaster
2. `Start()` called
3. Load active accounts from repository
4. Sync IMAP watchers with accounts
5. Start message processing goroutine
6. Return (service runs in background)

**Runtime**:
1. IMAP watchers detect new messages
2. Messages sent to manager's aggregated channel
3. Service consumes from channel
4. Service broadcasts each message
5. Errors logged but service continues

**Shutdown**:
1. `Stop()` called
2. Cancel service context
3. Close IMAP manager (stops all watchers)
4. Close broadcaster
5. Wait for goroutines to finish

## Message Processing

**Flow**:
```
IMAP Manager → manager.Messages() → processMessages() → Broadcaster
              (channel)              (goroutine)        (output)
```

**Error Handling**:
- Broadcast errors are logged but don't stop processing
- Context cancellation stops message loop gracefully
- Channel closure signals normal shutdown

## OAuth2 Token Refresh

**Current Status**: Placeholder implementation

**Design**:
- Service provides `refreshOAuth2Token` to IMAP manager
- Called by watchers when tokens expire soon
- Should use OAuth2 client to refresh tokens
- Updates credentials in repository

**Future Implementation**:
```go
func (s *MonitorService) refreshOAuth2Token(ctx, acc) (*Credentials, error) {
    // 1. Call OAuth2 provider with refresh token
    newToken, err := oauth2Client.RefreshToken(acc.Credentials.OAuth2RefreshToken)

    // 2. Create new credentials
    newCreds := account.NewOAuth2Credentials(newToken, ...)

    // 3. Update in repository
    err = s.repo.UpdateCredentials(ctx, acc.ID, newCreds)

    // 4. Return new credentials to watcher
    return newCreds, nil
}
```

## Integration Points

**Repository** - See [Repository Package](repository.md):
- Load active accounts via `GetActive()`
- Update credentials via `UpdateCredentials()` (OAuth2 refresh)

**IMAP Manager** - See [IMAP Package](imap.md):
- Sync watchers with account list
- Consume messages from aggregated channel
- Provide token refresh function

**Broadcaster** - See [Broadcaster Package](broadcaster.md):
- Broadcast each message to output
- Handle broadcast errors gracefully

**Message Domain** - See [Message Domain](../domains/message.md):
- Process `EmailMessage` value objects
- Pass through from IMAP to broadcaster

## Configuration

**Service Creation**:
- `repo` - Account repository implementation
- `broadcaster` - Message broadcaster implementation

**IMAP Manager**:
- Buffer size: 100 messages (hardcoded)
- Token refresh function: Service provides

**Context**:
- Service creates root context with cancellation
- Context passed to all operations
- Cancel triggers graceful shutdown

## Error Handling

**Startup Errors**:
- Repository failure: Return error, don't start
- IMAP sync failure: Return error, don't start

**Runtime Errors**:
- Broadcast failure: Log error, continue processing
- Token refresh failure: Log error, watcher retries later

**Shutdown Errors**:
- IMAP close error: Log error, continue shutdown
- Broadcaster close error: Log error, continue shutdown

## Performance Considerations

**Concurrency**:
- Message processing runs in separate goroutine
- IMAP watchers run in their own goroutines
- Service coordinates via channels

**Resource Management**:
- Context cancellation stops all operations
- Sleep during shutdown is temporary (TODO: use WaitGroup)
- Resources released even if errors occur

**Scalability**:
- One watcher per account (goroutine per watcher)
- Buffered channel prevents blocking
- Broadcaster must handle throughput
