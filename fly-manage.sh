#!/bin/bash

# Fly.io management script for MDS Portal
set -e

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

APP_NAME="mds-portal"

# Show usage
show_help() {
    echo -e "${BLUE}MDS Portal Fly.io Management${NC}"
    echo "Usage: $0 [COMMAND]"
    echo ""
    echo "Commands:"
    echo "  status      Show application status"
    echo "  logs        Show application logs"
    echo "  ssh         SSH into container"
    echo "  restart     Restart the application"
    echo "  scale       Scale application resources"
    echo "  volumes     Manage volumes"
    echo "  secrets     Manage secrets"
    echo "  rollback    Rollback to previous version"
    echo "  destroy     Destroy the application (⚠️ DESTRUCTIVE)"
    echo "  help        Show this help message"
    echo ""
    echo "Examples:"
    echo "  $0 logs -f              # Follow logs"
    echo "  $0 scale memory 512     # Scale to 512MB"
    echo "  $0 scale count 2        # Scale to 2 instances"
    echo "  $0 volumes list         # List volumes"
    echo "  $0 secrets list         # List secrets"
}

# Check if flyctl is available
check_flyctl() {
    if ! command -v flyctl &> /dev/null; then
        echo -e "${RED}❌ flyctl is not installed${NC}"
        echo -e "${YELLOW}Install with: brew install flyctl (macOS) or curl -L https://fly.io/install.sh | sh${NC}"
        exit 1
    fi
}

# Check if app exists
check_app() {
    if ! flyctl apps list | grep -q "^${APP_NAME}"; then
        echo -e "${RED}❌ App '${APP_NAME}' doesn't exist${NC}"
        echo -e "${YELLOW}Deploy first with: ./fly-deploy.sh${NC}"
        exit 1
    fi
}

# Main command processing
case "${1:-help}" in
    status)
        check_flyctl
        check_app
        echo -e "${BLUE}📊 Application Status${NC}"
        flyctl status --app "${APP_NAME}"
        echo ""
        echo -e "${BLUE}📈 Resource Usage${NC}"
        flyctl metrics --app "${APP_NAME}" || echo "Metrics not available"
        ;;
        
    logs)
        check_flyctl
        check_app
        shift
        echo -e "${BLUE}📝 Application Logs${NC}"
        flyctl logs --app "${APP_NAME}" "$@"
        ;;
        
    ssh)
        check_flyctl
        check_app
        echo -e "${BLUE}🖥️  SSH Console${NC}"
        flyctl ssh console --app "${APP_NAME}"
        ;;
        
    restart)
        check_flyctl
        check_app
        echo -e "${BLUE}🔄 Restarting application...${NC}"
        flyctl machine restart --app "${APP_NAME}"
        echo -e "${GREEN}✅ Application restarted${NC}"
        ;;
        
    scale)
        check_flyctl
        check_app
        shift
        case "${1}" in
            memory)
                if [[ -z "$2" ]]; then
                    echo -e "${RED}❌ Memory size required${NC}"
                    echo -e "${YELLOW}Usage: $0 scale memory <size> (e.g., 256, 512, 1024)${NC}"
                    exit 1
                fi
                echo -e "${BLUE}📏 Scaling memory to ${2}MB...${NC}"
                flyctl scale memory "$2" --app "${APP_NAME}"
                ;;
            count)
                if [[ -z "$2" ]]; then
                    echo -e "${RED}❌ Instance count required${NC}"
                    echo -e "${YELLOW}Usage: $0 scale count <number>${NC}"
                    exit 1
                fi
                echo -e "${BLUE}📏 Scaling to $2 instances...${NC}"
                flyctl scale count "$2" --app "${APP_NAME}"
                ;;
            *)
                echo -e "${RED}❌ Invalid scale option${NC}"
                echo -e "${YELLOW}Usage: $0 scale [memory|count] <value>${NC}"
                exit 1
                ;;
        esac
        echo -e "${GREEN}✅ Scaling completed${NC}"
        ;;
        
    volumes)
        check_flyctl
        check_app
        shift
        case "${1:-list}" in
            list)
                echo -e "${BLUE}💾 Volumes${NC}"
                flyctl volumes list --app "${APP_NAME}"
                ;;
            create)
                echo -e "${BLUE}💾 Creating new volume...${NC}"
                flyctl volumes create mds_data_backup --app "${APP_NAME}" --size "${2:-1}"
                ;;
            *)
                echo -e "${YELLOW}Volume commands: list, create${NC}"
                ;;
        esac
        ;;
        
    secrets)
        check_flyctl
        check_app
        shift
        case "${1:-list}" in
            list)
                echo -e "${BLUE}🔐 Secrets${NC}"
                flyctl secrets list --app "${APP_NAME}"
                ;;
            set)
                if [[ -z "$2" ]] || [[ -z "$3" ]]; then
                    echo -e "${RED}❌ Secret name and value required${NC}"
                    echo -e "${YELLOW}Usage: $0 secrets set <name> <value>${NC}"
                    exit 1
                fi
                echo -e "${BLUE}🔐 Setting secret ${2}...${NC}"
                flyctl secrets set "$2=$3" --app "${APP_NAME}"
                ;;
            unset)
                if [[ -z "$2" ]]; then
                    echo -e "${RED}❌ Secret name required${NC}"
                    echo -e "${YELLOW}Usage: $0 secrets unset <name>${NC}"
                    exit 1
                fi
                echo -e "${BLUE}🔐 Removing secret ${2}...${NC}"
                flyctl secrets unset "$2" --app "${APP_NAME}"
                ;;
            *)
                echo -e "${YELLOW}Secret commands: list, set <name> <value>, unset <name>${NC}"
                ;;
        esac
        ;;
        
    rollback)
        check_flyctl
        check_app
        shift
        echo -e "${BLUE}🔄 Available releases:${NC}"
        flyctl releases --app "${APP_NAME}"
        echo ""
        if [[ -z "$1" ]]; then
            echo -e "${YELLOW}Rolling back to previous version...${NC}"
            flyctl releases rollback --app "${APP_NAME}"
        else
            echo -e "${YELLOW}Rolling back to version $1...${NC}"
            flyctl releases rollback "$1" --app "${APP_NAME}"
        fi
        echo -e "${GREEN}✅ Rollback completed${NC}"
        ;;
        
    destroy)
        check_flyctl
        check_app
        echo -e "${RED}⚠️  WARNING: This will permanently destroy the application and all data!${NC}"
        echo -e "${YELLOW}App: ${APP_NAME}${NC}"
        echo ""
        read -p "Type 'DELETE' to confirm: " confirmation
        if [[ "$confirmation" == "DELETE" ]]; then
            echo -e "${RED}🗑️  Destroying application...${NC}"
            flyctl apps destroy "${APP_NAME}" --yes
            echo -e "${GREEN}✅ Application destroyed${NC}"
        else
            echo -e "${YELLOW}❌ Destruction cancelled${NC}"
        fi
        ;;
        
    help|--help|-h)
        show_help
        ;;
        
    *)
        echo -e "${RED}❌ Unknown command: $1${NC}"
        echo ""
        show_help
        exit 1
        ;;
esac