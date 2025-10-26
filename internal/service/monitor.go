package service

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/nuclear-ant/go-idler/internal/broadcaster"
	"github.com/nuclear-ant/go-idler/internal/domain/account"
	"github.com/nuclear-ant/go-idler/internal/imap"
)

// MonitorService coordinates IMAP monitoring, account management, and message broadcasting
//
// Responsibilities:
//   - Load active accounts from repository
//   - Start IMAP watchers for each account
//   - Consume messages from IMAP manager
//   - Broadcast messages via configured broadcaster
//   - Handle OAuth2 token refresh
//   - Graceful shutdown
//
// This is the "glue" between domain, infrastructure, and application layers
type MonitorService struct {
	// repo provides access to account storage
	repo account.Repository

	// imapManager coordinates IMAP watchers for all accounts
	imapManager *imap.Manager

	// broadcaster sends messages to output (stdout, websocket, etc.)
	broadcaster broadcaster.Broadcaster

	// ctx is the service context
	ctx context.Context

	// cancel cancels the service context
	cancel context.CancelFunc
}

// NewMonitorService creates a new monitor service
//
// Parameters:
//   - repo: Account repository for loading accounts
//   - broadcaster: Message broadcaster implementation
//
// The service will create an IMAP manager internally
func NewMonitorService(
	repo account.Repository,
	broadcaster broadcaster.Broadcaster,
) *MonitorService {
	// Create a cancellable context for the service
	// context.Background() creates a root context
	// WithCancel() returns a child context and a cancel function
	ctx, cancel := context.WithCancel(context.Background())

	// Create monitor service
	service := &MonitorService{
		repo:        repo,
		broadcaster: broadcaster,
		ctx:         ctx,
		cancel:      cancel,
	}

	// Create IMAP manager with token refresh function
	// Buffer size of 100 messages
	// Pass service's refresh function
	service.imapManager = imap.NewManager(100, service.refreshOAuth2Token)

	return service
}

// Start begins monitoring all active accounts
//
// This method:
//  1. Loads active accounts from repository
//  2. Starts IMAP watchers for each account
//  3. Consumes messages and broadcasts them
//  4. Blocks until Stop() is called or context is cancelled
//
// Returns error if startup fails
func (s *MonitorService) Start() error {
	log.Println("[MonitorService] Starting...")

	// Load active accounts from repository
	accounts, err := s.repo.GetActive(s.ctx)
	if err != nil {
		return fmt.Errorf("failed to load active accounts: %w", err)
	}

	log.Printf("[MonitorService] Loaded %d active accounts", len(accounts))

	// Start IMAP watchers for all active accounts
	if err := s.imapManager.SyncWatchers(accounts); err != nil {
		return fmt.Errorf("failed to start IMAP watchers: %w", err)
	}

	log.Printf("[MonitorService] Started %d IMAP watchers", s.imapManager.ActiveWatcherCount())

	// Start message processing goroutine
	// This runs concurrently with the main service
	go s.processMessages()

	log.Println("[MonitorService] Started successfully")

	return nil
}

// processMessages consumes messages from IMAP manager and broadcasts them
//
// This runs in a goroutine and continues until:
//   - Service context is cancelled
//   - IMAP manager's message channel closes
func (s *MonitorService) processMessages() {
	log.Println("[MonitorService] Message processor started")

	// Range over the message channel
	// This loop continues until the channel is closed
	// for...range automatically handles channel closure
	for msg := range s.imapManager.Messages() {
		// Check if context is cancelled
		// This allows graceful shutdown
		select {
		case <-s.ctx.Done():
			log.Println("[MonitorService] Message processor stopping (context cancelled)")
			return
		default:
			// Continue processing
		}

		// Broadcast the message
		// Use service context for broadcast timeout/cancellation
		if err := s.broadcaster.Broadcast(s.ctx, msg); err != nil {
			// Log error but continue processing
			// Don't let one failure stop all message processing
			log.Printf("[MonitorService] Failed to broadcast message: %v", err)
		}
	}

	log.Println("[MonitorService] Message processor stopped (channel closed)")
}

// refreshOAuth2Token refreshes OAuth2 tokens for an account
//
// This is called by IMAP watchers when tokens are about to expire
// It's passed to the IMAP manager as a TokenRefreshFunc
//
// Process:
//  1. Check if token needs refresh
//  2. Use refresh token to get new access token
//  3. Update account credentials in repository
//  4. Return new credentials
//
// Note: This is a placeholder implementation
// Real implementation needs OAuth2 client library
func (s *MonitorService) refreshOAuth2Token(
	ctx context.Context,
	acc *account.Account,
) (*account.Credentials, error) {
	log.Printf("[MonitorService] OAuth2 token refresh requested for %s", acc.Email)

	// TODO: Implement actual OAuth2 token refresh
	// This requires:
	//   1. OAuth2 client configuration (client ID, secret)
	//   2. Provider-specific token endpoint
	//   3. HTTP request to refresh token using refresh_token
	//   4. Parse response and create new Credentials
	//   5. Update in repository
	//
	// For now, return error indicating not implemented
	return nil, fmt.Errorf("OAuth2 token refresh not yet implemented")

	// Future implementation will look like:
	// 1. oauth2Client.RefreshToken(acc.Credentials.OAuth2RefreshToken)
	// 2. newCreds := account.NewOAuth2Credentials(...)
	// 3. err := s.repo.UpdateCredentials(ctx, acc.ID, newCreds)
	// 4. return newCreds, nil
}

// Stop gracefully shuts down the monitor service
//
// Process:
//  1. Cancel service context (stops message processing)
//  2. Close IMAP manager (stops all watchers)
//  3. Close broadcaster
//  4. Wait for cleanup
func (s *MonitorService) Stop() error {
	log.Println("[MonitorService] Stopping...")

	// Cancel context to signal all goroutines to stop
	s.cancel()

	// Close IMAP manager (stops all watchers)
	if err := s.imapManager.Close(); err != nil {
		log.Printf("[MonitorService] Error closing IMAP manager: %v", err)
	}

	// Close broadcaster
	if err := s.broadcaster.Close(); err != nil {
		log.Printf("[MonitorService] Error closing broadcaster: %v", err)
	}

	// Give goroutines time to finish
	// In production, use sync.WaitGroup for proper coordination
	time.Sleep(1 * time.Second)

	log.Println("[MonitorService] Stopped")

	return nil
}

// ActiveWatcherCount returns the number of active IMAP watchers
//
// Useful for monitoring and health checks
func (s *MonitorService) ActiveWatcherCount() int {
	return s.imapManager.ActiveWatcherCount()
}

// Reload re-reads account configuration from database and synchronizes watchers
//
// This method enables hot reload of account configuration without process restart.
// It's called when the daemon receives a SIGHUP signal.
//
// Process:
//  1. Query database for all active accounts
//  2. Pass account list to IMAP manager to sync watchers
//  3. Manager compares desired state (from DB) with current state (running watchers)
//  4. Manager adjusts watchers: start new, stop removed, restart changed
//  5. Log reload outcome
//
// Returns error if database read or watcher sync fails.
// On error, existing watchers continue running (fail-safe behavior).
func (s *MonitorService) Reload() error {
	startTime := time.Now()
	watcherCountBefore := s.imapManager.ActiveWatcherCount()

	log.Println("========================================")
	log.Printf("[MonitorService] Reloading configuration (current watchers: %d)...", watcherCountBefore)
	log.Println("========================================")

	// Re-read active accounts from database
	accounts, err := s.repo.GetActive(s.ctx)
	if err != nil {
		return fmt.Errorf("failed to load active accounts: %w", err)
	}

	log.Printf("[MonitorService] Loaded %d active accounts from database", len(accounts))

	// Delegate to IMAP manager to sync watchers
	// This will start new watchers, stop removed ones, and restart changed ones
	if err := s.imapManager.SyncWatchers(accounts); err != nil {
		return fmt.Errorf("failed to sync watchers: %w", err)
	}

	watcherCountAfter := s.imapManager.ActiveWatcherCount()
	duration := time.Since(startTime)
	log.Printf("[MonitorService] Reload complete: %d → %d watchers (duration: %v)",
		watcherCountBefore, watcherCountAfter, duration)

	return nil
}
