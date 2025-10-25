# Config Package

## Overview

Application configuration management using Viper. Loads settings from config files, environment variables, and provides validation.

**Location**: `internal/config/`

## Components

### Config Structure (`config.go`)

```go
type Config struct {
    Repository RepositoryConfig
    WebSocket  WebSocketConfig
    Log        LogConfig
    App        AppConfig
}
```

#### RepositoryConfig
- `Type` - "sqlite" or "api"
- `SQLite.Path` - Database file path (default: "./data/accounts.db")
- `SQLite.MigrationsPath` - Migration files path (default: "./migrations")
- `API.BaseURL` - API endpoint (for API mode)
- `API.Token` - Bearer token (for API mode)
- `API.Timeout` - Request timeout (default: 30s)
- `API.RetryAttempts` - Retry count (default: 3)

#### WebSocketConfig
- `Host` - Bind address (default: "0.0.0.0")
- `Port` - Listen port (default: 8080)
- `ReadTimeout` - Read timeout (default: 60s)
- `WriteTimeout` - Write timeout (default: 10s)

#### LogConfig
- `Level` - "debug", "info", "warn", "error" (default: "info")
- `Format` - "json" or "text" (default: "text")

#### AppConfig
- `Name` - Application name (default: "go-idler")
- `Version` - Version string (default: "dev")
- `Environment` - "dev", "staging", "production" (default: "development")

### Loader (`loader.go`)

**Methods**:
- `Load(configPath string)` - Load and validate configuration
- `SetDefaults()` - Set default values
- `Validate()` - Validate configuration

## Usage

### Configuration File

**config.yaml**:
```yaml
repository:
  type: sqlite
  sqlite:
    path: ./data/accounts.db

websocket:
  host: 0.0.0.0
  port: 8080

log:
  level: info
  format: text
```

### Environment Variables

Override config with env vars (uppercase, prefix with app name):
```bash
export REPOSITORY_TYPE=sqlite
export REPOSITORY_SQLITE_PATH=/app/data/accounts.db
export WEBSOCKET_PORT=9090
export LOG_LEVEL=debug
```

### Loading Config

```go
import "github.com/nuclear-ant/go-idler/internal/config"

// Load from file
cfg, err := config.Load("./config.yaml")
if err != nil {
    log.Fatal(err)
}

// Use configuration
repo, err := sqlite.NewRepository(cfg.Repository.SQLite.Path, encryptionKey)
```

## Validation

**Automatic validation** on load:
- Repository type must be "sqlite" or "api"
- SQLite path required for SQLite mode
- API URL and token required for API mode
- WebSocket port: 1-65535
- Log level: debug/info/warn/error

Returns error if validation fails.

## Defaults

Applied automatically if not specified:
- Repository: SQLite at "./data/accounts.db"
- WebSocket: 0.0.0.0:8080
- Log: info level, text format
- Timeouts: 30s API, 60s WS read, 10s WS write

## Integration

Used by all packages for configuration:
- Repository selection and settings
- WebSocket server configuration (future)
- Logging setup (future)
