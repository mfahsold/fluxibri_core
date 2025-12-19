#!/bin/bash
# Quick start wrapper - orchestrates the modular quickstart scripts
# This script coordinates prepare -> build -> test pipeline
set -euo pipefail

# Color codes for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Script dir
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(dirname "$SCRIPT_DIR")"

# Default options
PREPARE_ONLY=0
BUILD_ONLY=0
SKIP_TESTS=0
FORCE_BUILD=0
PREBUILD_ALL=0
NO_INSTALL=0
VERBOSE=0
START_STACK=0

# Argument arrays propagated to phase scripts
PREPARE_ARGS=()
BUILD_ARGS=()

# Parse arguments
while [[ $# -gt 0 ]]; do
    case $1 in
        --prepare-only)
            PREPARE_ONLY=1
            shift
            ;;
        --build-only)
            BUILD_ONLY=1
            shift
            ;;
        --skip-tests)
            SKIP_TESTS=1
            shift
            ;;
        --force-build)
            FORCE_BUILD=1
            shift
            ;;
        --prebuild-all)
            PREBUILD_ALL=1
            shift
            ;;
        --no-install)
            NO_INSTALL=1
            shift
            ;;
        --start-stack)
            START_STACK=1
            shift
            ;;
        -v|--verbose)
            VERBOSE=1
            shift
            ;;
        -h|--help)
            echo "Usage: $0 [OPTIONS]"
            echo ""
            echo "Quick start build and deployment pipeline"
            echo ""
            echo "Options:"
            echo "  --prepare-only      Only prepare environment (.env, .env.local)"
            echo "  --build-only        Only build binaries and images"
            echo "  --skip-tests        Skip smoke tests after build"
            echo "  --force-build       Force rebuild of all artifacts"
            echo "  --prebuild-all      Prebuild all llama.cpp artifacts"
            echo "  --no-install        Don't install system packages"
            echo "  --start-stack       Launch docker stack (Open WebUI, n8n, etc.) after build"
            echo "  -v, --verbose       Verbose output"
            echo "  -h, --help          Show this help message"
            echo ""
            exit 0
            ;;
        *)
            echo "Unknown option: $1"
            exit 1
            ;;
    esac
done

# Derive per-phase arguments based on flags
if [ $NO_INSTALL -eq 1 ]; then
    PREPARE_ARGS+=("--no-install")
fi
if [ $FORCE_BUILD -eq 1 ]; then
    BUILD_ARGS+=("--force")
fi
if [ $PREBUILD_ALL -eq 1 ]; then
    BUILD_ARGS+=("--prebuild-all")
fi

# Log function
log() {
    echo -e "${BLUE}[QUICKSTART]${NC} $*"
}

log_success() {
    echo -e "${GREEN}✅ $*${NC}"
}

log_warning() {
    echo -e "${YELLOW}⚠️  $*${NC}"
}

log_error() {
    echo -e "${RED}❌ ERROR: $*${NC}" >&2
}

# Main pipeline
main() {
    cd "$REPO_ROOT"
    
    log "Starting Fluxibri Quickstart Pipeline"
    log "Repository: $REPO_ROOT"
    log ""

    # Phase 1: Prepare environment
    if [ $PREPARE_ONLY -eq 1 ]; then
        log "Running prepare phase only..."
        bash "$SCRIPT_DIR/quickstart/prepare.sh" "${PREPARE_ARGS[@]}"
        log_success "Prepare phase complete"
        exit 0
    fi

    if [ $PREPARE_ONLY -eq 0 ] && [ $BUILD_ONLY -eq 0 ]; then
        log "Phase 1: Preparing environment..."
        if bash "$SCRIPT_DIR/quickstart/prepare.sh" "${PREPARE_ARGS[@]}"; then
            log_success "Environment prepared"
        else
            log_error "Failed to prepare environment"
            exit 1
        fi
    fi

    # Phase 2: Build
    if [ $BUILD_ONLY -eq 1 ]; then
        log "Running build phase only..."
        bash "$SCRIPT_DIR/quickstart/build.sh" "${BUILD_ARGS[@]}"
        log_success "Build phase complete"
        exit 0
    fi

    log "Phase 2: Building binaries and images..."
    if bash "$SCRIPT_DIR/quickstart/build.sh" "${BUILD_ARGS[@]}"; then
        log_success "Build complete"
    else
        log_error "Build failed"
        exit 1
    fi

    # Phase 3: Smoke tests (optional)
    if [ $SKIP_TESTS -eq 0 ]; then
        log "Phase 3: Running smoke tests..."
        if bash "$SCRIPT_DIR/quickstart/test_smoke.sh"; then
            log_success "Smoke tests passed"
        else
            log_warning "Smoke tests had issues (non-blocking)"
        fi
    else
        log "Skipping smoke tests (--skip-tests)"
    fi

    log ""
    log_success "Quickstart pipeline complete!"
    log ""
    log "Next steps:"
    log "  1. Start stack via TUI: ./fluxibri up --quick"
    log "  2. Run health checks:  ./fluxibri self-check"
    log "  3. Issue test query:   ./fluxibri ask \"hello world\""

    if [ $START_STACK -eq 1 ]; then
        log ""
        log "Launching docker stack (monitoring + automation profiles)..."
        FLUXIBRI_BIN="$REPO_ROOT/fluxibri"
        if [ ! -x "$FLUXIBRI_BIN" ]; then
            log_error "Fluxibri binary not found at $FLUXIBRI_BIN (did build phase succeed?)"
            exit 1
        fi
        STACK_ARGS=(install stack --mode docker --build=false --compose --verbose)
        if "$FLUXIBRI_BIN" "${STACK_ARGS[@]}"; then
            log_success "Docker stack started"
        else
            log_error "Failed to start docker stack via fluxibri install stack"
            exit 1
        fi
    fi
}

# Run main
main "$@"
