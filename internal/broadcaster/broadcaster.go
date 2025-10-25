package broadcaster

import (
	"context"

	"github.com/nuclear-ant/go-idler/internal/domain/message"
)

// Broadcaster defines the interface for broadcasting email messages
//
// This abstraction allows different implementations:
//   - StdoutBroadcaster: Logs messages to stdout (for development/debugging)
//   - WebSocketBroadcaster: Broadcasts to WebSocket clients (future)
//   - KafkaBroadcaster: Sends to Kafka topic (future)
//
// Why use an interface?
// - Dependency Inversion Principle: High-level service depends on abstraction
// - Open/Closed Principle: Easy to add new broadcasters without changing service
// - Testability: Can mock the broadcaster in tests
type Broadcaster interface {
	// Broadcast sends an email message to all subscribers
	//
	// Parameters:
	//   - ctx: Context for cancellation and timeout
	//   - msg: The email message to broadcast
	//
	// Returns:
	//   - error: Broadcasting error (e.g., connection lost, serialization failed)
	//
	// Implementation notes:
	//   - Should be non-blocking or have reasonable timeout
	//   - Should handle ctx.Done() for cancellation
	//   - Can drop messages if necessary (depends on implementation)
	Broadcast(ctx context.Context, msg *message.EmailMessage) error

	// Close gracefully shuts down the broadcaster
	//
	// Should:
	//   - Release any resources (connections, file handles)
	//   - Wait for pending broadcasts to complete (or timeout)
	//   - Return error only if cleanup fails critically
	Close() error
}
