package account

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestIMAPConfig_Validate tests the Validate method
func TestIMAPConfig_Validate(t *testing.T) {
	tests := []struct {
		name    string
		config  IMAPConfig
		wantErr error
	}{
		{
			name: "valid config with TLS",
			config: IMAPConfig{
				Host:     "imap.example.com",
				Port:     993,
				UseTLS:   true,
				Username: "user@example.com",
			},
			wantErr: nil,
		},
		{
			name: "valid config without TLS",
			config: IMAPConfig{
				Host:     "imap.example.com",
				Port:     143,
				UseTLS:   false,
				Username: "user",
			},
			wantErr: nil,
		},
		{
			name: "empty host",
			config: IMAPConfig{
				Host:     "",
				Port:     993,
				UseTLS:   true,
				Username: "user@example.com",
			},
			wantErr: ErrEmptyHost,
		},
		{
			name: "port too low",
			config: IMAPConfig{
				Host:     "imap.example.com",
				Port:     0,
				UseTLS:   true,
				Username: "user@example.com",
			},
			wantErr: ErrInvalidPort,
		},
		{
			name: "port too high",
			config: IMAPConfig{
				Host:     "imap.example.com",
				Port:     65536, // Max is 65535
				UseTLS:   true,
				Username: "user@example.com",
			},
			wantErr: ErrInvalidPort,
		},
		{
			name: "negative port",
			config: IMAPConfig{
				Host:     "imap.example.com",
				Port:     -1,
				UseTLS:   true,
				Username: "user@example.com",
			},
			wantErr: ErrInvalidPort,
		},
		{
			name: "empty username",
			config: IMAPConfig{
				Host:     "imap.example.com",
				Port:     993,
				UseTLS:   true,
				Username: "",
			},
			wantErr: ErrEmptyUsername,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.config.Validate()

			if tt.wantErr != nil {
				require.Error(t, err)
				assert.ErrorIs(t, err, tt.wantErr)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

// TestIMAPConfig_Address tests the Address method
func TestIMAPConfig_Address(t *testing.T) {
	tests := []struct {
		name   string
		config IMAPConfig
		want   string
	}{
		{
			name: "standard TLS port",
			config: IMAPConfig{
				Host: "imap.gmail.com",
				Port: 993,
			},
			want: "imap.gmail.com:993",
		},
		{
			name: "standard STARTTLS port",
			config: IMAPConfig{
				Host: "imap.example.com",
				Port: 143,
			},
			want: "imap.example.com:143",
		},
		{
			name: "custom port",
			config: IMAPConfig{
				Host: "localhost",
				Port: 8993,
			},
			want: "localhost:8993",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.config.Address()
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestIMAPConfig_IsSecure tests the IsSecure method
func TestIMAPConfig_IsSecure(t *testing.T) {
	tests := []struct {
		name   string
		config IMAPConfig
		want   bool
	}{
		{
			name: "TLS enabled",
			config: IMAPConfig{
				UseTLS: true,
			},
			want: true,
		},
		{
			name: "TLS disabled",
			config: IMAPConfig{
				UseTLS: false,
			},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.config.IsSecure()
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestNewIMAPConfig tests the NewIMAPConfig constructor
func TestNewIMAPConfig(t *testing.T) {
	tests := []struct {
		name     string
		host     string
		port     int
		useTLS   bool
		username string
		wantErr  error
	}{
		{
			name:     "valid config",
			host:     "imap.example.com",
			port:     993,
			useTLS:   true,
			username: "user@example.com",
			wantErr:  nil,
		},
		{
			name:     "invalid config - empty host",
			host:     "",
			port:     993,
			useTLS:   true,
			username: "user@example.com",
			wantErr:  ErrEmptyHost,
		},
		{
			name:     "invalid config - invalid port",
			host:     "imap.example.com",
			port:     0,
			useTLS:   true,
			username: "user@example.com",
			wantErr:  ErrInvalidPort,
		},
		{
			name:     "invalid config - empty username",
			host:     "imap.example.com",
			port:     993,
			useTLS:   true,
			username: "",
			wantErr:  ErrEmptyUsername,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config, err := NewIMAPConfig(tt.host, tt.port, tt.useTLS, tt.username)

			if tt.wantErr != nil {
				require.Error(t, err)
				assert.ErrorIs(t, err, tt.wantErr)
				assert.Nil(t, config, "config should be nil when error occurs")
			} else {
				require.NoError(t, err)
				require.NotNil(t, config)
				assert.Equal(t, tt.host, config.Host)
				assert.Equal(t, tt.port, config.Port)
				assert.Equal(t, tt.useTLS, config.UseTLS)
				assert.Equal(t, tt.username, config.Username)
			}
		})
	}
}

// TestNewGmailConfig tests the Gmail-specific factory
func TestNewGmailConfig(t *testing.T) {
	email := "user@gmail.com"
	config := NewGmailConfig(email)

	require.NotNil(t, config)
	assert.Equal(t, "imap.gmail.com", config.Host)
	assert.Equal(t, 993, config.Port)
	assert.True(t, config.UseTLS)
	assert.Equal(t, email, config.Username)
}

// TestNewOutlookConfig tests the Outlook-specific factory
func TestNewOutlookConfig(t *testing.T) {
	email := "user@outlook.com"
	config := NewOutlookConfig(email)

	require.NotNil(t, config)
	assert.Equal(t, "outlook.office365.com", config.Host)
	assert.Equal(t, 993, config.Port)
	assert.True(t, config.UseTLS)
	assert.Equal(t, email, config.Username)
}

// TestNewYahooConfig tests the Yahoo-specific factory
func TestNewYahooConfig(t *testing.T) {
	email := "user@yahoo.com"
	config := NewYahooConfig(email)

	require.NotNil(t, config)
	assert.Equal(t, "imap.mail.yahoo.com", config.Host)
	assert.Equal(t, 993, config.Port)
	assert.True(t, config.UseTLS)
	assert.Equal(t, email, config.Username)
}

// TestNewZohoConfig tests the Zoho-specific factory
func TestNewZohoConfig(t *testing.T) {
	email := "user@zoho.com"
	config := NewZohoConfig(email)

	require.NotNil(t, config)
	assert.Equal(t, "imap.zoho.com", config.Host)
	assert.Equal(t, 993, config.Port)
	assert.True(t, config.UseTLS)
	assert.Equal(t, email, config.Username)
}

// TestProviderConfigs_AreValid tests that all provider configs are valid
// This ensures our hardcoded provider configurations don't have validation errors
func TestProviderConfigs_AreValid(t *testing.T) {
	providers := []struct {
		name   string
		config *IMAPConfig
	}{
		{"Gmail", NewGmailConfig("user@gmail.com")},
		{"Outlook", NewOutlookConfig("user@outlook.com")},
		{"Yahoo", NewYahooConfig("user@yahoo.com")},
		{"Zoho", NewZohoConfig("user@zoho.com")},
	}

	for _, p := range providers {
		t.Run(p.name, func(t *testing.T) {
			err := p.config.Validate()
			assert.NoError(t, err, "%s config should be valid", p.name)
		})
	}
}
