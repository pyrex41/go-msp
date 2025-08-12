#!/bin/bash

# Docker run script for MDS Portal
set -e

# Default values
PORT=${PORT:-8080}
CONTAINER_NAME="mds-portal-container"

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

echo -e "${GREEN}🐳 Starting MDS Portal container...${NC}"

# Check if required environment variables are set
if [[ -z "$HUBSPOT_API_KEY" ]]; then
    echo -e "${RED}❌ ERROR: HUBSPOT_API_KEY environment variable is required${NC}"
    exit 1
fi

if [[ -z "$HUBSPOT_WEBHOOK_SECRET" ]]; then
    echo -e "${RED}❌ ERROR: HUBSPOT_WEBHOOK_SECRET environment variable is required${NC}"
    exit 1
fi

if [[ -z "$ENCRYPTION_KEY" ]]; then
    echo -e "${RED}❌ ERROR: ENCRYPTION_KEY environment variable is required${NC}"
    echo -e "${YELLOW}💡 Generate a key with: openssl rand -hex 32${NC}"
    exit 1
fi

# Stop and remove existing container if it exists
if docker ps -a --format "{{.Names}}" | grep -q "^${CONTAINER_NAME}$"; then
    echo -e "${YELLOW}🛑 Stopping existing container...${NC}"
    docker stop ${CONTAINER_NAME} >/dev/null 2>&1 || true
    docker rm ${CONTAINER_NAME} >/dev/null 2>&1 || true
fi

# Create a named volume for data persistence
docker volume create mds-portal-data >/dev/null 2>&1 || true

# Run the container
echo -e "${GREEN}🚀 Starting container on port ${PORT}...${NC}"

docker run -d \
    --name ${CONTAINER_NAME} \
    -p ${PORT}:8080 \
    -v mds-portal-data:/app/data \
    -e PORT=8080 \
    -e DATABASE_PATH=/app/data/mds-portal.db \
    -e HUBSPOT_API_KEY="${HUBSPOT_API_KEY}" \
    -e HUBSPOT_WEBHOOK_SECRET="${HUBSPOT_WEBHOOK_SECRET}" \
    -e ENCRYPTION_KEY="${ENCRYPTION_KEY}" \
    -e DEV_MODE=${DEV_MODE:-false} \
    -e READ_TIMEOUT=${READ_TIMEOUT:-10s} \
    -e WRITE_TIMEOUT=${WRITE_TIMEOUT:-30s} \
    -e IDLE_TIMEOUT=${IDLE_TIMEOUT:-120s} \
    -e SHUTDOWN_TIMEOUT=${SHUTDOWN_TIMEOUT:-15s} \
    --restart unless-stopped \
    mds-portal:latest

echo -e "${GREEN}✅ Container started successfully!${NC}"

# Wait a moment for the container to start
sleep 3

# Check container status
if docker ps --format "{{.Names}}" | grep -q "^${CONTAINER_NAME}$"; then
    echo -e "${GREEN}📊 Container is running${NC}"
    
    # Test health endpoint
    echo -e "${GREEN}🏥 Testing health endpoint...${NC}"
    if curl -s -f "http://localhost:${PORT}/health" >/dev/null 2>&1; then
        echo -e "${GREEN}✅ Health check passed!${NC}"
    else
        echo -e "${YELLOW}⚠️  Health check failed (container may still be starting)${NC}"
    fi
    
    echo ""
    echo -e "${GREEN}🌐 Application is available at: http://localhost:${PORT}${NC}"
    echo -e "${GREEN}🏥 Health endpoint: http://localhost:${PORT}/health${NC}"
    echo ""
    echo "📋 Useful commands:"
    echo "  docker logs ${CONTAINER_NAME}           # View logs"
    echo "  docker logs -f ${CONTAINER_NAME}        # Follow logs"
    echo "  docker stop ${CONTAINER_NAME}           # Stop container"
    echo "  docker exec -it ${CONTAINER_NAME} sh    # Access container shell"
    
else
    echo -e "${RED}❌ Container failed to start${NC}"
    echo "📋 Check logs with: docker logs ${CONTAINER_NAME}"
    exit 1
fi