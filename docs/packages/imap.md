# IMAP Package

## Overview

The IMAP package provides real-time email monitoring using IMAP IDLE for multiple accounts. It handles connection management, authentication (including OAuth2), automatic reconnection, and message notification aggregation.

**Location**: `internal/imap/`

**Key Features**:
- IMAP IDLE protocol for real-time push notifications
- Multi-account monitoring with centralized management
- Automatic reconnection with exponential backoff
- OAuth2 token refresh support
- Per-account folder selection
- Graceful shutdown and error handling

## Architecture

```
┌─────────────────────────────────────────────────┐
│               Manager                            │
│  - Coordinates multiple watchers                │
│  - Aggregates messages to single channel        │
│  - Handles watcher lifecycle                    │
└───────────┬─────────────────────────────────────┘
            │
            │ manages
            ├─────────────┬──────────────┬─────────
            │             │              │
     ┌──────▼──────┐ ┌───▼────────┐ ┌──▼─────────┐
     │  Watcher 1  │ │ Watcher 2  │ │ Watcher N  │
     │  Account A  │ │ Account B  │ │ Account N  │
     └──────┬──────┘ └───┬────────┘ └──┬─────────┘
            │            │              │
     ┌──────▼──────┐ ┌───▼────────┐ ┌──▼─────────┐
     │   Client    │ │   Client   │ │   Client   │
     │ IMAP IDLE   │ │ IMAP IDLE  │ │ IMAP IDLE  │
     └─────────────┘ └────────────┘ └────────────┘
```

## Components

### Manager (`manager.go`)

The Manager coordinates multiple IMAP watchers and aggregates their messages.

**Responsibilities**:
- Start/stop watchers for individual accounts
- Synchronize watchers with account list (add new, remove old)
- Aggregate messages from all watchers into single channel
- Graceful shutdown of all watchers

**Key Methods**:
- `NewManager(bufferSize, tokenRefreshFunc)` - Create manager with message buffer
- `StartWatcher(account)` - Start monitoring an account
- `StopWatcher(accountUUID)` - Stop monitoring an account
- `SyncWatchers(accounts)` - Sync watchers with account list
- `Messages()` - Get channel for receiving aggregated messages
- `ActiveWatcherCount()` - Get number of active watchers
- `Close()` - Gracefully shut down all watchers

**Example Usage**:
```go
// Create manager with 100-message buffer and token refresh function
manager := NewManager(100, tokenRefreshFunc)

// Fetch active accounts from repository
accounts, _ := repo.GetActive(ctx)

// Start watchers for all active accounts
manager.SyncWatchers(accounts)

// Receive messages from all accounts
for msg := range manager.Messages() {
    log.Printf("New email in account %s: %s", msg.AccountUUID, msg.Subject)
}

// Shutdown when done
manager.Close()
```

### Watcher (`watcher.go`)

The Watcher monitors a single email account using IMAP IDLE.

**Responsibilities**:
- Maintain IMAP connection for one account
- Run IMAP IDLE to receive real-time notifications
- Automatic reconnection with exponential backoff (1s → 60s max)
- OAuth2 token refresh when needed
- Extract email metadata and create EmailMessage
- Send messages to aggregated channel

**Key Features**:
- **IDLE timeout**: Restarts IDLE every 29 minutes (RFC 2177)
- **Exponential backoff**: 1s, 2s, 4s, 8s, 16s, 32s, 60s (max)
- **Token refresh**: Calls refresh function before connection if needed
- **Folder-specific**: Monitors the folder specified in account config

**Key Methods**:
- `NewWatcher(account, messages, tokenRefreshFunc)` - Create watcher
- `Start(ctx)` - Start monitoring (blocking)
- `Stop()` - Stop monitoring gracefully

**TokenRefreshFunc Type**:
```go
type TokenRefreshFunc func(ctx context.Context, acc *account.Account) (*account.Credentials, error)
```

### Client (`client.go`)

The Client wraps the IMAP connection and provides high-level operations.

**Responsibilities**:
- Establish TLS/non-TLS connection to IMAP server
- Authenticate with password, app password, or OAuth2
- Select folder for monitoring
- Run IMAP IDLE
- Fetch message metadata

**Authentication Support**:
- **Password**: Plain password (legacy, not recommended)
- **App Password**: Provider-specific app passwords (Gmail, Outlook, Yahoo)
- **OAuth2**: XOAUTH2 SASL mechanism (modern, most secure)

**Key Methods**:
- `NewClient(ctx, account)` - Connect and authenticate
- `SelectFolder(folder)` - Select folder to monitor
- `Idle(ctx)` - Run IMAP IDLE, returns channel for new message notifications
- `FetchMessageMetadata(seqNum)` - Fetch metadata for a message
- `Close()` - Close connection

### OAuth2 Support (`oauth2.go`)

Provides OAuth2 authentication using the XOAUTH2 SASL mechanism.

**Supported Providers**:
- Gmail
- Outlook/Office365
- Yahoo
- Any provider supporting XOAUTH2

**Token Refresh**:
- Watcher checks `account.NeedsOAuth2Refresh()` before connecting
- Calls `TokenRefreshFunc` if token expires within 5 minutes
- Updates account credentials with new tokens

## Message Flow

1. **Account created** with Active=true and Folder="INBOX"
2. **Manager.SyncWatchers()** called with active accounts
3. **Manager starts Watcher** for each account in goroutine
4. **Watcher creates Client** and connects to IMAP server
5. **Client selects folder** (e.g., "INBOX")
6. **Client runs IDLE** and waits for notifications
7. **IMAP server sends notification** when new message arrives
8. **Watcher fetches metadata** (sender, subject, timestamp)
9. **Watcher creates EmailMessage** with account UUID and metadata
10. **Watcher sends message** to Manager's aggregated channel
11. **Consumer receives message** from `manager.Messages()` channel
12. **Message broadcasted** to WebSocket clients (future)

## Error Handling

**Connection Errors**:
- Watcher automatically reconnects with exponential backoff
- Logs connection failures
- Continues retrying until Stop() called or context cancelled

**Authentication Errors**:
- OAuth2 token expired → Calls TokenRefreshFunc
- Invalid credentials → Logs error and continues retrying
- Permanent auth failure → Continues retrying (operator must fix)

**IDLE Errors**:
- IDLE timeout (29 minutes) → Restarts IDLE automatically
- Network interruption → Reconnects with backoff
- Server disconnect → Reconnects with backoff

**Message Handling Errors**:
- Failed to fetch metadata → Logs error, continues monitoring
- Buffer full → Drops message (non-blocking send)

## Configuration

**From Account Entity**:
- `IMAPConfig.Host` - IMAP server hostname
- `IMAPConfig.Port` - IMAP server port (993 for TLS)
- `IMAPConfig.UseTLS` - Use TLS connection (recommended: true)
- `IMAPConfig.Username` - IMAP username (usually email)
- `Folder` - Folder to monitor (e.g., "INBOX", "[Gmail]/All Mail")
- `Credentials.Type` - Authentication type (password/app_password/oauth2)
- `Credentials.*` - Auth-specific credentials

**Manager Configuration**:
- `bufferSize` - Message channel buffer size (e.g., 100-1000)
- `tokenRefreshFunc` - Function to refresh OAuth2 tokens (optional)

## Integration Points

**Account Domain** - See [Account Domain](../domains/account.md):
- Uses Account entity for IMAP connection settings
- Uses IMAPConfig for server connection
- Uses Credentials for authentication
- Respects Folder field for which folder to monitor
- Calls NeedsOAuth2Refresh() for token management

**Message Domain** - See [Message Domain](../domains/message.md):
- Creates EmailMessage instances for new emails
- Includes AccountUUID to identify source account
- Includes sender, subject, timestamp metadata

**Repository**:
- Manager queries active accounts via `repo.GetActive()`
- TokenRefreshFunc updates credentials via `repo.UpdateCredentials()`
- Service layer syncs watchers when accounts change

**WebSocket Package** (future):
- Consumes messages from `manager.Messages()` channel
- Broadcasts to connected clients

## Dependencies

**External Libraries**:
- `github.com/emersion/go-imap/v2` - IMAP protocol implementation
- Uses v2 which is more modern and actively maintained

**Internal Dependencies**:
- `internal/domain/account` - Account entity and related value objects
- `internal/domain/message` - EmailMessage value object

## Example: Complete Setup

```go
package main

import (
    "context"
    "log"

    "github.com/nuclear-ant/go-idler/internal/imap"
    "github.com/nuclear-ant/go-idler/internal/repository/sqlite"
)

func main() {
    ctx := context.Background()

    // Initialize repository
    repo, _ := sqlite.NewRepository("./data/accounts.db", encryptionKey)

    // Create token refresh function
    refreshFunc := func(ctx context.Context, acc *account.Account) (*account.Credentials, error) {
        // Refresh OAuth2 token using refresh token
        newCreds, err := oauth2Client.RefreshToken(acc.Credentials.OAuth2RefreshToken)
        if err != nil {
            return nil, err
        }

        // Update in repository
        repo.UpdateCredentials(ctx, acc.ID, newCreds)

        return newCreds, nil
    }

    // Create IMAP manager
    manager := imap.NewManager(100, refreshFunc)
    defer manager.Close()

    // Fetch active accounts
    accounts, _ := repo.GetActive(ctx)

    // Start watchers for all active accounts
    manager.SyncWatchers(accounts)

    log.Printf("Monitoring %d accounts", manager.ActiveWatcherCount())

    // Process incoming messages
    for msg := range manager.Messages() {
        log.Printf("[%s] New email from %s: %s",
            msg.AccountUUID, msg.Sender, msg.Subject)

        // Forward to WebSocket broadcaster (future)
        // broadcaster.Send(msg)
    }
}
```

## Testing Considerations

**Unit Testing**:
- Mock IMAP server for connection tests
- Mock TokenRefreshFunc for OAuth2 tests
- Test exponential backoff behavior
- Test message channel buffering

**Integration Testing**:
- Test with real IMAP servers (Gmail, Outlook test accounts)
- Test OAuth2 token refresh flow
- Test multi-account monitoring
- Test graceful shutdown

**Manual Testing**:
- Send test emails to monitored accounts
- Verify real-time notifications
- Test different folder configurations
- Test reconnection after network interruption

## Security Considerations

**Credential Handling**:
- Credentials loaded from encrypted repository
- Never log passwords or tokens
- Use account UUID in logs, not credentials

**OAuth2 Token Security**:
- Tokens refreshed automatically before expiry
- Token refresh function must persist new tokens securely
- Failed refresh allows retry on next connection attempt

**Network Security**:
- TLS strongly recommended (UseTLS=true)
- Plain connections only for testing/internal networks
- Validates server certificates

**Resource Management**:
- One goroutine per watcher (controlled)
- Buffered channels prevent blocking
- Graceful shutdown releases all connections

## Performance Considerations

**Concurrency**:
- Each watcher runs in separate goroutine
- Manager coordinates using mutex-protected map
- Message aggregation uses single buffered channel

**Memory Usage**:
- One connection per monitored account
- Message buffer size configurable (default: 100)
- EmailMessage is lightweight (metadata only)

**Network Efficiency**:
- IMAP IDLE reduces polling overhead
- Maintains persistent connections
- Exponential backoff prevents connection storms

## Limitations

**IMAP IDLE Limitations**:
- Some servers limit IDLE duration (handled with 29-minute restart)
- Some servers limit concurrent connections per account
- Not all servers support IDLE (falls back to polling - future)

**Folder Monitoring**:
- One folder per account
- To monitor multiple folders, create separate accounts

**Message Handling**:
- Only metadata extracted (no body/attachments)
- No message persistence (only real-time notifications)
- Full messages must be fetched separately by clients
