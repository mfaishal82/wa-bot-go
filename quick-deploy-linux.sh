#!/bin/bash

#############################################################
# WhatsApp Bot - Quick Deploy Script for Linux Server
# Author: Muhammad Faisal
# GitHub: https://github.com/mfaishal82/wa-bot-go
#############################################################

set -e

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
PURPLE='\033[0;35m'
CYAN='\033[0;36m'
NC='\033[0m' # No Color

# Banner
print_banner() {
    echo -e "${CYAN}"
    echo "╔════════════════════════════════════════════════════════════╗"
    echo "║                                                            ║"
    echo "║          WhatsApp Bot - Quick Deploy Script               ║"
    echo "║                                                            ║"
    echo "║  This script will automatically:                          ║"
    echo "║  • Detect your Linux distribution                         ║"
    echo "║  • Install Docker & Docker Compose                        ║"
    echo "║  • Setup the bot                                          ║"
    echo "║  • Configure auto-start                                   ║"
    echo "║                                                            ║"
    echo "╚════════════════════════════════════════════════════════════╝"
    echo -e "${NC}"
}

# Print functions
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

print_step() {
    echo ""
    echo -e "${PURPLE}═══════════════════════════════════════════════════════════${NC}"
    echo -e "${PURPLE}  $1${NC}"
    echo -e "${PURPLE}═══════════════════════════════════════════════════════════${NC}"
    echo ""
}

# Detect OS
detect_os() {
    print_step "Step 1: Detecting Operating System"
    
    if [ -f /etc/os-release ]; then
        . /etc/os-release
        OS=$ID
        VER=$VERSION_ID
        print_info "Detected OS: $PRETTY_NAME"
    else
        print_error "Cannot detect OS. This script supports Ubuntu, Debian, CentOS, Rocky Linux, and RHEL."
        exit 1
    fi
    
    case $OS in
        ubuntu|debian)
            PKG_MANAGER="apt-get"
            PKG_UPDATE="$PKG_MANAGER update"
            PKG_INSTALL="$PKG_MANAGER install -y"
            print_success "Debian-based system detected"
            ;;
        centos|rocky|rhel|fedora)
            PKG_MANAGER="yum"
            PKG_UPDATE="$PKG_MANAGER check-update || true"
            PKG_INSTALL="$PKG_MANAGER install -y"
            print_success "RHEL-based system detected"
            ;;
        *)
            print_error "Unsupported OS: $OS"
            print_info "This script supports: Ubuntu, Debian, CentOS, Rocky Linux, RHEL"
            exit 1
            ;;
    esac
}

# Check if running as root
check_root() {
    if [ "$EUID" -eq 0 ]; then 
        print_warning "Running as root. It's recommended to run as regular user with sudo."
        SUDO=""
    else
        SUDO="sudo"
    fi
}

# Check system requirements
check_requirements() {
    print_step "Step 2: Checking System Requirements"
    
    # Check RAM
    TOTAL_RAM=$(free -m | awk '/^Mem:/{print $2}')
    if [ "$TOTAL_RAM" -lt 512 ]; then
        print_error "Insufficient RAM. Minimum 512MB required, recommended 2GB."
        print_info "Current RAM: ${TOTAL_RAM}MB"
        exit 1
    fi
    print_success "RAM Check: ${TOTAL_RAM}MB (OK)"
    
    # Check disk space
    DISK_SPACE=$(df -m / | awk 'NR==2 {print $4}')
    if [ "$DISK_SPACE" -lt 5000 ]; then
        print_warning "Low disk space. Minimum 5GB free space recommended."
        print_info "Available space: ${DISK_SPACE}MB"
    else
        print_success "Disk Space Check: ${DISK_SPACE}MB (OK)"
    fi
    
    # Check internet connection
    if ping -c 1 google.com &> /dev/null; then
        print_success "Internet Connection: OK"
    else
        print_error "No internet connection. Please check your network."
        exit 1
    fi
}

# Install Docker
install_docker() {
    print_step "Step 3: Installing Docker"
    
    # Check if Docker is already installed
    if command -v docker &> /dev/null; then
        DOCKER_VERSION=$(docker --version | awk '{print $3}' | sed 's/,//')
        print_success "Docker already installed: $DOCKER_VERSION"
        return 0
    fi
    
    print_info "Installing Docker..."
    
    case $OS in
        ubuntu|debian)
            # Remove old versions
            $SUDO $PKG_MANAGER remove -y docker docker-engine docker.io containerd runc 2>/dev/null || true
            
            # Update package index
            $SUDO $PKG_UPDATE
            
            # Install prerequisites
            $SUDO $PKG_INSTALL \
                ca-certificates \
                curl \
                gnupg \
                lsb-release
            
            # Add Docker GPG key
            $SUDO mkdir -p /etc/apt/keyrings
            curl -fsSL https://download.docker.com/linux/$OS/gpg | $SUDO gpg --dearmor -o /etc/apt/keyrings/docker.gpg
            
            # Set up repository
            echo \
              "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/docker.gpg] https://download.docker.com/linux/$OS \
              $(lsb_release -cs) stable" | $SUDO tee /etc/apt/sources.list.d/docker.list > /dev/null
            
            # Install Docker
            $SUDO $PKG_UPDATE
            $SUDO $PKG_INSTALL docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
            ;;
            
        centos|rocky|rhel|fedora)
            # Remove old versions
            $SUDO $PKG_MANAGER remove -y docker docker-client docker-client-latest docker-common docker-latest docker-latest-logrotate docker-logrotate docker-engine 2>/dev/null || true
            
            # Install yum-utils
            $SUDO $PKG_INSTALL yum-utils
            
            # Add Docker repository
            $SUDO yum-config-manager --add-repo https://download.docker.com/linux/centos/docker-ce.repo
            
            # Install Docker
            $SUDO $PKG_INSTALL docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
            
            # Start Docker
            $SUDO systemctl start docker
            $SUDO systemctl enable docker
            ;;
    esac
    
    # Verify installation
    if docker --version &> /dev/null; then
        print_success "Docker installed successfully: $(docker --version)"
    else
        print_error "Docker installation failed"
        exit 1
    fi
    
    # Add user to docker group
    if [ "$SUDO" != "" ]; then
        print_info "Adding user to docker group..."
        $SUDO usermod -aG docker $USER
        print_warning "You may need to logout and login again for docker group changes to take effect"
    fi
}

# Setup project
setup_project() {
    print_step "Step 4: Setting Up Project"
    
    # Get current directory
    SCRIPT_DIR="$( cd "$( dirname "${BASH_SOURCE[0]}" )" && pwd )"
    
    # Check if we're in the project directory
    if [ ! -f "$SCRIPT_DIR/docker-compose.yml" ]; then
        print_error "docker-compose.yml not found!"
        print_info "Please run this script from the wa.me-bot project directory"
        exit 1
    fi
    
    print_success "Project directory: $SCRIPT_DIR"
    
    # Create necessary directories
    print_info "Creating directories..."
    mkdir -p data/.wwebjs_auth data/.wwebjs_cache logs temp
    print_success "Directories created"
    
    # Setup .env file
    if [ ! -f .env ]; then
        print_info "Setting up environment file..."
        if [ -f .env.example ]; then
            cp .env.example .env
            print_warning "Please edit .env file with your API keys!"
            print_info "Run: nano .env"
            echo ""
            read -p "Press Enter after you've configured .env file..."
        else
            print_error ".env.example not found!"
            exit 1
        fi
    else
        print_success ".env file already exists"
    fi
    
    # Make scripts executable
    print_info "Setting up helper scripts..."
    chmod +x docker.sh 2>/dev/null || true
    print_success "Scripts configured"
}

# Setup firewall
setup_firewall() {
    print_step "Step 5: Configuring Firewall (Optional)"
    
    echo "Do you want to open port 4000 in firewall? (y/n)"
    echo "This is needed if you want to access the API from outside the server"
    read -p "Open port 4000? [n]: " OPEN_PORT
    OPEN_PORT=${OPEN_PORT:-n}
    
    if [[ $OPEN_PORT =~ ^[Yy]$ ]]; then
        print_info "Opening port 4000..."
        
        # UFW (Ubuntu/Debian)
        if command -v ufw &> /dev/null; then
            $SUDO ufw allow 4000/tcp
            print_success "Port 4000 opened in UFW"
        # Firewalld (CentOS/Rocky/RHEL)
        elif command -v firewall-cmd &> /dev/null; then
            $SUDO firewall-cmd --permanent --add-port=4000/tcp
            $SUDO firewall-cmd --reload
            print_success "Port 4000 opened in firewalld"
        else
            print_warning "No firewall detected. Port configuration skipped."
        fi
    else
        print_info "Firewall configuration skipped"
    fi
}

# Setup auto-start
setup_autostart() {
    print_step "Step 6: Setting Up Auto-Start"
    
    echo "Do you want the bot to start automatically on system boot? (y/n)"
    read -p "Setup auto-start? [y]: " AUTO_START
    AUTO_START=${AUTO_START:-y}
    
    if [[ $AUTO_START =~ ^[Yy]$ ]]; then
        print_info "Setting up systemd service..."
        
        SERVICE_FILE="/etc/systemd/system/wa-bot.service"
        PROJECT_DIR="$( cd "$( dirname "${BASH_SOURCE[0]}" )" && pwd )"
        
        $SUDO tee $SERVICE_FILE > /dev/null <<EOF
[Unit]
Description=WhatsApp Bot Docker Container
Requires=docker.service
After=docker.service network-online.target
Wants=network-online.target

[Service]
Type=oneshot
RemainAfterExit=yes
User=$USER
Group=$USER
WorkingDirectory=$PROJECT_DIR
ExecStart=/usr/bin/docker compose up -d
ExecStop=/usr/bin/docker compose down
TimeoutStartSec=300
Restart=on-failure
RestartSec=10

[Install]
WantedBy=multi-user.target
EOF
        
        # Reload systemd and enable service
        $SUDO systemctl daemon-reload
        $SUDO systemctl enable wa-bot.service
        
        print_success "Auto-start configured successfully"
        print_info "Service name: wa-bot.service"
        print_info "Manage with: sudo systemctl {start|stop|restart|status} wa-bot"
    else
        print_info "Auto-start configuration skipped"
    fi
}

# Start bot
start_bot() {
    print_step "Step 7: Starting WhatsApp Bot"
    
    print_info "Building and starting containers..."
    
    # Use sudo docker if needed
    if ! docker ps &> /dev/null; then
        DOCKER_CMD="$SUDO docker"
        COMPOSE_CMD="$SUDO docker compose"
    else
        DOCKER_CMD="docker"
        COMPOSE_CMD="docker compose"
    fi
    
    # Start containers
    $COMPOSE_CMD up -d --build
    
    # Wait a bit
    print_info "Waiting for bot to initialize..."
    sleep 5
    
    # Check if container is running
    if $DOCKER_CMD ps | grep -q wa-me-bot; then
        print_success "Bot container is running!"
    else
        print_error "Bot container failed to start. Check logs with: docker logs wa-me-bot"
        exit 1
    fi
}

# Show QR code
show_qr() {
    print_step "Step 8: WhatsApp QR Code"
    
    echo -e "${GREEN}═══════════════════════════════════════════════════════════${NC}"
    echo -e "${GREEN}  QR CODE WILL APPEAR BELOW${NC}"
    echo -e "${GREEN}  Scan it with WhatsApp on your phone:${NC}"
    echo -e "${GREEN}  1. Open WhatsApp${NC}"
    echo -e "${GREEN}  2. Tap Settings > Linked Devices${NC}"
    echo -e "${GREEN}  3. Tap 'Link a Device'${NC}"
    echo -e "${GREEN}  4. Scan the QR code below${NC}"
    echo -e "${GREEN}═══════════════════════════════════════════════════════════${NC}"
    echo ""
    echo "Waiting for QR code to appear..."
    echo "Press Ctrl+C when you see 'WhatsApp Bot client is ready!' message"
    echo ""
    
    sleep 3
    
    # Use sudo docker if needed
    if ! docker ps &> /dev/null; then
        $SUDO docker logs -f wa-me-bot
    else
        docker logs -f wa-me-bot
    fi
}

# Show summary
show_summary() {
    print_step "Installation Complete!"
    
    echo -e "${GREEN}"
    echo "╔════════════════════════════════════════════════════════════╗"
    echo "║                                                            ║"
    echo "║  ✅ WhatsApp Bot Successfully Deployed!                   ║"
    echo "║                                                            ║"
    echo "╚════════════════════════════════════════════════════════════╝"
    echo -e "${NC}"
    
    echo -e "${CYAN}📊 Installation Summary:${NC}"
    echo ""
    echo "  • Docker Version: $(docker --version | awk '{print $3}' | sed 's/,//')"
    echo "  • Project Directory: $(pwd)"
    echo "  • Container Status: Running"
    echo "  • Health Check: http://localhost:4000/health"
    echo ""
    
    echo -e "${CYAN}🎮 Useful Commands:${NC}"
    echo ""
    echo "  ./docker.sh start      # Start bot"
    echo "  ./docker.sh stop       # Stop bot"
    echo "  ./docker.sh restart    # Restart bot"
    echo "  ./docker.sh logs       # View logs"
    echo "  ./docker.sh status     # Check status"
    echo "  ./docker.sh backup     # Backup session"
    echo "  ./docker.sh help       # Show all commands"
    echo ""
    
    if [ -f /etc/systemd/system/wa-bot.service ]; then
        echo -e "${CYAN}🔄 Auto-Start Service:${NC}"
        echo ""
        echo "  sudo systemctl start wa-bot     # Start service"
        echo "  sudo systemctl stop wa-bot      # Stop service"
        echo "  sudo systemctl restart wa-bot   # Restart service"
        echo "  sudo systemctl status wa-bot    # Check status"
        echo ""
    fi
    
    echo -e "${CYAN}📚 Documentation:${NC}"
    echo ""
    echo "  • Full Guide: README-DOCKER.md"
    echo "  • Quick Start: QUICKSTART-DOCKER.md"
    echo "  • Linux Deploy: DEPLOY-LINUX-SERVER.md"
    echo "  • Cheat Sheet: DOCKER-CHEATSHEET.md"
    echo ""
    
    echo -e "${CYAN}🧪 Test Your Bot:${NC}"
    echo ""
    echo "  Send this message to your bot:"
    echo "  /menu"
    echo ""
    
    echo -e "${CYAN}🔗 Helpful Links:${NC}"
    echo ""
    echo "  • GitHub: https://github.com/mfaishal82/wa-bot-go"
    echo "  • Portfolio: https://mfaishal.my.id/"
    echo ""
    
    echo -e "${GREEN}Thank you for using WhatsApp Bot! 🤖✨${NC}"
    echo ""
}

# Main installation flow
main() {
    print_banner
    
    # Check if help requested
    if [ "$1" == "--help" ] || [ "$1" == "-h" ]; then
        echo "Usage: $0 [OPTIONS]"
        echo ""
        echo "Quick deployment script for WhatsApp Bot on Linux servers"
        echo ""
        echo "Options:"
        echo "  --help, -h        Show this help message"
        echo "  --skip-docker     Skip Docker installation"
        echo "  --no-autostart    Skip auto-start configuration"
        echo "  --no-firewall     Skip firewall configuration"
        echo ""
        echo "Examples:"
        echo "  $0                    # Full installation"
        echo "  $0 --skip-docker      # Install bot only (Docker already installed)"
        echo "  $0 --no-autostart     # Don't setup auto-start"
        echo ""
        exit 0
    fi
    
    # Pre-flight checks
    check_root
    detect_os
    check_requirements
    
    # Installation steps
    if [ "$1" != "--skip-docker" ]; then
        install_docker
    else
        print_info "Skipping Docker installation"
    fi
    
    setup_project
    
    if [ "$1" != "--no-firewall" ]; then
        setup_firewall
    fi
    
    if [ "$1" != "--no-autostart" ]; then
        setup_autostart
    fi
    
    start_bot
    
    # Show completion message first
    show_summary
    
    # Then show logs with QR code
    echo -e "${YELLOW}Press Enter to view logs and QR code...${NC}"
    read
    show_qr
}

# Run main function
main "$@"