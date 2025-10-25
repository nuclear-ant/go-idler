# Message Domain

## Overview

The Message domain represents incoming email metadata for real-time notification broadcasting. It is a **value object** (not an entity) - ephemeral, immutable, and not persisted.

**Architecture**: Value Object only (no entity, no repository)

**Purpose**: Provide structured email notification data for WebSocket broadcasting

**Lifecycle**: Created when IMAP IDLE detects new mail → Broadcast via WebSocket → Discarded

## Components

### EmailMessage Value Object (`message.go`)

**Fields:**
- `AccountUUID` (string) - Public UUID of account that received the message
- `Sender` (string) - Sender's email address (from "From" header)
- `Subject` (string) - Email subject line
- `ReceivedAt` (time.Time) - Server timestamp when message was received
- `MessageID` (string) - IMAP message identifier (optional)
- `Snippet` (string) - Message preview/excerpt (optional)

**Methods:**
- `Validate()` - Validate required fields
- `HasSnippet()` - Check if snippet is available
- `HasMessageID()` - Check if IMAP message ID is available

**Factory Functions:**
- `NewEmailMessage(accountUUID, sender, subject, receivedAt)` - Create with validation
- `NewEmailMessageBuilder()` - Builder pattern for optional fields

**Example:**
```go
// Simple creation
msg, err := NewEmailMessage(
    "account-uuid-123",
    "sender@example.com",
    "Important Update",
    time.Now(),
)

// With optional fields using builder
msg, err := NewEmailMessageBuilder().
    WithAccountUUID("account-uuid-123").
    WithSender("sender@example.com").
    WithSubject("Important Update").
    WithReceivedAt(time.Now()).
    WithMessageID("imap-msg-id-456").
    WithSnippet("This is a preview...").
    Build()
```

## Design Decisions

### Value Object (Not Entity)
EmailMessage is a value object because:
- **No identity**: No unique ID, defined entirely by attributes
- **Immutable**: No state-changing methods
- **Ephemeral**: Not persisted, discarded after broadcast
- **Lightweight**: No database overhead

### No Persistence
Messages are **not stored** because:
- **IMAP is source of truth**: Messages already exist on IMAP server
- **No sync complexity**: Never out of date with IMAP
- **Privacy**: Messages not duplicated unnecessarily
- **Scalability**: No database growth from message storage
- **Simplicity**: Clear separation - go-idler notifies, IMAP stores

Clients that need message history/content should query IMAP directly.

### AccountUUID as Context
The AccountUUID field enables clients to:
- Know which of multiple monitored accounts received the message
- Display account-specific context ("New Gmail message")
- Query the correct IMAP server for full message content
- Route notifications appropriately in the UI

### Optional Fields
- **MessageID**: Allows clients to deduplicate and fetch specific messages from IMAP
- **Snippet**: Provides preview without full IMAP fetch, useful for notifications

## Integration Points

**IMAP Package** - See [IMAP Package](../packages/imap.md):
- Detects new messages via IMAP IDLE
- Extracts metadata (sender, subject, timestamp)
- Creates EmailMessage instances
- Manager coordinates multiple account watchers
- Passes messages to aggregated channel

**Broadcaster Package** - See [Broadcaster Package](../packages/broadcaster.md):
- Receives EmailMessage from service
- Current: StdoutBroadcaster (JSON or pretty format)
- Future: WebSocketBroadcaster
- Discards after broadcast

**MonitorService** - See [Service Package](../packages/service.md):
- Consumes messages from IMAP manager
- Passes to broadcaster
- Handles errors without stopping

**Client Applications**:
- Receive EmailMessage notifications via WebSocket
- Display notification using metadata
- Use AccountUUID to identify which account
- Query IMAP directly for full message content

## Security Considerations

**No Sensitive Data**:
- Does not contain message body/attachments
- Only metadata (sender, subject, timestamp)
- AccountUUID is already a public identifier

**Message ID Privacy**:
- IMAP MessageID is server-specific, safe to expose
- Only useful for fetching from same IMAP server
