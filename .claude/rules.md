# Go Project Rules

## Learning Mode - IMPORTANT
This project is for learning Go through hands-on practice. When writing code or making changes:
- ALWAYS add detailed inline comments explaining what the code does and WHY
- Explain Go-specific concepts, idioms, and patterns when you use them
- After writing code, provide a brief explanation of key Go features or patterns used
- Point out common Go gotchas or best practices relevant to the code
- When multiple approaches exist, explain why you chose one over another
- Include comments that help understand Go's unique features (defer, goroutines, channels, interfaces, etc.)
- Link concepts to Go's philosophy (simplicity, explicit error handling, composition, etc.)
- Be patient and educational - assume the user is learning

## Code Style & Formatting
- Follow standard Go formatting conventions (gofmt, goimports)
- Use meaningful variable and function names following Go conventions (camelCase for private, PascalCase for public)
- Keep functions small and focused on a single responsibility
- Group related functionality into packages with clear boundaries
- Prefer composition over inheritance
- Use interfaces to define behavior, not concrete types

## Error Handling
- Always check and handle errors explicitly; never ignore them
- Return errors as the last return value
- Use custom error types when additional context is needed
- Wrap errors with context using fmt.Errorf with %w verb
- Use early returns to handle error cases first

## Testing - Test-Driven Development (TDD) REQUIRED

### TDD Workflow - MANDATORY
**ALWAYS write tests BEFORE implementation code:**
1. Write the test first (it will fail - red)
2. Write minimal code to make it pass (green)
3. Refactor if needed
4. Repeat

**Exception:** When adding tests to existing code (retroactive testing), clearly note this

### Test Guidelines
- Write table-driven tests for functions with multiple test cases
- Place tests in *_test.go files (same package, e.g., `account_test.go`)
- Aim for meaningful test coverage, especially for:
  - Domain logic (validation, business rules)
  - Error cases
  - Edge cases
- Use t.Helper() for test helper functions
- Name test functions TestXxx or BenchmarkXxx
- Use testify/assert and testify/require for cleaner assertions
  - Use `assert` for non-critical checks (test continues)
  - Use `require` for critical checks (test stops if fails)

### Test Structure
- **Arrange**: Set up test data
- **Act**: Execute the code under test
- **Assert**: Verify the results

### What to Test
- Domain entities: validation, business methods
- Value objects: creation, validation
- Repository interfaces: mock implementations
- Error handling: all error paths
- Don't test: external libraries, trivial getters/setters

## Documentation

### Code Documentation
- Document all exported functions, types, constants, and variables
- Start comments with the name of the thing being documented
- Keep comments concise but informative
- Use complete sentences in documentation
- Add package-level documentation in doc.go when needed

### Project Documentation (docs/ folder)
- Document each domain in `docs/domains/<domain>.md`
- Use a combination of reference and design documentation:
  - **Overview**: Brief description and architecture
  - **Components**: API reference (fields, methods) without verbose explanations
  - **Design Decisions**: Key architectural choices and rationale
  - **Security Considerations**: Security-related design choices
  - **Integration Points**: How components interact with other parts of the system
- Keep documentation concise and focused
- Avoid redundant information (database schemas, lengthy examples, pattern tutorials)
- Update documentation when domain changes significantly

### README.md (root)
- Maintain README.md in project root with table of contents to all docs
- Update README.md when new documentation is added
- Keep README focused: project overview, getting started, documentation links

## Project Structure
- Follow standard Go project layout
- Keep cmd/ for application entry points
- Keep pkg/ for reusable library code
- Keep internal/ for private application code
- Use go.mod for dependency management

## Concurrency
- Use goroutines and channels for concurrent operations
- Avoid shared memory; prefer communicating by sharing
- Use sync primitives (Mutex, RWMutex) only when necessary
- Always clean up goroutines to prevent leaks
- Use context.Context for cancellation and timeouts

## Dependencies
- Keep dependencies minimal and well-vetted
- Pin dependency versions in go.mod
- Prefer standard library when possible
- Run go mod tidy after adding/removing dependencies

## Performance
- Profile before optimizing
- Use sync.Pool for frequently allocated objects
- Prefer value types over pointers when appropriate
- Be mindful of allocations in hot paths
- Use buffered channels when appropriate

## Security
- Validate and sanitize all external input
- Use crypto/rand for cryptographic randomness
- Handle sensitive data carefully (avoid logging secrets)
- Follow principle of least privilege

## Git Commits
All commits MUST follow this format: `<type>(<domain>): <message>`

### Commit Format Rules
- **Type** - Must be one of:
  - `fix` - Bug fixes
  - `hotfix` - Critical/urgent bug fixes
  - `feat` - New features
  - `cleanup` - Code cleanup/refactoring for cleanliness
  - `docs` - Documentation changes
  - `chore` - Maintenance tasks
  - `misc` - Miscellaneous changes
  - `build` - Build system changes
  - `ci` - CI/CD changes
  - `style` - Code style/formatting changes
  - `refactor` - Code refactoring
  - `perf` - Performance improvements
  - `test` - Test additions/modifications

- **Domain** - The area of the codebase affected (e.g., docker, imap, websocket, db, config)

- **Message** - Must:
  - Start with uppercase letter
  - Be short and descriptive
  - Be semantic (describe what and why, not how)

### Examples
- `feat(docker): Add multi-stage Dockerfile for minimal image`
- `fix(websocket): Handle client disconnection gracefully`
- `chore(deps): Update Go dependencies`
- `docs(readme): Add setup instructions`

### Additional Rules
- Keep commits focused and atomic (one logical change per commit)
- Run tests before committing (when tests exist)
- **NEVER add Co-Authored-By or any Claude attribution in commit messages**
- The git user is the sole author of all commits

---

# Project-Specific Rules: go-idler

## Project Overview
go-idler is a Linux daemon that monitors multiple email accounts simultaneously using IMAP IDLE and broadcasts incoming emails in real-time via WebSockets. Email accounts are dynamically managed based on their active/inactive status from a pluggable repository (SQLite for standalone mode, HTTP API for integration mode).

## Architecture - SOLID Principles Required
Use **Clean/Hexagonal Architecture** to respect SOLID principles:

### Directory Structure
```
go-idler/
├── cmd/idler/           # Application entry point
├── internal/
│   ├── domain/          # Business logic, entities, interfaces (S, I, D)
│   ├── service/         # Business logic implementation (S, O)
│   ├── repository/      # Repository implementations (S, I, D)
│   │   ├── sqlite/      # SQLite implementation (primary)
│   │   ├── api/         # HTTP API implementation (future)
│   │   └── factory.go   # Creates repository based on config
│   ├── imap/            # IMAP client implementation (S, I, D)
│   ├── websocket/       # WebSocket server implementation (S, I, D)
│   └── config/          # Configuration loading
└── pkg/                 # Reusable packages (if any)
```

### SOLID Application
- **S (Single Responsibility)**: Each package/type has one reason to change
  - Separate IMAP logic, WebSocket logic, DB logic, business rules
- **O (Open/Closed)**: Use interfaces for extensibility
  - Define repository interfaces in domain, implement in repository package
- **L (Liskov Substitution)**: Interfaces must be properly implemented
  - All implementations must fulfill interface contracts completely
- **I (Interface Segregation)**: Small, focused interfaces
  - Don't create large "God interfaces" - break them down
- **D (Dependency Inversion)**: Depend on abstractions (interfaces)
  - domain defines interfaces, infrastructure implements them
  - Use dependency injection (constructor injection preferred)

## Recommended Libraries

### IMAP Client
- **emersion/go-imap** (v1 or v2) - Well-maintained IMAP library
- **emersion/go-imap-idle** - IMAP IDLE extension support

### WebSocket
- **gorilla/websocket** - Battle-tested WebSocket implementation
- OR **nhooyr.io/websocket** - Modern, simpler alternative

### Database (SQLite)
- **modernc.org/sqlite** - Pure Go SQLite driver (no CGO, recommended)
- OR **github.com/mattn/go-sqlite3** - Standard SQLite driver (requires CGO)
- **golang-migrate/migrate** - Database migrations

### HTTP Client (for API repository)
- **net/http** - Standard library (sufficient for basic API calls)
- OR **github.com/go-resty/resty/v2** - Enhanced HTTP client with retries

### Configuration
- **spf13/viper** - Config file + env vars + flags support
- **spf13/cobra** - CLI framework (for flags and commands)

### Other Essentials
- **golang.org/x/sync/errgroup** - Coordinated goroutine management
- **sirupsen/logrus** or **uber-go/zap** - Structured logging
- **prometheus/client_golang** - Metrics (optional but recommended)

## Configuration Management
- **Config file**: YAML format (config.yaml) for non-sensitive settings
  - Repository type (sqlite or api)
  - WebSocket host/port, log level
  - SQLite database path
  - API base URL
- **Environment variables**: Sensitive data (API tokens, encryption keys)
- **CLI flags**: Overrides for testing (--config, --log-level, --repository-type)
- Use Viper to merge all sources with proper precedence

### Repository Configuration
```yaml
repository:
  type: sqlite  # or "api"

  sqlite:
    path: ./data/accounts.db
    migrations_path: ./migrations

  api:
    base_url: https://example.com/api/v1
    timeout: 30s
    retry_attempts: 3
```

## Repository Implementations

### SQLite Repository (Primary - Current Implementation)
- **Schema**: accounts table with all account configuration
  - Use INTEGER for booleans and timestamps (SQLite convention)
  - Encrypt sensitive fields (passwords, OAuth2 tokens)
- **Migrations**: Use golang-migrate for schema versioning
- **Concurrency**: SQLite handles concurrent reads, serialize writes
- **Watch for changes**: Poll database periodically (every 30-60 seconds)
- **File location**: Configurable path, default ./data/accounts.db
- **Full CRUD**: Create, Read, Update, Delete operations

### API Repository (Future - Not Yet Implemented)
- **Read-only**: External system manages accounts, go-idler only fetches them
- **Authentication**: Bearer token via Authorization header
- **Endpoints**:
  - GET /accounts - List all accounts
  - GET /accounts/active - List active accounts (optional, can filter client-side)
  - GET /accounts/{uuid} - Get specific account by UUID
- **Error handling**: Map HTTP status codes to repository errors (404 → ErrAccountNotFound)
- **Retries**: Exponential backoff for transient failures (5xx errors)
- **Watch for changes**: Poll API periodically (configurable interval)
- **Unsupported operations**: Create/Update/Delete return error indicating read-only mode

## Concurrency Patterns (Critical for this project)
- **One goroutine per active email account** running IMAP IDLE
- **Coordinator goroutine** manages starting/stopping account watchers
- **Use context.Context** for graceful shutdown of all goroutines
- **Use errgroup.WithContext** to manage goroutine lifecycle
- **Channel-based communication** between IMAP watchers and WebSocket broadcaster
- **Proper cleanup**: Ensure all IMAP connections close on shutdown
- **Avoid goroutine leaks**: Always have a way to terminate each goroutine

## WebSocket Broadcasting
- **Authentication**: Verify clients before allowing connection (JWT or session tokens)
- **Hub pattern**: Central hub manages all connected WebSocket clients
- **Message format**: JSON with email metadata (sender, subject, datetime, account)
- **Handle disconnections gracefully**: Remove clients from broadcast list
- **Backpressure handling**: Don't block if a client is slow

## Graceful Shutdown
- **Listen for SIGTERM/SIGINT** signals
- **Use context cancellation** to stop all goroutines
- **Close IMAP connections** properly
- **Close WebSocket connections** with proper close frames
- **Close database connections** in defer
- **Use sync.WaitGroup or errgroup** to wait for cleanup

## Security Considerations
- **Encrypt IMAP passwords** in database (use encryption at rest)
- **Use TLS for IMAP** connections (required)
- **Validate WebSocket authentication** on every connection
- **Rate limiting**: Prevent abuse of WebSocket connections
- **No password logging**: Never log IMAP credentials
- **Secure config file permissions**: Restrict access to config files

## Docker & Docker Compose - REQUIRED
All services must run in Docker containers orchestrated by Docker Compose to isolate dependencies.

### Container Setup
- **Multi-stage Dockerfile** for the Go application:
  - Stage 1 (builder): Build the Go binary (use golang:1.21-alpine or later)
  - Stage 2 (runtime): Minimal image (alpine:latest) with just the binary
  - Keep final image size small
- **No external database container**: SQLite runs embedded in the app
- **Optional**: SQLite browser container for database management during dev

### Docker Compose Structure
```yaml
services:
  app:         # go-idler application (includes embedded SQLite)
```

### Compose Configuration
- **Volumes**:
  - Persist SQLite database file (bind mount or named volume)
  - Mount config files as read-only
  - Optional: Mount data directory for SQLite and logs
- **Environment variables**: Use .env file (gitignored) for sensitive data (API tokens, encryption keys)
- **Health checks**: Implement for app container (HTTP health endpoint)
- **Restart policies**: `restart: unless-stopped` for production-like behavior
- **Port mapping**: Expose WebSocket port from app container

### Dockerfile Best Practices
- **Use .dockerignore**: Exclude .git, .idea, *.md, etc.
- **Leverage build cache**: Order layers from least to most frequently changing
- **Copy go.mod and go.sum first**: Download dependencies before copying code
- **Run as non-root user**: Create and use unprivileged user in final stage
- **Add health check**: Use HEALTHCHECK instruction for app container
- **Set proper signals**: Use ENTRYPOINT for proper signal handling (SIGTERM)

### Development Workflow
- **Local development**: `docker compose up --build` to start the service
- **Hot reload (optional)**: Use air or CompileDaemon for auto-rebuild in dev
- **Logs**: `docker compose logs -f app` to follow application logs
- **Database access**: SQLite file accessible via volume mount, use SQLite browser or CLI
- **Migrations**: Run automatically on application startup

### Production Considerations
- **Repository type**: Choose SQLite (standalone) or API (integration) via config
- **Resource limits**: Set CPU/memory limits in compose file
- **Secrets management**: Use Docker secrets or external secret management for API tokens
- **Supervisor integration**: Docker handles process management (Supervisor optional/not needed)
- **SQLite backups**: Regular backups of database file if using SQLite mode

## Development Workflow
- **Primary method**: Use Docker Compose for all development and testing
- **Database migrations**: Run automatically on application startup
- **Environment-based config**: Use .env file for sensitive values (API tokens)
- **Direct Go execution**: Requires Go installed locally, useful for quick testing

## Key Learning Areas for This Project
This project is excellent for learning:
- **Goroutines and channels** (core to the architecture)
- **Context management** (cancellation, timeouts)
- **Interface design** (SOLID principles, repository pattern)
- **Dependency injection** (clean architecture)
- **Error handling patterns** (wrapping, custom errors)
- **Graceful shutdown** (signal handling)
- **Real-time communication** (WebSockets)
- **Database integration** (SQLite, migrations, embedded databases)
- **HTTP clients** (API integration, retries, authentication)
- **Configuration management** (multi-source config)
- **Docker and containerization** (multi-stage builds, volume management)
- **Pluggable architectures** (multiple repository implementations)
