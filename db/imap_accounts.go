package db

import (
	"database/sql"
	"fmt"
	"time"
)

// ImapAccount represents an IMAP email account
type ImapAccount struct {
	ID        int64
	Email     string
	ImapHost  string
	ImapPort  int
	Username  string
	Password  string
	UseSSL    bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Mailbox represents a mailbox to monitor
type Mailbox struct {
	ID          int64
	AccountID   int64
	MailboxName string
	LastReadUID uint32
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// AddImapAccount adds a new IMAP account to the database with specified mailboxes
func AddImapAccount(email, host string, port int, username, password string, useSSL bool, mailboxNames []string) (int64, error) {
	query := `INSERT INTO imap_accounts (email, imap_host, imap_port, username, password, use_ssl)
			  VALUES (?, ?, ?, ?, ?, ?)`

	sslValue := 0
	if useSSL {
		sslValue = 1
	}

	result, err := DB.Exec(query, email, host, port, username, password, sslValue)
	if err != nil {
		return 0, fmt.Errorf("failed to insert IMAP account: %w", err)
	}

	accountID, err := result.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("failed to get last insert ID: %w", err)
	}

	// Create mailboxes for monitoring
	// If no mailboxes specified, default to INBOX
	if len(mailboxNames) == 0 {
		mailboxNames = []string{"INBOX"}
	}

	for _, mailboxName := range mailboxNames {
		if err := AddMailbox(accountID, mailboxName); err != nil {
			return 0, fmt.Errorf("failed to create mailbox %s: %w", mailboxName, err)
		}
	}

	return accountID, nil
}

// GetImapAccount retrieves an IMAP account by email
func GetImapAccount(email string) (*ImapAccount, error) {
	query := `SELECT id, email, imap_host, imap_port, username, password, use_ssl, created_at, updated_at
			  FROM imap_accounts WHERE email = ?`

	var account ImapAccount
	var useSSL int

	err := DB.QueryRow(query, email).Scan(
		&account.ID,
		&account.Email,
		&account.ImapHost,
		&account.ImapPort,
		&account.Username,
		&account.Password,
		&useSSL,
		&account.CreatedAt,
		&account.UpdatedAt,
	)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("account not found: %s", email)
		}
		return nil, fmt.Errorf("failed to query account: %w", err)
	}

	account.UseSSL = useSSL == 1

	return &account, nil
}

// GetAllImapAccounts retrieves all IMAP accounts
func GetAllImapAccounts() ([]ImapAccount, error) {
	query := `SELECT id, email, imap_host, imap_port, username, password, use_ssl, created_at, updated_at
			  FROM imap_accounts ORDER BY email`

	rows, err := DB.Query(query)
	if err != nil {
		return nil, fmt.Errorf("failed to query accounts: %w", err)
	}
	defer rows.Close()

	var accounts []ImapAccount
	for rows.Next() {
		var account ImapAccount
		var useSSL int

		err := rows.Scan(
			&account.ID,
			&account.Email,
			&account.ImapHost,
			&account.ImapPort,
			&account.Username,
			&account.Password,
			&useSSL,
			&account.CreatedAt,
			&account.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan account: %w", err)
		}

		account.UseSSL = useSSL == 1
		accounts = append(accounts, account)
	}

	return accounts, nil
}

// AddMailbox adds a mailbox to monitor for an account
func AddMailbox(accountID int64, mailboxName string) error {
	query := `INSERT INTO mailboxes (account_id, mailbox_name, last_read_uid)
			  VALUES (?, ?, 0)
			  ON CONFLICT(account_id, mailbox_name) DO NOTHING`

	_, err := DB.Exec(query, accountID, mailboxName)
	if err != nil {
		return fmt.Errorf("failed to insert mailbox: %w", err)
	}

	return nil
}

// GetMailboxes retrieves all mailboxes for an account
func GetMailboxes(accountID int64) ([]Mailbox, error) {
	query := `SELECT id, account_id, mailbox_name, last_read_uid, created_at, updated_at
			  FROM mailboxes WHERE account_id = ? ORDER BY mailbox_name`

	rows, err := DB.Query(query, accountID)
	if err != nil {
		return nil, fmt.Errorf("failed to query mailboxes: %w", err)
	}
	defer rows.Close()

	var mailboxes []Mailbox
	for rows.Next() {
		var mailbox Mailbox

		err := rows.Scan(
			&mailbox.ID,
			&mailbox.AccountID,
			&mailbox.MailboxName,
			&mailbox.LastReadUID,
			&mailbox.CreatedAt,
			&mailbox.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan mailbox: %w", err)
		}

		mailboxes = append(mailboxes, mailbox)
	}

	return mailboxes, nil
}

// UpdateLastReadUID updates the last read UID for a mailbox
func UpdateLastReadUID(mailboxID int64, uid uint32) error {
	query := `UPDATE mailboxes SET last_read_uid = ?, updated_at = CURRENT_TIMESTAMP
			  WHERE id = ?`

	_, err := DB.Exec(query, uid, mailboxID)
	if err != nil {
		return fmt.Errorf("failed to update last read UID: %w", err)
	}

	return nil
}

// UpdateImapAccount updates an existing IMAP account
func UpdateImapAccount(accountID int64, host string, port int, username, password string, useSSL bool) error {
	query := `UPDATE imap_accounts
			  SET imap_host = ?, imap_port = ?, username = ?, password = ?, use_ssl = ?, updated_at = CURRENT_TIMESTAMP
			  WHERE id = ?`

	sslValue := 0
	if useSSL {
		sslValue = 1
	}

	_, err := DB.Exec(query, host, port, username, password, sslValue, accountID)
	if err != nil {
		return fmt.Errorf("failed to update IMAP account: %w", err)
	}

	return nil
}

// RemoveMailbox removes a mailbox from monitoring
func RemoveMailbox(accountID int64, mailboxName string) error {
	query := `DELETE FROM mailboxes WHERE account_id = ? AND mailbox_name = ?`

	_, err := DB.Exec(query, accountID, mailboxName)
	if err != nil {
		return fmt.Errorf("failed to remove mailbox: %w", err)
	}

	return nil
}

// SyncMailboxes synchronizes mailboxes for an account (adds new ones, removes old ones)
func SyncMailboxes(accountID int64, mailboxNames []string) error {
	// Get current mailboxes
	currentMailboxes, err := GetMailboxes(accountID)
	if err != nil {
		return fmt.Errorf("failed to get current mailboxes: %w", err)
	}

	// Create a map of current mailbox names
	currentMap := make(map[string]bool)
	for _, mb := range currentMailboxes {
		currentMap[mb.MailboxName] = true
	}

	// Create a map of desired mailbox names
	desiredMap := make(map[string]bool)
	for _, name := range mailboxNames {
		desiredMap[name] = true
	}

	// Add new mailboxes
	for _, name := range mailboxNames {
		if !currentMap[name] {
			if err := AddMailbox(accountID, name); err != nil {
				return fmt.Errorf("failed to add mailbox %s: %w", name, err)
			}
		}
	}

	// Remove old mailboxes
	for _, mb := range currentMailboxes {
		if !desiredMap[mb.MailboxName] {
			if err := RemoveMailbox(accountID, mb.MailboxName); err != nil {
				return fmt.Errorf("failed to remove mailbox %s: %w", mb.MailboxName, err)
			}
		}
	}

	return nil
}
