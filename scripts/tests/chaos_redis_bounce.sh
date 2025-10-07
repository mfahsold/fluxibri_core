#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2025 The Fluxibri Authors
# SPDX-License-Identifier: AGPL-3.0-or-later

set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
COMPOSE_FILE="${ROOT}/deploy/compose/docker-compose.yml"

timestamp() {
    date -u +"%Y-%m-%dT%H:%M:%SZ"
}

log() {
    printf '[chaos] %s %s\n' "$(timestamp)" "$*"
}

log "Simulating Redis restart via docker compose."
log "Compose file: ${COMPOSE_FILE}"

if ! command -v docker >/dev/null 2>&1; then
    log "docker not available; cannot inject chaos event."
    exit 1
fi

log "Stopping redis container..."
docker compose -f "${COMPOSE_FILE}" stop redis

SLEEP_SECONDS="${FLUXIBRI_TEST_CHAOS_SLEEP:-5}"
log "Waiting ${SLEEP_SECONDS}s before restart..."
sleep "${SLEEP_SECONDS}"

log "Starting redis container..."
docker compose -f "${COMPOSE_FILE}" start redis

log "Chaos injection complete."
