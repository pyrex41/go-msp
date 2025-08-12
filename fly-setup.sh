#!/bin/bash

# Fly.io setup script for MDS Portal
set -e

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

APP_NAME="mds-portal"

echo -e "${BLUE}🛠️  MDS Portal Fly.io Setup${NC}"
echo "============================"

# Check if flyctl is installed
if ! command -v flyctl &> /dev/null; then
    echo -e "${YELLOW}⚠️  flyctl is not installed. Installing...${NC}"
    
    if [[ "$OSTYPE" == "darwin"* ]]; then
        # macOS
        if command -v brew &> /dev/null; then
            brew install flyctl
        else
            echo -e "${RED}❌ Homebrew not found. Please install flyctl manually from: https://fly.io/docs/getting-started/installing-flyctl/${NC}"
            exit 1
        fi
    elif [[ "$OSTYPE" == "linux-gnu"* ]]; then
        # Linux
        curl -L https://fly.io/install.sh | sh
        export PATH="$HOME/.fly/bin:$PATH"
    else
        echo -e "${RED}❌ Unsupported OS. Please install flyctl manually from: https://fly.io/docs/getting-started/installing-flyctl/${NC}"
        exit 1
    fi
fi

echo -e "${GREEN}✅ flyctl is available${NC}"

# Check if logged in to Fly.io
if ! flyctl auth whoami &> /dev/null; then
    echo -e "${YELLOW}📝 Not logged in to Fly.io. Please authenticate...${NC}"
    flyctl auth login
fi

echo -e "${GREEN}✅ Authenticated with Fly.io${NC}"

# Generate fly.toml if it doesn't exist
if [[ ! -f "fly.toml" ]]; then
    echo -e "${YELLOW}📝 fly.toml not found. Creating from template...${NC}"
    flyctl launch --no-deploy --name "${APP_NAME}"
    echo -e "${GREEN}✅ fly.toml created${NC}"
else
    echo -e "${GREEN}✅ fly.toml already exists${NC}"
fi

# Create environment file template for Fly.io
if [[ ! -f ".env.fly.example" ]]; then
    echo -e "${BLUE}📝 Creating Fly.io environment template...${NC}"
    cat > .env.fly.example << 'EOF'
# Fly.io Environment Variables for MDS Portal
# Copy this file to .env and fill in your actual values

# Required: HubSpot Configuration
export HUBSPOT_API_KEY="your_hubspot_api_key_here"
export HUBSPOT_WEBHOOK_SECRET="your_hubspot_webhook_secret_here"

# Required: Encryption Key (32 bytes in hex format)
export ENCRYPTION_KEY="0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

# Optional: Fly.io Configuration
export FLY_REGION="ord"                    # Chicago region (default)
export VOLUME_SIZE="1"                     # Volume size in GB (default: 1)

# Generate a secure encryption key with:
# openssl rand -hex 32
EOF
    echo -e "${GREEN}✅ Created .env.fly.example${NC}"
fi

# Check for required environment variables
echo -e "${BLUE}🔍 Checking environment configuration...${NC}"

if [[ -f ".env" ]]; then
    echo -e "${GREEN}✅ .env file found${NC}"
    source .env
else
    echo -e "${YELLOW}⚠️  .env file not found${NC}"
    echo -e "${YELLOW}💡 Copy .env.fly.example to .env and fill in your values:${NC}"
    echo -e "${YELLOW}   cp .env.fly.example .env${NC}"
    echo -e "${YELLOW}   # Edit .env with your actual values${NC}"
fi

# Validate Docker setup
echo -e "${BLUE}🐳 Checking Docker configuration...${NC}"

if [[ -f "Dockerfile" ]]; then
    echo -e "${GREEN}✅ Dockerfile found${NC}"
else
    echo -e "${RED}❌ Dockerfile not found. This is required for Fly.io deployment.${NC}"
    exit 1
fi

# Check if app already exists
echo -e "${BLUE}🔍 Checking Fly.io app status...${NC}"
if flyctl apps list | grep -q "^${APP_NAME}"; then
    echo -e "${GREEN}✅ App '${APP_NAME}' already exists${NC}"
    flyctl info --app "${APP_NAME}"
else
    echo -e "${YELLOW}📝 App '${APP_NAME}' doesn't exist yet. It will be created during deployment.${NC}"
fi

echo ""
echo -e "${GREEN}🎉 Setup complete!${NC}"
echo ""
echo -e "${BLUE}Next steps:${NC}"
echo "1. Copy and configure environment variables:"
echo -e "${YELLOW}   cp .env.fly.example .env${NC}"
echo -e "${YELLOW}   # Edit .env with your actual API keys${NC}"
echo ""
echo "2. Source the environment file:"
echo -e "${YELLOW}   source .env${NC}"
echo ""
echo "3. Deploy to Fly.io:"
echo -e "${YELLOW}   ./fly-deploy.sh${NC}"
echo ""
echo -e "${BLUE}📚 Documentation:${NC}"
echo "   • Fly.io docs: https://fly.io/docs/"
echo "   • MDS Portal docs: ./FLY.md"