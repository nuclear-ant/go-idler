# go-idler

A Linux daemon that monitors multiple email accounts via IMAP IDLE and broadcasts incoming emails in real-time via WebSockets.

## Documentation

### Domains
- [Account Domain](./docs/domains/account.md) - Email account management, authentication, and IMAP configuration
- [Message Domain](./docs/domains/message.md) - Email message metadata for real-time notifications

## Getting Started

### Prerequisites
- Docker and Docker Compose

### Setup

1. Copy environment template:
```bash
cp .env.example .env
```

2. Start services:
```bash
docker compose up --build
```

3. Start with development tools (Adminer):
```bash
docker compose --profile dev up --build
```

### Access Points
- Application: http://localhost:8080
- Health Check: http://localhost:8080/health
- Adminer (dev): http://localhost:8081

## Project Structure

```
go-idler/
├── cmd/idler/           # Application entry point
├── internal/
│   ├── domain/          # Business logic, entities, interfaces
│   ├── service/         # Business logic implementation
│   ├── repository/      # Database implementations
│   ├── imap/            # IMAP client implementation
│   ├── websocket/       # WebSocket server implementation
│   └── config/          # Configuration loading
├── docs/                # Project documentation
└── pkg/                 # Reusable packages
```

## License

TBD
