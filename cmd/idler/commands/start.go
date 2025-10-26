package commands

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"github.com/joho/godotenv"
	"github.com/spf13/cobra"

	"github.com/nuclear-ant/go-idler/internal/broadcaster"
	"github.com/nuclear-ant/go-idler/internal/config"
	"github.com/nuclear-ant/go-idler/internal/daemon"
	"github.com/nuclear-ant/go-idler/internal/repository/sqlite"
	"github.com/nuclear-ant/go-idler/internal/service"
)

// startCmd represents the start command
var startCmd = &cobra.Command{
	Use:   "start",
	Short: "Start the IMAP monitoring daemon",
	Long: `Start the go-idler daemon to monitor configured email accounts.

The daemon will:
  1. Load configuration from config.yaml and environment variables
  2. Connect to the SQLite database
  3. Start IMAP watchers for all active accounts
  4. Broadcast incoming emails to stdout (or WebSocket in future)
  5. Write PID file to ~/.idler/daemon.pid for hot reload
  6. Listen for SIGHUP signal to reload configuration
  7. Run until stopped with Ctrl+C or SIGTERM

Hot Reload:
  The daemon supports zero-downtime configuration updates via SIGHUP.
  CLI commands (activate, deactivate, update-account, etc.) automatically
  trigger reload when daemon is running. No restart required.

  PID file location: ~/.idler/daemon.pid (fallback: /tmp/idler-$USER.pid)`,
	Run: runStart,
}

func init() {
	// Register the start command with the root command
	rootCmd.AddCommand(startCmd)

	// Add flags specific to the start command
	startCmd.Flags().String("broadcaster", "pretty", "broadcaster format: pretty or json")
}

func runStart(cmd *cobra.Command, args []string) {
	log.Println("Starting go-idler daemon...")

	// Load .env file if it exists
	// godotenv.Load() loads .env from current directory
	// We ignore errors because .env is optional (can use system env vars)
	_ = godotenv.Load()

	// Get config file path from flag
	// cmd.Flags().GetString retrieves the value of a flag
	configPath, _ := cmd.Flags().GetString("config")
	if configPath == "" {
		configPath = "./config.yaml"
	}

	// Load configuration
	cfg, err := config.Load(configPath)
	if err != nil {
		log.Fatalf("Failed to load configuration: %v", err)
	}

	log.Printf("Configuration loaded: %s environment", cfg.App.Environment)

	// Load encryption key from environment variable
	// This handles base64-encoded keys (from openssl rand -base64 32)
	encryptionKey, err := config.LoadEncryptionKey()
	if err != nil {
		log.Fatalf("Failed to load encryption key: %v", err)
	}

	// Initialize repository
	repo, err := sqlite.NewRepository(cfg.Repository.SQLite.Path, encryptionKey)
	if err != nil {
		log.Fatalf("Failed to initialize repository: %v", err)
	}
	defer repo.Close()

	log.Printf("Repository initialized: %s", cfg.Repository.SQLite.Path)

	// Run migrations
	if err := repo.Migrate(cfg.Repository.SQLite.MigrationsPath); err != nil {
		log.Fatalf("Failed to run migrations: %v", err)
	}

	log.Println("Database migrations completed")

	// Create broadcaster
	broadcasterFormat, _ := cmd.Flags().GetString("broadcaster")
	if broadcasterFormat == "" {
		broadcasterFormat = os.Getenv("BROADCASTER_FORMAT")
		if broadcasterFormat == "" {
			broadcasterFormat = "pretty"
		}
	}
	msgBroadcaster := broadcaster.NewStdoutBroadcaster(broadcasterFormat)

	log.Printf("Broadcaster initialized: stdout (%s format)", broadcasterFormat)

	// Create monitor service
	monitorService := service.NewMonitorService(repo, msgBroadcaster)

	// Start monitor service
	if err := monitorService.Start(); err != nil {
		log.Fatalf("Failed to start monitor service: %v", err)
	}

	log.Printf("Monitor service started with %d active watchers", monitorService.ActiveWatcherCount())

	// Write PID file for reload signaling
	pidFile := daemon.GetPIDFile()
	if err := daemon.WritePIDFile(pidFile, os.Getpid()); err != nil {
		log.Printf("[Daemon] Warning: Could not write PID file: %v", err)
		log.Printf("[Daemon] Hot reload via SIGHUP will not work")
	} else {
		log.Printf("[Daemon] PID file: %s (PID: %d)", pidFile, os.Getpid())
	}
	defer os.Remove(pidFile)

	// Setup SIGHUP handler for configuration reload
	sigReload := make(chan os.Signal, 1)
	signal.Notify(sigReload, syscall.SIGHUP)

	// Reload state management for concurrent signals
	var (
		reloadMu      sync.Mutex
		reloadPending bool
		reloading     bool
	)

	// Handle SIGHUP in goroutine
	go func() {
		for range sigReload {
			reloadMu.Lock()
			if reloading {
				// Already reloading, set pending flag
				reloadPending = true
				reloadMu.Unlock()
				log.Println("[Daemon] Reload already in progress, marked as pending")
				continue
			}
			reloading = true
			reloadMu.Unlock()

			log.Println("========================================")
			log.Println("[Daemon] Received SIGHUP signal")
			log.Println("[Daemon] Reloading account configuration...")
			log.Println("========================================")

			if err := monitorService.Reload(); err != nil {
				log.Printf("[Daemon] Reload failed: %v", err)
			} else {
				log.Printf("[Daemon] Reload successful: %d watchers active",
					monitorService.ActiveWatcherCount())
			}

			// Check if another reload is needed
			reloadMu.Lock()
			reloading = false
			needsReload := reloadPending
			reloadPending = false
			reloadMu.Unlock()

			if needsReload {
				log.Println("[Daemon] Triggering pending reload...")
				// Send signal to self to trigger reload
				syscall.Kill(syscall.Getpid(), syscall.SIGHUP)
			}
		}
	}()

	// Set up HTTP routes for health checks
	http.HandleFunc("/health", healthHandler)
	http.HandleFunc("/", rootHandler)

	// Start the HTTP server in a goroutine
	go func() {
		addr := fmt.Sprintf(":%d", cfg.WebSocket.Port)
		log.Printf("HTTP server listening on %s", addr)

		if err := http.ListenAndServe(addr, nil); err != nil {
			log.Fatalf("Server failed to start: %v", err)
		}
	}()

	// Wait for interrupt signal (SIGINT, SIGTERM)
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	sig := <-stop
	log.Printf("Received signal: %v. Shutting down gracefully...", sig)

	// Graceful shutdown
	if err := monitorService.Stop(); err != nil {
		log.Printf("Error during shutdown: %v", err)
	}

	log.Println("Shutdown complete")
}

// healthHandler handles health check requests
func healthHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	fmt.Fprintf(w, `{"status":"healthy","service":"go-idler"}`)
}

// rootHandler handles requests to the root path
func rootHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain")
	fmt.Fprintf(w, "go-idler is running\n")
}
