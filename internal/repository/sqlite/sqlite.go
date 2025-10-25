package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/nuclear-ant/go-idler/internal/domain/account"

	// Import the modernc.org/sqlite driver
	// This is a pure Go SQLite driver that doesn't require CGO
	_ "modernc.org/sqlite"
)

// Repository implements the account.Repository interface using SQLite
// It provides persistent storage for email account configurations
type Repository struct {
	// db is the underlying database connection
	db *sql.DB

	// encryptionKey is used to encrypt/decrypt credentials
	// This should be loaded from a secure source (env var, secrets manager, etc.)
	encryptionKey []byte
}

// NewRepository creates a new SQLite repository instance
//
// Parameters:
//   - dbPath: Path to the SQLite database file (e.g., "./data/accounts.db")
//   - encryptionKey: 32-byte key for AES-256 encryption of credentials
//
// The constructor will:
//   1. Open a connection to the SQLite database
//   2. Configure connection settings (busy timeout, WAL mode, etc.)
//   3. Store the encryption key for credential protection
//
// Example:
//   repo, err := NewRepository("./data/accounts.db", encryptionKey)
func NewRepository(dbPath string, encryptionKey []byte) (*Repository, error) {
	// Validate encryption key length (must be 32 bytes for AES-256)
	if len(encryptionKey) != 32 {
		return nil, fmt.Errorf("encryption key must be 32 bytes, got %d", len(encryptionKey))
	}

	// Open database connection
	// The SQLite driver uses a connection string with optional parameters
	// We add pragmas for better performance and reliability:
	// - _busy_timeout: Wait up to 5 seconds if database is locked
	// - _journal_mode: Use WAL (Write-Ahead Logging) for better concurrency
	// - _foreign_keys: Enable foreign key constraints
	connectionString := fmt.Sprintf("%s?_busy_timeout=5000&_journal_mode=WAL&_foreign_keys=on", dbPath)

	db, err := sql.Open("sqlite", connectionString)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	// Ping the database to verify connection
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	// Set connection pool settings
	// SQLite has limited concurrency, so we keep these conservative
	db.SetMaxOpenConns(1) // SQLite can only have one writer at a time
	db.SetMaxIdleConns(1)

	return &Repository{
		db:            db,
		encryptionKey: encryptionKey,
	}, nil
}

// Close closes the database connection
// This should be called when the application shuts down
func (r *Repository) Close() error {
	return r.db.Close()
}

// Migrate runs database migrations
//
// This should be called after NewRepository to ensure the schema is up to date
// Migrations are idempotent - safe to run multiple times
//
// Parameters:
//   - migrationsPath: Path to directory containing .sql migration files
//
// Returns error if migrations fail
func (r *Repository) Migrate(migrationsPath string) error {
	return RunMigrations(r.db, migrationsPath)
}

// Create inserts a new account into the database
// It generates a UUID, encrypts credentials, and sets timestamps
func (r *Repository) Create(ctx context.Context, acc *account.Account) (*account.Account, error) {
	// Generate UUID if not already set
	if acc.UUID == "" {
		acc.GenerateUUID()
	}

	// Encrypt credentials
	encryptedCreds, err := r.encryptCredentials(&acc.Credentials)
	if err != nil {
		return nil, fmt.Errorf("failed to encrypt credentials: %w", err)
	}

	// Insert into database
	query := `
		INSERT INTO accounts (uuid, email, imap_host, imap_port, imap_use_tls, imap_username, folder, auth_type, credentials, active)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`

	result, err := r.db.ExecContext(
		ctx,
		query,
		acc.UUID,
		acc.Email,
		acc.IMAPConfig.Host,
		acc.IMAPConfig.Port,
		acc.IMAPConfig.UseTLS,
		acc.IMAPConfig.Username,
		acc.Folder,
		string(acc.Credentials.Type),
		encryptedCreds,
		acc.Active,
	)
	if err != nil {
		// Check for unique constraint violation (duplicate email)
		if err.Error() == "UNIQUE constraint failed: accounts.email" {
			return nil, account.ErrAccountAlreadyExists
		}
		return nil, fmt.Errorf("failed to insert account: %w", err)
	}

	// Get the generated ID
	id, err := result.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("failed to get last insert ID: %w", err)
	}

	// Retrieve the complete account (with timestamps)
	return r.GetByID(ctx, id)
}

// GetByID retrieves an account by its internal ID
func (r *Repository) GetByID(ctx context.Context, id int64) (*account.Account, error) {
	query := `
		SELECT id, uuid, email, imap_host, imap_port, imap_use_tls, imap_username, folder, auth_type, credentials, active, created_at, updated_at
		FROM accounts
		WHERE id = ?
	`

	row := r.db.QueryRowContext(ctx, query, id)
	return r.scanAccount(row)
}

// GetByUUID retrieves an account by its public UUID
func (r *Repository) GetByUUID(ctx context.Context, uuid string) (*account.Account, error) {
	query := `
		SELECT id, uuid, email, imap_host, imap_port, imap_use_tls, imap_username, folder, auth_type, credentials, active, created_at, updated_at
		FROM accounts
		WHERE uuid = ?
	`

	row := r.db.QueryRowContext(ctx, query, uuid)
	return r.scanAccount(row)
}

// GetByEmail retrieves an account by its email address
func (r *Repository) GetByEmail(ctx context.Context, email string) (*account.Account, error) {
	query := `
		SELECT id, uuid, email, imap_host, imap_port, imap_use_tls, imap_username, folder, auth_type, credentials, active, created_at, updated_at
		FROM accounts
		WHERE email = ?
	`

	row := r.db.QueryRowContext(ctx, query, email)
	return r.scanAccount(row)
}

// GetAll retrieves all accounts from the database
func (r *Repository) GetAll(ctx context.Context) ([]*account.Account, error) {
	query := `
		SELECT id, uuid, email, imap_host, imap_port, imap_use_tls, imap_username, folder, auth_type, credentials, active, created_at, updated_at
		FROM accounts
		ORDER BY created_at DESC
	`

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to query accounts: %w", err)
	}
	defer rows.Close()

	return r.scanAccounts(rows)
}

// GetActive retrieves all active accounts
func (r *Repository) GetActive(ctx context.Context) ([]*account.Account, error) {
	query := `
		SELECT id, uuid, email, imap_host, imap_port, imap_use_tls, imap_username, folder, auth_type, credentials, active, created_at, updated_at
		FROM accounts
		WHERE active = 1
		ORDER BY created_at DESC
	`

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to query active accounts: %w", err)
	}
	defer rows.Close()

	return r.scanAccounts(rows)
}

// GetInactive retrieves all inactive accounts
func (r *Repository) GetInactive(ctx context.Context) ([]*account.Account, error) {
	query := `
		SELECT id, uuid, email, imap_host, imap_port, imap_use_tls, imap_username, folder, auth_type, credentials, active, created_at, updated_at
		FROM accounts
		WHERE active = 0
		ORDER BY created_at DESC
	`

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to query inactive accounts: %w", err)
	}
	defer rows.Close()

	return r.scanAccounts(rows)
}

// Update updates an existing account
// The UpdatedAt timestamp is automatically updated by the database trigger
func (r *Repository) Update(ctx context.Context, acc *account.Account) (*account.Account, error) {
	// Encrypt credentials
	encryptedCreds, err := r.encryptCredentials(&acc.Credentials)
	if err != nil {
		return nil, fmt.Errorf("failed to encrypt credentials: %w", err)
	}

	query := `
		UPDATE accounts
		SET email = ?, imap_host = ?, imap_port = ?, imap_use_tls = ?, imap_username = ?, folder = ?, auth_type = ?, credentials = ?, active = ?
		WHERE id = ?
	`

	result, err := r.db.ExecContext(
		ctx,
		query,
		acc.Email,
		acc.IMAPConfig.Host,
		acc.IMAPConfig.Port,
		acc.IMAPConfig.UseTLS,
		acc.IMAPConfig.Username,
		acc.Folder,
		string(acc.Credentials.Type),
		encryptedCreds,
		acc.Active,
		acc.ID,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to update account: %w", err)
	}

	// Check if account exists
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("failed to get rows affected: %w", err)
	}
	if rowsAffected == 0 {
		return nil, account.ErrAccountNotFound
	}

	// Retrieve the updated account
	return r.GetByID(ctx, acc.ID)
}

// Delete removes an account from the database
func (r *Repository) Delete(ctx context.Context, id int64) error {
	query := `DELETE FROM accounts WHERE id = ?`

	result, err := r.db.ExecContext(ctx, query, id)
	if err != nil {
		return fmt.Errorf("failed to delete account: %w", err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to get rows affected: %w", err)
	}
	if rowsAffected == 0 {
		return account.ErrAccountNotFound
	}

	return nil
}

// DeleteByUUID removes an account by its UUID
func (r *Repository) DeleteByUUID(ctx context.Context, uuid string) error {
	query := `DELETE FROM accounts WHERE uuid = ?`

	result, err := r.db.ExecContext(ctx, query, uuid)
	if err != nil {
		return fmt.Errorf("failed to delete account: %w", err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to get rows affected: %w", err)
	}
	if rowsAffected == 0 {
		return account.ErrAccountNotFound
	}

	return nil
}

// UpdateCredentials updates only the credentials for an account
// This is more efficient than Update() when only credentials need to change
func (r *Repository) UpdateCredentials(ctx context.Context, id int64, creds account.Credentials) error {
	// Encrypt credentials
	encryptedCreds, err := r.encryptCredentials(&creds)
	if err != nil {
		return fmt.Errorf("failed to encrypt credentials: %w", err)
	}

	query := `
		UPDATE accounts
		SET auth_type = ?, credentials = ?
		WHERE id = ?
	`

	result, err := r.db.ExecContext(ctx, query, string(creds.Type), encryptedCreds, id)
	if err != nil {
		return fmt.Errorf("failed to update credentials: %w", err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to get rows affected: %w", err)
	}
	if rowsAffected == 0 {
		return account.ErrAccountNotFound
	}

	return nil
}

// scanAccount scans a single row into an Account struct
// This helper function is used by all Get* methods that return a single account
func (r *Repository) scanAccount(row interface {
	Scan(dest ...interface{}) error
}) (*account.Account, error) {
	var (
		id              int64
		uuid            string
		email           string
		imapHost        string
		imapPort        int
		imapUseTLS      bool
		imapUsername    string
		folder          string
		authType        string
		encryptedCreds  string
		active          bool
		createdAt       string
		updatedAt       string
	)

	// Scan the row into variables
	err := row.Scan(
		&id,
		&uuid,
		&email,
		&imapHost,
		&imapPort,
		&imapUseTLS,
		&imapUsername,
		&folder,
		&authType,
		&encryptedCreds,
		&active,
		&createdAt,
		&updatedAt,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, account.ErrAccountNotFound
		}
		return nil, fmt.Errorf("failed to scan account: %w", err)
	}

	// Decrypt credentials
	creds, err := r.decryptCredentials(encryptedCreds, account.AuthType(authType))
	if err != nil {
		return nil, fmt.Errorf("failed to decrypt credentials: %w", err)
	}

	// Parse timestamps
	createdAtTime, err := parseRFC3339(createdAt)
	if err != nil {
		return nil, fmt.Errorf("failed to parse created_at: %w", err)
	}

	updatedAtTime, err := parseRFC3339(updatedAt)
	if err != nil {
		return nil, fmt.Errorf("failed to parse updated_at: %w", err)
	}

	// Build account struct
	acc := &account.Account{
		ID:    id,
		UUID:  uuid,
		Email: email,
		IMAPConfig: account.IMAPConfig{
			Host:     imapHost,
			Port:     imapPort,
			UseTLS:   imapUseTLS,
			Username: imapUsername,
		},
		Folder:      folder,
		Credentials: *creds,
		Active:      active,
		CreatedAt:   createdAtTime,
		UpdatedAt:   updatedAtTime,
	}

	return acc, nil
}

// scanAccounts scans multiple rows into a slice of Account structs
// This helper function is used by GetAll, GetActive, and GetInactive
func (r *Repository) scanAccounts(rows *sql.Rows) ([]*account.Account, error) {
	accounts := []*account.Account{}

	for rows.Next() {
		var (
			id              int64
			uuid            string
			email           string
			imapHost        string
			imapPort        int
			imapUseTLS      bool
			imapUsername    string
			folder          string
			authType        string
			encryptedCreds  string
			active          bool
			createdAt       string
			updatedAt       string
		)

		err := rows.Scan(
			&id,
			&uuid,
			&email,
			&imapHost,
			&imapPort,
			&imapUseTLS,
			&imapUsername,
			&folder,
			&authType,
			&encryptedCreds,
			&active,
			&createdAt,
			&updatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan account: %w", err)
		}

		// Decrypt credentials
		creds, err := r.decryptCredentials(encryptedCreds, account.AuthType(authType))
		if err != nil {
			return nil, fmt.Errorf("failed to decrypt credentials: %w", err)
		}

		// Parse timestamps
		createdAtTime, err := parseRFC3339(createdAt)
		if err != nil {
			return nil, fmt.Errorf("failed to parse created_at: %w", err)
		}

		updatedAtTime, err := parseRFC3339(updatedAt)
		if err != nil {
			return nil, fmt.Errorf("failed to parse updated_at: %w", err)
		}

		acc := &account.Account{
			ID:    id,
			UUID:  uuid,
			Email: email,
			IMAPConfig: account.IMAPConfig{
				Host:     imapHost,
				Port:     imapPort,
				UseTLS:   imapUseTLS,
				Username: imapUsername,
			},
			Folder:      folder,
			Credentials: *creds,
			Active:      active,
			CreatedAt:   createdAtTime,
			UpdatedAt:   updatedAtTime,
		}

		accounts = append(accounts, acc)
	}

	// Check for errors during iteration
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating rows: %w", err)
	}

	return accounts, nil
}

// Verify that Repository implements account.Repository interface
// This is a compile-time check that will fail if the interface is not satisfied
var _ account.Repository = (*Repository)(nil)
