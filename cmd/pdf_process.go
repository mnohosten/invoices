package cmd

import (
	"fmt"
	"invoices/db"
	"invoices/services"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/AlecAivazis/survey/v2"
	"github.com/spf13/cobra"
)

var pdfProcessCmd = &cobra.Command{
	Use:   "pdf:process",
	Short: "Process PDF files with OpenAI for invoice detection",
	Long: `Analyze PDF files in storage folders using OpenAI to identify invoices
and match them to configured contacts. Invoices are moved to invoices/ folder,
non-invoices to rejected/ folder. Already processed files are skipped to save costs.`,
	Example: `  # Process PDFs interactively
  invoices pdf:process

  # Process specific account
  invoices pdf:process --account "user@example.com"

  # Force reprocess already processed files
  invoices pdf:process --force

  # Dry run (preview without making changes)
  invoices pdf:process --dry-run`,
	Run: runPDFProcess,
}

func init() {
	rootCmd.AddCommand(pdfProcessCmd)

	pdfProcessCmd.Flags().StringP("account", "a", "", "Process specific email account")
	pdfProcessCmd.Flags().BoolP("force", "f", false, "Reprocess already processed files")
	pdfProcessCmd.Flags().Bool("dry-run", false, "Preview without making changes")
}

func runPDFProcess(cmd *cobra.Command, args []string) {
	ctx, _ := SetupSignalHandler()

	// Initialize database
	if err := db.Initialize(); err != nil {
		CheckError(fmt.Errorf("database initialization failed: %w", err))
	}
	defer db.Close()

	accountEmail, _ := cmd.Flags().GetString("account")
	force, _ := cmd.Flags().GetBool("force")
	dryRun, _ := cmd.Flags().GetBool("dry-run")

	if dryRun {
		fmt.Println("🔍 DRY RUN MODE - No changes will be made")
		fmt.Println()
	}

	fmt.Println("🤖 PDF Invoice Processing")
	fmt.Println()

	// Get all IMAP accounts
	accounts, err := db.GetAllImapAccounts()
	if err != nil {
		CheckError(fmt.Errorf("failed to get accounts: %w", err))
	}

	if len(accounts) == 0 {
		fmt.Println("❌ No email accounts configured.")
		fmt.Println("💡 Add an account with: invoices email:config")
		return
	}

	var selectedAccount db.ImapAccount

	if accountEmail != "" {
		// Find account by email
		found := false
		for _, acc := range accounts {
			if acc.Email == accountEmail {
				selectedAccount = acc
				found = true
				break
			}
		}
		if !found {
			CheckError(fmt.Errorf("account not found: %s", accountEmail))
		}
	} else {
		// Interactive account selection
		if len(accounts) == 1 {
			selectedAccount = accounts[0]
			fmt.Printf("📧 Processing account: %s\n\n", selectedAccount.Email)
		} else {
			var accountOptions []string
			for _, acc := range accounts {
				accountOptions = append(accountOptions, acc.Email)
			}

			var selected string
			prompt := &survey.Select{
				Message: "Select email account to process:",
				Options: accountOptions,
			}

			err := survey.AskOne(prompt, &selected)
			if err != nil {
				select {
				case <-ctx.Done():
					fmt.Println("\n⚠️  Operation cancelled")
					return
				default:
					CheckError(err)
				}
			}

			for _, acc := range accounts {
				if acc.Email == selected {
					selectedAccount = acc
					break
				}
			}
		}
	}

	// Get contacts for this account
	contacts, err := db.GetContactsForAccount(int(selectedAccount.ID))
	if err != nil {
		CheckError(fmt.Errorf("failed to get contacts: %w", err))
	}

	if len(contacts) == 0 {
		fmt.Println("⚠️  No contacts configured for this account.")
		fmt.Println("💡 Add a contact with: invoices contact:add")
		fmt.Println()

		var proceed bool
		prompt := &survey.Confirm{
			Message: "Continue without contact matching (only detect invoices)?",
			Default: false,
		}
		err := survey.AskOne(prompt, &proceed)
		if err != nil || !proceed {
			return
		}
		fmt.Println()
	} else {
		fmt.Printf("✅ Found %d contact(s) for matching\n", len(contacts))
		for _, contact := range contacts {
			fmt.Printf("   • %s", contact.Name)
			if contact.CompanyID.Valid {
				fmt.Printf(" (Company ID: %s)", contact.CompanyID.String)
			}
			if contact.VatID.Valid {
				fmt.Printf(" (VAT ID: %s)", contact.VatID.String)
			}
			fmt.Println()
		}
		fmt.Println()
	}

	// Scan storage directory for PDFs
	storageDir := filepath.Join("./storage", selectedAccount.Email)
	if _, err := os.Stat(storageDir); os.IsNotExist(err) {
		fmt.Printf("❌ Storage directory not found: %s\n", storageDir)
		return
	}

	// Find all PDF files
	var pdfFiles []string
	err = filepath.Walk(storageDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() && strings.ToLower(filepath.Ext(path)) == ".pdf" {
			// Skip files already in invoices/ or rejected/ folders
			if !strings.Contains(path, "/invoices/") && !strings.Contains(path, "/rejected/") {
				pdfFiles = append(pdfFiles, path)
			}
		}
		return nil
	})

	if err != nil {
		CheckError(fmt.Errorf("failed to scan storage directory: %w", err))
	}

	if len(pdfFiles) == 0 {
		fmt.Println("📂 No unprocessed PDF files found.")
		return
	}

	fmt.Printf("📄 Found %d PDF file(s) to process\n\n", len(pdfFiles))

	// Processing statistics
	stats := struct {
		Total     int
		Processed int
		Skipped   int
		Invoices  int
		Rejected  int
		Errors    int
	}{
		Total: len(pdfFiles),
	}

	// Process each PDF
	for i, pdfPath := range pdfFiles {
		// Check for cancellation
		select {
		case <-ctx.Done():
			fmt.Println("\n⚠️  Operation cancelled by user")
			printSummary(stats)
			return
		default:
		}

		fmt.Printf("[%d/%d] Processing: %s\n", i+1, len(pdfFiles), filepath.Base(pdfPath))

		// Calculate file hash
		fileHash, err := services.CalculateFileHash(pdfPath)
		if err != nil {
			fmt.Printf("   ❌ Failed to calculate hash: %v\n\n", err)
			stats.Errors++
			continue
		}

		// Check if already processed
		if !force {
			isProcessed, err := db.IsFileProcessed(fileHash)
			if err != nil {
				fmt.Printf("   ⚠️  Failed to check processing status: %v\n", err)
			} else if isProcessed {
				fmt.Println("   ⏭️  Already processed, skipping...")
				fmt.Println()
				stats.Skipped++
				continue
			}
		}

		if dryRun {
			fmt.Println("   🔍 Would analyze with OpenAI (dry run)")
			fmt.Println()
			stats.Processed++
			continue
		}

		// Analyze with OpenAI
		fmt.Println("   🤖 Analyzing with OpenAI...")
		startTime := time.Now()

		result, err := services.AnalyzePDFAsInvoice(pdfPath, contacts)
		if err != nil {
			fmt.Printf("   ❌ Analysis failed: %v\n\n", err)
			stats.Errors++
			continue
		}

		duration := time.Since(startTime)
		fmt.Printf("   ⏱️  Analysis completed in %.1f seconds\n", duration.Seconds())

		// Display result
		if result.IsInvoice {
			fmt.Printf("   ✅ Identified as INVOICE (confidence: %.0f%%)\n", result.ConfidenceScore*100)
			if result.MatchedContactID != nil {
				// Map matched contact ID (1-based) to actual contact
				if *result.MatchedContactID > 0 && *result.MatchedContactID <= len(contacts) {
					matchedContact := contacts[*result.MatchedContactID-1]
					fmt.Printf("   🎯 Matched to: %s\n", matchedContact.Name)

					// Update matched contact ID to database ID
					dbContactID := matchedContact.ID
					result.MatchedContactID = &dbContactID
				}
			} else {
				fmt.Println("   ℹ️  No contact match")
			}
			stats.Invoices++
		} else {
			fmt.Printf("   ❌ Not an invoice (confidence: %.0f%%)\n", result.ConfidenceScore*100)
			stats.Rejected++
		}

		if result.MatchReason != "" {
			fmt.Printf("   💬 Reason: %s\n", result.MatchReason)
		}

		// Determine destination folder
		parentDir := filepath.Dir(pdfPath)
		var destDir string
		if result.IsInvoice {
			destDir = filepath.Join(parentDir, "invoices")
		} else {
			destDir = filepath.Join(parentDir, "rejected")
		}
		destPath := filepath.Join(destDir, filepath.Base(pdfPath))

		// Move file
		err = services.MovePDF(pdfPath, destPath)
		if err != nil {
			fmt.Printf("   ⚠️  Failed to move file: %v\n", err)
		} else {
			fmt.Printf("   📁 Moved to: %s\n", destDir)
		}

		// Record in database
		_, err = db.RecordProcessedFile(
			int(selectedAccount.ID),
			pdfPath,
			fileHash,
			result.IsInvoice,
			result.MatchedContactID,
			&result.ConfidenceScore,
			result.RawResponse,
			destPath,
		)

		if err != nil {
			fmt.Printf("   ⚠️  Failed to record in database: %v\n", err)
		}

		fmt.Println()
		stats.Processed++
	}

	// Print summary
	printSummary(stats)
}

func printSummary(stats struct {
	Total     int
	Processed int
	Skipped   int
	Invoices  int
	Rejected  int
	Errors    int
}) {
	fmt.Println("═══════════════════════════════════════════════════")
	fmt.Println("📊 Processing Summary")
	fmt.Println("═══════════════════════════════════════════════════")
	fmt.Printf("   Total files:      %d\n", stats.Total)
	fmt.Printf("   Processed:        %d\n", stats.Processed)
	fmt.Printf("   Skipped:          %d\n", stats.Skipped)
	fmt.Printf("   Invoices found:   %d\n", stats.Invoices)
	fmt.Printf("   Rejected:         %d\n", stats.Rejected)
	fmt.Printf("   Errors:           %d\n", stats.Errors)
	fmt.Println("═══════════════════════════════════════════════════")
}
