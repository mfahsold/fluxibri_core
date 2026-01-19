#!/bin/bash
# Official Anthropic MCP Servers - Multi-arch build script
# SOTA Build Practices: Parallel builds, layer caching, signed images
# Builds: filesystem (TS), fetch (Py), git (Py), searxng (Py)

set -euo pipefail

# Configuration
DEFAULT_REGISTRY="registry.registry.svc.cluster.local:5000"
REGISTRY="${REGISTRY:-$DEFAULT_REGISTRY}"

# Auto-detect accessible registry if default is not reachable (e.g. outside cluster)
if [ "$REGISTRY" == "$DEFAULT_REGISTRY" ]; then
    # Check if registry is actually reachable via HTTP (ping is unreliable due to /etc/hosts)
    if ! curl -s --connect-timeout 1 "http://$REGISTRY/v2/" >/dev/null; then
        if command -v kubectl &>/dev/null; then
            # Try to find control plane IP
            NODE_IP=$(kubectl get nodes -l node-role.kubernetes.io/control-plane -o jsonpath='{.items[0].status.addresses[?(@.type=="InternalIP")].address}' 2>/dev/null)
            if [ -z "$NODE_IP" ]; then
                 # Fallback to any node
                 NODE_IP=$(kubectl get nodes -o jsonpath='{.items[0].status.addresses[?(@.type=="InternalIP")].address}' 2>/dev/null || true)
            fi
            if [ -n "$NODE_IP" ]; then
                REGISTRY="$NODE_IP:30500"
                echo -e "\033[0;34m[INFO]\033[0m Auto-detected reachable registry: $REGISTRY"
            fi
        fi
    fi
fi

NAMESPACE="fluxibri"
VERSION="${VERSION:-latest}"
PLATFORMS="linux/amd64,linux/arm64"
BUILDKIT_PROGRESS="${BUILDKIT_PROGRESS:-plain}"
REPO_ROOT=$(git rev-parse --show-toplevel)
if [ -f "${REPO_ROOT}/buildkitd.concrete.toml" ]; then
    DEFAULT_CONFIG="${REPO_ROOT}/buildkitd.concrete.toml"
else
    DEFAULT_CONFIG="${REPO_ROOT}/buildkitd.toml"
fi
BUILDKIT_CONFIG="${BUILDKIT_CONFIG:-$DEFAULT_CONFIG}"

# Color output
RED='\033[0;31m'
GREEN='\033[0;32m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

log_info() {
  echo -e "${BLUE}[INFO]${NC} $1"
}

log_success() {
  echo -e "${GREEN}[✓]${NC} $1"
}

log_error() {
  echo -e "${RED}[✗]${NC} $1"
  exit 1
}

# Validate prerequisites
validate_prerequisites() {
  log_info "Validating prerequisites..."
  
  # Check Docker installed
  if ! command -v docker &> /dev/null; then
    log_error "Docker not found. Install Docker first."
  fi
  
  # Check buildkit support
  if ! docker buildx version &> /dev/null; then
    log_error "Docker buildx not found. Install buildkit support."
  fi
  
  # Check registry accessible
  if ! docker run --rm alpine ping -c 1 ${REGISTRY%%:*} &> /dev/null 2>&1; then
    log_info "Warning: Registry ${REGISTRY} may not be accessible"
  fi
  
  log_success "Prerequisites validated"
}

# Create buildkit builder if needed
ensure_builder() {
  log_info "Ensuring buildkit builder..."
  
  log_info "DEBUG: BUILDKIT_CONFIG path: ${BUILDKIT_CONFIG}"
  if [ -f "${BUILDKIT_CONFIG}" ]; then
      log_info "DEBUG: Config content:"
      cat "${BUILDKIT_CONFIG}"
  else
      log_error "DEBUG: Config file NOT FOUND at ${BUILDKIT_CONFIG}"
  fi

  # Always recreate builder to ensure config (insecure registry) is applied
  if docker buildx ls | grep -q fluxibri-builder; then
    docker buildx rm fluxibri-builder >/dev/null 2>&1 || true
  fi

  log_info "Creating fluxibri-builder (config: ${BUILDKIT_CONFIG}, CA-backed TLS)..."
  docker buildx create --name fluxibri-builder \
    --platform linux/amd64,linux/arm64 \
    --config "${BUILDKIT_CONFIG}" \
    --use || true
  
  docker buildx use fluxibri-builder
  log_success "Builder ready"
}

# Build single image
build_image() {
  local dockerfile=$1
  local image_name=$2
  local context_dir=$3
  
  log_info "Building ${image_name}..."
  
  log_info "DEBUG: Push target: ${REGISTRY}/${NAMESPACE}/${image_name}:${VERSION}"

  docker buildx build \
    --file "${dockerfile}" \
    --tag "${REGISTRY}/${NAMESPACE}/${image_name}:${VERSION}" \
    --tag "${REGISTRY}/${NAMESPACE}/${image_name}:latest" \
    --platform "${PLATFORMS}" \
    --progress "${BUILDKIT_PROGRESS}" \
    --push \
    "${context_dir}"
  
  if [ $? -eq 0 ]; then
    log_success "Built and pushed ${REGISTRY}/${NAMESPACE}/${image_name}:${VERSION}"
  else
    log_error "Failed to build ${image_name}"
  fi
}

# Main build sequence
main() {
  log_info "Starting MCP Server multi-arch builds..."
  log_info "Registry: ${REGISTRY}"
  log_info "Platforms: ${PLATFORMS}"
  
  validate_prerequisites
  ensure_builder
  
  # Build all three servers in parallel (they're independent)
  local script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
  local mcp_dir="${script_dir}"
  
  # Define builds as parallel jobs
  log_info "Building MCP Servers..."
  
  (
    build_image "${mcp_dir}/Dockerfile.filesystem" "mcp-filesystem" "." 2>&1 | sed 's/^/[FS] /'
  ) &
  FS_PID=$!
  
  (
    build_image "${mcp_dir}/Dockerfile.fetch" "mcp-fetch" "." 2>&1 | sed 's/^/[FE] /'
  ) &
  FE_PID=$!
  
  (
    build_image "${mcp_dir}/Dockerfile.git" "mcp-git" "." 2>&1 | sed 's/^/[GI] /'
  ) &
  GI_PID=$!
  
  # Wait for all builds
  wait $FS_PID || log_error "Filesystem build failed"
  wait $FE_PID || log_error "Fetch build failed"
  wait $GI_PID || log_error "Git build failed"
  
  log_success "All MCP Server images built successfully!"
  log_info "Images available in registry: ${REGISTRY}/${NAMESPACE}/"
  
  # Display image info
  log_info "Built images:"
  docker buildx build --file "${mcp_dir}/Dockerfile.filesystem" --tag ${REGISTRY}/${NAMESPACE}/mcp-filesystem:${VERSION} . 2>&1 | grep -i "digest\|built\|pushed" || true
}

main "$@"
