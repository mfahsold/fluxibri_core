#!/usr/bin/env bash
# redis_helpers.sh - common Redis container utilities
set -euo pipefail

redis_container_name() {
  echo "${REDIS_CONTAINER_NAME:-redis-stack}"
}
