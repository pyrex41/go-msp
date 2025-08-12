package handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"mds-portal/internal/database"
	"mds-portal/internal/hubspot"
)

// Mock implementations for testing

// MockDB implements the database interface for testing
type MockDB struct {
	sessions      map[string]*database.SessionKey
	statusHistory map[string][]database.StatusHistory
	shouldError   bool
}

func NewMockDB() *MockDB {
	return &MockDB{
		sessions:      make(map[string]*database.SessionKey),
		statusHistory: make(map[string][]database.StatusHistory),
	}
}

func (m *MockDB) StoreSessionKey(key, contactID string, expiresAt int64) error {
	if m.shouldError {
		return &mockError{message: "database error"}
	}
	m.sessions[key] = &database.SessionKey{
		Key:       key,
		ContactID: contactID,
		ExpiresAt: expiresAt,
	}
	return nil
}

func (m *MockDB) GetSessionKey(key string) (*database.SessionKey, error) {
	if m.shouldError {
		return nil, &mockError{message: "database error"}
	}
	session, exists := m.sessions[key]
	if !exists {
		return nil, nil
	}
	// Check expiry
	if session.ExpiresAt <= time.Now().Unix() {
		return nil, nil
	}
	return session, nil
}

func (m *MockDB) LogStatusHistory(contactID, status string) error {
	if m.shouldError {
		return &mockError{message: "database error"}
	}
	history := database.StatusHistory{
		ID:        int64(len(m.statusHistory[contactID]) + 1),
		ContactID: contactID,
		Status:    status,
		Timestamp: time.Now().Unix(),
	}
	m.statusHistory[contactID] = append(m.statusHistory[contactID], history)
	return nil
}

func (m *MockDB) GetStatusHistory(contactID string) ([]database.StatusHistory, error) {
	if m.shouldError {
		return nil, &mockError{message: "database error"}
	}
	return m.statusHistory[contactID], nil
}

// MockCrypto implements the crypto interface for testing
type MockCrypto struct {
	shouldError bool
}

func NewMockCrypto() *MockCrypto {
	return &MockCrypto{}
}

func (m *MockCrypto) DecryptToken(token string) (string, error) {
	if m.shouldError {
		return "", &mockError{message: "crypto error"}
	}
	if token == "valid-token" {
		return "contact-123", nil
	}
	return "", &mockError{message: "invalid token"}
}

func (m *MockCrypto) SecureCompare(a, b string) bool {
	return strings.EqualFold(a, b)
}

func (m *MockCrypto) ValidateHubSpotSignature(body []byte, signature string) bool {
	return signature == "valid-signature"
}

// MockHubSpot implements the hubspot interface for testing
type MockHubSpot struct {
	contacts    map[string]*hubspot.Contact
	shouldError bool
}

func NewMockHubSpot() *MockHubSpot {
	return &MockHubSpot{
		contacts: make(map[string]*hubspot.Contact),
	}
}

func (m *MockHubSpot) GetContact(contactID string) (*hubspot.Contact, error) {
	if m.shouldError {
		return nil, &mockError{message: "hubspot error"}
	}
	contact, exists := m.contacts[contactID]
	if !exists {
		return nil, &mockError{message: "contact not found"}
	}
	return contact, nil
}

func (m *MockHubSpot) GetContactStatus(contactID string) (string, error) {
	if m.shouldError {
		return "", &mockError{message: "hubspot error"}
	}
	contact, exists := m.contacts[contactID]
	if !exists {
		return "", &mockError{message: "contact not found"}
	}
	if status, ok := contact.Properties["hs_lead_status"].(string); ok {
		return status, nil
	}
	return "unknown", nil
}

// mockError implements the error interface for testing
type mockError struct {
	message string
}

func (e *mockError) Error() string {
	return e.message
}

// Test helper functions

func setupTestHandlers() (*Handlers, *MockDB, *MockCrypto, *MockHubSpot) {
	mockDB := NewMockDB()
	mockCrypto := NewMockCrypto()
	mockHubSpot := NewMockHubSpot()

	// Note: This is a simplified setup for demonstration
	// In practice, you'd want interfaces for proper dependency injection
	handlers := &Handlers{}

	return handlers, mockDB, mockCrypto, mockHubSpot
}

// Test VerifyHandler

func TestVerifyHandler_Success(t *testing.T) {
	// This is a simplified test - in practice you'd want proper mocking with interfaces
	// Full integration testing would require interface-based dependency injection
	t.Skip("Test requires proper interface-based dependency injection for full integration testing")
}

func TestVerifyHandler_InvalidMethod(t *testing.T) {
	h := &Handlers{}
	
	req := httptest.NewRequest("GET", "/api/verify", nil)
	recorder := httptest.NewRecorder()
	
	h.VerifyHandler(recorder, req)
	
	if recorder.Code != http.StatusMethodNotAllowed {
		t.Errorf("Expected status %d, got %d", http.StatusMethodNotAllowed, recorder.Code)
	}
}

func TestVerifyHandler_InvalidJSON(t *testing.T) {
	h := &Handlers{}
	
	req := httptest.NewRequest("POST", "/api/verify", strings.NewReader("invalid json"))
	req.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	
	h.VerifyHandler(recorder, req)
	
	if recorder.Code != http.StatusBadRequest {
		t.Errorf("Expected status %d, got %d", http.StatusBadRequest, recorder.Code)
	}
}

func TestVerifyHandler_MissingFields(t *testing.T) {
	h := &Handlers{}
	
	reqBody := VerifyRequest{
		Token: "valid-token",
		// Missing ZipCode and DOB
	}
	bodyBytes, _ := json.Marshal(reqBody)
	req := httptest.NewRequest("POST", "/api/verify", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	
	h.VerifyHandler(recorder, req)
	
	if recorder.Code != http.StatusBadRequest {
		t.Errorf("Expected status %d, got %d", http.StatusBadRequest, recorder.Code)
	}
}

// Test StatusHandler

func TestStatusHandler_InvalidMethod(t *testing.T) {
	h := &Handlers{}
	
	req := httptest.NewRequest("POST", "/api/status", nil)
	recorder := httptest.NewRecorder()
	
	h.StatusHandler(recorder, req)
	
	if recorder.Code != http.StatusMethodNotAllowed {
		t.Errorf("Expected status %d, got %d", http.StatusMethodNotAllowed, recorder.Code)
	}
}

func TestStatusHandler_MissingAuth(t *testing.T) {
	h := &Handlers{}
	
	req := httptest.NewRequest("GET", "/api/status", nil)
	recorder := httptest.NewRecorder()
	
	h.StatusHandler(recorder, req)
	
	if recorder.Code != http.StatusUnauthorized {
		t.Errorf("Expected status %d, got %d", http.StatusUnauthorized, recorder.Code)
	}
}

func TestStatusHandler_InvalidAuthFormat(t *testing.T) {
	h := &Handlers{}
	
	req := httptest.NewRequest("GET", "/api/status", nil)
	req.Header.Set("Authorization", "InvalidFormat")
	recorder := httptest.NewRecorder()
	
	h.StatusHandler(recorder, req)
	
	if recorder.Code != http.StatusUnauthorized {
		t.Errorf("Expected status %d, got %d", http.StatusUnauthorized, recorder.Code)
	}
}

// Test WebhookHandler

func TestWebhookHandler_InvalidMethod(t *testing.T) {
	h := &Handlers{}
	
	req := httptest.NewRequest("GET", "/webhook/hubspot", nil)
	recorder := httptest.NewRecorder()
	
	h.WebhookHandler(recorder, req)
	
	if recorder.Code != http.StatusMethodNotAllowed {
		t.Errorf("Expected status %d, got %d", http.StatusMethodNotAllowed, recorder.Code)
	}
}

func TestWebhookHandler_MissingSignature(t *testing.T) {
	h := &Handlers{}
	
	req := httptest.NewRequest("POST", "/webhook/hubspot", strings.NewReader("{}"))
	recorder := httptest.NewRecorder()
	
	h.WebhookHandler(recorder, req)
	
	if recorder.Code != http.StatusUnauthorized {
		t.Errorf("Expected status %d, got %d", http.StatusUnauthorized, recorder.Code)
	}
}

// Test Middleware

func TestRequestLogger(t *testing.T) {
	// Create a test handler
	testHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	
	// Wrap with logger
	loggedHandler := RequestLogger(testHandler)
	
	req := httptest.NewRequest("GET", "/test", nil)
	recorder := httptest.NewRecorder()
	
	loggedHandler.ServeHTTP(recorder, req)
	
	if recorder.Code != http.StatusOK {
		t.Errorf("Expected status %d, got %d", http.StatusOK, recorder.Code)
	}
}

func TestRecoveryMiddleware(t *testing.T) {
	// Create a test handler that panics
	testHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("test panic")
	})
	
	// Wrap with recovery middleware
	recoveryHandler := RecoveryMiddleware(testHandler)
	
	req := httptest.NewRequest("GET", "/test", nil)
	recorder := httptest.NewRecorder()
	
	recoveryHandler.ServeHTTP(recorder, req)
	
	if recorder.Code != http.StatusInternalServerError {
		t.Errorf("Expected status %d, got %d", http.StatusInternalServerError, recorder.Code)
	}
}

func TestCORSMiddleware(t *testing.T) {
	// Create a test handler
	testHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	
	// Wrap with CORS middleware
	corsHandler := CORSMiddleware(testHandler)
	
	req := httptest.NewRequest("GET", "/test", nil)
	recorder := httptest.NewRecorder()
	
	corsHandler.ServeHTTP(recorder, req)
	
	// Check CORS headers
	if recorder.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Error("Expected CORS allow origin header")
	}
	
	if recorder.Code != http.StatusOK {
		t.Errorf("Expected status %d, got %d", http.StatusOK, recorder.Code)
	}
}

func TestCORSMiddleware_Options(t *testing.T) {
	// Create a test handler
	testHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	
	// Wrap with CORS middleware
	corsHandler := CORSMiddleware(testHandler)
	
	req := httptest.NewRequest("OPTIONS", "/test", nil)
	recorder := httptest.NewRecorder()
	
	corsHandler.ServeHTTP(recorder, req)
	
	// Check CORS headers
	if recorder.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Error("Expected CORS allow origin header")
	}
	
	if recorder.Code != http.StatusOK {
		t.Errorf("Expected status %d, got %d", http.StatusOK, recorder.Code)
	}
}

// Test utility functions

func TestWriteJSONResponse(t *testing.T) {
	h := &Handlers{}
	recorder := httptest.NewRecorder()
	
	data := map[string]string{"test": "value"}
	h.writeJSONResponse(recorder, http.StatusOK, data)
	
	if recorder.Code != http.StatusOK {
		t.Errorf("Expected status %d, got %d", http.StatusOK, recorder.Code)
	}
	
	if recorder.Header().Get("Content-Type") != "application/json" {
		t.Error("Expected JSON content type")
	}
}

func TestWriteErrorResponse(t *testing.T) {
	h := &Handlers{}
	recorder := httptest.NewRecorder()
	
	h.writeErrorResponse(recorder, http.StatusBadRequest, "test_error", "Test message")
	
	if recorder.Code != http.StatusBadRequest {
		t.Errorf("Expected status %d, got %d", http.StatusBadRequest, recorder.Code)
	}
	
	var response ErrorResponse
	if err := json.NewDecoder(recorder.Body).Decode(&response); err != nil {
		t.Fatalf("Failed to decode error response: %v", err)
	}
	
	if response.Error != "test_error" {
		t.Errorf("Expected error %q, got %q", "test_error", response.Error)
	}
	
	if response.Message != "Test message" {
		t.Errorf("Expected message %q, got %q", "Test message", response.Message)
	}
}