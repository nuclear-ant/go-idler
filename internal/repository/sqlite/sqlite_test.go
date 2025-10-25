package sqlite

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nuclear-ant/go-idler/internal/domain/account"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testEncryptionKey is a 32-byte key for testing AES-256 encryption
var testEncryptionKey = []byte("12345678901234567890123456789012")

// setupTestDB creates a temporary SQLite database for testing
// It returns the repository instance and a cleanup function
func setupTestDB(t *testing.T) (*Repository, func()) {
	// Create temporary directory for test database
	tempDir := t.TempDir()
	dbPath := filepath.Join(tempDir, "test.db")

	// Create repository
	repo, err := NewRepository(dbPath, testEncryptionKey)
	require.NoError(t, err, "Failed to create repository")

	// Run migrations
	migrationsPath := "../../../migrations"
	err = RunMigrations(repo.db, migrationsPath)
	require.NoError(t, err, "Failed to run migrations")

	// Return cleanup function
	cleanup := func() {
		repo.Close()
		os.RemoveAll(tempDir)
	}

	return repo, cleanup
}

// TestNewRepository_Success tests successful repository creation
func TestNewRepository_Success(t *testing.T) {
	tempDir := t.TempDir()
	dbPath := filepath.Join(tempDir, "test.db")

	repo, err := NewRepository(dbPath, testEncryptionKey)
	require.NoError(t, err)
	require.NotNil(t, repo)

	defer repo.Close()

	// Verify database connection is alive
	err = repo.db.Ping()
	assert.NoError(t, err)
}

// TestNewRepository_InvalidEncryptionKey tests repository creation with invalid key
func TestNewRepository_InvalidEncryptionKey(t *testing.T) {
	tempDir := t.TempDir()
	dbPath := filepath.Join(tempDir, "test.db")

	tests := []struct {
		name string
		key  []byte
	}{
		{"empty key", []byte{}},
		{"short key", []byte("short")},
		{"16 byte key", []byte("1234567890123456")}, // AES-128, not AES-256
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo, err := NewRepository(dbPath, tt.key)
			assert.Error(t, err)
			assert.Nil(t, repo)
		})
	}
}

// TestCreate_PasswordAuth tests creating an account with password authentication
func TestCreate_PasswordAuth(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()

	ctx := context.Background()

	// Create test account
	acc := &account.Account{
		Email: "test@example.com",
		IMAPConfig: account.IMAPConfig{
			Host:     "imap.example.com",
			Port:     993,
			UseTLS:   true,
			Username: "test@example.com",
		},
		Folder: "INBOX",
		Credentials: account.Credentials{
			Type:     account.AuthTypePassword,
			Password: "secret123",
		},
		Active: true,
	}

	// Create account
	created, err := repo.Create(ctx, acc)
	require.NoError(t, err)
	require.NotNil(t, created)

	// Verify fields
	assert.NotZero(t, created.ID)
	assert.NotEmpty(t, created.UUID)
	assert.Equal(t, "test@example.com", created.Email)
	assert.Equal(t, "imap.example.com", created.IMAPConfig.Host)
	assert.Equal(t, 993, created.IMAPConfig.Port)
	assert.True(t, created.IMAPConfig.UseTLS)
	assert.Equal(t, "test@example.com", created.IMAPConfig.Username)
	assert.Equal(t, account.AuthTypePassword, created.Credentials.Type)
	assert.Equal(t, "secret123", created.Credentials.Password)
	assert.True(t, created.Active)
	assert.False(t, created.CreatedAt.IsZero())
	assert.False(t, created.UpdatedAt.IsZero())
}

// TestCreate_OAuth2Auth tests creating an account with OAuth2 authentication
func TestCreate_OAuth2Auth(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()

	ctx := context.Background()

	expiry := time.Now().Add(1 * time.Hour)

	acc := &account.Account{
		Email: "oauth@gmail.com",
		IMAPConfig: account.IMAPConfig{
			Host:     "imap.gmail.com",
			Port:     993,
			UseTLS:   true,
			Username: "oauth@gmail.com",
		},
		Folder: "INBOX",
		Credentials: account.Credentials{
			Type:               account.AuthTypeOAuth2,
			OAuth2AccessToken:  "access-token-123",
			OAuth2RefreshToken: "refresh-token-456",
			OAuth2Expiry:       expiry,
			OAuth2TokenType:    "Bearer",
		},
		Active: true,
	}

	created, err := repo.Create(ctx, acc)
	require.NoError(t, err)
	require.NotNil(t, created)

	// Verify OAuth2 fields
	assert.Equal(t, account.AuthTypeOAuth2, created.Credentials.Type)
	assert.Equal(t, "access-token-123", created.Credentials.OAuth2AccessToken)
	assert.Equal(t, "refresh-token-456", created.Credentials.OAuth2RefreshToken)
	assert.Equal(t, "Bearer", created.Credentials.OAuth2TokenType)
	// Allow 1-second tolerance for timestamp comparison
	assert.WithinDuration(t, expiry, created.Credentials.OAuth2Expiry, 1*time.Second)
}

// TestCreate_DuplicateEmail tests that duplicate emails are rejected
func TestCreate_DuplicateEmail(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()

	ctx := context.Background()

	acc := &account.Account{
		Email: "duplicate@example.com",
		IMAPConfig: account.IMAPConfig{
			Host:     "imap.example.com",
			Port:     993,
			UseTLS:   true,
			Username: "duplicate@example.com",
		},
		Folder: "INBOX",
		Credentials: account.Credentials{
			Type:     account.AuthTypePassword,
			Password: "secret",
		},
		Active: true,
	}

	// Create first account
	_, err := repo.Create(ctx, acc)
	require.NoError(t, err)

	// Try to create duplicate
	_, err = repo.Create(ctx, acc)
	assert.Error(t, err)
}

// TestGetByID tests retrieving an account by internal ID
func TestGetByID(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()

	ctx := context.Background()

	// Create account
	acc := &account.Account{
		Email: "getbyid@example.com",
		IMAPConfig: account.IMAPConfig{
			Host:     "imap.example.com",
			Port:     993,
			UseTLS:   true,
			Username: "getbyid@example.com",
		},
		Folder: "INBOX",
		Credentials: account.Credentials{
			Type:     account.AuthTypePassword,
			Password: "secret",
		},
		Active: true,
	}

	created, err := repo.Create(ctx, acc)
	require.NoError(t, err)

	// Retrieve by ID
	retrieved, err := repo.GetByID(ctx, created.ID)
	require.NoError(t, err)
	require.NotNil(t, retrieved)

	assert.Equal(t, created.ID, retrieved.ID)
	assert.Equal(t, created.UUID, retrieved.UUID)
	assert.Equal(t, created.Email, retrieved.Email)
	assert.Equal(t, created.Credentials.Password, retrieved.Credentials.Password)
}

// TestGetByID_NotFound tests retrieving non-existent account
func TestGetByID_NotFound(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()

	ctx := context.Background()

	retrieved, err := repo.GetByID(ctx, 99999)
	assert.Error(t, err)
	assert.Nil(t, retrieved)
}

// TestGetByUUID tests retrieving an account by public UUID
func TestGetByUUID(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()

	ctx := context.Background()

	acc := &account.Account{
		Email: "getbyuuid@example.com",
		IMAPConfig: account.IMAPConfig{
			Host:     "imap.example.com",
			Port:     993,
			UseTLS:   true,
			Username: "getbyuuid@example.com",
		},
		Folder: "INBOX",
		Credentials: account.Credentials{
			Type:     account.AuthTypePassword,
			Password: "secret",
		},
		Active: true,
	}

	created, err := repo.Create(ctx, acc)
	require.NoError(t, err)

	// Retrieve by UUID
	retrieved, err := repo.GetByUUID(ctx, created.UUID)
	require.NoError(t, err)
	require.NotNil(t, retrieved)

	assert.Equal(t, created.ID, retrieved.ID)
	assert.Equal(t, created.UUID, retrieved.UUID)
	assert.Equal(t, created.Email, retrieved.Email)
}

// TestGetByUUID_NotFound tests retrieving with invalid UUID
func TestGetByUUID_NotFound(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()

	ctx := context.Background()

	retrieved, err := repo.GetByUUID(ctx, "invalid-uuid")
	assert.Error(t, err)
	assert.Nil(t, retrieved)
}

// TestGetByEmail tests retrieving an account by email address
func TestGetByEmail(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()

	ctx := context.Background()

	acc := &account.Account{
		Email: "getbyemail@example.com",
		IMAPConfig: account.IMAPConfig{
			Host:     "imap.example.com",
			Port:     993,
			UseTLS:   true,
			Username: "getbyemail@example.com",
		},
		Folder: "INBOX",
		Credentials: account.Credentials{
			Type:     account.AuthTypePassword,
			Password: "secret",
		},
		Active: true,
	}

	created, err := repo.Create(ctx, acc)
	require.NoError(t, err)

	// Retrieve by email
	retrieved, err := repo.GetByEmail(ctx, "getbyemail@example.com")
	require.NoError(t, err)
	require.NotNil(t, retrieved)

	assert.Equal(t, created.ID, retrieved.ID)
	assert.Equal(t, created.UUID, retrieved.UUID)
	assert.Equal(t, "getbyemail@example.com", retrieved.Email)
}

// TestGetByEmail_NotFound tests retrieving with non-existent email
func TestGetByEmail_NotFound(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()

	ctx := context.Background()

	retrieved, err := repo.GetByEmail(ctx, "nonexistent@example.com")
	assert.Error(t, err)
	assert.Nil(t, retrieved)
}

// TestGetAll tests retrieving all accounts
func TestGetAll(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()

	ctx := context.Background()

	// Create multiple accounts
	accounts := []string{"user1@example.com", "user2@example.com", "user3@example.com"}
	for _, email := range accounts {
		acc := &account.Account{
			Email: email,
			IMAPConfig: account.IMAPConfig{
				Host:     "imap.example.com",
				Port:     993,
				UseTLS:   true,
				Username: email,
			},
			Folder: "INBOX",
			Credentials: account.Credentials{
				Type:     account.AuthTypePassword,
				Password: "secret",
			},
			Active: true,
		}
		_, err := repo.Create(ctx, acc)
		require.NoError(t, err)
	}

	// Retrieve all
	all, err := repo.GetAll(ctx)
	require.NoError(t, err)
	assert.Len(t, all, 3)

	// Verify emails
	emails := make([]string, len(all))
	for i, acc := range all {
		emails[i] = acc.Email
	}
	assert.ElementsMatch(t, accounts, emails)
}

// TestGetAll_Empty tests GetAll on empty database
func TestGetAll_Empty(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()

	ctx := context.Background()

	all, err := repo.GetAll(ctx)
	require.NoError(t, err)
	assert.Empty(t, all)
}

// TestGetActive tests retrieving only active accounts
func TestGetActive(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()

	ctx := context.Background()

	// Create mix of active and inactive accounts
	accounts := []struct {
		email  string
		active bool
	}{
		{"active1@example.com", true},
		{"inactive1@example.com", false},
		{"active2@example.com", true},
		{"inactive2@example.com", false},
	}

	for _, a := range accounts {
		acc := &account.Account{
			Email: a.email,
			IMAPConfig: account.IMAPConfig{
				Host:     "imap.example.com",
				Port:     993,
				UseTLS:   true,
				Username: a.email,
			},
			Folder: "INBOX",
			Credentials: account.Credentials{
				Type:     account.AuthTypePassword,
				Password: "secret",
			},
			Active: a.active,
		}
		_, err := repo.Create(ctx, acc)
		require.NoError(t, err)
	}

	// Get only active accounts
	active, err := repo.GetActive(ctx)
	require.NoError(t, err)
	assert.Len(t, active, 2)

	// Verify all are active
	for _, acc := range active {
		assert.True(t, acc.Active)
	}
}

// TestUpdate tests updating an existing account
func TestUpdate(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()

	ctx := context.Background()

	// Create account
	acc := &account.Account{
		Email: "update@example.com",
		IMAPConfig: account.IMAPConfig{
			Host:     "imap.example.com",
			Port:     993,
			UseTLS:   true,
			Username: "update@example.com",
		},
		Folder: "INBOX",
		Credentials: account.Credentials{
			Type:     account.AuthTypePassword,
			Password: "old-password",
		},
		Active: true,
	}

	created, err := repo.Create(ctx, acc)
	require.NoError(t, err)

	// Wait a moment to ensure UpdatedAt changes (SQLite timestamps have 1-second precision)
	time.Sleep(1100 * time.Millisecond)

	// Update account
	created.Credentials.Password = "new-password"
	created.Active = false
	created.IMAPConfig.Port = 143

	updated, err := repo.Update(ctx, created)
	require.NoError(t, err)
	require.NotNil(t, updated)

	// Verify updates
	assert.Equal(t, "new-password", updated.Credentials.Password)
	assert.False(t, updated.Active)
	assert.Equal(t, 143, updated.IMAPConfig.Port)
	assert.True(t, updated.UpdatedAt.After(created.UpdatedAt))
}

// TestUpdate_NotFound tests updating non-existent account
func TestUpdate_NotFound(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()

	ctx := context.Background()

	acc := &account.Account{
		ID:    99999,
		Email: "nonexistent@example.com",
		IMAPConfig: account.IMAPConfig{
			Host:     "imap.example.com",
			Port:     993,
			UseTLS:   true,
			Username: "nonexistent@example.com",
		},
		Folder: "INBOX",
		Credentials: account.Credentials{
			Type:     account.AuthTypePassword,
			Password: "secret",
		},
		Active: true,
	}

	updated, err := repo.Update(ctx, acc)
	assert.Error(t, err)
	assert.Nil(t, updated)
}

// TestDelete tests deleting an account
func TestDelete(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()

	ctx := context.Background()

	// Create account
	acc := &account.Account{
		Email: "delete@example.com",
		IMAPConfig: account.IMAPConfig{
			Host:     "imap.example.com",
			Port:     993,
			UseTLS:   true,
			Username: "delete@example.com",
		},
		Folder: "INBOX",
		Credentials: account.Credentials{
			Type:     account.AuthTypePassword,
			Password: "secret",
		},
		Active: true,
	}

	created, err := repo.Create(ctx, acc)
	require.NoError(t, err)

	// Delete account
	err = repo.Delete(ctx, created.ID)
	require.NoError(t, err)

	// Verify deletion
	retrieved, err := repo.GetByID(ctx, created.ID)
	assert.Error(t, err)
	assert.Nil(t, retrieved)
}

// TestDelete_NotFound tests deleting non-existent account
func TestDelete_NotFound(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()

	ctx := context.Background()

	err := repo.Delete(ctx, 99999)
	assert.Error(t, err)
}

// TestGetInactive tests retrieving only inactive accounts
func TestGetInactive(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()

	ctx := context.Background()

	// Create mix of active and inactive accounts
	accounts := []struct {
		email  string
		active bool
	}{
		{"active1@example.com", true},
		{"inactive1@example.com", false},
		{"active2@example.com", true},
		{"inactive2@example.com", false},
		{"inactive3@example.com", false},
	}

	for _, a := range accounts {
		acc := &account.Account{
			Email: a.email,
			IMAPConfig: account.IMAPConfig{
				Host:     "imap.example.com",
				Port:     993,
				UseTLS:   true,
				Username: a.email,
			},
			Folder: "INBOX",
			Credentials: account.Credentials{
				Type:     account.AuthTypePassword,
				Password: "secret",
			},
			Active: a.active,
		}
		_, err := repo.Create(ctx, acc)
		require.NoError(t, err)
	}

	// Get only inactive accounts
	inactive, err := repo.GetInactive(ctx)
	require.NoError(t, err)
	assert.Len(t, inactive, 3)

	// Verify all are inactive
	for _, acc := range inactive {
		assert.False(t, acc.Active)
	}
}

// TestDeleteByUUID tests deleting an account by UUID
func TestDeleteByUUID(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()

	ctx := context.Background()

	// Create account
	acc := &account.Account{
		Email: "deletebyuuid@example.com",
		IMAPConfig: account.IMAPConfig{
			Host:     "imap.example.com",
			Port:     993,
			UseTLS:   true,
			Username: "deletebyuuid@example.com",
		},
		Folder: "INBOX",
		Credentials: account.Credentials{
			Type:     account.AuthTypePassword,
			Password: "secret",
		},
		Active: true,
	}

	created, err := repo.Create(ctx, acc)
	require.NoError(t, err)

	// Delete by UUID
	err = repo.DeleteByUUID(ctx, created.UUID)
	require.NoError(t, err)

	// Verify deletion
	retrieved, err := repo.GetByUUID(ctx, created.UUID)
	assert.Error(t, err)
	assert.Nil(t, retrieved)
}

// TestDeleteByUUID_NotFound tests deleting with non-existent UUID
func TestDeleteByUUID_NotFound(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()

	ctx := context.Background()

	err := repo.DeleteByUUID(ctx, "nonexistent-uuid-123")
	assert.Error(t, err)
}

// TestUpdateCredentials tests updating only credentials
func TestUpdateCredentials(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()

	ctx := context.Background()

	// Create account with password auth
	acc := &account.Account{
		Email: "updatecreds@example.com",
		IMAPConfig: account.IMAPConfig{
			Host:     "imap.example.com",
			Port:     993,
			UseTLS:   true,
			Username: "updatecreds@example.com",
		},
		Folder: "INBOX",
		Credentials: account.Credentials{
			Type:     account.AuthTypePassword,
			Password: "old-password",
		},
		Active: true,
	}

	created, err := repo.Create(ctx, acc)
	require.NoError(t, err)

	// Update only credentials
	newCreds := account.Credentials{
		Type:     account.AuthTypePassword,
		Password: "new-password-123",
	}

	err = repo.UpdateCredentials(ctx, created.ID, newCreds)
	require.NoError(t, err)

	// Retrieve and verify
	retrieved, err := repo.GetByID(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, "new-password-123", retrieved.Credentials.Password)

	// Verify other fields unchanged
	assert.Equal(t, created.Email, retrieved.Email)
	assert.Equal(t, created.Active, retrieved.Active)
}

// TestUpdateCredentials_OAuth2Refresh tests updating OAuth2 tokens
func TestUpdateCredentials_OAuth2Refresh(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()

	ctx := context.Background()

	// Create account with OAuth2
	expiry := time.Now().Add(1 * time.Hour)
	acc := &account.Account{
		Email: "oauth-refresh@gmail.com",
		IMAPConfig: account.IMAPConfig{
			Host:     "imap.gmail.com",
			Port:     993,
			UseTLS:   true,
			Username: "oauth-refresh@gmail.com",
		},
		Folder: "INBOX",
		Credentials: account.Credentials{
			Type:               account.AuthTypeOAuth2,
			OAuth2AccessToken:  "old-access-token",
			OAuth2RefreshToken: "refresh-token",
			OAuth2Expiry:       expiry,
			OAuth2TokenType:    "Bearer",
		},
		Active: true,
	}

	created, err := repo.Create(ctx, acc)
	require.NoError(t, err)

	// Simulate token refresh (update only access token and expiry)
	newExpiry := time.Now().Add(2 * time.Hour)
	refreshedCreds := account.Credentials{
		Type:               account.AuthTypeOAuth2,
		OAuth2AccessToken:  "new-access-token",
		OAuth2RefreshToken: "refresh-token", // Same refresh token
		OAuth2Expiry:       newExpiry,
		OAuth2TokenType:    "Bearer",
	}

	err = repo.UpdateCredentials(ctx, created.ID, refreshedCreds)
	require.NoError(t, err)

	// Retrieve and verify
	retrieved, err := repo.GetByID(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, "new-access-token", retrieved.Credentials.OAuth2AccessToken)
	assert.Equal(t, "refresh-token", retrieved.Credentials.OAuth2RefreshToken)
	assert.WithinDuration(t, newExpiry, retrieved.Credentials.OAuth2Expiry, 1*time.Second)
}

// TestUpdateCredentials_NotFound tests updating credentials for non-existent account
func TestUpdateCredentials_NotFound(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()

	ctx := context.Background()

	creds := account.Credentials{
		Type:     account.AuthTypePassword,
		Password: "password",
	}

	err := repo.UpdateCredentials(ctx, 99999, creds)
	assert.Error(t, err)
}
