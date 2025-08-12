# HubSpot API Client

This package provides a robust Go client for interacting with the HubSpot CRM API v3.

## Features

- **Complete Contact Management**: Create, read, update, and search contacts
- **Robust Error Handling**: Custom HubSpot error types with detailed error information
- **Retry Logic**: Exponential backoff retry mechanism for rate limits and server errors
- **Context Support**: Full context support for request cancellation and timeouts
- **Production Ready**: Proper logging, monitoring hooks, and concurrent-safe operations
- **Comprehensive Testing**: Full test suite with mock server and edge case coverage

## Quick Start

```go
import "mds-portal/internal/hubspot"

// Create client
client := hubspot.NewClient("your-api-key-here")

// Get a contact
contact, err := client.GetContact("123")
if err != nil {
    log.Printf("Error getting contact: %v", err)
    return
}

// Update contact properties
err = client.UpdateContact("123", map[string]string{
    "firstname": "John",
    "lastname": "Doe",
})

// Send encrypted portal link
err = client.SendEncryptedLink("123", "https://portal.example.com/encrypted/abc123")
```

## Client Configuration

The client is configured with sensible defaults:

- **Base URL**: `https://api.hubapi.com/crm/v3`
- **Timeout**: 30 seconds
- **Max Retries**: 3 attempts with exponential backoff
- **Retry Logic**: Automatic retry for 429 (rate limit) and 5xx (server error) responses

## Available Methods

### Contact Operations

- `GetContact(contactId string) (*Contact, error)` - Fetch contact by ID
- `GetContactByEmail(email string) (*Contact, error)` - Search contact by email
- `CreateContact(properties map[string]string) (*Contact, error)` - Create new contact
- `UpdateContact(contactId string, properties map[string]string) error` - Update contact properties
- `GetContactStatus(contactId string) (string, error)` - Get contact status (hs_lead_status, lifecyclestage, or status)
- `SendEncryptedLink(contactId, encryptedLink string) error` - Update contact with encrypted portal link

### Context-Aware Methods

All methods have context-aware variants (e.g., `GetContactWithContext`) for better control over request lifecycle.

### Health Check

- `HealthCheck() error` - Verify API connectivity and authentication

## Error Handling

The client provides detailed error information through the `HubSpotError` type:

```go
if err != nil {
    if hubspotErr, ok := err.(*hubspot.HubSpotError); ok {
        log.Printf("HubSpot API error: Status %d, Message: %s", 
            hubspotErr.StatusCode, hubspotErr.Message)
    }
}
```

## Data Structures

### Contact
```go
type Contact struct {
    ID         string                 `json:"id"`
    Properties map[string]interface{} `json:"properties"`
    CreatedAt  string                `json:"createdAt"`
    UpdatedAt  string                `json:"updatedAt"`
}
```

### HubSpotError
```go
type HubSpotError struct {
    Status     string `json:"status"`
    Message    string `json:"message"`
    StatusCode int    `json:"-"`
    Category   string `json:"category"`
}
```

## Testing

Run the test suite:

```bash
go test ./internal/hubspot/ -v
```

The tests include:
- Mock HTTP server for API simulation
- Success and error scenarios
- Retry logic verification
- Context cancellation testing
- Concurrent request handling
- Error parsing validation

## Thread Safety

The client is concurrent-safe and can be used from multiple goroutines simultaneously. The underlying `http.Client` handles connection pooling and concurrent requests efficiently.

## Production Considerations

- **API Key Security**: Store API keys securely and rotate them regularly
- **Rate Limiting**: The client handles HubSpot's rate limits automatically with exponential backoff
- **Monitoring**: All requests include structured logging for observability
- **Timeouts**: Use context with appropriate timeouts for long-running operations
- **Error Handling**: Always check and handle errors appropriately in production code

## Example: Portal Integration

```go
// Typical usage in the mds-portal application
func SendPortalAccess(contactID, encryptedLink string) error {
    client := hubspot.NewClient(os.Getenv("HUBSPOT_API_KEY"))
    
    // Verify contact exists and get current status
    contact, err := client.GetContact(contactID)
    if err != nil {
        return fmt.Errorf("failed to get contact: %w", err)
    }
    
    // Send encrypted link
    if err := client.SendEncryptedLink(contactID, encryptedLink); err != nil {
        return fmt.Errorf("failed to send encrypted link: %w", err)
    }
    
    log.Printf("Successfully sent portal access to contact %s", contactID)
    return nil
}
```