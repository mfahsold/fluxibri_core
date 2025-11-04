#!/bin/bash
# SPDX-FileCopyrightText: 2025 The Fluxibri Authors
# SPDX-License-Identifier: AGPL-3.0-or-later
#
# Open WebUI Initialization Script
# Automatically configures Open WebUI with optimal settings for Fluxibri

set -euo pipefail

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Configuration
OPEN_WEBUI_URL="${OPEN_WEBUI_URL:-http://localhost:3000}"
CONFIG_FILE="${CONFIG_FILE:-/config/open-webui-config.json}"
MAX_RETRIES=30
RETRY_DELAY=2

log_info() {
    echo -e "${BLUE}[INFO]${NC} $1"
}

log_success() {
    echo -e "${GREEN}[SUCCESS]${NC} $1"
}

log_warn() {
    echo -e "${YELLOW}[WARN]${NC} $1"
}

log_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

# Wait for Open WebUI to be ready
wait_for_webui() {
    log_info "Waiting for Open WebUI to be ready at ${OPEN_WEBUI_URL}..."

    for i in $(seq 1 $MAX_RETRIES); do
        if curl -sf "${OPEN_WEBUI_URL}/health" > /dev/null 2>&1; then
            log_success "Open WebUI is ready!"
            return 0
        fi

        log_info "Attempt $i/$MAX_RETRIES: Open WebUI not ready yet, waiting ${RETRY_DELAY}s..."
        sleep $RETRY_DELAY
    done

    log_error "Open WebUI failed to become ready after $MAX_RETRIES attempts"
    return 1
}

# Apply configuration via API
apply_config() {
    log_info "Applying configuration from ${CONFIG_FILE}..."

    if [ ! -f "$CONFIG_FILE" ]; then
        log_error "Configuration file not found: ${CONFIG_FILE}"
        return 1
    fi

    # Note: Open WebUI configuration is primarily done via environment variables
    # This script serves as a template for future API-based configuration
    log_success "Configuration applied (via environment variables)"
}

# Verify SearxNG connectivity
verify_searxng() {
    local searxng_url="${SEARXNG_QUERY_URL:-http://searxng:8080/search?q=test&format=json}"
    local base_url=$(echo "$searxng_url" | sed 's/?q=<query>.*/?q=test\&format=json/')

    log_info "Verifying SearxNG connectivity at ${base_url}..."

    if curl -sf "${base_url}" > /dev/null 2>&1; then
        log_success "SearxNG is accessible and responding"

        # Check if JSON format is supported
        if curl -sf "${base_url}" | jq -e '.results' > /dev/null 2>&1; then
            log_success "SearxNG JSON format is working correctly"
        else
            log_warn "SearxNG response doesn't contain expected 'results' field"
        fi
    else
        log_error "Cannot connect to SearxNG at ${base_url}"
        log_warn "Web search functionality will not work until SearxNG is available"
    fi
}

# Verify Ollama connectivity
verify_ollama() {
    local ollama_url="${OLLAMA_BASE_URL:-http://ollama:11434}"

    log_info "Verifying Ollama connectivity at ${ollama_url}..."

    if curl -sf "${ollama_url}/api/tags" > /dev/null 2>&1; then
        log_success "Ollama is accessible and responding"

        # List available models
        local models=$(curl -sf "${ollama_url}/api/tags" | jq -r '.models[].name' 2>/dev/null || echo "")
        if [ -n "$models" ]; then
            log_info "Available models:"
            echo "$models" | while read -r model; do
                echo "  - $model"
            done
        fi
    else
        log_warn "Cannot connect to Ollama at ${ollama_url}"
        log_warn "LLM functionality may not work until Ollama is available"
    fi
}

# Print configuration summary
print_summary() {
    log_info "=== Open WebUI Configuration Summary ==="
    echo ""
    echo "Web UI URL:         ${OPEN_WEBUI_URL}"
    echo "Ollama URL:         ${OLLAMA_BASE_URL:-http://ollama:11434}"
    echo "SearxNG URL:        ${SEARXNG_QUERY_URL:-http://searxng:8080/search?q=<query>&format=json}"
    echo ""
    echo "RAG Configuration:"
    echo "  Web Search:       ${ENABLE_RAG_WEB_SEARCH:-true}"
    echo "  Search Engine:    ${RAG_WEB_SEARCH_ENGINE:-searxng}"
    echo "  Result Count:     ${RAG_WEB_SEARCH_RESULT_COUNT:-10}"
    echo "  Concurrent Req:   ${RAG_WEB_SEARCH_CONCURRENT_REQUESTS:-10}"
    echo "  Context Length:   ${OLLAMA_NUM_CTX:-16384}"
    echo ""
    echo "Chunk Configuration:"
    echo "  Chunk Size:       ${CHUNK_SIZE:-500}"
    echo "  Chunk Overlap:    ${CHUNK_OVERLAP:-100}"
    echo "  Hybrid Search:    ${ENABLE_RAG_HYBRID_SEARCH:-true}"
    echo "  Top K:            ${RAG_TOP_K:-5}"
    echo ""
    log_success "Configuration complete! Open WebUI is ready to use."
    echo ""
    echo "Next steps:"
    echo "1. Open ${OPEN_WEBUI_URL} in your browser"
    echo "2. Create an admin account"
    echo "3. Start a chat and enable 'Web Search' to test SearxNG integration"
    echo ""
}

# Main execution
main() {
    log_info "Starting Open WebUI initialization..."
    echo ""

    # Wait for service to be ready
    if ! wait_for_webui; then
        exit 1
    fi

    echo ""

    # Apply configuration
    apply_config

    echo ""

    # Verify external services
    verify_searxng
    echo ""
    verify_ollama

    echo ""

    # Print summary
    print_summary

    log_success "Initialization complete!"
}

# Run main function
main "$@"
