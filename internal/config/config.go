package config

import (
	"errors"
	"time"
)

// Config represents the complete application configuration
// It combines settings from config files, environment variables, and CLI flags
type Config struct {
	// Repository configuration for account storage
	Repository RepositoryConfig `mapstructure:"repository"`

	// WebSocket server configuration
	WebSocket WebSocketConfig `mapstructure:"websocket"`

	// Logging configuration
	Log LogConfig `mapstructure:"log"`

	// App is the application-level configuration
	App AppConfig `mapstructure:"app"`
}

// RepositoryConfig configures how accounts are stored/fetched
type RepositoryConfig struct {
	// Type determines which repository implementation to use
	// Valid values: "sqlite", "api"
	Type string `mapstructure:"type"`

	// SQLite configuration (used when Type is "sqlite")
	SQLite SQLiteConfig `mapstructure:"sqlite"`

	// API configuration (used when Type is "api")
	API APIConfig `mapstructure:"api"`
}

// SQLiteConfig configures the SQLite repository
type SQLiteConfig struct {
	// Path to the SQLite database file
	// Example: "./data/accounts.db" or "/app/data/accounts.db"
	Path string `mapstructure:"path"`

	// MigrationsPath is the path to SQL migration files
	// Optional: If empty, migrations are embedded in the binary
	MigrationsPath string `mapstructure:"migrations_path"`
}

// APIConfig configures the HTTP API repository
type APIConfig struct {
	// BaseURL is the base URL of the API
	// Example: "https://example.com/api/v1"
	BaseURL string `mapstructure:"base_url"`

	// Token is the Bearer token for authentication
	// This should be loaded from environment variables, not config file
	Token string `mapstructure:"token"`

	// Timeout for HTTP requests
	// Default: 30 seconds
	Timeout time.Duration `mapstructure:"timeout"`

	// RetryAttempts is the number of retry attempts for failed requests
	// Default: 3
	RetryAttempts int `mapstructure:"retry_attempts"`
}

// WebSocketConfig configures the WebSocket server
type WebSocketConfig struct {
	// Host to bind the WebSocket server to
	// Default: "0.0.0.0" (all interfaces)
	Host string `mapstructure:"host"`

	// Port to listen on
	// Default: 8080
	Port int `mapstructure:"port"`

	// ReadTimeout for WebSocket connections
	// Default: 60 seconds
	ReadTimeout time.Duration `mapstructure:"read_timeout"`

	// WriteTimeout for WebSocket connections
	// Default: 10 seconds
	WriteTimeout time.Duration `mapstructure:"write_timeout"`
}

// LogConfig configures logging
type LogConfig struct {
	// Level is the log level
	// Valid values: "debug", "info", "warn", "error"
	// Default: "info"
	Level string `mapstructure:"level"`

	// Format is the log format
	// Valid values: "json", "text"
	// Default: "text"
	Format string `mapstructure:"format"`
}

// AppConfig contains application-level settings
type AppConfig struct {
	// Name of the application
	Name string `mapstructure:"name"`

	// Version of the application
	Version string `mapstructure:"version"`

	// Environment (dev, staging, production)
	Environment string `mapstructure:"environment"`
}

// Validation errors
var (
	ErrInvalidRepositoryType = errors.New("invalid repository type: must be 'sqlite' or 'api'")
	ErrEmptySQLitePath       = errors.New("SQLite path cannot be empty")
	ErrEmptyAPIBaseURL       = errors.New("API base URL cannot be empty")
	ErrEmptyAPIToken         = errors.New("API token cannot be empty")
	ErrInvalidWebSocketPort  = errors.New("WebSocket port must be between 1 and 65535")
	ErrInvalidLogLevel       = errors.New("log level must be one of: debug, info, warn, error")
)

// Validate checks if the configuration is valid
// This enforces business rules and ensures required fields are set
func (c *Config) Validate() error {
	// Validate repository configuration
	if err := c.Repository.Validate(); err != nil {
		return err
	}

	// Validate WebSocket configuration
	if err := c.WebSocket.Validate(); err != nil {
		return err
	}

	// Validate log configuration
	if err := c.Log.Validate(); err != nil {
		return err
	}

	return nil
}

// Validate checks if repository configuration is valid
func (r *RepositoryConfig) Validate() error {
	// Check repository type
	if r.Type != "sqlite" && r.Type != "api" {
		return ErrInvalidRepositoryType
	}

	// Validate based on type
	switch r.Type {
	case "sqlite":
		if r.SQLite.Path == "" {
			return ErrEmptySQLitePath
		}

	case "api":
		if r.API.BaseURL == "" {
			return ErrEmptyAPIBaseURL
		}
		if r.API.Token == "" {
			return ErrEmptyAPIToken
		}
	}

	return nil
}

// Validate checks if WebSocket configuration is valid
func (w *WebSocketConfig) Validate() error {
	// Validate port range
	if w.Port < 1 || w.Port > 65535 {
		return ErrInvalidWebSocketPort
	}

	return nil
}

// Validate checks if log configuration is valid
func (l *LogConfig) Validate() error {
	// Validate log level
	validLevels := map[string]bool{
		"debug": true,
		"info":  true,
		"warn":  true,
		"error": true,
	}

	if !validLevels[l.Level] {
		return ErrInvalidLogLevel
	}

	return nil
}

// SetDefaults sets default values for configuration
// This is called before loading from files/env vars
func (c *Config) SetDefaults() {
	// Repository defaults
	if c.Repository.Type == "" {
		c.Repository.Type = "sqlite"
	}

	if c.Repository.SQLite.Path == "" {
		c.Repository.SQLite.Path = "./data/accounts.db"
	}

	if c.Repository.SQLite.MigrationsPath == "" {
		c.Repository.SQLite.MigrationsPath = "./migrations"
	}

	if c.Repository.API.Timeout == 0 {
		c.Repository.API.Timeout = 30 * time.Second
	}

	if c.Repository.API.RetryAttempts == 0 {
		c.Repository.API.RetryAttempts = 3
	}

	// WebSocket defaults
	if c.WebSocket.Host == "" {
		c.WebSocket.Host = "0.0.0.0"
	}

	if c.WebSocket.Port == 0 {
		c.WebSocket.Port = 8080
	}

	if c.WebSocket.ReadTimeout == 0 {
		c.WebSocket.ReadTimeout = 60 * time.Second
	}

	if c.WebSocket.WriteTimeout == 0 {
		c.WebSocket.WriteTimeout = 10 * time.Second
	}

	// Log defaults
	if c.Log.Level == "" {
		c.Log.Level = "info"
	}

	if c.Log.Format == "" {
		c.Log.Format = "text"
	}

	// App defaults
	if c.App.Name == "" {
		c.App.Name = "go-idler"
	}

	if c.App.Version == "" {
		c.App.Version = "dev"
	}

	if c.App.Environment == "" {
		c.App.Environment = "development"
	}
}
