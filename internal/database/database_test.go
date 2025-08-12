package database

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// setupTestDB creates a temporary database for testing
func setupTestDB(t *testing.T) (*DB, func()) {
	t.Helper()

	// Create a temporary directory for the test database
	tempDir, err := os.MkdirTemp("", "mds_portal_test_*")
	if err != nil {
		t.Fatalf("Failed to create temp directory: %v", err)
	}

	dbPath := filepath.Join(tempDir, "test.db")
	db, err := NewDB(dbPath)
	if err != nil {
		os.RemoveAll(tempDir)
		t.Fatalf("Failed to create test database: %v", err)
	}

	// Return cleanup function
	cleanup := func() {
		db.Close()
		os.RemoveAll(tempDir)
	}

	return db, cleanup
}

func TestNewDB(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "mds_portal_test_*")
	if err != nil {
		t.Fatalf("Failed to create temp directory: %v", err)
	}
	defer os.RemoveAll(tempDir)

	dbPath := filepath.Join(tempDir, "test.db")
	db, err := NewDB(dbPath)
	if err != nil {
		t.Fatalf("NewDB() failed: %v", err)
	}
	defer db.Close()

	// Test that database connection is working
	if err := db.HealthCheck(); err != nil {
		t.Fatalf("Database health check failed: %v", err)
	}

	// Test that tables were created
	var tableCount int
	err = db.conn.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name IN ('status_history', 'session_keys')").Scan(&tableCount)
	if err != nil {
		t.Fatalf("Failed to query table count: %v", err)
	}
	if tableCount != 2 {
		t.Fatalf("Expected 2 tables, got %d", tableCount)
	}

	// Test that indexes were created
	var indexCount int
	err = db.conn.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='index' AND name LIKE 'idx_%'").Scan(&indexCount)
	if err != nil {
		t.Fatalf("Failed to query index count: %v", err)
	}
	if indexCount < 4 {
		t.Fatalf("Expected at least 4 indexes, got %d", indexCount)
	}
}

func TestNewDB_InvalidPath(t *testing.T) {
	// Test with an invalid path
	_, err := NewDB("/nonexistent/path/database.db")
	if err == nil {
		t.Fatal("Expected error for invalid database path")
	}
}

func TestStoreSessionKey(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	testCases := []struct {
		name        string
		key         string
		contactID   string
		expiresAt   int64
		expectError bool
	}{
		{
			name:        "Valid session key",
			key:         "test_key_123",
			contactID:   "contact_456",
			expiresAt:   time.Now().Add(time.Hour).Unix(),
			expectError: false,
		},
		{
			name:        "Empty key",
			key:         "",
			contactID:   "contact_456",
			expiresAt:   time.Now().Add(time.Hour).Unix(),
			expectError: true,
		},
		{
			name:        "Empty contact ID",
			key:         "test_key_123",
			contactID:   "",
			expiresAt:   time.Now().Add(time.Hour).Unix(),
			expectError: true,
		},
		{
			name:        "Expired timestamp",
			key:         "test_key_123",
			contactID:   "contact_456",
			expiresAt:   time.Now().Add(-time.Hour).Unix(),
			expectError: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			err := db.StoreSessionKey(tc.key, tc.contactID, tc.expiresAt)
			if tc.expectError && err == nil {
				t.Error("Expected error but got none")
			}
			if !tc.expectError && err != nil {
				t.Errorf("Unexpected error: %v", err)
			}
		})
	}
}

func TestGetSessionKey(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	// Store a test session key
	testKey := "test_session_key"
	testContactID := "test_contact_123"
	expiresAt := time.Now().Add(time.Hour).Unix()

	err := db.StoreSessionKey(testKey, testContactID, expiresAt)
	if err != nil {
		t.Fatalf("Failed to store session key: %v", err)
	}

	t.Run("Get existing valid session key", func(t *testing.T) {
		sessionKey, err := db.GetSessionKey(testKey)
		if err != nil {
			t.Fatalf("Failed to get session key: %v", err)
		}
		if sessionKey == nil {
			t.Fatal("Expected session key but got nil")
		}
		if sessionKey.Key != testKey {
			t.Errorf("Expected key %s, got %s", testKey, sessionKey.Key)
		}
		if sessionKey.ContactID != testContactID {
			t.Errorf("Expected contact ID %s, got %s", testContactID, sessionKey.ContactID)
		}
		if sessionKey.ExpiresAt != expiresAt {
			t.Errorf("Expected expires at %d, got %d", expiresAt, sessionKey.ExpiresAt)
		}
	})

	t.Run("Get non-existent session key", func(t *testing.T) {
		sessionKey, err := db.GetSessionKey("non_existent_key")
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}
		if sessionKey != nil {
			t.Error("Expected nil for non-existent key")
		}
	})

	t.Run("Get empty key", func(t *testing.T) {
		_, err := db.GetSessionKey("")
		if err == nil {
			t.Error("Expected error for empty key")
		}
	})

	t.Run("Get expired session key", func(t *testing.T) {
		expiredKey := "expired_key"
		expiredContactID := "expired_contact"
		expiredAt := time.Now().Add(-time.Hour).Unix()

		// Store directly with expired timestamp
		_, err := db.storeSessionStmt.Exec(expiredKey, expiredContactID, expiredAt)
		if err != nil {
			t.Fatalf("Failed to store expired session key: %v", err)
		}

		sessionKey, err := db.GetSessionKey(expiredKey)
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}
		if sessionKey != nil {
			t.Error("Expected nil for expired key")
		}
	})
}

func TestDeleteExpiredSessionKeys(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	// Store a mix of valid and expired session keys
	validKey := "valid_key"
	expiredKey1 := "expired_key_1"
	expiredKey2 := "expired_key_2"
	
	validExpiresAt := time.Now().Add(time.Hour).Unix()
	expiredExpiresAt := time.Now().Add(-time.Hour).Unix()

	// Store valid key
	err := db.StoreSessionKey(validKey, "contact_1", validExpiresAt)
	if err != nil {
		t.Fatalf("Failed to store valid session key: %v", err)
	}

	// Store expired keys directly
	_, err = db.storeSessionStmt.Exec(expiredKey1, "contact_2", expiredExpiresAt)
	if err != nil {
		t.Fatalf("Failed to store expired session key 1: %v", err)
	}
	_, err = db.storeSessionStmt.Exec(expiredKey2, "contact_3", expiredExpiresAt)
	if err != nil {
		t.Fatalf("Failed to store expired session key 2: %v", err)
	}

	// Count total keys before deletion
	var countBefore int
	err = db.conn.QueryRow("SELECT COUNT(*) FROM session_keys").Scan(&countBefore)
	if err != nil {
		t.Fatalf("Failed to count keys before deletion: %v", err)
	}
	if countBefore != 3 {
		t.Fatalf("Expected 3 keys before deletion, got %d", countBefore)
	}

	// Delete expired keys
	err = db.DeleteExpiredSessionKeys()
	if err != nil {
		t.Fatalf("Failed to delete expired session keys: %v", err)
	}

	// Count remaining keys
	var countAfter int
	err = db.conn.QueryRow("SELECT COUNT(*) FROM session_keys").Scan(&countAfter)
	if err != nil {
		t.Fatalf("Failed to count keys after deletion: %v", err)
	}
	if countAfter != 1 {
		t.Fatalf("Expected 1 key after deletion, got %d", countAfter)
	}

	// Verify valid key still exists
	validSession, err := db.GetSessionKey(validKey)
	if err != nil {
		t.Fatalf("Failed to get valid session key: %v", err)
	}
	if validSession == nil {
		t.Error("Valid session key should still exist")
	}
}

func TestLogStatusHistory(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	testCases := []struct {
		name        string
		contactID   string
		status      string
		expectError bool
	}{
		{
			name:        "Valid status log",
			contactID:   "contact_123",
			status:      "active",
			expectError: false,
		},
		{
			name:        "Empty contact ID",
			contactID:   "",
			status:      "active",
			expectError: true,
		},
		{
			name:        "Empty status",
			contactID:   "contact_123",
			status:      "",
			expectError: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			err := db.LogStatusHistory(tc.contactID, tc.status)
			if tc.expectError && err == nil {
				t.Error("Expected error but got none")
			}
			if !tc.expectError && err != nil {
				t.Errorf("Unexpected error: %v", err)
			}
		})
	}
}

func TestGetStatusHistory(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	contactID := "test_contact_456"
	statuses := []string{"created", "active", "updated", "inactive"}

	// Log multiple status changes with timestamps to track order
	timestamps := make([]int64, len(statuses))
	for i, status := range statuses {
		time.Sleep(2 * time.Millisecond) // Ensure different timestamps
		err := db.LogStatusHistory(contactID, status)
		if err != nil {
			t.Fatalf("Failed to log status %s: %v", status, err)
		}
		timestamps[i] = time.Now().Unix()
	}

	t.Run("Get existing status history", func(t *testing.T) {
		history, err := db.GetStatusHistory(contactID)
		if err != nil {
			t.Fatalf("Failed to get status history: %v", err)
		}

		if len(history) != len(statuses) {
			t.Fatalf("Expected %d history records, got %d", len(statuses), len(history))
		}

		// Verify all expected statuses are present
		statusMap := make(map[string]bool)
		for _, status := range statuses {
			statusMap[status] = false
		}
		
		// Verify records and mark found statuses
		for _, record := range history {
			if record.ContactID != contactID {
				t.Errorf("Expected contact ID %s, got %s", contactID, record.ContactID)
			}
			if record.ID <= 0 {
				t.Errorf("Expected positive ID, got %d", record.ID)
			}
			if record.Timestamp <= 0 {
				t.Errorf("Expected positive timestamp, got %d", record.Timestamp)
			}
			
			// Mark this status as found
			if _, exists := statusMap[record.Status]; exists {
				statusMap[record.Status] = true
			}
		}
		
		// Verify all statuses were found
		for status, found := range statusMap {
			if !found {
				t.Errorf("Expected status %s not found in history", status)
			}
		}

		// Verify timestamps are in descending order
		for i := 1; i < len(history); i++ {
			if history[i-1].Timestamp < history[i].Timestamp {
				t.Error("Status history should be ordered by timestamp DESC")
			}
		}
	})

	t.Run("Get non-existent contact history", func(t *testing.T) {
		history, err := db.GetStatusHistory("non_existent_contact")
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}
		if len(history) != 0 {
			t.Errorf("Expected empty history for non-existent contact, got %d records", len(history))
		}
	})

	t.Run("Get empty contact ID", func(t *testing.T) {
		_, err := db.GetStatusHistory("")
		if err == nil {
			t.Error("Expected error for empty contact ID")
		}
	})
}

func TestSessionKeyReplacement(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	key := "test_key"
	contactID1 := "contact_1"
	contactID2 := "contact_2"
	expiresAt1 := time.Now().Add(time.Hour).Unix()
	expiresAt2 := time.Now().Add(2 * time.Hour).Unix()

	// Store initial session key
	err := db.StoreSessionKey(key, contactID1, expiresAt1)
	if err != nil {
		t.Fatalf("Failed to store initial session key: %v", err)
	}

	// Verify initial key
	sessionKey, err := db.GetSessionKey(key)
	if err != nil {
		t.Fatalf("Failed to get initial session key: %v", err)
	}
	if sessionKey.ContactID != contactID1 {
		t.Errorf("Expected contact ID %s, got %s", contactID1, sessionKey.ContactID)
	}

	// Replace with new session key (same key, different contact and expiration)
	err = db.StoreSessionKey(key, contactID2, expiresAt2)
	if err != nil {
		t.Fatalf("Failed to replace session key: %v", err)
	}

	// Verify replacement
	sessionKey, err = db.GetSessionKey(key)
	if err != nil {
		t.Fatalf("Failed to get replaced session key: %v", err)
	}
	if sessionKey.ContactID != contactID2 {
		t.Errorf("Expected contact ID %s after replacement, got %s", contactID2, sessionKey.ContactID)
	}
	if sessionKey.ExpiresAt != expiresAt2 {
		t.Errorf("Expected expires at %d after replacement, got %d", expiresAt2, sessionKey.ExpiresAt)
	}

	// Verify only one record exists for this key
	var count int
	err = db.conn.QueryRow("SELECT COUNT(*) FROM session_keys WHERE key = ?", key).Scan(&count)
	if err != nil {
		t.Fatalf("Failed to count session keys: %v", err)
	}
	if count != 1 {
		t.Errorf("Expected 1 record for key %s, got %d", key, count)
	}
}

func TestConcurrentAccess(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	const numGoroutines = 10
	const numOperationsPerGoroutine = 10

	done := make(chan bool, numGoroutines)

	// Launch concurrent goroutines
	for i := 0; i < numGoroutines; i++ {
		go func(id int) {
			defer func() { done <- true }()

			for j := 0; j < numOperationsPerGoroutine; j++ {
				contactID := fmt.Sprintf("contact_%d_%d", id, j)
				sessionKey := fmt.Sprintf("key_%d_%d", id, j)
				status := fmt.Sprintf("status_%d_%d", id, j)
				expiresAt := time.Now().Add(time.Hour).Unix()

				// Store session key
				err := db.StoreSessionKey(sessionKey, contactID, expiresAt)
				if err != nil {
					t.Errorf("Failed to store session key in goroutine %d: %v", id, err)
					return
				}

				// Log status
				err = db.LogStatusHistory(contactID, status)
				if err != nil {
					t.Errorf("Failed to log status in goroutine %d: %v", id, err)
					return
				}

				// Get session key
				_, err = db.GetSessionKey(sessionKey)
				if err != nil {
					t.Errorf("Failed to get session key in goroutine %d: %v", id, err)
					return
				}

				// Get status history
				_, err = db.GetStatusHistory(contactID)
				if err != nil {
					t.Errorf("Failed to get status history in goroutine %d: %v", id, err)
					return
				}
			}
		}(i)
	}

	// Wait for all goroutines to complete
	for i := 0; i < numGoroutines; i++ {
		<-done
	}

	// Verify data integrity
	var sessionKeyCount, statusHistoryCount int
	
	err := db.conn.QueryRow("SELECT COUNT(*) FROM session_keys").Scan(&sessionKeyCount)
	if err != nil {
		t.Fatalf("Failed to count session keys: %v", err)
	}
	
	err = db.conn.QueryRow("SELECT COUNT(*) FROM status_history").Scan(&statusHistoryCount)
	if err != nil {
		t.Fatalf("Failed to count status history: %v", err)
	}

	expectedCount := numGoroutines * numOperationsPerGoroutine
	if sessionKeyCount != expectedCount {
		t.Errorf("Expected %d session keys, got %d", expectedCount, sessionKeyCount)
	}
	if statusHistoryCount != expectedCount {
		t.Errorf("Expected %d status history records, got %d", expectedCount, statusHistoryCount)
	}
}

func TestExecuteInTransaction(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	t.Run("Successful transaction", func(t *testing.T) {
		err := db.ExecuteInTransaction(func(tx *sql.Tx) error {
			// Insert multiple records in a transaction
			for i := 0; i < 3; i++ {
				_, err := tx.Exec("INSERT INTO status_history (contact_id, status, timestamp) VALUES (?, ?, ?)",
					fmt.Sprintf("contact_%d", i), fmt.Sprintf("status_%d", i), time.Now().Unix())
				if err != nil {
					return err
				}
			}
			return nil
		})

		if err != nil {
			t.Fatalf("Transaction failed: %v", err)
		}

		// Verify records were inserted
		var count int
		err = db.conn.QueryRow("SELECT COUNT(*) FROM status_history").Scan(&count)
		if err != nil {
			t.Fatalf("Failed to count records: %v", err)
		}
		if count != 3 {
			t.Errorf("Expected 3 records, got %d", count)
		}
	})

	t.Run("Failed transaction rollback", func(t *testing.T) {
		// Clear existing data
		_, err := db.conn.Exec("DELETE FROM status_history")
		if err != nil {
			t.Fatalf("Failed to clear status history: %v", err)
		}

		err = db.ExecuteInTransaction(func(tx *sql.Tx) error {
			// Insert one record
			_, err := tx.Exec("INSERT INTO status_history (contact_id, status, timestamp) VALUES (?, ?, ?)",
				"transaction_contact", "transaction_status", time.Now().Unix())
			if err != nil {
				return err
			}

			// Force an error to trigger rollback
			return fmt.Errorf("forced transaction error")
		})

		if err == nil {
			t.Fatal("Expected transaction to fail")
		}

		// Verify rollback - no records should exist
		var count int
		err = db.conn.QueryRow("SELECT COUNT(*) FROM status_history").Scan(&count)
		if err != nil {
			t.Fatalf("Failed to count records after rollback: %v", err)
		}
		if count != 0 {
			t.Errorf("Expected 0 records after rollback, got %d", count)
		}
	})
}

func TestHealthCheck(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	err := db.HealthCheck()
	if err != nil {
		t.Fatalf("Health check failed: %v", err)
	}
}

func TestHealthCheck_ClosedDatabase(t *testing.T) {
	db, cleanup := setupTestDB(t)
	cleanup() // Close the database

	err := db.HealthCheck()
	if err == nil {
		t.Fatal("Expected health check to fail on closed database")
	}
}

func TestClose(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "mds_portal_test_*")
	if err != nil {
		t.Fatalf("Failed to create temp directory: %v", err)
	}
	defer os.RemoveAll(tempDir)

	dbPath := filepath.Join(tempDir, "test.db")
	db, err := NewDB(dbPath)
	if err != nil {
		t.Fatalf("Failed to create database: %v", err)
	}

	err = db.Close()
	if err != nil {
		t.Fatalf("Failed to close database: %v", err)
	}

	// Verify database is closed by attempting an operation
	err = db.HealthCheck()
	if err == nil {
		t.Error("Expected operation to fail on closed database")
	}
}

func BenchmarkStoreSessionKey(b *testing.B) {
	tempDir, err := os.MkdirTemp("", "mds_portal_bench_*")
	if err != nil {
		b.Fatalf("Failed to create temp directory: %v", err)
	}
	defer os.RemoveAll(tempDir)

	dbPath := filepath.Join(tempDir, "bench.db")
	db, err := NewDB(dbPath)
	if err != nil {
		b.Fatalf("Failed to create database: %v", err)
	}
	defer db.Close()

	expiresAt := time.Now().Add(time.Hour).Unix()

	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		i := 0
		for pb.Next() {
			key := fmt.Sprintf("bench_key_%d", i)
			contactID := fmt.Sprintf("bench_contact_%d", i)
			err := db.StoreSessionKey(key, contactID, expiresAt)
			if err != nil {
				b.Fatalf("Failed to store session key: %v", err)
			}
			i++
		}
	})
}

func BenchmarkGetSessionKey(b *testing.B) {
	tempDir, err := os.MkdirTemp("", "mds_portal_bench_*")
	if err != nil {
		b.Fatalf("Failed to create temp directory: %v", err)
	}
	defer os.RemoveAll(tempDir)

	dbPath := filepath.Join(tempDir, "bench.db")
	db, err := NewDB(dbPath)
	if err != nil {
		b.Fatalf("Failed to create database: %v", err)
	}
	defer db.Close()

	// Pre-populate with test data
	expiresAt := time.Now().Add(time.Hour).Unix()
	for i := 0; i < 1000; i++ {
		key := fmt.Sprintf("bench_key_%d", i)
		contactID := fmt.Sprintf("bench_contact_%d", i)
		err := db.StoreSessionKey(key, contactID, expiresAt)
		if err != nil {
			b.Fatalf("Failed to store session key: %v", err)
		}
	}

	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		i := 0
		for pb.Next() {
			key := fmt.Sprintf("bench_key_%d", i%1000)
			_, err := db.GetSessionKey(key)
			if err != nil {
				b.Fatalf("Failed to get session key: %v", err)
			}
			i++
		}
	})
}

func BenchmarkLogStatusHistory(b *testing.B) {
	tempDir, err := os.MkdirTemp("", "mds_portal_bench_*")
	if err != nil {
		b.Fatalf("Failed to create temp directory: %v", err)
	}
	defer os.RemoveAll(tempDir)

	dbPath := filepath.Join(tempDir, "bench.db")
	db, err := NewDB(dbPath)
	if err != nil {
		b.Fatalf("Failed to create database: %v", err)
	}
	defer db.Close()

	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		i := 0
		for pb.Next() {
			contactID := fmt.Sprintf("bench_contact_%d", i)
			status := fmt.Sprintf("bench_status_%d", i)
			err := db.LogStatusHistory(contactID, status)
			if err != nil {
				b.Fatalf("Failed to log status history: %v", err)
			}
			i++
		}
	})
}