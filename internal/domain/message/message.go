package message

import (
	"errors"
	"time"
)

// EmailMessage is a value object representing incoming email metadata
// This is a VALUE OBJECT, not an entity:
// - No identity (no ID field)
// - Immutable (no methods that change state)
// - Defined entirely by its attributes
// - Not persisted (ephemeral)
//
// Purpose: Broadcast email notifications via WebSocket
// Lifecycle: Created when IMAP IDLE detects new mail → Broadcast → Discarded
//
// The actual email content lives on the IMAP server
// Clients should query IMAP directly to read full messages
type EmailMessage struct {
	// AccountUUID identifies which account received this message
	// This is the public UUID from the Account entity
	// Clients need this to know which IMAP account to query for full message
	AccountUUID string

	// Sender is the email address of who sent the message
	// Typically extracted from the "From" header
	Sender string

	// Subject is the email subject line
	Subject string

	// ReceivedAt is when the message was received
	// This is the server timestamp, not when we detected it
	ReceivedAt time.Time

	// MessageID is the unique IMAP message identifier
	// This can be used to:
	// - Deduplicate notifications (same message detected multiple times)
	// - Allow clients to fetch the full message from IMAP
	// Optional: May be empty if IMAP server doesn't provide it
	MessageID string

	// Snippet is a short preview of the message body (optional)
	// Typically the first 100-200 characters
	// Useful for notification displays without fetching full message
	// May be empty if not available or not needed
	Snippet string
}

// Validation errors
var (
	ErrEmptyAccountUUID = errors.New("account UUID cannot be empty")
	ErrEmptySender      = errors.New("sender cannot be empty")
	ErrInvalidTimestamp = errors.New("received timestamp cannot be zero")
)

// Validate checks if the message metadata is valid
// Since EmailMessage is a value object, validation happens at creation
func (m *EmailMessage) Validate() error {
	// AccountUUID is required - we need to know which account received this
	if m.AccountUUID == "" {
		return ErrEmptyAccountUUID
	}

	// Sender is required - every email has a sender
	if m.Sender == "" {
		return ErrEmptySender
	}

	// ReceivedAt must be set
	// time.Time zero value is January 1, year 1, 00:00:00 UTC
	// IsZero() checks if the time is this zero value
	if m.ReceivedAt.IsZero() {
		return ErrInvalidTimestamp
	}

	// Subject, MessageID, and Snippet are optional
	// They can be empty strings

	return nil
}

// HasSnippet checks if the message has a preview snippet
// This is a convenience method for checking if snippet is available
func (m *EmailMessage) HasSnippet() bool {
	return m.Snippet != ""
}

// HasMessageID checks if the message has an IMAP message ID
// Useful for determining if we can deduplicate or fetch from IMAP
func (m *EmailMessage) HasMessageID() bool {
	return m.MessageID != ""
}

// NewEmailMessage creates a new EmailMessage with validation
// This is a factory function that ensures we never have invalid messages
//
// Parameters:
// - accountUUID: The public UUID of the account that received this message
// - sender: The email address of the sender
// - subject: The email subject line
// - receivedAt: When the message was received
//
// Optional parameters can be set after creation if needed
func NewEmailMessage(accountUUID, sender, subject string, receivedAt time.Time) (*EmailMessage, error) {
	// Create the message
	msg := &EmailMessage{
		AccountUUID: accountUUID,
		Sender:      sender,
		Subject:     subject,
		ReceivedAt:  receivedAt,
	}

	// Validate before returning
	if err := msg.Validate(); err != nil {
		return nil, err
	}

	return msg, nil
}

// Builder pattern for flexible message construction
// Useful when you want to set optional fields (MessageID, Snippet)

// EmailMessageBuilder helps construct EmailMessage instances
type EmailMessageBuilder struct {
	accountUUID string
	sender      string
	subject     string
	receivedAt  time.Time
	messageID   string
	snippet     string
}

// NewEmailMessageBuilder creates a new builder
func NewEmailMessageBuilder() *EmailMessageBuilder {
	return &EmailMessageBuilder{}
}

// WithAccountUUID sets the account UUID
// Returns the builder for method chaining
func (b *EmailMessageBuilder) WithAccountUUID(uuid string) *EmailMessageBuilder {
	b.accountUUID = uuid
	return b
}

// WithSender sets the sender email address
func (b *EmailMessageBuilder) WithSender(sender string) *EmailMessageBuilder {
	b.sender = sender
	return b
}

// WithSubject sets the email subject
func (b *EmailMessageBuilder) WithSubject(subject string) *EmailMessageBuilder {
	b.subject = subject
	return b
}

// WithReceivedAt sets the received timestamp
func (b *EmailMessageBuilder) WithReceivedAt(t time.Time) *EmailMessageBuilder {
	b.receivedAt = t
	return b
}

// WithMessageID sets the IMAP message ID (optional)
func (b *EmailMessageBuilder) WithMessageID(id string) *EmailMessageBuilder {
	b.messageID = id
	return b
}

// WithSnippet sets the message preview snippet (optional)
func (b *EmailMessageBuilder) WithSnippet(snippet string) *EmailMessageBuilder {
	b.snippet = snippet
	return b
}

// Build constructs the EmailMessage and validates it
func (b *EmailMessageBuilder) Build() (*EmailMessage, error) {
	msg := &EmailMessage{
		AccountUUID: b.accountUUID,
		Sender:      b.sender,
		Subject:     b.subject,
		ReceivedAt:  b.receivedAt,
		MessageID:   b.messageID,
		Snippet:     b.snippet,
	}

	// Validate the constructed message
	if err := msg.Validate(); err != nil {
		return nil, err
	}

	return msg, nil
}
