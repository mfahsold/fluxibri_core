#!/bin/bash
set -e

# Preload Models for Exo
# Usage: ./preload_models.sh

EXO_API_URL="http://exo-api.kubeai-system.svc.cluster.local:80/v1/chat/completions"

# Models
SMALL_MODEL="llama-3.2-1b"
MEDIUM_MODEL="llama-3.1-8b"
BIG_MODEL="llama-3.3-70b" # Distributed

echo "Triggering download for models..."

function trigger_download() {
    MODEL=$1
    echo "Requesting $MODEL..."
    # We send a dummy request with max_tokens=1 to trigger the download/load
    curl -s -X POST $EXO_API_URL \
      -H "Content-Type: application/json" \
      -d "{
        \"model\": \"$MODEL\",
        \"messages\": [{\"role\": \"user\", \"content\": \"ping\"}],
        \"max_tokens\": 1
      }" > /dev/null
    echo "Triggered $MODEL."
}

trigger_download $SMALL_MODEL
trigger_download $MEDIUM_MODEL
trigger_download $BIG_MODEL

echo "All models triggered. Check Exo logs for download progress."
