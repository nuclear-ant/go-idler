package account

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestAccount_Validate tests account validation
func TestAccount_Validate(t *testing.T) {
	// Helper to create valid IMAP config and credentials
	// Using t.Helper() tells Go this is a helper function
	// Test failures will be reported at the caller's location, not here
	validConfig := func() IMAPConfig {
		return IMAPConfig{
			Host:     "imap.example.com",
			Port:     993,
			UseTLS:   true,
			Username: "user@example.com",
		}
	}

	validCreds := func() Credentials {
		return Credentials{
			Type:     AuthTypePassword,
			Password: "password123",
		}
	}

	tests := []struct {
		name    string
		account Account
		wantErr error
	}{
		{
			name: "valid account",
			account: Account{
				Email:       "user@example.com",
				IMAPConfig:  validConfig(),
				Folder:      "INBOX",
				Credentials: validCreds(),
			},
			wantErr: nil,
		},
		{
			name: "valid account with UUID",
			account: Account{
				UUID:        uuid.New().String(),
				Email:       "user@example.com",
				IMAPConfig:  validConfig(),
				Folder:      "INBOX",
				Credentials: validCreds(),
			},
			wantErr: nil,
		},
		{
			name: "empty email",
			account: Account{
				Email:       "", // Invalid
				IMAPConfig:  validConfig(),
				Folder:      "INBOX",
				Credentials: validCreds(),
			},
			wantErr: ErrEmptyEmail,
		},
		{
			name: "invalid UUID format",
			account: Account{
				UUID:        "not-a-valid-uuid", // Invalid UUID
				Email:       "user@example.com",
				IMAPConfig:  validConfig(),
				Folder:      "INBOX",
				Credentials: validCreds(),
			},
			wantErr: ErrInvalidUUID,
		},
		{
			name: "invalid IMAP config",
			account: Account{
				Email: "user@example.com",
				IMAPConfig: IMAPConfig{
					Host:     "", // Invalid - empty host
					Port:     993,
					UseTLS:   true,
					Username: "user",
				},
				Folder:      "INBOX",
				Credentials: validCreds(),
			},
			wantErr: ErrInvalidIMAPConfig,
		},
		{
			name: "invalid credentials",
			account: Account{
				Email:      "user@example.com",
				IMAPConfig: validConfig(),
				Folder:     "INBOX",
				Credentials: Credentials{
					Type:     AuthTypePassword,
					Password: "", // Invalid - empty password
				},
			},
			wantErr: ErrInvalidCredentials,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.account.Validate()

			if tt.wantErr != nil {
				require.Error(t, err)
				assert.ErrorIs(t, err, tt.wantErr)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

// TestAccount_Activate tests account activation
func TestAccount_Activate(t *testing.T) {
	// Arrange
	account := &Account{
		Active: false,
	}
	initialUpdateTime := account.UpdatedAt

	// Small sleep to ensure time difference
	time.Sleep(1 * time.Millisecond)

	// Act
	account.Activate()

	// Assert
	assert.True(t, account.Active, "account should be active")
	assert.True(t, account.UpdatedAt.After(initialUpdateTime), "UpdatedAt should be updated")
}

// TestAccount_Deactivate tests account deactivation
func TestAccount_Deactivate(t *testing.T) {
	// Arrange
	account := &Account{
		Active: true,
	}
	initialUpdateTime := account.UpdatedAt

	// Small sleep to ensure time difference
	time.Sleep(1 * time.Millisecond)

	// Act
	account.Deactivate()

	// Assert
	assert.False(t, account.Active, "account should be inactive")
	assert.True(t, account.UpdatedAt.After(initialUpdateTime), "UpdatedAt should be updated")
}

// TestAccount_IsActive tests the IsActive method
func TestAccount_IsActive(t *testing.T) {
	tests := []struct {
		name    string
		account Account
		want    bool
	}{
		{
			name: "active account",
			account: Account{
				Active: true,
			},
			want: true,
		},
		{
			name: "inactive account",
			account: Account{
				Active: false,
			},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.account.IsActive()
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestAccount_NeedsOAuth2Refresh tests OAuth2 refresh checking
func TestAccount_NeedsOAuth2Refresh(t *testing.T) {
	tests := []struct {
		name    string
		account Account
		want    bool
	}{
		{
			name: "OAuth2 needs refresh",
			account: Account{
				Credentials: Credentials{
					Type:         AuthTypeOAuth2,
					OAuth2Expiry: time.Now().Add(3 * time.Minute), // Within 5 min buffer
				},
			},
			want: true,
		},
		{
			name: "OAuth2 does not need refresh",
			account: Account{
				Credentials: Credentials{
					Type:         AuthTypeOAuth2,
					OAuth2Expiry: time.Now().Add(10 * time.Minute),
				},
			},
			want: false,
		},
		{
			name: "password auth does not need refresh",
			account: Account{
				Credentials: Credentials{
					Type:     AuthTypePassword,
					Password: "password",
				},
			},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.account.NeedsOAuth2Refresh()
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestAccount_UpdateCredentials tests credential updating
func TestAccount_UpdateCredentials(t *testing.T) {
	tests := []struct {
		name        string
		account     Account
		newCreds    Credentials
		wantErr     error
		validateNew bool // Whether to validate the new credentials were set
	}{
		{
			name: "valid credential update",
			account: Account{
				Credentials: Credentials{
					Type:     AuthTypePassword,
					Password: "oldpassword",
				},
			},
			newCreds: Credentials{
				Type:     AuthTypeAppPassword,
				Password: "newapppassword",
			},
			wantErr:     nil,
			validateNew: true,
		},
		{
			name: "OAuth2 token refresh",
			account: Account{
				Credentials: Credentials{
					Type:               AuthTypeOAuth2,
					OAuth2AccessToken:  "old_access",
					OAuth2RefreshToken: "refresh_token",
					OAuth2Expiry:       time.Now().Add(-1 * time.Hour), // Expired
				},
			},
			newCreds: Credentials{
				Type:               AuthTypeOAuth2,
				OAuth2AccessToken:  "new_access",
				OAuth2RefreshToken: "refresh_token",
				OAuth2Expiry:       time.Now().Add(1 * time.Hour), // New expiry
			},
			wantErr:     nil,
			validateNew: true,
		},
		{
			name: "invalid credentials rejected",
			account: Account{
				Credentials: Credentials{
					Type:     AuthTypePassword,
					Password: "oldpassword",
				},
			},
			newCreds: Credentials{
				Type:     AuthTypePassword,
				Password: "", // Invalid - empty
			},
			wantErr:     ErrMissingPassword,
			validateNew: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			initialUpdateTime := tt.account.UpdatedAt
			time.Sleep(1 * time.Millisecond)

			err := tt.account.UpdateCredentials(tt.newCreds)

			if tt.wantErr != nil {
				require.Error(t, err)
				assert.ErrorIs(t, err, tt.wantErr)
			} else {
				require.NoError(t, err)

				if tt.validateNew {
					assert.Equal(t, tt.newCreds.Type, tt.account.Credentials.Type)
					assert.True(t, tt.account.UpdatedAt.After(initialUpdateTime))
				}
			}
		})
	}
}

// TestAccount_GenerateUUID tests UUID generation
func TestAccount_GenerateUUID(t *testing.T) {
	// Arrange
	account := &Account{
		UUID: "", // Empty initially
	}

	// Act
	account.GenerateUUID()

	// Assert
	assert.NotEmpty(t, account.UUID, "UUID should not be empty")

	// Validate it's a valid UUID
	parsedUUID, err := uuid.Parse(account.UUID)
	require.NoError(t, err, "generated UUID should be valid")
	assert.NotEqual(t, uuid.Nil, parsedUUID, "UUID should not be nil UUID")
}

// TestNewAccount tests the factory function
func TestNewAccount(t *testing.T) {
	validConfig := IMAPConfig{
		Host:     "imap.example.com",
		Port:     993,
		UseTLS:   true,
		Username: "user@example.com",
	}

	validCreds := Credentials{
		Type:     AuthTypePassword,
		Password: "password123",
	}

	tests := []struct {
		name        string
		email       string
		imapConfig  IMAPConfig
		credentials Credentials
		wantErr     error
	}{
		{
			name:        "valid account creation",
			email:       "user@example.com",
			imapConfig:  validConfig,
			credentials: validCreds,
			wantErr:     nil,
		},
		{
			name:  "invalid email",
			email: "", // Empty
			imapConfig: validConfig,
			credentials: validCreds,
			wantErr:     ErrEmptyEmail,
		},
		{
			name:  "invalid IMAP config",
			email: "user@example.com",
			imapConfig: IMAPConfig{
				Host:     "", // Invalid
				Port:     993,
				UseTLS:   true,
				Username: "user",
			},
			credentials: validCreds,
			wantErr:     ErrInvalidIMAPConfig,
		},
		{
			name:       "invalid credentials",
			email:      "user@example.com",
			imapConfig: validConfig,
			credentials: Credentials{
				Type:     AuthTypePassword,
				Password: "", // Invalid
			},
			wantErr: ErrInvalidCredentials,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			account, err := NewAccount(tt.email, tt.imapConfig, tt.credentials)

			if tt.wantErr != nil {
				require.Error(t, err)
				assert.ErrorIs(t, err, tt.wantErr)
				assert.Nil(t, account)
			} else {
				require.NoError(t, err)
				require.NotNil(t, account)
				assert.Equal(t, tt.email, account.Email)
				assert.Equal(t, tt.imapConfig, account.IMAPConfig)
				assert.Equal(t, tt.credentials, account.Credentials)
				assert.False(t, account.Active, "new account should be inactive by default")
			}
		})
	}
}

// TestAccountBuilder tests the builder pattern
func TestAccountBuilder(t *testing.T) {
	validConfig := IMAPConfig{
		Host:     "imap.example.com",
		Port:     993,
		UseTLS:   true,
		Username: "user@example.com",
	}

	validCreds := Credentials{
		Type:     AuthTypePassword,
		Password: "password123",
	}

	t.Run("build valid account with builder", func(t *testing.T) {
		account, err := NewAccountBuilder().
			WithEmail("user@example.com").
			WithIMAPConfig(validConfig).
			WithCredentials(validCreds).
			WithActive(true).
			Build()

		require.NoError(t, err)
		require.NotNil(t, account)
		assert.Equal(t, "user@example.com", account.Email)
		assert.Equal(t, validConfig, account.IMAPConfig)
		assert.Equal(t, validCreds, account.Credentials)
		assert.True(t, account.Active)
	})

	t.Run("build inactive account", func(t *testing.T) {
		account, err := NewAccountBuilder().
			WithEmail("user@example.com").
			WithIMAPConfig(validConfig).
			WithCredentials(validCreds).
			WithActive(false).
			Build()

		require.NoError(t, err)
		require.NotNil(t, account)
		assert.False(t, account.Active)
	})

	t.Run("builder validates on build", func(t *testing.T) {
		account, err := NewAccountBuilder().
			WithEmail(""). // Invalid
			WithIMAPConfig(validConfig).
			WithCredentials(validCreds).
			Build()

		require.Error(t, err)
		assert.ErrorIs(t, err, ErrEmptyEmail)
		assert.Nil(t, account)
	})

	t.Run("builder method chaining", func(t *testing.T) {
		// Test that all With* methods return the builder for chaining
		builder := NewAccountBuilder()

		assert.Same(t, builder, builder.WithEmail("test@example.com"))
		assert.Same(t, builder, builder.WithIMAPConfig(validConfig))
		assert.Same(t, builder, builder.WithCredentials(validCreds))
		assert.Same(t, builder, builder.WithActive(true))
	})
}

// TestAccount_Integration tests a realistic account lifecycle
func TestAccount_Integration(t *testing.T) {
	// Create a new Gmail account with app password
	config := NewGmailConfig("user@gmail.com")
	creds := Credentials{
		Type:     AuthTypeAppPassword,
		Password: "app-specific-password",
	}

	// Create account
	account, err := NewAccount("user@gmail.com", *config, creds)
	require.NoError(t, err)
	require.NotNil(t, account)

	// Account starts inactive
	assert.False(t, account.IsActive())

	// Generate UUID (would be done by repository)
	account.GenerateUUID()
	assert.NotEmpty(t, account.UUID)

	// Activate the account
	account.Activate()
	assert.True(t, account.IsActive())

	// Upgrade to OAuth2
	newCreds := Credentials{
		Type:               AuthTypeOAuth2,
		OAuth2AccessToken:  "access_token",
		OAuth2RefreshToken: "refresh_token",
		OAuth2Expiry:       time.Now().Add(1 * time.Hour),
		OAuth2TokenType:    "Bearer",
	}
	err = account.UpdateCredentials(newCreds)
	require.NoError(t, err)
	assert.Equal(t, AuthTypeOAuth2, account.Credentials.Type)

	// Check if needs refresh (should not, expires in 1 hour)
	assert.False(t, account.NeedsOAuth2Refresh())

	// Deactivate the account
	account.Deactivate()
	assert.False(t, account.IsActive())

	// Validate the account
	err = account.Validate()
	assert.NoError(t, err)
}
