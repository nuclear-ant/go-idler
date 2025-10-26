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
	"github.com/nuclear-ant/go-idler/internal/domain/account"
	"github.com/nuclear-ant/go-idler/internal/repository/sqlite"
)

// addAccountCmd represents the add-account command
var addAccountCmd = &cobra.Command{
	Use:   "add-account",
	Short: "Add a new email account to monitor",
	Long: `Interactively add a new email account with IMAP configuration.

The command will prompt you for:
  - Email provider (Gmail, Outlook, Yahoo, Zoho, or Custom)
  - Email address
  - IMAP credentials (password or app password)
  - Folder to monitor (default: INBOX)

The account will be added as INACTIVE by default.
Use 'idler activate <email>' to start monitoring it.`,
	Run: runAddAccount,
}

func init() {
	// Register the add-account command with the root command
	rootCmd.AddCommand(addAccountCmd)

	// Add flags
	addAccountCmd.Flags().Bool("active", false, "mark account as active immediately")
}

func runAddAccount(cmd *cobra.Command, args []string) {
	log.Println("=== Add Email Account ===")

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

	// Run migrations (in case database is new)
	if err := repo.Migrate(cfg.Repository.SQLite.MigrationsPath); err != nil {
		log.Fatalf("Failed to run migrations: %v", err)
	}

	// Create a buffered reader for user input
	// bufio.Reader allows us to read lines from stdin
	reader := bufio.NewReader(os.Stdin)

	// Step 1: Select provider
	fmt.Println("\nSelect email provider:")
	fmt.Println("  1) Gmail")
	fmt.Println("  2) Outlook / Office365")
	fmt.Println("  3) Yahoo Mail")
	fmt.Println("  4) Zoho Mail (Free/Standard)")
	fmt.Println("  5) Custom IMAP server (use for Zoho Pro/regional)")
	fmt.Print("Enter choice [1-5]: ")

	providerChoice, _ := reader.ReadString('\n')
	providerChoice = strings.TrimSpace(providerChoice)

	// Step 2: Get email address
	fmt.Print("\nEmail address: ")
	email, _ := reader.ReadString('\n')
	email = strings.TrimSpace(email)

	if email == "" {
		log.Fatal("Email address cannot be empty")
	}

	// Step 3: Create IMAP config based on provider
	var imapConfig *account.IMAPConfig

	switch providerChoice {
	case "1":
		// Gmail
		imapConfig = account.NewGmailConfig(email)
		log.Println("Using Gmail IMAP configuration")

	case "2":
		// Outlook
		imapConfig = account.NewOutlookConfig(email)
		log.Println("Using Outlook IMAP configuration")

	case "3":
		// Yahoo
		imapConfig = account.NewYahooConfig(email)
		log.Println("Using Yahoo IMAP configuration")

	case "4":
		// Zoho
		imapConfig = account.NewZohoConfig(email)
		log.Println("Using Zoho IMAP configuration")

	case "5":
		// Custom IMAP server
		fmt.Print("IMAP host: ")
		host, _ := reader.ReadString('\n')
		host = strings.TrimSpace(host)

		fmt.Print("IMAP port [993]: ")
		portStr, _ := reader.ReadString('\n')
		portStr = strings.TrimSpace(portStr)
		port := 993
		if portStr != "" {
			fmt.Sscanf(portStr, "%d", &port)
		}

		fmt.Print("Use TLS? [Y/n]: ")
		tlsStr, _ := reader.ReadString('\n')
		tlsStr = strings.TrimSpace(strings.ToLower(tlsStr))
		useTLS := tlsStr != "n"

		fmt.Printf("IMAP username [%s]: ", email)
		username, _ := reader.ReadString('\n')
		username = strings.TrimSpace(username)
		if username == "" {
			username = email
		}

		var err error
		imapConfig, err = account.NewIMAPConfig(host, port, useTLS, username)
		if err != nil {
			log.Fatalf("Invalid IMAP configuration: %v", err)
		}
		log.Println("Using custom IMAP configuration")

	default:
		log.Fatal("Invalid provider choice")
	}

	// Step 4: Get folder to monitor
	fmt.Print("\nFolder to monitor [INBOX]: ")
	folder, _ := reader.ReadString('\n')
	folder = strings.TrimSpace(folder)
	if folder == "" {
		folder = "INBOX"
	}

	// Step 5: Get authentication credentials
	fmt.Println("\n--- Authentication ---")
	if providerChoice == "1" || providerChoice == "2" || providerChoice == "3" || providerChoice == "4" {
		fmt.Println("Note: Use an app-specific password, not your regular password")
		fmt.Println("See your provider's documentation for generating app passwords")
		if providerChoice == "4" {
			fmt.Println("Zoho: Settings → Security → App Passwords")
		}
	}
	fmt.Print("Password: ")
	// Note: This will show the password as you type
	// In production, use a library like golang.org/x/term for hidden input
	password, _ := reader.ReadString('\n')
	password = strings.TrimSpace(password)

	if password == "" {
		log.Fatal("Password cannot be empty")
	}

	// Create credentials
	// For now, we use app_password type for all non-OAuth2 auth
	// OAuth2 support will be added later
	var creds account.Credentials

	if providerChoice == "1" || providerChoice == "2" || providerChoice == "3" || providerChoice == "4" {
		// Use app_password type for Gmail, Outlook, Yahoo, Zoho
		creds = account.Credentials{
			Type:     account.AuthTypeAppPassword,
			Password: password,
		}
	} else {
		// Use regular password for custom servers
		creds = account.Credentials{
			Type:     account.AuthTypePassword,
			Password: password,
		}
	}

	// Step 6: Create account
	acc, err := account.NewAccountBuilder().
		WithEmail(email).
		WithIMAPConfig(*imapConfig).
		WithFolder(folder).
		WithCredentials(creds).
		WithActive(false). // Start inactive by default
		Build()

	if err != nil {
		log.Fatalf("Failed to create account: %v", err)
	}

	// Check if user wants to activate immediately
	activeFlag, _ := cmd.Flags().GetBool("active")
	if activeFlag {
		acc.Activate()
	}

	// Step 7: Save to database
	ctx := context.Background()
	savedAcc, err := repo.Create(ctx, acc)
	if err != nil {
		log.Fatalf("Failed to save account: %v", err)
	}

	// Success!
	fmt.Println("\n✓ Account added successfully!")
	fmt.Printf("  UUID: %s\n", savedAcc.UUID)
	fmt.Printf("  Email: %s\n", savedAcc.Email)
	fmt.Printf("  Folder: %s\n", savedAcc.Folder)
	fmt.Printf("  Status: %s\n", func() string {
		if savedAcc.Active {
			return "ACTIVE (will be monitored)"
		}
		return "INACTIVE (will not be monitored)"
	}())

	// Notify daemon to reload if account is active
	if savedAcc.Active {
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
			fmt.Println("✓ Daemon reloaded - account monitoring started")
		} else {
			// Daemon not running (graceful case)
			fmt.Println("\nNote: Daemon not running. Changes will apply on next start.")
		}
	}

	if !savedAcc.Active {
		fmt.Println("\nTo start monitoring this account:")
		fmt.Printf("  idler activate %s\n", savedAcc.Email)
	}
}
