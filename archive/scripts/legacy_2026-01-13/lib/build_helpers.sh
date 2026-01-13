#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-or-later
#
# build_helpers.sh: DRY framework for build operations with diagnostics and recovery
# 
# This centralizes:
# - Build retry logic with exponential backoff
# - Docker health checks (registry, buildx, cache)
# - Automated recovery strategies
# - Consistent error reporting
#
# Usage:
#   source scripts/lib/build_helpers.sh
#   build_retry "docker buildx bake --file docker-bake.hcl" --max-attempts 2
#   check_docker_health

set -euo pipefail

# ============================================================================
# LOGGING FUNCTIONS (DRY - centralized formatting)
# ============================================================================

build_log_info() {
  echo -e "${BLUE:-\033[0;34m}ℹ️${NC:-\033[0m}  $*" >&2
}

build_log_success() {
  echo -e "${GREEN:-\033[0;32m}✅${NC:-\033[0m}  $*" >&2
}

build_log_warn() {
  echo -e "${YELLOW:-\033[1;33m}⚠️${NC:-\033[0m}  $*" >&2
}

build_log_error() {
  echo -e "${RED:-\033[0;31m}❌${NC:-\033[0m}  $*" >&2
}

build_log_debug() {
  if [[ "${BUILD_DEBUG:-0}" == "1" ]]; then
    echo -e "${BLUE:-\033[0;34m}🐛${NC:-\033[0m}  $*" >&2
  fi
}

# ============================================================================
# DOCKER HEALTH CHECK FUNCTIONS (DRY - composable checks)
# ============================================================================

# Check if Docker daemon is running
check_docker_daemon() {
  if ! docker info &>/dev/null; then
    build_log_error "Docker daemon not running"
    return 1
  fi
  build_log_success "Docker daemon is running"
  return 0
}

# Check if registry is reachable
check_registry_health() {
  local registry_host="${REGISTRY_HOST:-127.0.0.1}"
  local registry_port="${REGISTRY_PORT:-5000}"
  
  build_log_info "Checking registry connectivity: $registry_host:$registry_port"
  
  if timeout 2 bash -c "</dev/tcp/$registry_host/$registry_port" 2>/dev/null; then
    build_log_success "Registry is reachable"
    return 0
  fi
  
  build_log_warn "Registry not reachable at $registry_host:$registry_port"
  return 1
}

# Wait for registry to be ready (polling)
wait_for_registry_ready() {
  local max_attempts="${1:-30}"
  local poll_interval="${2:-2}"
  local attempt=1
  
  build_log_info "Waiting for registry to be ready (max $max_attempts attempts, polling every ${poll_interval}s)"
  
  while (( attempt <= max_attempts )); do
    if check_registry_health; then
      return 0
    fi
    build_log_debug "Attempt $attempt/$max_attempts: Registry not ready, waiting ${poll_interval}s..."
    sleep "$poll_interval"
    (( attempt++ ))
  done
  
  build_log_error "Registry did not become ready after ${max_attempts} attempts"
  return 1
}

# Check if buildx builder exists and is functional
check_buildx_builder() {
  build_log_info "Checking Docker Buildx configuration"
  
  if ! command -v docker &>/dev/null; then
    build_log_error "docker command not found"
    return 1
  fi
  
  if ! docker buildx ls &>/dev/null; then
    build_log_error "docker buildx not available"
    return 1
  fi
  
  # Check for any builder
  local builders
  builders=$(docker buildx ls 2>/dev/null | tail -n +2 | wc -l)
  
  if (( builders == 0 )); then
    build_log_warn "No docker buildx builders found, attempting to create default"
    if docker buildx create --use --driver docker-container &>/dev/null; then
      build_log_success "Created default docker buildx builder"
      return 0
    else
      build_log_error "Failed to create buildx builder"
      return 1
    fi
  fi
  
  build_log_success "Docker Buildx is available ($builders builder(s))"
  return 0
}

# Check Docker daemon build cache health
check_buildx_cache_health() {
  build_log_info "Checking Docker Buildx cache"
  
  if docker buildx du 2>/dev/null | head -n 5; then
    build_log_success "BuildX cache is accessible"
    return 0
  fi
  
  build_log_warn "BuildX cache check returned no data, attempting cleanup"
  return 1
}

# Unified health check function
check_docker_health() {
  build_log_info "=== Docker Build Health Check ==="
  
  local checks_passed=0
  local checks_total=0
  
  checks_total=$((checks_total + 1))
  if check_docker_daemon; then
    checks_passed=$((checks_passed + 1))
  fi
  
  checks_total=$((checks_total + 1))
  if check_buildx_builder; then
    checks_passed=$((checks_passed + 1))
  fi
  
  checks_total=$((checks_total + 1))
  if check_registry_health; then
    checks_passed=$((checks_passed + 1))
  fi
  
  checks_total=$((checks_total + 1))
  if check_buildx_cache_health; then
    checks_passed=$((checks_passed + 1))
  fi
  
  build_log_info "=== Health Check Results: $checks_passed/$checks_total ==="
  
  if (( checks_passed < checks_total )); then
    return 1
  fi
  return 0
}

# ============================================================================
# RECOVERY FUNCTIONS (DRY - composable recovery strategies)
# ============================================================================

# Clean buildx cache
clean_buildx_cache() {
  build_log_info "Cleaning Docker Buildx cache"
  
  if docker buildx prune --all --force &>/dev/null; then
    build_log_success "BuildX cache cleaned"
    return 0
  else
    build_log_warn "BuildX cache prune had issues but continuing"
    return 0
  fi
}

# Clean Docker system
clean_docker_system() {
  build_log_info "Cleaning unused Docker resources"
  
  docker system prune --force --volumes &>/dev/null || true
  docker image prune --force --all &>/dev/null || true
  
  build_log_success "Docker system cleaned"
}

# Print recovery instructions (action items)
print_recovery_instructions() {
  cat >&2 <<'EOF'

═══════════════════════════════════════════════════════════════════════════════
📋 DOCKER BUILD RECOVERY STEPS
═══════════════════════════════════════════════════════════════════════════════

The automatic build mitigation did not resolve the issue. Try these manual steps:

1️⃣  CLEAR DOCKER STATE
    docker system prune --force --all --volumes
    docker buildx prune --all --force
    docker ps -a | grep -E 'exit|dead' | awk '{print $1}' | xargs -r docker rm

2️⃣  VERIFY NETWORK CONNECTIVITY
    ping -c 1 8.8.8.8                    # Test internet
    curl -I https://deb.debian.org        # Test package mirror
    curl -I https://archive.ubuntu.com    # Alternative mirror

3️⃣  BUILD WITH LOCAL CACHE DISABLED
    docker buildx build --no-cache -f Dockerfile -t fluxibri-base .

4️⃣  BUILD FOR HOST PLATFORM ONLY (skip multi-arch)
    docker build -f Dockerfile -t fluxibri-base .

5️⃣  VERIFY BUILDX CONFIGURATION
    docker buildx ls
    docker buildx inspect --bootstrap   # Create/check builder

6️⃣  CHECK DOCKER DAEMON RESOURCES
    docker system df                    # Disk usage
    docker stats --no-stream            # Resource usage
    free -h                             # System memory

═══════════════════════════════════════════════════════════════════════════════
EOF
}

# ============================================================================
# MAIN BUILD RETRY FUNCTION (DRY - central retry orchestrator)
# ============================================================================

# Execute build with exponential backoff and automatic recovery
# Usage:
#   build_retry "docker buildx bake ..." \
#     --max-attempts 2 \
#     --initial-delay 5 \
#     --backoff-multiplier 2 \
#     --pre-check true \
#     --auto-recover true
#
build_retry() {
  local command="$1"
  shift || true
  
  # Parse options
  local max_attempts=2
  local initial_delay=5
  local backoff_multiplier=2
  local pre_check=true
  local auto_recover=true
  
  while [[ $# -gt 0 ]]; do
    case "$1" in
      --max-attempts)
        max_attempts="$2"
        shift 2
        ;;
      --initial-delay)
        initial_delay="$2"
        shift 2
        ;;
      --backoff-multiplier)
        backoff_multiplier="$2"
        shift 2
        ;;
      --pre-check)
        pre_check="$2"
        shift 2
        ;;
      --auto-recover)
        auto_recover="$2"
        shift 2
        ;;
      *)
        build_log_warn "Unknown option: $1"
        shift
        ;;
    esac
  done
  
  # Pre-flight checks
  if [[ "$pre_check" == "true" ]]; then
    if ! check_docker_health; then
      build_log_warn "Pre-flight health check failed, continuing anyway..."
    fi
  fi
  
  local attempt=1
  local current_delay=$initial_delay
  
  while (( attempt <= max_attempts )); do
    build_log_info "Attempt $attempt/$max_attempts: Running build command"
    build_log_debug "Command: $command"
    
    # Execute the build command
    if eval "$command"; then
      build_log_success "Build succeeded on attempt $attempt"
      return 0
    fi
    
    local exit_code=$?
    build_log_error "Build failed on attempt $attempt with exit code $exit_code"
    
    # Don't retry if this was the last attempt
    if (( attempt >= max_attempts )); then
      build_log_error "All $max_attempts attempts exhausted"
      print_recovery_instructions
      return 1
    fi
    
    # Automatic recovery before retry
    if [[ "$auto_recover" == "true" ]]; then
      build_log_info "Applying automatic recovery (attempt $((attempt + 1)) will follow)"
      clean_buildx_cache
      wait_for_registry_ready 10 1 || build_log_warn "Registry still not ready, retrying anyway"
    fi
    
    # Exponential backoff
    build_log_info "Waiting ${current_delay}s before retry..."
    sleep "$current_delay"
    current_delay=$((current_delay * backoff_multiplier))
    
    (( attempt++ ))
  done
  
  return 1
}

# ============================================================================
# EXPORT FOR USE IN OTHER SCRIPTS
# ============================================================================

export -f build_log_info build_log_success build_log_warn build_log_error build_log_debug
export -f check_docker_daemon check_registry_health wait_for_registry_ready check_buildx_builder check_buildx_cache_health
export -f check_docker_health
export -f clean_buildx_cache clean_docker_system print_recovery_instructions
export -f build_retry
