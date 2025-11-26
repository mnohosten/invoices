package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

// listCmd represents the list command
// Similar to Symfony Console Command classes
var listCmd = &cobra.Command{
	Use:   "list",
	Short: "List all invoices",
	Long: `Lists all invoices in the system.

This command displays a table of all invoices with their details.
You can filter by status, date range, or customer.`,
	Example: `  invoices list
  invoices list --status paid
  invoices list --customer "John Doe"`,
	Run: func(cmd *cobra.Command, args []string) {
		// Get flag values
		status, _ := cmd.Flags().GetString("status")
		customer, _ := cmd.Flags().GetString("customer")
		limit, _ := cmd.Flags().GetInt("limit")
		verbose, _ := cmd.Flags().GetBool("verbose")

		// Command logic
		fmt.Println("Listing invoices...")

		if status != "" {
			fmt.Printf("Filtering by status: %s\n", status)
		}

		if customer != "" {
			fmt.Printf("Filtering by customer: %s\n", customer)
		}

		if verbose {
			fmt.Println("Verbose mode enabled")
		}

		// Example output
		fmt.Println("\nID    | Customer      | Amount  | Status  | Date")
		fmt.Println("------+---------------+---------+---------+------------")
		fmt.Println("001   | John Doe      | $150.00 | paid    | 2024-11-01")
		fmt.Println("002   | Jane Smith    | $275.50 | pending | 2024-11-05")
		fmt.Println("003   | Bob Johnson   | $500.00 | paid    | 2024-11-08")

		fmt.Printf("\nShowing up to %d invoices\n", limit)
	},
}

func init() {
	// Register this command with the root command
	rootCmd.AddCommand(listCmd)

	// Command-specific flags
	listCmd.Flags().StringP("status", "s", "", "Filter by status (paid, pending, overdue)")
	listCmd.Flags().StringP("customer", "c", "", "Filter by customer name")
	listCmd.Flags().IntP("limit", "l", 100, "Maximum number of invoices to display")
}
