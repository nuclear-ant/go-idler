# go-idler

A Linux daemon that monitors multiple email accounts via IMAP IDLE and broadcasts incoming emails in real-time via WebSockets.

## Documentation

**Guidelines**: See [Documentation Guidelines](./docs/DOCUMENTATION_GUIDELINES.md) for contribution standards

### Domains
- [Account Domain](./docs/domains/account.md) - Email account management, authentication, and IMAP configuration
- [Message Domain](./docs/domains/message.md) - Email message metadata for real-time notifications

### Packages
- [IMAP Package](./docs/packages/imap.md) - IMAP IDLE monitoring, multi-account management, OAuth2 support
- [Repository Package](./docs/packages/repository.md) - SQLite storage with AES-256-GCM encryption
- [Config Package](./docs/packages/config.md) - Viper-based configuration management

## Getting Started

### Prerequisites
- Docker and Docker Compose

### Setup

1. Copy environment template:
```bash
cp .env.example .env
```

2. Start service:
```bash
docker compose up --build
```

### Access Points
- Application: http://localhost:8080
- Health Check: http://localhost:8080/health

### Repository Modes

**SQLite Mode (default - standalone):**
- Accounts stored in local SQLite database
- Full CRUD operations available
- Database file persisted in Docker volume

**API Mode (future - integration):**
- Accounts fetched from external HTTP API
- Read-only mode
- Configure `REPOSITORY_TYPE=api` in .env

## Project Structure

```
go-idler/
├── cmd/idler/           # Application entry point
├── internal/
│   ├── domain/          # Business logic, entities, interfaces
│   ├── service/         # Business logic implementation
│   ├── repository/      # Repository implementations
│   │   ├── sqlite/      # SQLite implementation (primary)
│   │   ├── api/         # HTTP API implementation (future)
│   │   └── factory.go   # Creates repository based on config
│   ├── imap/            # IMAP client implementation
│   ├── websocket/       # WebSocket server implementation
│   └── config/          # Configuration loading
├── docs/                # Project documentation
└── pkg/                 # Reusable packages
```

## License

TBD
