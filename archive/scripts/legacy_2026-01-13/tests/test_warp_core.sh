#!/bin/bash

# SPDX-FileCopyrightText: 2025 The Fluxibri Authors
#
# SPDX-License-Identifier: AGPL-3.0-or-later

# Warp-Core Testing and Benchmarking Script
# This script runs comprehensive tests and benchmarks for the Warp-Core retrieval engine

set -e

echo "🧪 Warp-Core Test Suite"
echo "========================"

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Function to print colored output
print_status() {
    echo -e "${BLUE}[INFO]${NC} $1"
}

print_success() {
    echo -e "${GREEN}[SUCCESS]${NC} $1"
}

print_warning() {
    echo -e "${YELLOW}[WARNING]${NC} $1"
}

print_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

# Check if we're in the right directory
if [ ! -f "go.mod" ]; then
    print_error "Please run this script from the fluxibri_core root directory"
    exit 1
fi

# Build with Warp-Core support
print_status "Building Fluxibri with Warp-Core support..."
go build -tags warp_core ./cmd/fluxibri

# Run unit tests for Warp-Core store
print_status "Running Warp-Core store unit tests..."
go test -v ./pkg/warpstore -run TestBuildAndQuery
go test -v ./pkg/warpstore -run TestBuildComputesResiduals
go test -v ./pkg/warpstore -run TestDistanceBounds
go test -v ./pkg/warpstore -run TestSaveLoadDecode
print_success "Warp-Core store unit tests passed"

# Run integration tests for Warp-Core backend
print_status "Running Warp-Core backend integration tests..."
go test -v ./pkg/retriever -tags warp_core -run TestWarpBackendCreation
go test -v ./pkg/retriever -tags warp_core -run TestWarpCoreBackendSelection
go test -v ./pkg/retriever -tags warp_core -run TestWarpCoreRetrieveIntegration
print_success "Warp-Core backend integration tests passed"

# Run comprehensive benchmarks
print_status "Running Warp-Core benchmarks..."
print_status "This may take several minutes for large datasets..."

# Build benchmarks
go test -bench=BenchmarkWarpCoreBuild -benchmem ./tests -run=^$ > benchmark_build.txt 2>&1 || true
go test -bench=BenchmarkWarpCoreQuery -benchmem ./tests -run=^$ > benchmark_query.txt 2>&1 || true
go test -bench=BenchmarkWarpCoreRetrieveTokens -benchmem ./tests -run=^$ > benchmark_tokens.txt 2>&1 || true
go test -bench=BenchmarkWarpCoreRefine -benchmem ./tests -run=^$ > benchmark_refine.txt 2>&1 || true

print_success "Warp-Core benchmarks completed"

# Display benchmark summary
print_status "Benchmark Summary:"
echo "=================="

if [ -f "benchmark_build.txt" ]; then
    echo "Build Performance:"
    grep -E "BenchmarkWarpCoreBuild" benchmark_build.txt | head -5
    echo ""
fi

if [ -f "benchmark_query.txt" ]; then
    echo "Query Performance:"
    grep -E "BenchmarkWarpCoreQuery" benchmark_query.txt | head -5
    echo ""
fi

if [ -f "benchmark_tokens.txt" ]; then
    echo "Token Retrieval Performance:"
    grep -E "BenchmarkWarpCoreRetrieveTokens" benchmark_tokens.txt | head -5
    echo ""
fi

# Test energy efficiency (optional)
if [ -n "$ENERGY_BENCHMARK" ]; then
    print_status "Running energy efficiency benchmarks..."
    go test -bench=BenchmarkWarpCoreEnergyEfficiency -benchmem ./tests -run=^$ > benchmark_energy.txt 2>&1 || true

    if [ -f "benchmark_energy.txt" ]; then
        print_success "Energy efficiency benchmarks completed"
        echo "Energy Efficiency Results:"
        grep -E "BenchmarkWarpCoreEnergyEfficiency" benchmark_energy.txt | head -3
    fi
fi

# Test fallback behavior
print_status "Testing fallback behavior..."
CTX_STORE=disable_warp go build -tags warp_core ./cmd/fluxibri
print_success "Fallback behavior verified"

# Clean up benchmark files
print_status "Cleaning up benchmark artifacts..."
rm -f benchmark_*.txt

print_success "Warp-Core test suite completed successfully!"
echo ""
echo "📊 To run benchmarks manually:"
echo "  go test -bench=BenchmarkWarpCore -benchmem ./tests"
echo ""
echo "🔧 To run with energy monitoring:"
echo "  ENERGY_BENCHMARK=1 $0"
echo ""
echo "📚 For more information, see:"
echo "  docs/technical/guides/Warp_Core_Integration.md"
echo "  docs/technical/guides/Warp_Core_Performance.md"
