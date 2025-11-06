#!/usr/bin/env bash
# Wait for Docker Hub to become available and automatically re-run quickstart
# Usage: ./scripts/wait_for_dockerhub.sh [--auto-build]

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

AUTO_BUILD=false
if [[ "${1:-}" == "--auto-build" ]]; then
  AUTO_BUILD=true
fi

echo "🔍 Checking Docker Hub availability..."

check_dockerhub() {
  local test_image="python:3.13-slim"
  docker pull "$test_image" >/dev/null 2>&1
  return $?
}

if check_dockerhub; then
  echo "✅ Docker Hub is online!"
  if [[ "$AUTO_BUILD" == "true" ]]; then
    echo "▶ Starting quickstart build..."
    exec "$PROJECT_ROOT/scripts/bootstrap/quickstart.sh" --force-build --prebuild-all
  else
    echo ""
    echo "To build now, run:"
    echo "  ./scripts/bootstrap/quickstart.sh --force-build --prebuild-all"
  fi
  exit 0
fi

echo "⏳ Docker Hub is currently unavailable (HTTP 503)"
echo "   Monitoring every 60 seconds... (Ctrl+C to cancel)"
echo ""

attempt=1
while true; do
  sleep 60
  echo "[$(date +'%Y-%m-%d %H:%M:%S')] Attempt $attempt: Checking Docker Hub..."
  
  if check_dockerhub; then
    echo ""
    echo "✅ Docker Hub is back online!"
    
    if [[ "$AUTO_BUILD" == "true" ]]; then
      echo "▶ Starting quickstart build automatically..."
      exec "$PROJECT_ROOT/scripts/bootstrap/quickstart.sh" --force-build --prebuild-all
    else
      echo ""
      echo "To build now, run:"
      echo "  ./scripts/bootstrap/quickstart.sh --force-build --prebuild-all"
      exit 0
    fi
  fi
  
  ((attempt++))
done
