package imap

import (
	"context"
	"fmt"
	"log"
	"sync"

	"github.com/nuclear-ant/go-idler/internal/domain/account"
	"github.com/nuclear-ant/go-idler/internal/domain/message"
)

// Manager coordinates multiple IMAP watchers for different accounts
//
// It handles:
//   - Starting watchers for active accounts
//   - Stopping watchers for inactive/deleted accounts
//   - Aggregating messages from all watchers into a single channel
//   - Graceful shutdown of all watchers
type Manager struct {
	// watchers maps account UUID to its watcher
	watchers map[string]*Watcher

	// mu protects the watchers map
	mu sync.RWMutex

	// messages is the output channel for all email notifications
	// This aggregates messages from all account watchers
	messages chan *message.EmailMessage

	// tokenRefreshFunc is passed to each watcher for OAuth2 token refresh
	tokenRefreshFunc TokenRefreshFunc

	// ctx is the manager's context
	ctx context.Context

	// cancel cancels the manager's context
	cancel context.CancelFunc

	// wg tracks running watchers for graceful shutdown
	wg sync.WaitGroup
}

// NewManager creates a new IMAP manager
//
// Parameters:
//   - bufferSize: Size of the message buffer (e.g., 100-1000)
//   - tokenRefreshFunc: Optional function to refresh OAuth2 tokens
//
// The manager does not start watchers automatically.
// Call StartWatcher() for each account you want to monitor.
func NewManager(bufferSize int, tokenRefreshFunc TokenRefreshFunc) *Manager {
	ctx, cancel := context.WithCancel(context.Background())

	return &Manager{
		watchers:         make(map[string]*Watcher),
		messages:         make(chan *message.EmailMessage, bufferSize),
		tokenRefreshFunc: tokenRefreshFunc,
		ctx:              ctx,
		cancel:           cancel,
	}
}

// StartWatcher starts monitoring an account
//
// If a watcher already exists for this account, it is stopped and replaced.
// This allows for updating account settings (folder, credentials, etc.)
//
// Parameters:
//   - acc: The account to monitor
//
// Returns:
//   - error: Startup error (rare, as connection happens asynchronously)
func (m *Manager) StartWatcher(acc *account.Account) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Stop existing watcher if present
	if existing, ok := m.watchers[acc.UUID]; ok {
		log.Printf("[Manager] Stopping existing watcher for %s", acc.Email)
		existing.Stop()
		delete(m.watchers, acc.UUID)
	}

	// Create new watcher
	watcher := NewWatcher(acc, m.messages, m.tokenRefreshFunc)

	// Start watcher in goroutine
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()

		if err := watcher.Start(m.ctx); err != nil {
			log.Printf("[Manager] Watcher error for %s: %v", acc.Email, err)
		}

		// Remove from map when stopped
		m.mu.Lock()
		delete(m.watchers, acc.UUID)
		m.mu.Unlock()
	}()

	// Store watcher
	m.watchers[acc.UUID] = watcher

	log.Printf("[Manager] Started watcher for %s (UUID: %s)", acc.Email, acc.UUID)

	return nil
}

// StopWatcher stops monitoring an account
//
// If no watcher exists for this account, this is a no-op.
//
// Parameters:
//   - accountUUID: UUID of the account to stop monitoring
func (m *Manager) StopWatcher(accountUUID string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if watcher, ok := m.watchers[accountUUID]; ok {
		log.Printf("[Manager] Stopping watcher for account %s", accountUUID)
		watcher.Stop()
		delete(m.watchers, accountUUID)
	}
}

// accountChanged checks if account configuration changed in a way that requires watcher restart
//
// This function compares critical fields that affect IMAP connection:
//   - Folder: Different mailbox to monitor
//   - IMAPConfig.Host: Different IMAP server
//   - IMAPConfig.Port: Different server port
//   - IMAPConfig.UseTLS: Security mode changed
//   - Credentials.Password: Authentication changed
//   - Credentials.OAuth2AccessToken: OAuth2 token changed
//
// Returns true if any of these fields differ, meaning the watcher needs to be restarted.
// Returns false if unchanged, meaning the existing watcher can continue running.
func accountChanged(old, new *account.Account) bool {
	// Check folder change
	if old.Folder != new.Folder {
		return true
	}

	// Check IMAP configuration changes
	if old.IMAPConfig.Host != new.IMAPConfig.Host {
		return true
	}
	if old.IMAPConfig.Port != new.IMAPConfig.Port {
		return true
	}
	if old.IMAPConfig.UseTLS != new.IMAPConfig.UseTLS {
		return true
	}

	// Check credential changes
	if old.Credentials.Password != new.Credentials.Password {
		return true
	}
	if old.Credentials.OAuth2AccessToken != new.Credentials.OAuth2AccessToken {
		return true
	}

	// No significant changes detected
	return false
}

// SyncWatchers synchronizes watchers with a list of active accounts
//
// This is the recommended way to manage watchers:
//  1. Fetch all active accounts from the repository
//  2. Call SyncWatchers with the list
//  3. The manager will start/stop/restart watchers as needed
//
// Process:
//   - Stops watchers for accounts no longer in the list (removed/deactivated)
//   - Starts watchers for new active accounts (added/activated)
//   - Restarts watchers for accounts with changed configuration (folder, credentials, etc.)
//   - Leaves unchanged watchers running (0ms downtime for unchanged accounts)
//
// Parameters:
//   - accounts: List of accounts that should be monitored
//
// Returns:
//   - error: Synchronization error
func (m *Manager) SyncWatchers(accounts []*account.Account) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Build map of desired account UUIDs
	desired := make(map[string]*account.Account)
	for _, acc := range accounts {
		desired[acc.UUID] = acc
	}

	// Stop watchers for accounts not in the desired list
	for uuid, watcher := range m.watchers {
		if _, ok := desired[uuid]; !ok {
			log.Printf("[Manager] Stopping watcher for removed account %s", uuid)
			watcher.Stop()
			delete(m.watchers, uuid)
		}
	}

	// Process desired accounts: start new or restart changed
	for uuid, acc := range desired {
		existing, exists := m.watchers[uuid]

		if !exists {
			// New account - start watcher
			m.mu.Unlock()
			if err := m.StartWatcher(acc); err != nil {
				m.mu.Lock()
				return fmt.Errorf("failed to start watcher for %s: %w", acc.Email, err)
			}
			m.mu.Lock()
		} else if accountChanged(existing.account, acc) {
			// Account configuration changed - restart watcher
			log.Printf("[Manager] Account %s configuration changed, restarting watcher", acc.Email)
			existing.Stop()
			delete(m.watchers, uuid)

			m.mu.Unlock()
			if err := m.StartWatcher(acc); err != nil {
				m.mu.Lock()
				return fmt.Errorf("failed to restart watcher for %s: %w", acc.Email, err)
			}
			m.mu.Lock()
		}
		// else: Account unchanged - keep existing watcher running (0ms downtime)
	}

	log.Printf("[Manager] Synced watchers: %d active", len(m.watchers))

	return nil
}

// Messages returns the channel for receiving email notifications
//
// This channel receives messages from all monitored accounts.
// Each message includes the AccountUUID to identify which account it came from.
//
// The channel is buffered (size specified in NewManager).
// If the buffer fills up, watchers will drop messages rather than block.
//
// Close the manager to close this channel.
func (m *Manager) Messages() <-chan *message.EmailMessage {
	return m.messages
}

// ActiveWatcherCount returns the number of currently active watchers
//
// This is useful for monitoring and debugging.
func (m *Manager) ActiveWatcherCount() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.watchers)
}

// Close gracefully shuts down the manager and all watchers
//
// Process:
//  1. Cancel context (signals all watchers to stop)
//  2. Wait for all watchers to finish
//  3. Close message channel
//
// This should be called when the application is shutting down.
func (m *Manager) Close() error {
	log.Printf("[Manager] Shutting down...")

	// Cancel context (stops all watchers)
	m.cancel()

	// Wait for all watchers to finish
	m.wg.Wait()

	// Close message channel
	close(m.messages)

	log.Printf("[Manager] Shutdown complete")

	return nil
}
