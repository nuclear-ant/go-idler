# Broadcaster Package

## Overview

The Broadcaster package provides an abstraction for outputting email notifications. It follows the Strategy pattern, allowing different output implementations without changing core business logic.

**Location**: `internal/broadcaster/`

**Key Features**:
- Interface-based design for multiple implementations
- Stdout broadcaster with JSON and pretty formats
- Non-blocking message delivery
- Graceful shutdown

## Architecture

```
┌─────────────────────────────────────────┐
│         Broadcaster Interface            │
│  - Broadcast(ctx, msg) error            │
│  - Close() error                         │
└──────────────┬──────────────────────────┘
               │
               │ implements
               ├──────────────┬────────────────┬─────────
               │              │                │
        ┌──────▼──────┐ ┌────▼─────────┐ ┌───▼────────┐
        │  Stdout     │ │  WebSocket   │ │   Kafka    │
        │ Broadcaster │ │ Broadcaster  │ │Broadcaster │
        │  (current)  │ │   (future)   │ │  (future)  │
        └─────────────┘ └──────────────┘ └────────────┘
```

## Components

### Broadcaster Interface (`broadcaster.go`)

Defines the contract for message broadcasting implementations.

**Methods**:
- `Broadcast(ctx, msg)` - Send message to output
- `Close()` - Graceful shutdown

**Design Benefits**:
- Dependency Inversion: Service depends on interface, not concrete implementation
- Open/Closed: Add new broadcasters without modifying service
- Testability: Easy to mock in tests

### StdoutBroadcaster (`stdout.go`)

Concrete implementation that writes messages to standard output.

**Output Formats**:
- `json` - Machine-readable JSON format
- `pretty` - Human-readable colored format with emojis

**Features**:
- Non-blocking writes
- Thread-safe
- No external dependencies

**Configuration**:
Set format via environment variable:
```bash
BROADCASTER_FORMAT=pretty  # or "json"
```

**Example Output**:

Pretty format:
```
📧 [a1b2c3] New email from sender@example.com: Important Update
   Received: 2025-10-25 20:30:15
```

JSON format:
```json
{"account_uuid":"a1b2c3","sender":"sender@example.com","subject":"Important Update","received_at":"2025-10-25T20:30:15Z"}
```

## Usage

**Create StdoutBroadcaster**:
```go
broadcaster := broadcaster.NewStdoutBroadcaster("pretty")
defer broadcaster.Close()
```

**Broadcast Message**:
```go
err := broadcaster.Broadcast(ctx, emailMessage)
if err != nil {
    log.Printf("Broadcast failed: %v", err)
}
```

**Service Integration**:
```go
// Service depends on interface, not concrete type
service := NewMonitorService(repo, broadcaster)
```

## Integration Points

**MonitorService** - See [Service Package](service.md):
- Receives messages from IMAP manager
- Calls `Broadcast()` for each message
- Handles broadcast errors without stopping

**Message Domain** - See [Message Domain](../domains/message.md):
- Broadcasts `EmailMessage` value objects
- Includes account UUID, sender, subject, timestamp

## Future Implementations

**WebSocketBroadcaster** (planned):
- Broadcast to connected WebSocket clients
- Handle connection lifecycle
- Buffer messages when no clients connected

**KafkaBroadcaster** (possible):
- Publish to Kafka topic
- Enable event-driven architectures
- Integrate with existing message queues

## Error Handling

**Broadcast Errors**:
- Logged but don't stop service
- Allow retry on next message
- Non-blocking send prevents deadlock

**Close Errors**:
- Release resources even if error occurs
- Log errors for debugging
- Service continues shutdown

## Performance Considerations

**Thread Safety**:
- StdoutBroadcaster uses fmt.Println which is thread-safe
- Multiple goroutines can broadcast concurrently

**Non-Blocking**:
- Broadcast should return quickly
- Long operations should be async
- Service continues if broadcast fails

**Resource Usage**:
- StdoutBroadcaster has minimal overhead
- Future WebSocket implementation will manage connections
- Buffer sizes should be configurable
