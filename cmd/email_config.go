package cmd

import (
	"crypto/tls"
	"fmt"
	"invoices/db"
	"sort"
	"strconv"

	"github.com/AlecAivazis/survey/v2"
	"github.com/emersion/go-imap"
	"github.com/emersion/go-imap/client"
	"github.com/spf13/cobra"
)

// IMAP provider presets
var imapPresets = map[string]struct {
	host string
	port int
	ssl  bool
}{
	"Gmail":        {"imap.gmail.com", 993, true},
	"Outlook/Live": {"outlook.office365.com", 993, true},
	"Yahoo":        {"imap.mail.yahoo.com", 993, true},
	"iCloud":       {"imap.mail.me.com", 993, true},
	"Custom":       {"", 993, true},
}

// emailConfigCmd represents the email:config command
var emailConfigCmd = &cobra.Command{
	Use:   "email:config [email]",
	Short: "Configure or update IMAP email account",
	Long: `Add or update IMAP email account configuration.

This command provides an interactive wizard to configure your email account.
You can also use flags for non-interactive configuration.

This command will:
- Guide you through IMAP account setup
- Verify connection by testing access to your account
- Let you select which mailboxes to monitor for PDF attachments
- Update existing accounts or create new ones

If an account with the same email already exists, it will be updated with
the new configuration and you can change which mailboxes to monitor.`,
	Example: `  # Interactive mode (create or update)
  invoices email:config
  invoices email:config user@example.com

  # Non-interactive mode with flags
  invoices email:config user@example.com --host imap.example.com --port 993 --password secret
  invoices email:config user@gmail.com --host imap.gmail.com --password app-password`,
	Args: cobra.MaximumNArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		// Setup signal handler for Ctrl+C
		ctx, cancel := SetupSignalHandler()
		defer cancel()

		verbose, _ := cmd.Flags().GetBool("verbose")

		// Check if we're in interactive mode (no flags provided)
		interactive := !cmd.Flags().Changed("host") && !cmd.Flags().Changed("password")

		var email, host, username, password string
		var port int
		var useSSL bool
		var existingAccount *db.ImapAccount

		if verbose {
			fmt.Println("[Verbose] Initializing database...")
		}

		// Initialize database early so we can check for existing accounts
		if err := db.Initialize(); err != nil {
			CheckError(fmt.Errorf("database initialization failed: %w", err))
		}
		defer db.Close()

		if interactive {
			// Interactive mode
			fmt.Println("╔══════════════════════════════════════════════╗")
			fmt.Println("║   IMAP Email Account Configuration Wizard   ║")
			fmt.Println("╚══════════════════════════════════════════════╝")
			fmt.Println()

			// Check if cancelled
			select {
			case <-ctx.Done():
				fmt.Println("Operation cancelled.")
				return
			default:
			}

			// Get email
			if len(args) > 0 {
				email = args[0]
				fmt.Printf("Email address: %s\n", email)
			} else {
				emailPrompt := &survey.Input{
					Message: "Email address:",
					Help:    "Enter the email address you want to configure (e.g., user@example.com)",
				}
				if err := survey.AskOne(emailPrompt, &email, survey.WithValidator(survey.Required)); err != nil {
					if err.Error() == "interrupt" {
						fmt.Println("\nOperation cancelled.")
						return
					}
					CheckError(err)
				}
			}

			// Check if account already exists
			existingAccount, _ = db.GetImapAccount(email)
			if existingAccount != nil {
				fmt.Println()
				fmt.Printf("⚠ Account '%s' already exists!\n", email)
				fmt.Println()
				fmt.Println("Current configuration:")
				fmt.Printf("  Host:     %s:%d\n", existingAccount.ImapHost, existingAccount.ImapPort)
				fmt.Printf("  Username: %s\n", existingAccount.Username)
				fmt.Printf("  SSL/TLS:  %v\n", existingAccount.UseSSL)

				// Get current mailboxes
				currentMailboxes, err := db.GetMailboxes(existingAccount.ID)
				if err == nil && len(currentMailboxes) > 0 {
					fmt.Println("  Mailboxes:")
					for _, mb := range currentMailboxes {
						fmt.Printf("    - %s\n", mb.MailboxName)
					}
				}
				fmt.Println()

				// Ask what to update
				var updateChoice string
				updatePrompt := &survey.Select{
					Message: "What would you like to update?",
					Options: []string{
						"Update mailboxes only",
						"Update credentials and mailboxes",
						"Cancel",
					},
					Default: "Update mailboxes only",
				}
				if err := survey.AskOne(updatePrompt, &updateChoice); err != nil {
					if err.Error() == "interrupt" {
						fmt.Println("\nOperation cancelled.")
						return
					}
					CheckError(err)
				}

				if updateChoice == "Cancel" {
					fmt.Println("Configuration cancelled.")
					return
				}

				if updateChoice == "Update mailboxes only" {
					// Use existing credentials, skip to mailbox selection
					host = existingAccount.ImapHost
					port = existingAccount.ImapPort
					username = existingAccount.Username
					password = existingAccount.Password
					useSSL = existingAccount.UseSSL

					// We'll skip the credential prompts and go straight to connection test
					goto skipCredentialPrompts
				}

				// If "Update credentials and mailboxes" was selected, continue with prompts below
				fmt.Println()
				fmt.Println("Please enter new credentials:")
				fmt.Println()
			}

			// Select provider preset
			var provider string
			providerPrompt := &survey.Select{
				Message: "Select your email provider:",
				Options: []string{"Gmail", "Outlook/Live", "Yahoo", "iCloud", "Custom"},
				Default: "Gmail",
			}
			if err := survey.AskOne(providerPrompt, &provider); err != nil {
				if err.Error() == "interrupt" {
					fmt.Println("\nOperation cancelled.")
					return
				}
				CheckError(err)
			}

			preset := imapPresets[provider]
			host = preset.host
			port = preset.port
			useSSL = preset.ssl

			// If custom, ask for details
			if provider == "Custom" {
				hostPrompt := &survey.Input{
					Message: "IMAP server host:",
					Help:    "Enter the IMAP server hostname (e.g., imap.example.com)",
				}
				if err := survey.AskOne(hostPrompt, &host, survey.WithValidator(survey.Required)); err != nil {
					if err.Error() == "interrupt" {
						fmt.Println("\nOperation cancelled.")
						return
					}
					CheckError(err)
				}

				portPrompt := &survey.Input{
					Message: "IMAP server port:",
					Default: "993",
					Help:    "Enter the IMAP server port (usually 993 for SSL/TLS or 143 for non-SSL)",
				}
				var portStr string
				if err := survey.AskOne(portPrompt, &portStr); err != nil {
					if err.Error() == "interrupt" {
						fmt.Println("\nOperation cancelled.")
						return
					}
					CheckError(err)
				}
				port, _ = strconv.Atoi(portStr)

				sslPrompt := &survey.Confirm{
					Message: "Use SSL/TLS?",
					Default: true,
					Help:    "SSL/TLS is recommended for secure connections",
				}
				if err := survey.AskOne(sslPrompt, &useSSL); err != nil {
					if err.Error() == "interrupt" {
						fmt.Println("\nOperation cancelled.")
						return
					}
					CheckError(err)
				}
			} else {
				fmt.Printf("Using preset: %s (host: %s, port: %d, SSL: %v)\n", provider, host, port, useSSL)
			}

			// Get username (default to email)
			usernamePrompt := &survey.Input{
				Message: "IMAP username:",
				Default: email,
				Help:    "Usually the same as your email address",
			}
			if err := survey.AskOne(usernamePrompt, &username); err != nil {
				if err.Error() == "interrupt" {
					fmt.Println("\nOperation cancelled.")
					return
				}
				CheckError(err)
			}

			// Get password
			passwordPrompt := &survey.Password{
				Message: "IMAP password:",
				Help:    "For Gmail/Outlook, use an app-specific password. Your password is stored locally in SQLite.",
			}
			if err := survey.AskOne(passwordPrompt, &password, survey.WithValidator(survey.Required)); err != nil {
				if err.Error() == "interrupt" {
					fmt.Println("\nOperation cancelled.")
					return
				}
				CheckError(err)
			}

			fmt.Println()
			fmt.Println("Configuration summary:")
			fmt.Printf("  Email:    %s\n", email)
			fmt.Printf("  Host:     %s:%d\n", host, port)
			fmt.Printf("  Username: %s\n", username)
			fmt.Printf("  SSL/TLS:  %v\n", useSSL)
			fmt.Println()

			// Confirm before proceeding
			var proceed bool
			confirmPrompt := &survey.Confirm{
				Message: "Test connection and save this configuration?",
				Default: true,
			}
			if err := survey.AskOne(confirmPrompt, &proceed); err != nil {
				if err.Error() == "interrupt" {
					fmt.Println("\nOperation cancelled.")
					return
				}
				CheckError(err)
			}

			if !proceed {
				fmt.Println("Configuration cancelled.")
				return
			}
		} else {
			// Non-interactive mode (flags provided)
			if len(args) == 0 {
				CheckError(fmt.Errorf("email address is required in non-interactive mode"))
			}
			email = args[0]

			host, _ = cmd.Flags().GetString("host")
			port, _ = cmd.Flags().GetInt("port")
			username, _ = cmd.Flags().GetString("username")
			password, _ = cmd.Flags().GetString("password")
			useSSL, _ = cmd.Flags().GetBool("ssl")

			// Use email as username if not provided
			if username == "" {
				username = email
			}

			if host == "" || password == "" {
				CheckError(fmt.Errorf("--host and --password are required in non-interactive mode"))
			}
		}

	skipCredentialPrompts:

		// Check if account already exists (if not already checked in interactive mode)
		if existingAccount == nil {
			existingAccount, _ = db.GetImapAccount(email)
		}
		isUpdate := existingAccount != nil

		if isUpdate && verbose {
			fmt.Printf("[Verbose] Account already exists (ID: %d), will update configuration\n", existingAccount.ID)
		}

		fmt.Println()
		fmt.Println("Testing IMAP connection...")

		// Verify connection first
		if verbose {
			fmt.Printf("[Verbose] Testing connection to %s:%d...\n", host, port)
		}

		c, err := verifyImapConnection(host, port, username, password, useSSL, verbose)
		if err != nil {
			CheckError(fmt.Errorf("IMAP connection verification failed: %w", err))
		}
		defer c.Logout()

		fmt.Println("✓ Connection verified successfully!")

		// List available mailboxes
		availableMailboxes, err := listAvailableMailboxes(c, verbose)
		if err != nil {
			CheckError(fmt.Errorf("failed to list mailboxes: %w", err))
		}

		// Get current mailboxes if updating
		var currentMailboxNames []string
		if isUpdate {
			currentMailboxes, err := db.GetMailboxes(existingAccount.ID)
			if err != nil {
				CheckError(fmt.Errorf("failed to get current mailboxes: %w", err))
			}
			for _, mb := range currentMailboxes {
				currentMailboxNames = append(currentMailboxNames, mb.MailboxName)
			}
		}

		// Close IMAP connection before interactive prompts
		if err := c.Logout(); err != nil {
			if verbose {
				fmt.Printf("[Verbose] Logout warning: %v\n", err)
			}
		}

		// Select mailboxes interactively
		var selectedMailboxes []string
		if interactive {
			selectedMailboxes, err = selectMailboxesInteractive(availableMailboxes, currentMailboxNames)
			if err != nil {
				CheckError(err)
			}
		} else {
			// In non-interactive mode, keep current mailboxes or default to INBOX
			if isUpdate && len(currentMailboxNames) > 0 {
				selectedMailboxes = currentMailboxNames
				fmt.Printf("Note: Keeping existing mailboxes. Use interactive mode to change mailbox selection.\n")
			} else {
				selectedMailboxes = []string{"INBOX"}
			}
		}

		// Save to database
		if verbose {
			fmt.Println("[Verbose] Saving account to database...")
		}

		var accountID int64
		if isUpdate {
			// Update existing account
			if err := db.UpdateImapAccount(existingAccount.ID, host, port, username, password, useSSL); err != nil {
				CheckError(fmt.Errorf("failed to update account: %w", err))
			}
			accountID = existingAccount.ID

			// Sync mailboxes
			if err := db.SyncMailboxes(accountID, selectedMailboxes); err != nil {
				CheckError(fmt.Errorf("failed to sync mailboxes: %w", err))
			}

			fmt.Println()
			fmt.Printf("✓ Account updated successfully! ID: %d\n", accountID)
		} else {
			// Create new account
			accountID, err = db.AddImapAccount(email, host, port, username, password, useSSL, selectedMailboxes)
			if err != nil {
				CheckError(err)
			}

			fmt.Println()
			fmt.Printf("✓ Account configured successfully! ID: %d\n", accountID)
		}

		// Display selected mailboxes
		fmt.Printf("✓ Monitoring %d mailbox(es):\n", len(selectedMailboxes))
		for _, mb := range selectedMailboxes {
			fmt.Printf("  - %s\n", mb)
		}
		fmt.Println()
		fmt.Println("You can now run 'invoices email:fetch' to download PDF attachments!")
	},
}

// verifyImapConnection tests IMAP connection and returns connected client
func verifyImapConnection(host string, port int, username, password string, useSSL bool, verbose bool) (*client.Client, error) {
	addr := fmt.Sprintf("%s:%d", host, port)

	if verbose {
		fmt.Printf("[Verbose] Connecting to %s (SSL: %v)...\n", addr, useSSL)
	}

	// Connect to IMAP server
	var c *client.Client
	var err error

	if useSSL {
		c, err = client.DialTLS(addr, &tls.Config{})
	} else {
		c, err = client.Dial(addr)
	}

	if err != nil {
		return nil, fmt.Errorf("failed to connect: %w", err)
	}

	if verbose {
		fmt.Println("[Verbose] Authenticating...")
	}

	// Login
	if err := c.Login(username, password); err != nil {
		c.Logout()
		return nil, fmt.Errorf("authentication failed: %w", err)
	}

	if verbose {
		fmt.Println("[Verbose] Selecting INBOX to verify access...")
	}

	// Try to select INBOX to verify full access
	if _, err := c.Select("INBOX", false); err != nil {
		c.Logout()
		return nil, fmt.Errorf("failed to select INBOX: %w", err)
	}

	return c, nil
}

// listAvailableMailboxes retrieves all available mailboxes from IMAP server
func listAvailableMailboxes(c *client.Client, verbose bool) ([]string, error) {
	if verbose {
		fmt.Println("[Verbose] Listing available mailboxes...")
	}

	mailboxes := make(chan *imap.MailboxInfo, 100)
	done := make(chan error, 1)

	go func() {
		done <- c.List("", "*", mailboxes)
	}()

	var mailboxNames []string
	for m := range mailboxes {
		// Skip mailboxes with \Noselect attribute (they can't be selected)
		hasNoSelect := false
		for _, attr := range m.Attributes {
			if attr == "\\Noselect" {
				hasNoSelect = true
				break
			}
		}
		if !hasNoSelect {
			mailboxNames = append(mailboxNames, m.Name)
		}
	}

	if err := <-done; err != nil {
		return nil, fmt.Errorf("failed to list mailboxes: %w", err)
	}

	// Sort mailboxes alphabetically, but put INBOX first
	sort.Slice(mailboxNames, func(i, j int) bool {
		if mailboxNames[i] == "INBOX" {
			return true
		}
		if mailboxNames[j] == "INBOX" {
			return false
		}
		return mailboxNames[i] < mailboxNames[j]
	})

	if verbose {
		fmt.Printf("[Verbose] Found %d mailboxes\n", len(mailboxNames))
	}

	return mailboxNames, nil
}

// selectMailboxesInteractive prompts user to select mailboxes
func selectMailboxesInteractive(availableMailboxes []string, currentMailboxes []string) ([]string, error) {
	if len(availableMailboxes) == 0 {
		return []string{"INBOX"}, nil
	}

	fmt.Println()
	fmt.Printf("Found %d mailboxes on the server.\n", len(availableMailboxes))
	fmt.Println()

	// Prepare default selections (current mailboxes if updating, or just INBOX if creating)
	var defaults []string
	if len(currentMailboxes) > 0 {
		defaults = currentMailboxes
	} else {
		defaults = []string{"INBOX"}
	}

	var selectedMailboxes []string
	prompt := &survey.MultiSelect{
		Message: "Select mailboxes to monitor for PDF attachments:",
		Options: availableMailboxes,
		Default: defaults,
		Help:    "Use space to select/deselect, enter to confirm. Select the mailboxes where you receive invoices with PDF attachments.",
	}

	if err := survey.AskOne(prompt, &selectedMailboxes); err != nil {
		if err.Error() == "interrupt" {
			return nil, fmt.Errorf("operation cancelled")
		}
		return nil, err
	}

	if len(selectedMailboxes) == 0 {
		fmt.Println("No mailboxes selected. Defaulting to INBOX.")
		selectedMailboxes = []string{"INBOX"}
	}

	return selectedMailboxes, nil
}

func init() {
	// Register this command with the root command
	rootCmd.AddCommand(emailConfigCmd)

	// Command-specific flags (all optional for interactive mode)
	emailConfigCmd.Flags().StringP("host", "H", "", "IMAP server host (e.g., imap.gmail.com)")
	emailConfigCmd.Flags().IntP("port", "p", 993, "IMAP server port (default: 993)")
	emailConfigCmd.Flags().StringP("username", "u", "", "IMAP username (defaults to email if not provided)")
	emailConfigCmd.Flags().StringP("password", "P", "", "IMAP password")
	emailConfigCmd.Flags().BoolP("ssl", "s", true, "Use SSL/TLS connection (default: true)")

	// Don't mark flags as required - they're optional in interactive mode
}
