#!/usr/bin/env bash
# Deploy a single service with proper cache invalidation
# Usage: ./scripts/deploy_service.sh SERVICE [COMPOSE_FILE]
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/.." && pwd)"

# shellcheck disable=SC1091
source "$script_dir/quickstart/common.sh"

service="${1:-}"
compose_file="${2:-deploy/compose/simple-compose.yml}"

if [[ -z "$service" ]]; then
  cat <<'EOF'
Usage: deploy_service.sh SERVICE [COMPOSE_FILE]

Deploy a single service with proper Docker cache invalidation.

Examples:
  ./scripts/deploy_service.sh orchestrator
  ./scripts/deploy_service.sh api_server deploy/compose/docker-compose.yml

Supported services:
  orchestrator, api_server, retriever, latentreasoner,
  worker_small, worker_micro, worker_big, context_builder, energy_manager
EOF
  exit 1
fi

cd "$repo_root"

# Get current git hash for TAG
TAG=$(git rev-parse --short HEAD 2>/dev/null || echo "unknown")
if [[ "$TAG" == "unknown" ]]; then
  flux_die "Could not determine git commit hash"
fi

REGISTRY="${REGISTRY:-localhost:5000}"

flux_log_info "🔄 Deploying ${service}:${TAG}..."

# 1. Rebuild with no cache to ensure latest code
# Pass TAG as environment variable to docker buildx bake
flux_run_step "Building ${service} (no cache)" \
  env TAG="$TAG" docker buildx bake "$service" --no-cache --push

# 2. Verify image exists in registry
flux_log_info "Verifying image in registry..."
tags_json=$(curl -sf "http://${REGISTRY}/v2/fluxibri-${service}/tags/list" || echo "{}")
if ! echo "$tags_json" | grep -q "\"${TAG}\""; then
  flux_log_error "Image fluxibri-${service}:${TAG} not found in registry!"
  flux_log_error "Available tags: $(echo "$tags_json" | jq -r '.tags | join(", ")' 2>/dev/null || echo 'unknown')"
  exit 1
fi

# 3. Pull the explicit tag to ensure Docker daemon has latest
flux_run_step "Pulling ${service}:${TAG} from registry" \
  docker pull "${REGISTRY}/fluxibri-${service}:${TAG}"

# 4. Restart the service with force-recreate, passing TAG via environment
# Do NOT write TAG to .env.local - that defeats dynamic git hash tracking!
flux_run_step "Restarting ${service} container" \
  env TAG="$TAG" docker compose -f "$compose_file" up -d --force-recreate "$service"

# 6. Verify it started
flux_log_info "Waiting for container to start..."
sleep 2

container_name="compose-${service}-1"
if ! docker ps --format '{{.Names}}' | grep -q "^${container_name}$"; then
  flux_log_error "❌ Service failed to start!"
  flux_log_error "Container logs (last 50 lines):"
  docker logs "$container_name" --tail 50 2>&1 || true
  exit 1
fi

# 7. Show container info
container_created=$(docker inspect "$container_name" --format '{{.Created}}' 2>/dev/null || echo "unknown")
image_tag=$(docker inspect "$container_name" --format '{{.Config.Image}}' 2>/dev/null || echo "unknown")

flux_log_success "✅ ${service} deployed successfully!"
flux_log_info "Container: $container_name"
flux_log_info "Image: $image_tag"
flux_log_info "Created: $container_created"
flux_log_info ""
flux_log_info "View logs: docker logs -f $container_name"
flux_log_info "Check health: docker inspect $container_name | jq '.[0].State.Health'"
