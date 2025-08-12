package hubspot

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// MockServerResponse represents a mock HTTP response
type MockServerResponse struct {
	StatusCode int
	Body       interface{}
	Headers    map[string]string
}

// TestServer wraps httptest.Server with additional functionality
type TestServer struct {
	*httptest.Server
	responses map[string]MockServerResponse
	requests  []TestRequest
}

// TestRequest captures request details for verification
type TestRequest struct {
	Method   string
	URL      string
	Headers  http.Header
	Body     string
}

// NewTestServer creates a new test server for HubSpot API testing
func NewTestServer() *TestServer {
	ts := &TestServer{
		responses: make(map[string]MockServerResponse),
		requests:  make([]TestRequest, 0),
	}
	
	ts.Server = httptest.NewServer(http.HandlerFunc(ts.handler))
	return ts
}

// SetResponse sets a mock response for a specific endpoint and method
func (ts *TestServer) SetResponse(method, endpoint string, response MockServerResponse) {
	key := method + " " + endpoint
	ts.responses[key] = response
}

// handler processes incoming requests and returns mock responses
func (ts *TestServer) handler(w http.ResponseWriter, r *http.Request) {
	// Capture request details
	body := ""
	if r.Body != nil {
		buf := make([]byte, 1024)
		n, _ := r.Body.Read(buf)
		body = string(buf[:n])
		r.Body.Close()
	}
	
	ts.requests = append(ts.requests, TestRequest{
		Method:  r.Method,
		URL:     r.URL.RequestURI(), // Use RequestURI to include query parameters
		Headers: r.Header.Clone(),
		Body:    body,
	})
	
	key := r.Method + " " + r.URL.Path
	response, exists := ts.responses[key]
	if !exists {
		http.Error(w, "Not Found", http.StatusNotFound)
		return
	}
	
	// Set custom headers
	for k, v := range response.Headers {
		w.Header().Set(k, v)
	}
	
	w.WriteHeader(response.StatusCode)
	
	if response.Body != nil {
		json.NewEncoder(w).Encode(response.Body)
	}
}

// GetLastRequest returns the most recent request made to the server
func (ts *TestServer) GetLastRequest() *TestRequest {
	if len(ts.requests) == 0 {
		return nil
	}
	return &ts.requests[len(ts.requests)-1]
}

// GetRequestCount returns the total number of requests made
func (ts *TestServer) GetRequestCount() int {
	return len(ts.requests)
}

// ClearRequests clears the captured requests
func (ts *TestServer) ClearRequests() {
	ts.requests = make([]TestRequest, 0)
}

func TestNewClient(t *testing.T) {
	apiKey := "test-api-key"
	client := NewClient(apiKey)
	
	if client == nil {
		t.Fatal("Expected client to be created, got nil")
	}
	
	if client.apiKey != apiKey {
		t.Errorf("Expected API key %s, got %s", apiKey, client.apiKey)
	}
	
	if client.baseURL != DefaultBaseURL {
		t.Errorf("Expected base URL %s, got %s", DefaultBaseURL, client.baseURL)
	}
	
	if client.httpClient == nil {
		t.Error("Expected HTTP client to be initialized")
	}
	
	if client.httpClient.Timeout != DefaultTimeout {
		t.Errorf("Expected timeout %v, got %v", DefaultTimeout, client.httpClient.Timeout)
	}
}

func TestGetContact_Success(t *testing.T) {
	server := NewTestServer()
	defer server.Close()
	
	// Mock successful response
	mockContact := Contact{
		ID: "123",
		Properties: map[string]interface{}{
			"email":     "test@example.com",
			"firstname": "John",
			"lastname":  "Doe",
		},
		CreatedAt: "2023-01-01T00:00:00.000Z",
		UpdatedAt: "2023-01-02T00:00:00.000Z",
	}
	
	server.SetResponse("GET", "/objects/contacts/123", MockServerResponse{
		StatusCode: http.StatusOK,
		Body:       mockContact,
	})
	
	client := NewClient("test-api-key")
	client.baseURL = server.URL
	
	contact, err := client.GetContact("123")
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	
	if contact.ID != "123" {
		t.Errorf("Expected contact ID 123, got %s", contact.ID)
	}
	
	if email, ok := contact.Properties["email"].(string); !ok || email != "test@example.com" {
		t.Errorf("Expected email test@example.com, got %v", contact.Properties["email"])
	}
	
	// Verify request details
	lastReq := server.GetLastRequest()
	if lastReq == nil {
		t.Fatal("Expected request to be captured")
	}
	
	if lastReq.Method != "GET" {
		t.Errorf("Expected GET request, got %s", lastReq.Method)
	}
	
	authHeader := lastReq.Headers.Get("Authorization")
	if authHeader != "Bearer test-api-key" {
		t.Errorf("Expected Bearer test-api-key, got %s", authHeader)
	}
}

func TestGetContact_NotFound(t *testing.T) {
	server := NewTestServer()
	defer server.Close()
	
	// Mock 404 response
	server.SetResponse("GET", "/objects/contacts/999", MockServerResponse{
		StatusCode: http.StatusNotFound,
		Body: ErrorResponse{
			Status:  "error",
			Message: "Contact not found",
		},
	})
	
	client := NewClient("test-api-key")
	client.baseURL = server.URL
	
	contact, err := client.GetContact("999")
	if err == nil {
		t.Fatal("Expected error for non-existent contact")
	}
	
	if contact != nil {
		t.Error("Expected nil contact for error case")
	}
	
	// Verify error type
	hubspotErr, ok := err.(*HubSpotError)
	if !ok {
		t.Errorf("Expected HubSpotError, got %T", err)
	} else {
		if hubspotErr.StatusCode != http.StatusNotFound {
			t.Errorf("Expected status code 404, got %d", hubspotErr.StatusCode)
		}
	}
}

func TestUpdateContact_Success(t *testing.T) {
	server := NewTestServer()
	defer server.Close()
	
	server.SetResponse("PATCH", "/objects/contacts/123", MockServerResponse{
		StatusCode: http.StatusOK,
	})
	
	client := NewClient("test-api-key")
	client.baseURL = server.URL
	
	properties := map[string]string{
		"firstname": "Jane",
		"lastname":  "Smith",
	}
	
	err := client.UpdateContact("123", properties)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	
	// Verify request body
	lastReq := server.GetLastRequest()
	if lastReq == nil {
		t.Fatal("Expected request to be captured")
	}
	
	var reqBody UpdateContactRequest
	if err := json.Unmarshal([]byte(lastReq.Body), &reqBody); err != nil {
		t.Fatalf("Failed to parse request body: %v", err)
	}
	
	if reqBody.Properties["firstname"] != "Jane" {
		t.Errorf("Expected firstname Jane, got %s", reqBody.Properties["firstname"])
	}
	
	if reqBody.Properties["lastname"] != "Smith" {
		t.Errorf("Expected lastname Smith, got %s", reqBody.Properties["lastname"])
	}
}

func TestGetContactStatus_Success(t *testing.T) {
	server := NewTestServer()
	defer server.Close()
	
	mockContact := Contact{
		ID: "123",
		Properties: map[string]interface{}{
			"hs_lead_status": "qualified",
			"email":          "test@example.com",
		},
	}
	
	server.SetResponse("GET", "/objects/contacts/123", MockServerResponse{
		StatusCode: http.StatusOK,
		Body:       mockContact,
	})
	
	client := NewClient("test-api-key")
	client.baseURL = server.URL
	
	status, err := client.GetContactStatus("123")
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	
	if status != "qualified" {
		t.Errorf("Expected status qualified, got %s", status)
	}
}

func TestGetContactStatus_NoStatus(t *testing.T) {
	server := NewTestServer()
	defer server.Close()
	
	mockContact := Contact{
		ID: "123",
		Properties: map[string]interface{}{
			"email": "test@example.com",
		},
	}
	
	server.SetResponse("GET", "/objects/contacts/123", MockServerResponse{
		StatusCode: http.StatusOK,
		Body:       mockContact,
	})
	
	client := NewClient("test-api-key")
	client.baseURL = server.URL
	
	status, err := client.GetContactStatus("123")
	if err == nil {
		t.Fatal("Expected error for contact without status")
	}
	
	if status != "" {
		t.Errorf("Expected empty status, got %s", status)
	}
}

func TestSendEncryptedLink_Success(t *testing.T) {
	server := NewTestServer()
	defer server.Close()
	
	server.SetResponse("PATCH", "/objects/contacts/123", MockServerResponse{
		StatusCode: http.StatusOK,
	})
	
	client := NewClient("test-api-key")
	client.baseURL = server.URL
	
	encryptedLink := "https://portal.example.com/encrypted/abc123"
	
	err := client.SendEncryptedLink("123", encryptedLink)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	
	// Verify request properties
	lastReq := server.GetLastRequest()
	if lastReq == nil {
		t.Fatal("Expected request to be captured")
	}
	
	var reqBody UpdateContactRequest
	if err := json.Unmarshal([]byte(lastReq.Body), &reqBody); err != nil {
		t.Fatalf("Failed to parse request body: %v", err)
	}
	
	if reqBody.Properties["encrypted_portal_link"] != encryptedLink {
		t.Errorf("Expected encrypted link %s, got %s", encryptedLink, reqBody.Properties["encrypted_portal_link"])
	}
	
	if reqBody.Properties["portal_access_status"] != "link_sent" {
		t.Errorf("Expected status link_sent, got %s", reqBody.Properties["portal_access_status"])
	}
	
	// Verify link_sent_at is set
	if reqBody.Properties["link_sent_at"] == "" {
		t.Error("Expected link_sent_at to be set")
	}
}

func TestRetryLogic_Success(t *testing.T) {
	server := NewTestServer()
	defer server.Close()
	
	// First call returns 429 (rate limit), second succeeds
	callCount := 0
	server.Server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		if callCount == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		
		mockContact := Contact{ID: "123", Properties: map[string]interface{}{}}
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(mockContact)
	})
	
	client := NewClient("test-api-key")
	client.baseURL = server.URL
	
	contact, err := client.GetContact("123")
	if err != nil {
		t.Fatalf("Expected no error after retry, got %v", err)
	}
	
	if contact == nil {
		t.Fatal("Expected contact to be returned")
	}
	
	if callCount != 2 {
		t.Errorf("Expected 2 API calls (1 retry), got %d", callCount)
	}
}

func TestRetryLogic_MaxRetriesExceeded(t *testing.T) {
	server := NewTestServer()
	defer server.Close()
	
	// Always return 500 to trigger retries
	callCount := 0
	server.Server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(ErrorResponse{
			Status:  "error",
			Message: "Internal server error",
		})
	})
	
	client := NewClient("test-api-key")
	client.baseURL = server.URL
	
	contact, err := client.GetContact("123")
	if err == nil {
		t.Fatal("Expected error after max retries exceeded")
	}
	
	if contact != nil {
		t.Error("Expected nil contact for error case")
	}
	
	expectedCalls := MaxRetries + 1
	if callCount != expectedCalls {
		t.Errorf("Expected %d API calls (max retries), got %d", expectedCalls, callCount)
	}
}

func TestGetContactByEmail_Success(t *testing.T) {
	server := NewTestServer()
	defer server.Close()
	
	mockContact := Contact{
		ID: "123",
		Properties: map[string]interface{}{
			"email":     "test@example.com",
			"firstname": "John",
		},
	}
	
	server.SetResponse("GET", "/objects/contacts/test@example.com", MockServerResponse{
		StatusCode: http.StatusOK,
		Body:       mockContact,
	})
	
	client := NewClient("test-api-key")
	client.baseURL = server.URL
	
	contact, err := client.GetContactByEmail("test@example.com")
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	
	if contact.ID != "123" {
		t.Errorf("Expected contact ID 123, got %s", contact.ID)
	}
	
	// Verify query parameter
	lastReq := server.GetLastRequest()
	if lastReq == nil {
		t.Fatal("Expected request to be captured")
	}
	
	if !strings.Contains(lastReq.URL, "idProperty=email") {
		t.Error("Expected idProperty=email query parameter")
	}
}

func TestCreateContact_Success(t *testing.T) {
	server := NewTestServer()
	defer server.Close()
	
	mockContact := Contact{
		ID: "456",
		Properties: map[string]interface{}{
			"email":     "new@example.com",
			"firstname": "Jane",
		},
		CreatedAt: time.Now().Format(time.RFC3339),
		UpdatedAt: time.Now().Format(time.RFC3339),
	}
	
	server.SetResponse("POST", "/objects/contacts", MockServerResponse{
		StatusCode: http.StatusCreated,
		Body:       mockContact,
	})
	
	client := NewClient("test-api-key")
	client.baseURL = server.URL
	
	properties := map[string]string{
		"email":     "new@example.com",
		"firstname": "Jane",
	}
	
	contact, err := client.CreateContact(properties)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	
	if contact.ID != "456" {
		t.Errorf("Expected contact ID 456, got %s", contact.ID)
	}
	
	// Verify request method
	lastReq := server.GetLastRequest()
	if lastReq == nil {
		t.Fatal("Expected request to be captured")
	}
	
	if lastReq.Method != "POST" {
		t.Errorf("Expected POST request, got %s", lastReq.Method)
	}
}

func TestHealthCheck_Success(t *testing.T) {
	server := NewTestServer()
	defer server.Close()
	
	server.SetResponse("GET", "/objects/contacts", MockServerResponse{
		StatusCode: http.StatusOK,
		Body:       map[string]interface{}{"results": []interface{}{}},
	})
	
	client := NewClient("test-api-key")
	client.baseURL = server.URL
	
	err := client.HealthCheck()
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	
	// Verify request includes limit parameter
	lastReq := server.GetLastRequest()
	if lastReq == nil {
		t.Fatal("Expected request to be captured")
	}
	
	if !strings.Contains(lastReq.URL, "limit=1") {
		t.Error("Expected limit=1 query parameter")
	}
}

func TestHealthCheck_Failure(t *testing.T) {
	server := NewTestServer()
	defer server.Close()
	
	server.SetResponse("GET", "/objects/contacts", MockServerResponse{
		StatusCode: http.StatusUnauthorized,
		Body: ErrorResponse{
			Status:  "error",
			Message: "Invalid API key",
		},
	})
	
	client := NewClient("invalid-api-key")
	client.baseURL = server.URL
	
	err := client.HealthCheck()
	if err == nil {
		t.Fatal("Expected error for health check failure")
	}
	
	if !strings.Contains(err.Error(), "failed with status 401") {
		t.Errorf("Expected status 401 in error message, got %s", err.Error())
	}
}

func TestContextCancellation(t *testing.T) {
	server := NewTestServer()
	defer server.Close()
	
	// Create a context that will be cancelled
	ctx, cancel := context.WithCancel(context.Background())
	
	// Set up server to delay response
	server.Server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(100 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(Contact{ID: "123"})
	})
	
	client := NewClient("test-api-key")
	client.baseURL = server.URL
	
	// Cancel context before request completes
	go func() {
		time.Sleep(50 * time.Millisecond)
		cancel()
	}()
	
	contact, err := client.GetContactWithContext(ctx, "123")
	if err == nil {
		t.Fatal("Expected error due to context cancellation")
	}
	
	if contact != nil {
		t.Error("Expected nil contact for cancelled context")
	}
	
	if !strings.Contains(err.Error(), "context canceled") {
		t.Errorf("Expected context cancellation error, got %s", err.Error())
	}
}

func TestHubSpotError_Error(t *testing.T) {
	err := &HubSpotError{
		Status:     "error",
		Message:    "Invalid request",
		StatusCode: 400,
		Category:   "VALIDATION_ERROR",
	}
	
	expected := "HubSpot API error (status 400): error - Invalid request"
	if err.Error() != expected {
		t.Errorf("Expected error message %s, got %s", expected, err.Error())
	}
}

func TestClientConcurrency(t *testing.T) {
	server := NewTestServer()
	defer server.Close()
	
	mockContact := Contact{
		ID: "123",
		Properties: map[string]interface{}{
			"email": "test@example.com",
		},
	}
	
	server.SetResponse("GET", "/objects/contacts/123", MockServerResponse{
		StatusCode: http.StatusOK,
		Body:       mockContact,
	})
	
	client := NewClient("test-api-key")
	client.baseURL = server.URL
	
	// Run multiple concurrent requests
	const numRequests = 5
	results := make(chan error, numRequests)
	
	for i := 0; i < numRequests; i++ {
		go func(id int) {
			_, err := client.GetContact("123")
			results <- err
		}(i)
	}
	
	// Wait for all requests to complete
	var errors []error
	for i := 0; i < numRequests; i++ {
		err := <-results
		if err != nil {
			errors = append(errors, err)
		}
	}
	
	// Check that no errors occurred
	if len(errors) > 0 {
		t.Errorf("Got %d errors in concurrent requests: %v", len(errors), errors)
	}
	
	// Verify all requests were made (with some tolerance for timing)
	requestCount := server.GetRequestCount()
	if requestCount < numRequests {
		t.Errorf("Expected at least %d requests, got %d", numRequests, requestCount)
	}
}