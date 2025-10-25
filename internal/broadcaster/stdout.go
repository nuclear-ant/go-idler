package broadcaster

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	"github.com/nuclear-ant/go-idler/internal/domain/message"
)

// StdoutBroadcaster broadcasts messages to stdout
//
// This is useful for:
//   - Development and debugging
//   - Testing the IMAP monitoring without WebSocket complexity
//   - Logging messages when running as a simple daemon
//   - Piping output to other tools (e.g., journalctl, log aggregators)
type StdoutBroadcaster struct {
	// format determines the output format
	// "json" - JSON lines (one JSON object per line)
	// "pretty" - Human-readable formatted output
	format string
}

// NewStdoutBroadcaster creates a new stdout broadcaster
//
// Parameters:
//   - format: Output format ("json" or "pretty")
//
// Example:
//   broadcaster := NewStdoutBroadcaster("pretty")
//   broadcaster.Broadcast(ctx, emailMsg)
func NewStdoutBroadcaster(format string) *StdoutBroadcaster {
	// Default to "pretty" if format is invalid
	if format != "json" && format != "pretty" {
		format = "pretty"
	}

	return &StdoutBroadcaster{
		format: format,
	}
}

// Broadcast sends the message to stdout
//
// This method is non-blocking and always succeeds (barring system failures)
// Messages are written immediately to stdout
func (b *StdoutBroadcaster) Broadcast(ctx context.Context, msg *message.EmailMessage) error {
	// Check if context is cancelled before broadcasting
	// This is good practice for context-aware operations
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
		// Continue with broadcast
	}

	// Format and output based on configured format
	switch b.format {
	case "json":
		return b.broadcastJSON(msg)
	case "pretty":
		return b.broadcastPretty(msg)
	default:
		return b.broadcastPretty(msg)
	}
}

// broadcastJSON outputs the message as a JSON line
//
// JSON format is machine-readable and easy to parse
// Each message is a single line (jsonlines format)
func (b *StdoutBroadcaster) broadcastJSON(msg *message.EmailMessage) error {
	// Marshal the message to JSON
	// json.Marshal converts a Go value to JSON bytes
	data, err := json.Marshal(msg)
	if err != nil {
		// Log the error but don't fail
		// We want to continue even if one message fails
		log.Printf("[StdoutBroadcaster] Failed to marshal message: %v", err)
		return fmt.Errorf("failed to marshal message: %w", err)
	}

	// Print JSON line to stdout
	// fmt.Println adds a newline automatically
	fmt.Println(string(data))

	return nil
}

// broadcastPretty outputs the message in human-readable format
//
// This is useful for development and manual inspection
// Format is colorful and easy to read in terminal
func (b *StdoutBroadcaster) broadcastPretty(msg *message.EmailMessage) error {
	// Use log.Printf for consistent logging format
	// This includes timestamp automatically
	log.Printf("📧 [%s] New email from %s: %s",
		msg.AccountUUID,
		msg.Sender,
		msg.Subject)

	// If snippet is available, print it
	if msg.HasSnippet() {
		log.Printf("   Preview: %s", msg.Snippet)
	}

	// If message ID is available, print it
	if msg.HasMessageID() {
		log.Printf("   Message ID: %s", msg.MessageID)
	}

	return nil
}

// Close is a no-op for stdout broadcaster
//
// Stdout doesn't need cleanup, but we implement this
// to satisfy the Broadcaster interface
func (b *StdoutBroadcaster) Close() error {
	log.Println("[StdoutBroadcaster] Closing (no-op)")
	return nil
}
