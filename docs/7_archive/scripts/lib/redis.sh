#!/usr/bin/env bash
# Compatibility shim for Redis-related script helpers.

set -euo pipefail

redis_container_name() {
    echo "${FLUX_REDIS_CONTAINER_NAME:-redis-stack}"
}

redis_healthcheck_cmd() {
    echo "${FLUX_REDIS_HEALTHCHECK_CMD:-redis-cli ping}"
}
