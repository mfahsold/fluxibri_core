#!/usr/bin/env bash
set -euo pipefail

# Unified K3s mode switcher and status checker
# Usage: ./k3s_mode.sh [server|agent|status]

# DNS-first pattern: Use K3S_CONTROL_PLANE_IP from .env if available
# Fallback to hardcoded IP only if .env not sourced
if [ -f "$(dirname "$0")/../../.env" ]; then
    source "$(dirname "$0")/../../.env" 2>/dev/null || true
fi

REMOTE_SERVER="${K3S_REMOTE_SERVER:-${K3S_CONTROL_PLANE_IP:-192.168.1.12}:${K3S_CONTROL_PLANE_PORT:-6443}}"

# Color codes
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

log() {
    echo -e "${BLUE}[K3S]${NC} $*"
}

log_success() {
    echo -e "${GREEN}✅ $*${NC}"
}

log_warning() {
    echo -e "${YELLOW}⚠️  $*${NC}"
}

log_error() {
    echo -e "${RED}❌ $*${NC}" >&2
}

# Check current K3s mode
check_status() {
    echo ""
    echo "═════════════════════════════════════════════"
    echo "  K3s Mode Status"
    echo "═════════════════════════════════════════════"
    echo ""

    local server_running=false
    local agent_running=false

    # Check K3s server
    if systemctl is-active --quiet k3s 2>/dev/null; then
        server_running=true
        log_success "K3s SERVER mode - RUNNING"
        echo "   Service: k3s.service (active)"
        if [ -f /etc/rancher/k3s/k3s.yaml ]; then
            echo "   Kubeconfig: /etc/rancher/k3s/k3s.yaml"
        fi
    elif systemctl list-unit-files | grep -q "^k3s.service"; then
        log_warning "K3s SERVER mode - STOPPED"
        echo "   Service: k3s.service (inactive)"
    fi

    # Check K3s agent
    if systemctl is-active --quiet k3s-agent 2>/dev/null; then
        agent_running=true
        log_success "K3s AGENT mode - RUNNING"
        echo "   Service: k3s-agent.service (active)"
    elif systemctl list-unit-files | grep -q "^k3s-agent.service"; then
        log_warning "K3s AGENT mode - STOPPED"
        echo "   Service: k3s-agent.service (inactive)"
    fi

    # Check kubectl configuration
    echo ""
    echo "─────────────────────────────────────────────"
    echo "  Kubectl Configuration"
    echo "─────────────────────────────────────────────"
    if [ -f ~/.kube/config ]; then
        local server_url=$(grep "server:" ~/.kube/config | head -1 | awk '{print $2}')
        echo "   Config: ~/.kube/config"
        echo "   Server: $server_url"

        # Test connectivity
        echo ""
        echo "Testing connectivity..."
        if timeout 3 kubectl get nodes >/dev/null 2>&1; then
            log_success "Connected to Kubernetes cluster"
            kubectl get nodes 2>/dev/null | sed 's/^/   /'
        else
            log_error "Cannot connect to cluster"
        fi
    else
        log_warning "No kubeconfig found at ~/.kube/config"
    fi

    echo ""
    echo "═════════════════════════════════════════════"
    echo ""

    # Provide recommendations
    if ! $server_running && ! $agent_running; then
        log_warning "No K3s service is running"
        echo ""
        echo "To start K3s, run:"
        echo "  Server mode: ./scripts/k3s/k3s_mode.sh server"
        echo "  Agent mode:  ./scripts/k3s/k3s_mode.sh agent"
    fi
}

# Switch to server mode (quick method - just start/stop services)
quick_switch_to_server() {
    log "Switching to SERVER mode (quick method)..."

    # Stop agent if running
    if systemctl is-active --quiet k3s-agent 2>/dev/null; then
        log "Stopping K3s agent..."
        sudo systemctl stop k3s-agent
        sudo systemctl disable k3s-agent
    fi

    # Start server
    if systemctl is-active --quiet k3s 2>/dev/null; then
        log_success "K3s server already running"
    else
        log "Starting K3s server..."
        sudo systemctl enable k3s
        sudo systemctl start k3s
        sleep 5
    fi

    # Update kubeconfig
    log "Updating kubeconfig..."
    mkdir -p ~/.kube
    sudo cp /etc/rancher/k3s/k3s.yaml ~/.kube/config 2>/dev/null || {
        log_warning "Could not copy kubeconfig (server may not be installed yet)"
        log "Run full installation: ./scripts/k3s/switch_to_server_mode.sh"
        return 1
    }
    sudo chown $USER:$USER ~/.kube/config
    chmod 600 ~/.kube/config

    log_success "Switched to SERVER mode"
    check_status
}

# Switch to agent mode (quick method - just start/stop services)
quick_switch_to_agent() {
    log "Switching to AGENT mode (quick method)..."

    # Stop server if running
    if systemctl is-active --quiet k3s 2>/dev/null; then
        log "Stopping K3s server..."
        sudo systemctl stop k3s
        sudo systemctl disable k3s
    fi

    # Start agent
    if systemctl is-active --quiet k3s-agent 2>/dev/null; then
        log_success "K3s agent already running"
    else
        log_warning "K3s agent not installed"
        log "Run full installation: ./scripts/k3s/switch_to_agent_mode.sh"
        return 1
    fi

    # Update kubeconfig to point to remote server
    log "Updating kubeconfig to point to ${REMOTE_SERVER}..."
    mkdir -p ~/.kube

    # Use the kubeconfig from the remote server (requires manual copy)
    if [ ! -f ~/.kube/config.remote ]; then
        log_warning "Remote kubeconfig not found at ~/.kube/config.remote"
        log "Copy kubeconfig from remote server: scp user@${REMOTE_SERVER%%:*}:/etc/rancher/k3s/k3s.yaml ~/.kube/config.remote"
        log "Or run full agent setup: ./scripts/k3s/switch_to_agent_mode.sh"
        return 1
    fi

    cp ~/.kube/config.remote ~/.kube/config
    chmod 600 ~/.kube/config

    log_success "Switched to AGENT mode"
    check_status
}

# Show help
show_help() {
    cat <<EOF
K3s Mode Switcher

USAGE:
    ./k3s_mode.sh [COMMAND]

COMMANDS:
    status    Show current K3s mode and connectivity
    server    Switch to server mode (laptop acts as K3s cluster)
    agent     Switch to agent mode (connect to remote cluster)
    help      Show this help message

EXAMPLES:
    # Check current mode
    ./k3s_mode.sh status

    # Switch to server mode
    ./k3s_mode.sh server

    # Switch to agent mode
    ./k3s_mode.sh agent

ENVIRONMENT VARIABLES:
    K3S_REMOTE_SERVER    Remote K3s server address (default: 192.168.1.13:6443)

QUICK TOGGLE:
    To quickly toggle between modes, use:
        ./k3s_mode.sh server   # Work standalone
        ./k3s_mode.sh agent    # Connect to remote cluster

FULL INSTALLATION:
    For first-time setup or troubleshooting, use the full installation scripts:
        ./scripts/k3s/switch_to_server_mode.sh
        ./scripts/k3s/switch_to_agent_mode.sh

EOF
}

# Main
main() {
    local command="${1:-status}"

    case "$command" in
        status)
            check_status
            ;;
        server)
            quick_switch_to_server || {
                log_warning "Quick switch failed, trying full installation..."
                exec ./scripts/k3s/switch_to_server_mode.sh
            }
            ;;
        agent)
            quick_switch_to_agent || {
                log_warning "Quick switch failed, trying full installation..."
                exec ./scripts/k3s/switch_to_agent_mode.sh "$REMOTE_SERVER"
            }
            ;;
        help|--help|-h)
            show_help
            ;;
        *)
            log_error "Unknown command: $command"
            echo ""
            show_help
            exit 1
            ;;
    esac
}

main "$@"
