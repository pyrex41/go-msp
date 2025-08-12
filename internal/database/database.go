// Package database provides SQLite database connection and query functionality.
// This package handles database initialization, connection pooling,
// and provides methods for interacting with the underlying data store.
package database

import (
	"database/sql"
	"fmt"
	"sync"
	"time"

	_ "github.com/mattn/go-sqlite3" // SQLite driver
)

// DB represents the database connection and provides methods for database operations
type DB struct {
	conn *sql.DB
	mu   sync.RWMutex

	// Prepared statements for better performance and security
	storeSessionStmt         *sql.Stmt
	getSessionStmt           *sql.Stmt
	deleteExpiredSessionStmt *sql.Stmt
	logStatusStmt            *sql.Stmt
	getStatusHistoryStmt     *sql.Stmt
}

// SessionKey represents a session key record
type SessionKey struct {
	Key       string `json:"key"`
	ContactID string `json:"contact_id"`
	ExpiresAt int64  `json:"expires_at"`
}

// StatusHistory represents a status history record
type StatusHistory struct {
	ID        int64  `json:"id"`
	ContactID string `json:"contact_id"`
	Status    string `json:"status"`
	Timestamp int64  `json:"timestamp"`
}

// NewDB initializes a new database connection and creates the required tables
func NewDB(dbPath string) (*DB, error) {
	// Open database connection with appropriate SQLite pragmas for performance and safety
	conn, err := sql.Open("sqlite3", fmt.Sprintf("%s?_foreign_keys=on&_journal_mode=WAL&_synchronous=NORMAL&_cache_size=1000&_temp_store=memory", dbPath))
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	// Configure connection pool settings
	conn.SetMaxOpenConns(25)
	conn.SetMaxIdleConns(25)
	conn.SetConnMaxLifetime(5 * time.Minute)

	// Test the connection
	if err := conn.Ping(); err != nil {
		conn.Close()
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	db := &DB{conn: conn}

	// Create tables and indexes
	if err := db.createTables(); err != nil {
		conn.Close()
		return nil, fmt.Errorf("failed to create tables: %w", err)
	}

	// Prepare statements
	if err := db.prepareStatements(); err != nil {
		conn.Close()
		return nil, fmt.Errorf("failed to prepare statements: %w", err)
	}

	return db, nil
}

// createTables creates the required tables and indexes if they don't exist
func (db *DB) createTables() error {
	queries := []string{
		// Create status_history table
		`CREATE TABLE IF NOT EXISTS status_history (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			contact_id TEXT NOT NULL,
			status TEXT NOT NULL,
			timestamp INTEGER NOT NULL
		)`,
		
		// Create session_keys table
		`CREATE TABLE IF NOT EXISTS session_keys (
			key TEXT PRIMARY KEY,
			contact_id TEXT NOT NULL,
			expires_at INTEGER NOT NULL
		)`,
		
		// Create indexes for better query performance
		`CREATE INDEX IF NOT EXISTS idx_status_history_contact_id ON status_history(contact_id)`,
		`CREATE INDEX IF NOT EXISTS idx_status_history_timestamp ON status_history(timestamp)`,
		`CREATE INDEX IF NOT EXISTS idx_session_keys_contact_id ON session_keys(contact_id)`,
		`CREATE INDEX IF NOT EXISTS idx_session_keys_expires_at ON session_keys(expires_at)`,
	}

	for _, query := range queries {
		if _, err := db.conn.Exec(query); err != nil {
			return fmt.Errorf("failed to execute query %q: %w", query, err)
		}
	}

	return nil
}

// prepareStatements prepares all the SQL statements used by the database layer
func (db *DB) prepareStatements() error {
	var err error

	// Prepare session key statements
	db.storeSessionStmt, err = db.conn.Prepare(
		`INSERT OR REPLACE INTO session_keys (key, contact_id, expires_at) VALUES (?, ?, ?)`)
	if err != nil {
		return fmt.Errorf("failed to prepare store session statement: %w", err)
	}

	db.getSessionStmt, err = db.conn.Prepare(
		`SELECT key, contact_id, expires_at FROM session_keys WHERE key = ? AND expires_at > ?`)
	if err != nil {
		return fmt.Errorf("failed to prepare get session statement: %w", err)
	}

	db.deleteExpiredSessionStmt, err = db.conn.Prepare(
		`DELETE FROM session_keys WHERE expires_at <= ?`)
	if err != nil {
		return fmt.Errorf("failed to prepare delete expired sessions statement: %w", err)
	}

	// Prepare status history statements
	db.logStatusStmt, err = db.conn.Prepare(
		`INSERT INTO status_history (contact_id, status, timestamp) VALUES (?, ?, ?)`)
	if err != nil {
		return fmt.Errorf("failed to prepare log status statement: %w", err)
	}

	db.getStatusHistoryStmt, err = db.conn.Prepare(
		`SELECT id, contact_id, status, timestamp FROM status_history WHERE contact_id = ? ORDER BY timestamp DESC`)
	if err != nil {
		return fmt.Errorf("failed to prepare get status history statement: %w", err)
	}

	return nil
}

// StoreSessionKey stores a session key with expiration time
func (db *DB) StoreSessionKey(key, contactID string, expiresAt int64) error {
	if key == "" {
		return fmt.Errorf("session key cannot be empty")
	}
	if contactID == "" {
		return fmt.Errorf("contact ID cannot be empty")
	}
	if expiresAt <= time.Now().Unix() {
		return fmt.Errorf("expiration time must be in the future")
	}

	db.mu.Lock()
	defer db.mu.Unlock()

	_, err := db.storeSessionStmt.Exec(key, contactID, expiresAt)
	if err != nil {
		return fmt.Errorf("failed to store session key: %w", err)
	}

	return nil
}

// GetSessionKey retrieves a session key if it exists and hasn't expired
func (db *DB) GetSessionKey(key string) (*SessionKey, error) {
	if key == "" {
		return nil, fmt.Errorf("session key cannot be empty")
	}

	db.mu.RLock()
	defer db.mu.RUnlock()

	currentTime := time.Now().Unix()
	var sessionKey SessionKey

	err := db.getSessionStmt.QueryRow(key, currentTime).Scan(
		&sessionKey.Key, &sessionKey.ContactID, &sessionKey.ExpiresAt)
	
	if err == sql.ErrNoRows {
		return nil, nil // Session key not found or expired
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get session key: %w", err)
	}

	return &sessionKey, nil
}

// DeleteExpiredSessionKeys removes all expired session keys from the database
func (db *DB) DeleteExpiredSessionKeys() error {
	db.mu.Lock()
	defer db.mu.Unlock()

	currentTime := time.Now().Unix()
	result, err := db.deleteExpiredSessionStmt.Exec(currentTime)
	if err != nil {
		return fmt.Errorf("failed to delete expired session keys: %w", err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		// Log warning but don't fail the operation
		fmt.Printf("Warning: could not get rows affected count: %v\n", err)
	} else if rowsAffected > 0 {
		fmt.Printf("Deleted %d expired session keys\n", rowsAffected)
	}

	return nil
}

// LogStatusHistory records a status change for a contact
func (db *DB) LogStatusHistory(contactID, status string) error {
	if contactID == "" {
		return fmt.Errorf("contact ID cannot be empty")
	}
	if status == "" {
		return fmt.Errorf("status cannot be empty")
	}

	db.mu.Lock()
	defer db.mu.Unlock()

	timestamp := time.Now().Unix()
	_, err := db.logStatusStmt.Exec(contactID, status, timestamp)
	if err != nil {
		return fmt.Errorf("failed to log status history: %w", err)
	}

	return nil
}

// GetStatusHistory retrieves the status history for a specific contact
func (db *DB) GetStatusHistory(contactID string) ([]StatusHistory, error) {
	if contactID == "" {
		return nil, fmt.Errorf("contact ID cannot be empty")
	}

	db.mu.RLock()
	defer db.mu.RUnlock()

	rows, err := db.getStatusHistoryStmt.Query(contactID)
	if err != nil {
		return nil, fmt.Errorf("failed to query status history: %w", err)
	}
	defer rows.Close()

	var history []StatusHistory
	for rows.Next() {
		var record StatusHistory
		err := rows.Scan(&record.ID, &record.ContactID, &record.Status, &record.Timestamp)
		if err != nil {
			return nil, fmt.Errorf("failed to scan status history row: %w", err)
		}
		history = append(history, record)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating status history rows: %w", err)
	}

	return history, nil
}

// Close closes the database connection and all prepared statements
func (db *DB) Close() error {
	db.mu.Lock()
	defer db.mu.Unlock()

	// Close prepared statements
	statements := []*sql.Stmt{
		db.storeSessionStmt,
		db.getSessionStmt,
		db.deleteExpiredSessionStmt,
		db.logStatusStmt,
		db.getStatusHistoryStmt,
	}

	for _, stmt := range statements {
		if stmt != nil {
			if err := stmt.Close(); err != nil {
				fmt.Printf("Warning: failed to close prepared statement: %v\n", err)
			}
		}
	}

	// Close database connection
	if db.conn != nil {
		return db.conn.Close()
	}

	return nil
}

// GetDB returns the underlying sql.DB connection for advanced usage
// This should be used sparingly and with caution as it bypasses the DB wrapper
func (db *DB) GetDB() *sql.DB {
	return db.conn
}

// BeginTx starts a new database transaction
func (db *DB) BeginTx() (*sql.Tx, error) {
	return db.conn.Begin()
}

// ExecuteInTransaction executes a function within a database transaction
// If the function returns an error, the transaction is rolled back
func (db *DB) ExecuteInTransaction(fn func(*sql.Tx) error) error {
	tx, err := db.BeginTx()
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}

	defer func() {
		if err != nil {
			if rollbackErr := tx.Rollback(); rollbackErr != nil {
				fmt.Printf("Warning: failed to rollback transaction: %v\n", rollbackErr)
			}
		}
	}()

	err = fn(tx)
	if err != nil {
		return err
	}

	err = tx.Commit()
	if err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	return nil
}

// HealthCheck performs a basic health check on the database connection
func (db *DB) HealthCheck() error {
	db.mu.RLock()
	defer db.mu.RUnlock()

	if err := db.conn.Ping(); err != nil {
		return fmt.Errorf("database health check failed: %w", err)
	}

	// Test a simple query
	var count int
	err := db.conn.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table'").Scan(&count)
	if err != nil {
		return fmt.Errorf("database query test failed: %w", err)
	}

	return nil
}