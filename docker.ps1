# WhatsApp Bot Docker Management Script for Windows
# Usage: .\docker.ps1 [command]

param(
    [Parameter(Position=0)]
    [string]$Command = ""
)

$ErrorActionPreference = "Stop"

$PROJECT_NAME = "wa-me-bot"
$CONTAINER_NAME = "wa-me-bot"
$IMAGE_NAME = "wa-me-bot"

# Print colored output
function Print-Info {
    param([string]$Message)
    Write-Host "[INFO] $Message" -ForegroundColor Blue
}

function Print-Success {
    param([string]$Message)
    Write-Host "[SUCCESS] $Message" -ForegroundColor Green
}

function Print-Warning {
    param([string]$Message)
    Write-Host "[WARNING] $Message" -ForegroundColor Yellow
}

function Print-Error {
    param([string]$Message)
    Write-Host "[ERROR] $Message" -ForegroundColor Red
}

# Check if .env file exists
function Check-EnvFile {
    if (-not (Test-Path ".env")) {
        Print-Error ".env file not found!"
        Print-Info "Creating .env from .env.example..."
        if (Test-Path ".env.example") {
            Copy-Item ".env.example" ".env"
            Print-Warning "Please edit .env file with your API keys before continuing"
            exit 1
        } else {
            Print-Error ".env.example not found!"
            exit 1
        }
    }
}

# Create necessary directories
function Create-Directories {
    Print-Info "Creating necessary directories..."
    New-Item -ItemType Directory -Force -Path "data\.wwebjs_auth" | Out-Null
    New-Item -ItemType Directory -Force -Path "data\.wwebjs_cache" | Out-Null
    New-Item -ItemType Directory -Force -Path "logs" | Out-Null
    New-Item -ItemType Directory -Force -Path "temp" | Out-Null
    Print-Success "Directories created"
}

# Build Docker image
function Build-Image {
    Print-Info "Building Docker image..."
    docker build -t $IMAGE_NAME .
    if ($LASTEXITCODE -eq 0) {
        Print-Success "Docker image built successfully"
    } else {
        Print-Error "Failed to build Docker image"
        exit 1
    }
}

# Start containers
function Start-Container {
    Check-EnvFile
    Create-Directories
    Print-Info "Starting containers..."
    docker-compose up -d
    if ($LASTEXITCODE -eq 0) {
        Print-Success "Containers started"
        Print-Info "View logs with: .\docker.ps1 logs"
    } else {
        Print-Error "Failed to start containers"
        exit 1
    }
}

# Stop containers
function Stop-Container {
    Print-Info "Stopping containers..."
    docker-compose down
    if ($LASTEXITCODE -eq 0) {
        Print-Success "Containers stopped"
    } else {
        Print-Error "Failed to stop containers"
        exit 1
    }
}

# Restart containers
function Restart-Container {
    Print-Info "Restarting containers..."
    docker-compose restart
    if ($LASTEXITCODE -eq 0) {
        Print-Success "Containers restarted"
    } else {
        Print-Error "Failed to restart containers"
        exit 1
    }
}

# View logs
function Show-Logs {
    Print-Info "Showing logs (Ctrl+C to exit)..."
    docker-compose logs -f whatsapp-bot
}

# Show status
function Show-Status {
    Print-Info "Container status:"
    docker-compose ps
    Write-Host ""
    Print-Info "Container health:"
    try {
        $health = docker inspect $CONTAINER_NAME --format='{{.State.Health.Status}}' 2>$null
        if ($health) {
            Write-Host $health
        } else {
            Write-Host "N/A"
        }
    } catch {
        Write-Host "N/A"
    }
}

# Rebuild and restart
function Rebuild-Container {
    Print-Info "Rebuilding and restarting..."
    docker-compose down
    docker-compose build --no-cache
    docker-compose up -d
    if ($LASTEXITCODE -eq 0) {
        Print-Success "Rebuild complete"
    } else {
        Print-Error "Rebuild failed"
        exit 1
    }
}

# Clean up
function Clean-All {
    Print-Warning "This will remove containers, images, and volumes"
    $response = Read-Host "Are you sure? (y/N)"
    if ($response -eq 'y' -or $response -eq 'Y') {
        Print-Info "Cleaning up..."
        docker-compose down -v
        docker rmi $IMAGE_NAME 2>$null
        Print-Success "Cleanup complete"
    } else {
        Print-Info "Cleanup cancelled"
    }
}

# Backup session data
function Backup-Session {
    $timestamp = Get-Date -Format "yyyyMMdd-HHmmss"
    $backupName = "wa-bot-backup-$timestamp.zip"
    Print-Info "Creating backup: $backupName"
    
    try {
        $compress = @{
            Path = "data\.wwebjs_auth", "data", ".env"
            CompressionLevel = "Optimal"
            DestinationPath = $backupName
        }
        Compress-Archive @compress -Force
        Print-Success "Backup created: $backupName"
    } catch {
        Print-Error "Backup failed: $_"
        exit 1
    }
}

# Reset session (force new QR scan)
function Reset-Session {
    Print-Warning "This will delete WhatsApp session and require QR scan"
    $response = Read-Host "Are you sure? (y/N)"
    if ($response -eq 'y' -or $response -eq 'Y') {
        Print-Info "Backing up current session..."
        Backup-Session
        Print-Info "Removing session data..."
        Remove-Item -Path "data\.wwebjs_auth\*" -Recurse -Force -ErrorAction SilentlyContinue
        Remove-Item -Path "data\.wwebjs_cache\*" -Recurse -Force -ErrorAction SilentlyContinue
        Print-Info "Restarting container..."
        docker-compose restart
        Print-Success "Session reset complete. Check logs for new QR code"
        Start-Sleep -Seconds 2
        Show-Logs
    } else {
        Print-Info "Reset cancelled"
    }
}

# Enter container shell
function Enter-Shell {
    Print-Info "Entering container shell..."
    docker-compose exec whatsapp-bot sh
}

# Test health endpoint
function Test-Health {
    Print-Info "Checking health endpoint..."
    try {
        $response = Invoke-RestMethod -Uri "http://localhost:4000/health" -Method Get
        $response | ConvertTo-Json -Depth 10
    } catch {
        Print-Error "Health check failed: $_"
    }
}

# Update containers
function Update-Container {
    Print-Info "Pulling latest changes..."
    git pull
    if ($LASTEXITCODE -eq 0) {
        Print-Info "Rebuilding containers..."
        docker-compose up -d --build
        if ($LASTEXITCODE -eq 0) {
            Print-Success "Update complete"
        } else {
            Print-Error "Rebuild failed"
            exit 1
        }
    } else {
        Print-Error "Git pull failed"
        exit 1
    }
}

# Show usage
function Show-Usage {
    Write-Host ""
    Write-Host "WhatsApp Bot Docker Management Script" -ForegroundColor Green
    Write-Host ""
    Write-Host "Usage:" -ForegroundColor Blue
    Write-Host "    .\docker.ps1 [command]"
    Write-Host ""
    Write-Host "Commands:" -ForegroundColor Blue
    Write-Host "    start          " -ForegroundColor Green -NoNewline
    Write-Host "Start the bot containers"
    Write-Host "    stop           " -ForegroundColor Green -NoNewline
    Write-Host "Stop the bot containers"
    Write-Host "    restart        " -ForegroundColor Green -NoNewline
    Write-Host "Restart the bot containers"
    Write-Host "    logs           " -ForegroundColor Green -NoNewline
    Write-Host "View container logs (live)"
    Write-Host "    status         " -ForegroundColor Green -NoNewline
    Write-Host "Show container status"
    Write-Host "    build          " -ForegroundColor Green -NoNewline
    Write-Host "Build Docker image"
    Write-Host "    rebuild        " -ForegroundColor Green -NoNewline
    Write-Host "Rebuild containers from scratch"
    Write-Host "    clean          " -ForegroundColor Green -NoNewline
    Write-Host "Remove containers, images, and volumes"
    Write-Host "    backup         " -ForegroundColor Green -NoNewline
    Write-Host "Backup session and data"
    Write-Host "    reset          " -ForegroundColor Green -NoNewline
    Write-Host "Reset WhatsApp session (new QR scan)"
    Write-Host "    shell          " -ForegroundColor Green -NoNewline
    Write-Host "Enter container shell"
    Write-Host "    health         " -ForegroundColor Green -NoNewline
    Write-Host "Test health endpoint"
    Write-Host "    update         " -ForegroundColor Green -NoNewline
    Write-Host "Pull latest code and rebuild"
    Write-Host "    help           " -ForegroundColor Green -NoNewline
    Write-Host "Show this help message"
    Write-Host ""
    Write-Host "Examples:" -ForegroundColor Blue
    Write-Host "    .\docker.ps1 start      # Start the bot"
    Write-Host "    .\docker.ps1 logs       # View logs for QR code"
    Write-Host "    .\docker.ps1 status     # Check if running"
    Write-Host "    .\docker.ps1 backup     # Backup before update"
    Write-Host ""
    Write-Host "For more info, see README-DOCKER.md" -ForegroundColor Yellow
    Write-Host ""
}

# Main script execution
switch ($Command.ToLower()) {
    "start" {
        Start-Container
    }
    "stop" {
        Stop-Container
    }
    "restart" {
        Restart-Container
    }
    "logs" {
        Show-Logs
    }
    "status" {
        Show-Status
    }
    "build" {
        Build-Image
    }
    "rebuild" {
        Rebuild-Container
    }
    "clean" {
        Clean-All
    }
    "backup" {
        Backup-Session
    }
    "reset" {
        Reset-Session
    }
    "shell" {
        Enter-Shell
    }
    "health" {
        Test-Health
    }
    "update" {
        Update-Container
    }
    "help" {
        Show-Usage
    }
    "" {
        Show-Usage
    }
    default {
        Print-Error "Unknown command: $Command"
        Write-Host ""
        Show-Usage
        exit 1
    }
}

exit 0