#!/usr/bin/env bash
set -euo pipefail

cd "$(git rev-parse --show-toplevel)/deploy/compose"

echo "👉 Active Docker-Compose profiles:"
docker compose config --profiles || true

echo "👉 Active services:"
docker compose config --services || true

export COMPOSE_PROFILES=${COMPOSE_PROFILES:-base,dev}

echo "🔄 Restarting containers..."
docker compose down --remove-orphans

docker compose up -d
