# Docker Deployment Guide for MDS Portal

## Quick Start

### 1. Build the Docker Image

```bash
./docker-build.sh
```

### 2. Set Environment Variables

Copy the environment template:
```bash
cp .env.docker.example .env
```

Edit `.env` with your actual values:
- `HUBSPOT_API_KEY`: Your HubSpot API key
- `HUBSPOT_WEBHOOK_SECRET`: Your HubSpot webhook secret
- `ENCRYPTION_KEY`: 64-character hex string (generate with `openssl rand -hex 32`)

### 3. Run the Container

Using the provided script:
```bash
source .env && ./docker-run.sh
```

Or with docker-compose:
```bash
docker-compose up -d
```

## Manual Docker Commands

### Build Image
```bash
docker build -t mds-portal:latest .
```

### Run Container
```bash
docker run -d \
  --name mds-portal \
  -p 8080:8080 \
  -v mds-portal-data:/app/data \
  -e HUBSPOT_API_KEY="your_key" \
  -e HUBSPOT_WEBHOOK_SECRET="your_secret" \
  -e ENCRYPTION_KEY="your_32_byte_hex_key" \
  mds-portal:latest
```

## Configuration

### Environment Variables

| Variable | Required | Default | Description |
|----------|----------|---------|-------------|
| `HUBSPOT_API_KEY` | Yes | - | HubSpot API key |
| `HUBSPOT_WEBHOOK_SECRET` | Yes | - | HubSpot webhook secret |
| `ENCRYPTION_KEY` | Yes | - | 32-byte hex encryption key |
| `PORT` | No | 8080 | Server port |
| `DATABASE_PATH` | No | /app/data/mds-portal.db | SQLite database path |
| `DEV_MODE` | No | false | Development mode |
| `READ_TIMEOUT` | No | 10s | HTTP read timeout |
| `WRITE_TIMEOUT` | No | 30s | HTTP write timeout |
| `IDLE_TIMEOUT` | No | 120s | HTTP idle timeout |
| `SHUTDOWN_TIMEOUT` | No | 15s | Graceful shutdown timeout |

### Data Persistence

The container uses volumes to persist data:
- Database: `/app/data/mds-portal.db`
- Volume: `mds-portal-data` (or `mds_data` with docker-compose)

## Health Checks

The container includes built-in health checks:
- HTTP endpoint: `GET /health`
- Docker healthcheck: `docker exec mds-portal /app/mds-portal -healthcheck`

## Monitoring

### View Logs
```bash
docker logs -f mds-portal
```

### Container Stats
```bash
docker stats mds-portal
```

### Health Status
```bash
docker inspect --format='{{.State.Health.Status}}' mds-portal
```

## Image Details

- **Base Image**: `gcr.io/distroless/static-debian12:nonroot`
- **Target Size**: ~15-20MB (including embedded static files)
- **User**: `nonroot` (non-root user for security)
- **CGO**: Enabled (required for SQLite)
- **Static Binary**: Yes (no runtime dependencies)

## Security Features

1. **Distroless base image** - Minimal attack surface
2. **Non-root user** - Runs as unprivileged user
3. **Static binary** - No dynamic dependencies
4. **Health checks** - Automatic failure detection
5. **Secure defaults** - Production-ready configuration

## Troubleshooting

### Container Won't Start
1. Check logs: `docker logs mds-portal`
2. Verify environment variables are set
3. Ensure database directory is writable

### Health Check Fails
1. Verify port 8080 is accessible
2. Check if server is fully initialized
3. Review application logs for errors

### Permission Issues
- Container runs as `nonroot` user
- Ensure mounted volumes have correct permissions

### Build Issues
1. Ensure Go modules are clean: `go mod tidy`
2. Verify CGO dependencies: `apk add gcc musl-dev sqlite-dev`
3. Check Docker BuildKit is enabled

## Production Deployment

### Resource Limits
```bash
docker run \
  --memory=128m \
  --cpus=0.5 \
  --restart=unless-stopped \
  mds-portal:latest
```

### Docker Compose Production
```yaml
services:
  mds-portal:
    image: mds-portal:latest
    restart: unless-stopped
    deploy:
      resources:
        limits:
          memory: 128M
          cpus: '0.5'
    healthcheck:
      interval: 30s
      timeout: 3s
      retries: 3
```

## CI/CD Integration

### GitHub Actions Example
```yaml
- name: Build Docker Image
  run: |
    docker build -t mds-portal:${{ github.sha }} .
    docker tag mds-portal:${{ github.sha }} mds-portal:latest

- name: Test Container
  run: |
    docker run -d --name test-container -p 8080:8080 mds-portal:latest
    sleep 5
    curl -f http://localhost:8080/health
    docker stop test-container
```