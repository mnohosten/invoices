package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

// createCmd represents the create command
// Demonstrates handling arguments and options
var createCmd = &cobra.Command{
	Use:   "create [customer-name]",
	Short: "Create a new invoice",
	Long: `Creates a new invoice for the specified customer.

This command requires a customer name and accepts additional
options for amount, due date, and description.`,
	Example: `  invoices create "John Doe" --amount 150.00 --description "Web development services"
  invoices create "Jane Smith" -a 275.50 -d "Consulting services" --due-date 2024-12-31`,
	Args: cobra.MinimumNArgs(1), // Requires at least one argument (customer name)
	Run: func(cmd *cobra.Command, args []string) {
		// Get the customer name from arguments
		customerName := args[0]

		// Get flag values
		amount, _ := cmd.Flags().GetFloat64("amount")
		description, _ := cmd.Flags().GetString("description")
		dueDate, _ := cmd.Flags().GetString("due-date")
		verbose, _ := cmd.Flags().GetBool("verbose")

		// Command logic
		fmt.Println("Creating new invoice...")
		fmt.Printf("Customer: %s\n", customerName)
		fmt.Printf("Amount: $%.2f\n", amount)

		if description != "" {
			fmt.Printf("Description: %s\n", description)
		}

		if dueDate != "" {
			fmt.Printf("Due Date: %s\n", dueDate)
		}

		if verbose {
			fmt.Println("\n[Verbose] Validating invoice data...")
			fmt.Println("[Verbose] Saving to database...")
		}

		// Simulate invoice creation
		invoiceID := "INV-2024-001"
		fmt.Printf("\nInvoice created successfully! ID: %s\n", invoiceID)
	},
}

func init() {
	// Register this command with the root command
	rootCmd.AddCommand(createCmd)

	// Command-specific flags
	createCmd.Flags().Float64P("amount", "a", 0.0, "Invoice amount (required)")
	createCmd.Flags().StringP("description", "d", "", "Invoice description")
	createCmd.Flags().String("due-date", "", "Due date (YYYY-MM-DD format)")

	// Mark required flags
	createCmd.MarkFlagRequired("amount")
}
