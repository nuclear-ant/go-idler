package message

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestEmailMessage_Validate tests message validation
func TestEmailMessage_Validate(t *testing.T) {
	now := time.Now()

	tests := []struct {
		name    string
		message EmailMessage
		wantErr error
	}{
		{
			name: "valid message with all fields",
			message: EmailMessage{
				AccountUUID: "account-uuid-123",
				Sender:      "sender@example.com",
				Subject:     "Test Subject",
				ReceivedAt:  now,
				MessageID:   "msg-id-123",
				Snippet:     "This is a preview...",
			},
			wantErr: nil,
		},
		{
			name: "valid message with minimal fields",
			message: EmailMessage{
				AccountUUID: "account-uuid-123",
				Sender:      "sender@example.com",
				Subject:     "Test Subject",
				ReceivedAt:  now,
				// MessageID and Snippet are optional
			},
			wantErr: nil,
		},
		{
			name: "valid message with empty subject",
			message: EmailMessage{
				AccountUUID: "account-uuid-123",
				Sender:      "sender@example.com",
				Subject:     "", // Empty subject is allowed
				ReceivedAt:  now,
			},
			wantErr: nil,
		},
		{
			name: "empty account UUID",
			message: EmailMessage{
				AccountUUID: "", // Invalid
				Sender:      "sender@example.com",
				Subject:     "Test Subject",
				ReceivedAt:  now,
			},
			wantErr: ErrEmptyAccountUUID,
		},
		{
			name: "empty sender",
			message: EmailMessage{
				AccountUUID: "account-uuid-123",
				Sender:      "", // Invalid
				Subject:     "Test Subject",
				ReceivedAt:  now,
			},
			wantErr: ErrEmptySender,
		},
		{
			name: "zero timestamp",
			message: EmailMessage{
				AccountUUID: "account-uuid-123",
				Sender:      "sender@example.com",
				Subject:     "Test Subject",
				ReceivedAt:  time.Time{}, // Invalid - zero value
			},
			wantErr: ErrInvalidTimestamp,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.message.Validate()

			if tt.wantErr != nil {
				require.Error(t, err)
				assert.ErrorIs(t, err, tt.wantErr)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

// TestEmailMessage_HasSnippet tests the HasSnippet method
func TestEmailMessage_HasSnippet(t *testing.T) {
	tests := []struct {
		name    string
		message EmailMessage
		want    bool
	}{
		{
			name: "message with snippet",
			message: EmailMessage{
				Snippet: "This is a preview of the email content...",
			},
			want: true,
		},
		{
			name: "message without snippet",
			message: EmailMessage{
				Snippet: "",
			},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.message.HasSnippet()
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestEmailMessage_HasMessageID tests the HasMessageID method
func TestEmailMessage_HasMessageID(t *testing.T) {
	tests := []struct {
		name    string
		message EmailMessage
		want    bool
	}{
		{
			name: "message with message ID",
			message: EmailMessage{
				MessageID: "imap-msg-id-12345",
			},
			want: true,
		},
		{
			name: "message without message ID",
			message: EmailMessage{
				MessageID: "",
			},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.message.HasMessageID()
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestNewEmailMessage tests the factory function
func TestNewEmailMessage(t *testing.T) {
	now := time.Now()

	tests := []struct {
		name        string
		accountUUID string
		sender      string
		subject     string
		receivedAt  time.Time
		wantErr     error
	}{
		{
			name:        "valid message creation",
			accountUUID: "account-uuid-123",
			sender:      "sender@example.com",
			subject:     "Test Subject",
			receivedAt:  now,
			wantErr:     nil,
		},
		{
			name:        "valid message with empty subject",
			accountUUID: "account-uuid-123",
			sender:      "sender@example.com",
			subject:     "",
			receivedAt:  now,
			wantErr:     nil,
		},
		{
			name:        "empty account UUID",
			accountUUID: "",
			sender:      "sender@example.com",
			subject:     "Test Subject",
			receivedAt:  now,
			wantErr:     ErrEmptyAccountUUID,
		},
		{
			name:        "empty sender",
			accountUUID: "account-uuid-123",
			sender:      "",
			subject:     "Test Subject",
			receivedAt:  now,
			wantErr:     ErrEmptySender,
		},
		{
			name:        "zero timestamp",
			accountUUID: "account-uuid-123",
			sender:      "sender@example.com",
			subject:     "Test Subject",
			receivedAt:  time.Time{},
			wantErr:     ErrInvalidTimestamp,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			msg, err := NewEmailMessage(tt.accountUUID, tt.sender, tt.subject, tt.receivedAt)

			if tt.wantErr != nil {
				require.Error(t, err)
				assert.ErrorIs(t, err, tt.wantErr)
				assert.Nil(t, msg)
			} else {
				require.NoError(t, err)
				require.NotNil(t, msg)
				assert.Equal(t, tt.accountUUID, msg.AccountUUID)
				assert.Equal(t, tt.sender, msg.Sender)
				assert.Equal(t, tt.subject, msg.Subject)
				assert.Equal(t, tt.receivedAt, msg.ReceivedAt)
				// Optional fields should be empty
				assert.Empty(t, msg.MessageID)
				assert.Empty(t, msg.Snippet)
			}
		})
	}
}

// TestEmailMessageBuilder tests the builder pattern
func TestEmailMessageBuilder(t *testing.T) {
	now := time.Now()

	t.Run("build valid message with all fields", func(t *testing.T) {
		msg, err := NewEmailMessageBuilder().
			WithAccountUUID("account-uuid-123").
			WithSender("sender@example.com").
			WithSubject("Test Subject").
			WithReceivedAt(now).
			WithMessageID("msg-id-123").
			WithSnippet("This is a preview...").
			Build()

		require.NoError(t, err)
		require.NotNil(t, msg)
		assert.Equal(t, "account-uuid-123", msg.AccountUUID)
		assert.Equal(t, "sender@example.com", msg.Sender)
		assert.Equal(t, "Test Subject", msg.Subject)
		assert.Equal(t, now, msg.ReceivedAt)
		assert.Equal(t, "msg-id-123", msg.MessageID)
		assert.Equal(t, "This is a preview...", msg.Snippet)
	})

	t.Run("build valid message with minimal fields", func(t *testing.T) {
		msg, err := NewEmailMessageBuilder().
			WithAccountUUID("account-uuid-123").
			WithSender("sender@example.com").
			WithSubject("Test Subject").
			WithReceivedAt(now).
			Build()

		require.NoError(t, err)
		require.NotNil(t, msg)
		assert.Equal(t, "account-uuid-123", msg.AccountUUID)
		assert.Equal(t, "sender@example.com", msg.Sender)
		assert.Equal(t, "Test Subject", msg.Subject)
		assert.Equal(t, now, msg.ReceivedAt)
		assert.Empty(t, msg.MessageID)
		assert.Empty(t, msg.Snippet)
	})

	t.Run("builder validates on build - empty account UUID", func(t *testing.T) {
		msg, err := NewEmailMessageBuilder().
			WithAccountUUID(""). // Invalid
			WithSender("sender@example.com").
			WithSubject("Test Subject").
			WithReceivedAt(now).
			Build()

		require.Error(t, err)
		assert.ErrorIs(t, err, ErrEmptyAccountUUID)
		assert.Nil(t, msg)
	})

	t.Run("builder validates on build - empty sender", func(t *testing.T) {
		msg, err := NewEmailMessageBuilder().
			WithAccountUUID("account-uuid-123").
			WithSender(""). // Invalid
			WithSubject("Test Subject").
			WithReceivedAt(now).
			Build()

		require.Error(t, err)
		assert.ErrorIs(t, err, ErrEmptySender)
		assert.Nil(t, msg)
	})

	t.Run("builder validates on build - zero timestamp", func(t *testing.T) {
		msg, err := NewEmailMessageBuilder().
			WithAccountUUID("account-uuid-123").
			WithSender("sender@example.com").
			WithSubject("Test Subject").
			WithReceivedAt(time.Time{}). // Invalid
			Build()

		require.Error(t, err)
		assert.ErrorIs(t, err, ErrInvalidTimestamp)
		assert.Nil(t, msg)
	})

	t.Run("builder method chaining", func(t *testing.T) {
		// Test that all With* methods return the builder for chaining
		builder := NewEmailMessageBuilder()

		assert.Same(t, builder, builder.WithAccountUUID("account-uuid"))
		assert.Same(t, builder, builder.WithSender("sender@example.com"))
		assert.Same(t, builder, builder.WithSubject("Subject"))
		assert.Same(t, builder, builder.WithReceivedAt(now))
		assert.Same(t, builder, builder.WithMessageID("msg-id"))
		assert.Same(t, builder, builder.WithSnippet("snippet"))
	})
}

// TestEmailMessage_ValueObject tests that EmailMessage behaves as a value object
func TestEmailMessage_ValueObject(t *testing.T) {
	now := time.Now()

	t.Run("two messages with same values are equal", func(t *testing.T) {
		msg1 := EmailMessage{
			AccountUUID: "account-uuid-123",
			Sender:      "sender@example.com",
			Subject:     "Test",
			ReceivedAt:  now,
			MessageID:   "msg-id",
			Snippet:     "preview",
		}

		msg2 := EmailMessage{
			AccountUUID: "account-uuid-123",
			Sender:      "sender@example.com",
			Subject:     "Test",
			ReceivedAt:  now,
			MessageID:   "msg-id",
			Snippet:     "preview",
		}

		// Value objects with same attributes should be equal
		assert.Equal(t, msg1, msg2)
	})

	t.Run("messages with different values are not equal", func(t *testing.T) {
		msg1 := EmailMessage{
			AccountUUID: "account-uuid-123",
			Sender:      "sender@example.com",
			Subject:     "Test",
			ReceivedAt:  now,
		}

		msg2 := EmailMessage{
			AccountUUID: "account-uuid-456", // Different
			Sender:      "sender@example.com",
			Subject:     "Test",
			ReceivedAt:  now,
		}

		assert.NotEqual(t, msg1, msg2)
	})
}

// TestEmailMessage_Integration tests a realistic message creation scenario
func TestEmailMessage_Integration(t *testing.T) {
	// Scenario: IMAP watcher detects new Gmail message

	accountUUID := "gmail-account-uuid-789"
	sender := "important@company.com"
	subject := "Urgent: Review Required"
	receivedAt := time.Now()
	messageID := "gmail-msg-id-12345"
	snippet := "Please review the attached document by end of day..."

	// Create message using builder
	msg, err := NewEmailMessageBuilder().
		WithAccountUUID(accountUUID).
		WithSender(sender).
		WithSubject(subject).
		WithReceivedAt(receivedAt).
		WithMessageID(messageID).
		WithSnippet(snippet).
		Build()

	require.NoError(t, err)
	require.NotNil(t, msg)

	// Validate all fields
	assert.Equal(t, accountUUID, msg.AccountUUID)
	assert.Equal(t, sender, msg.Sender)
	assert.Equal(t, subject, msg.Subject)
	assert.Equal(t, receivedAt, msg.ReceivedAt)
	assert.Equal(t, messageID, msg.MessageID)
	assert.Equal(t, snippet, msg.Snippet)

	// Check convenience methods
	assert.True(t, msg.HasMessageID())
	assert.True(t, msg.HasSnippet())

	// Validate the message
	err = msg.Validate()
	assert.NoError(t, err)

	// This message would now be broadcast via WebSocket and then discarded
	// No persistence, no ID field - pure value object
}
