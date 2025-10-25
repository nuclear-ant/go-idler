package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
)

// main is the entry point of the application
func main() {
	// Get configuration from environment variables
	// os.Getenv returns empty string if variable doesn't exist
	// We use a fallback value after the || operator
	port := getEnv("WEBSOCKET_PORT", "8080")
	logLevel := getEnv("LOG_LEVEL", "info")

	// Log startup information
	log.Printf("Starting go-idler service...")
	log.Printf("Log level: %s", logLevel)
	log.Printf("Listening on port: %s", port)

	// Set up HTTP routes
	// http.HandleFunc registers a handler function for a given pattern
	http.HandleFunc("/health", healthHandler)
	http.HandleFunc("/", rootHandler)

	// Create a channel to listen for interrupt signals (Ctrl+C, SIGTERM)
	// This is used for graceful shutdown
	// make(chan os.Signal, 1) creates a buffered channel that can hold 1 signal
	stop := make(chan os.Signal, 1)

	// signal.Notify tells Go to send SIGINT and SIGTERM signals to our channel
	// SIGINT: sent when user presses Ctrl+C
	// SIGTERM: sent by Docker/Kubernetes when stopping container
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	// Start the HTTP server in a goroutine (concurrent execution)
	// This allows the main goroutine to wait for shutdown signals
	go func() {
		addr := fmt.Sprintf(":%s", port)
		log.Printf("HTTP server listening on %s", addr)

		// ListenAndServe blocks until the server shuts down or encounters an error
		if err := http.ListenAndServe(addr, nil); err != nil {
			log.Fatalf("Server failed to start: %v", err)
		}
	}()

	// Block here until we receive a signal
	// The <- operator receives a value from the channel
	sig := <-stop
	log.Printf("Received signal: %v. Shutting down gracefully...", sig)

	// TODO: Add graceful shutdown logic here
	// - Close database connections
	// - Close IMAP connections
	// - Close WebSocket connections
	// - Wait for goroutines to finish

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
