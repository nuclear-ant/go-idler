package imap

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/nuclear-ant/go-idler/internal/domain/account"
	"github.com/nuclear-ant/go-idler/internal/domain/message"
)

// Watcher monitors a single email account using IMAP IDLE
//
// It handles:
//   - Real-time email notifications via IMAP IDLE
//   - Automatic reconnection with exponential backoff
//   - OAuth2 token refresh when needed
//   - Graceful shutdown
type Watcher struct {
	// account is the email account to monitor
	account *account.Account

	// messages is the output channel for new email notifications
	// Buffered to avoid blocking the IMAP client
	messages chan<- *message.EmailMessage

	// done signals the watcher to stop
	done chan struct{}

	// stopped signals that the watcher has fully stopped
	stopped chan struct{}

	// reconnectDelay tracks the current reconnection delay
	// Uses exponential backoff: 1s, 2s, 4s, 8s, 16s, 32s, 60s (max)
	reconnectDelay time.Duration

	// maxReconnectDelay is the maximum delay between reconnection attempts
	maxReconnectDelay time.Duration

	// tokenRefreshFunc is called when OAuth2 token needs refresh
	// This should update the account's credentials and persist them
	tokenRefreshFunc TokenRefreshFunc
}

// TokenRefreshFunc is a function that refreshes OAuth2 tokens
//
// Parameters:
//   - ctx: Context for the refresh operation
//   - acc: Account whose tokens need refreshing
//
// Returns:
//   - *account.Credentials: New credentials with refreshed token
//   - error: Refresh error
//
// The function should:
//  1. Use the refresh token to get new access token
//  2. Update the account's credentials
//  3. Persist the new credentials to the database
type TokenRefreshFunc func(ctx context.Context, acc *account.Account) (*account.Credentials, error)

// NewWatcher creates a new IMAP watcher for an account
//
// Parameters:
//   - account: The email account to monitor
//   - messages: Channel to send new email notifications to
//   - tokenRefreshFunc: Optional function to refresh OAuth2 tokens (can be nil for password auth)
//
// The watcher does not start monitoring automatically.
// Call Start() to begin monitoring.
func NewWatcher(acc *account.Account, messages chan<- *message.EmailMessage, tokenRefreshFunc TokenRefreshFunc) *Watcher {
	return &Watcher{
		account:            acc,
		messages:           messages,
		done:               make(chan struct{}),
		stopped:            make(chan struct{}),
		reconnectDelay:     1 * time.Second, // Start with 1 second
		maxReconnectDelay:  60 * time.Second, // Cap at 60 seconds
		tokenRefreshFunc:   tokenRefreshFunc,
	}
}

// Start begins monitoring the email account
//
// This is a blocking operation that runs until:
//   - Stop() is called
//   - An unrecoverable error occurs
//
// The watcher will automatically:
//   - Reconnect on connection failures (with exponential backoff)
//   - Refresh OAuth2 tokens when they expire
//   - Restart IDLE every 29 minutes (IDLE timeout)
func (w *Watcher) Start(ctx context.Context) error {
	defer close(w.stopped)

	log.Printf("[Watcher] Starting for account %s (folder: %s)", w.account.Email, w.account.Folder)

	for {
		select {
		case <-w.done:
			log.Printf("[Watcher] Stopping for account %s", w.account.Email)
			return nil

		case <-ctx.Done():
			log.Printf("[Watcher] Context cancelled for account %s", w.account.Email)
			return ctx.Err()

		default:
			// Attempt to monitor
			if err := w.monitor(ctx); err != nil {
				log.Printf("[Watcher] Monitor error for %s: %v", w.account.Email, err)

				// Check if we should stop
				select {
				case <-w.done:
					return nil
				case <-ctx.Done():
					return ctx.Err()
				default:
					// Exponential backoff before reconnecting
					log.Printf("[Watcher] Reconnecting in %v for %s", w.reconnectDelay, w.account.Email)
					time.Sleep(w.reconnectDelay)

					// Increase delay for next time (exponential backoff)
					w.reconnectDelay *= 2
					if w.reconnectDelay > w.maxReconnectDelay {
						w.reconnectDelay = w.maxReconnectDelay
					}
				}
			}
		}
	}
}

// monitor establishes connection and monitors for new messages
//
// This handles a single monitoring session:
//  1. Connect to IMAP server
//  2. Select folder
//  3. Fetch initial unseen messages
//  4. Start IDLE monitoring
//  5. On IDLE notification, fetch new messages
//  6. Emit messages to channel
//
// Returns when:
//   - Connection fails
//   - IDLE times out (will reconnect)
//   - Stop is requested
func (w *Watcher) monitor(ctx context.Context) error {
	// Check if OAuth2 token needs refresh before connecting
	if w.account.NeedsOAuth2Refresh() && w.tokenRefreshFunc != nil {
		log.Printf("[Watcher] Refreshing OAuth2 token for %s", w.account.Email)
		newCreds, err := w.tokenRefreshFunc(ctx, w.account)
		if err != nil {
			return fmt.Errorf("token refresh failed: %w", err)
		}
		w.account.Credentials = *newCreds
	}

	// Connect to IMAP server
	client, err := NewClient(ctx, w.account)
	if err != nil {
		return fmt.Errorf("connection failed: %w", err)
	}
	defer client.Close()

	// Select folder for monitoring
	if err := client.SelectFolder(ctx); err != nil {
		return fmt.Errorf("folder selection failed: %w", err)
	}

	// Reset reconnect delay on successful connection
	w.reconnectDelay = 1 * time.Second

	log.Printf("[Watcher] Connected to %s, monitoring folder: %s", w.account.Email, w.account.Folder)

	// Fetch initial unseen messages
	if err := w.fetchAndEmit(ctx, client); err != nil {
		log.Printf("[Watcher] Initial fetch failed for %s: %v", w.account.Email, err)
		// Non-fatal, continue with IDLE
	}

	// Start IDLE monitoring
	idleNotifications, err := client.Idle(ctx)
	if err != nil {
		return fmt.Errorf("IDLE failed: %w", err)
	}

	// Monitor for changes
	idleTimeout := time.NewTimer(28 * time.Minute) // Restart IDLE before 29-minute timeout
	defer idleTimeout.Stop()

	for {
		select {
		case <-w.done:
			log.Printf("[Watcher] Stop requested for %s", w.account.Email)
			return nil

		case <-ctx.Done():
			return ctx.Err()

		case <-idleTimeout.C:
			// IDLE timeout approaching, restart connection
			log.Printf("[Watcher] IDLE timeout for %s, reconnecting", w.account.Email)
			return nil // Will reconnect

		case notification, ok := <-idleNotifications:
			if !ok {
				// IDLE channel closed (connection lost)
				return fmt.Errorf("IDLE connection closed")
			}

			if notification {
				log.Printf("[Watcher] New mail notification for %s", w.account.Email)

				// Fetch and emit new messages
				if err := w.fetchAndEmit(ctx, client); err != nil {
					log.Printf("[Watcher] Fetch failed for %s: %v", w.account.Email, err)
					// Non-fatal, continue monitoring
				}
			}
		}
	}
}

// fetchAndEmit fetches new messages and emits them to the channel
//
// This is called:
//  1. When first connecting (to get initial unseen messages)
//  2. When IDLE notifies us of new messages
func (w *Watcher) fetchAndEmit(ctx context.Context, client *Client) error {
	// Fetch new unseen messages
	messages, err := client.FetchNewMessages(ctx)
	if err != nil {
		return fmt.Errorf("fetch failed: %w", err)
	}

	// Emit each message to the channel
	for _, msg := range messages {
		select {
		case w.messages <- msg:
			log.Printf("[Watcher] Emitted message from %s: %s", msg.Sender, msg.Subject)

		default:
			// Channel full, drop message
			// This shouldn't happen with a properly sized buffer
			log.Printf("[Watcher] Message channel full, dropping message for %s", w.account.Email)
		}
	}

	return nil
}

// Stop gracefully stops the watcher
//
// This signals the watcher to stop and waits for it to finish
// The watcher will close its IMAP connection cleanly
func (w *Watcher) Stop() {
	close(w.done)
	<-w.stopped // Wait for watcher to fully stop
	log.Printf("[Watcher] Stopped for account %s", w.account.Email)
}

// StopWithTimeout stops the watcher with a timeout
//
// If the watcher doesn't stop within the timeout, it returns an error
// but the watcher will continue shutting down in the background
func (w *Watcher) StopWithTimeout(timeout time.Duration) error {
	close(w.done)

	select {
	case <-w.stopped:
		log.Printf("[Watcher] Stopped for account %s", w.account.Email)
		return nil

	case <-time.After(timeout):
		return fmt.Errorf("watcher did not stop within %v", timeout)
	}
}
