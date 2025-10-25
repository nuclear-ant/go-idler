# Account Domain

## Overview

The Account domain represents email accounts monitored via IMAP IDLE. It handles multi-provider authentication, IMAP connection configuration, and account lifecycle management.

**Architecture**: Entity (Account) + Value Objects (IMAPConfig, Credentials) + Repository Interface (persistence abstraction)

## Components

### Account Entity (`account.go`)

**Fields:**
- `ID` (int64) - Internal database ID, never expose publicly
- `UUID` (string) - Public identifier for APIs/logs
- `Email` (string) - Email address
- `IMAPConfig` (IMAPConfig) - IMAP connection settings
- `Folder` (string) - IMAP folder/mailbox to monitor (default: "INBOX")
- `Credentials` (Credentials) - Authentication data
- `Active` (bool) - Whether account should be monitored
- `CreatedAt`, `UpdatedAt` (time.Time) - Timestamps

**Methods:**
- `Activate()` - Mark account as active
- `Deactivate()` - Mark account as inactive
- `IsActive()` - Check active status
- `UpdateCredentials(creds)` - Update authentication
- `NeedsOAuth2Refresh()` - Check if OAuth2 tokens need refresh
- `Validate()` - Validate business rules (including folder validation)
- `GenerateUUID()` - Generate new UUID (called by repository)

**Factory Functions:**
- `NewAccount(email, imapConfig, credentials)` - Create with validation (defaults to "INBOX" folder)
- `NewAccountBuilder()` - Builder pattern for flexible construction with custom folder

### IMAPConfig Value Object (`imap_config.go`)

**Fields:**
- `Host` (string) - IMAP server hostname
- `Port` (int) - IMAP server port (993 for TLS, 143 for STARTTLS)
- `UseTLS` (bool) - Use TLS/SSL
- `Username` (string) - IMAP username

**Constants:**
- `DefaultIMAPTLSPort` = 993
- `DefaultIMAPPort` = 143

**Methods:**
- `Validate()` - Validate configuration
- `Address()` - Return "host:port"
- `IsSecure()` - Check if TLS is enabled

**Provider Factories:**
- `NewGmailConfig(email)` - Gmail configuration
- `NewOutlookConfig(email)` - Outlook/Office365 configuration
- `NewYahooConfig(email)` - Yahoo Mail configuration
- `NewZohoConfig(email)` - Zoho Mail configuration
- `NewIMAPConfig(host, port, useTLS, username)` - Custom configuration

### Credentials Value Object (`auth.go`)

**AuthType Constants:**
- `AuthTypePassword` - Legacy plain password
- `AuthTypeAppPassword` - Provider-specific app passwords (Gmail, Outlook, Yahoo)
- `AuthTypeOAuth2` - OAuth2 tokens (most secure)

**Fields:**
- `Type` (AuthType) - Authentication method
- `Password` (string) - For password-based auth
- `OAuth2AccessToken` (string) - OAuth2 access token
- `OAuth2RefreshToken` (string) - OAuth2 refresh token
- `OAuth2Expiry` (time.Time) - Token expiration
- `OAuth2TokenType` (string) - Usually "Bearer"

**Methods:**
- `Validate()` - Validate credentials for auth type
- `IsOAuth2TokenExpired()` - Check if token expired
- `NeedsRefresh()` - Check if token expires within 5 minutes

**AuthType Methods:**
- `Valid()` - Check if auth type is supported
- `String()` - Get string representation

### Repository Interface (`repository.go`)

**Methods:**
- `Create(ctx, account)` - Create new account
- `GetByID(ctx, id)` - Get by internal ID
- `GetByUUID(ctx, uuid)` - Get by public UUID
- `GetByEmail(ctx, email)` - Get by email
- `GetAll(ctx)` - Get all accounts
- `GetActive(ctx)` - Get active accounts only
- `GetInactive(ctx)` - Get inactive accounts only
- `Update(ctx, account)` - Update account
- `UpdateCredentials(ctx, id, creds)` - Update credentials only (efficient)
- `Delete(ctx, id)` - Delete by internal ID
- `DeleteByUUID(ctx, uuid)` - Delete by public UUID

**Errors:**
- `ErrAccountNotFound` - Account doesn't exist
- `ErrAccountAlreadyExists` - Duplicate email
- `ErrInvalidAccountID` - Invalid ID

**Implementation:**
- SQLite repository with AES-256-GCM encryption for credentials - See [Repository Package](../packages/repository.md)

## Design Decisions

### Folder Selection
Accounts can specify which IMAP folder to monitor:
- **Default**: "INBOX" (most common use case)
- **Custom folders**: "Sent", "Archive", "[Gmail]/All Mail", etc.
- **Validation**: 1-255 characters, required field
- **Per-account**: Each account can monitor a different folder
- **IMAP standard**: Folder names are case-insensitive per IMAP spec

### Dual Identifiers
- **Internal ID**: Sequential database ID for internal use only
- **Public UUID**: Random UUID v4 for APIs, logs, external references
- **Rationale**: Prevents enumeration attacks and information leakage

### Multi-Provider Authentication
Supports three authentication types to accommodate different email providers:
- Password: Legacy servers
- App Password: Gmail, Outlook, Yahoo (recommended)
- OAuth2: Modern providers (most secure, required by some)

### Value Objects
IMAPConfig and Credentials are immutable value objects:
- No identity (defined by attributes)
- Validation on creation
- Safe to pass by value
- Provider-specific factories for common configurations

### Repository Interface (Dependency Inversion)
- Domain defines interface
- Infrastructure implements it
- Enables: testability, flexibility, clean architecture

## Security Considerations

**Credential Storage:**
- Passwords/tokens encrypted at rest using AES-256-GCM (authenticated encryption)
- Encryption provides both confidentiality and authenticity
- Never log credentials
- Use UUID for logging account context

**Public Identifiers:**
- Always use UUID externally
- Never expose internal ID in APIs or logs

**OAuth2 Token Management:**
- Built-in expiry tracking
- 5-minute refresh buffer
- Separate access/refresh tokens

## Integration Points

**IMAP Package** - See [IMAP Package](../packages/imap.md):
- Uses IMAPConfig for connections
- Uses Credentials for authentication
- Monitors the specified Folder for each account
- Checks NeedsOAuth2Refresh() before connecting
- Updates tokens via UpdateCredentials()
- Manager coordinates watchers for multiple accounts

**Service Layer** (future):
- Query GetActive() for accounts to monitor
- Start/stop IMAP watchers based on active status
- Handle OAuth2 token refresh lifecycle

**Repository Implementations** - See [Repository Package](../packages/repository.md):
- SQLite implementation (primary, for standalone mode)
- API client implementation (future, for integration mode, read-only)
- AES-256-GCM credential encryption/decryption
- UUID generation on create
- Timestamp management
- Factory pattern to select implementation based on config
