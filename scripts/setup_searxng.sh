#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2025 The Fluxibri Authors
# SPDX-License-Identifier: AGPL-3.0-or-later

# Setup local SearxNG instance for web research

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
COMPOSE_FILE="${PROJECT_ROOT}/deploy/compose/searxng.yml"

echo "=== Setting up local SearxNG instance ==="
echo ""

# Create network if it doesn't exist
if ! docker network inspect fluxibri_network >/dev/null 2>&1; then
    echo "Creating fluxibri_network..."
    docker network create fluxibri_network
fi

# Start SearxNG
echo "Starting SearxNG container..."
docker compose -f "${COMPOSE_FILE}" up -d

# Wait for SearxNG to be ready
echo "Waiting for SearxNG to be ready..."
MAX_WAIT=30
COUNTER=0
until curl -s http://localhost:8888 >/dev/null 2>&1 || [ $COUNTER -eq $MAX_WAIT ]; do
    printf "."
    sleep 1
    ((COUNTER++))
done
echo ""

if [ $COUNTER -eq $MAX_WAIT ]; then
    echo "⚠️  SearxNG did not start within ${MAX_WAIT} seconds"
    echo "Check logs: docker logs fluxibri_searxng"
    exit 1
fi

echo "✅ SearxNG is running at http://localhost:8888"
echo ""
echo "To test it:"
echo "  curl 'http://localhost:8888?q=test&format=json'"
echo ""
echo "To use in Fluxibri, ensure your .env.local has:"
echo "  SEARXNG_ENDPOINT=\"http://localhost:8888\""
echo ""
echo "Test web research:"
echo "  ./fluxibri tools web-research --query 'Eiffel Tower' --dry-run=false"
