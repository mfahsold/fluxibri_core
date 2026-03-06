#!/bin/bash
# Common utility functions for Fluxibri scripts

set -euo pipefail

# Colors
export RED='\033[0;31m'
export GREEN='\033[0;32m'
export YELLOW='\033[1;33m'
export BLUE='\033[0;34m'
export CYAN='\033[0;36m'
export NC='\033[0m'

log_info() { echo -e "${CYAN}ℹ${NC} $1"; }
log_ok() { echo -e "${GREEN}✓${NC} $1"; }
log_warn() { echo -e "${YELLOW}⚠${NC} $1"; }
log_error() { echo -e "${RED}✗${NC} $1"; }

check_cmd() {
    if ! command -v "$1" >/dev/null 2>&1; then
        log_error "$1 is required but not installed. Aborting."
        exit 1
    fi
}

# Load cluster config if available
load_config() {
    if [ -f "deploy/k3s/config-global.yaml" ]; then
        # Minimal parsing for now, better use fluxibri CLI for complex tasks
        REGISTRY_URL=$(grep "url:" deploy/k3s/config-global.yaml | head -1 | awk '{print $2}' | tr -d '"')
        export REGISTRY_URL
    fi
}

flux_repo_root() {
    local script_dir
    script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
    (cd "$script_dir/../.." && pwd)
}

flux_detect_arch() {
    local machine
    machine="$(uname -m)"
    case "$machine" in
        x86_64|amd64)
            echo "amd64"
            ;;
        aarch64|arm64)
            echo "arm64"
            ;;
        *)
            echo "$machine"
            ;;
    esac
}
