package sqlite

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"time"

	"github.com/nuclear-ant/go-idler/internal/domain/account"
)

// credentialsJSON represents the JSON structure for storing credentials
// This is serialized to JSON, encrypted, and stored in the database
type credentialsJSON struct {
	Password           string `json:"password,omitempty"`
	OAuth2AccessToken  string `json:"oauth2_access_token,omitempty"`
	OAuth2RefreshToken string `json:"oauth2_refresh_token,omitempty"`
	OAuth2Expiry       string `json:"oauth2_expiry,omitempty"` // RFC3339 format
	OAuth2TokenType    string `json:"oauth2_token_type,omitempty"`
}

// encryptCredentials encrypts account credentials using AES-256-GCM
//
// Process:
//  1. Convert Credentials struct to JSON
//  2. Encrypt JSON using AES-256-GCM (authenticated encryption)
//  3. Return base64-encoded ciphertext
//
// AES-GCM provides both confidentiality and authenticity, preventing tampering
func (r *Repository) encryptCredentials(creds *account.Credentials) (string, error) {
	// Convert credentials to JSON structure
	credsJSON := credentialsJSON{}

	switch creds.Type {
	case account.AuthTypePassword, account.AuthTypeAppPassword:
		credsJSON.Password = creds.Password

	case account.AuthTypeOAuth2:
		credsJSON.OAuth2AccessToken = creds.OAuth2AccessToken
		credsJSON.OAuth2RefreshToken = creds.OAuth2RefreshToken
		credsJSON.OAuth2Expiry = creds.OAuth2Expiry.Format("2006-01-02T15:04:05Z07:00") // RFC3339
		credsJSON.OAuth2TokenType = creds.OAuth2TokenType
	}

	// Marshal to JSON
	plaintext, err := json.Marshal(credsJSON)
	if err != nil {
		return "", fmt.Errorf("failed to marshal credentials: %w", err)
	}

	// Create AES cipher block using the encryption key
	block, err := aes.NewCipher(r.encryptionKey)
	if err != nil {
		return "", fmt.Errorf("failed to create cipher: %w", err)
	}

	// Create GCM (Galois/Counter Mode) wrapper
	// GCM provides authenticated encryption with additional data (AEAD)
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("failed to create GCM: %w", err)
	}

	// Generate a random nonce (number used once)
	// The nonce size is determined by the GCM mode (typically 12 bytes)
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("failed to generate nonce: %w", err)
	}

	// Encrypt the plaintext
	// The nonce is prepended to the ciphertext so it can be extracted during decryption
	ciphertext := gcm.Seal(nonce, nonce, plaintext, nil)

	// Encode to base64 for storage in TEXT column
	return base64.StdEncoding.EncodeToString(ciphertext), nil
}

// decryptCredentials decrypts credentials from the database
//
// Process:
//  1. Decode base64 ciphertext
//  2. Extract nonce from the beginning of ciphertext
//  3. Decrypt using AES-256-GCM
//  4. Parse JSON and populate Credentials struct
func (r *Repository) decryptCredentials(encrypted string, authType account.AuthType) (*account.Credentials, error) {
	// Decode from base64
	ciphertext, err := base64.StdEncoding.DecodeString(encrypted)
	if err != nil {
		return nil, fmt.Errorf("failed to decode ciphertext: %w", err)
	}

	// Create AES cipher block
	block, err := aes.NewCipher(r.encryptionKey)
	if err != nil {
		return nil, fmt.Errorf("failed to create cipher: %w", err)
	}

	// Create GCM wrapper
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("failed to create GCM: %w", err)
	}

	// Extract nonce from the beginning of the ciphertext
	nonceSize := gcm.NonceSize()
	if len(ciphertext) < nonceSize {
		return nil, fmt.Errorf("ciphertext too short")
	}

	nonce, ciphertext := ciphertext[:nonceSize], ciphertext[nonceSize:]

	// Decrypt the ciphertext
	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to decrypt: %w", err)
	}

	// Unmarshal JSON
	var credsJSON credentialsJSON
	if err := json.Unmarshal(plaintext, &credsJSON); err != nil {
		return nil, fmt.Errorf("failed to unmarshal credentials: %w", err)
	}

	// Convert to Credentials struct
	creds := &account.Credentials{
		Type: authType,
	}

	switch authType {
	case account.AuthTypePassword, account.AuthTypeAppPassword:
		creds.Password = credsJSON.Password

	case account.AuthTypeOAuth2:
		creds.OAuth2AccessToken = credsJSON.OAuth2AccessToken
		creds.OAuth2RefreshToken = credsJSON.OAuth2RefreshToken
		creds.OAuth2TokenType = credsJSON.OAuth2TokenType

		// Parse RFC3339 timestamp
		if credsJSON.OAuth2Expiry != "" {
			expiry, err := parseRFC3339(credsJSON.OAuth2Expiry)
			if err != nil {
				return nil, fmt.Errorf("failed to parse expiry: %w", err)
			}
			creds.OAuth2Expiry = expiry
		}
	}

	return creds, nil
}

// parseRFC3339 is a helper function to parse RFC3339 formatted timestamps
// This is used when deserializing OAuth2 expiry times from the database
func parseRFC3339(s string) (time.Time, error) {
	// Try RFC3339 format first (used for OAuth2 expiry)
	t, err := time.Parse("2006-01-02T15:04:05Z07:00", s)
	if err == nil {
		return t, nil
	}

	// Try SQLite CURRENT_TIMESTAMP format (YYYY-MM-DD HH:MM:SS)
	t, err = time.Parse("2006-01-02 15:04:05", s)
	if err == nil {
		// SQLite timestamps are in UTC
		return t.UTC(), nil
	}

	return time.Time{}, fmt.Errorf("unable to parse timestamp: %s", s)
}
