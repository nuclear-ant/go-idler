package imap

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/nuclear-ant/go-idler/internal/domain/account"
	"github.com/nuclear-ant/go-idler/internal/domain/message"
)

// Client wraps an IMAP connection and provides high-level operations
// This is a wrapper around go-imap/v2 client to simplify our usage
type Client struct {
	// client is the underlying go-imap client
	client *imapclient.Client

	// account is the account this client is connected to
	account *account.Account

	// mailboxUpdates receives notifications when mailbox changes (new mail, etc.)
	mailboxUpdates chan *imapclient.UnilateralDataMailbox

	// lastMessageCount tracks the total message count in the mailbox
	// When IDLE fires, NumMessages tells us the new count
	// New messages have sequence numbers from (lastMessageCount + 1) to NumMessages
	lastMessageCount uint32
}

// NewClient creates a new IMAP client and connects to the server
//
// Process:
//  1. Establish TCP/TLS connection to IMAP server
//  2. Authenticate using credentials from the account
//  3. Select the specified folder for monitoring
//
// Returns:
//   - *Client: Connected and authenticated IMAP client
//   - error: Connection or authentication error
func NewClient(ctx context.Context, acc *account.Account) (*Client, error) {
	// Build server address (host:port)
	addr := fmt.Sprintf("%s:%d", acc.IMAPConfig.Host, acc.IMAPConfig.Port)

	// Create mailbox update channel
	// This will receive notifications when the mailbox changes (new mail, etc.)
	mailboxUpdates := make(chan *imapclient.UnilateralDataMailbox, 10)

	// Connection options with unilateral data handler
	// This handler is called when the server sends updates (like during IDLE)
	options := &imapclient.Options{
		// DebugWriter can be set for debugging
		// DebugWriter: os.Stdout,
		UnilateralDataHandler: &imapclient.UnilateralDataHandler{
			// Mailbox is called when mailbox status changes
			// This happens during IDLE when new mail arrives
			Mailbox: func(data *imapclient.UnilateralDataMailbox) {
				// Send update to channel (non-blocking)
				select {
				case mailboxUpdates <- data:
				default:
					// Channel full, skip this update
				}
			},
		},
	}

	// Establish connection
	// go-imap v2's Dial functions return *imapclient.Client directly
	var client *imapclient.Client
	var err error

	if acc.IMAPConfig.UseTLS {
		// Direct TLS connection (IMAPS on port 993)
		// This is more secure than STARTTLS
		client, err = imapclient.DialTLS(addr, options)
		if err != nil {
			close(mailboxUpdates)
			return nil, fmt.Errorf("failed to connect to IMAP server: %w", err)
		}
	} else {
		// Plain connection (not recommended for production)
		// This should only be used for testing or internal networks
		client, err = imapclient.DialInsecure(addr, options)
		if err != nil {
			close(mailboxUpdates)
			return nil, fmt.Errorf("failed to connect to IMAP server: %w", err)
		}
	}

	// Authenticate based on credential type
	if err := authenticate(ctx, client, acc); err != nil {
		client.Close()
		close(mailboxUpdates)
		return nil, fmt.Errorf("authentication failed: %w", err)
	}

	return &Client{
		client:         client,
		account:        acc,
		mailboxUpdates: mailboxUpdates,
	}, nil
}

// authenticate handles authentication based on credential type
//
// Supports:
//   - password: Plain password authentication
//   - app_password: Same as password (Gmail app-specific passwords)
//   - oauth2: OAuth2 XOAUTH2 authentication (Gmail, Outlook)
func authenticate(ctx context.Context, client *imapclient.Client, acc *account.Account) error {
	switch acc.Credentials.Type {
	case account.AuthTypePassword, account.AuthTypeAppPassword:
		// Standard LOGIN authentication
		// Most IMAP servers support this
		if err := client.Login(acc.IMAPConfig.Username, acc.Credentials.Password).Wait(); err != nil {
			return fmt.Errorf("login failed: %w", err)
		}
		return nil

	case account.AuthTypeOAuth2:
		// OAuth2 XOAUTH2 SASL authentication
		// Used by Gmail, Outlook, and other modern providers
		// Format: user=<email>\x01auth=Bearer <token>\x01\x01
		saslClient := &oauth2SASLClient{
			username: acc.IMAPConfig.Username,
			token:    acc.Credentials.OAuth2AccessToken,
		}

		if err := client.Authenticate(saslClient); err != nil {
			return fmt.Errorf("OAuth2 authentication failed: %w", err)
		}
		return nil

	default:
		return fmt.Errorf("unsupported authentication type: %s", acc.Credentials.Type)
	}
}

// oauth2SASLClient implements SASL XOAUTH2 authentication
// This is required for OAuth2 authentication with IMAP
type oauth2SASLClient struct {
	username string
	token    string
}

// Start initiates the SASL exchange
// For XOAUTH2, we send the credentials in the initial response
func (c *oauth2SASLClient) Start() (mech string, ir []byte, err error) {
	// XOAUTH2 format:
	// user=<username>\x01auth=Bearer <token>\x01\x01
	auth := fmt.Sprintf("user=%s\x01auth=Bearer %s\x01\x01", c.username, c.token)
	return "XOAUTH2", []byte(auth), nil
}

// Next continues the SASL exchange
// XOAUTH2 is a one-step mechanism, so this should not be called
func (c *oauth2SASLClient) Next(challenge []byte) ([]byte, error) {
	// XOAUTH2 doesn't use challenges
	return nil, fmt.Errorf("unexpected server challenge in XOAUTH2")
}

// SelectFolder selects the folder to monitor
//
// This must be called before using IDLE or fetching messages
// Common folders: INBOX, Sent, Trash, [Gmail]/All Mail
//
// Initializes lastMessageCount to the current message count
// This ensures we only fetch NEW messages that arrive after this point
func (c *Client) SelectFolder(ctx context.Context) error {
	// Select the folder specified in the account
	// go-imap v2 uses Select command
	selectData, err := c.client.Select(c.account.Folder, nil).Wait()
	if err != nil {
		return fmt.Errorf("failed to select folder %s: %w", c.account.Folder, err)
	}

	// Initialize message count tracking
	// All messages currently in the folder will be ignored
	// Only NEW messages (with sequence number > this count) will be processed
	c.lastMessageCount = selectData.NumMessages
	log.Printf("[Client] Folder has %d messages, will only fetch new messages after this point", c.lastMessageCount)

	return nil
}

// FetchNewMessages fetches new messages based on the current message count
//
// Uses sequence numbers from IDLE notification (NumMessages value)
// Sequence numbers are ALWAYS available immediately (no indexing delay like UIDs)
//
// Returns:
//   - []*message.EmailMessage: Slice of new email messages
//   - error: Fetch error
func (c *Client) FetchNewMessages(ctx context.Context, newCount uint32) ([]*message.EmailMessage, error) {
	// Check if there are actually new messages
	if newCount <= c.lastMessageCount {
		log.Printf("[Client] No new messages (count: %d, last seen: %d)", newCount, c.lastMessageCount)
		return []*message.EmailMessage{}, nil
	}

	// Calculate sequence numbers of new messages
	// If old count was 8 and new count is 11, new messages are at sequence 9, 10, 11
	firstNew := c.lastMessageCount + 1
	lastNew := newCount

	log.Printf("[Client] Fetching new messages: sequence %d to %d", firstNew, lastNew)

	// Build sequence set for new messages
	var seqSet imap.SeqSet
	if firstNew == lastNew {
		// Single message
		seqSet = imap.SeqSetNum(firstNew)
	} else {
		// Range of messages
		seqSet = imap.SeqSet{
			imap.SeqRange{
				Start: firstNew,
				Stop:  lastNew,
			},
		}
	}

	// Fetch by sequence number (no search needed, always works immediately!)
	fetchCmd := c.client.Fetch(seqSet, &imap.FetchOptions{
		Envelope: true,
		UID:      true, // Still get UID for logging
	})

	messages := []*message.EmailMessage{}

	// Iterate through fetch results
	for {
		msgData := fetchCmd.Next()
		if msgData == nil {
			// No more messages
			break
		}

		// Extract envelope and UID from the message
		var envelope *imap.Envelope
		var msgUID imap.UID

		// Iterate through all fetch items
		for {
			item := msgData.Next()
			if item == nil {
				break
			}

			// Type assert to get data (value type, not pointer)
			switch data := item.(type) {
			case imapclient.FetchItemDataEnvelope:
				envelope = data.Envelope
			case imapclient.FetchItemDataUID:
				msgUID = data.UID
			}
		}

		// If we got an envelope, extract message details
		if envelope != nil {
			sender := formatAddress(envelope.From)
			subject := envelope.Subject
			receivedAt := envelope.Date
			messageID := envelope.MessageID

			// Create snippet from subject (first 100 chars)
			snippet := subject
			if len(snippet) > 100 {
				snippet = snippet[:97] + "..."
			}

			log.Printf("[Client] Fetched message UID=%d: %s from %s", msgUID, subject, sender)

			emailMsg := &message.EmailMessage{
				AccountUUID: c.account.UUID,
				Sender:      sender,
				Subject:     subject,
				ReceivedAt:  receivedAt,
				MessageID:   messageID,
				Snippet:     snippet,
			}
			messages = append(messages, emailMsg)
		} else {
			// Fallback if envelope is missing
			log.Printf("[Client] Warning: Message has no envelope (UID=%d)", msgUID)
			emailMsg := &message.EmailMessage{
				AccountUUID: c.account.UUID,
				Sender:      "Unknown",
				Subject:     "Message (envelope unavailable)",
				ReceivedAt:  time.Now(),
				MessageID:   "",
				Snippet:     "",
			}
			messages = append(messages, emailMsg)
		}
	}

	if err := fetchCmd.Close(); err != nil {
		return nil, fmt.Errorf("fetch failed: %w", err)
	}

	// Update message count tracking
	log.Printf("[Client] Updated message count from %d to %d", c.lastMessageCount, newCount)
	c.lastMessageCount = newCount

	return messages, nil
}

// formatAddress formats an IMAP address list into a string
// Returns the first address in "Name <email>" format, or just "email"
func formatAddress(addresses []imap.Address) string {
	if len(addresses) == 0 {
		return "Unknown"
	}

	addr := addresses[0]
	email := fmt.Sprintf("%s@%s", addr.Mailbox, addr.Host)

	if addr.Name != "" {
		return fmt.Sprintf("%s <%s>", addr.Name, email)
	}

	return email
}

// Close closes the IMAP connection gracefully
// This should be called when done with the client
func (c *Client) Close() error {
	if c.client == nil {
		return nil
	}

	// Logout first (graceful disconnect)
	if err := c.client.Logout().Wait(); err != nil {
		// If logout fails, just close the connection
		return c.client.Close()
	}

	return c.client.Close()
}

// Idle starts IDLE mode for real-time notifications
//
// IMAP IDLE allows the server to push notifications when new mail arrives
// This avoids polling and provides instant notifications
//
// Returns:
//   - *imapclient.IdleCommand: The IDLE command (call Close() to stop IDLE without closing connection)
//   - <-chan uint32: Channel that receives the new message count when mailbox changes
//   - error: IDLE start error
//
// Note: IDLE has a 29-minute timeout per RFC 2177
// Call Close() on the IdleCommand to stop IDLE (sends DONE), then you can fetch messages
// The connection remains open after Close() - you can restart IDLE on the same connection
func (c *Client) Idle(ctx context.Context) (*imapclient.IdleCommand, <-chan uint32, error) {
	// Create channel for message count notifications
	// Sends the new total message count (which is also the highest sequence number)
	notifications := make(chan uint32, 10)

	// Start IDLE command
	// This blocks until the server acknowledges, then IDLE is running
	idleCmd, err := c.client.Idle()
	if err != nil {
		close(notifications)
		return nil, notifications, fmt.Errorf("failed to start IDLE: %w", err)
	}

	// Listen for mailbox updates in a goroutine
	go func() {
		defer close(notifications)

		for {
			select {
			case <-ctx.Done():
				// Context cancelled, stop IDLE
				idleCmd.Close()
				return

			case update, ok := <-c.mailboxUpdates:
				if !ok {
					// Channel closed
					idleCmd.Close()
					return
				}

				// Check if message count changed (new mail)
				if update.NumMessages != nil {
					// Send the new message count
					// This is the total number of messages in the mailbox
					// Also equals the highest sequence number
					select {
					case notifications <- *update.NumMessages:
					default:
						// Channel full, skip notification
					}
				}
			}
		}
	}()

	return idleCmd, notifications, nil
}

// StopIdle stops the current IDLE operation
// This is handled automatically when the context is cancelled
func (c *Client) StopIdle() error {
	// IDLE is stopped by closing the command or cancelling context
	// This is a no-op since we handle it in Idle()
	return nil
}
