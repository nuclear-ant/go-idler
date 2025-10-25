package account

import (
	"context"
)

// Repository defines the interface for account persistence operations
// This is a key part of the Dependency Inversion Principle (SOLID):
// - The domain defines the interface (what it needs)
// - The infrastructure implements the interface (how it's done)
// - High-level code depends on abstractions, not concrete implementations
//
// Why use interfaces?
// 1. Testability: Can easily mock the repository for unit tests
// 2. Flexibility: Can swap database implementations (Postgres, MySQL, etc.)
// 3. Clean architecture: Domain doesn't depend on database details
type Repository interface {
	// Create persists a new account to the database
	// The repository is responsible for:
	// - Generating the UUID if not set
	// - Setting ID (auto-increment)
	// - Setting CreatedAt and UpdatedAt timestamps
	//
	// context.Context is Go's standard way to handle:
	// - Cancellation (user cancels request)
	// - Timeouts (operation takes too long)
	// - Request-scoped values (tracing, auth, etc.)
	//
	// Returns the created account with ID and timestamps populated
	Create(ctx context.Context, account *Account) (*Account, error)

	// GetByID retrieves an account by its internal database ID
	// Returns ErrAccountNotFound if the account doesn't exist
	GetByID(ctx context.Context, id int64) (*Account, error)

	// GetByUUID retrieves an account by its public UUID
	// This is what should be used in APIs and external interfaces
	// Returns ErrAccountNotFound if the account doesn't exist
	GetByUUID(ctx context.Context, uuid string) (*Account, error)

	// GetByEmail retrieves an account by email address
	// Useful for checking if an email is already registered
	// Returns ErrAccountNotFound if the account doesn't exist
	GetByEmail(ctx context.Context, email string) (*Account, error)

	// GetAll retrieves all accounts in the system
	// Returns an empty slice if no accounts exist (not an error)
	GetAll(ctx context.Context) ([]*Account, error)

	// GetActive retrieves all active accounts
	// These are the accounts that should have IMAP watchers running
	// This is the most frequently called method in the system
	GetActive(ctx context.Context) ([]*Account, error)

	// GetInactive retrieves all inactive accounts
	// Useful for admin interfaces or cleanup tasks
	GetInactive(ctx context.Context) ([]*Account, error)

	// Update modifies an existing account
	// The repository will update the UpdatedAt timestamp
	// Returns the updated account
	// Returns ErrAccountNotFound if the account doesn't exist
	Update(ctx context.Context, account *Account) (*Account, error)

	// Delete removes an account from the database
	// This is a hard delete (permanent removal)
	// Returns ErrAccountNotFound if the account doesn't exist
	//
	// Note: In production, you might want soft deletes instead:
	// - Add a DeletedAt field to Account
	// - Don't actually remove the row, just set DeletedAt
	// - Filter out soft-deleted accounts in queries
	Delete(ctx context.Context, id int64) error

	// DeleteByUUID removes an account by its UUID
	// Convenience method for API endpoints
	DeleteByUUID(ctx context.Context, uuid string) error

	// UpdateCredentials updates only the credentials for an account
	// This is useful for OAuth2 token refresh without updating the entire account
	// More efficient than Update() when only credentials change
	UpdateCredentials(ctx context.Context, id int64, creds Credentials) error

	// WatchActiveAccounts provides a way to watch for changes in active accounts
	// This is optional but useful for dynamic IMAP watcher management
	// The channel receives events when:
	// - An account becomes active
	// - An account becomes inactive
	// - An account is deleted
	//
	// Implementation could use:
	// - PostgreSQL LISTEN/NOTIFY
	// - Periodic polling
	// - Database triggers
	//
	// Close the context to stop watching
	// WatchActiveAccounts(ctx context.Context) (<-chan AccountEvent, error)
	//
	// Note: Commented out for now - we'll implement polling first
	// This is a more advanced feature we can add later
}

// Common repository errors
// These are sentinel errors that can be checked with errors.Is()
// Example: if errors.Is(err, account.ErrAccountNotFound) { ... }
var (
	// ErrAccountNotFound is returned when an account doesn't exist
	ErrAccountNotFound = &AccountError{
		Code:    "ACCOUNT_NOT_FOUND",
		Message: "account not found",
	}

	// ErrAccountAlreadyExists is returned when trying to create a duplicate account
	// This could be based on email uniqueness constraint
	ErrAccountAlreadyExists = &AccountError{
		Code:    "ACCOUNT_ALREADY_EXISTS",
		Message: "account with this email already exists",
	}

	// ErrInvalidAccountID is returned when the account ID is invalid (e.g., <= 0)
	ErrInvalidAccountID = &AccountError{
		Code:    "INVALID_ACCOUNT_ID",
		Message: "invalid account ID",
	}
)

// AccountError is a custom error type for account-related errors
// This allows for structured error handling with error codes
// Custom error types are useful for:
// - Categorizing errors
// - Adding context
// - Serializing errors to JSON for APIs
type AccountError struct {
	Code    string // Machine-readable error code
	Message string // Human-readable error message
}

// Error implements the error interface
// This is required for AccountError to be used as an error
func (e *AccountError) Error() string {
	return e.Message
}

// Is allows error comparison with errors.Is()
// This implements the Go 1.13+ error matching interface
func (e *AccountError) Is(target error) bool {
	// Check if target is also an AccountError
	t, ok := target.(*AccountError)
	if !ok {
		return false
	}

	// Compare by error code
	return e.Code == t.Code
}
