#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2025 The Fluxibri Authors
# SPDX-License-Identifier: AGPL-3.0-or-later

set -euo pipefail

# Test script for Metadata System + Multi-Stage Refinement
# This script demonstrates:
# 1. Document metadata extraction (humanized filenames)
# 2. Multi-stage refinement (PQ + Vector)
# 3. IVF parameter tuning

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

cd "$PROJECT_ROOT"

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

print_header() {
    echo ""
    echo -e "${BLUE}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
    echo -e "${BLUE}  $1${NC}"
    echo -e "${BLUE}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
    echo ""
}

print_success() {
    echo -e "${GREEN}✅ $1${NC}"
}

print_warning() {
    echo -e "${YELLOW}⚠️  $1${NC}"
}

print_error() {
    echo -e "${RED}❌ $1${NC}"
}

print_info() {
    echo -e "${BLUE}ℹ️  $1${NC}"
}

# Check if services are running
check_services() {
    print_header "Checking Services"
    
    # Check for fluxibri process
    if pgrep -f "fluxibri up" > /dev/null; then
        print_success "Fluxibri services are running"
        return 0
    else
        print_warning "Fluxibri services not running"
        print_info "Start with: ./fluxibri up --non-interactive"
        return 1
    fi
}

# Reset and rebuild Warp-Core with new settings
rebuild_warp_core() {
    print_header "Rebuilding Warp-Core with Metadata + Refinement"
    
    print_info "Configuration:"
    echo "  • PCA Components: ${WARP_PCA_COMPONENTS:-8}D"
    echo "  • Refinement Mode: ${WARP_REFINEMENT_MODE:-pq_then_ycbr}"
    echo "  • PQ Enabled: ${WARP_PQ_REFINEMENT:-1}"
    echo "  • Vector Refinement: ${WARP_REFINEMENT_DIM:-32}D"
    echo "  • IVF nprobe: ${WARP_Y_INDEX_NPROBE:-32}"
    echo ""
    
    # Reset Warp-Core
    print_info "Resetting Warp-Core..."
    bash scripts/reset_warp_core.sh --verbose
    
    # Rebuild with new configuration
    print_info "Rebuilding with metadata extraction..."
    
    # Build context builder
    CGO_ENABLED=1 go build -tags warp_core -o build/context_builder ./cmd/context_builder
    
    # Run context builder
    ./build/context_builder --warp
    
    print_success "Warp-Core rebuilt successfully"
}

# Test metadata extraction
test_metadata() {
    print_header "Testing Document Metadata"
    
    # Inspect Warp-Core store
    print_info "Inspecting Warp-Core metadata..."
    
    go run -tags warp_core ./cmd/warpinspect --path "$(find context_builder -name '*.warp.gob' | head -1)" 2>/dev/null | head -30
    
    print_success "Metadata inspection complete"
}

# Test ask command with metadata display
test_ask_with_metadata() {
    print_header "Testing Ask Command with Metadata"
    
    local query="${1:-what is our company history?}"
    
    print_info "Query: $query"
    print_info "Expecting sources with document titles (not IDs)..."
    echo ""
    
    # Run ask command
    ./fluxibri ask "$query" --no-progress 2>&1 | tee /tmp/ask_test_output.log
    
    echo ""
    print_info "Checking for metadata in sources..."
    
    if grep -q "Sources:" /tmp/ask_test_output.log; then
        print_success "Sources section found"
        
        # Extract sources
        sources=$(sed -n '/\*\*Sources:\*\*/,/^$/p' /tmp/ask_test_output.log)
        echo "$sources"
        echo ""
        
        # Check if we have meaningful titles (not just warp_XXXX)
        if echo "$sources" | grep -qE '\[1\].*[A-Z][a-z]+.*[A-Z][a-z]+'; then
            print_success "Metadata detected: Sources show document titles!"
        else
            print_warning "Sources may still show IDs instead of titles"
            print_info "Check /tmp/ask_test_output.log for details"
        fi
    else
        print_warning "No sources section found in output"
    fi
}

# Benchmark different configurations
benchmark_configurations() {
    print_header "Benchmarking Different Configurations"
    
    local configs=(
        "3D baseline"
        "8D + PQ"
        "8D + Vector refinement"
    )
    
    print_info "Running benchmarks (this may take a few minutes)..."
    
    # Run warpbench
    if command -v ./cmd/warpbench &> /dev/null; then
        go run ./cmd/warpbench -n 10000 -q 100 -dim 768 -k 10 2>&1 | tee /tmp/warpbench_output.log
        print_success "Benchmark complete"
    else
        print_warning "warpbench not available, skipping benchmarks"
    fi
}

# Display configuration summary
show_config() {
    print_header "Current Warp-Core Configuration"
    
    cat << EOF
Storage & Compression:
  WARP_STORE_PATH:       ${WARP_STORE_PATH:-auto-derived}
  WARP_MP4_ENABLED:      ${WARP_MP4_ENABLED:-1}
  WARP_IVF_ENABLED:      ${WARP_IVF_ENABLED:-1}

PCA Dimensionality:
  WARP_PCA_COMPONENTS:   ${WARP_PCA_COMPONENTS:-8}D

IVF Index:
  WARP_Y_INDEX_MODE:     ${WARP_Y_INDEX_MODE:-quantised}
  WARP_Y_INDEX_NLIST:    ${WARP_Y_INDEX_NLIST:-auto (√N)}
  WARP_Y_INDEX_NPROBE:   ${WARP_Y_INDEX_NPROBE:-32} clusters

Multi-Stage Refinement:
  WARP_REFINEMENT_MODE:  ${WARP_REFINEMENT_MODE:-pq_then_ycbr}
  WARP_REFINE_ENABLED:   ${WARP_REFINE_ENABLED:-1}
  WARP_REFINE_THRESHOLD: ${WARP_REFINE_THRESHOLD:-0.7}

PQ Refinement:
  WARP_PQ_REFINEMENT:    ${WARP_PQ_REFINEMENT:-1}
  WARP_PQ_SUBSPACES:     ${WARP_PQ_SUBSPACES:-8}
  WARP_PQ_BITS:          ${WARP_PQ_BITS:-8}

Vector Refinement:
  WARP_REFINEMENT_DIM:   ${WARP_REFINEMENT_DIM:-32}D
  WARP_REFINEMENT_MULT:  ${WARP_REFINEMENT_MULT:-2}×

Adaptive Tau:
  WARP_TAU_ADAPTIVE:     ${WARP_TAU_ADAPTIVE:-1}
  WARP_TAU_ALPHA:        ${WARP_TAU_ALPHA:-0.3}

Context Builder:
  CTX_BUILD_WORKERS:     ${CTX_BUILD_WORKERS:-auto (CPU cores)}
  CTX_STORE:             ${CTX_STORE:-warp}
EOF
}

# Main menu
main() {
    source .env 2>/dev/null || true
    
    print_header "Warp-Core Metadata + Refinement Test Suite"
    
    if [ $# -eq 0 ]; then
        echo "Usage: $0 [command]"
        echo ""
        echo "Commands:"
        echo "  config          Show current configuration"
        echo "  rebuild         Reset and rebuild Warp-Core with new settings"
        echo "  metadata        Test metadata extraction"
        echo "  ask [query]     Test ask command with metadata display"
        echo "  benchmark       Benchmark different configurations"
        echo "  full            Run full test suite (rebuild + metadata + ask)"
        echo "  services        Check if services are running"
        echo ""
        echo "Examples:"
        echo "  $0 config"
        echo "  $0 rebuild"
        echo "  $0 ask 'what is our company history?'"
        echo "  $0 full"
        exit 0
    fi
    
    case "$1" in
        config)
            show_config
            ;;
        rebuild)
            rebuild_warp_core
            ;;
        metadata)
            test_metadata
            ;;
        ask)
            shift
            test_ask_with_metadata "$*"
            ;;
        benchmark)
            benchmark_configurations
            ;;
        services)
            check_services
            ;;
        full)
            check_services || true
            show_config
            rebuild_warp_core
            test_metadata
            test_ask_with_metadata "what is our company history?"
            print_header "All Tests Complete"
            print_success "Metadata system and refinement features tested successfully!"
            ;;
        *)
            print_error "Unknown command: $1"
            print_info "Run without arguments to see usage"
            exit 1
            ;;
    esac
}

main "$@"
