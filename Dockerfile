# Multi-stage Docker build for MDS Portal
# Build stage
FROM golang:1.24-alpine AS builder

# Install build dependencies for CGO (required for SQLite)
RUN apk add --no-cache gcc musl-dev sqlite-dev

# Set working directory
WORKDIR /app

# Copy go.mod and go.sum first to leverage Docker cache
COPY go.mod go.sum ./

# Download dependencies
RUN go mod download && go mod verify

# Copy the rest of the source code
COPY . .

# Build the application with static linking for CGO
# Using -a flag to rebuild all packages and static linking for minimal runtime
RUN CGO_ENABLED=1 GOOS=linux GOARCH=amd64 go build \
    -a -ldflags '-linkmode external -extldflags "-static" -s -w' \
    -o mds-portal .

# Verify the binary was built correctly
RUN file mds-portal && ldd mds-portal || true

# Final stage - use distroless for minimal attack surface
FROM gcr.io/distroless/static-debian12:nonroot

# Set working directory
WORKDIR /app

# Copy the statically linked binary from builder stage
COPY --from=builder /app/mds-portal /app/mds-portal

# Create data directory for SQLite database
RUN mkdir -p /app/data

# Set proper ownership for the data directory
USER nonroot:nonroot

# Expose the port the application listens on
EXPOSE 8080

# Health check to ensure the application is running
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
    CMD ["/app/mds-portal", "-healthcheck"] || exit 1

# Set environment variables for production
ENV PORT=8080
ENV DATABASE_PATH=/app/data/mds-portal.db

# Volume for persistent data (used by Fly.io and other orchestrators)
VOLUME ["/app/data"]

# Run the application
ENTRYPOINT ["/app/mds-portal"]