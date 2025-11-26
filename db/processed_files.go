package db

import (
	"database/sql"
	"fmt"
	"time"
)

// ProcessedFile represents a PDF file that has been processed
type ProcessedFile struct {
	ID                int
	AccountID         int
	FilePath          string
	FileHash          string
	ProcessedAt       time.Time
	IsInvoice         bool
	MatchedContactID  sql.NullInt64
	ConfidenceScore   sql.NullFloat64
	OpenAIResponse    sql.NullString
	MovedTo           sql.NullString
	CreatedAt         time.Time
}

// RecordProcessedFile saves a processed file record to the database
func RecordProcessedFile(accountID int, filePath, fileHash string, isInvoice bool, matchedContactID *int, confidenceScore *float64, openaiResponse, movedTo string) (int64, error) {
	query := `INSERT INTO processed_files (account_id, file_path, file_hash, is_invoice, matched_contact_id, confidence_score, openai_response, moved_to)
	          VALUES (?, ?, ?, ?, ?, ?, ?, ?)`

	var contactID interface{}
	if matchedContactID != nil {
		contactID = *matchedContactID
	}

	var score interface{}
	if confidenceScore != nil {
		score = *confidenceScore
	}

	var response interface{}
	if openaiResponse != "" {
		response = openaiResponse
	}

	var moved interface{}
	if movedTo != "" {
		moved = movedTo
	}

	result, err := DB.Exec(query, accountID, filePath, fileHash, isInvoice, contactID, score, response, moved)
	if err != nil {
		return 0, fmt.Errorf("failed to record processed file: %w", err)
	}

	return result.LastInsertId()
}

// IsFileProcessed checks if a file has already been processed by its hash
func IsFileProcessed(fileHash string) (bool, error) {
	query := `SELECT COUNT(*) FROM processed_files WHERE file_hash = ?`

	var count int
	err := DB.QueryRow(query, fileHash).Scan(&count)
	if err != nil {
		return false, fmt.Errorf("failed to check if file is processed: %w", err)
	}

	return count > 0, nil
}

// GetProcessedFileByHash retrieves a processed file by its hash
func GetProcessedFileByHash(fileHash string) (*ProcessedFile, error) {
	query := `SELECT id, account_id, file_path, file_hash, processed_at, is_invoice, matched_contact_id, confidence_score, openai_response, moved_to, created_at
	          FROM processed_files WHERE file_hash = ?`

	file := &ProcessedFile{}
	err := DB.QueryRow(query, fileHash).Scan(
		&file.ID,
		&file.AccountID,
		&file.FilePath,
		&file.FileHash,
		&file.ProcessedAt,
		&file.IsInvoice,
		&file.MatchedContactID,
		&file.ConfidenceScore,
		&file.OpenAIResponse,
		&file.MovedTo,
		&file.CreatedAt,
	)

	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("processed file not found")
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get processed file: %w", err)
	}

	return file, nil
}

// GetProcessedFilesForAccount retrieves all processed files for an account
func GetProcessedFilesForAccount(accountID int) ([]*ProcessedFile, error) {
	query := `SELECT id, account_id, file_path, file_hash, processed_at, is_invoice, matched_contact_id, confidence_score, openai_response, moved_to, created_at
	          FROM processed_files WHERE account_id = ?
	          ORDER BY processed_at DESC`

	rows, err := DB.Query(query, accountID)
	if err != nil {
		return nil, fmt.Errorf("failed to query processed files: %w", err)
	}
	defer rows.Close()

	var files []*ProcessedFile
	for rows.Next() {
		file := &ProcessedFile{}
		err := rows.Scan(
			&file.ID,
			&file.AccountID,
			&file.FilePath,
			&file.FileHash,
			&file.ProcessedAt,
			&file.IsInvoice,
			&file.MatchedContactID,
			&file.ConfidenceScore,
			&file.OpenAIResponse,
			&file.MovedTo,
			&file.CreatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan processed file: %w", err)
		}
		files = append(files, file)
	}

	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating processed files: %w", err)
	}

	return files, nil
}

// GetProcessedInvoicesForAccount retrieves only invoice files for an account
func GetProcessedInvoicesForAccount(accountID int) ([]*ProcessedFile, error) {
	query := `SELECT id, account_id, file_path, file_hash, processed_at, is_invoice, matched_contact_id, confidence_score, openai_response, moved_to, created_at
	          FROM processed_files WHERE account_id = ? AND is_invoice = 1
	          ORDER BY processed_at DESC`

	rows, err := DB.Query(query, accountID)
	if err != nil {
		return nil, fmt.Errorf("failed to query invoice files: %w", err)
	}
	defer rows.Close()

	var files []*ProcessedFile
	for rows.Next() {
		file := &ProcessedFile{}
		err := rows.Scan(
			&file.ID,
			&file.AccountID,
			&file.FilePath,
			&file.FileHash,
			&file.ProcessedAt,
			&file.IsInvoice,
			&file.MatchedContactID,
			&file.ConfidenceScore,
			&file.OpenAIResponse,
			&file.MovedTo,
			&file.CreatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan invoice file: %w", err)
		}
		files = append(files, file)
	}

	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating invoice files: %w", err)
	}

	return files, nil
}

// DeleteProcessedFile removes a processed file record (useful for reprocessing)
func DeleteProcessedFile(id int) error {
	query := `DELETE FROM processed_files WHERE id = ?`

	result, err := DB.Exec(query, id)
	if err != nil {
		return fmt.Errorf("failed to delete processed file: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to get affected rows: %w", err)
	}

	if rows == 0 {
		return fmt.Errorf("processed file not found")
	}

	return nil
}

// DeleteProcessedFileByHash removes a processed file record by hash
func DeleteProcessedFileByHash(fileHash string) error {
	query := `DELETE FROM processed_files WHERE file_hash = ?`

	result, err := DB.Exec(query, fileHash)
	if err != nil {
		return fmt.Errorf("failed to delete processed file by hash: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to get affected rows: %w", err)
	}

	if rows == 0 {
		return fmt.Errorf("processed file not found")
	}

	return nil
}

// GetProcessingStats returns statistics about processed files for an account
func GetProcessingStats(accountID int) (total, invoices, rejected int, err error) {
	query := `SELECT
	          COUNT(*) as total,
	          SUM(CASE WHEN is_invoice = 1 THEN 1 ELSE 0 END) as invoices,
	          SUM(CASE WHEN is_invoice = 0 THEN 1 ELSE 0 END) as rejected
	          FROM processed_files WHERE account_id = ?`

	err = DB.QueryRow(query, accountID).Scan(&total, &invoices, &rejected)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("failed to get processing stats: %w", err)
	}

	return total, invoices, rejected, nil
}
