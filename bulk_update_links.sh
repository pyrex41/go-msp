#!/bin/bash

# Bulk update verification links in HubSpot
# Usage: 
#   ./bulk_update_links.sh                    # Process all contacts
#   ./bulk_update_links.sh --limit 10         # Process first 10 contacts
#   ./bulk_update_links.sh --dry-run          # Test without updating HubSpot
#   ./bulk_update_links.sh --base-url https://portal.example.com

# Load environment variables
source .env

# Build and run the bulk update tool
echo "Building bulk update tool..."
go build -o bin/bulk-update cmd/bulk-update/main.go

if [ $? -ne 0 ]; then
    echo "Failed to build bulk update tool"
    exit 1
fi

echo "Running bulk update..."
./bin/bulk-update "$@"