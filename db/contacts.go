package db

import (
	"database/sql"
	"fmt"
	"time"
)

// Contact represents a contact for invoice matching
type Contact struct {
	ID         int
	Name       string
	CompanyID  sql.NullString
	VatID      sql.NullString
	Address    sql.NullString
	City       sql.NullString
	PostalCode sql.NullString
	Country    sql.NullString
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// AccountContact represents the many-to-many relationship
type AccountContact struct {
	ID        int
	AccountID int
	ContactID int
	IsActive  bool
	CreatedAt time.Time
}

// AddContact creates a new contact in the database
func AddContact(name string, companyID, vatID, address, city, postalCode, country *string) (int64, error) {
	query := `INSERT INTO contacts (name, company_id, vat_id, address, city, postal_code, country)
	          VALUES (?, ?, ?, ?, ?, ?, ?)`

	result, err := DB.Exec(query, name, companyID, vatID, address, city, postalCode, country)
	if err != nil {
		return 0, fmt.Errorf("failed to add contact: %w", err)
	}

	return result.LastInsertId()
}

// GetContact retrieves a contact by ID
func GetContact(id int) (*Contact, error) {
	query := `SELECT id, name, company_id, vat_id, address, city, postal_code, country, created_at, updated_at
	          FROM contacts WHERE id = ?`

	contact := &Contact{}
	err := DB.QueryRow(query, id).Scan(
		&contact.ID,
		&contact.Name,
		&contact.CompanyID,
		&contact.VatID,
		&contact.Address,
		&contact.City,
		&contact.PostalCode,
		&contact.Country,
		&contact.CreatedAt,
		&contact.UpdatedAt,
	)

	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("contact not found")
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get contact: %w", err)
	}

	return contact, nil
}

// GetAllContacts retrieves all contacts from the database
func GetAllContacts() ([]*Contact, error) {
	query := `SELECT id, name, company_id, vat_id, address, city, postal_code, country, created_at, updated_at
	          FROM contacts ORDER BY name ASC`

	rows, err := DB.Query(query)
	if err != nil {
		return nil, fmt.Errorf("failed to query contacts: %w", err)
	}
	defer rows.Close()

	var contacts []*Contact
	for rows.Next() {
		contact := &Contact{}
		err := rows.Scan(
			&contact.ID,
			&contact.Name,
			&contact.CompanyID,
			&contact.VatID,
			&contact.Address,
			&contact.City,
			&contact.PostalCode,
			&contact.Country,
			&contact.CreatedAt,
			&contact.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan contact: %w", err)
		}
		contacts = append(contacts, contact)
	}

	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating contacts: %w", err)
	}

	return contacts, nil
}

// UpdateContact updates an existing contact
func UpdateContact(id int, name string, companyID, vatID, address, city, postalCode, country *string) error {
	query := `UPDATE contacts
	          SET name = ?, company_id = ?, vat_id = ?, address = ?, city = ?, postal_code = ?, country = ?, updated_at = CURRENT_TIMESTAMP
	          WHERE id = ?`

	result, err := DB.Exec(query, name, companyID, vatID, address, city, postalCode, country, id)
	if err != nil {
		return fmt.Errorf("failed to update contact: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to get affected rows: %w", err)
	}

	if rows == 0 {
		return fmt.Errorf("contact not found")
	}

	return nil
}

// DeleteContact removes a contact from the database
func DeleteContact(id int) error {
	query := `DELETE FROM contacts WHERE id = ?`

	result, err := DB.Exec(query, id)
	if err != nil {
		return fmt.Errorf("failed to delete contact: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to get affected rows: %w", err)
	}

	if rows == 0 {
		return fmt.Errorf("contact not found")
	}

	return nil
}

// LinkContactToAccount creates a relationship between a contact and an email account
func LinkContactToAccount(accountID, contactID int) error {
	query := `INSERT INTO account_contacts (account_id, contact_id) VALUES (?, ?)`

	_, err := DB.Exec(query, accountID, contactID)
	if err != nil {
		return fmt.Errorf("failed to link contact to account: %w", err)
	}

	return nil
}

// UnlinkContactFromAccount removes the relationship between a contact and an account
func UnlinkContactFromAccount(accountID, contactID int) error {
	query := `DELETE FROM account_contacts WHERE account_id = ? AND contact_id = ?`

	result, err := DB.Exec(query, accountID, contactID)
	if err != nil {
		return fmt.Errorf("failed to unlink contact from account: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to get affected rows: %w", err)
	}

	if rows == 0 {
		return fmt.Errorf("link not found")
	}

	return nil
}

// GetContactsForAccount retrieves all active contacts linked to an email account
func GetContactsForAccount(accountID int) ([]*Contact, error) {
	query := `SELECT c.id, c.name, c.company_id, c.vat_id, c.address, c.city, c.postal_code, c.country, c.created_at, c.updated_at
	          FROM contacts c
	          INNER JOIN account_contacts ac ON c.id = ac.contact_id
	          WHERE ac.account_id = ? AND ac.is_active = 1
	          ORDER BY c.name ASC`

	rows, err := DB.Query(query, accountID)
	if err != nil {
		return nil, fmt.Errorf("failed to query contacts for account: %w", err)
	}
	defer rows.Close()

	var contacts []*Contact
	for rows.Next() {
		contact := &Contact{}
		err := rows.Scan(
			&contact.ID,
			&contact.Name,
			&contact.CompanyID,
			&contact.VatID,
			&contact.Address,
			&contact.City,
			&contact.PostalCode,
			&contact.Country,
			&contact.CreatedAt,
			&contact.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan contact: %w", err)
		}
		contacts = append(contacts, contact)
	}

	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating contacts: %w", err)
	}

	return contacts, nil
}

// GetAccountsForContact retrieves all accounts linked to a contact
func GetAccountsForContact(contactID int) ([]*ImapAccount, error) {
	query := `SELECT a.id, a.email, a.imap_host, a.imap_port, a.username, a.password, a.use_ssl, a.created_at, a.updated_at
	          FROM imap_accounts a
	          INNER JOIN account_contacts ac ON a.id = ac.account_id
	          WHERE ac.contact_id = ? AND ac.is_active = 1
	          ORDER BY a.email ASC`

	rows, err := DB.Query(query, contactID)
	if err != nil {
		return nil, fmt.Errorf("failed to query accounts for contact: %w", err)
	}
	defer rows.Close()

	var accounts []*ImapAccount
	for rows.Next() {
		account := &ImapAccount{}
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

	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating accounts: %w", err)
	}

	return accounts, nil
}
