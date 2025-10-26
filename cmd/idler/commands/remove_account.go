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

// removeAccountCmd represents the remove-account command
var removeAccountCmd = &cobra.Command{
	Use:   "remove-account [email or UUID]",
	Short: "Remove an email account",
	Long: `Remove an email account from the database.

You can specify the account by:
  - Email address (e.g., user@example.com)
  - Account UUID

If no argument is provided, you'll be prompted to enter one.

⚠️  WARNING: This permanently deletes the account and all its configuration.
The daemon will stop monitoring this account immediately.

Use the --force flag to skip the confirmation prompt.`,
	Run: runRemoveAccount,
}

func init() {
	// Register the remove-account command with the root command
	rootCmd.AddCommand(removeAccountCmd)

	// Add flags
	removeAccountCmd.Flags().Bool("force", false, "skip confirmation prompt")
}

func runRemoveAccount(cmd *cobra.Command, args []string) {
	log.Println("=== Remove Account ===")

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

	// Display account details
	fmt.Println("\n⚠️  Account to be removed:")
	fmt.Printf("  Email: %s\n", acc.Email)
	fmt.Printf("  UUID: %s\n", acc.UUID)
	fmt.Printf("  Folder: %s\n", acc.Folder)
	fmt.Printf("  Status: %s\n", func() string {
		if acc.Active {
			return "ACTIVE (currently monitored)"
		}
		return "INACTIVE"
	}())
	fmt.Printf("  IMAP: %s:%d\n", acc.IMAPConfig.Host, acc.IMAPConfig.Port)

	// Check for --force flag
	forceFlag, _ := cmd.Flags().GetBool("force")

	// Ask for confirmation unless --force is used
	if !forceFlag {
		reader := bufio.NewReader(os.Stdin)
		fmt.Print("\nThis will permanently delete the account. Continue? [y/N]: ")
		response, _ := reader.ReadString('\n')
		response = strings.TrimSpace(strings.ToLower(response))

		if response != "y" && response != "yes" {
			fmt.Println("Cancelled.")
			return
		}
	}

	// Delete from database
	if err := repo.DeleteByUUID(ctx, acc.UUID); err != nil {
		log.Fatalf("Failed to delete account: %v", err)
	}

	// Success!
	fmt.Println("\n✓ Account removed successfully!")
	fmt.Printf("  Email: %s\n", acc.Email)

	// Notify daemon to reload (if account was active)
	if acc.Active {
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
	} else {
		fmt.Println("\nNote: Account was inactive (not being monitored).")
	}
}
