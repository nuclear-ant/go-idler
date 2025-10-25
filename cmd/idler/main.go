package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/nuclear-ant/go-idler/internal/broadcaster"
	"github.com/nuclear-ant/go-idler/internal/config"
	"github.com/nuclear-ant/go-idler/internal/repository/sqlite"
	"github.com/nuclear-ant/go-idler/internal/service"
)

// main is the entry point of the application
func main() {
	log.Println("Starting go-idler daemon...")

	// Load configuration
	// config.Load() uses Viper to load from config file and environment variables
	cfg, err := config.Load(getEnv("CONFIG_PATH", "./config.yaml"))
	if err != nil {
		log.Fatalf("Failed to load configuration: %v", err)
	}

	log.Printf("Configuration loaded: %s environment", cfg.App.Environment)

	// Load encryption key from environment variable
	// This is required for encrypting/decrypting account credentials
	// Must be exactly 32 bytes for AES-256
	encryptionKey := os.Getenv("ENCRYPTION_KEY")
	if len(encryptionKey) != 32 {
		log.Fatalf("ENCRYPTION_KEY must be exactly 32 bytes, got %d bytes", len(encryptionKey))
	}

	// Initialize repository
	// This opens the SQLite database and runs migrations
	repo, err := sqlite.NewRepository(cfg.Repository.SQLite.Path, []byte(encryptionKey))
	if err != nil {
		log.Fatalf("Failed to initialize repository: %v", err)
	}
	defer repo.Close()

	log.Printf("Repository initialized: %s", cfg.Repository.SQLite.Path)

	// Run migrations
	// This ensures the database schema is up to date
	if err := repo.Migrate(cfg.Repository.SQLite.MigrationsPath); err != nil {
		log.Fatalf("Failed to run migrations: %v", err)
	}

	log.Println("Database migrations completed")

	// Create broadcaster
	// For now we use stdout, later we can add WebSocket
	// Format can be "json" or "pretty" - get from config or env
	broadcasterFormat := getEnv("BROADCASTER_FORMAT", "pretty")
	msgBroadcaster := broadcaster.NewStdoutBroadcaster(broadcasterFormat)

	log.Printf("Broadcaster initialized: stdout (%s format)", broadcasterFormat)

	// Create monitor service
	// This coordinates repository, IMAP manager, and broadcaster
	monitorService := service.NewMonitorService(repo, msgBroadcaster)

	// Start monitor service
	// This loads active accounts and starts IMAP watchers
	if err := monitorService.Start(); err != nil {
		log.Fatalf("Failed to start monitor service: %v", err)
	}

	log.Printf("Monitor service started with %d active watchers", monitorService.ActiveWatcherCount())

	// Set up HTTP routes for health checks
	// http.HandleFunc registers a handler function for a given pattern
	http.HandleFunc("/health", healthHandler)
	http.HandleFunc("/", rootHandler)

	// Start the HTTP server in a goroutine (concurrent execution)
	// This allows the main goroutine to wait for shutdown signals
	go func() {
		addr := fmt.Sprintf(":%d", cfg.WebSocket.Port)
		log.Printf("HTTP server listening on %s", addr)

		// ListenAndServe blocks until the server shuts down or encounters an error
		if err := http.ListenAndServe(addr, nil); err != nil {
			log.Fatalf("Server failed to start: %v", err)
		}
	}()

	// Create a channel to listen for interrupt signals (Ctrl+C, SIGTERM)
	// This is used for graceful shutdown
	// make(chan os.Signal, 1) creates a buffered channel that can hold 1 signal
	stop := make(chan os.Signal, 1)

	// signal.Notify tells Go to send SIGINT and SIGTERM signals to our channel
	// SIGINT: sent when user presses Ctrl+C
	// SIGTERM: sent by Docker/Kubernetes when stopping container
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	// Block here until we receive a signal
	// The <- operator receives a value from the channel
	sig := <-stop
	log.Printf("Received signal: %v. Shutting down gracefully...", sig)

	// Graceful shutdown
	// Stop monitor service (closes IMAP watchers, broadcaster, etc.)
	if err := monitorService.Stop(); err != nil {
		log.Printf("Error during shutdown: %v", err)
	}

	// Repository close is handled by defer above

	log.Println("Shutdown complete")
}

// healthHandler handles health check requests
// This is used by Docker's HEALTHCHECK and monitoring systems
func healthHandler(w http.ResponseWriter, r *http.Request) {
	// w: http.ResponseWriter - used to write the HTTP response
	// r: *http.Request - contains the incoming request data

	// Set the Content-Type header
	w.Header().Set("Content-Type", "application/json")

	// Write HTTP status code 200 (OK)
	w.WriteHeader(http.StatusOK)

	// Write response body
	// fmt.Fprintf writes formatted output to w
	fmt.Fprintf(w, `{"status":"healthy","service":"go-idler"}`)
}

// rootHandler handles requests to the root path
func rootHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain")
	fmt.Fprintf(w, "go-idler is running\n")
}

// getEnv retrieves an environment variable or returns a fallback value
// This is a helper function to avoid repetitive code
func getEnv(key, fallback string) string {
	// os.Getenv returns the value of the environment variable
	value := os.Getenv(key)

	// If the value is empty, return the fallback
	if value == "" {
		return fallback
	}

	return value
}
