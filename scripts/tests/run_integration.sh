#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2025 The Fluxibri Authors
# SPDX-License-Identifier: AGPL-3.0-or-later

set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
LOG_DIR="${ROOT}/logs"
mkdir -p "${LOG_DIR}"
LOG_FILE="${FLUXIBRI_TEST_INTEGRATION_LOG:-${LOG_DIR}/integration_$(date +%Y%m%d-%H%M%S).log}"
KEEP_STACK="${FLUXIBRI_TEST_KEEP_STACK:-0}"
STACK_STARTED=0

timestamp() {
    date -u +"%Y-%m-%dT%H:%M:%SZ"
}

log() {
    printf '[integration] %s %s\n' "$(timestamp)" "$*" | tee -a "${LOG_FILE}"
}

teardown() {
    if [[ "${STACK_STARTED}" -ne 1 ]]; then
        return
    fi
    if [[ "${KEEP_STACK}" == "1" ]]; then
        log "Skipping stack shutdown (FLUXIBRI_TEST_KEEP_STACK=1)."
        return
    fi
    log "Stopping stack via './fluxibri down'..."
    if ! "${ROOT}/fluxibri" down >>"${LOG_FILE}" 2>&1; then
        log "Warning: failed to stop stack cleanly."
    fi
}

trap teardown EXIT

log "Using log file ${LOG_FILE}"

if [[ ! -x "${ROOT}/fluxibri" ]]; then
    log "fluxibri binary not found (expected at ${ROOT}/fluxibri)."
    log "Run 'make fluxibri' before invoking the integration harness."
    exit 1
fi

if [[ "${FLUXIBRI_TEST_SKIP_UP:-0}" != "1" ]]; then
    log "Launching stack via './fluxibri up --non-interactive --quick'..."
    if ! "${ROOT}/fluxibri" up --non-interactive --quick --verbose >>"${LOG_FILE}" 2>&1; then
        log "Stack startup failed; see ${LOG_FILE} for details."
        exit 1
    fi
    STACK_STARTED=1
else
    log "Skipping stack launch because FLUXIBRI_TEST_SKIP_UP=1."
fi

# Wait for API availability (default port 8100)
API_PORT="${API_PORT:-8100}"
MAX_WAIT="${FLUXIBRI_TEST_API_TIMEOUT:-90}"
log "Waiting for API server on http://localhost:${API_PORT} (timeout ${MAX_WAIT}s)..."
for ((i=0; i<MAX_WAIT; i++)); do
    if curl -sf "http://localhost:${API_PORT}/v1/chat/completions" \
        -H "Content-Type: application/json" \
        -d '{"model":"default","messages":[{"role":"user","content":"status probe"}],"max_tokens":1,"temperature":0.0}' \
        >>"${LOG_FILE}" 2>&1; then
        log "API responded successfully."
        break
    fi
    sleep 1
done

if (( i == MAX_WAIT )); then
    log "API did not become ready within ${MAX_WAIT}s."
    exit 1
fi

if [[ -n "${FLUXIBRI_TEST_CHAOS:-}" ]]; then
    log "Chaos scenario requested: ${FLUXIBRI_TEST_CHAOS}"
    case "${FLUXIBRI_TEST_CHAOS}" in
        redis-bounce)
            if ! "${ROOT}/scripts/tests/chaos_redis_bounce.sh" >>"${LOG_FILE}" 2>&1; then
                log "Chaos injection failed."
                exit 1
            fi
            ;;
        none|"")
            log "Chaos scenario set to 'none'; skipping injection."
            ;;
        *)
            log "Unknown chaos scenario '${FLUXIBRI_TEST_CHAOS}' (supported: redis-bounce)."
            exit 1
            ;;
    esac
fi

log "Running Go integration tests..."
GO_TEST_FLAGS="${GO_TEST_FLAGS:-}"
GO_TEST_PACKAGES="${GO_TEST_PACKAGES:-./tests/...}"

if ! (cd "${ROOT}" && CGO_ENABLED=1 NO_DOTENV=1 go test ${GO_TEST_FLAGS} -tags "integration" ${GO_TEST_PACKAGES}) | tee -a "${LOG_FILE}"; then
    log "Go integration tests failed."
    exit 1
fi

log "Integration harness completed successfully."
