#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2025 The Fluxibri Authors
#
# SPDX-License-Identifier: AGPL-3.0-or-later
#
# Unified deployment module for Fluxibri services.
# Consolidates logic from quickstart.sh, deploy_service.sh, and TUI.
#
# Usage:
#   deploy.sh stack                    # Deploy entire stack (via compose)
#   deploy.sh service SERVICENAME      # Deploy single service with cache invalidation
#   deploy.sh verify SERVICENAME [TAG] # Verify service is running with correct image
#
# Design principles (DRY, KISS):
# - Single source of truth for TAG resolution
# - Reusable verification logic
# - Clear separation: build vs deploy vs verify
# - No duplication with quickstart.sh phases

set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/../.." && pwd)"

# shellcheck disable=SC1091
source "$script_dir/common.sh"
# shellcheck disable=SC1091
source "$script_dir/viper_bridge.sh"

# Guard for optional debug logging (common.sh may not have flux_log_debug)
if ! command -v flux_log_debug >/dev/null 2>&1; then
  flux_log_debug() {
    # Silent debug logging when function not available
    return 0
  }
fi

# ============================================================================
# Core deployment functions
# ============================================================================

# Get current git hash for TAG (single source of truth)
deploy_get_tag() {
  local tag
  # 1. Check environment override
  if [[ -n "${TAG:-}" ]] && [[ "$TAG" != "auto" ]] && [[ "$TAG" != "latest" ]]; then
    echo "$TAG"
    return 0
  fi
  
  # 2. Derive from git
  tag=$(git -C "$repo_root" rev-parse --short HEAD 2>/dev/null || echo "")
  if [[ -n "$tag" ]]; then
    echo "$tag"
    return 0
  fi
  
  # 3. Fallback (should never happen)
  flux_log_warn "Could not determine git hash, using 'unknown'"
  echo "unknown"
}

# Verify image exists in registry
deploy_verify_registry() {
  local service="$1"
  local tag="$2"
  # Get registry from Viper configuration (no hardcoded localhost:5000)
  local registry
  registry="$(qs_viper_registry)"
  
  flux_log_debug "Verifying ${service}:${tag} in registry ${registry}..."
  
  local tags_json
  tags_json=$(curl -sf "http://${registry}/v2/fluxibri-${service}/tags/list" 2>/dev/null || echo "{}")
  
  if ! echo "$tags_json" | grep -q "\"${tag}\""; then
    flux_log_error "Image fluxibri-${service}:${tag} not found in registry!"
    local available
    available=$(echo "$tags_json" | jq -r '.tags | join(", ")' 2>/dev/null || echo 'unknown')
    flux_log_error "Available tags: $available"
    return 1
  fi
  
  flux_log_debug "✓ Image verified in registry"
  return 0
}

# Verify container is running with correct image
deploy_verify_container() {
  local service="$1"
  local expected_tag="$2"
  local container_name="compose-${service}-1"
  
  flux_log_debug "Verifying container ${container_name}..."
  
  # Check if container exists and is running
  if ! docker ps --format '{{.Names}}' | grep -q "^${container_name}$"; then
    flux_log_error "Container ${container_name} is not running"
    
    # Try to get logs if container exists (even if stopped)
    if docker ps -a --format '{{.Names}}' | grep -q "^${container_name}$"; then
      flux_log_error "Container logs (last 50 lines):"
      docker logs "$container_name" --tail 50 2>&1 || true
    fi
    return 1
  fi
  
  # Verify image tag
  local actual_image
  actual_image=$(docker inspect "$container_name" --format '{{.Config.Image}}' 2>/dev/null || echo "unknown")
  
  if [[ "$actual_image" != *":${expected_tag}" ]]; then
    flux_log_warn "Container running unexpected image: $actual_image (expected tag: $expected_tag)"
  fi
  
  flux_log_debug "✓ Container verified: $actual_image"
  return 0
}

# Show container info (for success messages)
deploy_show_info() {
  local service="$1"
  local container_name="compose-${service}-1"
  
  local created image_tag health
  created=$(docker inspect "$container_name" --format '{{.Created}}' 2>/dev/null || echo "unknown")
  image_tag=$(docker inspect "$container_name" --format '{{.Config.Image}}' 2>/dev/null || echo "unknown")
  health=$(docker inspect "$container_name" --format '{{.State.Health.Status}}' 2>/dev/null || echo "no health check")
  
  flux_log_success "✅ ${service} deployed successfully!"
  flux_log_info "Container: $container_name"
  flux_log_info "Image: $image_tag"
  flux_log_info "Created: $created"
  flux_log_info "Health: $health"
  flux_log_info ""
  flux_log_info "View logs: docker logs -f $container_name"
  flux_log_info "Check health: docker inspect $container_name | jq '.[0].State.Health'"
}

# ============================================================================
# Command implementations
# ============================================================================

# Deploy entire stack via docker compose
deploy_stack() {
  local compose_file="${1:-deploy/compose/simple-compose.yml}"
  local compose_env="${COMPOSE_ENV:-.env}"
  local override_file="${COMPOSE_OVERRIDE:-deploy/compose/override.yml}"
  
  cd "$repo_root"
  
  # Get TAG (don't write to .env.local!)
  local tag
  tag=$(deploy_get_tag)
  export TAG="$tag"
  # Get REGISTRY from Viper configuration
  export REGISTRY
  REGISTRY="$(qs_viper_registry)"
  
  flux_log_info "🚀 Deploying stack with TAG=${tag} on registry ${REGISTRY}..."
  
  # Update compose file service images if yq available (optional optimization)
  if command -v yq >/dev/null 2>&1; then
    flux_log_debug "Updating service image tags in compose file..."
    yq eval ".services |= with_entries(.value.image = \"${REGISTRY}/fluxibri-\(.key):${TAG}\")" \
      -i "$compose_file" || flux_log_warn "yq update failed, continuing..."
  fi
  
  # Start the stack
  local compose_flags="${COMPOSE_UP_FLAGS:---detach}"
  local compose_cmd=(docker compose --env-file "$compose_env" -f "$compose_file")
  
  # Add override file if it exists
  if [[ -f "$override_file" ]]; then
    compose_cmd+=(-f "$override_file")
  fi
  
  compose_cmd+=(up $compose_flags)
  
  flux_log_info "Running: ${compose_cmd[*]}"
  "${compose_cmd[@]}"
  
  flux_log_success "✅ Stack deployed successfully"
  flux_log_info ""
  flux_log_info "View status: docker compose -f $compose_file ps"
  flux_log_info "View logs: docker compose -f $compose_file logs -f"
}

# Deploy single service with cache invalidation
deploy_service() {
  local service="${1:-}"
  local compose_file="${2:-deploy/compose/simple-compose.yml}"
  
  if [[ -z "$service" ]]; then
    flux_log_error "Service name required"
    return 1
  fi
  
  cd "$repo_root"
  
  # Get TAG and REGISTRY from Viper
  local tag registry
  tag=$(deploy_get_tag)
  registry="$(qs_viper_registry)"
  export TAG="$tag"
  export REGISTRY="$registry"
  
  flux_log_info "🔄 Deploying ${service}:${tag} to ${registry}..."
  
  # 1. Rebuild with no cache (ensures latest code)
  flux_run_step "Building ${service} (no cache)" \
    env TAG="$tag" docker buildx bake "$service" --no-cache --push
  
  # 2. Verify image in registry
  deploy_verify_registry "$service" "$tag"
  
  # 3. Pull explicit tag to Docker daemon
  flux_run_step "Pulling ${service}:${tag} from registry" \
    docker pull "${registry}/fluxibri-${service}:${tag}"
  
  # 4. Restart service with force-recreate
  flux_run_step "Restarting ${service} container" \
    env TAG="$tag" docker compose -f "$compose_file" up -d --force-recreate "$service"
  
  # 5. Verify container started
  flux_log_info "Waiting for container to start..."
  sleep 2
  deploy_verify_container "$service" "$tag"
  
  # 6. Show info
  deploy_show_info "$service"
}

# Verify service deployment
verify_service() {
  local service="${1:-}"
  local expected_tag="${2:-}"
  
  if [[ -z "$service" ]]; then
    flux_log_error "Service name required"
    return 1
  fi
  
  # Get expected tag if not provided
  if [[ -z "$expected_tag" ]]; then
    expected_tag=$(deploy_get_tag)
  fi
  
  flux_log_info "Verifying ${service}:${expected_tag}..."
  
  # Check registry
  if ! deploy_verify_registry "$service" "$expected_tag"; then
    return 1
  fi
  
  # Check container
  if ! deploy_verify_container "$service" "$expected_tag"; then
    return 1
  fi
  
  flux_log_success "✅ ${service} verified successfully"
  return 0
}

# ============================================================================
# CLI
# ============================================================================

show_usage() {
  cat <<'EOF'
Usage: deploy.sh COMMAND [ARGS...]

Unified deployment module for Fluxibri services.

Commands:
  stack [COMPOSE_FILE]           Deploy entire stack via docker compose
                                 Default: deploy/compose/simple-compose.yml
                                 
  service SERVICE [COMPOSE_FILE] Deploy single service with cache invalidation
                                 Rebuilds image, verifies registry, restarts container
                                 
  verify SERVICE [TAG]           Verify service is running with correct image
                                 Default TAG: current git hash
                                 
Examples:
  # Deploy entire stack
  ./scripts/quickstart/deploy.sh stack
  
  # Deploy single service
  ./scripts/quickstart/deploy.sh service orchestrator
  
  # Deploy with custom compose file
  ./scripts/quickstart/deploy.sh service api_server deploy/compose/docker-compose.yml
  
  # Verify deployment
  ./scripts/quickstart/deploy.sh verify orchestrator
  ./scripts/quickstart/deploy.sh verify orchestrator 187ba939

Environment variables:
  TAG                Override git hash (default: auto-detect from git)
  REGISTRY           Docker registry (default: localhost:5000)
  COMPOSE_ENV        Env file for compose (default: .env)
  COMPOSE_OVERRIDE   Override file for compose (default: deploy/compose/override.yml)
  COMPOSE_UP_FLAGS   Flags for 'compose up' (default: --detach)

Supported services:
  orchestrator, api_server, retriever, latentreasoner,
  worker_small, worker_micro, worker_big, worker_pico,
  context_builder, energy_manager, embed_server
EOF
}

main() {
  local command="${1:-}"
  
  case "$command" in
    stack)
      shift
      deploy_stack "$@"
      ;;
    service)
      shift
      deploy_service "$@"
      ;;
    verify)
      shift
      verify_service "$@"
      ;;
    -h|--help|help|"")
      show_usage
      exit 0
      ;;
    *)
      flux_log_error "Unknown command: $command"
      echo ""
      show_usage
      exit 1
      ;;
  esac
}

main "$@"
