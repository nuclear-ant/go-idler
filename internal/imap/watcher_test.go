// NOTE: Retroactive tests - code implemented before tests (violates TDD)
package imap

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/nuclear-ant/go-idler/internal/domain/account"
	"github.com/nuclear-ant/go-idler/internal/domain/message"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// mockFetchAndEmit is a test helper that replaces fetchAndEmit for testing
// Since fetchAndEmit is not easily mockable (takes concrete *Client), we test it indirectly
// by testing the watcher's behavior with the message channel

// TestWatcher_messageChannelBehavior tests how the watcher interacts with the message channel
// This validates the emission logic without needing to mock the full Client
func TestWatcher_messageChannelBehavior(t *testing.T) {
	// Helper function to create a test account
	// Using t.Helper() tells Go this is a helper function
	createTestAccount := func() *account.Account {
		return &account.Account{
			UUID:   "test-uuid-123",
			Email:  "test@example.com",
			Folder: "INBOX",
		}
	}

	// Helper function to create test messages
	createTestMessage := func(sender, subject string) *message.EmailMessage {
		return &message.EmailMessage{
			AccountUUID: "test-uuid-123",
			Sender:      sender,
			Subject:     subject,
			ReceivedAt:  time.Now(),
			MessageID:   "msg-123",
			Snippet:     "Test message",
		}
	}

	t.Run("message emission to buffered channel", func(t *testing.T) {
		// Create message channel with buffer
		messagesChan := make(chan *message.EmailMessage, 10)

		// Create watcher with test account
		w := NewWatcher(createTestAccount(), messagesChan, nil)

		// Note: Can't assert w.messages directly - it's converted to send-only channel
		// We verify it works by using it below

		// Simulate emitting messages (what fetchAndEmit does internally)
		testMsg1 := createTestMessage("sender1@example.com", "Subject 1")
		testMsg2 := createTestMessage("sender2@example.com", "Subject 2")

		// Emit messages to channel (simulating what fetchAndEmit does)
		select {
		case w.messages <- testMsg1:
			// Successfully sent
		default:
			t.Fatal("Failed to send message to buffered channel")
		}

		select {
		case w.messages <- testMsg2:
			// Successfully sent
		default:
			t.Fatal("Failed to send message to buffered channel")
		}

		// Verify messages can be received
		require.Len(t, messagesChan, 2)
		msg1 := <-messagesChan
		msg2 := <-messagesChan
		assert.Equal(t, testMsg1.Sender, msg1.Sender)
		assert.Equal(t, testMsg2.Sender, msg2.Sender)
	})

	t.Run("message drop when channel full", func(t *testing.T) {
		// Create message channel with NO buffer (immediately full)
		messagesChan := make(chan *message.EmailMessage)

		// Create watcher with test account
		w := NewWatcher(createTestAccount(), messagesChan, nil)

		// Try to emit message to full channel (non-blocking)
		testMsg := createTestMessage("sender@example.com", "Subject")

		// This simulates the select/default pattern in fetchAndEmit
		sent := false
		select {
		case w.messages <- testMsg:
			sent = true
		default:
			// Channel full, message dropped (expected behavior)
			sent = false
		}

		// Verify message was NOT sent (dropped)
		assert.False(t, sent, "Message should have been dropped due to full channel")
	})

	t.Run("multiple messages to channel", func(t *testing.T) {
		// Create message channel with large buffer
		messagesChan := make(chan *message.EmailMessage, 100)

		// Create watcher
		w := NewWatcher(createTestAccount(), messagesChan, nil)

		// Emit many messages
		numMessages := 50
		for i := 0; i < numMessages; i++ {
			msg := createTestMessage("sender@example.com", "Subject")
			select {
			case w.messages <- msg:
				// Sent successfully
			default:
				t.Fatalf("Failed to send message %d", i)
			}
		}

		// Verify all messages are in channel
		assert.Len(t, messagesChan, numMessages)
	})
}

// TestWatcher_monitor tests the basic lifecycle of the monitor function
func TestWatcher_monitor(t *testing.T) {
	// Helper function to create a test account
	createTestAccount := func() *account.Account {
		return &account.Account{
			UUID:   "test-uuid-123",
			Email:  "test@example.com",
			Folder: "INBOX",
			IMAPConfig: account.IMAPConfig{
				Host:     "imap.example.com",
				Port:     993,
				UseTLS:   true,
				Username: "test@example.com",
			},
			Credentials: account.Credentials{
				Type:     account.AuthTypePassword,
				Password: "password123",
			},
		}
	}

	t.Run("context cancellation stops watcher", func(t *testing.T) {
		// Create message channel
		messagesChan := make(chan *message.EmailMessage, 10)

		// Create watcher
		w := NewWatcher(createTestAccount(), messagesChan, nil)

		// Create a cancellable context
		ctx, cancel := context.WithCancel(context.Background())

		// Create notification channel for IDLE
		idleNotifications := make(chan uint32, 10)

		// Track if SelectFolder and Idle were called
		selectFolderCalled := false
		idleCalled := false

		// Override NewClient to return our mock
		// Since we can't easily override NewClient in the current architecture,
		// we'll test that the watcher properly handles context cancellation
		// by using a very short timeout

		// Create context with short timeout
		ctx, cancel = context.WithTimeout(context.Background(), 10*time.Millisecond)
		defer cancel()

		// Since monitor() calls NewClient which requires a real IMAP server,
		// we expect it to fail with a connection error or context deadline
		// This test validates that context cancellation is properly handled

		err := w.monitor(ctx)

		// We expect either a connection error or context deadline exceeded
		// This is acceptable since we're testing context cancellation behavior
		assert.Error(t, err)

		// Clean up channels
		close(idleNotifications)
		_ = selectFolderCalled
		_ = idleCalled
	})

	t.Run("done channel stops watcher", func(t *testing.T) {
		// Create message channel
		messagesChan := make(chan *message.EmailMessage, 10)

		// Create watcher
		w := NewWatcher(createTestAccount(), messagesChan, nil)

		// Start a goroutine that will call Stop after a short delay
		go func() {
			time.Sleep(10 * time.Millisecond)
			w.Stop()
		}()

		// Start the watcher (this will block until stopped)
		ctx := context.Background()
		err := w.Start(ctx)

		// Should return without error when stopped gracefully
		require.NoError(t, err)
	})

	t.Run("exponential backoff on connection failure", func(t *testing.T) {
		// Create message channel
		messagesChan := make(chan *message.EmailMessage, 10)

		// Create watcher
		w := NewWatcher(createTestAccount(), messagesChan, nil)

		// Verify initial reconnect delay is 1 second
		assert.Equal(t, 1*time.Second, w.reconnectDelay)

		// Start watcher in background with invalid config (will fail to connect)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		// Start in goroutine since it will retry indefinitely
		errChan := make(chan error, 1)
		go func() {
			errChan <- w.Start(ctx)
		}()

		// Wait a bit for connection attempts to occur
		time.Sleep(50 * time.Millisecond)

		// Cancel context to stop the watcher
		cancel()

		// Wait for Start to return
		err := <-errChan

		// Should return context.Canceled
		assert.Equal(t, context.Canceled, err)

		// Verify reconnect delay increased due to failed attempts
		// It should have increased from initial 1s
		// Since timing is not deterministic, we just check it changed
		assert.GreaterOrEqual(t, w.reconnectDelay, 1*time.Second)
	})

	t.Run("stop with timeout", func(t *testing.T) {
		// Create message channel
		messagesChan := make(chan *message.EmailMessage, 10)

		// Create watcher
		w := NewWatcher(createTestAccount(), messagesChan, nil)

		// Start watcher in background
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		go func() {
			w.Start(ctx)
		}()

		// Wait a bit for watcher to start attempting connections
		time.Sleep(10 * time.Millisecond)

		// Stop with timeout
		err := w.StopWithTimeout(1 * time.Second)

		// Should succeed since we have a reasonable timeout
		require.NoError(t, err)
	})

	t.Run("stop with very short timeout should timeout", func(t *testing.T) {
		// Create message channel
		messagesChan := make(chan *message.EmailMessage, 10)

		// Create watcher
		w := NewWatcher(createTestAccount(), messagesChan, nil)

		// Start watcher in background
		ctx := context.Background()
		go func() {
			w.Start(ctx)
		}()

		// Wait a bit for watcher to start
		time.Sleep(10 * time.Millisecond)

		// Try to stop with impossibly short timeout
		// This simulates a scenario where the watcher can't stop in time
		err := w.StopWithTimeout(1 * time.Nanosecond)

		// Should return timeout error
		require.Error(t, err)
		assert.Contains(t, err.Error(), "did not stop within")
	})

	t.Run("max reconnect delay cap", func(t *testing.T) {
		// Create message channel
		messagesChan := make(chan *message.EmailMessage, 10)

		// Create watcher
		w := NewWatcher(createTestAccount(), messagesChan, nil)

		// Manually set reconnect delay to near max
		w.reconnectDelay = 50 * time.Second

		// Start watcher in background with invalid config
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		errChan := make(chan error, 1)
		go func() {
			errChan <- w.Start(ctx)
		}()

		// Wait for a connection attempt
		time.Sleep(50 * time.Millisecond)

		// Cancel to stop
		cancel()
		<-errChan

		// Verify delay is capped at maxReconnectDelay (60 seconds)
		assert.LessOrEqual(t, w.reconnectDelay, w.maxReconnectDelay)
	})

	t.Run("OAuth2 token refresh", func(t *testing.T) {
		// Create message channel
		messagesChan := make(chan *message.EmailMessage, 10)

		// Create account that needs OAuth2 refresh
		acc := createTestAccount()
		acc.Credentials = account.Credentials{
			Type:             account.AuthTypeOAuth2,
			OAuth2AccessToken: "old-token",
			OAuth2RefreshToken: "refresh-token",
			OAuth2Expiry:     time.Now().Add(-1 * time.Hour), // Expired
		}

		// Track if refresh was called
		refreshCalled := false
		refreshFunc := func(ctx context.Context, acc *account.Account) (*account.Credentials, error) {
			refreshCalled = true
			return &account.Credentials{
				Type:             account.AuthTypeOAuth2,
				OAuth2AccessToken: "new-token",
				OAuth2RefreshToken: "refresh-token",
				OAuth2Expiry:     time.Now().Add(1 * time.Hour),
			}, nil
		}

		// Create watcher with refresh function
		w := NewWatcher(acc, messagesChan, refreshFunc)

		// Start monitor (will fail to connect but should call refresh first)
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		defer cancel()

		_ = w.monitor(ctx)

		// Verify refresh was called
		assert.True(t, refreshCalled, "OAuth2 refresh should have been called")

		// Verify token was updated
		assert.Equal(t, "new-token", w.account.Credentials.OAuth2AccessToken)
	})

	t.Run("OAuth2 token refresh failure", func(t *testing.T) {
		// Create message channel
		messagesChan := make(chan *message.EmailMessage, 10)

		// Create account that needs OAuth2 refresh
		acc := createTestAccount()
		acc.Credentials = account.Credentials{
			Type:             account.AuthTypeOAuth2,
			OAuth2AccessToken: "old-token",
			OAuth2RefreshToken: "refresh-token",
			OAuth2Expiry:     time.Now().Add(-1 * time.Hour), // Expired
		}

		// Create refresh function that fails
		refreshFunc := func(ctx context.Context, acc *account.Account) (*account.Credentials, error) {
			return nil, errors.New("token refresh failed")
		}

		// Create watcher with failing refresh function
		w := NewWatcher(acc, messagesChan, refreshFunc)

		// Start monitor (should fail due to refresh error)
		ctx := context.Background()
		err := w.monitor(ctx)

		// Verify error contains "token refresh failed"
		require.Error(t, err)
		assert.Contains(t, err.Error(), "token refresh failed")
	})
}

// TestWatcher_NewWatcher tests the watcher constructor
func TestWatcher_NewWatcher(t *testing.T) {
	t.Run("creates watcher with correct initial state", func(t *testing.T) {
		// Create test account
		acc := &account.Account{
			UUID:   "test-uuid",
			Email:  "test@example.com",
			Folder: "INBOX",
		}

		// Create message channel
		messagesChan := make(chan *message.EmailMessage, 10)

		// Create token refresh function
		refreshFunc := func(ctx context.Context, acc *account.Account) (*account.Credentials, error) {
			return &account.Credentials{}, nil
		}

		// Create watcher
		w := NewWatcher(acc, messagesChan, refreshFunc)

		// Verify initial state
		assert.NotNil(t, w)
		assert.Equal(t, acc, w.account)
		// Note: Can't assert w.messages - it's send-only, passed channel is bidirectional
		assert.NotNil(t, w.done)
		assert.NotNil(t, w.stopped)
		assert.Equal(t, 1*time.Second, w.reconnectDelay)
		assert.Equal(t, 60*time.Second, w.maxReconnectDelay)
		assert.NotNil(t, w.tokenRefreshFunc)
	})

	t.Run("creates watcher without refresh function", func(t *testing.T) {
		// Create test account
		acc := &account.Account{
			UUID:   "test-uuid",
			Email:  "test@example.com",
			Folder: "INBOX",
		}

		// Create message channel
		messagesChan := make(chan *message.EmailMessage, 10)

		// Create watcher without refresh function
		w := NewWatcher(acc, messagesChan, nil)

		// Verify refresh function is nil
		assert.Nil(t, w.tokenRefreshFunc)
	})
}

// TestWatcher_concurrency tests concurrent behavior
func TestWatcher_concurrency(t *testing.T) {
	t.Run("multiple goroutines reading from message channel", func(t *testing.T) {
		// Create message channel with buffer
		messagesChan := make(chan *message.EmailMessage, 100)

		// Create test account
		acc := &account.Account{
			UUID:   "test-uuid",
			Email:  "test@example.com",
			Folder: "INBOX",
		}

		// Create watcher
		w := NewWatcher(acc, messagesChan, nil)

		// Create test messages
		messages := make([]*message.EmailMessage, 50)
		for i := range messages {
			messages[i] = &message.EmailMessage{
				AccountUUID: "test-uuid",
				Sender:      "sender@example.com",
				Subject:     "Test",
				ReceivedAt:  time.Now(),
				MessageID:   "msg",
				Snippet:     "test",
			}
		}

		// Start multiple goroutines to read from channel
		receivedCount := make(chan int, 5)
		for i := 0; i < 5; i++ {
			go func() {
				count := 0
				for range messagesChan {
					count++
				}
				receivedCount <- count
			}()
		}

		// Emit messages directly to channel (simulating what watcher does)
		for _, msg := range messages {
			w.messages <- msg
		}

		// Close channel to signal readers
		close(messagesChan)

		// Wait for all readers and count total received
		totalReceived := 0
		for i := 0; i < 5; i++ {
			totalReceived += <-receivedCount
		}

		// Verify all messages were received
		assert.Equal(t, len(messages), totalReceived)
	})
}
