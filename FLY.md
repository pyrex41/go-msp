# Fly.io Deployment Guide for MDS Portal

## Quick Start

### 1. Setup Fly.io
```bash
./fly-setup.sh
```

### 2. Configure Environment
```bash
cp .env.fly.example .env
# Edit .env with your actual API keys and configuration
source .env
```

### 3. Deploy
```bash
./fly-deploy.sh
```

## Manual Setup

### Prerequisites
- [Fly.io account](https://fly.io/app/sign-up)
- [flyctl CLI](https://fly.io/docs/getting-started/installing-flyctl/)
- Docker (for local testing)

### Install flyctl

#### macOS (with Homebrew)
```bash
brew install flyctl
```

#### Linux/macOS (curl)
```bash
curl -L https://fly.io/install.sh | sh
```

#### Windows (PowerShell)
```powershell
powershell -Command "iwr https://fly.io/install.ps1 -useb | iex"
```

### Authentication
```bash
flyctl auth login
```

## Configuration

### Environment Variables

| Variable | Required | Description |
|----------|----------|-------------|
| `HUBSPOT_API_KEY` | Yes | Your HubSpot private app API key |
| `HUBSPOT_WEBHOOK_SECRET` | Yes | Secret for webhook signature validation |
| `ENCRYPTION_KEY` | Yes | 64-character hex string for token encryption |
| `FLY_REGION` | No | Deployment region (default: ord) |
| `VOLUME_SIZE` | No | Persistent volume size in GB (default: 1) |

### Generate Encryption Key
```bash
openssl rand -hex 32
```

### Available Regions
- `ord` - Chicago, IL (US Central) - **Default**
- `iad` - Ashburn, VA (US East)
- `lax` - Los Angeles, CA (US West)  
- `fra` - Frankfurt, Germany (Europe)
- `nrt` - Tokyo, Japan (Asia)
- `syd` - Sydney, Australia (Oceania)

## Deployment

### Automated Deployment
```bash
# Set environment variables
export HUBSPOT_API_KEY="your_key"
export HUBSPOT_WEBHOOK_SECRET="your_secret"
export ENCRYPTION_KEY="your_64_char_hex_key"

# Deploy
./fly-deploy.sh
```

### Manual Deployment

#### 1. Create App (if needed)
```bash
flyctl apps create mds-portal --org personal
```

#### 2. Create Volume
```bash
flyctl volumes create mds_data --app mds-portal --region ord --size 1
```

#### 3. Set Secrets
```bash
flyctl secrets set \
  --app mds-portal \
  HUBSPOT_API_KEY="your_key" \
  HUBSPOT_WEBHOOK_SECRET="your_secret" \
  ENCRYPTION_KEY="your_key"
```

#### 4. Deploy
```bash
flyctl deploy --app mds-portal
```

## fly.toml Configuration

The `fly.toml` file contains all deployment configuration:

```toml
app = "mds-portal"
primary_region = "ord"
kill_signal = "SIGTERM"
kill_timeout = "15s"

[build]
  dockerfile = "Dockerfile"

[env]
  PORT = "8080"
  DATABASE_PATH = "/app/data/mds-portal.db"

[http_service]
  internal_port = 8080
  force_https = true
  auto_stop_machines = true
  auto_start_machines = true
  min_machines_running = 1

[mounts]
  source = "mds_data"
  destination = "/app/data"

[vm]
  memory = "256mb"
  cpu_kind = "shared"
  cpus = 1
```

## Monitoring & Management

### View Logs
```bash
flyctl logs --app mds-portal
flyctl logs --app mds-portal -f  # Follow logs
```

### Check Status
```bash
flyctl status --app mds-portal
flyctl info --app mds-portal
```

### Scale Application
```bash
# Scale to 2 instances
flyctl scale count 2 --app mds-portal

# Scale memory
flyctl scale memory 512 --app mds-portal

# Scale to specific regions
flyctl scale count 1 --region ord --app mds-portal
```

### SSH into Container
```bash
flyctl ssh console --app mds-portal
```

### Health Checks
The application includes health checks at:
- HTTP: `GET /health`
- Command: `/app/mds-portal -healthcheck`

## Data Persistence

### Volume Management
```bash
# List volumes
flyctl volumes list --app mds-portal

# Create additional volume
flyctl volumes create mds_data_backup --app mds-portal --region ord --size 2

# Delete volume (⚠️ Data will be lost!)
flyctl volumes delete vol_123456 --app mds-portal
```

### Database Location
- **Container**: `/app/data/mds-portal.db`
- **Volume**: Mounted at `/app/data`
- **Persistence**: Data survives deployments and restarts

## Security

### Secrets Management
```bash
# List secrets
flyctl secrets list --app mds-portal

# Set secret
flyctl secrets set SECRET_NAME=value --app mds-portal

# Remove secret
flyctl secrets unset SECRET_NAME --app mds-portal
```

### HTTPS/TLS
- Automatic HTTPS certificates via Let's Encrypt
- HTTP redirected to HTTPS
- TLS 1.2+ enforced

### Network Security
- Private internal networking
- Public HTTPS endpoint only
- No SSH access by default

## Troubleshooting

### Common Issues

#### 1. App Won't Start
```bash
# Check logs
flyctl logs --app mds-portal

# Check configuration
flyctl config show --app mds-portal

# Verify secrets
flyctl secrets list --app mds-portal
```

#### 2. Health Check Failures
```bash
# Test health endpoint
curl https://mds-portal.fly.dev/health

# Manual health check
flyctl ssh console --app mds-portal
/app/mds-portal -healthcheck
```

#### 3. Volume Issues
```bash
# Check volume status
flyctl volumes list --app mds-portal

# Check volume usage
flyctl ssh console --app mds-portal
df -h /app/data
```

#### 4. Build Failures
```bash
# Clean build
flyctl deploy --app mds-portal --no-cache

# Local Docker test
docker build -t mds-portal .
docker run -p 8080:8080 mds-portal
```

### Performance Monitoring
```bash
# Resource usage
flyctl metrics --app mds-portal

# Machine status
flyctl machine list --app mds-portal
```

## Rollbacks

### Rollback to Previous Version
```bash
# List releases
flyctl releases --app mds-portal

# Rollback to previous
flyctl releases rollback --app mds-portal

# Rollback to specific version
flyctl releases rollback v2 --app mds-portal
```

## Custom Domains

### Add Custom Domain
```bash
flyctl certs create mydomain.com --app mds-portal
flyctl certs show mydomain.com --app mds-portal
```

### DNS Configuration
Point your domain's DNS to Fly.io:
```
CNAME www mds-portal.fly.dev
A     @   [Fly.io IP addresses]
```

## Cost Optimization

### Resource Limits
```toml
[vm]
  memory = "256mb"    # Minimum for Go app
  cpu_kind = "shared" # Most cost-effective
  cpus = 1           # Single CPU sufficient
```

### Auto-scaling
```toml
[http_service]
  auto_stop_machines = true   # Stop when idle
  auto_start_machines = true  # Start on demand
  min_machines_running = 1    # Keep one running
```

## CI/CD Integration

### GitHub Actions Example
```yaml
name: Deploy to Fly.io

on:
  push:
    branches: [main]

jobs:
  deploy:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v3
      
      - uses: superfly/flyctl-actions/setup-flyctl@master
        
      - name: Deploy to Fly.io
        run: flyctl deploy --remote-only
        env:
          FLY_API_TOKEN: ${{ secrets.FLY_API_TOKEN }}
```

## Support

- **Fly.io Documentation**: https://fly.io/docs/
- **Community Forum**: https://community.fly.io/
- **Status Page**: https://status.fly.io/

## Migration from Other Platforms

### From Heroku
1. Export environment variables
2. Update `fly.toml` with Heroku config
3. Migrate database if needed
4. Deploy with `flyctl deploy`

### From Docker Hub
1. Update `fly.toml` image reference
2. Configure volumes and secrets
3. Deploy with existing image