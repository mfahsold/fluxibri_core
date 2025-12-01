#!/bin/bash
set -e

# 1. Build the image (only if changed)
echo "🏗️  Building Media Worker (Video Editor)..."
docker build -t fluxibri-media-worker:latest cmd/media-worker/

# 2. Run the container
# We mount the local 'gallery_data' directory to '/data' in the container.
# We use host.docker.internal to allow access to Ollama running on the host/other containers.
echo "🎬  Starting Video Editor..."
echo "    Input:  gallery_data/input"
echo "    Output: gallery_data/output"

docker run --rm -it \
  --add-host=host.docker.internal:host-gateway \
  -v "$(pwd)/gallery_data:/data" \
  -e CUT_STYLE="${CUT_STYLE:-dynamic}" \
  -e ENABLE_AI_FILTER="${ENABLE_AI_FILTER:-false}" \
  -e OLLAMA_HOST="${OLLAMA_HOST:-http://host.docker.internal:11434}" \
  fluxibri-media-worker:latest
