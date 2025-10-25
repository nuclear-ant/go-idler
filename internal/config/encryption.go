package config

import (
	"encoding/base64"
	"fmt"
	"os"
)

// LoadEncryptionKey loads and decodes the encryption key from environment
//
// The key can be provided in two formats:
//   1. Base64-encoded string (recommended, output of: openssl rand -base64 32)
//   2. Raw 32-byte string
//
// Returns:
//   - []byte: 32-byte encryption key for AES-256
//   - error: If key is missing or invalid
func LoadEncryptionKey() ([]byte, error) {
	// Get key from environment variable
	keyStr := os.Getenv("ENCRYPTION_KEY")
	if keyStr == "" {
		return nil, fmt.Errorf("ENCRYPTION_KEY environment variable not set")
	}

	// Try to decode as base64 first (most common case)
	// base64.StdEncoding.DecodeString decodes standard base64
	keyBytes, err := base64.StdEncoding.DecodeString(keyStr)
	if err == nil {
		// Successfully decoded base64
		if len(keyBytes) != 32 {
			return nil, fmt.Errorf("decoded ENCRYPTION_KEY must be exactly 32 bytes, got %d bytes", len(keyBytes))
		}
		return keyBytes, nil
	}

	// If base64 decode failed, treat as raw bytes
	// This allows users to provide raw 32-byte strings if needed
	keyBytes = []byte(keyStr)
	if len(keyBytes) != 32 {
		return nil, fmt.Errorf("ENCRYPTION_KEY must be exactly 32 bytes (or base64-encoded 32 bytes), got %d bytes", len(keyBytes))
	}

	return keyBytes, nil
}
