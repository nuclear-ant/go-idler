package commands

import (
	"log"
	"os"

	"github.com/spf13/cobra"
)

// rootCmd represents the base command when called without any subcommands
var rootCmd = &cobra.Command{
	Use:   "idler",
	Short: "go-idler - IMAP IDLE monitoring daemon",
	Long: `go-idler is a daemon that monitors multiple email accounts via IMAP IDLE
and broadcasts incoming emails in real-time.

Features:
  - Multi-account IMAP monitoring
  - Real-time push notifications via IMAP IDLE
  - OAuth2 support (Gmail, Outlook)
  - Encrypted credential storage
  - WebSocket broadcasting (future)`,
}

// Execute adds all child commands to the root command and sets flags appropriately.
// This is called by main.main(). It only needs to happen once to the rootCmd.
func Execute() {
	// Set up flags and configuration
	// cobra uses PersistentFlags for flags that apply to all subcommands
	rootCmd.PersistentFlags().StringP("config", "c", "./config.yaml", "config file path")
	rootCmd.PersistentFlags().String("log-level", "", "log level (debug, info, warn, error)")

	// Execute the command
	if err := rootCmd.Execute(); err != nil {
		log.Printf("Error: %v", err)
		os.Exit(1)
	}
}
