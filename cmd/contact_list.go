package cmd

import (
	"fmt"
	"invoices/db"
	"strings"

	"github.com/spf13/cobra"
)

var contactListCmd = &cobra.Command{
	Use:   "contact:list",
	Short: "List all contacts",
	Long:  `Display all contacts configured for invoice matching, including linked email accounts.`,
	Example: `  # List all contacts
  invoices contact:list

  # List contacts for a specific account
  invoices contact:list --account "user@example.com"`,
	Run: runContactList,
}

func init() {
	rootCmd.AddCommand(contactListCmd)

	// Define flags
	contactListCmd.Flags().StringP("account", "a", "", "Filter by email account")
}

func runContactList(cmd *cobra.Command, args []string) {
	// Initialize database
	if err := db.Initialize(); err != nil {
		CheckError(fmt.Errorf("database initialization failed: %w", err))
	}
	defer db.Close()

	accountFilter, _ := cmd.Flags().GetString("account")

	var contacts []*db.Contact
	var err error

	if accountFilter != "" {
		// Get account by email
		account, err := db.GetImapAccount(accountFilter)
		if err != nil {
			CheckError(fmt.Errorf("failed to find account: %w", err))
		}

		// Get contacts for this account
		contacts, err = db.GetContactsForAccount(int(account.ID))
		if err != nil {
			CheckError(fmt.Errorf("failed to get contacts for account: %w", err))
		}

		fmt.Printf("📇 Contacts for %s\n\n", accountFilter)
	} else {
		// Get all contacts
		contacts, err = db.GetAllContacts()
		if err != nil {
			CheckError(fmt.Errorf("failed to get contacts: %w", err))
		}

		fmt.Println("📇 All Contacts")
		fmt.Println()
	}

	if len(contacts) == 0 {
		fmt.Println("No contacts found.")
		fmt.Println()
		fmt.Println("💡 Add a contact with: invoices contact:add")
		return
	}

	// Display contacts
	for i, contact := range contacts {
		if i > 0 {
			fmt.Println(strings.Repeat("─", 60))
		}

		fmt.Printf("📌 Contact #%d (ID: %d)\n", i+1, contact.ID)
		fmt.Printf("   Name: %s\n", contact.Name)

		if contact.CompanyID.Valid {
			fmt.Printf("   Company ID: %s\n", contact.CompanyID.String)
		}
		if contact.VatID.Valid {
			fmt.Printf("   VAT ID: %s\n", contact.VatID.String)
		}
		if contact.Address.Valid {
			fmt.Printf("   Address: %s\n", contact.Address.String)
		}
		if contact.City.Valid {
			fmt.Printf("   City: %s\n", contact.City.String)
		}
		if contact.PostalCode.Valid {
			fmt.Printf("   Postal Code: %s\n", contact.PostalCode.String)
		}
		if contact.Country.Valid {
			fmt.Printf("   Country: %s\n", contact.Country.String)
		}

		// Get linked accounts
		accounts, err := db.GetAccountsForContact(contact.ID)
		if err != nil {
			fmt.Printf("   ⚠️  Error getting linked accounts: %v\n", err)
		} else if len(accounts) > 0 {
			fmt.Println("   Linked Accounts:")
			for _, acc := range accounts {
				fmt.Printf("      • %s\n", acc.Email)
			}
		} else {
			fmt.Println("   Linked Accounts: None")
		}

		fmt.Println()
	}

	// Summary
	fmt.Printf("Total: %d contact(s)\n", len(contacts))
}
