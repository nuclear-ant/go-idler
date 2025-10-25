package config

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestConfig_SetDefaults tests that default values are set correctly
func TestConfig_SetDefaults(t *testing.T) {
	// Arrange
	cfg := &Config{}

	// Act
	cfg.SetDefaults()

	// Assert
	// Repository defaults
	assert.Equal(t, "sqlite", cfg.Repository.Type)
	assert.Equal(t, "./data/accounts.db", cfg.Repository.SQLite.Path)
	assert.Equal(t, "./migrations", cfg.Repository.SQLite.MigrationsPath)
	assert.Equal(t, 30*time.Second, cfg.Repository.API.Timeout)
	assert.Equal(t, 3, cfg.Repository.API.RetryAttempts)

	// WebSocket defaults
	assert.Equal(t, "0.0.0.0", cfg.WebSocket.Host)
	assert.Equal(t, 8080, cfg.WebSocket.Port)
	assert.Equal(t, 60*time.Second, cfg.WebSocket.ReadTimeout)
	assert.Equal(t, 10*time.Second, cfg.WebSocket.WriteTimeout)

	// Log defaults
	assert.Equal(t, "info", cfg.Log.Level)
	assert.Equal(t, "text", cfg.Log.Format)

	// App defaults
	assert.Equal(t, "go-idler", cfg.App.Name)
	assert.Equal(t, "dev", cfg.App.Version)
	assert.Equal(t, "development", cfg.App.Environment)
}

// TestRepositoryConfig_Validate tests repository configuration validation
func TestRepositoryConfig_Validate(t *testing.T) {
	tests := []struct {
		name    string
		config  RepositoryConfig
		wantErr error
	}{
		{
			name: "valid sqlite config",
			config: RepositoryConfig{
				Type: "sqlite",
				SQLite: SQLiteConfig{
					Path: "/app/data/accounts.db",
				},
			},
			wantErr: nil,
		},
		{
			name: "valid api config",
			config: RepositoryConfig{
				Type: "api",
				API: APIConfig{
					BaseURL: "https://example.com/api",
					Token:   "test-token",
				},
			},
			wantErr: nil,
		},
		{
			name: "invalid repository type",
			config: RepositoryConfig{
				Type: "invalid",
			},
			wantErr: ErrInvalidRepositoryType,
		},
		{
			name: "sqlite with empty path",
			config: RepositoryConfig{
				Type: "sqlite",
				SQLite: SQLiteConfig{
					Path: "",
				},
			},
			wantErr: ErrEmptySQLitePath,
		},
		{
			name: "api with empty base URL",
			config: RepositoryConfig{
				Type: "api",
				API: APIConfig{
					BaseURL: "",
					Token:   "test-token",
				},
			},
			wantErr: ErrEmptyAPIBaseURL,
		},
		{
			name: "api with empty token",
			config: RepositoryConfig{
				Type: "api",
				API: APIConfig{
					BaseURL: "https://example.com/api",
					Token:   "",
				},
			},
			wantErr: ErrEmptyAPIToken,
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

// TestWebSocketConfig_Validate tests WebSocket configuration validation
func TestWebSocketConfig_Validate(t *testing.T) {
	tests := []struct {
		name    string
		config  WebSocketConfig
		wantErr error
	}{
		{
			name: "valid port",
			config: WebSocketConfig{
				Port: 8080,
			},
			wantErr: nil,
		},
		{
			name: "port too low",
			config: WebSocketConfig{
				Port: 0,
			},
			wantErr: ErrInvalidWebSocketPort,
		},
		{
			name: "port too high",
			config: WebSocketConfig{
				Port: 65536,
			},
			wantErr: ErrInvalidWebSocketPort,
		},
		{
			name: "negative port",
			config: WebSocketConfig{
				Port: -1,
			},
			wantErr: ErrInvalidWebSocketPort,
		},
		{
			name: "max valid port",
			config: WebSocketConfig{
				Port: 65535,
			},
			wantErr: nil,
		},
		{
			name: "min valid port",
			config: WebSocketConfig{
				Port: 1,
			},
			wantErr: nil,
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

// TestLogConfig_Validate tests log configuration validation
func TestLogConfig_Validate(t *testing.T) {
	tests := []struct {
		name    string
		config  LogConfig
		wantErr error
	}{
		{
			name: "valid debug level",
			config: LogConfig{
				Level: "debug",
			},
			wantErr: nil,
		},
		{
			name: "valid info level",
			config: LogConfig{
				Level: "info",
			},
			wantErr: nil,
		},
		{
			name: "valid warn level",
			config: LogConfig{
				Level: "warn",
			},
			wantErr: nil,
		},
		{
			name: "valid error level",
			config: LogConfig{
				Level: "error",
			},
			wantErr: nil,
		},
		{
			name: "invalid log level",
			config: LogConfig{
				Level: "invalid",
			},
			wantErr: ErrInvalidLogLevel,
		},
		{
			name: "empty log level",
			config: LogConfig{
				Level: "",
			},
			wantErr: ErrInvalidLogLevel,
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

// TestConfig_Validate tests full configuration validation
func TestConfig_Validate(t *testing.T) {
	tests := []struct {
		name    string
		config  Config
		wantErr bool
	}{
		{
			name: "valid sqlite config",
			config: Config{
				Repository: RepositoryConfig{
					Type: "sqlite",
					SQLite: SQLiteConfig{
						Path: "./data/accounts.db",
					},
				},
				WebSocket: WebSocketConfig{
					Port: 8080,
				},
				Log: LogConfig{
					Level: "info",
				},
			},
			wantErr: false,
		},
		{
			name: "valid api config",
			config: Config{
				Repository: RepositoryConfig{
					Type: "api",
					API: APIConfig{
						BaseURL: "https://example.com/api",
						Token:   "test-token",
					},
				},
				WebSocket: WebSocketConfig{
					Port: 8080,
				},
				Log: LogConfig{
					Level: "info",
				},
			},
			wantErr: false,
		},
		{
			name: "invalid repository config",
			config: Config{
				Repository: RepositoryConfig{
					Type: "invalid",
				},
				WebSocket: WebSocketConfig{
					Port: 8080,
				},
				Log: LogConfig{
					Level: "info",
				},
			},
			wantErr: true,
		},
		{
			name: "invalid websocket config",
			config: Config{
				Repository: RepositoryConfig{
					Type: "sqlite",
					SQLite: SQLiteConfig{
						Path: "./data/accounts.db",
					},
				},
				WebSocket: WebSocketConfig{
					Port: 0, // Invalid
				},
				Log: LogConfig{
					Level: "info",
				},
			},
			wantErr: true,
		},
		{
			name: "invalid log config",
			config: Config{
				Repository: RepositoryConfig{
					Type: "sqlite",
					SQLite: SQLiteConfig{
						Path: "./data/accounts.db",
					},
				},
				WebSocket: WebSocketConfig{
					Port: 8080,
				},
				Log: LogConfig{
					Level: "invalid", // Invalid
				},
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.config.Validate()

			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

// TestConfig_Integration tests a realistic configuration scenario
func TestConfig_Integration(t *testing.T) {
	// Create a configuration with defaults
	cfg := &Config{}
	cfg.SetDefaults()

	// Override some values (simulating config file or env vars)
	cfg.Repository.Type = "sqlite"
	cfg.Repository.SQLite.Path = "/custom/path/accounts.db"
	cfg.WebSocket.Port = 9090
	cfg.Log.Level = "debug"

	// Validate
	err := cfg.Validate()
	require.NoError(t, err)

	// Check values
	assert.Equal(t, "sqlite", cfg.Repository.Type)
	assert.Equal(t, "/custom/path/accounts.db", cfg.Repository.SQLite.Path)
	assert.Equal(t, 9090, cfg.WebSocket.Port)
	assert.Equal(t, "debug", cfg.Log.Level)

	// Defaults should still be set for non-overridden values
	assert.Equal(t, "0.0.0.0", cfg.WebSocket.Host)
	assert.Equal(t, "text", cfg.Log.Format)
}
