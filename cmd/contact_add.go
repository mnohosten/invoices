package cmd

import (
	"fmt"
	"invoices/db"
	"strings"

	"github.com/AlecAivazis/survey/v2"
	"github.com/spf13/cobra"
)

var contactAddCmd = &cobra.Command{
	Use:   "contact:add",
	Short: "Add a new contact for invoice matching",
	Long: `Add a new contact with details that will be used to match invoices.
Contacts can be linked to email accounts for automated invoice processing.`,
	Example: `  # Add a contact interactively
  invoices contact:add

  # Add a contact with flags
  invoices contact:add --name "John Doe" --company-id "12345" --vat-id "CZ12345"`,
	Run: runContactAdd,
}

func init() {
	rootCmd.AddCommand(contactAddCmd)

	// Define flags for non-interactive mode
	contactAddCmd.Flags().StringP("name", "n", "", "Contact name (required)")
	contactAddCmd.Flags().StringP("company-id", "c", "", "Company ID")
	contactAddCmd.Flags().String("vat-id", "", "VAT ID")
	contactAddCmd.Flags().StringP("address", "a", "", "Address")
	contactAddCmd.Flags().String("city", "", "City")
	contactAddCmd.Flags().String("postal-code", "", "Postal code")
	contactAddCmd.Flags().String("country", "", "Country")
	contactAddCmd.Flags().IntSliceP("accounts", "e", []int{}, "Email account IDs to link (comma-separated)")
}

func runContactAdd(cmd *cobra.Command, args []string) {
	// Setup signal handler for graceful Ctrl+C
	ctx, _ := SetupSignalHandler()

	// Initialize database
	if err := db.Initialize(); err != nil {
		CheckError(fmt.Errorf("database initialization failed: %w", err))
	}
	defer db.Close()

	// Check if name flag is provided (non-interactive mode)
	name, _ := cmd.Flags().GetString("name")

	var contact struct {
		Name       string
		CompanyID  string
		VatID      string
		Address    string
		City       string
		PostalCode string
		Country    string
		AccountIDs []int
	}

	if name != "" {
		// Non-interactive mode - use flags
		contact.Name = name
		contact.CompanyID, _ = cmd.Flags().GetString("company-id")
		contact.VatID, _ = cmd.Flags().GetString("vat-id")
		contact.Address, _ = cmd.Flags().GetString("address")
		contact.City, _ = cmd.Flags().GetString("city")
		contact.PostalCode, _ = cmd.Flags().GetString("postal-code")
		contact.Country, _ = cmd.Flags().GetString("country")
		contact.AccountIDs, _ = cmd.Flags().GetIntSlice("accounts")
	} else {
		// Interactive mode
		fmt.Println("📋 Add New Contact")
		fmt.Println()

		questions := []*survey.Question{
			{
				Name: "name",
				Prompt: &survey.Input{
					Message: "Contact Name:",
					Help:    "Full name of the person or company",
				},
				Validate: survey.Required,
			},
			{
				Name: "companyid",
				Prompt: &survey.Input{
					Message: "Company ID:",
					Help:    "Company registration number (optional)",
				},
			},
			{
				Name: "vatid",
				Prompt: &survey.Input{
					Message: "VAT ID:",
					Help:    "VAT identification number (optional)",
				},
			},
			{
				Name: "address",
				Prompt: &survey.Input{
					Message: "Address:",
					Help:    "Street address (optional)",
				},
			},
			{
				Name: "city",
				Prompt: &survey.Input{
					Message: "City:",
					Help:    "City name (optional)",
				},
			},
			{
				Name: "postalcode",
				Prompt: &survey.Input{
					Message: "Postal Code:",
					Help:    "Postal/ZIP code (optional)",
				},
			},
			{
				Name: "country",
				Prompt: &survey.Input{
					Message: "Country:",
					Help:    "Country name (optional)",
				},
			},
		}

		answers := struct {
			Name       string
			CompanyID  string `survey:"companyid"`
			VatID      string `survey:"vatid"`
			Address    string
			City       string
			PostalCode string `survey:"postalcode"`
			Country    string
		}{}

		err := survey.Ask(questions, &answers, survey.WithIcons(func(icons *survey.IconSet) {
			icons.Question.Text = "❓"
		}))

		if err != nil {
			// Check if context was cancelled (Ctrl+C)
			select {
			case <-ctx.Done():
				fmt.Println("\n⚠️  Operation cancelled")
				return
			default:
				CheckError(err)
			}
		}

		contact.Name = answers.Name
		contact.CompanyID = answers.CompanyID
		contact.VatID = answers.VatID
		contact.Address = answers.Address
		contact.City = answers.City
		contact.PostalCode = answers.PostalCode
		contact.Country = answers.Country

		// Ask about linking to email accounts
		fmt.Println()
		accounts, err := db.GetAllImapAccounts()
		if err != nil {
			CheckError(fmt.Errorf("failed to get email accounts: %w", err))
		}

		if len(accounts) > 0 {
			var linkAccounts bool
			linkPrompt := &survey.Confirm{
				Message: "Link this contact to email accounts?",
				Default: true,
			}
			err = survey.AskOne(linkPrompt, &linkAccounts)
			if err != nil {
				select {
				case <-ctx.Done():
					fmt.Println("\n⚠️  Operation cancelled")
					return
				default:
					CheckError(err)
				}
			}

			if linkAccounts {
				// Build account options
				var accountOptions []string
				for _, acc := range accounts {
					accountOptions = append(accountOptions, fmt.Sprintf("%s (ID: %d)", acc.Email, acc.ID))
				}

				var selectedAccounts []string
				accountPrompt := &survey.MultiSelect{
					Message: "Select email accounts:",
					Options: accountOptions,
				}
				err = survey.AskOne(accountPrompt, &selectedAccounts)
				if err != nil {
					select {
					case <-ctx.Done():
						fmt.Println("\n⚠️  Operation cancelled")
						return
					default:
						CheckError(err)
					}
				}

				// Extract account IDs from selections
				for _, selected := range selectedAccounts {
					for _, acc := range accounts {
						if strings.Contains(selected, fmt.Sprintf("(ID: %d)", acc.ID)) {
							contact.AccountIDs = append(contact.AccountIDs, int(acc.ID))
							break
						}
					}
				}
			}
		}
	}

	// Save contact to database
	var companyIDPtr, vatIDPtr, addressPtr, cityPtr, postalCodePtr, countryPtr *string
	if contact.CompanyID != "" {
		companyIDPtr = &contact.CompanyID
	}
	if contact.VatID != "" {
		vatIDPtr = &contact.VatID
	}
	if contact.Address != "" {
		addressPtr = &contact.Address
	}
	if contact.City != "" {
		cityPtr = &contact.City
	}
	if contact.PostalCode != "" {
		postalCodePtr = &contact.PostalCode
	}
	if contact.Country != "" {
		countryPtr = &contact.Country
	}

	contactID, err := db.AddContact(
		contact.Name,
		companyIDPtr,
		vatIDPtr,
		addressPtr,
		cityPtr,
		postalCodePtr,
		countryPtr,
	)
	if err != nil {
		CheckError(fmt.Errorf("failed to add contact: %w", err))
	}

	fmt.Println()
	fmt.Printf("✅ Contact added successfully (ID: %d)\n", contactID)

	// Link to accounts if any were selected
	if len(contact.AccountIDs) > 0 {
		fmt.Println()
		fmt.Println("🔗 Linking contact to email accounts...")
		for _, accountID := range contact.AccountIDs {
			err := db.LinkContactToAccount(accountID, int(contactID))
			if err != nil {
				fmt.Printf("⚠️  Failed to link to account ID %d: %v\n", accountID, err)
			} else {
				// Get account email for display
				account, err := db.GetAllImapAccounts()
				if err == nil {
					for _, acc := range account {
						if int(acc.ID) == accountID {
							fmt.Printf("   ✓ Linked to %s\n", acc.Email)
							break
						}
					}
				}
			}
		}
	}

	// Display summary
	fmt.Println()
	fmt.Println("📄 Contact Details:")
	fmt.Printf("   Name: %s\n", contact.Name)
	if contact.CompanyID != "" {
		fmt.Printf("   Company ID: %s\n", contact.CompanyID)
	}
	if contact.VatID != "" {
		fmt.Printf("   VAT ID: %s\n", contact.VatID)
	}
	if contact.Address != "" {
		fmt.Printf("   Address: %s\n", contact.Address)
	}
	if contact.City != "" {
		fmt.Printf("   City: %s\n", contact.City)
	}
	if contact.PostalCode != "" {
		fmt.Printf("   Postal Code: %s\n", contact.PostalCode)
	}
	if contact.Country != "" {
		fmt.Printf("   Country: %s\n", contact.Country)
	}
}
