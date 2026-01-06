#!/bin/bash
# Build exo AMD64 image with Python 3.13 and manual dependencies (no pyo3)
# Run this on an AMD64 node

set -e

echo "=== Building exo for AMD64 ==="
echo "Time: $(date)"

cd /home/codeai/fluxibri_core

# Build for AMD64
docker buildx build \
  --platform linux/amd64 \
  --builder distributed \
  -t 192.168.1.12:5000/exo:latest \
  -f Dockerfile.exo-cached \
  --load \
  . 2>&1 | tee /tmp/exo-build-amd64-py313.log

echo "=== Pushing to registry ==="
docker push 192.168.1.12:5000/exo:latest

echo "=== Build complete ==="
docker images | grep "192.168.1.12:5000/exo"

echo "✓ AMD64 build and push successful!"
