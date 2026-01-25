#!/bin/bash
# Unified deployment script for Fluxibri services
# Usage: ./scripts/deploy.sh <service> [options]
#
# Examples:
#   ./scripts/deploy.sh birefnet          # Build, push, deploy
#   ./scripts/deploy.sh birefnet --build  # Build and push only
#   ./scripts/deploy.sh birefnet --apply  # Deploy only (no build)
#   ./scripts/deploy.sh llama-cpp cpu     # Build specific variant

set -euo pipefail

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

log() { echo -e "${BLUE}[deploy]${NC} $*"; }
ok()  { echo -e "${GREEN}[  ok  ]${NC} $*"; }
warn(){ echo -e "${YELLOW}[ warn ]${NC} $*"; }
err() { echo -e "${RED}[error]${NC} $*" >&2; }

# Script directory
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"

# Configuration
REGISTRY_NODEPORT="${REGISTRY_NODEPORT:-30500}"
BUILDER_NAME="${BUILDER_NAME:-fluxibri}"
# Prefer concrete config if it exists (SOTA 2026)
if [[ -f "$ROOT_DIR/buildkitd.concrete.toml" ]]; then
    BUILDKIT_CONFIG="${BUILDKIT_CONFIG:-$ROOT_DIR/buildkitd.concrete.toml}"
else
    BUILDKIT_CONFIG="${BUILDKIT_CONFIG:-$ROOT_DIR/buildkitd.toml}"
fi

# Auto-detect registry endpoint
detect_registry() {
    local registry=""

    # Try to detect via kubectl first, fallback to known cluster nodes if provided via env
    local nodes=()
    if [[ -n "${REGISTRY_HOSTS:-}" ]]; then
        nodes+=(${REGISTRY_HOSTS//,/ })
    fi

    if command -v kubectl >/dev/null 2>&1 && kubectl cluster-info >/dev/null 2>&1; then
        log "Detecting registry via nodes in cluster..."
        local cluster_nodes
        cluster_nodes=$(kubectl get nodes -o jsonpath='{.items[*].status.addresses[?(@.type=="InternalIP")].address}' 2>/dev/null || true)
        nodes+=($cluster_nodes)
    fi

    # Deduplicate nodes
    nodes=($(echo "${nodes[@]}" | tr ' ' '\n' | sort -u | tr '\n' ' '))

    for node in "${nodes[@]}"; do
        if curl -s --max-time 2 "http://${node}:${REGISTRY_NODEPORT}/v2/_catalog" >/dev/null 2>&1; then
            registry="${node}:${REGISTRY_NODEPORT}"
            break
        fi
    done

    if [[ -z "$registry" ]]; then
        err "Could not detect registry. Ensure cluster is running and registry is accessible."
        err "Try: kubectl get svc -n registry"
        err "Or set REGISTRY_HOSTS=ip1,ip2"
        exit 1
    fi

    echo "$registry"
}

# Ensure buildx builder exists
ensure_builder() {
    if docker buildx inspect "$BUILDER_NAME" >/dev/null 2>&1; then
        docker buildx use "$BUILDER_NAME" >/dev/null
        return 0
    fi

    log "Creating buildx builder: $BUILDER_NAME"
    local args=(
        --name "$BUILDER_NAME"
        --driver docker-container
        --driver-opt "network=host"
    )

    if [[ -f "$BUILDKIT_CONFIG" ]]; then
        args+=(--config "$BUILDKIT_CONFIG")
    fi

    docker buildx create "${args[@]}" --use >/dev/null
    docker buildx inspect "$BUILDER_NAME" --bootstrap >/dev/null
    ok "Builder created: $BUILDER_NAME"
}

# Find service build context
find_service() {
    local service="$1"

    # Check images/<service>/
    if [[ -d "$ROOT_DIR/images/$service" ]]; then
        echo "$ROOT_DIR/images/$service"
        return 0
    fi

    # Check deploy/k3s/<service>/
    if [[ -d "$ROOT_DIR/deploy/k3s/$service" ]]; then
        echo "$ROOT_DIR/deploy/k3s/$service"
        return 0
    fi

    # Check deploy/k3s/apps/<service>/
    if [[ -d "$ROOT_DIR/deploy/k3s/apps/$service" ]]; then
        echo "$ROOT_DIR/deploy/k3s/apps/$service"
        return 0
    fi

    return 1
}

# Build service image
build_service() {
    local service="$1"
    local variant="${2:-}"
    local registry="$3"
    local context

    context=$(find_service "$service") || {
        err "Service not found: $service"
        err "Looked in: images/$service, deploy/k3s/$service, deploy/k3s/apps/$service"
        exit 1
    }

    log "Building $service from $context"

    # Check for build.sh script
    if [[ -x "$context/build.sh" ]]; then
        log "Using service build script"
        (cd "$context" && REGISTRY="$registry" ./build.sh ${variant:-})
        return $?
    fi

    # Check for Dockerfile
    local dockerfile="Dockerfile"
    if [[ -n "$variant" && -f "$context/Dockerfile.$variant" ]]; then
        dockerfile="Dockerfile.$variant"
    fi

    if [[ ! -f "$context/$dockerfile" ]]; then
        err "No Dockerfile found in $context"
        exit 1
    fi

    # Determine platforms
    local platforms="linux/amd64,linux/arm64"

    # ROCm images are amd64-only
    if [[ "$dockerfile" == *"rocm"* ]] || grep -q "rocm" "$context/$dockerfile" 2>/dev/null; then
        platforms="linux/amd64"
        warn "ROCm image - building amd64 only"
    fi

    # Build tag
    local tag="${service}:${variant:-latest}"

    ensure_builder

    log "Building ${registry}/${tag} (platforms: $platforms)"
    docker buildx build \
        --platform "$platforms" \
        -t "${registry}/${tag}" \
        -f "$context/$dockerfile" \
        --push \
        "$context"

    ok "Pushed ${registry}/${tag}"
}

# Deploy service to cluster
deploy_service() {
    local service="$1"
    local context

    context=$(find_service "$service") || {
        err "Service not found: $service"
        exit 1
    }

    # Check for kustomization.yaml
    if [[ -f "$context/kustomization.yaml" ]]; then
        log "Deploying via kustomize: $context"
        kubectl apply -k "$context"
        ok "Deployed $service"
        return 0
    fi

    # Check for deployment.yaml or *.yaml
    local yamls=("$context"/*.yaml)
    if [[ -f "${yamls[0]}" ]]; then
        log "Deploying via kubectl: $context"
        kubectl apply -f "$context/"
        ok "Deployed $service"
        return 0
    fi

    warn "No k8s manifests found for $service (build-only service)"
}

# Run smoke test
smoke_test() {
    local service="$1"
    local context

    context=$(find_service "$service") || return 0

    # Check for smoke test script
    if [[ -x "$context/smoke.sh" ]]; then
        log "Running smoke test"
        "$context/smoke.sh"
        ok "Smoke test passed"
        return 0
    fi

    # Check for generic smoke in deploy/k3s
    local deploy_dir="$ROOT_DIR/deploy/k3s/$service"
    if [[ -x "$deploy_dir/smoke.sh" ]]; then
        log "Running smoke test"
        "$deploy_dir/smoke.sh"
        ok "Smoke test passed"
    fi
}

# Check service status
# Check service status
check_status() {
    local service="$1"
    log "Checking status for $service"

    # 1. Fetch relevant controllers (Deployments, DaemonSets, StatefulSets)
    local controller_info
    controller_info=$(kubectl get deploy,ds,sts -l "app.kubernetes.io/name=$service" -A -o custom-columns=KIND:.kind,NAME:.metadata.name,NS:.metadata.namespace --no-headers 2>/dev/null || \
                     kubectl get deploy,ds,sts -l "app=$service" -A -o custom-columns=KIND:.kind,NAME:.metadata.name,NS:.metadata.namespace --no-headers 2>/dev/null)

    if [[ -z "$controller_info" ]]; then
        warn "No controllers (Deployment, DaemonSet, StatefulSet) found with label app.kubernetes.io/name=$service or app=$service"
        # Fallback to checking by name in common namespaces
        local ns_list=("default" "kubeai-system" "llama-box-system" "registry" "monitoring" "search")
        for ns in "${ns_list[@]}"; do
            if kubectl get deploy "$service" -n "$ns" &>/dev/null; then
                controller_info="Deployment $service $ns"
                break
            fi
        done
    fi

    if [[ -z "$controller_info" ]]; then
        warn "Could not find any controller for $service"
    else
        echo -e "${YELLOW}Controller(s) found:${NC}"
        echo "$controller_info"
        echo ""

        while read -r kind name ns; do
            [[ -z "$kind" ]] && continue
            log "Watching rollout status for $kind/$name in $ns..."
            kubectl rollout status "${kind,,}/$name" -n "$ns" --timeout=30s || warn "Rollout status check timed out or failed"
        done <<< "$controller_info"
    fi

    echo ""
    log "Current Pods:"
    local pods
    pods=$(kubectl get pods -l "app.kubernetes.io/name=$service" -A 2>/dev/null || kubectl get pods -l "app=$service" -A 2>/dev/null)
    if [[ -n "$pods" ]]; then
        echo "$pods"
    else
        warn "No pods found matching service name/labels."
    fi
}

# Show usage
usage() {
    cat <<EOF
Unified Fluxibri Deployment

Usage: $(basename "$0") <service> [variant] [options]

Services are auto-discovered from:
  - images/<service>/
  - deploy/k3s/<service>/
  - deploy/k3s/apps/<service>/

Options:
  --build     Build and push only (no deploy)
  --apply     Deploy only (no build)
  --smoke     Run smoke test after deploy
  --registry  Override registry (default: auto-detect)
  --status    Check service status only
  -h, --help  Show this help

Examples:
  $(basename "$0") birefnet cpu        # Build CPU variant
  $(basename "$0") llama-cpp --build   # Build only
  $(basename "$0") pxltshirt --apply  # Deploy only

Available services:
EOF

    # List available services
    echo ""
    for dir in "$ROOT_DIR/images"/*/ "$ROOT_DIR/deploy/k3s/apps"/*/; do
        [[ -d "$dir" ]] || continue
        local name=$(basename "$dir")
        [[ "$name" == "archive" ]] && continue
        echo "  - $name"
    done
}

# Main
main() {
    if [[ $# -lt 1 ]] || [[ "$1" == "-h" ]] || [[ "$1" == "--help" ]]; then
        usage
        exit 0
    fi

    local service="$1"
    shift

    local variant=""
    local do_build=true
    local do_deploy=true
    local do_smoke=false
    local do_status=false
    local registry=""

    # Parse arguments
    while [[ $# -gt 0 ]]; do
        case "$1" in
            --status)
                do_status=true
                do_build=false
                do_deploy=false
                ;;
            --build)
                do_deploy=false
                ;;
            --apply)
                do_build=false
                ;;
            --smoke)
                do_smoke=true
                ;;
            --registry)
                registry="$2"
                shift
                ;;
            --registry=*)
                registry="${1#*=}"
                ;;
            -*)
                err "Unknown option: $1"
                usage
                exit 1
                ;;
            *)
                variant="$1"
                ;;
        esac
        shift
    done

    # Detect registry if not provided
    if [[ -z "$registry" ]]; then
        log "Auto-detecting registry..."
        registry=$(detect_registry)
        ok "Registry: $registry"
    fi

    echo ""
    echo "========================================"
    echo "  Deploying: $service${variant:+ ($variant)}"
    echo "  Registry:  $registry"
    echo "  Build:     $do_build"
    echo "  Deploy:    $do_deploy"
    echo "========================================"
    echo ""

    # Execute phases
    if $do_build; then
        build_service "$service" "$variant" "$registry"
    fi

    if $do_deploy; then
        deploy_service "$service"
        # Print access URL (Issue 3329)
        if [[ -f "$SCRIPT_DIR/ops/get-service-url.sh" ]]; then
            # We try common names for the main UI service
            # 1. service-name-web
            # 2. service-name
            echo ""
            "$SCRIPT_DIR/ops/get-service-url.sh" "${service}-web" "$service" 2>/dev/null || \
            "$SCRIPT_DIR/ops/get-service-url.sh" "$service" "$service" 2>/dev/null || \
            "$SCRIPT_DIR/ops/get-service-url.sh" "$service" "default" 2>/dev/null || true
        fi
    fi

    if $do_smoke; then
        smoke_test "$service"
    fi

    if $do_status; then
        check_status "$service"
    fi

    echo ""
    ok "Done: $service"
}

main "$@"
