package account

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestAuthType_Valid tests the Valid() method on AuthType
// This is a table-driven test covering all auth types
func TestAuthType_Valid(t *testing.T) {
	// Arrange & Act & Assert
	// Table-driven test: define test cases as a slice of structs
	tests := []struct {
		name     string   // Test case name
		authType AuthType // Input
		want     bool     // Expected output
	}{
		{
			name:     "password auth is valid",
			authType: AuthTypePassword,
			want:     true,
		},
		{
			name:     "app password auth is valid",
			authType: AuthTypeAppPassword,
			want:     true,
		},
		{
			name:     "oauth2 auth is valid",
			authType: AuthTypeOAuth2,
			want:     true,
		},
		{
			name:     "empty string is invalid",
			authType: AuthType(""),
			want:     false,
		},
		{
			name:     "random string is invalid",
			authType: AuthType("random"),
			want:     false,
		},
	}

	// Iterate over test cases
	for _, tt := range tests {
		// t.Run creates a subtest with the given name
		// This allows running individual tests and better failure reporting
		t.Run(tt.name, func(t *testing.T) {
			got := tt.authType.Valid()
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestAuthType_String tests the String() method
func TestAuthType_String(t *testing.T) {
	tests := []struct {
		name     string
		authType AuthType
		want     string
	}{
		{
			name:     "password converts to string",
			authType: AuthTypePassword,
			want:     "password",
		},
		{
			name:     "app_password converts to string",
			authType: AuthTypeAppPassword,
			want:     "app_password",
		},
		{
			name:     "oauth2 converts to string",
			authType: AuthTypeOAuth2,
			want:     "oauth2",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.authType.String()
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestCredentials_Validate tests validation for different auth types
func TestCredentials_Validate(t *testing.T) {
	tests := []struct {
		name        string
		credentials Credentials
		wantErr     error // Expected error (nil if no error expected)
	}{
		{
			name: "valid password auth",
			credentials: Credentials{
				Type:     AuthTypePassword,
				Password: "mypassword",
			},
			wantErr: nil,
		},
		{
			name: "valid app password auth",
			credentials: Credentials{
				Type:     AuthTypeAppPassword,
				Password: "app-specific-password",
			},
			wantErr: nil,
		},
		{
			name: "valid oauth2 auth",
			credentials: Credentials{
				Type:               AuthTypeOAuth2,
				OAuth2AccessToken:  "access_token",
				OAuth2RefreshToken: "refresh_token",
				OAuth2Expiry:       time.Now().Add(1 * time.Hour),
				OAuth2TokenType:    "Bearer",
			},
			wantErr: nil,
		},
		{
			name: "invalid auth type",
			credentials: Credentials{
				Type:     AuthType("invalid"),
				Password: "password",
			},
			wantErr: ErrInvalidAuthType,
		},
		{
			name: "password auth missing password",
			credentials: Credentials{
				Type:     AuthTypePassword,
				Password: "", // Empty password
			},
			wantErr: ErrMissingPassword,
		},
		{
			name: "app password auth missing password",
			credentials: Credentials{
				Type:     AuthTypeAppPassword,
				Password: "", // Empty password
			},
			wantErr: ErrMissingPassword,
		},
		{
			name: "oauth2 missing access token",
			credentials: Credentials{
				Type:               AuthTypeOAuth2,
				OAuth2AccessToken:  "", // Missing
				OAuth2RefreshToken: "refresh_token",
			},
			wantErr: ErrMissingOAuth2Tokens,
		},
		{
			name: "oauth2 missing refresh token",
			credentials: Credentials{
				Type:               AuthTypeOAuth2,
				OAuth2AccessToken:  "access_token",
				OAuth2RefreshToken: "", // Missing
			},
			wantErr: ErrMissingOAuth2Tokens,
		},
		{
			name: "oauth2 missing both tokens",
			credentials: Credentials{
				Type:               AuthTypeOAuth2,
				OAuth2AccessToken:  "",
				OAuth2RefreshToken: "",
			},
			wantErr: ErrMissingOAuth2Tokens,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.credentials.Validate()

			if tt.wantErr != nil {
				// We expect an error
				// require.Error stops the test if err is nil
				require.Error(t, err, "expected error but got nil")
				// assert.ErrorIs checks if err matches the expected error
				assert.ErrorIs(t, err, tt.wantErr)
			} else {
				// We expect no error
				assert.NoError(t, err)
			}
		})
	}
}

// TestCredentials_IsOAuth2TokenExpired tests token expiry checking
func TestCredentials_IsOAuth2TokenExpired(t *testing.T) {
	tests := []struct {
		name        string
		credentials Credentials
		want        bool
	}{
		{
			name: "oauth2 token not expired",
			credentials: Credentials{
				Type:         AuthTypeOAuth2,
				OAuth2Expiry: time.Now().Add(1 * time.Hour), // Future
			},
			want: false,
		},
		{
			name: "oauth2 token expired",
			credentials: Credentials{
				Type:         AuthTypeOAuth2,
				OAuth2Expiry: time.Now().Add(-1 * time.Hour), // Past
			},
			want: true,
		},
		{
			name: "oauth2 token expired 1 second ago",
			credentials: Credentials{
				Type:         AuthTypeOAuth2,
				OAuth2Expiry: time.Now().Add(-1 * time.Second), // Just expired
			},
			want: true,
		},
		{
			name: "password auth returns false",
			credentials: Credentials{
				Type:     AuthTypePassword,
				Password: "password",
			},
			want: false,
		},
		{
			name: "app password auth returns false",
			credentials: Credentials{
				Type:     AuthTypeAppPassword,
				Password: "app-password",
			},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.credentials.IsOAuth2TokenExpired()
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestCredentials_NeedsRefresh tests the 5-minute refresh buffer logic
func TestCredentials_NeedsRefresh(t *testing.T) {
	tests := []struct {
		name        string
		credentials Credentials
		want        bool
	}{
		{
			name: "token expires in 10 minutes - no refresh needed",
			credentials: Credentials{
				Type:         AuthTypeOAuth2,
				OAuth2Expiry: time.Now().Add(10 * time.Minute),
			},
			want: false,
		},
		{
			name: "token expires in 3 minutes - refresh needed",
			credentials: Credentials{
				Type:         AuthTypeOAuth2,
				OAuth2Expiry: time.Now().Add(3 * time.Minute),
			},
			want: true,
		},
		{
			name: "token expires in 4 minutes 30 seconds - needs refresh",
			credentials: Credentials{
				Type:         AuthTypeOAuth2,
				OAuth2Expiry: time.Now().Add(4*time.Minute + 30*time.Second),
			},
			want: true, // Within 5 minute buffer
		},
		{
			name: "token already expired - refresh needed",
			credentials: Credentials{
				Type:         AuthTypeOAuth2,
				OAuth2Expiry: time.Now().Add(-1 * time.Hour),
			},
			want: true,
		},
		{
			name: "password auth - no refresh",
			credentials: Credentials{
				Type:     AuthTypePassword,
				Password: "password",
			},
			want: false,
		},
		{
			name: "app password auth - no refresh",
			credentials: Credentials{
				Type:     AuthTypeAppPassword,
				Password: "app-password",
			},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.credentials.NeedsRefresh()
			assert.Equal(t, tt.want, got)
		})
	}
}
