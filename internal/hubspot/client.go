// Package hubspot provides integration with the HubSpot CRM API.
// This package handles authentication, API requests, and data synchronization
// with HubSpot services including contacts, deals, companies, and custom objects.
package hubspot

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"time"
)

const (
	// DefaultBaseURL is the base URL for HubSpot API v3
	DefaultBaseURL = "https://api.hubapi.com/crm/v3"
	
	// DefaultTimeout is the default HTTP client timeout
	DefaultTimeout = 30 * time.Second
	
	// MaxRetries is the maximum number of retry attempts
	MaxRetries = 3
	
	// BaseBackoffDelay is the initial backoff delay for retries
	BaseBackoffDelay = 1 * time.Second
)

// Client represents a HubSpot API client
type Client struct {
	httpClient *http.Client
	apiKey     string
	baseURL    string
}

// Contact represents a HubSpot contact
type Contact struct {
	ID         string                 `json:"id"`
	Properties map[string]interface{} `json:"properties"`
	CreatedAt  string                `json:"createdAt"`
	UpdatedAt  string                `json:"updatedAt"`
}

// SearchRequest represents a search request to HubSpot
type SearchRequest struct {
	FilterGroups []FilterGroup `json:"filterGroups"`
	Properties   []string      `json:"properties"`
	Limit        int           `json:"limit"`
	After        string        `json:"after,omitempty"`
}

// FilterGroup represents a group of filters
type FilterGroup struct {
	Filters []Filter `json:"filters"`
}

// Filter represents a search filter
type Filter struct {
	PropertyName string `json:"propertyName"`
	Operator     string `json:"operator"`
	Value        string `json:"value,omitempty"`
}

// SearchResult represents search results from HubSpot
type SearchResult struct {
	Results []*Contact `json:"results"`
	Paging  *Paging    `json:"paging,omitempty"`
}

// Paging represents pagination info
type Paging struct {
	Next *Next `json:"next,omitempty"`
}

// Next represents next page info
type Next struct {
	After string `json:"after"`
}

// BatchUpdateInput represents a single contact update in a batch
type BatchUpdateInput struct {
	ID         string            `json:"id"`
	Properties map[string]string `json:"properties"`
}

// BatchUpdateRequest represents a batch update request
type BatchUpdateRequest struct {
	Inputs []BatchUpdateInput `json:"inputs"`
}

// UpdateContactRequest represents a request to update a contact
type UpdateContactRequest struct {
	Properties map[string]string `json:"properties"`
}

// HubSpotError represents an error response from the HubSpot API
type HubSpotError struct {
	Status     string `json:"status"`
	Message    string `json:"message"`
	StatusCode int    `json:"-"`
	Category   string `json:"category"`
}

func (e *HubSpotError) Error() string {
	return fmt.Sprintf("HubSpot API error (status %d): %s - %s", e.StatusCode, e.Status, e.Message)
}

// ErrorResponse represents the structure of HubSpot error responses
type ErrorResponse struct {
	Status   string `json:"status"`
	Message  string `json:"message"`
	Category string `json:"category"`
}

// NewClient creates a new HubSpot API client
func NewClient(apiKey string) *Client {
	return &Client{
		httpClient: &http.Client{
			Timeout: DefaultTimeout,
		},
		apiKey:  apiKey,
		baseURL: DefaultBaseURL,
	}
}

// makeRequest performs an HTTP request with retry logic and proper error handling
func (c *Client) makeRequest(ctx context.Context, method, endpoint string, body interface{}) (*http.Response, error) {
	url := c.baseURL + endpoint
	
	var reqBody io.Reader
	if body != nil {
		jsonBody, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal request body: %w", err)
		}
		reqBody = bytes.NewReader(jsonBody)
	}
	
	var lastErr error
	for attempt := 0; attempt <= MaxRetries; attempt++ {
		req, err := http.NewRequestWithContext(ctx, method, url, reqBody)
		if err != nil {
			return nil, fmt.Errorf("failed to create request: %w", err)
		}
		
		// Set headers
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "mds-portal/1.0")
		
		resp, err := c.httpClient.Do(req)
		if err != nil {
			lastErr = fmt.Errorf("HTTP request failed: %w", err)
			if attempt < MaxRetries {
				c.waitForRetry(attempt)
				continue
			}
			return nil, lastErr
		}
		
		// Handle rate limiting (429) and server errors (5xx)
		if resp.StatusCode == 429 || (resp.StatusCode >= 500 && resp.StatusCode < 600) {
			resp.Body.Close()
			if attempt < MaxRetries {
				log.Printf("Retryable error (status %d), attempt %d/%d", resp.StatusCode, attempt+1, MaxRetries+1)
				c.waitForRetry(attempt)
				continue
			}
		}
		
		return resp, nil
	}
	
	return nil, lastErr
}

// waitForRetry implements exponential backoff for retry logic
func (c *Client) waitForRetry(attempt int) {
	backoff := time.Duration(math.Pow(2, float64(attempt))) * BaseBackoffDelay
	log.Printf("Waiting %v before retry attempt %d", backoff, attempt+1)
	time.Sleep(backoff)
}

// parseError extracts error information from HubSpot API response
func (c *Client) parseError(resp *http.Response) error {
	defer resp.Body.Close()
	
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return &HubSpotError{
			Status:     "unknown",
			Message:    fmt.Sprintf("Failed to read error response: %v", err),
			StatusCode: resp.StatusCode,
		}
	}
	
	var errorResp ErrorResponse
	if err := json.Unmarshal(body, &errorResp); err != nil {
		return &HubSpotError{
			Status:     "unknown",
			Message:    string(body),
			StatusCode: resp.StatusCode,
		}
	}
	
	return &HubSpotError{
		Status:     errorResp.Status,
		Message:    errorResp.Message,
		Category:   errorResp.Category,
		StatusCode: resp.StatusCode,
	}
}

// GetContact fetches a contact by ID from HubSpot
func (c *Client) GetContact(contactId string) (*Contact, error) {
	return c.GetContactWithContext(context.Background(), contactId)
}

// GetContactWithContext fetches a contact by ID with context support
func (c *Client) GetContactWithContext(ctx context.Context, contactId string) (*Contact, error) {
	// Request specific properties including custom ones
	endpoint := fmt.Sprintf("/objects/contacts/%s?properties=email,firstname,lastname,zip,date_of_birth,hs_lead_status,lifecyclestage,supplemental_plan_status,supplemental_plan_type", contactId)
	
	resp, err := c.makeRequest(ctx, "GET", endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to get contact: %w", err)
	}
	defer resp.Body.Close()
	
	if resp.StatusCode != http.StatusOK {
		return nil, c.parseError(resp)
	}
	
	var contact Contact
	if err := json.NewDecoder(resp.Body).Decode(&contact); err != nil {
		return nil, fmt.Errorf("failed to decode contact response: %w", err)
	}
	
	return &contact, nil
}

// UpdateContact updates a contact's properties in HubSpot
func (c *Client) UpdateContact(contactId string, properties map[string]string) error {
	return c.UpdateContactWithContext(context.Background(), contactId, properties)
}

// UpdateContactWithContext updates a contact with context support
func (c *Client) UpdateContactWithContext(ctx context.Context, contactId string, properties map[string]string) error {
	endpoint := fmt.Sprintf("/objects/contacts/%s", contactId)
	
	reqBody := UpdateContactRequest{
		Properties: properties,
	}
	
	resp, err := c.makeRequest(ctx, "PATCH", endpoint, reqBody)
	if err != nil {
		return fmt.Errorf("failed to update contact: %w", err)
	}
	defer resp.Body.Close()
	
	if resp.StatusCode != http.StatusOK {
		return c.parseError(resp)
	}
	
	return nil
}

// GetContactStatus retrieves the latest status property value for a contact
func (c *Client) GetContactStatus(contactId string) (string, error) {
	return c.GetContactStatusWithContext(context.Background(), contactId)
}

// GetContactStatusWithContext retrieves contact status with context support
func (c *Client) GetContactStatusWithContext(ctx context.Context, contactId string) (string, error) {
	contact, err := c.GetContactWithContext(ctx, contactId)
	if err != nil {
		return "", fmt.Errorf("failed to get contact for status: %w", err)
	}
	
	// Look for common status properties
	statusProperties := []string{"hs_lead_status", "lifecyclestage", "status"}
	
	for _, prop := range statusProperties {
		if value, exists := contact.Properties[prop]; exists && value != nil {
			if str, ok := value.(string); ok && str != "" {
				return str, nil
			}
		}
	}
	
	return "", fmt.Errorf("no status property found for contact %s", contactId)
}

// SendEncryptedLink updates a contact with an encrypted link
func (c *Client) SendEncryptedLink(contactId, encryptedLink string) error {
	return c.SendEncryptedLinkWithContext(context.Background(), contactId, encryptedLink)
}

// SendEncryptedLinkWithContext updates contact with encrypted link and context support
func (c *Client) SendEncryptedLinkWithContext(ctx context.Context, contactId, encryptedLink string) error {
	properties := map[string]string{
		"encrypted_portal_link": encryptedLink,
		"link_sent_at":         time.Now().UTC().Format(time.RFC3339),
		"portal_access_status": "link_sent",
	}
	
	if err := c.UpdateContactWithContext(ctx, contactId, properties); err != nil {
		return fmt.Errorf("failed to send encrypted link to contact: %w", err)
	}
	
	log.Printf("Successfully sent encrypted link to contact %s", contactId)
	return nil
}

// GetContactByEmail searches for a contact by email address
func (c *Client) GetContactByEmail(email string) (*Contact, error) {
	return c.GetContactByEmailWithContext(context.Background(), email)
}

// GetContactByEmailWithContext searches for a contact by email with context support
func (c *Client) GetContactByEmailWithContext(ctx context.Context, email string) (*Contact, error) {
	endpoint := fmt.Sprintf("/objects/contacts/%s?idProperty=email&properties=email,firstname,lastname,zip,date_of_birth,hs_lead_status,lifecyclestage,supplemental_plan_status,supplemental_plan_type", email)
	
	resp, err := c.makeRequest(ctx, "GET", endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to get contact by email: %w", err)
	}
	defer resp.Body.Close()
	
	if resp.StatusCode != http.StatusOK {
		return nil, c.parseError(resp)
	}
	
	var contact Contact
	if err := json.NewDecoder(resp.Body).Decode(&contact); err != nil {
		return nil, fmt.Errorf("failed to decode contact response: %w", err)
	}
	
	return &contact, nil
}

// SearchContactByEmail searches for contacts by email address and returns a slice
func (c *Client) SearchContactByEmail(email string) ([]*Contact, error) {
	contact, err := c.GetContactByEmail(email)
	if err != nil {
		return nil, err
	}
	return []*Contact{contact}, nil
}

// SearchContacts searches for contacts using the HubSpot search API
func (c *Client) SearchContacts(req SearchRequest) (*SearchResult, error) {
	return c.SearchContactsWithContext(context.Background(), req)
}

// SearchContactsWithContext searches for contacts with context support
func (c *Client) SearchContactsWithContext(ctx context.Context, req SearchRequest) (*SearchResult, error) {
	endpoint := "/objects/contacts/search"
	
	resp, err := c.makeRequest(ctx, "POST", endpoint, req)
	if err != nil {
		return nil, fmt.Errorf("failed to search contacts: %w", err)
	}
	defer resp.Body.Close()
	
	if resp.StatusCode != http.StatusOK {
		return nil, c.parseError(resp)
	}
	
	var result SearchResult
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode search results: %w", err)
	}
	
	return &result, nil
}

// BatchUpdateContacts updates multiple contacts in a single request
func (c *Client) BatchUpdateContacts(inputs []BatchUpdateInput) error {
	return c.BatchUpdateContactsWithContext(context.Background(), inputs)
}

// BatchUpdateContactsWithContext updates multiple contacts with context support
func (c *Client) BatchUpdateContactsWithContext(ctx context.Context, inputs []BatchUpdateInput) error {
	endpoint := "/objects/contacts/batch/update"
	
	req := BatchUpdateRequest{
		Inputs: inputs,
	}
	
	resp, err := c.makeRequest(ctx, "POST", endpoint, req)
	if err != nil {
		return fmt.Errorf("failed to batch update contacts: %w", err)
	}
	defer resp.Body.Close()
	
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusMultiStatus {
		return c.parseError(resp)
	}
	
	return nil
}

// CreateContact creates a new contact in HubSpot
func (c *Client) CreateContact(properties map[string]string) (*Contact, error) {
	return c.CreateContactWithContext(context.Background(), properties)
}

// CreateContactWithContext creates a contact with context support
func (c *Client) CreateContactWithContext(ctx context.Context, properties map[string]string) (*Contact, error) {
	endpoint := "/objects/contacts"
	
	reqBody := UpdateContactRequest{
		Properties: properties,
	}
	
	resp, err := c.makeRequest(ctx, "POST", endpoint, reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to create contact: %w", err)
	}
	defer resp.Body.Close()
	
	if resp.StatusCode != http.StatusCreated {
		return nil, c.parseError(resp)
	}
	
	var contact Contact
	if err := json.NewDecoder(resp.Body).Decode(&contact); err != nil {
		return nil, fmt.Errorf("failed to decode contact response: %w", err)
	}
	
	return &contact, nil
}

// HealthCheck performs a basic health check against the HubSpot API
func (c *Client) HealthCheck() error {
	return c.HealthCheckWithContext(context.Background())
}

// HealthCheckWithContext performs health check with context support
func (c *Client) HealthCheckWithContext(ctx context.Context) error {
	// Use a simple endpoint to verify API connectivity
	endpoint := "/objects/contacts?limit=1"
	
	resp, err := c.makeRequest(ctx, "GET", endpoint, nil)
	if err != nil {
		return fmt.Errorf("HubSpot health check failed: %w", err)
	}
	defer resp.Body.Close()
	
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HubSpot health check failed with status %d", resp.StatusCode)
	}
	
	return nil
}