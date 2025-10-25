package config

import (
	"fmt"
	"strings"

	"github.com/spf13/viper"
)

// Load reads configuration from multiple sources with the following precedence:
// 1. CLI flags (highest priority)
// 2. Environment variables
// 3. Config file
// 4. Defaults (lowest priority)
//
// This function uses Viper to merge configuration from all sources
func Load(configPath string) (*Config, error) {
	// Create a new Viper instance
	// Using a dedicated instance rather than the global one for better testability
	v := viper.New()

	// Set config file path if provided
	// If not provided, Viper will search for config.yaml in default locations
	if configPath != "" {
		v.SetConfigFile(configPath)
	} else {
		// Set config name and search paths
		v.SetConfigName("config")
		v.SetConfigType("yaml")
		v.AddConfigPath(".") // Current directory
		v.AddConfigPath("./config")
		v.AddConfigPath("/etc/go-idler/")
	}

	// Read config file
	// It's okay if the file doesn't exist - we'll use defaults and env vars
	if err := v.ReadInConfig(); err != nil {
		// Only return error if it's not "file not found"
		if _, ok := err.(viper.ConfigFileNotFoundError); !ok {
			return nil, fmt.Errorf("failed to read config file: %w", err)
		}
		// Config file not found - that's okay, continue with env vars and defaults
	}

	// Setup environment variable binding
	// Environment variables take precedence over config file
	setupEnvBindings(v)

	// Create config instance and set defaults
	cfg := &Config{}
	cfg.SetDefaults()

	// Unmarshal configuration into struct
	// Viper will merge values from all sources (file, env vars, defaults)
	if err := v.Unmarshal(cfg); err != nil {
		return nil, fmt.Errorf("failed to unmarshal config: %w", err)
	}

	// Validate the final configuration
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("invalid configuration: %w", err)
	}

	return cfg, nil
}

// setupEnvBindings configures Viper to read from environment variables
// Environment variables should use the format: IDLER_SECTION_KEY
// Example: IDLER_REPOSITORY_TYPE, IDLER_WEBSOCKET_PORT
func setupEnvBindings(v *viper.Viper) {
	// Set prefix for all environment variables
	// All env vars will start with "IDLER_"
	v.SetEnvPrefix("IDLER")

	// Enable automatic environment variable binding
	v.AutomaticEnv()

	// Replace dots and dashes with underscores in env var names
	// Example: repository.type -> IDLER_REPOSITORY_TYPE
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_", "-", "_"))

	// Explicitly bind important environment variables
	// This ensures they're properly mapped even if the config file doesn't exist

	// Repository configuration
	v.BindEnv("repository.type", "IDLER_REPOSITORY_TYPE")
	v.BindEnv("repository.sqlite.path", "IDLER_SQLITE_PATH")
	v.BindEnv("repository.sqlite.migrations_path", "IDLER_SQLITE_MIGRATIONS_PATH")
	v.BindEnv("repository.api.base_url", "IDLER_API_BASE_URL")
	v.BindEnv("repository.api.token", "IDLER_API_TOKEN")
	v.BindEnv("repository.api.timeout", "IDLER_API_TIMEOUT")
	v.BindEnv("repository.api.retry_attempts", "IDLER_API_RETRY_ATTEMPTS")

	// WebSocket configuration
	v.BindEnv("websocket.host", "IDLER_WEBSOCKET_HOST")
	v.BindEnv("websocket.port", "IDLER_WEBSOCKET_PORT")
	v.BindEnv("websocket.read_timeout", "IDLER_WEBSOCKET_READ_TIMEOUT")
	v.BindEnv("websocket.write_timeout", "IDLER_WEBSOCKET_WRITE_TIMEOUT")

	// Log configuration
	v.BindEnv("log.level", "IDLER_LOG_LEVEL")
	v.BindEnv("log.format", "IDLER_LOG_FORMAT")

	// App configuration
	v.BindEnv("app.name", "IDLER_APP_NAME")
	v.BindEnv("app.version", "IDLER_APP_VERSION")
	v.BindEnv("app.environment", "IDLER_APP_ENVIRONMENT")
}

// LoadWithDefaults loads configuration with fallback to defaults if no config file exists
// This is useful for development where you might not have a config file yet
func LoadWithDefaults() (*Config, error) {
	return Load("")
}
