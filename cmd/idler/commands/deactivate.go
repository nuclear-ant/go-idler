package commands

import (
	"bufio"
	"context"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/joho/godotenv"
	"github.com/spf13/cobra"

	"github.com/nuclear-ant/go-idler/internal/config"
	"github.com/nuclear-ant/go-idler/internal/daemon"
	"github.com/nuclear-ant/go-idler/internal/repository/sqlite"
)

// deactivateCmd represents the deactivate command
var deactivateCmd = &cobra.Command{
	Use:   "deactivate [email or UUID]",
	Short: "Deactivate an active email account",
	Long: `Deactivate an active email account to stop monitoring it.

You can specify the account by:
  - Email address (e.g., user@example.com)
  - Account UUID

If no argument is provided, you'll be prompted to enter one.

The daemon will be notified to stop monitoring the account immediately.
The account remains in the database and can be reactivated later.`,
	Run: runDeactivate,
}

func init() {
	// Register the deactivate command with the root command
	rootCmd.AddCommand(deactivateCmd)
}

func runDeactivate(cmd *cobra.Command, args []string) {
	log.Println("=== Deactivate Account ===")

	// Load .env file if it exists
	_ = godotenv.Load()

	// Get config file path from persistent flag
	configPath, _ := cmd.Flags().GetString("config")
	if configPath == "" {
		configPath = "./config.yaml"
	}

	// Load configuration
	cfg, err := config.Load(configPath)
	if err != nil {
		log.Fatalf("Failed to load configuration: %v", err)
	}

	// Load encryption key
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

	// Get account identifier (email or UUID)
	var identifier string
	if len(args) > 0 {
		identifier = args[0]
	} else {
		// Interactive prompt
		reader := bufio.NewReader(os.Stdin)
		fmt.Print("\nEmail or UUID: ")
		input, _ := reader.ReadString('\n')
		identifier = strings.TrimSpace(input)
	}

	if identifier == "" {
		log.Fatal("Email or UUID cannot be empty")
	}

	// Try to load account by email first, then by UUID
	ctx := context.Background()
	acc, err := repo.GetByEmail(ctx, identifier)
	if err != nil {
		// Try by UUID
		acc, err = repo.GetByUUID(ctx, identifier)
		if err != nil {
			log.Fatalf("Account not found: %v", err)
		}
	}

	// Check if already inactive
	if !acc.Active {
		fmt.Printf("\nAccount %s is already inactive\n", acc.Email)
		return
	}

	// Deactivate the account
	acc.Deactivate()

	// Update in database
	updatedAcc, err := repo.Update(ctx, acc)
	if err != nil {
		log.Fatalf("Failed to update account: %v", err)
	}

	// Success!
	fmt.Println("\n✓ Account deactivated successfully!")
	fmt.Printf("  Email: %s\n", updatedAcc.Email)
	fmt.Printf("  Status: INACTIVE (will not be monitored)\n")

	// Notify daemon to reload
	pidFile := daemon.GetPIDFile()
	// Check if daemon is actually running before sending signal
	pid, pidErr := daemon.ReadPID(pidFile)
	daemonRunning := pidErr == nil && daemon.IsRunning(pid)

	if err := daemon.SendReload(pidFile); err != nil {
		// Unexpected error during signal delivery
		fmt.Printf("\nNote: Failed to notify daemon: %v\n", err)
		fmt.Println("      Daemon will pick up changes on next start")
	} else if daemonRunning {
		// Daemon was running and signal sent successfully
		fmt.Println("✓ Daemon reloaded - account monitoring stopped")
	} else {
		// Daemon not running (graceful case)
		fmt.Println("\nNote: Daemon not running. Changes will apply on next start.")
	}

	fmt.Println("\nTo reactivate this account:")
	fmt.Printf("  idler activate %s\n", updatedAcc.Email)
}
