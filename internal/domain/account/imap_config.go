package account

import (
	"errors"
	"fmt"
)

// IMAPConfig is a value object that encapsulates IMAP connection settings
// Value objects are immutable and defined by their attributes, not identity
// Two IMAPConfig instances with the same values are considered equal
type IMAPConfig struct {
	// Host is the IMAP server hostname (e.g., "imap.gmail.com")
	Host string

	// Port is the IMAP server port
	// Common ports:
	// - 993: IMAP over TLS/SSL (secure, recommended)
	// - 143: IMAP with STARTTLS (can be upgraded to secure)
	// - 143: Plain IMAP (insecure, not recommended)
	Port int

	// UseTLS indicates whether to use TLS/SSL for the connection
	// Should be true for port 993 (implicit TLS)
	// Can be false for port 143 with STARTTLS (explicit TLS)
	UseTLS bool

	// Username is the IMAP username (often the email address)
	Username string
}

// Common IMAP ports as constants
// Using constants makes the code more readable and maintainable
const (
	// DefaultIMAPTLSPort is the standard port for IMAP over TLS/SSL
	DefaultIMAPTLSPort = 993

	// DefaultIMAPPort is the standard port for IMAP with STARTTLS
	DefaultIMAPPort = 143
)

// Validation errors
// Defining errors as package-level variables allows for error comparison
// and better error handling (you can use errors.Is())
var (
	ErrEmptyHost     = errors.New("IMAP host cannot be empty")
	ErrInvalidPort   = errors.New("IMAP port must be between 1 and 65535")
	ErrEmptyUsername = errors.New("IMAP username cannot be empty")
)

// Validate checks if the IMAP configuration is valid
// This demonstrates defensive programming: validate inputs before use
func (c *IMAPConfig) Validate() error {
	// Check if host is provided
	if c.Host == "" {
		return ErrEmptyHost
	}

	// Validate port range
	// Valid TCP ports are 1-65535
	if c.Port < 1 || c.Port > 65535 {
		return ErrInvalidPort
	}

	// Check if username is provided
	if c.Username == "" {
		return ErrEmptyUsername
	}

	return nil
}

// Address returns the full IMAP server address (host:port)
// This is a convenience method for establishing connections
// fmt.Sprintf formats a string similar to printf in C
func (c *IMAPConfig) Address() string {
	return fmt.Sprintf("%s:%d", c.Host, c.Port)
}

// IsSecure checks if the connection uses TLS
// This is a helper method for logging or debugging
func (c *IMAPConfig) IsSecure() bool {
	return c.UseTLS
}

// NewIMAPConfig creates a new IMAPConfig with validation
// This is a constructor function (Go doesn't have constructors like OOP languages)
// Constructor functions are idiomatic in Go for creating validated instances
func NewIMAPConfig(host string, port int, useTLS bool, username string) (*IMAPConfig, error) {
	// Create the config instance
	config := &IMAPConfig{
		Host:     host,
		Port:     port,
		UseTLS:   useTLS,
		Username: username,
	}

	// Validate before returning
	// This ensures we never have an invalid IMAPConfig instance
	if err := config.Validate(); err != nil {
		// Return nil pointer and the error
		// In Go, it's idiomatic to return (result, error) pairs
		return nil, err
	}

	// Return the valid config and nil error
	return config, nil
}

// Common IMAP configurations for popular email providers
// These are helper functions to simplify creating configs for known providers

// NewGmailConfig creates an IMAP config for Gmail
// Gmail uses imap.gmail.com on port 993 with TLS
func NewGmailConfig(email string) *IMAPConfig {
	return &IMAPConfig{
		Host:     "imap.gmail.com",
		Port:     DefaultIMAPTLSPort,
		UseTLS:   true,
		Username: email,
	}
}

// NewOutlookConfig creates an IMAP config for Outlook/Office 365
// Outlook uses outlook.office365.com on port 993 with TLS
func NewOutlookConfig(email string) *IMAPConfig {
	return &IMAPConfig{
		Host:     "outlook.office365.com",
		Port:     DefaultIMAPTLSPort,
		UseTLS:   true,
		Username: email,
	}
}

// NewYahooConfig creates an IMAP config for Yahoo Mail
// Yahoo uses imap.mail.yahoo.com on port 993 with TLS
func NewYahooConfig(email string) *IMAPConfig {
	return &IMAPConfig{
		Host:     "imap.mail.yahoo.com",
		Port:     DefaultIMAPTLSPort,
		UseTLS:   true,
		Username: email,
	}
}

// NewZohoConfig creates an IMAP config for Zoho Mail (Free/Standard)
// Zoho uses imap.zoho.com on port 993 with TLS
//
// Note: Zoho Pro users and regional accounts use different servers:
//   - imappro.zoho.com (Pro - US)
//   - imappro.zoho.eu (Pro - Europe)
//   - imappro.zoho.in (Pro - India)
// Use NewIMAPConfig() for custom Zoho servers
func NewZohoConfig(email string) *IMAPConfig {
	return &IMAPConfig{
		Host:     "imap.zoho.com",
		Port:     DefaultIMAPTLSPort,
		UseTLS:   true,
		Username: email,
	}
}
