#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"

cd "$(flux_repo_root)/deploy/compose"

flux_log_info "Active Docker-Compose profiles"
docker compose config --profiles || true

flux_log_info "Active services"
docker compose config --services || true

export COMPOSE_PROFILES=${COMPOSE_PROFILES:-base,dev}

flux_log_info "Restarting containers..."
docker compose down --remove-orphans

docker compose up -d
