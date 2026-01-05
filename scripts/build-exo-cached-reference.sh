#!/bin/bash
# Quick reference for optimized Exo multi-arch builds
# Usage: source scripts/build-exo-cached-reference.sh

set -e

# Configuration
REGISTRY="192.168.1.12:5000"
BUILDER="secure-multiarch"
DOCKERFILE="Dockerfile.exo-cached"
IMAGE_TAG="cached"

echo "╔════════════════════════════════════════════════════════╗"
echo "║  Exo Cached Multi-Arch Build Reference               ║"
echo "╚════════════════════════════════════════════════════════╝"
echo ""

# Build command (with cache mounts)
build_cached() {
    LOG="/tmp/exo-build-cached-$(date +%s).log"
    
    docker buildx build \
        --builder "$BUILDER" \
        --platform linux/amd64,linux/arm64 \
        -t "$REGISTRY/exo:$IMAGE_TAG" \
        -t "$REGISTRY/exo:latest" \
        -f "$DOCKERFILE" \
        --push \
        . 2>&1 | tee "$LOG" &
    
    BUILD_PID=$!
    echo "✓ Build started (PID: $BUILD_PID)"
    echo "  Log: $LOG"
    echo ""
    echo "Monitor progress:"
    echo "  tail -f $LOG"
    echo "  watch -n 5 'wc -l < $LOG && tail -10 $LOG'"
}

# Check cache effectiveness
check_cache() {
    echo "Checking BuildKit cache status..."
    docker buildx du --verbose || echo "  Cache info not available"
    echo ""
    echo "Recent build logs:"
    ls -lht /tmp/exo-build-cached-*.log 2>/dev/null | head -5 || echo "  No logs found"
}

# Expected build times
show_benchmarks() {
    cat << 'EOF'
Expected Build Times (Dockerfile.exo-cached):
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
Platform    Cold Build    Cached Rebuild    Cache Hit
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
ARM64       5-8 min       5-10 sec          95%+ (tiny deps only)
AMD64       8-12 min      30-60 sec         90%+ (CUDA cached)
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━

Cache Savings:
  - torch: 899.8 MB (saved between builds)
  - CUDA libs: ~3 GB total (nvidia_cublas, cudnn, etc.)
  - Total pip cache: ~4 GB across all packages

Layer Structure:
  1. System deps (apt-get)        → Rarely changes
  2. Git clone exo                → Changes on upstream update
  3. Upgrade pip                  → Cached separately
  4. Heavy deps (torch, CUDA)     → Largest cache benefit
  5. Light deps (tinygrad, etc.)  → Fast even without cache
EOF
}

# If script is sourced, just define functions
# If executed, show menu
if [[ "${BASH_SOURCE[0]}" == "${0}" ]]; then
    echo "Choose an action:"
    echo "  1) Build with cache (recommended)"
    echo "  2) Check cache status"
    echo "  3) Show build benchmarks"
    echo ""
    read -p "Enter choice [1-3]: " -n 1 -r
    echo ""
    
    case $REPLY in
        1) build_cached ;;
        2) check_cache ;;
        3) show_benchmarks ;;
        *) echo "Invalid choice" ;;
    esac
fi
