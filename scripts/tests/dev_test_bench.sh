#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2025 The Fluxibri Authors
# SPDX-License-Identifier: AGPL-3.0-or-later

set -euo pipefail

# ==============================================================================
# Development Testing & Benchmarking Suite
# ==============================================================================
#
# This script runs comprehensive tests and benchmarks to validate performance
# and identify issues in the current development environment.
#
# Usage:
#   ./scripts/dev_test_bench.sh [OPTIONS]
#
# Options:
#   --quick          Run only quick tests (no benchmarks)
#   --full           Run full test suite including slow tests
#   --bench          Run benchmarks only
#   --smoke          Run smoke tests only
#   --profile        Enable CPU/memory profiling
#   --report DIR     Save reports to specified directory
#   --help           Show this help message
#
# ==============================================================================

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/.." && pwd)"

# shellcheck disable=SC1091
source "$script_dir/lib/common.sh"

# ==============================================================================
# Configuration
# ==============================================================================

REPORT_DIR="${REPORT_DIR:-$repo_root/test-reports}"
RUN_QUICK=0
RUN_FULL=0
RUN_BENCH=0
RUN_SMOKE=0
ENABLE_PROFILE=0

# ==============================================================================
# Parse Arguments
# ==============================================================================

show_help() {
    sed -n '/^# =====.*Development Testing/,/^# =====$/p' "$0" | sed 's/^# //;s/^#//'
}

while [[ $# -gt 0 ]]; do
    case "$1" in
        --quick)
            RUN_QUICK=1
            shift
            ;;
        --full)
            RUN_FULL=1
            shift
            ;;
        --bench)
            RUN_BENCH=1
            shift
            ;;
        --smoke)
            RUN_SMOKE=1
            shift
            ;;
        --profile)
            ENABLE_PROFILE=1
            shift
            ;;
        --report)
            REPORT_DIR="$2"
            shift 2
            ;;
        --help|-h)
            show_help
            exit 0
            ;;
        *)
            flux_log_error "Unknown option: $1"
            show_help
            exit 1
            ;;
    esac
done

# Default: run quick tests if nothing specified
if (( RUN_QUICK == 0 && RUN_FULL == 0 && RUN_BENCH == 0 && RUN_SMOKE == 0 )); then
    RUN_QUICK=1
    flux_log_info "No mode specified, defaulting to --quick"
fi

# ==============================================================================
# Setup
# ==============================================================================

mkdir -p "$REPORT_DIR"
timestamp=$(date +%Y%m%d_%H%M%S)
report_file="$REPORT_DIR/test_report_${timestamp}.txt"

flux_log_info "Development Test & Benchmark Suite"
flux_log_info "Report directory: $REPORT_DIR"
flux_log_info "Report file: $report_file"

{
    echo "=================================="
    echo "Fluxibri Development Test Report"
    echo "=================================="
    echo ""
    echo "Date: $(date)"
    echo "Git commit: $(git rev-parse --short HEAD 2>/dev/null || echo 'N/A')"
    echo "Git branch: $(git branch --show-current 2>/dev/null || echo 'N/A')"
    echo "Go version: $(go version)"
    echo "OS: $(uname -s) $(uname -r)"
    echo "Architecture: $(uname -m)"
    echo ""
} | tee "$report_file"

# ==============================================================================
# Environment Check
# ==============================================================================

flux_log_info "Checking environment prerequisites..."

{
    echo "=================================="
    echo "Environment Check"
    echo "=================================="
    echo ""
} | tee -a "$report_file"

if make check-prereqs 2>&1 | tee -a "$report_file"; then
    flux_log_success "✓ Prerequisites check passed"
else
    flux_log_warn "⚠ Some prerequisites missing (non-critical)"
fi

# Check for GPU
if command -v nvidia-smi >/dev/null 2>&1; then
    {
        echo ""
        echo "GPU Information:"
        nvidia-smi --query-gpu=name,driver_version,memory.total --format=csv,noheader
    } | tee -a "$report_file"
elif [ -d /sys/class/kgsl/kgsl-3d0 ]; then
    {
        echo ""
        echo "GPU: Qualcomm Adreno detected"
        cat /sys/class/kgsl/kgsl-3d0/gpu_model 2>/dev/null || echo "Model: Unknown"
    } | tee -a "$report_file"
else
    echo "GPU: None detected (CPU-only mode)" | tee -a "$report_file"
fi

echo "" | tee -a "$report_file"

# ==============================================================================
# Quick Tests
# ==============================================================================

if (( RUN_QUICK == 1 )); then
    flux_log_info "Running quick tests..."
    
    {
        echo "=================================="
        echo "Quick Tests (No CGO)"
        echo "=================================="
        echo ""
    } | tee -a "$report_file"
    
    start_time=$(date +%s)
    
    if make test-quick 2>&1 | tee -a "$report_file"; then
        flux_log_success "✓ Quick tests passed"
        test_result="PASSED"
    else
        flux_log_error "✗ Quick tests failed"
        test_result="FAILED"
    fi
    
    end_time=$(date +%s)
    duration=$((end_time - start_time))
    
    {
        echo ""
        echo "Quick Tests: $test_result"
        echo "Duration: ${duration}s"
        echo ""
    } | tee -a "$report_file"
fi

# ==============================================================================
# Full Tests
# ==============================================================================

if (( RUN_FULL == 1 )); then
    flux_log_info "Running full test suite..."
    
    {
        echo "=================================="
        echo "Full Test Suite (with CGO)"
        echo "=================================="
        echo ""
    } | tee -a "$report_file"
    
    start_time=$(date +%s)
    
    # Run tests with coverage
    if go test -count=1 -coverprofile="$REPORT_DIR/coverage_${timestamp}.out" -tags llama ./... 2>&1 | tee -a "$report_file"; then
        flux_log_success "✓ Full tests passed"
        test_result="PASSED"
        
        # Generate coverage report
        go tool cover -html="$REPORT_DIR/coverage_${timestamp}.out" -o="$REPORT_DIR/coverage_${timestamp}.html" 2>/dev/null || true
        coverage=$(go tool cover -func="$REPORT_DIR/coverage_${timestamp}.out" 2>/dev/null | tail -1 | awk '{print $3}' || echo "N/A")
        flux_log_info "Coverage: $coverage"
    else
        flux_log_error "✗ Full tests failed"
        test_result="FAILED"
        coverage="N/A"
    fi
    
    end_time=$(date +%s)
    duration=$((end_time - start_time))
    
    {
        echo ""
        echo "Full Tests: $test_result"
        echo "Duration: ${duration}s"
        echo "Coverage: $coverage"
        echo "Coverage report: $REPORT_DIR/coverage_${timestamp}.html"
        echo ""
    } | tee -a "$report_file"
fi

# ==============================================================================
# Smoke Tests
# ==============================================================================

if (( RUN_SMOKE == 1 )); then
    flux_log_info "Running smoke tests..."
    
    {
        echo "=================================="
        echo "Smoke Tests (Integration)"
        echo "=================================="
        echo ""
    } | tee -a "$report_file"
    
    start_time=$(date +%s)
    
    if make smoke 2>&1 | tee -a "$report_file"; then
        flux_log_success "✓ Smoke tests passed"
        test_result="PASSED"
    else
        flux_log_error "✗ Smoke tests failed"
        test_result="FAILED"
    fi
    
    end_time=$(date +%s)
    duration=$((end_time - start_time))
    
    {
        echo ""
        echo "Smoke Tests: $test_result"
        echo "Duration: ${duration}s"
        echo ""
    } | tee -a "$report_file"
fi

# ==============================================================================
# Benchmarks
# ==============================================================================

if (( RUN_BENCH == 1 )); then
    flux_log_info "Running benchmarks..."
    
    {
        echo "=================================="
        echo "Benchmarks"
        echo "=================================="
        echo ""
    } | tee -a "$report_file"
    
    # Core package benchmarks
    benchmark_packages=(
        "./pkg/orchestrator"
        "./pkg/retriever"
        "./pkg/voice"
        "./pkg/simpleworker"
        "./pkg/warp"
    )
    
    for pkg in "${benchmark_packages[@]}"; do
        flux_log_info "Benchmarking $pkg..."
        
        bench_file="$REPORT_DIR/bench_$(basename "$pkg")_${timestamp}.txt"
        
        if [ "$ENABLE_PROFILE" = "1" ]; then
            # With profiling
            go test -bench=. -benchmem -cpuprofile="$REPORT_DIR/cpu_$(basename "$pkg")_${timestamp}.prof" \
                -memprofile="$REPORT_DIR/mem_$(basename "$pkg")_${timestamp}.prof" \
                "$pkg" 2>&1 | tee "$bench_file"
        else
            # Without profiling
            go test -bench=. -benchmem "$pkg" 2>&1 | tee "$bench_file"
        fi
        
        # Extract key metrics
        if [ -f "$bench_file" ]; then
            {
                echo "Package: $pkg"
                grep "^Benchmark" "$bench_file" | head -10 || echo "No benchmark results"
                echo ""
            } | tee -a "$report_file"
        fi
    done
    
    if [ "$ENABLE_PROFILE" = "1" ]; then
        flux_log_info "CPU/Memory profiles saved to $REPORT_DIR"
        echo "Profiling enabled: CPU and memory profiles generated" | tee -a "$report_file"
    fi
    
    echo "" | tee -a "$report_file"
fi

# ==============================================================================
# System Metrics
# ==============================================================================

flux_log_info "Collecting system metrics..."

{
    echo "=================================="
    echo "System Metrics"
    echo "=================================="
    echo ""
    
    # Memory usage
    if command -v free >/dev/null 2>&1; then
        echo "Memory Usage:"
        free -h
        echo ""
    fi
    
    # Disk usage
    echo "Disk Usage:"
    df -h "$repo_root" 2>/dev/null || df -h .
    echo ""
    
    # Docker status (if available)
    if command -v docker >/dev/null 2>&1; then
        echo "Docker Status:"
        docker ps --format "table {{.Names}}\t{{.Status}}\t{{.Ports}}" 2>/dev/null || echo "No containers running"
        echo ""
    fi
    
    # Redis status (if available)
    if command -v redis-cli >/dev/null 2>&1; then
        echo "Redis Status:"
        redis-cli ping 2>/dev/null || echo "Redis not reachable"
        if redis-cli ping >/dev/null 2>&1; then
            redis-cli info stats | grep -E "total_commands_processed|instantaneous_ops_per_sec" || true
        fi
        echo ""
    fi
    
} | tee -a "$report_file"

# ==============================================================================
# Summary
# ==============================================================================

flux_log_success "Test and benchmark suite completed"

{
    echo "=================================="
    echo "Summary"
    echo "=================================="
    echo ""
    echo "Report saved to: $report_file"
    
    if (( RUN_FULL == 1 )); then
        echo "Coverage report: $REPORT_DIR/coverage_${timestamp}.html"
    fi
    
    if (( RUN_BENCH == 1 )); then
        echo "Benchmark results: $REPORT_DIR/bench_*_${timestamp}.txt"
        
        if [ "$ENABLE_PROFILE" = "1" ]; then
            echo ""
            echo "Profile analysis commands:"
            echo "  go tool pprof -http=:8080 $REPORT_DIR/cpu_*_${timestamp}.prof"
            echo "  go tool pprof -http=:8080 $REPORT_DIR/mem_*_${timestamp}.prof"
        fi
    fi
    
    echo ""
    echo "All reports: $REPORT_DIR/"
    
} | tee -a "$report_file"

flux_log_info "View full report: cat $report_file"
