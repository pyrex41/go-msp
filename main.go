package main

import (
	"context"
	"embed"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/joho/godotenv"
	"mds-portal/internal/crypto"
	"mds-portal/internal/database"
	"mds-portal/internal/handlers"
	"mds-portal/internal/hubspot"
	"mds-portal/internal/static"
)

//go:embed static
var staticFiles embed.FS

// Configuration holds application configuration
type Config struct {
	Port            string
	DatabasePath    string
	HubSpotAPIKey   string
	DevMode         bool
	ReadTimeout     time.Duration
	WriteTimeout    time.Duration
	IdleTimeout     time.Duration
	ShutdownTimeout time.Duration
}

// LoadConfig loads configuration from environment variables
func LoadConfig() *Config {
	config := &Config{
		// Default values
		Port:            "8080",
		DatabasePath:    "./data/mds-portal.db",
		ReadTimeout:     10 * time.Second,
		WriteTimeout:    30 * time.Second,
		IdleTimeout:     120 * time.Second,
		ShutdownTimeout: 15 * time.Second,
	}

	// Load from environment variables
	if port := os.Getenv("PORT"); port != "" {
		config.Port = port
	}

	if dbPath := os.Getenv("DATABASE_PATH"); dbPath != "" {
		config.DatabasePath = dbPath
	}

	config.HubSpotAPIKey = os.Getenv("HUBSPOT_API_KEY")
	config.DevMode = os.Getenv("DEV_MODE") == "true"

	// Parse timeout values if provided
	if readTimeout := os.Getenv("READ_TIMEOUT"); readTimeout != "" {
		if d, err := time.ParseDuration(readTimeout); err == nil {
			config.ReadTimeout = d
		}
	}

	if writeTimeout := os.Getenv("WRITE_TIMEOUT"); writeTimeout != "" {
		if d, err := time.ParseDuration(writeTimeout); err == nil {
			config.WriteTimeout = d
		}
	}

	if idleTimeout := os.Getenv("IDLE_TIMEOUT"); idleTimeout != "" {
		if d, err := time.ParseDuration(idleTimeout); err == nil {
			config.IdleTimeout = d
		}
	}

	if shutdownTimeout := os.Getenv("SHUTDOWN_TIMEOUT"); shutdownTimeout != "" {
		if d, err := time.ParseDuration(shutdownTimeout); err == nil {
			config.ShutdownTimeout = d
		}
	}

	return config
}

// App represents the main application
type App struct {
	config  *Config
	db      *database.DB
	crypto  *crypto.Crypto
	hubspot *hubspot.Client
	server  *http.Server
}

// NewApp creates a new application instance
func NewApp(config *Config) (*App, error) {
	app := &App{
		config: config,
	}

	// Initialize database
	log.Printf("Initializing database: %s", config.DatabasePath)
	db, err := database.NewDB(config.DatabasePath)
	if err != nil {
		return nil, err
	}
	app.db = db

	// Initialize crypto service
	log.Println("Initializing crypto service")
	cryptoService, err := crypto.NewCryptoFromEnv()
	if err != nil {
		return nil, err
	}
	app.crypto = cryptoService

	// Initialize HubSpot client
	if config.HubSpotAPIKey == "" {
		return nil, fmt.Errorf("HUBSPOT_API_KEY environment variable is required")
	}
	log.Println("Initializing HubSpot client")
	app.hubspot = hubspot.NewClient(config.HubSpotAPIKey)

	return app, nil
}

// Close cleans up application resources
func (app *App) Close() error {
	log.Println("Closing application resources...")
	
	if app.crypto != nil {
		app.crypto.Close()
	}
	
	if app.db != nil {
		if err := app.db.Close(); err != nil {
			log.Printf("Error closing database: %v", err)
			return err
		}
	}
	
	return nil
}

// setupRoutes configures HTTP routes and middleware
func (app *App) setupRoutes() http.Handler {
	// Initialize handlers with dependencies
	h := handlers.NewHandlers(app.db, app.crypto, app.hubspot)

	// Create HTTP server mux
	mux := http.NewServeMux()

	// API routes
	mux.HandleFunc("/api/verify", h.VerifyHandler)
	mux.HandleFunc("/api/status", h.StatusHandler)
	mux.HandleFunc("/webhook/hubspot", h.WebhookHandler)
	mux.HandleFunc("/health", handlers.HealthHandler)
	
	// Test endpoints (DEV MODE ONLY)
	if app.config.DevMode {
		mux.HandleFunc("/api/test/generate-token", h.TestGenerateTokenHandler)
		mux.HandleFunc("/api/test/save-link", h.SaveLinkHandler)
		mux.HandleFunc("/api/test/bulk-generate-links", h.BulkGenerateLinksHandler)
	}

	// Create static file handler with embedded files support
	var staticHandler http.Handler
	if app.config.DevMode {
		log.Println("Running in development mode, serving static files from disk")
		staticHandler = http.FileServer(http.Dir("./static"))
	} else {
		log.Println("Running in production mode, serving static files from embedded filesystem")
		staticFS, err := static.GetStaticFS(staticFiles)
		if err != nil {
			log.Fatalf("Failed to get embedded static filesystem: %v", err)
		}
		staticHandler = handlers.NewStaticFileHandler(staticFS)
	}

	// Serve static files and root routes through the static handler
	mux.Handle("/", staticHandler)

	// Apply middleware stack
	handler := handlers.RequestLogger(
		handlers.RecoveryMiddleware(
			handlers.CORSMiddleware(mux),
		),
	)

	return handler
}

// Start starts the HTTP server
func (app *App) Start() error {
	handler := app.setupRoutes()

	app.server = &http.Server{
		Addr:         ":" + app.config.Port,
		Handler:      handler,
		ReadTimeout:  app.config.ReadTimeout,
		WriteTimeout: app.config.WriteTimeout,
		IdleTimeout:  app.config.IdleTimeout,
	}

	log.Printf("Starting server on port %s", app.config.Port)
	log.Printf("Server configuration - Read: %v, Write: %v, Idle: %v", 
		app.config.ReadTimeout, app.config.WriteTimeout, app.config.IdleTimeout)

	return app.server.ListenAndServe()
}

// Shutdown gracefully shuts down the server
func (app *App) Shutdown(ctx context.Context) error {
	log.Println("Shutting down server...")
	return app.server.Shutdown(ctx)
}

func main() {
	// Load .env file if it exists
	if err := godotenv.Load(); err != nil {
		log.Printf("Warning: .env file not found or could not be loaded: %v", err)
	}

	// Define command-line flags
	var (
		healthcheck = flag.Bool("healthcheck", false, "Perform health check and exit")
		dbPath      = flag.String("db", "", "Path to SQLite database file (overrides DATABASE_PATH env var)")
		port        = flag.String("port", "", "Port to listen on (overrides PORT env var)")
		version     = flag.Bool("version", false, "Show version information")
	)
	
	flag.Parse()

	// Handle version flag
	if *version {
		fmt.Println("MDS Portal v1.0.0")
		fmt.Println("Built with Go", os.Getenv("GO_VERSION"))
		os.Exit(0)
	}

	// Handle healthcheck flag for Docker/Fly.io
	if *healthcheck {
		checkPort := "8080"
		if envPort := os.Getenv("PORT"); envPort != "" {
			checkPort = envPort
		}
		if *port != "" {
			checkPort = *port
		}
		
		resp, err := http.Get(fmt.Sprintf("http://localhost:%s/health", checkPort))
		if err != nil {
			log.Printf("Health check failed: %v", err)
			os.Exit(1)
		}
		defer resp.Body.Close()
		
		if resp.StatusCode != http.StatusOK {
			log.Printf("Health check failed: HTTP %d", resp.StatusCode)
			os.Exit(1)
		}
		
		log.Println("Health check passed")
		os.Exit(0)
	}

	// Load configuration from environment
	config := LoadConfig()
	
	// Override config with command-line flags if provided
	if *dbPath != "" {
		config.DatabasePath = *dbPath
	}
	if *port != "" {
		config.Port = *port
	}

	// Create application instance
	app, err := NewApp(config)
	if err != nil {
		log.Fatalf("Failed to create application: %v", err)
	}
	defer func() {
		if err := app.Close(); err != nil {
			log.Printf("Error during cleanup: %v", err)
		}
	}()

	// Create a channel to listen for interrupt signals
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	// Start server in a goroutine
	go func() {
		if err := app.Start(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Server error: %v", err)
		}
	}()

	log.Println("Server started successfully. Press Ctrl+C to stop.")

	// Wait for interrupt signal
	<-sigChan
	log.Println("Received interrupt signal, starting graceful shutdown...")

	// Create shutdown context with timeout
	ctx, cancel := context.WithTimeout(context.Background(), config.ShutdownTimeout)
	defer cancel()

	// Attempt graceful shutdown
	if err := app.Shutdown(ctx); err != nil {
		log.Printf("Server shutdown error: %v", err)
		return
	}

	log.Println("Server stopped gracefully")
}