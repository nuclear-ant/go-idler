package commands

import (
	"context"
	"fmt"
	"log"

	"github.com/joho/godotenv"
	"github.com/spf13/cobra"

	"github.com/nuclear-ant/go-idler/internal/config"
	"github.com/nuclear-ant/go-idler/internal/repository/sqlite"
)

// truncateAccountsCmd represents the truncate-accounts command
var truncateAccountsCmd = &cobra.Command{
	Use:   "truncate-accounts",
	Short: "Delete all accounts from the database",
	Long: `Delete all accounts from the database.

WARNING: This is a destructive operation that cannot be undone!
All account configurations and credentials will be permanently deleted.

This command is useful for:
  - Development and testing
  - Resetting the database to a clean state
  - Removing all accounts before reconfiguration

Use with caution in production environments.`,
	Run: runTruncateAccounts,
}

func init() {
	// Register the truncate-accounts command with the root command
	rootCmd.AddCommand(truncateAccountsCmd)

	// Add flags
	truncateAccountsCmd.Flags().BoolP("force", "f", false, "skip confirmation prompt")
}

func runTruncateAccounts(cmd *cobra.Command, args []string) {
	log.Println("=== Truncate Accounts ===")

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

	// Get current account count
	ctx := context.Background()
	accounts, err := repo.GetAll(ctx)
	if err != nil {
		log.Fatalf("Failed to get accounts: %v", err)
	}

	accountCount := len(accounts)

	if accountCount == 0 {
		fmt.Println("No accounts found. Database is already empty.")
		return
	}

	// Check for force flag
	force, _ := cmd.Flags().GetBool("force")

	if !force {
		// Ask for confirmation
		fmt.Printf("\nWARNING: This will delete %d account(s) from the database.\n", accountCount)
		fmt.Println("This operation cannot be undone!")
		fmt.Print("\nAre you sure you want to continue? (yes/no): ")

		var confirmation string
		fmt.Scanln(&confirmation)

		if confirmation != "yes" {
			fmt.Println("Operation cancelled.")
			return
		}
	}

	// Delete all accounts
	// We'll iterate and delete each one
	deletedCount := 0
	for _, acc := range accounts {
		if err := repo.Delete(ctx, acc.ID); err != nil {
			log.Printf("Failed to delete account %s: %v", acc.Email, err)
		} else {
			deletedCount++
		}
	}

	fmt.Printf("\n✓ Successfully deleted %d account(s)\n", deletedCount)

	if deletedCount < accountCount {
		fmt.Printf("Warning: %d account(s) could not be deleted\n", accountCount-deletedCount)
	}
}
