#!/bin/bash

# Test server startup and graceful shutdown
echo "Testing MDS Portal server..."

# Set required environment variables for testing
export HUBSPOT_API_KEY="test_key_12345"
export HUBSPOT_WEBHOOK_SECRET="test_webhook_secret"
export ENCRYPTION_KEY="0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
export DATABASE_PATH="./data/test.db"
export PORT="8081"
export DEV_MODE="true"
export SHUTDOWN_TIMEOUT="5s"

echo "Starting server with test configuration..."
echo "Environment variables set:"
echo "- PORT: $PORT"
echo "- DEV_MODE: $DEV_MODE" 
echo "- DATABASE_PATH: $DATABASE_PATH"
echo "- SHUTDOWN_TIMEOUT: $SHUTDOWN_TIMEOUT"

# Start server in background
./bin/server &
SERVER_PID=$!

echo "Server started with PID: $SERVER_PID"
echo "Waiting 3 seconds for server to initialize..."
sleep 3

# Test health endpoint
echo "Testing health endpoint..."
curl -s http://localhost:$PORT/health | jq . || echo "Health check failed or jq not available"

echo "Server is running. Testing graceful shutdown..."
echo "Sending SIGTERM to server..."
kill -TERM $SERVER_PID

# Wait for graceful shutdown
wait $SERVER_PID
EXIT_CODE=$?

echo "Server exited with code: $EXIT_CODE"

if [ $EXIT_CODE -eq 0 ]; then
    echo "✅ Graceful shutdown test passed!"
else
    echo "❌ Graceful shutdown test failed!"
fi