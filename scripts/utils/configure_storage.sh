#!/bin/bash
# SPDX-FileCopyrightText: 2025 The Fluxibri Authors
# SPDX-License-Identifier: AGPL-3.0-or-later

# configure_storage.sh - Configure Fluxibri data directories on external storage
# Usage: sudo ./scripts/configure_storage.sh --data-dir /mnt/fluxibri/fluxibri

set -euo pipefail

# Default values
DATA_DIR="/mnt/fluxibri/fluxibri"
DOCKER_DATA_DIR=""
MODEL_DIR=""
CONTEXT_DIR=""
MIGRATE_DOCKER=true
MIGRATE_MODELS=false
DRY_RUN=false

# Colors
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
RED='\033[0;31m'
NC='\033[0m'

# Parse arguments
while [[ $# -gt 0 ]]; do
    case $1 in
        --data-dir)
            DATA_DIR="$2"
            shift 2
            ;;
        --docker-dir)
            DOCKER_DATA_DIR="$2"
            shift 2
            ;;
        --model-dir)
            MODEL_DIR="$2"
            shift 2
            ;;
        --context-dir)
            CONTEXT_DIR="$2"
            shift 2
            ;;
        --skip-docker-migrate)
            MIGRATE_DOCKER=false
            shift
            ;;
        --migrate-models)
            MIGRATE_MODELS=true
            shift
            ;;
        --dry-run)
            DRY_RUN=true
            shift
            ;;
        -h|--help)
            cat << 'EOF'
Usage: sudo ./scripts/configure_storage.sh [OPTIONS]

Configure Fluxibri data directories on external storage.

Options:
  --data-dir PATH           Base data directory (default: /mnt/fluxibri/fluxibri)
  --docker-dir PATH         Override Docker data directory
  --model-dir PATH          Override model cache directory
  --context-dir PATH        Override context builder directory
  --skip-docker-migrate     Don't migrate Docker data
  --migrate-models          Migrate existing model files
  --dry-run                 Show what would be done
  -h, --help                Show this help

Examples:
  # Basic setup (recommended)
  sudo ./scripts/configure_storage.sh --data-dir /mnt/fluxibri/fluxibri

  # Custom paths
  sudo ./scripts/configure_storage.sh \
    --docker-dir /mnt/fluxibri/docker \
    --model-dir /mnt/fluxibri/models

Directory structure created:
  $DATA_DIR/
    ├── docker/          # Docker images, containers, volumes
    ├── models/          # AI model files (GGUF, safetensors)
    ├── context/         # Warp-Core context data
    ├── cache/           # Build cache, temporary files
    └── logs/            # Application logs

EOF
            exit 0
            ;;
        *)
            echo "Unknown option: $1"
            echo "Use --help for usage information"
            exit 1
            ;;
    esac
done

# Safety checks
if [[ $EUID -ne 0 ]]; then
    echo -e "${RED}⚠️  This script must be run as root (use sudo)${NC}"
    exit 1
fi

# Set derived paths if not overridden
DOCKER_DATA_DIR="${DOCKER_DATA_DIR:-$DATA_DIR/docker}"
MODEL_DIR="${MODEL_DIR:-$DATA_DIR/models}"
CONTEXT_DIR="${CONTEXT_DIR:-$DATA_DIR/context}"
CACHE_DIR="$DATA_DIR/cache"
LOG_DIR="$DATA_DIR/logs"

echo -e "${YELLOW}═══════════════════════════════════════════════════════════${NC}"
echo -e "${YELLOW}Fluxibri Storage Configuration${NC}"
echo -e "${YELLOW}═══════════════════════════════════════════════════════════${NC}"
echo ""
echo "Data directory:    $DATA_DIR"
echo "Docker data:       $DOCKER_DATA_DIR"
echo "Model cache:       $MODEL_DIR"
echo "Context data:      $CONTEXT_DIR"
echo "Build cache:       $CACHE_DIR"
echo "Logs:              $LOG_DIR"
echo ""

# Create directory structure
echo -e "${GREEN}[1/5] Creating directory structure...${NC}"
if [[ "$DRY_RUN" == "true" ]]; then
    echo "DRY RUN: Would create directories"
else
    mkdir -p "$DOCKER_DATA_DIR"
    mkdir -p "$MODEL_DIR"
    mkdir -p "$CONTEXT_DIR"
    mkdir -p "$CACHE_DIR"
    mkdir -p "$LOG_DIR"
    
    # Set ownership to codeai user (preserve current user)
    chown -R codeai:codeai "$DATA_DIR"
    chmod -R 755 "$DATA_DIR"
    
    echo "✅ Directories created"
fi

# Migrate Docker data if requested
if [[ "$MIGRATE_DOCKER" == "true" ]]; then
    echo ""
    echo -e "${GREEN}[2/5] Migrating Docker data...${NC}"
    
    if [[ "$DRY_RUN" == "true" ]]; then
        echo "DRY RUN: Would stop Docker and migrate data"
    else
        # Check if Docker is running
        if systemctl is-active --quiet docker; then
            echo "Stopping Docker daemon..."
            systemctl stop docker
            DOCKER_WAS_RUNNING=true
        else
            DOCKER_WAS_RUNNING=false
        fi
        
        # Migrate data if /var/lib/docker exists and has content
        if [[ -d /var/lib/docker ]] && [[ -n "$(ls -A /var/lib/docker 2>/dev/null)" ]]; then
            echo "Copying Docker data to external storage..."
            rsync -av --progress /var/lib/docker/ "$DOCKER_DATA_DIR/"
            echo "✅ Docker data migrated"
        else
            echo "No existing Docker data to migrate"
        fi
        
        # Configure Docker to use new data directory
        echo "Configuring Docker daemon..."
        mkdir -p /etc/docker
        cat > /etc/docker/daemon.json <<EOF
{
  "data-root": "$DOCKER_DATA_DIR",
  "log-driver": "json-file",
  "log-opts": {
    "max-size": "10m",
    "max-file": "3"
  }
}
EOF
        
        # Restart Docker if it was running
        if [[ "$DOCKER_WAS_RUNNING" == "true" ]]; then
            echo "Restarting Docker daemon..."
            systemctl start docker
        fi
        
        echo "✅ Docker configured to use $DOCKER_DATA_DIR"
    fi
else
    echo ""
    echo -e "${YELLOW}[2/5] Skipping Docker migration (--skip-docker-migrate specified)${NC}"
fi

# Migrate models if requested
if [[ "$MIGRATE_MODELS" == "true" ]]; then
    echo ""
    echo -e "${GREEN}[3/5] Migrating model files...${NC}"
    
    if [[ "$DRY_RUN" == "true" ]]; then
        echo "DRY RUN: Would migrate models"
    else
        # Check for existing model directory
        if [[ -d /home/codeai/fluxibri-models ]] && [[ -n "$(ls -A /home/codeai/fluxibri-models 2>/dev/null)" ]]; then
            echo "Copying models to external storage..."
            rsync -av --progress /home/codeai/fluxibri-models/ "$MODEL_DIR/"
            chown -R codeai:codeai "$MODEL_DIR"
            echo "✅ Models migrated"
        else
            echo "No existing models to migrate"
        fi
    fi
else
    echo ""
    echo -e "${YELLOW}[3/5] Skipping model migration (use --migrate-models to enable)${NC}"
fi

# Update .env.local configuration
echo ""
echo -e "${GREEN}[4/5] Updating configuration files...${NC}"

if [[ "$DRY_RUN" == "true" ]]; then
    echo "DRY RUN: Would update .env.local"
else
    # Backup existing .env.local if it exists
    if [[ -f /home/codeai/fluxibri_core/.env.local ]]; then
        cp /home/codeai/fluxibri_core/.env.local /home/codeai/fluxibri_core/.env.local.backup
    fi
    
    # Update or add configuration
    cat >> /home/codeai/fluxibri_core/.env.local << EOF

# External Storage Configuration (added by configure_storage.sh)
# Generated: $(date -Iseconds)
MODEL_CACHE=$MODEL_DIR
CONTEXT_BUILDER_DIR=$CONTEXT_DIR
BUILD_CACHE_DIR=$CACHE_DIR
LOG_DIR=$LOG_DIR
EOF
    
    chown codeai:codeai /home/codeai/fluxibri_core/.env.local
    echo "✅ Configuration updated"
fi

# Show summary
echo ""
echo -e "${GREEN}[5/5] Verifying setup...${NC}"

if [[ "$DRY_RUN" == "false" ]]; then
    echo ""
    echo "Storage summary:"
    df -h "$DATA_DIR" | grep -v Filesystem
    echo ""
    echo "Directory sizes:"
    du -sh "$DOCKER_DATA_DIR" 2>/dev/null || echo "  $DOCKER_DATA_DIR: (empty)"
    du -sh "$MODEL_DIR" 2>/dev/null || echo "  $MODEL_DIR: (empty)"
    du -sh "$CONTEXT_DIR" 2>/dev/null || echo "  $CONTEXT_DIR: (empty)"
    du -sh "$CACHE_DIR" 2>/dev/null || echo "  $CACHE_DIR: (empty)"
    echo ""
fi

echo ""
echo -e "${GREEN}═══════════════════════════════════════════════════════════${NC}"
echo -e "${GREEN}✅ Storage configuration complete!${NC}"
echo -e "${GREEN}═══════════════════════════════════════════════════════════${NC}"
echo ""

if [[ "$DRY_RUN" == "false" ]]; then
    echo -e "${YELLOW}Next steps:${NC}"
    echo ""
    echo "1. Verify Docker is using new location:"
    echo "   docker info | grep 'Docker Root Dir'"
    echo ""
    echo "2. Start the Fluxibri stack:"
    echo "   cd /home/codeai/fluxibri_core"
    echo "   ./scripts/quickstart.sh"
    echo "   ./fluxibri up"
    echo ""
    echo "3. Monitor disk usage:"
    echo "   df -h $DATA_DIR"
    echo "   du -sh $DATA_DIR/*"
    echo ""
    echo "Your SD card now has $(df -h / | awk 'NR==2 {print $4}') free for the OS."
fi
