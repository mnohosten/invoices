package cmd

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "invoices",
	Short: "Invoice management console application",
	Long: `A console application for managing invoices.
Similar to Symfony Console, this application provides
various commands for invoice operations.`,
	Version: "1.0.0",
}

// Execute adds all child commands to the root command and sets flags appropriately.
// This is called by main.main(). It only needs to happen once to the rootCmd.
func Execute() error {
	return rootCmd.Execute()
}

func init() {
	// Global flags (available to all commands)
	rootCmd.PersistentFlags().BoolP("verbose", "v", false, "Enable verbose output")
	rootCmd.PersistentFlags().String("env", "dev", "Environment (dev, prod)")

	// Local flags (only for root command)
	rootCmd.Flags().BoolP("help", "h", false, "Display help information")
}

// Helper function to handle errors (similar to Symfony Console error handling)
func CheckError(err error) {
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

// SetupSignalHandler creates a context that gets cancelled on SIGINT or SIGTERM
// This allows commands to be gracefully cancelled with Ctrl+C
func SetupSignalHandler() (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(context.Background())

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)

	go func() {
		<-sigCh
		fmt.Println("\n\nReceived interrupt signal. Cancelling operation...")
		cancel()
	}()

	return ctx, cancel
}
