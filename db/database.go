package db

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	_ "github.com/mattn/go-sqlite3"
)

var DB *sql.DB

// Initialize opens or creates the SQLite database and runs migrations
func Initialize() error {
	// Ensure data directory exists
	dataDir := "./data"
	if err := os.MkdirAll(dataDir, 0755); err != nil {
		return fmt.Errorf("failed to create data directory: %w", err)
	}

	// Open database connection
	dbPath := filepath.Join(dataDir, "invoices.db")
	var err error
	DB, err = sql.Open("sqlite3", dbPath)
	if err != nil {
		return fmt.Errorf("failed to open database: %w", err)
	}

	// Test connection
	if err := DB.Ping(); err != nil {
		return fmt.Errorf("failed to ping database: %w", err)
	}

	// Run migrations
	if err := runMigrations(); err != nil {
		return fmt.Errorf("failed to run migrations: %w", err)
	}

	return nil
}

// Close closes the database connection
func Close() error {
	if DB != nil {
		return DB.Close()
	}
	return nil
}

// runMigrations creates the necessary tables if they don't exist
func runMigrations() error {
	migrations := []string{
		// IMAP accounts table
		`CREATE TABLE IF NOT EXISTS imap_accounts (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			email TEXT NOT NULL UNIQUE,
			imap_host TEXT NOT NULL,
			imap_port INTEGER NOT NULL DEFAULT 993,
			username TEXT NOT NULL,
			password TEXT NOT NULL,
			use_ssl INTEGER NOT NULL DEFAULT 1,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,

		// Mailboxes table with last read UID tracking
		`CREATE TABLE IF NOT EXISTS mailboxes (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			account_id INTEGER NOT NULL,
			mailbox_name TEXT NOT NULL DEFAULT 'INBOX',
			last_read_uid INTEGER NOT NULL DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (account_id) REFERENCES imap_accounts(id) ON DELETE CASCADE,
			UNIQUE(account_id, mailbox_name)
		)`,

		// Create index for faster lookups
		`CREATE INDEX IF NOT EXISTS idx_mailboxes_account_id ON mailboxes(account_id)`,

		// Contacts table for invoice matching rules
		`CREATE TABLE IF NOT EXISTS contacts (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			company_id TEXT,
			vat_id TEXT,
			address TEXT,
			city TEXT,
			postal_code TEXT,
			country TEXT,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,

		// Many-to-many relationship between accounts and contacts
		`CREATE TABLE IF NOT EXISTS account_contacts (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			account_id INTEGER NOT NULL,
			contact_id INTEGER NOT NULL,
			is_active INTEGER NOT NULL DEFAULT 1,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (account_id) REFERENCES imap_accounts(id) ON DELETE CASCADE,
			FOREIGN KEY (contact_id) REFERENCES contacts(id) ON DELETE CASCADE,
			UNIQUE(account_id, contact_id)
		)`,

		// Index for account_contacts lookups
		`CREATE INDEX IF NOT EXISTS idx_account_contacts_account_id ON account_contacts(account_id)`,
		`CREATE INDEX IF NOT EXISTS idx_account_contacts_contact_id ON account_contacts(contact_id)`,

		// Processed files tracking table
		`CREATE TABLE IF NOT EXISTS processed_files (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			account_id INTEGER NOT NULL,
			file_path TEXT NOT NULL,
			file_hash TEXT NOT NULL,
			processed_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			is_invoice INTEGER NOT NULL DEFAULT 0,
			matched_contact_id INTEGER,
			confidence_score REAL,
			openai_response TEXT,
			moved_to TEXT,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (account_id) REFERENCES imap_accounts(id) ON DELETE CASCADE,
			FOREIGN KEY (matched_contact_id) REFERENCES contacts(id) ON DELETE SET NULL,
			UNIQUE(file_hash)
		)`,

		// Indexes for processed_files
		`CREATE INDEX IF NOT EXISTS idx_processed_files_account_id ON processed_files(account_id)`,
		`CREATE INDEX IF NOT EXISTS idx_processed_files_file_hash ON processed_files(file_hash)`,
		`CREATE INDEX IF NOT EXISTS idx_processed_files_is_invoice ON processed_files(is_invoice)`,
	}

	for _, migration := range migrations {
		if _, err := DB.Exec(migration); err != nil {
			return fmt.Errorf("migration failed: %w", err)
		}
	}

	return nil
}
