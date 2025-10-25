# Documentation Guidelines

## Core Principle

**Documentation is mandatory for all features, packages, and domains.**

## Writing Style

### Be Concise
- Keep docs semantic and to the point
- No redundant information
- No code/queries that already exist in source files
- Focus on "what" and "why", not "how" (code shows "how")

### Structure
1. **Overview** - What is this? Why does it exist?
2. **Key Features** - Bullet points of main capabilities
3. **Components** - Major parts and their responsibilities
4. **Configuration** - How to configure it
5. **Usage Examples** - Minimal, clear examples
6. **Integration** - How it connects to other parts
7. **Security/Performance** (if relevant) - Important considerations

### What to Include
✅ High-level architecture
✅ Component responsibilities
✅ Key interfaces and types
✅ Configuration options
✅ Usage examples (concise)
✅ Integration points
✅ Security considerations
✅ Cross-references to related docs

### What to Exclude
❌ Full SQL queries (reference migration files)
❌ Complete source code (reference source files)
❌ Implementation details visible in code
❌ Obvious information
❌ Excessive examples
❌ Step-by-step tutorials (keep examples minimal)

## Documentation Structure

```
docs/
├── domains/           # Domain entities and business logic
│   ├── account.md
│   └── message.md
├── packages/          # Implementation packages
│   ├── imap.md
│   ├── repository.md
│   └── config.md
└── DOCUMENTATION_GUIDELINES.md
```

## When to Document

### Always Document
- New domains (entities, value objects, repositories)
- New packages (implementations, services)
- Major features or changes
- Public APIs
- Security-critical components
- Configuration changes

### Update Documentation When
- Adding fields to entities
- Changing interfaces
- Modifying behavior
- Adding/removing features
- Changing configuration options
- Security implications change

## Examples

### Good (Concise)
```markdown
## Repository Interface

Implements `account.Repository` for persistent storage.

**Methods**: Create, GetByID, GetByUUID, GetByEmail, GetAll, GetActive, Update, Delete

**Implementation**: SQLite with AES-256-GCM encryption

See [Repository Package](../packages/repository.md) for details.
```

### Bad (Too Verbose)
```markdown
## Repository Interface

The repository interface is used to provide persistent storage for accounts...

**Methods**:
- Create(ctx context.Context, account *Account) (*Account, error) - This method creates a new account in the database. It takes a context and an account pointer. It returns the created account with generated ID and UUID, or an error if something went wrong. The implementation uses SQL...

[continues with excessive detail]
```

### Good (References Source)
```markdown
## Migrations

See `migrate.go` for schema details.

**Indexes**: uuid, email, active
```

### Bad (Duplicates Source)
```markdown
## Migrations

```sql
CREATE TABLE accounts (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    uuid TEXT NOT NULL UNIQUE,
    [full table definition repeated]
);
```
```

## Maintenance

- Review docs quarterly for accuracy
- Update docs in same commit as code changes
- Link related docs bidirectionally
- Keep README.md as entry point with links to detailed docs

## Enforcement

**For all pull requests**:
- [ ] New features include documentation
- [ ] Changed features have updated docs
- [ ] Documentation follows these guidelines
- [ ] Cross-references are valid
- [ ] README updated if needed
