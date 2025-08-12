#!/bin/bash

# Check what's stored in HubSpot for a contact
source .env

EMAIL="reuben.brooks@medicaremax.ai"

echo "Checking HubSpot contact data for: $EMAIL"
echo ""

# Get contact by email
curl -s "https://api.hubapi.com/crm/v3/objects/contacts/$EMAIL?idProperty=email&properties=zip,date_of_birth,firstname,lastname,email" \
  -H "Authorization: Bearer $HUBSPOT_API_KEY" | jq '.'

echo ""
echo "Look for the 'zip' and 'date_of_birth' properties above."
echo "These are what you need to enter in the verification form."