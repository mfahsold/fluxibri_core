#!/bin/bash
# Start AMD64 exo build in background

set -e

cd /home/codeai/fluxibri_core

echo "Starting AMD64 exo build (background)..."
echo "Log file: /tmp/exo-build-amd64-final.log"

# Start build in background
docker buildx build \
  --platform linux/amd64 \
  --builder default \
  -t 192.168.1.12:5000/exo:latest-amd64 \
  -f Dockerfile.exo-cached \
  --push \
  . > /tmp/exo-build-amd64-final.log 2>&1 &

BUILD_PID=$!
echo "Build PID: $BUILD_PID"
echo "$BUILD_PID" > /tmp/amd64-build.pid

# Print status
sleep 3
echo ""
echo "=== Build Status ==="
if ps -p $BUILD_PID > /dev/null; then
    echo "✓ Build running (PID $BUILD_PID)"
    echo ""
    echo "Recent log lines:"
    tail -5 /tmp/exo-build-amd64-final.log
else
    echo "✗ Build failed to start"
    exit 1
fi

echo ""
echo "To monitor progress:"
echo "  tail -f /tmp/exo-build-amd64-final.log"
echo ""
echo "To wait for completion:"
echo "  wait $BUILD_PID && echo 'Build complete!'"
