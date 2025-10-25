package account

import (
	"errors"
	"time"
)

// AuthType represents the authentication method used for IMAP connection
// Different email providers support different authentication methods:
// - Gmail: OAuth2 or App Passwords (plain password no longer supported)
// - Outlook/Office365: OAuth2 or App Passwords
// - Zoho: App Passwords or OAuth2
// - Yahoo: App Passwords
// - Generic IMAP servers: Plain password (legacy)
type AuthType string

// Authentication type constants
// These define the supported authentication methods
const (
	// AuthTypePassword is for legacy IMAP servers that support plain passwords
	// Not recommended for modern email providers (Gmail, Outlook, etc.)
	AuthTypePassword AuthType = "password"

	// AuthTypeAppPassword is for provider-specific app passwords
	// More secure than plain passwords, recommended for Gmail/Outlook/Yahoo
	AuthTypeAppPassword AuthType = "app_password"

	// AuthTypeOAuth2 is for OAuth2 authentication
	// Most secure method, uses access/refresh tokens
	// Required for some providers (Gmail with stricter security settings)
	AuthTypeOAuth2 AuthType = "oauth2"
)

// Valid checks if the AuthType is one of the supported types
// This is a method on AuthType, demonstrating Go's method syntax
func (a AuthType) Valid() bool {
	switch a {
	case AuthTypePassword, AuthTypeAppPassword, AuthTypeOAuth2:
		return true
	default:
		return false
	}
}

// String returns the string representation of AuthType
// This implements the Stringer interface, which is useful for logging
func (a AuthType) String() string {
	return string(a)
}

// Credentials is a value object that holds authentication data
// It's designed to support multiple authentication types
// Depending on AuthType, different fields will be used:
// - Password/AppPassword: only Password field is used
// - OAuth2: OAuth2AccessToken, OAuth2RefreshToken, OAuth2Expiry are used
type Credentials struct {
	// Type indicates which authentication method to use
	Type AuthType

	// Password is used for AuthTypePassword and AuthTypeAppPassword
	// This should be encrypted at rest in the database
	Password string

	// OAuth2AccessToken is the current access token for OAuth2 authentication
	// This token is short-lived and used for actual IMAP authentication
	OAuth2AccessToken string

	// OAuth2RefreshToken is used to obtain new access tokens when they expire
	// This token is long-lived and should be securely stored
	OAuth2RefreshToken string

	// OAuth2Expiry indicates when the OAuth2AccessToken expires
	// When expired, use OAuth2RefreshToken to get a new access token
	OAuth2Expiry time.Time

	// OAuth2TokenType is typically "Bearer" for OAuth2
	OAuth2TokenType string
}

// Common errors for credential validation
var (
	ErrInvalidAuthType         = errors.New("invalid authentication type")
	ErrMissingPassword         = errors.New("password is required for password-based auth")
	ErrMissingOAuth2Tokens     = errors.New("OAuth2 tokens are required for OAuth2 auth")
	ErrOAuth2TokenExpired      = errors.New("OAuth2 access token has expired")
)

// Validate checks if the credentials are valid based on the auth type
// This demonstrates Go's error handling pattern: return error or nil
func (c *Credentials) Validate() error {
	// First, check if the auth type itself is valid
	if !c.Type.Valid() {
		return ErrInvalidAuthType
	}

	// Validate based on auth type
	switch c.Type {
	case AuthTypePassword, AuthTypeAppPassword:
		// Password-based auth requires a password
		if c.Password == "" {
			return ErrMissingPassword
		}

	case AuthTypeOAuth2:
		// OAuth2 requires access and refresh tokens
		if c.OAuth2AccessToken == "" || c.OAuth2RefreshToken == "" {
			return ErrMissingOAuth2Tokens
		}
		// Note: We don't error on expired tokens here, just validate presence
		// The IMAP package will handle token refresh
	}

	// nil means no error (validation passed)
	return nil
}

// IsOAuth2TokenExpired checks if the OAuth2 access token has expired
// This is a helper method for OAuth2 authentication
func (c *Credentials) IsOAuth2TokenExpired() bool {
	// If it's not OAuth2, it can't be expired
	if c.Type != AuthTypeOAuth2 {
		return false
	}

	// Check if the current time is after the expiry time
	// time.Now() returns the current time
	// Before() returns true if the time is before the argument
	return time.Now().After(c.OAuth2Expiry)
}

// NeedsRefresh checks if OAuth2 tokens need refreshing
// Returns true if the token expires within the next 5 minutes
// This gives us a buffer to refresh before actual expiration
func (c *Credentials) NeedsRefresh() bool {
	if c.Type != AuthTypeOAuth2 {
		return false
	}

	// Add a 5-minute buffer before expiration
	// time.Minute is a constant representing 1 minute duration
	bufferTime := time.Now().Add(5 * time.Minute)
	return bufferTime.After(c.OAuth2Expiry)
}
