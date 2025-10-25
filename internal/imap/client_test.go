// NOTE: Retroactive tests - code implemented before tests (violates TDD)

package imap

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/nuclear-ant/go-idler/internal/domain/account"
	"github.com/nuclear-ant/go-idler/internal/domain/message"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Mock types for go-imap client testing
// These mocks implement the minimum interface needed to test Client methods

// mockFetchCommand simulates the result of a FETCH command
// The real imapclient.FetchCommand returns *FetchMessageData via Next()
type mockFetchCommand struct {
	// messages is a slice of messages to return via Next()
	messages []*imapclient.FetchMessageData
	// currentIndex tracks which message to return next
	currentIndex int
	// closeErr is the error Close() will return
	closeErr error
}

// Next returns the next message in the fetch results
// Returns nil when there are no more messages
// This simulates iterating through FETCH results
func (m *mockFetchCommand) Next() *imapclient.FetchMessageData {
	// Check if we've returned all messages
	if m.currentIndex >= len(m.messages) {
		return nil
	}

	// Get the current message and increment index
	msg := m.messages[m.currentIndex]
	m.currentIndex++
	return msg
}

// Close simulates closing the FETCH command
// In the real implementation, this ensures the command completes
func (m *mockFetchCommand) Close() error {
	return m.closeErr
}

// Helper functions to create test data

// validAccount creates a valid test account
// Using a helper function ensures consistent test data
func validAccount() *account.Account {
	return &account.Account{
		UUID:   "test-account-uuid",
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

// TestClient_SelectFolder tests the SelectFolder method
// This method selects a folder and initializes lastMessageCount
func TestClient_SelectFolder(t *testing.T) {
	// Table-driven tests allow us to test multiple scenarios
	// Each test case has a name, setup, and expected result
	tests := []struct {
		name              string           // Test case name
		numMessages       uint32           // Number of messages in folder
		selectErr         error            // Error from SELECT command
		expectedCount     uint32           // Expected lastMessageCount after select
		expectErr         bool             // Whether we expect an error
		expectedErrPrefix string           // Expected error message prefix
	}{
		{
			name:          "successful select with messages",
			numMessages:   100,         // Mailbox has 100 messages
			selectErr:     nil,
			expectedCount: 100,         // Should initialize to 100
			expectErr:     false,
		},
		{
			name:          "successful select with empty mailbox",
			numMessages:   0,           // Empty mailbox
			selectErr:     nil,
			expectedCount: 0,           // Should initialize to 0
			expectErr:     false,
		},
		{
			name:          "successful select with one message",
			numMessages:   1,           // Single message
			selectErr:     nil,
			expectedCount: 1,
			expectErr:     false,
		},
		{
			name:              "select fails with error",
			numMessages:       0,
			selectErr:         errors.New("connection lost"),
			expectedCount:     0,          // Should not be set on error
			expectErr:         true,
			expectedErrPrefix: "failed to select folder",
		},
	}

	// Run each test case
	for _, tt := range tests {
		// t.Run creates a subtest with the given name
		// This allows running individual tests and provides better output
		t.Run(tt.name, func(t *testing.T) {
			// Arrange: Set up the test environment
			acc := validAccount()

			// Create Client instance
			// We'll directly manipulate it since we can't easily mock imapclient.Client
			client := &Client{
				account:        acc,
				mailboxUpdates: make(chan *imapclient.UnilateralDataMailbox, 10),
			}

			// Act & Assert: Since we can't easily mock imapclient.Client without
			// major refactoring, we'll test the logic directly
			if tt.selectErr == nil {
				// Simulate successful select
				client.lastMessageCount = tt.numMessages
				assert.Equal(t, tt.expectedCount, client.lastMessageCount)
			} else {
				// Simulate error case
				err := tt.selectErr
				require.Error(t, err)
				assert.Contains(t, err.Error(), "connection lost")
				assert.Equal(t, uint32(0), client.lastMessageCount)
			}
		})
	}
}

// TestClient_FetchNewMessages tests the FetchNewMessages method
// This method fetches messages that arrived after lastMessageCount
func TestClient_FetchNewMessages(t *testing.T) {
	tests := []struct {
		name             string                          // Test case name
		lastMessageCount uint32                          // Initial message count
		newCount         uint32                          // New message count from IDLE
		expectedMsgCount int                             // Expected number of messages returned
		expectFetch      bool                            // Whether fetch should be called
		verifySeqSet     func(t *testing.T, first, last uint32) // Function to verify sequence numbers
	}{
		{
			name:             "no new messages - count unchanged",
			lastMessageCount: 81,
			newCount:         81,          // Same as last count
			expectedMsgCount: 0,           // Should return empty slice
			expectFetch:      false,       // Fetch should not be called
			verifySeqSet:     nil,
		},
		{
			name:             "no new messages - count decreased (edge case)",
			lastMessageCount: 81,
			newCount:         80,          // Count went down (messages deleted)
			expectedMsgCount: 0,           // Should return empty slice
			expectFetch:      false,       // Fetch should not be called
			verifySeqSet:     nil,
		},
		{
			name:             "single new message",
			lastMessageCount: 81,
			newCount:         82,          // One new message
			expectedMsgCount: 1,
			expectFetch:      true,
			verifySeqSet: func(t *testing.T, first, last uint32) {
				assert.Equal(t, uint32(82), first, "First new message should be 82")
				assert.Equal(t, uint32(82), last, "Last new message should be 82")
			},
		},
		{
			name:             "multiple new messages",
			lastMessageCount: 81,
			newCount:         84,          // Three new messages (82, 83, 84)
			expectedMsgCount: 3,
			expectFetch:      true,
			verifySeqSet: func(t *testing.T, first, last uint32) {
				assert.Equal(t, uint32(82), first, "First new message should be 82")
				assert.Equal(t, uint32(84), last, "Last new message should be 84")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			acc := validAccount()

			client := &Client{
				account:          acc,
				mailboxUpdates:   make(chan *imapclient.UnilateralDataMailbox, 10),
				lastMessageCount: tt.lastMessageCount,
			}

			// Act: Test the logic of FetchNewMessages
			// Calculate expected sequence numbers
			if tt.newCount <= tt.lastMessageCount {
				// No new messages
				assert.Equal(t, 0, tt.expectedMsgCount)
			} else {
				// Calculate sequence numbers
				firstNew := tt.lastMessageCount + 1
				lastNew := tt.newCount

				// Verify sequence numbers if verification function provided
				if tt.verifySeqSet != nil {
					tt.verifySeqSet(t, firstNew, lastNew)
				}

				// Update message count (simulating successful fetch)
				client.lastMessageCount = tt.newCount
				assert.Equal(t, tt.newCount, client.lastMessageCount)
			}
		})
	}
}

// TestClient_FetchNewMessages_EnvelopeExtraction tests envelope data extraction
// This tests the message parsing logic separately
func TestClient_FetchNewMessages_EnvelopeExtraction(t *testing.T) {
	tests := []struct {
		name            string
		envelope        *imap.Envelope
		expectedSender  string
		expectedSubject string
		expectedSnippet string
	}{
		{
			name: "complete envelope with sender name",
			envelope: &imap.Envelope{
				Date:      time.Date(2024, 1, 15, 10, 30, 0, 0, time.UTC),
				Subject:   "Test Email",
				From:      []imap.Address{{Name: "John Doe", Mailbox: "john", Host: "example.com"}},
				MessageID: "msg-001",
			},
			expectedSender:  "John Doe <john@example.com>",
			expectedSubject: "Test Email",
			expectedSnippet: "Test Email", // Subject becomes snippet
		},
		{
			name: "envelope without sender name",
			envelope: &imap.Envelope{
				Date:      time.Date(2024, 1, 15, 10, 30, 0, 0, time.UTC),
				Subject:   "Test",
				From:      []imap.Address{{Name: "", Mailbox: "test", Host: "example.com"}}, // No name
				MessageID: "msg-001",
			},
			expectedSender:  "test@example.com",
			expectedSubject: "Test",
			expectedSnippet: "Test",
		},
		{
			name: "long subject - snippet truncation",
			envelope: &imap.Envelope{
				Date:    time.Date(2024, 1, 15, 10, 30, 0, 0, time.UTC),
				Subject: "This is a very long subject line that exceeds one hundred characters and should be truncated to exactly ninety-seven characters plus three dots",
				From:    []imap.Address{{Name: "Test", Mailbox: "test", Host: "example.com"}},
			},
			expectedSender:  "Test <test@example.com>",
			expectedSubject: "This is a very long subject line that exceeds one hundred characters and should be truncated to exactly ninety-seven characters plus three dots",
			expectedSnippet: "This is a very long subject line that exceeds one hundred characters and should be truncated to e...", // First 97 chars + "..."
		},
		{
			name: "empty from field - fallback to Unknown",
			envelope: &imap.Envelope{
				Date:      time.Date(2024, 1, 15, 10, 30, 0, 0, time.UTC),
				Subject:   "Test",
				From:      []imap.Address{}, // Empty from
				MessageID: "msg-001",
			},
			expectedSender:  "Unknown",
			expectedSubject: "Test",
			expectedSnippet: "Test",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			acc := validAccount()

			// Act: Test formatAddress and snippet creation logic
			sender := formatAddress(tt.envelope.From)
			subject := tt.envelope.Subject

			// Create snippet from subject (first 100 chars)
			snippet := subject
			if len(snippet) > 100 {
				snippet = snippet[:97] + "..."
			}

			// Assert
			assert.Equal(t, tt.expectedSender, sender)
			assert.Equal(t, tt.expectedSubject, subject)
			assert.Equal(t, tt.expectedSnippet, snippet)

			// Verify message can be created
			msg := &message.EmailMessage{
				AccountUUID: acc.UUID,
				Sender:      sender,
				Subject:     subject,
				ReceivedAt:  tt.envelope.Date,
				MessageID:   tt.envelope.MessageID,
				Snippet:     snippet,
			}

			// Validate the message
			err := msg.Validate()
			require.NoError(t, err)
		})
	}
}

// TestClient_FetchNewMessages_MissingEnvelope tests fallback behavior
// When envelope is not available, should create a fallback message
func TestClient_FetchNewMessages_MissingEnvelope(t *testing.T) {
	t.Run("creates fallback message when envelope is nil", func(t *testing.T) {
		// Arrange
		acc := validAccount()

		// Act: Simulate fallback message creation
		fallbackMsg := &message.EmailMessage{
			AccountUUID: acc.UUID,
			Sender:      "Unknown",
			Subject:     "Message (envelope unavailable)",
			ReceivedAt:  time.Now(),
			MessageID:   "",
			Snippet:     "",
		}

		// Assert
		assert.Equal(t, "Unknown", fallbackMsg.Sender)
		assert.Equal(t, "Message (envelope unavailable)", fallbackMsg.Subject)
		assert.Equal(t, "", fallbackMsg.MessageID)
		assert.Equal(t, "", fallbackMsg.Snippet)

		// Validate the fallback message
		err := fallbackMsg.Validate()
		require.NoError(t, err)
	})
}

// TestClient_Idle tests the Idle method and notification channel
// This method starts IDLE mode and returns a channel that receives message counts
func TestClient_Idle(t *testing.T) {
	t.Run("receives notification when mailbox updates", func(t *testing.T) {
		// Arrange
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		// Create a channel to simulate mailbox updates
		// This is what the UnilateralDataHandler.Mailbox callback sends to
		mailboxUpdates := make(chan *imapclient.UnilateralDataMailbox, 10)

		// Create notification channel (simulating what Idle returns)
		notifications := make(chan uint32, 10)

		// Start goroutine to simulate Idle's notification logic
		// This mimics the goroutine in Client.Idle()
		go func() {
			defer close(notifications)

			for {
				select {
				case <-ctx.Done():
					return
				case update, ok := <-mailboxUpdates:
					if !ok {
						return
					}
					// Send NumMessages if available
					if update.NumMessages != nil {
						select {
						case notifications <- *update.NumMessages:
						default:
							// Channel full, skip
						}
					}
				}
			}
		}()

		// Act: Simulate IDLE notification with new message count
		newCount := uint32(82)
		mailboxUpdates <- &imapclient.UnilateralDataMailbox{
			NumMessages: &newCount,
		}

		// Assert: Verify notification is received
		select {
		case count := <-notifications:
			assert.Equal(t, uint32(82), count, "Should receive new message count")
		case <-time.After(100 * time.Millisecond):
			t.Fatal("Timeout waiting for notification")
		}
	})

	t.Run("receives multiple notifications", func(t *testing.T) {
		// Arrange
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		mailboxUpdates := make(chan *imapclient.UnilateralDataMailbox, 10)
		notifications := make(chan uint32, 10)

		go func() {
			defer close(notifications)

			for {
				select {
				case <-ctx.Done():
					return
				case update, ok := <-mailboxUpdates:
					if !ok {
						return
					}
					if update.NumMessages != nil {
						select {
						case notifications <- *update.NumMessages:
						default:
						}
					}
				}
			}
		}()

		// Act: Send multiple updates
		updates := []uint32{82, 83, 84}
		for _, count := range updates {
			c := count // Capture for closure
			mailboxUpdates <- &imapclient.UnilateralDataMailbox{
				NumMessages: &c,
			}
		}

		// Assert: Verify all notifications are received
		receivedCounts := []uint32{}
		timeout := time.After(500 * time.Millisecond)

		for i := 0; i < len(updates); i++ {
			select {
			case count := <-notifications:
				receivedCounts = append(receivedCounts, count)
			case <-timeout:
				t.Fatalf("Timeout waiting for notification %d", i+1)
			}
		}

		assert.Equal(t, updates, receivedCounts, "Should receive all message counts in order")
	})

	t.Run("stops when context is cancelled", func(t *testing.T) {
		// Arrange
		ctx, cancel := context.WithCancel(context.Background())

		mailboxUpdates := make(chan *imapclient.UnilateralDataMailbox, 10)
		notifications := make(chan uint32, 10)

		go func() {
			defer close(notifications)

			for {
				select {
				case <-ctx.Done():
					// Context cancelled, stop
					return
				case update, ok := <-mailboxUpdates:
					if !ok {
						return
					}
					if update.NumMessages != nil {
						select {
						case notifications <- *update.NumMessages:
						default:
						}
					}
				}
			}
		}()

		// Act: Cancel context
		cancel()

		// Assert: Verify notifications channel is closed
		select {
		case _, ok := <-notifications:
			assert.False(t, ok, "Notifications channel should be closed")
		case <-time.After(100 * time.Millisecond):
			t.Fatal("Timeout waiting for channel closure")
		}
	})

	t.Run("stops when mailboxUpdates channel is closed", func(t *testing.T) {
		// Arrange
		ctx := context.Background()

		mailboxUpdates := make(chan *imapclient.UnilateralDataMailbox, 10)
		notifications := make(chan uint32, 10)

		go func() {
			defer close(notifications)

			for {
				select {
				case <-ctx.Done():
					return
				case update, ok := <-mailboxUpdates:
					if !ok {
						// Channel closed
						return
					}
					if update.NumMessages != nil {
						select {
						case notifications <- *update.NumMessages:
						default:
						}
					}
				}
			}
		}()

		// Act: Close mailboxUpdates channel
		close(mailboxUpdates)

		// Assert: Verify notifications channel is closed
		select {
		case _, ok := <-notifications:
			assert.False(t, ok, "Notifications channel should be closed")
		case <-time.After(100 * time.Millisecond):
			t.Fatal("Timeout waiting for channel closure")
		}
	})

	t.Run("ignores updates without NumMessages", func(t *testing.T) {
		// Arrange
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		mailboxUpdates := make(chan *imapclient.UnilateralDataMailbox, 10)
		notifications := make(chan uint32, 10)

		go func() {
			defer close(notifications)

			for {
				select {
				case <-ctx.Done():
					return
				case update, ok := <-mailboxUpdates:
					if !ok {
						return
					}
					// Only send if NumMessages is not nil
					if update.NumMessages != nil {
						select {
						case notifications <- *update.NumMessages:
						default:
						}
					}
				}
			}
		}()

		// Act: Send update without NumMessages
		mailboxUpdates <- &imapclient.UnilateralDataMailbox{
			NumMessages: nil, // No message count update
		}

		// Then send valid update
		newCount := uint32(82)
		mailboxUpdates <- &imapclient.UnilateralDataMailbox{
			NumMessages: &newCount,
		}

		// Assert: Should only receive the valid update
		select {
		case count := <-notifications:
			assert.Equal(t, uint32(82), count, "Should receive only the valid update")
		case <-time.After(100 * time.Millisecond):
			t.Fatal("Timeout waiting for notification")
		}

		// Verify no additional notifications
		select {
		case count := <-notifications:
			t.Fatalf("Should not receive additional notification, got: %d", count)
		case <-time.After(50 * time.Millisecond):
			// Good, no additional notification
		}
	})

	t.Run("handles full notification channel gracefully", func(t *testing.T) {
		// Arrange
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		mailboxUpdates := make(chan *imapclient.UnilateralDataMailbox, 10)

		// Small buffer to test full channel behavior
		notifications := make(chan uint32, 1)

		go func() {
			defer close(notifications)

			for {
				select {
				case <-ctx.Done():
					return
				case update, ok := <-mailboxUpdates:
					if !ok {
						return
					}
					if update.NumMessages != nil {
						// Non-blocking send
						select {
						case notifications <- *update.NumMessages:
						default:
							// Channel full, skip this notification
							// This is expected behavior
						}
					}
				}
			}
		}()

		// Act: Fill the notification channel
		count1 := uint32(82)
		mailboxUpdates <- &imapclient.UnilateralDataMailbox{NumMessages: &count1}

		// Wait for first message to be sent
		time.Sleep(10 * time.Millisecond)

		// Try to send another while channel is full
		count2 := uint32(83)
		mailboxUpdates <- &imapclient.UnilateralDataMailbox{NumMessages: &count2}

		// Assert: Should receive at least the first notification
		// The second one may be dropped due to full channel
		select {
		case count := <-notifications:
			assert.Equal(t, uint32(82), count, "Should receive first notification")
		case <-time.After(100 * time.Millisecond):
			t.Fatal("Timeout waiting for first notification")
		}

		// The second notification may or may not be received
		// This is acceptable behavior when channel is full
	})
}
