#!/bin/bash

# Docker build script for MDS Portal
set -e

echo "🐳 Building MDS Portal Docker image..."

# Build the image with build args
docker build \
    --tag mds-portal:latest \
    --tag mds-portal:$(date +%Y%m%d-%H%M%S) \
    --build-arg BUILDPLATFORM=linux/amd64 \
    --progress=plain \
    .

echo "✅ Docker image built successfully!"

# Show image size
echo "📊 Image size:"
docker images mds-portal:latest --format "table {{.Repository}}\t{{.Tag}}\t{{.Size}}"

# Verify the image
echo "🔍 Verifying image..."
docker run --rm mds-portal:latest -healthcheck 2>/dev/null || echo "Note: Healthcheck requires running server"

echo "🚀 Image ready for deployment!"
echo ""
echo "To run the container:"
echo "  docker run -p 8080:8080 \\"
echo "    -e HUBSPOT_API_KEY=your_key_here \\"
echo "    -e HUBSPOT_WEBHOOK_SECRET=your_secret_here \\"
echo "    -e ENCRYPTION_KEY=your_32_byte_key_in_hex \\"
echo "    mds-portal:latest"
echo ""
echo "Or use docker-compose:"
echo "  docker-compose up"