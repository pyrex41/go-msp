#!/bin/bash

# Create a test contact in HubSpot for testing the portal
# This script uses the HubSpot API directly

# Load environment variables
source .env

# Test contact data
EMAIL="test.user@example.com"
FIRSTNAME="Test"
LASTNAME="User"
ZIP="12345"
DOB="1980-01-01"

echo "Creating test contact in HubSpot..."
echo "Email: $EMAIL"
echo "ZIP: $ZIP"
echo "DOB: $DOB"

# Create contact via HubSpot API
curl -X POST \
  https://api.hubapi.com/crm/v3/objects/contacts \
  -H "Authorization: Bearer $HUBSPOT_API_KEY" \
  -H "Content-Type: application/json" \
  -d "{
    \"properties\": {
      \"email\": \"$EMAIL\",
      \"firstname\": \"$FIRSTNAME\",
      \"lastname\": \"$LASTNAME\",
      \"zip\": \"$ZIP\",
      \"date_of_birth\": \"$DOB\"
    }
  }" | jq .

echo ""
echo "Test contact created (or updated if already exists)."
echo "You can now test the portal by:"
echo "1. Going to http://localhost:8081"
echo "2. Entering email: $EMAIL"
echo "3. Generating a token"
echo "4. Using ZIP: $ZIP and DOB: $DOB to verify"