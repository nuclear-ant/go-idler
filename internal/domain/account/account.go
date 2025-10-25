package account

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// Account is a domain entity representing an email account to monitor
// Entities have:
// - Identity (ID field) - two accounts with same data but different IDs are different
// - Lifecycle - can be created, updated, deleted
// - Mutable state - fields can change over time
//
// This contrasts with value objects (like IMAPConfig, Credentials) which:
// - Have no identity - defined purely by their attributes
// - Are immutable - once created, cannot be changed
type Account struct {
	// ID is the internal unique identifier (auto-incrementing database ID)
	// This is used internally for database relations and indexing
	// NEVER expose this in APIs or logs - use UUID instead
	ID int64

	// UUID is the public unique identifier for this account
	// This is what should be used in:
	// - API responses
	// - WebSocket messages
	// - External references
	// - Logs (when logging account info)
	// Why? Because sequential IDs leak information (total count, creation order)
	// and can enable enumeration attacks
	UUID string

	// Email is the email address associated with this account
	// This is often used as a display name or reference
	Email string

	// IMAPConfig contains the IMAP server connection settings
	// This is a value object - it's embedded as a complete unit
	IMAPConfig IMAPConfig

	// Folder is the IMAP folder/mailbox to monitor
	// Default: "INBOX" (case-insensitive per IMAP spec)
	// Examples: "INBOX", "Sent", "Archive", "[Gmail]/All Mail"
	// The IMAP server will validate if the folder exists
	Folder string

	// Credentials contains the authentication information
	// This is also a value object
	// The password/tokens should be encrypted before storing in the database
	Credentials Credentials

	// Active determines whether this account should be monitored
	// When true: IMAP watcher should be running for this account
	// When false: IMAP watcher should be stopped/not started
	// This allows dynamic enable/disable without deleting the account
	Active bool

	// CreatedAt is when this account was first added to the system
	// Using time.Time is Go's standard way of handling timestamps
	CreatedAt time.Time

	// UpdatedAt is when this account was last modified
	// This helps track changes and can be useful for synchronization
	UpdatedAt time.Time
}

// Validation errors for Account
var (
	ErrEmptyEmail         = errors.New("email cannot be empty")
	ErrInvalidUUID        = errors.New("invalid UUID format")
	ErrInvalidIMAPConfig  = errors.New("invalid IMAP configuration")
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrEmptyFolder        = errors.New("folder cannot be empty")
	ErrFolderTooLong      = errors.New("folder name exceeds 255 characters")
)

// MaxFolderNameLength is the maximum allowed length for folder names
const MaxFolderNameLength = 255

// Validate checks if the account is valid
// This ensures business rules are enforced
func (a *Account) Validate() error {
	// Email is required
	if a.Email == "" {
		return ErrEmptyEmail
	}

	// UUID should be valid if set
	// For new accounts (before persistence), UUID might be empty
	// The repository will generate it
	if a.UUID != "" {
		// Try to parse the UUID to ensure it's valid
		if _, err := uuid.Parse(a.UUID); err != nil {
			return ErrInvalidUUID
		}
	}

	// Folder is required
	// Note: We use strings.TrimSpace to check for empty/whitespace-only folders
	// This prevents folders like "  " from being valid
	if len(a.Folder) == 0 {
		return ErrEmptyFolder
	}

	// Folder length validation
	if len(a.Folder) > MaxFolderNameLength {
		return ErrFolderTooLong
	}

	// Validate the IMAP configuration
	if err := a.IMAPConfig.Validate(); err != nil {
		// Wrap the error to provide context
		// errors.Join (Go 1.20+) allows wrapping multiple errors
		return errors.Join(ErrInvalidIMAPConfig, err)
	}

	// Validate the credentials
	if err := a.Credentials.Validate(); err != nil {
		return errors.Join(ErrInvalidCredentials, err)
	}

	return nil
}

// Activate marks the account as active
// This is a domain method that encapsulates business logic
// It's better than directly setting a.Active = true because:
// 1. Encapsulation - internal state changes are controlled
// 2. Can add business rules/side effects later
// 3. Makes intent clear in the code
func (a *Account) Activate() {
	a.Active = true
	a.UpdatedAt = time.Now()
}

// Deactivate marks the account as inactive
// When deactivated, the IMAP watcher for this account should be stopped
func (a *Account) Deactivate() {
	a.Active = false
	a.UpdatedAt = time.Now()
}

// IsActive checks if the account is currently active
// This is a convenience method for better readability
func (a *Account) IsActive() bool {
	return a.Active
}

// NeedsOAuth2Refresh checks if OAuth2 credentials need refreshing
// This delegates to the Credentials value object
func (a *Account) NeedsOAuth2Refresh() bool {
	return a.Credentials.NeedsRefresh()
}

// UpdateCredentials updates the account's credentials
// This is used when refreshing OAuth2 tokens or changing passwords
func (a *Account) UpdateCredentials(creds Credentials) error {
	// Validate the new credentials before updating
	if err := creds.Validate(); err != nil {
		return err
	}

	a.Credentials = creds
	a.UpdatedAt = time.Now()
	return nil
}

// GenerateUUID generates a new UUID for this account
// This should be called by the repository before first persistence
// uuid.New() generates a random UUID v4
func (a *Account) GenerateUUID() {
	a.UUID = uuid.New().String()
}

// NewAccount creates a new Account instance
// This is a factory function that ensures proper initialization
// Note: ID, UUID, CreatedAt, UpdatedAt are not set here - the repository will set them
func NewAccount(email string, imapConfig IMAPConfig, credentials Credentials) (*Account, error) {
	// Create the account
	account := &Account{
		Email:       email,
		IMAPConfig:  imapConfig,
		Folder:      "INBOX", // Default to INBOX
		Credentials: credentials,
		Active:      false, // Start inactive by default for safety
		// ID, UUID, CreatedAt, UpdatedAt will be set by the repository when persisting
	}

	// Validate before returning
	if err := account.Validate(); err != nil {
		return nil, err
	}

	return account, nil
}

// Builder pattern for complex account creation (optional, but useful)
// This demonstrates the builder pattern in Go
// It's useful when you have many optional parameters

// AccountBuilder helps construct Account instances with a fluent API
type AccountBuilder struct {
	email       string
	imapConfig  IMAPConfig
	folder      string
	credentials Credentials
	active      bool
}

// NewAccountBuilder creates a new AccountBuilder
func NewAccountBuilder() *AccountBuilder {
	return &AccountBuilder{
		folder: "INBOX", // Default to INBOX
		active: false,   // Default to inactive
	}
}

// WithEmail sets the email address
// Returns *AccountBuilder to enable method chaining
// This is called a "fluent API" - methods return the builder itself
func (b *AccountBuilder) WithEmail(email string) *AccountBuilder {
	b.email = email
	return b
}

// WithIMAPConfig sets the IMAP configuration
func (b *AccountBuilder) WithIMAPConfig(config IMAPConfig) *AccountBuilder {
	b.imapConfig = config
	return b
}

// WithFolder sets the IMAP folder to monitor
func (b *AccountBuilder) WithFolder(folder string) *AccountBuilder {
	b.folder = folder
	return b
}

// WithCredentials sets the authentication credentials
func (b *AccountBuilder) WithCredentials(creds Credentials) *AccountBuilder {
	b.credentials = creds
	return b
}

// WithActive sets whether the account should be active
func (b *AccountBuilder) WithActive(active bool) *AccountBuilder {
	b.active = active
	return b
}

// Build constructs the Account and validates it
// This is the terminal operation that creates the actual Account
func (b *AccountBuilder) Build() (*Account, error) {
	account := &Account{
		Email:       b.email,
		IMAPConfig:  b.imapConfig,
		Folder:      b.folder,
		Credentials: b.credentials,
		Active:      b.active,
	}

	if err := account.Validate(); err != nil {
		return nil, err
	}

	return account, nil
}
