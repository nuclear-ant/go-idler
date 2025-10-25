# go-idler Constitution

## Core Principles

### I. Clean Architecture
Go-idler follows domain-driven design with clear separation of concerns:
- **Domain Layer**: Pure business logic (entities, value objects, interfaces)
- **Infrastructure Layer**: Implementation details (SQLite, Redis, IMAP)
- **Service Layer**: Orchestration and coordination
- **CLI Layer**: User interface and commands

All dependencies point inward. Domain knows nothing about infrastructure.

### II. Documentation Mandatory
Every feature, package, and domain must be documented:
- **Concise**: Semantic and to the point
- **No Duplication**: Reference source files, never duplicate code/queries
- **Cross-Referenced**: Bidirectional links between related docs
- **Updated**: Documentation changes committed with code changes
- **Guidelines**: Follow `docs/DOCUMENTATION_GUIDELINES.md`

See: Documentation is not optional. PRs without docs are rejected.

### III. Test Strategy
Testing approach balances pragmatism with quality:
- **Unit Tests**: Core business logic and algorithms
- **Integration Tests**: IMAP connections, database operations
- **Manual Tests**: Real email accounts for E2E validation
- **Retroactive Tests Allowed**: Document with `NOTE: Retroactive tests`

TDD preferred but not enforced. Tests validate existing behavior when code-first approach used.

### IV. Goroutines Over Processes
Concurrency model prioritizes simplicity:
- **Goroutines First**: Lightweight, shared memory, channel communication
- **Processes Only When**: Strict isolation required (not typical)
- **No Polling**: Use event-driven patterns (signals, pub/sub)
- **Resource Efficient**: Minimize memory overhead

Example: IMAP watchers use goroutines (2-8 KB each), not subprocesses (5-10 MB each).

### V. Database Agnostic Design
Repository pattern enables multiple backends:
- **Interface-Based**: Domain defines `Repository` interface
- **Multiple Implementations**: SQLite (now), Redis (future)
- **Optional Features**: e.g., `SubscribeToChanges()` returns error if unsupported
- **Transparent**: Services work with any repository implementation

Example: SQLite uses SIGHUP, Redis will use pub/sub, both work through same interface.

## Development Standards

### Code Quality
- **Go Idioms**: Follow effective Go patterns
- **Error Handling**: Wrap errors with context (`fmt.Errorf("context: %w", err)`)
- **Logging**: Structured logging with prefixes `[Component]`
- **Comments**: Why, not what. Code shows what, comments explain why
- **Naming**: Clear, descriptive, no abbreviations unless standard (UUID, IMAP, HTTP)

### Security
- **Credential Encryption**: AES-256-GCM for passwords/tokens
- **No Secrets in Logs**: Use UUID for identification, never log credentials
- **Environment Variables**: Sensitive config via `.env` file
- **Base64 Keys**: Support base64-encoded encryption keys from openssl

### Performance
- **Hot Reload**: Configuration changes without process restart
- **Zero Downtime**: Unchanged watchers stay connected during reload
- **Exponential Backoff**: Connection retries with 1s → 60s cap
- **Buffered Channels**: Prevent blocking, drop messages if full

## Technology Stack

### Current
- **Language**: Go 1.21+
- **Database**: SQLite with WAL mode
- **Storage**: Encrypted credentials (AES-256-GCM)
- **IMAP**: github.com/emersion/go-imap/v2
- **CLI**: github.com/spf13/cobra
- **Config**: github.com/spf13/viper
- **IPC**: Unix signals (SIGHUP)

### Future
- **Database**: Redis (optional, pub/sub for multi-daemon)
- **Broadcasting**: WebSocket for real-time client notifications
- **Authentication**: OAuth2 token refresh automation

### Explicitly Avoided
- **Polling**: Use signals or pub/sub instead
- **Subprocesses**: Goroutines sufficient for current scale
- **Complex ORM**: Direct SQL with builder pattern when needed
- **Microservices**: Monolithic daemon appropriate for use case

## Workflow

### Feature Development
1. **Specification**: Create spec in `.specify/specs/feature-name/`
   - `spec.md` - WHAT: User stories, requirements (technology-agnostic)
   - `plan.md` - HOW: Architecture, components, design decisions
   - `tasks.md` - DO: Implementation checklist with phases

2. **Implementation**: Follow task breakdown
   - One task at a time
   - Test as you go
   - Document as you go

3. **Review**: Self-review before commit
   - Code quality check
   - Documentation updated
   - Tests passing
   - No sensitive data in logs

4. **Commit**: Semantic commit messages
   - Format: `type(scope): description`
   - Types: feat, fix, docs, test, refactor, chore
   - Reference issues/specs if applicable

### CLI Commands

All CLI commands follow patterns:
- **Interactive Prompts**: Use `bufio.Reader` for user input
- **Validation**: Validate all input before database changes
- **Feedback**: Clear success/error messages
- **Reload Notification**: Send SIGHUP after database modifications
- **Graceful Degradation**: Handle daemon-not-running scenario
- **Flags**: Support `--config` for config file path

Example structure:
```go
func runCommand(cmd *cobra.Command, args []string) {
    // 1. Load config and repo
    // 2. Interactive prompts with validation
    // 3. Perform operation
    // 4. Provide feedback
    // 5. Notify daemon (SIGHUP)
}
```

## Constraints

### No Breaking Changes Without Migration
- Database schema changes require migration files
- Config structure changes require backward compatibility
- Repository interface additions must be optional (return error if unsupported)
- CLI flag deprecation requires 2-version notice period

### No External Dependencies Without Justification
- Evaluate stdlib first
- Prefer well-maintained libraries (active, popular)
- Avoid dependencies with complex transitive deps
- Document why each external dependency is needed

### No Feature Creep
- Start with MVP (Minimum Viable Product)
- Implement P1 user stories first
- P2/P3 stories only after P1 complete and tested
- YAGNI (You Ain't Gonna Need It) principle enforced

## Governance

This constitution supersedes all other development practices. Changes require:
1. Documentation of rationale
2. Update of affected specs/docs
3. Migration plan if breaking change
4. Commit with clear amendment description

All PRs must verify compliance:
- [ ] Code follows architecture principles
- [ ] Documentation updated
- [ ] Tests appropriate for change
- [ ] No sensitive data in logs
- [ ] Performance acceptable (no unnecessary overhead)
- [ ] Error handling with context

**Version**: 1.0.0
**Ratified**: 2025-10-25
**Last Amended**: 2025-10-25
