#!/usr/bin/env bash
# Emergency local build - works without Docker Hub access
# Builds Go binaries on host, packages into minimal containers

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

echo "🔨 Emergency Local Build (Docker Hub offline workaround)"
echo "Building all services locally and packaging into containers..."
echo "Project root: $PROJECT_ROOT"
echo ""

cd "$PROJECT_ROOT"

# Services to build
SERVICES=(
  "orchestrator"
  "retriever"
  "api_server"
  "latentreasoner"
)

cd "$PROJECT_ROOT"

# Build each service on host
mkdir -p build/local

for svc in "${SERVICES[@]}"; do
  echo "▶ Building $svc..."
  
  CGO_ENABLED=0 go build \
    -tags netgo \
    -ldflags="-s -w -extldflags=-static" \
    -o "build/local/$svc" \
    "./cmd/$svc"
  
  echo "  ✓ Binary: build/local/$svc ($(du -h "build/local/$svc" | cut -f1))"
done

echo ""
echo "▶ Creating minimal Dockerfiles..."

# Create temporary minimal Dockerfiles that use what we have
for svc in "${SERVICES[@]}"; do
  cat > "$PROJECT_ROOT/build/local/Dockerfile.$svc" <<EOF
# Minimal container using cached distroless image
FROM gcr.io/distroless/base-debian12

COPY build/local/$svc /app/$svc

USER nonroot:nonroot
WORKDIR /app

ENTRYPOINT ["/app/$svc"]
EOF
done

echo ""
echo "▶ Building container images..."

for svc in "${SERVICES[@]}"; do
  echo "  Building fluxibri-$svc..."
  
  docker build \
    -f "$PROJECT_ROOT/build/local/Dockerfile.$svc" \
    -t "localhost:5000/fluxibri-$svc:local" \
    -t "localhost:5000/fluxibri-$svc:latest" \
    "$PROJECT_ROOT"
  
  docker push "localhost:5000/fluxibri-$svc:local"
  docker push "localhost:5000/fluxibri-$svc:latest"
  
  echo "  ✓ localhost:5000/fluxibri-$svc:latest"
done

echo ""
echo "✅ All services built and pushed to local registry!"
echo ""
echo "Next steps:"
echo "  1. Start the stack: ./fluxibri up --quick"
echo "  2. Check status: docker ps"
echo "  3. View logs: docker logs compose-orchestrator-1"
