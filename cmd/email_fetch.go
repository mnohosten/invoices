package cmd

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"io"
	"io/ioutil"
	"invoices/db"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/AlecAivazis/survey/v2"
	"github.com/emersion/go-imap"
	"github.com/emersion/go-imap/client"
	"github.com/emersion/go-message/mail"
	"github.com/spf13/cobra"
)

// emailFetchCmd represents the email:fetch command
var emailFetchCmd = &cobra.Command{
	Use:   "email:fetch",
	Short: "Fetch emails and download PDF attachments (interactive)",
	Long: `Fetch emails from configured IMAP accounts and download PDF attachments.

This command provides an interactive interface to select which account to sync.
It shows detailed information about each email being processed.

This command will:
- Let you select which email account to sync
- Allow you to set a start date for first-time sync
- Show email details (From, Subject) as it processes
- Find emails with PDF attachments
- Download PDFs to ./storage/<email>/<YYYY-MM>/
- Track last read UID to avoid reprocessing emails`,
	Example: `  # Interactive mode
  go run main.go email:fetch

  # Or using the built binary
  invoices email:fetch`,
	Args: cobra.NoArgs,
	Run: func(cmd *cobra.Command, args []string) {
		// Setup signal handler for Ctrl+C
		ctx, cancel := SetupSignalHandler()
		defer cancel()

		// Initialize database
		if err := db.Initialize(); err != nil {
			CheckError(fmt.Errorf("database initialization failed: %w", err))
		}
		defer db.Close()

		// Get all IMAP accounts
		accounts, err := db.GetAllImapAccounts()
		if err != nil {
			CheckError(fmt.Errorf("failed to get accounts: %w", err))
		}

		if len(accounts) == 0 {
			fmt.Println("No email accounts configured.")
			fmt.Println("Please run 'email:config' command to add an account first.")
			return
		}

		fmt.Println("╔══════════════════════════════════════════════╗")
		fmt.Println("║      Email Fetch - PDF Attachment Sync       ║")
		fmt.Println("╚══════════════════════════════════════════════╝")
		fmt.Println()

		// Interactive account selection
		var selectedAccount *db.ImapAccount
		if len(accounts) == 1 {
			selectedAccount = &accounts[0]
			fmt.Printf("Using account: %s\n\n", selectedAccount.Email)
		} else {
			accountOptions := make([]string, len(accounts))
			for i, acc := range accounts {
				accountOptions[i] = acc.Email
			}

			var selectedEmail string
			prompt := &survey.Select{
				Message: "Select email account to sync:",
				Options: accountOptions,
			}
			if err := survey.AskOne(prompt, &selectedEmail); err != nil {
				if err.Error() == "interrupt" {
					fmt.Println("\nOperation cancelled.")
					return
				}
				CheckError(err)
			}

			// Find selected account
			for i := range accounts {
				if accounts[i].Email == selectedEmail {
					selectedAccount = &accounts[i]
					break
				}
			}
		}

		if selectedAccount == nil {
			CheckError(fmt.Errorf("no account selected"))
		}

		// Get mailboxes for the selected account
		mailboxes, err := db.GetMailboxes(selectedAccount.ID)
		if err != nil {
			CheckError(fmt.Errorf("failed to get mailboxes: %w", err))
		}

		if len(mailboxes) == 0 {
			CheckError(fmt.Errorf("no mailboxes configured for account"))
		}

		// Check if this is first time sync (last_read_uid = 0)
		var startDate *time.Time
		if mailboxes[0].LastReadUID == 0 {
			fmt.Println("This is the first time syncing this account.")
			fmt.Println("You can specify a start date to fetch emails from.")
			fmt.Println()

			var dateStr string
			datePrompt := &survey.Input{
				Message: "Start date (YYYY-MM-DD) or press Enter to fetch all emails:",
				Help:    "Enter a date like 2024-12-31 to only fetch emails from that date onwards",
			}
			if err := survey.AskOne(datePrompt, &dateStr); err != nil {
				if err.Error() == "interrupt" {
					fmt.Println("\nOperation cancelled.")
					return
				}
				CheckError(err)
			}

			if dateStr != "" {
				parsedDate, err := time.Parse("2006-01-02", dateStr)
				if err != nil {
					fmt.Printf("Warning: Invalid date format, will fetch all emails. Error: %v\n", err)
				} else {
					startDate = &parsedDate
					fmt.Printf("Will fetch emails from %s onwards\n\n", parsedDate.Format("January 2, 2006"))
				}
			} else {
				fmt.Println("Will fetch all emails from the beginning\n")
			}
		}

		fmt.Printf("Starting sync for: %s\n", selectedAccount.Email)
		fmt.Println("────────────────────────────────────────────────")
		fmt.Println()

		// Process the account
		pdfs, err := processAccountInteractive(ctx, selectedAccount, startDate)
		if err != nil {
			if err.Error() == "operation cancelled" {
				fmt.Println("\nSync cancelled by user.")
				return
			}
			CheckError(fmt.Errorf("failed to process account: %w", err))
		}

		fmt.Println()
		fmt.Println("════════════════════════════════════════════════")
		fmt.Printf("✓ Sync completed! Downloaded %d PDF(s)\n", pdfs)
		fmt.Println("════════════════════════════════════════════════")
	},
}

// processAccountInteractive processes a single account with interactive feedback
func processAccountInteractive(ctx context.Context, account *db.ImapAccount, startDate *time.Time) (int, error) {
	// Check if cancelled
	select {
	case <-ctx.Done():
		return 0, fmt.Errorf("operation cancelled")
	default:
	}

	// Get mailboxes for this account
	mailboxes, err := db.GetMailboxes(account.ID)
	if err != nil {
		return 0, fmt.Errorf("failed to get mailboxes: %w", err)
	}

	if len(mailboxes) == 0 {
		return 0, fmt.Errorf("no mailboxes configured for account")
	}

	// Connect to IMAP server
	addr := fmt.Sprintf("%s:%d", account.ImapHost, account.ImapPort)
	fmt.Printf("Connecting to %s...\n", addr)

	var c *client.Client

	if account.UseSSL {
		c, err = client.DialTLS(addr, &tls.Config{})
	} else {
		c, err = client.Dial(addr)
	}

	if err != nil {
		return 0, fmt.Errorf("connection failed: %w", err)
	}
	defer c.Logout()

	// Login
	fmt.Println("Authenticating...")
	if err := c.Login(account.Username, account.Password); err != nil {
		return 0, fmt.Errorf("authentication failed: %w", err)
	}
	fmt.Println("✓ Connected successfully")
	fmt.Println()

	totalPDFs := 0

	// Process each mailbox
	for _, mailbox := range mailboxes {
		// Check if cancelled before processing each mailbox
		select {
		case <-ctx.Done():
			fmt.Println("\nCancelling... cleaning up...")
			c.Logout()
			return totalPDFs, fmt.Errorf("operation cancelled")
		default:
		}

		fmt.Printf("📬 Mailbox: %s\n", mailbox.MailboxName)

		pdfs, maxUID, err := processMailboxInteractive(ctx, c, account, &mailbox, startDate)
		if err != nil {
			if err.Error() == "operation cancelled" {
				c.Logout()
				return totalPDFs, err
			}
			fmt.Fprintf(os.Stderr, "Error processing mailbox %s: %v\n", mailbox.MailboxName, err)
			continue
		}

		totalPDFs += pdfs

		// Update last read UID if we processed any messages
		if maxUID > mailbox.LastReadUID {
			if err := db.UpdateLastReadUID(mailbox.ID, maxUID); err != nil {
				fmt.Fprintf(os.Stderr, "Warning: failed to update last UID: %v\n", err)
			}
		}

		fmt.Println()
	}

	// Logout
	c.Logout()

	return totalPDFs, nil
}

// processMailboxInteractive processes a single mailbox with interactive feedback
func processMailboxInteractive(ctx context.Context, c *client.Client, account *db.ImapAccount, mailbox *db.Mailbox, startDate *time.Time) (int, uint32, error) {
	// Select mailbox
	mbox, err := c.Select(mailbox.MailboxName, false)
	if err != nil {
		return 0, 0, fmt.Errorf("failed to select mailbox: %w", err)
	}

	if mbox.Messages == 0 {
		fmt.Println("   No messages in mailbox")
		return 0, 0, nil
	}

	fmt.Printf("   Total messages: %d\n", mbox.Messages)

	// Build search criteria
	criteria := imap.NewSearchCriteria()
	uidRange := &imap.SeqSet{}

	if mailbox.LastReadUID > 0 {
		uidRange.AddRange(mailbox.LastReadUID+1, 0)
		criteria.Uid = uidRange
	} else {
		// First time sync
		if startDate != nil {
			criteria.Since = *startDate
			fmt.Printf("   Searching for emails since: %s\n", startDate.Format("2006-01-02"))
		} else {
			uidRange.AddRange(1, 0)
			criteria.Uid = uidRange
		}
	}

	// Search for messages
	uids, err := c.UidSearch(criteria)
	if err != nil {
		return 0, 0, fmt.Errorf("search failed: %w", err)
	}

	if len(uids) == 0 {
		fmt.Println("   No new messages to process")
		return 0, mailbox.LastReadUID, nil
	}

	fmt.Printf("   Processing %d message(s)...\n\n", len(uids))

	pdfCount := 0
	var maxUID uint32

	// Process messages
	for i, uid := range uids {
		// Check if cancelled before processing each message
		select {
		case <-ctx.Done():
			fmt.Printf("\n   ⚠ Interrupted at message %d/%d\n", i+1, len(uids))
			fmt.Printf("   ✓ Downloaded %d PDF(s) before interruption\n", pdfCount)
			return pdfCount, maxUID, fmt.Errorf("operation cancelled")
		default:
		}

		if uid > maxUID {
			maxUID = uid
		}

		fmt.Printf("   [%d/%d] Processing UID %d\n", i+1, len(uids), uid)

		pdfs, emailInfo, err := processMessageInteractive(c, account, uid)
		if err != nil {
			fmt.Fprintf(os.Stderr, "      ⚠ Warning: failed to process message: %v\n", err)
			continue
		}

		// Show email details
		if emailInfo != nil {
			fmt.Printf("      From: %s\n", emailInfo.From)
			fmt.Printf("      Subject: %s\n", emailInfo.Subject)
			if pdfs > 0 {
				fmt.Printf("      📎 Found %d PDF attachment(s)\n", pdfs)
			} else {
				fmt.Printf("      No PDF attachments\n")
			}
		}

		pdfCount += pdfs
		fmt.Println()
	}

	fmt.Printf("   ✓ Downloaded %d PDF(s) from this mailbox\n", pdfCount)

	return pdfCount, maxUID, nil
}

// EmailInfo holds basic email information for display
type EmailInfo struct {
	From    string
	Subject string
	Date    time.Time
}

// processMessageInteractive processes a single message and returns email info
func processMessageInteractive(c *client.Client, account *db.ImapAccount, uid uint32) (int, *EmailInfo, error) {
	// Fetch message
	seqSet := new(imap.SeqSet)
	seqSet.AddNum(uid)

	messages := make(chan *imap.Message, 1)
	section := &imap.BodySectionName{}

	items := []imap.FetchItem{
		imap.FetchEnvelope,
		imap.FetchBodyStructure,
		section.FetchItem(),
	}

	done := make(chan error, 1)
	go func() {
		done <- c.UidFetch(seqSet, items, messages)
	}()

	msg := <-messages
	if msg == nil {
		return 0, nil, fmt.Errorf("no message data received")
	}

	if err := <-done; err != nil {
		return 0, nil, fmt.Errorf("fetch failed: %w", err)
	}

	// Extract email info
	emailInfo := &EmailInfo{
		Date: msg.Envelope.Date,
	}

	// Get From address
	if len(msg.Envelope.From) > 0 {
		from := msg.Envelope.From[0]
		if from.PersonalName != "" {
			emailInfo.From = fmt.Sprintf("%s <%s@%s>", from.PersonalName, from.MailboxName, from.HostName)
		} else {
			emailInfo.From = fmt.Sprintf("%s@%s", from.MailboxName, from.HostName)
		}
	} else {
		emailInfo.From = "Unknown"
	}

	// Get Subject
	emailInfo.Subject = msg.Envelope.Subject
	if emailInfo.Subject == "" {
		emailInfo.Subject = "(no subject)"
	}

	// Get message date
	messageDate := msg.Envelope.Date

	// Find PDF attachments
	pdfParts := findPDFParts(msg.BodyStructure)

	if len(pdfParts) == 0 {
		return 0, emailInfo, nil
	}

	// Download each PDF
	pdfCount := 0
	for _, part := range pdfParts {
		if err := downloadPDF(c, account, uid, part, messageDate); err != nil {
			fmt.Fprintf(os.Stderr, "      ⚠ Warning: failed to download PDF %s: %v\n", part.Filename, err)
			continue
		}
		pdfCount++
	}

	return pdfCount, emailInfo, nil
}

// PDFPart represents a PDF attachment
type PDFPart struct {
	Section  []int
	Filename string
}

// findPDFParts recursively finds PDF attachments in body structure
func findPDFParts(bs *imap.BodyStructure) []PDFPart {
	var pdfs []PDFPart

	if bs == nil {
		return pdfs
	}

	// Check if this part is a PDF
	if strings.ToLower(bs.MIMEType) == "application" && strings.ToLower(bs.MIMESubType) == "pdf" {
		filename := getPartFilename(bs)
		if filename == "" {
			filename = "attachment.pdf"
		}

		pdfs = append(pdfs, PDFPart{
			Section:  nil, // Will be set by the recursion
			Filename: filename,
		})
	}

	// Recursively check parts
	for i, part := range bs.Parts {
		childPDFs := findPDFParts(part)
		for _, pdf := range childPDFs {
			pdf.Section = append([]int{i + 1}, pdf.Section...)
			pdfs = append(pdfs, pdf)
		}
	}

	return pdfs
}

// getPartFilename extracts filename from body structure params
func getPartFilename(bs *imap.BodyStructure) string {
	// Try disposition params first
	if bs.Disposition != "" {
		for key, val := range bs.DispositionParams {
			if strings.ToLower(key) == "filename" {
				return val
			}
		}
	}

	// Try regular params
	for key, val := range bs.Params {
		if strings.ToLower(key) == "name" {
			return val
		}
	}

	return ""
}

// ensureBinaryPDFData checks if PDF data is base64-encoded and decodes if necessary
func ensureBinaryPDFData(data []byte) ([]byte, error) {
	// Check if data starts with PDF magic bytes
	if bytes.HasPrefix(data, []byte("%PDF-")) {
		// Already binary PDF
		return data, nil
	}

	// Try to decode as base64
	decodedData, err := base64.StdEncoding.DecodeString(string(data))
	if err != nil {
		// Not base64, return original data
		return data, nil
	}

	// Verify decoded data is a valid PDF
	if bytes.HasPrefix(decodedData, []byte("%PDF-")) {
		return decodedData, nil
	}

	// Decoded data is not a PDF, return original
	return data, nil
}

// downloadPDF downloads a PDF attachment to disk
func downloadPDF(c *client.Client, account *db.ImapAccount, uid uint32, part PDFPart, messageDate time.Time) error {
	// Create directory path: ./storage/<email>/<YYYY-MM>/
	yearMonth := messageDate.Format("2006-01")
	storagePath := filepath.Join(".", "storage", account.Email, yearMonth)

	if err := os.MkdirAll(storagePath, 0755); err != nil {
		return fmt.Errorf("failed to create directory: %w", err)
	}

	// Create unique filename
	filename := fmt.Sprintf("%d_%s", uid, part.Filename)
	filePath := filepath.Join(storagePath, filename)

	// Check if file already exists
	if _, err := os.Stat(filePath); err == nil {
		return nil // Skip if already downloaded
	}

	// Fetch the attachment
	seqSet := new(imap.SeqSet)
	seqSet.AddNum(uid)

	section := &imap.BodySectionName{}
	if len(part.Section) > 0 {
		section.Path = part.Section
	}

	items := []imap.FetchItem{section.FetchItem()}
	messages := make(chan *imap.Message, 1)

	done := make(chan error, 1)
	go func() {
		done <- c.UidFetch(seqSet, items, messages)
	}()

	msg := <-messages
	if msg == nil {
		return fmt.Errorf("no message data received")
	}

	if err := <-done; err != nil {
		return fmt.Errorf("fetch failed: %w", err)
	}

	// Get the body section
	var bodyData []byte
	for _, literal := range msg.Body {
		data, err := ioutil.ReadAll(literal)
		if err != nil {
			return fmt.Errorf("failed to read body: %w", err)
		}
		bodyData = append(bodyData, data...)
	}

	if len(bodyData) == 0 {
		return fmt.Errorf("no data received")
	}

	// Parse the message to extract the attachment
	mr, err := mail.CreateReader(strings.NewReader(string(bodyData)))
	if err != nil {
		// If parsing fails, just write the raw data (it might be just the attachment)
		// Ensure it's binary PDF, not base64-encoded
		binaryData, err := ensureBinaryPDFData(bodyData)
		if err != nil {
			return fmt.Errorf("failed to process PDF data: %w", err)
		}
		if err := os.WriteFile(filePath, binaryData, 0644); err != nil {
			return fmt.Errorf("failed to write file: %w", err)
		}
		fmt.Printf("      ✓ Downloaded: %s (%d bytes)\n", part.Filename, len(binaryData))
		return nil
	}

	// Find and extract the PDF attachment
	for {
		p, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("failed to read part: %w", err)
		}

		contentType := p.Header.Get("Content-Type")
		if strings.Contains(strings.ToLower(contentType), "pdf") {
			data, err := ioutil.ReadAll(p.Body)
			if err != nil {
				return fmt.Errorf("failed to read attachment: %w", err)
			}

			// Ensure it's binary PDF, not base64-encoded
			binaryData, err := ensureBinaryPDFData(data)
			if err != nil {
				return fmt.Errorf("failed to process PDF data: %w", err)
			}

			if err := os.WriteFile(filePath, binaryData, 0644); err != nil {
				return fmt.Errorf("failed to write file: %w", err)
			}

			fmt.Printf("      ✓ Downloaded: %s (%d bytes)\n", part.Filename, len(binaryData))
			return nil
		}
	}

	return fmt.Errorf("PDF attachment not found in message body")
}

func init() {
	// Register this command with the root command
	rootCmd.AddCommand(emailFetchCmd)

	// No additional flags needed - fully interactive
}
