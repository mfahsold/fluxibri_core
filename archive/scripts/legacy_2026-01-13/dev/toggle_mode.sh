#!/usr/bin/env bash
# toggle_mode.sh - Switch laptop between "Cluster Worker" and "Local Master" modes.
# Usage: ./toggle_mode.sh [local|worker|status]

set -euo pipefail

# Colors
GREEN='\033[0;32m'
BLUE='\033[0;34m'
YELLOW='\033[1;33m'
RED='\033[0;31m'
NC='\033[0m'

K3S_SERVICE="k3s-agent"
COMPOSE_FILE="deploy/compose/docker-compose.yml"

log_info() { echo -e "${BLUE}ℹ️  $*${NC}"; }
log_success() { echo -e "${GREEN}✅ $*${NC}"; }
log_warn() { echo -e "${YELLOW}⚠️  $*${NC}"; }

check_sudo() {
    if [[ $EUID -ne 0 ]]; then
        log_warn "This script requires sudo privileges to manage systemd services."
        exec sudo "$0" "$@"
    fi
}

mode_local() {
    log_info "Switching to LOCAL MASTER mode..."
    
    # 1. Stop K3s Agent
    if systemctl is-active --quiet "$K3S_SERVICE"; then
        log_info "Stopping $K3S_SERVICE..."
        systemctl stop "$K3S_SERVICE"
        log_success "$K3S_SERVICE stopped."
    else
        log_info "$K3S_SERVICE is already stopped."
    fi

    # 2. Start Local Stack
    # We run this as the original user (SUDO_USER) to avoid root-owned docker files
    local user="${SUDO_USER:-$USER}"
    log_info "Starting local Docker stack as user: $user..."
    
    # Use the root docker-compose.yml which includes the deploy one
    # We explicitly enable 'embedding' profile for RAG support, but avoid heavy GPU profiles
    # We load .env and .env.local to ensure variable interpolation works
    sudo -u "$user" docker compose --env-file .env --env-file .env.local --profile embedding up -d --remove-orphans
    
    log_success "Local stack started (with RAG support)."
    log_info "WebUI: http://localhost:3000"
    log_info "API:   http://localhost:8100"
}

mode_worker() {
    log_info "Switching to CLUSTER WORKER mode..."

    # 1. Stop Local Stack
    local user="${SUDO_USER:-$USER}"
    log_info "Stopping local Docker stack..."
    sudo -u "$user" docker compose down
    log_success "Local stack stopped."

    # 2. Start K3s Agent
    if systemctl list-unit-files | grep -q "$K3S_SERVICE"; then
        log_info "Starting $K3S_SERVICE..."
        systemctl start "$K3S_SERVICE"
        log_success "$K3S_SERVICE started."
    else
        log_warn "$K3S_SERVICE not found on this system. Is K3s installed?"
    fi
}

mode_status() {
    echo "--- Status ---"
    if systemctl is-active --quiet "$K3S_SERVICE"; then
        echo -e "K3s Agent:    ${GREEN}RUNNING${NC} (Worker Mode)"
    else
        echo -e "K3s Agent:    ${RED}STOPPED${NC}"
    fi

    if docker compose ps --services --filter "status=running" | grep -q "orchestrator"; then
        echo -e "Local Stack:  ${GREEN}RUNNING${NC} (Local Mode)"
    else
        echo -e "Local Stack:  ${RED}STOPPED${NC}"
    fi
}

main() {
    check_sudo
    
    case "${1:-status}" in
        local)
            mode_local
            ;;
        worker)
            mode_worker
            ;;
        status)
            mode_status
            ;;
        *)
            echo "Usage: $0 [local|worker|status]"
            exit 1
            ;;
    esac
}

main "$@"
