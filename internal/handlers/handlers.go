package handlers

import (
	"encoding/json"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path"
	"strings"
	"time"

	"mds-portal/internal/crypto"
	"mds-portal/internal/database"
	"mds-portal/internal/hubspot"
)

// Handlers contains all dependencies for HTTP handlers
type Handlers struct {
	db      *database.DB
	crypto  *crypto.Crypto
	hubspot *hubspot.Client
}

// NewHandlers creates a new Handlers instance with dependencies
func NewHandlers(db *database.DB, c *crypto.Crypto, hubspotClient *hubspot.Client) *Handlers {
	return &Handlers{
		db:      db,
		crypto:  c,
		hubspot: hubspotClient,
	}
}

// Request/Response structs

// VerifyRequest represents the request body for token verification
type VerifyRequest struct {
	Token   string `json:"token"`
	ZipCode string `json:"zipCode"`
	DOB     string `json:"dob"`
}

// VerifyResponse represents the response for successful verification
type VerifyResponse struct {
	SessionKey string `json:"sessionKey"`
	ExpiresAt  int64  `json:"expiresAt"`
}

// StatusResponse represents the response for status queries
type StatusResponse struct {
	ContactID     string                     `json:"contactId"`
	StatusHistory []database.StatusHistory   `json:"statusHistory"`
}

// ErrorResponse represents error responses
type ErrorResponse struct {
	Error   string `json:"error"`
	Message string `json:"message"`
}

// HubSpotWebhookPayload represents the webhook payload structure
type HubSpotWebhookPayload struct {
	EventType string `json:"eventType"`
	ObjectID  string `json:"objectId"`
	ObjectType string `json:"objectType"`
	PropertNames []string `json:"propertyNames"`
	Timestamp int64 `json:"timestamp"`
}

// Utility functions

// writeJSONResponse writes a JSON response with the specified status code
func (h *Handlers) writeJSONResponse(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(data); err != nil {
		log.Printf("Error encoding JSON response: %v", err)
	}
}

// writeErrorResponse writes a standardized error response
func (h *Handlers) writeErrorResponse(w http.ResponseWriter, status int, errType, message string) {
	response := ErrorResponse{
		Error:   errType,
		Message: message,
	}
	h.writeJSONResponse(w, status, response)
}

// Handler implementations

// BulkGenerateLinksHandler handles POST /api/test/bulk-generate-links requests (DEV MODE ONLY)
func (h *Handlers) BulkGenerateLinksHandler(w http.ResponseWriter, r *http.Request) {
	// Only allow in dev mode
	if os.Getenv("DEV_MODE") != "true" {
		h.writeErrorResponse(w, http.StatusForbidden, "forbidden", "Test endpoint only available in dev mode")
		return
	}

	// Only allow POST requests
	if r.Method != http.MethodPost {
		h.writeErrorResponse(w, http.StatusMethodNotAllowed, "method_not_allowed", "Only POST method is allowed")
		return
	}

	// Parse JSON request
	var req struct {
		Emails []string `json:"emails"`
		UpdateHubSpot bool `json:"updateHubSpot"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.writeErrorResponse(w, http.StatusBadRequest, "invalid_request", "Invalid JSON format")
		return
	}

	baseURL := os.Getenv("PRODUCTION_URL")
	if baseURL == "" {
		baseURL = "http://localhost:" + os.Getenv("PORT")
	}

	type Result struct {
		Email string `json:"email"`
		ContactID string `json:"contactId"`
		Token string `json:"token"`
		URL string `json:"url"`
		Success bool `json:"success"`
		Error string `json:"error,omitempty"`
	}

	results := []Result{}

	for _, email := range req.Emails {
		result := Result{Email: email}

		// Search for contact by email
		contacts, err := h.hubspot.SearchContactByEmail(email)
		if err != nil || len(contacts) == 0 {
			result.Error = "Contact not found"
			results = append(results, result)
			continue
		}

		contactID := contacts[0].ID
		result.ContactID = contactID

		// Generate token
		token, err := h.crypto.GenerateToken(contactID)
		if err != nil {
			result.Error = "Failed to generate token"
			results = append(results, result)
			continue
		}

		result.Token = token
		result.URL = baseURL + "/?token=" + token

		// Update HubSpot if requested
		if req.UpdateHubSpot {
			properties := map[string]string{
				"plan_status_link": result.URL,
			}
			if err := h.hubspot.UpdateContact(contactID, properties); err != nil {
				result.Error = "Failed to update HubSpot"
				results = append(results, result)
				continue
			}
		}

		result.Success = true
		results = append(results, result)
	}

	h.writeJSONResponse(w, http.StatusOK, results)
}

// SaveLinkHandler handles POST /api/test/save-link requests (DEV MODE ONLY)
func (h *Handlers) SaveLinkHandler(w http.ResponseWriter, r *http.Request) {
	// Only allow in dev mode
	if os.Getenv("DEV_MODE") != "true" {
		h.writeErrorResponse(w, http.StatusForbidden, "forbidden", "Test endpoint only available in dev mode")
		return
	}

	// Only allow POST requests
	if r.Method != http.MethodPost {
		h.writeErrorResponse(w, http.StatusMethodNotAllowed, "method_not_allowed", "Only POST method is allowed")
		return
	}

	// Parse JSON request
	var req struct {
		ContactID string `json:"contactId"`
		URL       string `json:"url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.writeErrorResponse(w, http.StatusBadRequest, "invalid_request", "Invalid JSON format")
		return
	}

	// Update HubSpot contact with the verification link
	properties := map[string]string{
		"plan_status_link": req.URL,
	}
	
	if err := h.hubspot.UpdateContact(req.ContactID, properties); err != nil {
		log.Printf("Failed to update HubSpot contact %s with verification link: %v", req.ContactID, err)
		h.writeErrorResponse(w, http.StatusInternalServerError, "update_failed", "Failed to update HubSpot")
		return
	}

	log.Printf("Successfully updated contact %s with verification link in HubSpot", req.ContactID)
	
	response := struct {
		Success bool   `json:"success"`
		Message string `json:"message"`
	}{
		Success: true,
		Message: "Link saved to HubSpot successfully",
	}

	h.writeJSONResponse(w, http.StatusOK, response)
}

// TestGenerateTokenHandler handles POST /api/test/generate-token requests (DEV MODE ONLY)
func (h *Handlers) TestGenerateTokenHandler(w http.ResponseWriter, r *http.Request) {
	// Only allow in dev mode
	if os.Getenv("DEV_MODE") != "true" {
		h.writeErrorResponse(w, http.StatusForbidden, "forbidden", "Test endpoint only available in dev mode")
		return
	}

	// Only allow POST requests
	if r.Method != http.MethodPost {
		h.writeErrorResponse(w, http.StatusMethodNotAllowed, "method_not_allowed", "Only POST method is allowed")
		return
	}

	// Parse JSON request
	var req struct {
		Email string `json:"email"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.writeErrorResponse(w, http.StatusBadRequest, "invalid_request", "Invalid JSON format")
		return
	}

	// Search for contact by email in HubSpot
	contacts, err := h.hubspot.SearchContactByEmail(req.Email)
	if err != nil || len(contacts) == 0 {
		log.Printf("Contact not found for email %s: %v", req.Email, err)
		h.writeErrorResponse(w, http.StatusNotFound, "contact_not_found", "No contact found with this email")
		return
	}

	// Get first matching contact
	contactID := contacts[0].ID

	// Generate encrypted token
	token, err := h.crypto.GenerateToken(contactID)
	if err != nil {
		log.Printf("Failed to generate token: %v", err)
		h.writeErrorResponse(w, http.StatusInternalServerError, "internal_error", "Failed to generate token")
		return
	}

	// Build the verification URL - always use production URL if set
	baseURL := os.Getenv("PRODUCTION_URL")
	if baseURL == "" {
		// Fallback to localhost only if no production URL is set
		baseURL = "http://localhost:" + os.Getenv("PORT")
	}
	verificationURL := baseURL + "/?token=" + token

	// Don't automatically save to HubSpot - let the user click the button
	// This gives them control over when to update HubSpot

	// Return token and verification URL
	response := struct {
		Token string `json:"token"`
		URL   string `json:"url"`
		ContactID string `json:"contactId"`
		LinkSavedToHubSpot bool `json:"linkSavedToHubSpot"`
	}{
		Token: token,
		URL:   verificationURL,
		ContactID: contactID,
		LinkSavedToHubSpot: false, // Always false since we're not auto-saving
	}

	h.writeJSONResponse(w, http.StatusOK, response)
}

// VerifyHandler handles POST /api/verify requests
func (h *Handlers) VerifyHandler(w http.ResponseWriter, r *http.Request) {
	// Only allow POST requests
	if r.Method != http.MethodPost {
		h.writeErrorResponse(w, http.StatusMethodNotAllowed, "method_not_allowed", "Only POST method is allowed")
		return
	}

	// Parse JSON request
	var req VerifyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		log.Printf("Failed to decode verify request: %v", err)
		h.writeErrorResponse(w, http.StatusBadRequest, "invalid_request", "Invalid JSON format")
		return
	}

	// Validate required fields
	if req.Token == "" || req.ZipCode == "" || req.DOB == "" {
		h.writeErrorResponse(w, http.StatusBadRequest, "missing_fields", "Token, zipCode, and dob are required")
		return
	}

	// Decrypt token to get contactId
	contactId, err := h.crypto.DecryptToken(req.Token)
	if err != nil {
		log.Printf("Failed to decrypt token: %v", err)
		h.writeErrorResponse(w, http.StatusUnauthorized, "invalid_token", "Invalid or expired token")
		return
	}

	// Fetch contact from HubSpot
	contact, err := h.hubspot.GetContact(contactId)
	if err != nil {
		log.Printf("Failed to fetch contact %s from HubSpot: %v", contactId, err)
		h.writeErrorResponse(w, http.StatusNotFound, "contact_not_found", "Contact not found")
		return
	}

	// Log the raw properties for debugging
	log.Printf("Contact %s properties: %+v", contactId, contact.Properties)

	// Extract ZIP code and DOB from contact properties
	contactZip := ""
	contactDOB := ""

	if zipProp, exists := contact.Properties["zip"]; exists {
		if zipStr, ok := zipProp.(string); ok {
			contactZip = zipStr
		}
	}

	if dobProp, exists := contact.Properties["date_of_birth"]; exists {
		if dobStr, ok := dobProp.(string); ok {
			contactDOB = dobStr
		}
	}

	// Normalize date formats for comparison
	// Input format: YYYY-MM-DD (from HTML date input)
	// HubSpot format: MM/DD/YYYY or YYYY-MM-DD
	normalizedInputDOB := req.DOB
	normalizedContactDOB := contactDOB
	
	// Convert YYYY-MM-DD to MM/DD/YYYY for comparison if needed
	if len(req.DOB) == 10 && req.DOB[4] == '-' {
		// Input is YYYY-MM-DD
		parts := strings.Split(req.DOB, "-")
		if len(parts) == 3 {
			normalizedInputDOB = parts[1] + "/" + parts[2] + "/" + parts[0]
		}
	}
	
	// Also handle if HubSpot has YYYY-MM-DD format
	if len(contactDOB) == 10 && contactDOB[4] == '-' {
		parts := strings.Split(contactDOB, "-")
		if len(parts) == 3 {
			normalizedContactDOB = parts[1] + "/" + parts[2] + "/" + parts[0]
		}
	}

	// Verify ZIP code and DOB using timing-safe comparison (case-insensitive)
	zipMatch := h.crypto.SecureCompare(strings.ToLower(req.ZipCode), strings.ToLower(contactZip))
	dobMatch := h.crypto.SecureCompare(strings.ToLower(normalizedInputDOB), strings.ToLower(normalizedContactDOB))

	log.Printf("Verification for contact %s: Input(ZIP:%s, DOB:%s) vs HubSpot(ZIP:%s, DOB:%s) = zip:%v, dob:%v", 
		contactId, req.ZipCode, normalizedInputDOB, contactZip, normalizedContactDOB, zipMatch, dobMatch)

	if !zipMatch || !dobMatch {
		h.writeErrorResponse(w, http.StatusUnauthorized, "verification_failed", "ZIP code or date of birth verification failed")
		return
	}

	// Generate session key
	sessionKey, err := crypto.GenerateSessionKey()
	if err != nil {
		log.Printf("Failed to generate session key: %v", err)
		h.writeErrorResponse(w, http.StatusInternalServerError, "internal_error", "Failed to generate session")
		return
	}

	// Calculate expiry time (15 minutes from now)
	expiresAt := time.Now().Add(15 * time.Minute).Unix()

	// Store session key in database
	if err := h.db.StoreSessionKey(sessionKey, contactId, expiresAt); err != nil {
		log.Printf("Failed to store session key: %v", err)
		h.writeErrorResponse(w, http.StatusInternalServerError, "internal_error", "Failed to create session")
		return
	}

	// Return success response
	response := VerifyResponse{
		SessionKey: sessionKey,
		ExpiresAt:  expiresAt,
	}
	h.writeJSONResponse(w, http.StatusOK, response)
}

// StatusHandler handles GET /api/status requests
func (h *Handlers) StatusHandler(w http.ResponseWriter, r *http.Request) {
	// Only allow GET requests
	if r.Method != http.MethodGet {
		h.writeErrorResponse(w, http.StatusMethodNotAllowed, "method_not_allowed", "Only GET method is allowed")
		return
	}

	// Get session key from Authorization header
	authHeader := r.Header.Get("Authorization")
	if authHeader == "" {
		h.writeErrorResponse(w, http.StatusUnauthorized, "missing_auth", "Authorization header required")
		return
	}

	// Extract session key (expecting "Bearer <sessionKey>")
	parts := strings.SplitN(authHeader, " ", 2)
	if len(parts) != 2 || strings.ToLower(parts[0]) != "bearer" {
		h.writeErrorResponse(w, http.StatusUnauthorized, "invalid_auth", "Invalid authorization header format")
		return
	}
	sessionKey := parts[1]

	// Validate session key and get contact ID
	session, err := h.db.GetSessionKey(sessionKey)
	if err != nil {
		log.Printf("Failed to get session key: %v", err)
		h.writeErrorResponse(w, http.StatusInternalServerError, "internal_error", "Failed to validate session")
		return
	}

	if session == nil {
		h.writeErrorResponse(w, http.StatusUnauthorized, "invalid_session", "Invalid or expired session")
		return
	}

	// Fetch current status from HubSpot
	contact, err := h.hubspot.GetContact(session.ContactID)
	if err != nil {
		log.Printf("Failed to get contact %s from HubSpot: %v", session.ContactID, err)
		h.writeErrorResponse(w, http.StatusInternalServerError, "internal_error", "Failed to retrieve contact status")
		return
	}

	// Extract supplemental plan status and type
	supplementalStatus := ""
	if statusProp, exists := contact.Properties["supplemental_plan_status"]; exists {
		if statusStr, ok := statusProp.(string); ok {
			supplementalStatus = statusStr
		}
	}
	
	supplementalPlanType := ""
	if planProp, exists := contact.Properties["supplemental_plan_type"]; exists {
		if planStr, ok := planProp.(string); ok {
			supplementalPlanType = planStr
		}
	}

	// Create a status history entry with current status
	// Note: We're storing plan type in the Status field as "status|planType" for now
	statusDisplay := supplementalStatus
	if supplementalPlanType != "" {
		statusDisplay = supplementalStatus + "|" + supplementalPlanType
	}
	
	statusHistory := []database.StatusHistory{
		{
			ID:        1,
			ContactID: session.ContactID,
			Status:    statusDisplay,
			Timestamp: time.Now().Unix(),
		},
	}

	// Also fetch from database if available
	dbHistory, err := h.db.GetStatusHistory(session.ContactID)
	if err == nil && len(dbHistory) > 0 {
		// Combine current status with historical data
		statusHistory = append(statusHistory, dbHistory...)
	}

	// Return status response
	response := StatusResponse{
		ContactID:     session.ContactID,
		StatusHistory: statusHistory,
	}
	h.writeJSONResponse(w, http.StatusOK, response)
}

// WebhookHandler handles POST /webhook/hubspot requests
func (h *Handlers) WebhookHandler(w http.ResponseWriter, r *http.Request) {
	// Only allow POST requests
	if r.Method != http.MethodPost {
		h.writeErrorResponse(w, http.StatusMethodNotAllowed, "method_not_allowed", "Only POST method is allowed")
		return
	}

	// Read request body
	body, err := io.ReadAll(r.Body)
	if err != nil {
		log.Printf("Failed to read webhook request body: %v", err)
		h.writeErrorResponse(w, http.StatusBadRequest, "invalid_request", "Failed to read request body")
		return
	}

	// Get HubSpot signature from headers
	signature := r.Header.Get("X-HubSpot-Signature-v2")
	if signature == "" {
		log.Printf("Missing HubSpot signature header")
		h.writeErrorResponse(w, http.StatusUnauthorized, "missing_signature", "Missing HubSpot signature")
		return
	}

	// Validate HubSpot signature
	if !h.crypto.ValidateHubSpotSignature(body, signature) {
		log.Printf("Invalid HubSpot signature")
		h.writeErrorResponse(w, http.StatusUnauthorized, "invalid_signature", "Invalid HubSpot signature")
		return
	}

	// Parse webhook payload
	var payload HubSpotWebhookPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		log.Printf("Failed to parse webhook payload: %v", err)
		h.writeErrorResponse(w, http.StatusBadRequest, "invalid_payload", "Invalid webhook payload")
		return
	}

	// Log status change to database
	if payload.ObjectType == "contact" && payload.EventType == "contact.propertyChange" {
		// Get current contact status from HubSpot
		status, err := h.hubspot.GetContactStatus(payload.ObjectID)
		if err != nil {
			log.Printf("Failed to get contact status for %s: %v", payload.ObjectID, err)
			// Don't return error to HubSpot, just log it
		} else {
			// Log status to database
			if err := h.db.LogStatusHistory(payload.ObjectID, status); err != nil {
				log.Printf("Failed to log status history for contact %s: %v", payload.ObjectID, err)
			} else {
				log.Printf("Logged status change for contact %s: %s", payload.ObjectID, status)
			}
		}
	}

	// Return 200 OK to acknowledge receipt
	w.WriteHeader(http.StatusOK)
}

// Middleware implementations

// RequestLogger logs all HTTP requests with duration
func RequestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		
		// Create a custom ResponseWriter to capture status code
		rw := &responseWriter{
			ResponseWriter: w,
			statusCode:     http.StatusOK,
		}
		
		next.ServeHTTP(rw, r)
		
		duration := time.Since(start)
		log.Printf("%s %s %d %v %s", r.Method, r.URL.Path, rw.statusCode, duration, r.RemoteAddr)
	})
}

// responseWriter wraps http.ResponseWriter to capture status code
type responseWriter struct {
	http.ResponseWriter
	statusCode int
}

func (rw *responseWriter) WriteHeader(code int) {
	rw.statusCode = code
	rw.ResponseWriter.WriteHeader(code)
}

// RecoveryMiddleware recovers from panics and returns a 500 error
func RecoveryMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if err := recover(); err != nil {
				log.Printf("Panic recovered: %v", err)
				http.Error(w, "Internal Server Error", http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// CORSMiddleware handles CORS headers for local development
func CORSMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Set CORS headers
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		w.Header().Set("Access-Control-Max-Age", "86400")

		// Handle preflight requests
		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}

		next.ServeHTTP(w, r)
	})
}

// Static File Handlers

// NewStaticFileHandler creates a handler for serving static files from embedded filesystem.
// The provided filesystem should already have the "static" prefix stripped.
func NewStaticFileHandler(staticFiles fs.FS) http.Handler {
	return &staticHandler{
		fileSystem: http.FS(staticFiles),
		handler:    http.FileServer(http.FS(staticFiles)),
	}
}

// staticHandler wraps the file server to provide index.html fallback for SPA routing
type staticHandler struct {
	fileSystem http.FileSystem
	handler    http.Handler
}

func (h *staticHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Clean the path
	cleanPath := path.Clean(r.URL.Path)
	
	// If path is root, serve index.html
	if cleanPath == "/" || cleanPath == "/index.html" {
		h.serveIndexHTML(w, r)
		return
	}

	// Check if the file exists
	if _, err := h.fileSystem.Open(cleanPath); err != nil {
		// File doesn't exist, check if it's an API route
		if strings.HasPrefix(cleanPath, "/api/") || strings.HasPrefix(cleanPath, "/webhook/") || cleanPath == "/health" {
			// Let the API handler deal with it (will result in 404 if not found)
			http.NotFound(w, r)
			return
		}
		
		// For all other routes (likely SPA routes), serve index.html
		h.serveIndexHTML(w, r)
		return
	}

	// File exists, serve it normally
	h.handler.ServeHTTP(w, r)
}

// serveIndexHTML serves the index.html file with proper cache headers
func (h *staticHandler) serveIndexHTML(w http.ResponseWriter, r *http.Request) {
	// Set cache headers for HTML (short cache)
	w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Expires", "0")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	
	// Serve index.html
	r.URL.Path = "/index.html"
	h.handler.ServeHTTP(w, r)
}