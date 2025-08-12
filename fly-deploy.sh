#!/bin/bash

# Fly.io deployment script for MDS Portal
set -e

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Configuration
APP_NAME="mds-portal"
REGION="${FLY_REGION:-ord}"
VOLUME_SIZE="${VOLUME_SIZE:-1}"

echo -e "${BLUE}🚀 MDS Portal Fly.io Deployment${NC}"
echo "=================================="

# Check if flyctl is installed
if ! command -v flyctl &> /dev/null; then
    echo -e "${RED}❌ flyctl is not installed. Please install it from: https://fly.io/docs/getting-started/installing-flyctl/${NC}"
    exit 1
fi

# Check if logged in to Fly.io
if ! flyctl auth whoami &> /dev/null; then
    echo -e "${YELLOW}⚠️  Not logged in to Fly.io. Running 'flyctl auth login'...${NC}"
    flyctl auth login
fi

echo -e "${GREEN}✅ Fly.io authentication verified${NC}"

# Check if required environment variables are set
echo -e "${BLUE}🔧 Checking environment variables...${NC}"

MISSING_VARS=()

if [[ -z "$HUBSPOT_API_KEY" ]]; then
    MISSING_VARS+=("HUBSPOT_API_KEY")
fi

if [[ -z "$HUBSPOT_WEBHOOK_SECRET" ]]; then
    MISSING_VARS+=("HUBSPOT_WEBHOOK_SECRET")
fi

if [[ -z "$ENCRYPTION_KEY" ]]; then
    MISSING_VARS+=("ENCRYPTION_KEY")
fi

if [ ${#MISSING_VARS[@]} -gt 0 ]; then
    echo -e "${RED}❌ Missing required environment variables:${NC}"
    for var in "${MISSING_VARS[@]}"; do
        echo -e "${RED}   - $var${NC}"
    done
    echo ""
    echo -e "${YELLOW}💡 Set them with:${NC}"
    for var in "${MISSING_VARS[@]}"; do
        echo -e "${YELLOW}   export $var=your_value_here${NC}"
    done
    echo ""
    echo -e "${YELLOW}💡 Or create a .env file and run: source .env${NC}"
    exit 1
fi

echo -e "${GREEN}✅ All required environment variables are set${NC}"

# Check if app exists
echo -e "${BLUE}🔍 Checking if app '${APP_NAME}' exists...${NC}"
if flyctl apps list | grep -q "^${APP_NAME}"; then
    echo -e "${GREEN}✅ App '${APP_NAME}' exists${NC}"
else
    echo -e "${YELLOW}📝 App '${APP_NAME}' doesn't exist. Creating it...${NC}"
    flyctl apps create "${APP_NAME}" --org personal
    echo -e "${GREEN}✅ App '${APP_NAME}' created${NC}"
fi

# Check if volume exists
echo -e "${BLUE}💾 Checking persistent volume...${NC}"
if flyctl volumes list --app "${APP_NAME}" | grep -q "mds_data"; then
    echo -e "${GREEN}✅ Volume 'mds_data' exists${NC}"
else
    echo -e "${YELLOW}📝 Creating volume 'mds_data' (${VOLUME_SIZE}GB in ${REGION})...${NC}"
    flyctl volumes create mds_data --app "${APP_NAME}" --region "${REGION}" --size "${VOLUME_SIZE}"
    echo -e "${GREEN}✅ Volume 'mds_data' created${NC}"
fi

# Set secrets (environment variables)
echo -e "${BLUE}🔐 Setting application secrets...${NC}"
flyctl secrets set \
    --app "${APP_NAME}" \
    HUBSPOT_API_KEY="${HUBSPOT_API_KEY}" \
    HUBSPOT_WEBHOOK_SECRET="${HUBSPOT_WEBHOOK_SECRET}" \
    ENCRYPTION_KEY="${ENCRYPTION_KEY}" \
    DATABASE_PATH="/app/data/mds-portal.db"

echo -e "${GREEN}✅ Secrets configured${NC}"

# Deploy the application
echo -e "${BLUE}🚢 Deploying application...${NC}"
flyctl deploy --app "${APP_NAME}" --region "${REGION}"

if [ $? -eq 0 ]; then
    echo -e "${GREEN}✅ Deployment successful!${NC}"
    
    # Show app information
    echo ""
    echo -e "${BLUE}📊 Application Information:${NC}"
    flyctl info --app "${APP_NAME}"
    
    echo ""
    echo -e "${BLUE}🌐 Your application is available at:${NC}"
    APP_URL=$(flyctl info --app "${APP_NAME}" -j | grep -o '"Hostname":"[^"]*"' | cut -d'"' -f4)
    if [[ -n "$APP_URL" ]]; then
        echo -e "${GREEN}   https://${APP_URL}${NC}"
        echo -e "${GREEN}   Health: https://${APP_URL}/health${NC}"
    else
        echo -e "${GREEN}   https://${APP_NAME}.fly.dev${NC}"
    fi
    
    echo ""
    echo -e "${BLUE}📋 Useful commands:${NC}"
    echo -e "${YELLOW}   flyctl logs --app ${APP_NAME}           ${NC}# View logs"
    echo -e "${YELLOW}   flyctl ssh console --app ${APP_NAME}    ${NC}# SSH into container"
    echo -e "${YELLOW}   flyctl status --app ${APP_NAME}         ${NC}# Check status"
    echo -e "${YELLOW}   flyctl scale count 1 --app ${APP_NAME}  ${NC}# Scale instances"
    
else
    echo -e "${RED}❌ Deployment failed!${NC}"
    echo -e "${YELLOW}💡 Check logs with: flyctl logs --app ${APP_NAME}${NC}"
    exit 1
fi