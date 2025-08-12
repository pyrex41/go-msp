package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"sync"
	"time"

	"mds-portal/internal/crypto"
	"mds-portal/internal/hubspot"
)

const (
	maxConcurrent = 10 // Max concurrent goroutines for processing
	batchSize     = 100 // HubSpot API batch size
)

type Config struct {
	HubSpotAPIKey string
	BaseURL       string
	EncryptionKey []byte
	DryRun        bool
	Limit         int
}

type ContactUpdate struct {
	ContactID string
	Email     string
	Token     string
	URL       string
	Error     error
}

func main() {
	var (
		dryRun = flag.Bool("dry-run", false, "Run without updating HubSpot")
		limit  = flag.Int("limit", 0, "Limit number of contacts to process (0 = all)")
		baseURL = flag.String("base-url", "", "Base URL for verification links (e.g., https://portal.example.com)")
	)
	flag.Parse()

	// Load configuration
	config := &Config{
		HubSpotAPIKey: os.Getenv("HUBSPOT_API_KEY"),
		DryRun:        *dryRun,
		Limit:         *limit,
		BaseURL:       *baseURL,
	}

	if config.HubSpotAPIKey == "" {
		log.Fatal("HUBSPOT_API_KEY environment variable is required")
	}

	// Load encryption key
	encKey, err := crypto.LoadEncryptionKey()
	if err != nil {
		log.Fatalf("Failed to load encryption key: %v", err)
	}
	config.EncryptionKey = encKey

	// Set base URL
	if config.BaseURL == "" {
		config.BaseURL = os.Getenv("PRODUCTION_URL")
		if config.BaseURL == "" {
			config.BaseURL = fmt.Sprintf("http://localhost:%s", os.Getenv("PORT"))
			if config.BaseURL == "http://localhost:" {
				config.BaseURL = "http://localhost:8082"
			}
		}
	}

	log.Printf("Starting bulk update with base URL: %s", config.BaseURL)
	if config.DryRun {
		log.Println("DRY RUN MODE - No updates will be made to HubSpot")
	}

	// Create HubSpot client
	hsClient := hubspot.NewClient(config.HubSpotAPIKey)

	// Fetch all contacts with pagination
	contacts, err := fetchAllContacts(hsClient, config.Limit)
	if err != nil {
		log.Fatalf("Failed to fetch contacts: %v", err)
	}

	log.Printf("Found %d contacts to process", len(contacts))

	// Process contacts concurrently
	results := processContactsConcurrently(contacts, config)

	// Batch update HubSpot if not dry run
	if !config.DryRun {
		err = batchUpdateHubSpot(hsClient, results)
		if err != nil {
			log.Printf("Error during batch update: %v", err)
		}
	}

	// Print summary
	printSummary(results)
}

func fetchAllContacts(client *hubspot.Client, limit int) ([]*hubspot.Contact, error) {
	ctx := context.Background()
	var allContacts []*hubspot.Contact
	after := ""
	
	for {
		// Build search request
		searchReq := hubspot.SearchRequest{
			FilterGroups: []hubspot.FilterGroup{
				{
					Filters: []hubspot.Filter{
						{
							PropertyName: "email",
							Operator:     "HAS_PROPERTY",
						},
					},
				},
			},
			Properties: []string{"email", "firstname", "lastname", "zip", "date_of_birth"},
			Limit:      batchSize,
			After:      after,
		}

		// Search contacts
		result, err := client.SearchContactsWithContext(ctx, searchReq)
		if err != nil {
			return nil, fmt.Errorf("failed to search contacts: %w", err)
		}

		allContacts = append(allContacts, result.Results...)

		// Check if we've reached the limit
		if limit > 0 && len(allContacts) >= limit {
			allContacts = allContacts[:limit]
			break
		}

		// Check for more pages
		if result.Paging == nil || result.Paging.Next == nil {
			break
		}
		after = result.Paging.Next.After

		log.Printf("Fetched %d contacts so far...", len(allContacts))
	}

	return allContacts, nil
}

func processContactsConcurrently(contacts []*hubspot.Contact, config *Config) []ContactUpdate {
	var wg sync.WaitGroup
	semaphore := make(chan struct{}, maxConcurrent)
	resultsChan := make(chan ContactUpdate, len(contacts))

	for _, contact := range contacts {
		wg.Add(1)
		go func(c *hubspot.Contact) {
			defer wg.Done()
			semaphore <- struct{}{} // Acquire
			defer func() { <-semaphore }() // Release

			update := processContact(c, config)
			resultsChan <- update
		}(contact)
	}

	// Wait for all goroutines to complete
	go func() {
		wg.Wait()
		close(resultsChan)
	}()

	// Collect results
	var results []ContactUpdate
	for update := range resultsChan {
		results = append(results, update)
		if len(results)%100 == 0 {
			log.Printf("Processed %d/%d contacts...", len(results), len(contacts))
		}
	}

	return results
}

func processContact(contact *hubspot.Contact, config *Config) ContactUpdate {
	update := ContactUpdate{
		ContactID: contact.ID,
	}

	// Get email
	if emailProp, ok := contact.Properties["email"]; ok {
		if email, ok := emailProp.(string); ok {
			update.Email = email
		}
	}

	// Generate token
	token, err := crypto.EncryptToken(contact.ID, config.EncryptionKey)
	if err != nil {
		update.Error = fmt.Errorf("failed to generate token: %w", err)
		return update
	}

	update.Token = token
	update.URL = fmt.Sprintf("%s/?token=%s", config.BaseURL, token)

	return update
}

func batchUpdateHubSpot(client *hubspot.Client, updates []ContactUpdate) error {
	ctx := context.Background()
	
	// Filter successful updates
	var validUpdates []ContactUpdate
	for _, u := range updates {
		if u.Error == nil && u.URL != "" {
			validUpdates = append(validUpdates, u)
		}
	}

	log.Printf("Updating %d contacts in HubSpot...", len(validUpdates))

	// Process in batches of 100 (HubSpot limit)
	for i := 0; i < len(validUpdates); i += batchSize {
		end := i + batchSize
		if end > len(validUpdates) {
			end = len(validUpdates)
		}

		batch := validUpdates[i:end]
		
		// Build batch update request
		var batchInputs []hubspot.BatchUpdateInput
		for _, update := range batch {
			batchInputs = append(batchInputs, hubspot.BatchUpdateInput{
				ID: update.ContactID,
				Properties: map[string]string{
					"plan_status_link": update.URL,
				},
			})
		}

		// Send batch update
		err := client.BatchUpdateContactsWithContext(ctx, batchInputs)
		if err != nil {
			log.Printf("Error updating batch %d-%d: %v", i, end, err)
			// Continue with other batches
		} else {
			log.Printf("Updated batch %d-%d successfully", i, end)
		}

		// Rate limiting - HubSpot allows 100 requests per 10 seconds
		time.Sleep(100 * time.Millisecond)
	}

	return nil
}

func printSummary(results []ContactUpdate) {
	var success, failed int
	var failedEmails []string

	for _, r := range results {
		if r.Error != nil {
			failed++
			if r.Email != "" {
				failedEmails = append(failedEmails, fmt.Sprintf("%s: %v", r.Email, r.Error))
			}
		} else {
			success++
		}
	}

	fmt.Println("\n========== SUMMARY ==========")
	fmt.Printf("✅ Successfully processed: %d contacts\n", success)
	fmt.Printf("❌ Failed: %d contacts\n", failed)
	
	if len(failedEmails) > 0 && len(failedEmails) <= 10 {
		fmt.Println("\nFailed contacts:")
		for _, email := range failedEmails {
			fmt.Printf("  - %s\n", email)
		}
	} else if len(failedEmails) > 10 {
		fmt.Printf("\nShowing first 10 failed contacts (total: %d):\n", len(failedEmails))
		for i := 0; i < 10; i++ {
			fmt.Printf("  - %s\n", failedEmails[i])
		}
	}
}