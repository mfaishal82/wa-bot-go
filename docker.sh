#!/bin/bash

# WhatsApp Bot Docker Management Script
# Usage: ./docker.sh [command]

set -e

PROJECT_NAME="wa-me-bot"
CONTAINER_NAME="wa-me-bot"
IMAGE_NAME="wa-me-bot"

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Print colored output
print_info() {
    echo -e "${BLUE}[INFO]${NC} $1"
}

print_success() {
    echo -e "${GREEN}[SUCCESS]${NC} $1"
}

print_warning() {
    echo -e "${YELLOW}[WARNING]${NC} $1"
}

print_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

# Check if .env file exists
check_env_file() {
    if [ ! -f .env ]; then
        print_error ".env file not found!"
        print_info "Creating .env from .env.example..."
        if [ -f .env.example ]; then
            cp .env.example .env
            print_warning "Please edit .env file with your API keys before continuing"
            exit 1
        else
            print_error ".env.example not found!"
            exit 1
        fi
    fi
}

# Create necessary directories
create_directories() {
    print_info "Creating necessary directories..."
    mkdir -p data/.wwebjs_auth
    mkdir -p data/.wwebjs_cache
    mkdir -p logs
    mkdir -p temp
    print_success "Directories created"
}

# Build Docker image
build() {
    print_info "Building Docker image..."
    docker build -t $IMAGE_NAME .
    print_success "Docker image built successfully"
}

# Start containers
start() {
    check_env_file
    create_directories
    print_info "Starting containers..."
    docker-compose up -d
    print_success "Containers started"
    print_info "View logs with: ./docker.sh logs"
}

# Stop containers
stop() {
    print_info "Stopping containers..."
    docker-compose down
    print_success "Containers stopped"
}

# Restart containers
restart() {
    print_info "Restarting containers..."
    docker-compose restart
    print_success "Containers restarted"
}

# View logs
logs() {
    print_info "Showing logs (Ctrl+C to exit)..."
    docker-compose logs -f whatsapp-bot
}

# Show status
status() {
    print_info "Container status:"
    docker-compose ps
    echo ""
    print_info "Container health:"
    docker inspect $CONTAINER_NAME --format='{{.State.Health.Status}}' 2>/dev/null || echo "N/A"
}

# Rebuild and restart
rebuild() {
    print_info "Rebuilding and restarting..."
    docker-compose down
    docker-compose build --no-cache
    docker-compose up -d
    print_success "Rebuild complete"
}

# Clean up
clean() {
    print_warning "This will remove containers, images, and volumes"
    read -p "Are you sure? (y/N) " -n 1 -r
    echo
    if [[ $REPLY =~ ^[Yy]$ ]]; then
        print_info "Cleaning up..."
        docker-compose down -v
        docker rmi $IMAGE_NAME 2>/dev/null || true
        print_success "Cleanup complete"
    else
        print_info "Cleanup cancelled"
    fi
}

# Backup session data
backup() {
    BACKUP_NAME="wa-bot-backup-$(date +%Y%m%d-%H%M%S).tar.gz"
    print_info "Creating backup: $BACKUP_NAME"
    tar -czf $BACKUP_NAME data/.wwebjs_auth data/ .env 2>/dev/null || true
    print_success "Backup created: $BACKUP_NAME"
}

# Reset session (force new QR scan)
reset_session() {
    print_warning "This will delete WhatsApp session and require QR scan"
    read -p "Are you sure? (y/N) " -n 1 -r
    echo
    if [[ $REPLY =~ ^[Yy]$ ]]; then
        print_info "Backing up current session..."
        backup
        print_info "Removing session data..."
        rm -rf data/.wwebjs_auth/*
        rm -rf data/.wwebjs_cache/*
        print_info "Restarting container..."
        docker-compose restart
        print_success "Session reset complete. Check logs for new QR code"
        logs
    else
        print_info "Reset cancelled"
    fi
}

# Enter container shell
shell() {
    print_info "Entering container shell..."
    docker-compose exec whatsapp-bot sh
}

# Test health endpoint
health() {
    print_info "Checking health endpoint..."
    curl -s http://localhost:4000/health | jq . || curl http://localhost:4000/health
}

# Update containers
update() {
    print_info "Pulling latest changes..."
    git pull
    print_info "Rebuilding containers..."
    docker-compose up -d --build
    print_success "Update complete"
}

# Show usage
usage() {
    cat << EOF
${GREEN}WhatsApp Bot Docker Management Script${NC}

${BLUE}Usage:${NC}
    ./docker.sh [command]

${BLUE}Commands:${NC}
    ${GREEN}start${NC}          Start the bot containers
    ${GREEN}stop${NC}           Stop the bot containers
    ${GREEN}restart${NC}        Restart the bot containers
    ${GREEN}logs${NC}           View container logs (live)
    ${GREEN}status${NC}         Show container status
    ${GREEN}build${NC}          Build Docker image
    ${GREEN}rebuild${NC}        Rebuild containers from scratch
    ${GREEN}clean${NC}          Remove containers, images, and volumes
    ${GREEN}backup${NC}         Backup session and data
    ${GREEN}reset${NC}          Reset WhatsApp session (new QR scan)
    ${GREEN}shell${NC}          Enter container shell
    ${GREEN}health${NC}         Test health endpoint
    ${GREEN}update${NC}         Pull latest code and rebuild
    ${GREEN}help${NC}           Show this help message

${BLUE}Examples:${NC}
    ./docker.sh start      # Start the bot
    ./docker.sh logs       # View logs for QR code
    ./docker.sh status     # Check if running
    ./docker.sh backup     # Backup before update

${YELLOW}For more info, see README-DOCKER.md${NC}
EOF
}

# Main script
case "$1" in
    start)
        start
        ;;
    stop)
        stop
        ;;
    restart)
        restart
        ;;
    logs)
        logs
        ;;
    status)
        status
        ;;
    build)
        build
        ;;
    rebuild)
        rebuild
        ;;
    clean)
        clean
        ;;
    backup)
        backup
        ;;
    reset)
        reset_session
        ;;
    shell)
        shell
        ;;
    health)
        health
        ;;
    update)
        update
        ;;
    help|--help|-h)
        usage
        ;;
    *)
        if [ -z "$1" ]; then
            usage
        else
            print_error "Unknown command: $1"
            echo ""
            usage
            exit 1
        fi
        ;;
esac

exit 0