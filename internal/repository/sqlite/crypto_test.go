package sqlite

import (
	"testing"
	"time"

	"github.com/nuclear-ant/go-idler/internal/domain/account"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestEncryptDecrypt_Password tests encryption and decryption of password credentials
func TestEncryptDecrypt_Password(t *testing.T) {
	repo := &Repository{
		encryptionKey: testEncryptionKey,
	}

	creds := &account.Credentials{
		Type:     account.AuthTypePassword,
		Password: "my-secret-password-123",
	}

	// Encrypt
	encrypted, err := repo.encryptCredentials(creds)
	require.NoError(t, err)
	assert.NotEmpty(t, encrypted)

	// Verify it's actually encrypted (not plaintext)
	assert.NotContains(t, encrypted, "my-secret-password-123")

	// Decrypt
	decrypted, err := repo.decryptCredentials(encrypted, account.AuthTypePassword)
	require.NoError(t, err)
	require.NotNil(t, decrypted)

	// Verify decrypted data matches original
	assert.Equal(t, account.AuthTypePassword, decrypted.Type)
	assert.Equal(t, "my-secret-password-123", decrypted.Password)
}

// TestEncryptDecrypt_AppPassword tests app password authentication
func TestEncryptDecrypt_AppPassword(t *testing.T) {
	repo := &Repository{
		encryptionKey: testEncryptionKey,
	}

	creds := &account.Credentials{
		Type:     account.AuthTypeAppPassword,
		Password: "app-specific-password-456",
	}

	encrypted, err := repo.encryptCredentials(creds)
	require.NoError(t, err)

	decrypted, err := repo.decryptCredentials(encrypted, account.AuthTypeAppPassword)
	require.NoError(t, err)

	assert.Equal(t, account.AuthTypeAppPassword, decrypted.Type)
	assert.Equal(t, "app-specific-password-456", decrypted.Password)
}

// TestEncryptDecrypt_OAuth2 tests OAuth2 credentials encryption
func TestEncryptDecrypt_OAuth2(t *testing.T) {
	repo := &Repository{
		encryptionKey: testEncryptionKey,
	}

	expiry := time.Now().Add(1 * time.Hour)

	creds := &account.Credentials{
		Type:               account.AuthTypeOAuth2,
		OAuth2AccessToken:  "access-token-abc123",
		OAuth2RefreshToken: "refresh-token-def456",
		OAuth2Expiry:       expiry,
		OAuth2TokenType:    "Bearer",
	}

	// Encrypt
	encrypted, err := repo.encryptCredentials(creds)
	require.NoError(t, err)
	assert.NotEmpty(t, encrypted)

	// Verify tokens are not visible in encrypted text
	assert.NotContains(t, encrypted, "access-token-abc123")
	assert.NotContains(t, encrypted, "refresh-token-def456")

	// Decrypt
	decrypted, err := repo.decryptCredentials(encrypted, account.AuthTypeOAuth2)
	require.NoError(t, err)
	require.NotNil(t, decrypted)

	// Verify all OAuth2 fields
	assert.Equal(t, account.AuthTypeOAuth2, decrypted.Type)
	assert.Equal(t, "access-token-abc123", decrypted.OAuth2AccessToken)
	assert.Equal(t, "refresh-token-def456", decrypted.OAuth2RefreshToken)
	assert.Equal(t, "Bearer", decrypted.OAuth2TokenType)
	// Allow 1-second tolerance for timestamp round-trip
	assert.WithinDuration(t, expiry, decrypted.OAuth2Expiry, 1*time.Second)
}

// TestEncryptDecrypt_DifferentKeys tests that different keys produce different ciphertexts
func TestEncryptDecrypt_DifferentKeys(t *testing.T) {
	key1 := []byte("12345678901234567890123456789012")
	key2 := []byte("09876543210987654321098765432109")

	repo1 := &Repository{encryptionKey: key1}
	repo2 := &Repository{encryptionKey: key2}

	creds := &account.Credentials{
		Type:     account.AuthTypePassword,
		Password: "same-password",
	}

	// Encrypt with both keys
	encrypted1, err := repo1.encryptCredentials(creds)
	require.NoError(t, err)

	encrypted2, err := repo2.encryptCredentials(creds)
	require.NoError(t, err)

	// Ciphertexts should be different
	assert.NotEqual(t, encrypted1, encrypted2)

	// Each repo can decrypt its own ciphertext
	decrypted1, err := repo1.decryptCredentials(encrypted1, account.AuthTypePassword)
	require.NoError(t, err)
	assert.Equal(t, "same-password", decrypted1.Password)

	decrypted2, err := repo2.decryptCredentials(encrypted2, account.AuthTypePassword)
	require.NoError(t, err)
	assert.Equal(t, "same-password", decrypted2.Password)

	// Cross-decryption should fail
	_, err = repo1.decryptCredentials(encrypted2, account.AuthTypePassword)
	assert.Error(t, err, "Should not decrypt with wrong key")

	_, err = repo2.decryptCredentials(encrypted1, account.AuthTypePassword)
	assert.Error(t, err, "Should not decrypt with wrong key")
}

// TestEncryptDecrypt_Tampering tests that tampering is detected
func TestEncryptDecrypt_Tampering(t *testing.T) {
	repo := &Repository{
		encryptionKey: testEncryptionKey,
	}

	creds := &account.Credentials{
		Type:     account.AuthTypePassword,
		Password: "original-password",
	}

	encrypted, err := repo.encryptCredentials(creds)
	require.NoError(t, err)

	// Tamper with the encrypted data (flip a byte in the middle)
	tamperedBytes := []byte(encrypted)
	if len(tamperedBytes) > 20 {
		tamperedBytes[20] ^= 0xFF // Flip all bits
	}
	tampered := string(tamperedBytes)

	// Decryption should fail due to authentication check
	_, err = repo.decryptCredentials(tampered, account.AuthTypePassword)
	assert.Error(t, err, "Should detect tampering")
}

// TestDecryptCredentials_InvalidBase64 tests handling of invalid base64
func TestDecryptCredentials_InvalidBase64(t *testing.T) {
	repo := &Repository{
		encryptionKey: testEncryptionKey,
	}

	_, err := repo.decryptCredentials("not-valid-base64!!!", account.AuthTypePassword)
	assert.Error(t, err)
}

// TestDecryptCredentials_TooShort tests handling of ciphertext that's too short
func TestDecryptCredentials_TooShort(t *testing.T) {
	repo := &Repository{
		encryptionKey: testEncryptionKey,
	}

	// Valid base64 but too short to contain nonce + ciphertext
	shortCiphertext := "YWJj" // "abc" in base64

	_, err := repo.decryptCredentials(shortCiphertext, account.AuthTypePassword)
	assert.Error(t, err)
}

// TestEncrypt_Uniqueness tests that each encryption produces unique output (due to random nonce)
func TestEncrypt_Uniqueness(t *testing.T) {
	repo := &Repository{
		encryptionKey: testEncryptionKey,
	}

	creds := &account.Credentials{
		Type:     account.AuthTypePassword,
		Password: "same-password",
	}

	// Encrypt same credentials multiple times
	encrypted1, err := repo.encryptCredentials(creds)
	require.NoError(t, err)

	encrypted2, err := repo.encryptCredentials(creds)
	require.NoError(t, err)

	encrypted3, err := repo.encryptCredentials(creds)
	require.NoError(t, err)

	// All ciphertexts should be different (due to random nonces)
	assert.NotEqual(t, encrypted1, encrypted2)
	assert.NotEqual(t, encrypted2, encrypted3)
	assert.NotEqual(t, encrypted1, encrypted3)

	// But all should decrypt to the same plaintext
	decrypted1, err := repo.decryptCredentials(encrypted1, account.AuthTypePassword)
	require.NoError(t, err)
	decrypted2, err := repo.decryptCredentials(encrypted2, account.AuthTypePassword)
	require.NoError(t, err)
	decrypted3, err := repo.decryptCredentials(encrypted3, account.AuthTypePassword)
	require.NoError(t, err)

	assert.Equal(t, "same-password", decrypted1.Password)
	assert.Equal(t, "same-password", decrypted2.Password)
	assert.Equal(t, "same-password", decrypted3.Password)
}
