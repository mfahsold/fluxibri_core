#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2025 The Fluxibri Authors
#
# SPDX-License-Identifier: AGPL-3.0-or-later
#
# Viper configuration bridge for shell scripts
# Provides cached access to Viper config values from bash
#
# Usage:
#   source scripts/quickstart/viper_bridge.sh
#   registry=$(qs_viper_get REGISTRY)
#   redis_host=$(qs_viper_get REDIS_HOST)

# Cache file for config values (expires every 60 seconds)
QS_VIPER_CACHE_FILE="${QS_VIPER_CACHE_FILE:-${TMPDIR:-/tmp}/fluxibri_viper_cache_$$}"
QS_VIPER_CACHE_TTL="${QS_VIPER_CACHE_TTL:-60}"

# Get config value from Viper (with caching)
# Usage: qs_viper_get KEY [default_value]
qs_viper_get() {
  local key="$1"
  local default="${2:-}"
  local cache_key="VIPER_${key}"
  
  # Check cache first
  if [[ -f "$QS_VIPER_CACHE_FILE" ]]; then
    local cache_age
    cache_age=$(( $(date +%s) - $(stat -c %Y "$QS_VIPER_CACHE_FILE" 2>/dev/null || echo 0) ))
    
    if (( cache_age < QS_VIPER_CACHE_TTL )); then
      # Cache still valid
      if value=$(grep "^${cache_key}=" "$QS_VIPER_CACHE_FILE" 2>/dev/null | cut -d= -f2-); then
        if [[ -n "$value" ]]; then
          printf '%s' "$value"
          return 0
        fi
      fi
    fi
  fi
  
  # Cache miss or expired - query Viper
  local go_bin
  go_bin="$(qs_go_bin 2>/dev/null || command -v go)"
  
  if [[ -z "$go_bin" ]]; then
    # Fallback to default if Go not available
    printf '%s' "$default"
    return 0
  fi
  
  local value
  if value=$("$go_bin" run ./cmd/tools/config_helper get "$key" 2>/dev/null); then
    if [[ -z "$value" && -n "$default" ]]; then
      value="$default"
    fi
    
    # Update cache
    mkdir -p "$(dirname "$QS_VIPER_CACHE_FILE")"
    {
      # Keep other keys if cache exists
      if [[ -f "$QS_VIPER_CACHE_FILE" ]]; then
        grep -v "^${cache_key}=" "$QS_VIPER_CACHE_FILE" 2>/dev/null || true
      fi
      printf '%s=%s\n' "$cache_key" "$value"
    } > "${QS_VIPER_CACHE_FILE}.tmp"
    mv "${QS_VIPER_CACHE_FILE}.tmp" "$QS_VIPER_CACHE_FILE"
    
    printf '%s' "$value"
  else
    # Query failed, use default
    printf '%s' "$default"
  fi
}

# Specialized getters with sensible defaults

qs_viper_registry() {
  qs_viper_get "REGISTRY" "localhost:5000"
}

qs_viper_redis_host() {
  qs_viper_get "REDIS_HOST" "localhost"
}

qs_viper_redis_port() {
  qs_viper_get "REDIS_PORT" "6379"
}

qs_viper_redis_addr() {
  local host port
  host=$(qs_viper_redis_host)
  port=$(qs_viper_redis_port)
  printf '%s:%s' "$host" "$port"
}

qs_viper_orchestrator_port() {
  qs_viper_get "ORCHESTRATOR_GRPC_PORT" "9000"
}

qs_viper_retriever_port() {
  qs_viper_get "RETRIEVER_GRPC_PORT" "9001"
}

qs_viper_api_port() {
  qs_viper_get "API_SERVER_PORT" "8100"
}

# Prefetch common config values to warm cache (saves time on subsequent calls)
# Usage: qs_viper_prefetch  (run once at start of quickstart)
qs_viper_prefetch() {
  # Pre-load most commonly used config values in parallel
  # Each call takes ~0.5s uncached, but parallel execution completes in ~0.5s total
  # Subsequent calls use cache (~0.001s) for dramatic speedup
  
  # Run all queries in background
  qs_viper_get "REGISTRY" "localhost:5000" >/dev/null 2>&1 &
  qs_viper_get "REDIS_HOST" "localhost" >/dev/null 2>&1 &
  qs_viper_get "REDIS_PORT" "6379" >/dev/null 2>&1 &
  qs_viper_get "ORCHESTRATOR_GRPC_PORT" "9000" >/dev/null 2>&1 &
  qs_viper_get "RETRIEVER_GRPC_PORT" "9001" >/dev/null 2>&1 &
  qs_viper_get "API_SERVER_PORT" "8100" >/dev/null 2>&1 &
  
  # Wait for all background jobs to complete
  wait
  
  # Cache now contains all common values - subsequent calls are instant
}

# Clear cache (useful after config changes)
qs_viper_clear_cache() {
  rm -f "$QS_VIPER_CACHE_FILE" 2>/dev/null || true
}

# Cleanup trap (remove cache on shell exit)
trap 'qs_viper_clear_cache' EXIT
