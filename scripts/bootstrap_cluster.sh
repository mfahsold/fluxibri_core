#!/usr/bin/env bash
# =============================================================================
# bootstrap_cluster.sh - Idempotent Fluxibri v2 Stack Installation
# =============================================================================
# Automated installation for cluster administrators deploying Fluxibri
# for the first time. Handles K3s cluster setup and v2 stack deployment.
#
# Usage:
#   ./scripts/bootstrap_cluster.sh [OPTIONS]
#
# Options:
#   --control-plane    Install K3s control plane on this node
#   --worker           Install K3s worker (requires --server-url and --token)
#   --server-url URL   K3s control plane URL (for worker nodes)
#   --token TOKEN      K3s join token (for worker nodes)
#   --skip-k3s         Skip K3s installation (cluster already exists)
#   --skip-core        Skip core infrastructure deployment
#   --skip-apps        Skip application deployment
#   --dry-run          Show what would be done without executing
#   --help             Show this help message
#
# Examples:
#   # Install control plane + full stack
#   sudo ./scripts/bootstrap_cluster.sh --control-plane
#
#   # Install worker node
#   sudo ./scripts/bootstrap_cluster.sh --worker \
#     --server-url https://192.168.1.12:6443 \
#     --token K10abc...xyz
#
#   # Deploy stack to existing cluster
#   ./scripts/bootstrap_cluster.sh --skip-k3s
#
# =============================================================================

set -euo pipefail

# =============================================================================
# Configuration & Defaults
# =============================================================================

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
DEPLOY_DIR="$REPO_ROOT/deploy/k3s"

# Installation mode flags
INSTALL_MODE=""  # "control-plane" or "worker"
SERVER_URL=""
JOIN_TOKEN=""
SKIP_K3S=false
SKIP_CORE=false
SKIP_APPS=false
DRY_RUN=false

# K3s configuration
K3S_VERSION="${K3S_VERSION:-v1.33.6+k3s1}"
K3S_INSTALL_SCRIPT="https://get.k3s.io"
KUBECONFIG_PATH="${KUBECONFIG:-/etc/rancher/k3s/k3s.yaml}"

# Cluster configuration
CLUSTER_DOMAIN="fluxibri.lan"
REGISTRY_HOST="192.168.1.12:5000"
NAMESPACE_CORE="kubeai-system"
NAMESPACE_MONITORING="monitoring"

# =============================================================================
# Logging & Utilities
# =============================================================================

log_info() {
    echo -e "\e[32m[INFO]\e[0m $*"
}

log_warn() {
    echo -e "\e[33m[WARN]\e[0m $*"
}

log_error() {
    echo -e "\e[31m[ERROR]\e[0m $*" >&2
}

log_step() {
    echo -e "\n\e[36m==>\e[0m \e[1m$*\e[0m"
}

dry_run_check() {
    if [[ "$DRY_RUN" == "true" ]]; then
        log_info "[DRY-RUN] Would execute: $*"
        return 0
    fi
    "$@"
}

command_exists() {
    command -v "$1" >/dev/null 2>&1
}

wait_for_condition() {
    local condition="$1"
    local timeout="${2:-300}"
    local interval="${3:-5}"
    local elapsed=0

    while ! eval "$condition" >/dev/null 2>&1; do
        if [[ $elapsed -ge $timeout ]]; then
            log_error "Timeout waiting for: $condition"
            return 1
        fi
        sleep "$interval"
        elapsed=$((elapsed + interval))
        echo -n "."
    done
    echo ""
    return 0
}

# =============================================================================
# Argument Parsing
# =============================================================================

show_help() {
    sed -n '2,/^# =============================================================================/p' "$0" | sed 's/^# \?//'
    exit 0
}

parse_args() {
    while [[ $# -gt 0 ]]; do
        case $1 in
            --control-plane)
                INSTALL_MODE="control-plane"
                shift
                ;;
            --worker)
                INSTALL_MODE="worker"
                shift
                ;;
            --server-url)
                SERVER_URL="$2"
                shift 2
                ;;
            --token)
                JOIN_TOKEN="$2"
                shift 2
                ;;
            --skip-k3s)
                SKIP_K3S=true
                shift
                ;;
            --skip-core)
                SKIP_CORE=true
                shift
                ;;
            --skip-apps)
                SKIP_APPS=true
                shift
                ;;
            --dry-run)
                DRY_RUN=true
                shift
                ;;
            -h|--help)
                show_help
                ;;
            *)
                log_error "Unknown option: $1"
                show_help
                ;;
        esac
    done

    # Validate arguments
    if [[ "$SKIP_K3S" == "false" ]] && [[ -z "$INSTALL_MODE" ]]; then
        log_error "Must specify --control-plane or --worker (or --skip-k3s for existing cluster)"
        exit 1
    fi

    if [[ "$INSTALL_MODE" == "worker" ]] && [[ -z "$SERVER_URL" || -z "$JOIN_TOKEN" ]]; then
        log_error "Worker mode requires --server-url and --token"
        exit 1
    fi
}

# =============================================================================
# Pre-flight Checks
# =============================================================================

check_prerequisites() {
    log_step "Checking prerequisites"

    # Check OS
    if [[ ! -f /etc/os-release ]]; then
        log_error "Cannot detect OS. /etc/os-release not found."
        exit 1
    fi

    source /etc/os-release
    log_info "Operating System: $PRETTY_NAME"

    # Check for required commands (for app deployment)
    if [[ "$SKIP_K3S" == "true" ]] || [[ "$INSTALL_MODE" == "control-plane" ]]; then
        if ! command_exists kubectl; then
            log_error "kubectl not found. Install kubectl first."
            exit 1
        fi
        log_info "kubectl: $(kubectl version --client -o json | grep -oP '"gitVersion":"v\K[^"]+' || echo 'installed')"
    fi

    # Check privileges for K3s installation
    if [[ "$SKIP_K3S" == "false" ]] && [[ $EUID -ne 0 ]]; then
        log_error "K3s installation requires root privileges. Run with sudo."
        exit 1
    fi

    # Check network connectivity
    if ! ping -c 1 -W 2 8.8.8.8 >/dev/null 2>&1; then
        log_warn "No internet connectivity detected. Installation may fail."
    fi

    log_info "Prerequisites check passed"
}

# =============================================================================
# K3s Installation
# =============================================================================

install_k3s_control_plane() {
    log_step "Installing K3s control plane"

    if command_exists k3s; then
        log_warn "K3s already installed: $(k3s --version | head -1)"
        return 0
    fi

    local install_cmd=(
        curl -sfL "$K3S_INSTALL_SCRIPT"
        "|"
        INSTALL_K3S_VERSION="$K3S_VERSION"
        sh -s - server
        --write-kubeconfig-mode 644
        --disable traefik  # We'll install via manifests for better control
        --cluster-domain="$CLUSTER_DOMAIN"
        --node-name="$(hostname)"
    )

    if [[ "$DRY_RUN" == "true" ]]; then
        log_info "[DRY-RUN] Would execute: ${install_cmd[*]}"
        return 0
    fi

    log_info "Installing K3s $K3S_VERSION..."
    eval "${install_cmd[*]}"

    # Wait for K3s to be ready
    log_info "Waiting for K3s to be ready..."
    wait_for_condition "kubectl get nodes" 120 5

    log_info "K3s control plane installed successfully"

    # Display join token for worker nodes
    if [[ -f /var/lib/rancher/k3s/server/node-token ]]; then
        local token=$(cat /var/lib/rancher/k3s/server/node-token)
        local server_ip=$(hostname -I | awk '{print $1}')

        log_info ""
        log_info "=========================================="
        log_info "Worker Node Join Command:"
        log_info "=========================================="
        echo "sudo ./scripts/bootstrap_cluster.sh --worker \\"
        echo "  --server-url https://${server_ip}:6443 \\"
        echo "  --token $token"
        log_info "=========================================="
        log_info ""
    fi
}

install_k3s_worker() {
    log_step "Installing K3s worker node"

    if command_exists k3s; then
        log_warn "K3s already installed: $(k3s --version | head -1)"
        return 0
    fi

    local install_cmd=(
        curl -sfL "$K3S_INSTALL_SCRIPT"
        "|"
        K3S_URL="$SERVER_URL"
        K3S_TOKEN="$JOIN_TOKEN"
        INSTALL_K3S_VERSION="$K3S_VERSION"
        sh -s - agent
        --node-name="$(hostname)"
    )

    if [[ "$DRY_RUN" == "true" ]]; then
        log_info "[DRY-RUN] Would execute: ${install_cmd[*]}"
        return 0
    fi

    log_info "Joining K3s cluster at $SERVER_URL..."
    eval "${install_cmd[*]}"

    log_info "K3s worker node installed successfully"
}

setup_kubeconfig() {
    log_step "Setting up kubeconfig"

    if [[ ! -f "$KUBECONFIG_PATH" ]]; then
        log_error "Kubeconfig not found at $KUBECONFIG_PATH"
        return 1
    fi

    # Make kubeconfig accessible to non-root users
    if [[ -n "${SUDO_USER:-}" ]]; then
        local user_home=$(eval echo ~$SUDO_USER)
        dry_run_check mkdir -p "$user_home/.kube"
        dry_run_check cp "$KUBECONFIG_PATH" "$user_home/.kube/config"
        dry_run_check chown -R "$SUDO_USER:$SUDO_USER" "$user_home/.kube"
        log_info "Kubeconfig copied to $user_home/.kube/config"
    fi

    export KUBECONFIG="$KUBECONFIG_PATH"
    log_info "KUBECONFIG set to $KUBECONFIG_PATH"
}

# =============================================================================
# Core Infrastructure Deployment
# =============================================================================

create_namespaces() {
    log_step "Creating namespaces"

    for ns in "$NAMESPACE_CORE" "$NAMESPACE_MONITORING"; do
        if kubectl get namespace "$ns" >/dev/null 2>&1; then
            log_info "Namespace $ns already exists"
        else
            dry_run_check kubectl create namespace "$ns"
            log_info "Created namespace: $ns"
        fi
    done
}

deploy_core_infrastructure() {
    log_step "Deploying core infrastructure"

    cd "$DEPLOY_DIR"

    # Deploy monitoring stack (Prometheus, Grafana)
    if [[ -d "core/monitoring" ]]; then
        log_info "Deploying monitoring stack..."
        dry_run_check kubectl apply -k core/monitoring/
    fi

    # Deploy DNS resilience
    if [[ -f "core/networking/dns-resilience/deploy-dns-resilience.sh" ]]; then
        log_info "Deploying DNS resilience..."
        dry_run_check core/networking/dns-resilience/deploy-dns-resilience.sh resolv || log_warn "DNS resilience failed"
    fi

    # Deploy networking
    if [[ -d "core/networking" ]]; then
        log_info "Deploying networking configuration..."
        dry_run_check kubectl apply -f core/networking/ || log_warn "Some networking resources may have failed"
    fi

    # Deploy storage
    if [[ -d "core/storage" ]]; then
        log_info "Deploying storage configuration..."
        dry_run_check kubectl apply -f core/storage/ || log_warn "Some storage resources may have failed"
    fi

    # Deploy Traefik
    if [[ -d "core/traefik" ]]; then
        log_info "Deploying Traefik ingress controller..."
        dry_run_check kubectl apply -f core/traefik/ || log_warn "Traefik deployment may have failed"
    fi

    log_info "Core infrastructure deployment complete"
}

configure_gpu_support() {
    log_step "Configuring GPU support (if available)"

    # Check for NVIDIA GPU
    if command_exists nvidia-smi; then
        log_info "NVIDIA GPU detected, deploying device plugin..."
        if [[ -f "$DEPLOY_DIR/core/system/nvidia-device-plugin.yaml" ]]; then
            dry_run_check kubectl apply -f "$DEPLOY_DIR/core/system/nvidia-device-plugin.yaml"
        fi
    fi

    # Check for AMD GPU
    if command_exists rocm-smi || lspci | grep -i "VGA.*AMD" >/dev/null 2>&1; then
        log_info "AMD GPU detected, deploying device plugin..."
        if [[ -f "$DEPLOY_DIR/core/system/amd-gpu-device-plugin.yaml" ]]; then
            dry_run_check kubectl apply -f "$DEPLOY_DIR/core/system/amd-gpu-device-plugin.yaml"
        fi
    fi

    log_info "GPU configuration complete"
}

# =============================================================================
# Application Stack Deployment
# =============================================================================

deploy_exo() {
    log_step "Deploying Exo distributed inference"

    if [[ -d "$DEPLOY_DIR/exo" ]]; then
        dry_run_check kubectl apply -k "$DEPLOY_DIR/exo/"
        log_info "Exo deployed to namespace: $NAMESPACE_CORE"
    else
        log_warn "Exo deployment directory not found"
    fi
}

deploy_open_webui() {
    log_step "Deploying Open WebUI"

    if [[ -d "$DEPLOY_DIR/apps/open-webui" ]]; then
        dry_run_check kubectl apply -k "$DEPLOY_DIR/apps/open-webui/"
        log_info "Open WebUI deployed to namespace: $NAMESPACE_CORE"
    else
        log_warn "Open WebUI deployment directory not found"
    fi
}

deploy_n8n() {
    log_step "Deploying n8n workflow automation"

    if [[ -d "$DEPLOY_DIR/apps/n8n" ]]; then
        dry_run_check kubectl apply -k "$DEPLOY_DIR/apps/n8n/"
        log_info "n8n deployed to namespace: $NAMESPACE_CORE"
    else
        log_warn "n8n deployment directory not found"
    fi
}

deploy_comfyui() {
    log_step "Deploying ComfyUI"

    if [[ -d "$DEPLOY_DIR/apps/comfyui" ]]; then
        dry_run_check kubectl apply -k "$DEPLOY_DIR/apps/comfyui/"
        log_info "ComfyUI deployed"
    else
        log_warn "ComfyUI deployment directory not found"
    fi
}

# =============================================================================
# Health Checks & Validation
# =============================================================================

wait_for_deployments() {
    log_step "Waiting for deployments to be ready"

    if [[ "$DRY_RUN" == "true" ]]; then
        log_info "[DRY-RUN] Would wait for deployments"
        return 0
    fi

    local deployments=(
        "$NAMESPACE_CORE/exo"
        "$NAMESPACE_CORE/open-webui"
        "$NAMESPACE_CORE/n8n"
    )

    for dep in "${deployments[@]}"; do
        local ns=$(echo "$dep" | cut -d/ -f1)
        local name=$(echo "$dep" | cut -d/ -f2)

        if kubectl get deployment -n "$ns" "$name" >/dev/null 2>&1; then
            log_info "Waiting for $dep to be ready..."
            kubectl wait --for=condition=available --timeout=300s \
                deployment/"$name" -n "$ns" || log_warn "Deployment $dep not ready"
        else
            log_warn "Deployment $dep not found (may be DaemonSet or different resource type)"
        fi
    done

    log_info "Deployment wait complete"
}

run_health_checks() {
    log_step "Running health checks"

    if [[ "$DRY_RUN" == "true" ]]; then
        log_info "[DRY-RUN] Would run health checks"
        return 0
    fi

    # Check node status
    log_info "Cluster nodes:"
    kubectl get nodes -o wide

    # Check pod status in key namespaces
    log_info ""
    log_info "Pods in $NAMESPACE_CORE:"
    kubectl get pods -n "$NAMESPACE_CORE" || true

    log_info ""
    log_info "Pods in $NAMESPACE_MONITORING:"
    kubectl get pods -n "$NAMESPACE_MONITORING" || true

    # Check ingress
    log_info ""
    log_info "Ingress resources:"
    kubectl get ingress -A || true

    # Check GPU resources
    log_info ""
    log_info "GPU resources:"
    kubectl get nodes -o custom-columns=\
NAME:.metadata.name,\
AMD_GPU:.status.capacity.'amd\.com/gpu',\
NVIDIA_GPU:.status.capacity.'nvidia\.com/gpu' || true
}

# =============================================================================
# Post-Installation Summary
# =============================================================================

show_summary() {
    log_step "Installation Summary"

    cat <<EOF

╔══════════════════════════════════════════════════════════════╗
║                 Fluxibri v2 Installation Complete            ║
╚══════════════════════════════════════════════════════════════╝

📊 Cluster Information:
   - Kubeconfig: $KUBECONFIG_PATH
   - Domain: $CLUSTER_DOMAIN
   - Namespace: $NAMESPACE_CORE

🚀 Deployed Services:
   - Exo (distributed inference)
   - Open WebUI (chat interface)
   - n8n (workflow automation)
   - ComfyUI (image generation)

🔗 Access Points:
   - Open WebUI:  http://openwebui.$CLUSTER_DOMAIN
   - n8n:         http://n8n.$CLUSTER_DOMAIN
   - ComfyUI:     http://comfyui.$CLUSTER_DOMAIN
   - Grafana:     http://grafana.$CLUSTER_DOMAIN

📋 Next Steps:
   1. Configure DNS to point *.$CLUSTER_DOMAIN to your cluster ingress
   2. Check pod status: kubectl get pods -n $NAMESPACE_CORE
   3. View logs: kubectl logs -n $NAMESPACE_CORE <pod-name>
   4. Access dashboards via the URLs above

📚 Documentation:
   - Cluster State: $DEPLOY_DIR/CLUSTER_STATE.md
   - K3s README:    $DEPLOY_DIR/README.md

⚙️  Configuration:
   - To add worker nodes, use the join command shown during control plane install
   - To customize deployments, edit manifests in $DEPLOY_DIR/

EOF

    if [[ "$INSTALL_MODE" == "control-plane" ]] && [[ -f /var/lib/rancher/k3s/server/node-token ]]; then
        local token=$(cat /var/lib/rancher/k3s/server/node-token)
        local server_ip=$(hostname -I | awk '{print $1}')

        cat <<EOF
📝 Worker Node Join Command:
   sudo $0 --worker \\
     --server-url https://${server_ip}:6443 \\
     --token $token

EOF
    fi
}

# =============================================================================
# Main Execution Flow
# =============================================================================

main() {
    parse_args "$@"

    log_info "╔══════════════════════════════════════════════════════════════╗"
    log_info "║        Fluxibri v2 Stack - Automated Installation           ║"
    log_info "╚══════════════════════════════════════════════════════════════╝"
    log_info ""

    check_prerequisites

    # K3s installation phase
    if [[ "$SKIP_K3S" == "false" ]]; then
        if [[ "$INSTALL_MODE" == "control-plane" ]]; then
            install_k3s_control_plane
            setup_kubeconfig
        elif [[ "$INSTALL_MODE" == "worker" ]]; then
            install_k3s_worker
            log_info "Worker node installation complete"
            exit 0  # Worker nodes don't deploy apps
        fi
    else
        log_info "Skipping K3s installation (--skip-k3s specified)"
        if [[ ! -f "$KUBECONFIG_PATH" ]]; then
            log_error "Kubeconfig not found at $KUBECONFIG_PATH"
            exit 1
        fi
        export KUBECONFIG="$KUBECONFIG_PATH"
    fi

    # Core infrastructure phase
    if [[ "$SKIP_CORE" == "false" ]]; then
        create_namespaces
        deploy_core_infrastructure
        configure_gpu_support
    else
        log_info "Skipping core infrastructure (--skip-core specified)"
    fi

    # Application deployment phase
    if [[ "$SKIP_APPS" == "false" ]]; then
        deploy_exo
        deploy_open_webui
        deploy_n8n
        deploy_comfyui

        wait_for_deployments
    else
        log_info "Skipping application deployment (--skip-apps specified)"
    fi

    # Validation phase
    run_health_checks

    # Summary
    show_summary

    log_info ""
    log_info "✅ Installation complete!"
}

# Execute main function
main "$@"
