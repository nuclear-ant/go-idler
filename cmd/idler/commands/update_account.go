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

// updateAccountCmd represents the update-account command
var updateAccountCmd = &cobra.Command{
	Use:   "update-account [email or UUID]",
	Short: "Update account settings",
	Long: `Update settings for an existing email account.

You can specify the account by:
  - Email address (e.g., user@example.com)
  - Account UUID

Available updates:
  --folder: Change the monitored folder (e.g., INBOX, Sent, Archive)

The daemon will be notified to restart the watcher with new settings.`,
	Run: runUpdateAccount,
}

func init() {
	// Register the update-account command with the root command
	rootCmd.AddCommand(updateAccountCmd)

	// Add flags for different update operations
	updateAccountCmd.Flags().String("folder", "", "change monitored folder")
}

func runUpdateAccount(cmd *cobra.Command, args []string) {
	log.Println("=== Update Account ===")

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

	// Track if any changes were made
	changed := false
	var changes []string

	// Check for folder update
	folderFlag := cmd.Flags().Lookup("folder")
	if folderFlag != nil && folderFlag.Changed {
		newFolder := folderFlag.Value.String()

		if newFolder == "" {
			log.Fatal("Folder cannot be empty")
		}

		if newFolder != acc.Folder {
			oldFolder := acc.Folder
			acc.Folder = newFolder
			changed = true
			changes = append(changes, fmt.Sprintf("Folder: %s → %s", oldFolder, newFolder))
		} else {
			fmt.Printf("\nFolder is already set to '%s' (no change)\n", newFolder)
		}
	}

	// If no flags provided, show usage
	if !changed {
		if folderFlag == nil || !folderFlag.Changed {
			fmt.Println("\nNo changes specified. Available options:")
			fmt.Println("  --folder <name>  Change monitored folder")
			fmt.Println("\nExample:")
			fmt.Printf("  idler update-account %s --folder Sent\n", acc.Email)
			return
		}
		return
	}

	// Validate account after changes
	if err := acc.Validate(); err != nil {
		log.Fatalf("Invalid account configuration: %v", err)
	}

	// Update in database
	updatedAcc, err := repo.Update(ctx, acc)
	if err != nil {
		log.Fatalf("Failed to update account: %v", err)
	}

	// Success!
	fmt.Println("\n✓ Account updated successfully!")
	fmt.Printf("  Email: %s\n", updatedAcc.Email)
	fmt.Println("\nChanges:")
	for _, change := range changes {
		fmt.Printf("  • %s\n", change)
	}

	// Notify daemon to reload (if account is active)
	if updatedAcc.Active {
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
			fmt.Println("✓ Daemon reloaded - watcher restarted with new settings")
		} else {
			// Daemon not running (graceful case)
			fmt.Println("\nNote: Daemon not running. Changes will apply on next start.")
		}
	} else {
		fmt.Println("\nNote: Account is inactive. Changes will apply when activated.")
	}
}
