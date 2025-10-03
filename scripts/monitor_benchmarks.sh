#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2025 The Fluxibri Authors
# SPDX-License-Identifier: AGPL-3.0-or-later

# Monitor running benchmark suite with live status updates
# Usage: bash scripts/monitor_benchmarks.sh

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

# Colors
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
RED='\033[0;31m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Find latest benchmark log
find_latest_log() {
    find "$PROJECT_ROOT" -maxdepth 1 -name "benchmark_run_*.log" -type f -printf '%T@ %p\n' 2>/dev/null | sort -rn | head -1 | cut -d' ' -f2
}

# Find latest results directory
find_latest_results() {
    find "$PROJECT_ROOT" -maxdepth 1 -name "benchmark_results_*" -type d -printf '%T@ %p\n' 2>/dev/null | sort -rn | head -1 | cut -d' ' -f2
}

# Check if benchmarks are running
check_running() {
    pgrep -f "run_all_official_benchmarks.sh" > /dev/null
}

# Display dashboard
show_dashboard() {
    clear
    echo -e "${BLUE}======================================================================"
    echo -e "Fluxibri Benchmark Suite - Live Monitor"
    echo -e "======================================================================${NC}"
    echo ""
    
    # Status
    if check_running; then
        echo -e "${GREEN}Status: RUNNING ✓${NC}"
        RUNNING_PIDS=$(pgrep -f "run_all_official_benchmarks.sh" | tr '\n' ' ')
        echo -e "PIDs: $RUNNING_PIDS"
    else
        echo -e "${RED}Status: NOT RUNNING${NC}"
        echo "(Use 'bash scripts/run_all_official_benchmarks.sh' to start)"
    fi
    
    echo ""
    echo -e "${BLUE}----------------------------------------------------------------------${NC}"
    
    # Find logs
    LATEST_LOG=$(find_latest_log)
    LATEST_RESULTS=$(find_latest_results)
    
    if [[ -n "$LATEST_LOG" ]]; then
        echo -e "${YELLOW}Latest Log:${NC} $LATEST_LOG"
        LOG_SIZE=$(du -h "$LATEST_LOG" | cut -f1)
        echo -e "Size: $LOG_SIZE"
        echo ""
        
        # Extract current benchmark
        CURRENT_BENCHMARK=$(tail -100 "$LATEST_LOG" | grep -E "Benchmark [0-9]:" | tail -1 || echo "Initializing...")
        echo -e "${YELLOW}Current Benchmark:${NC}"
        echo "$CURRENT_BENCHMARK"
        echo ""
        
        # Show completed benchmarks
        COMPLETED=$(grep -c "Completed:" "$LATEST_LOG" 2>/dev/null || echo "0")
        echo -e "${GREEN}Completed Phases: $COMPLETED${NC}"
        echo ""
        
        # Show latest metrics
        echo -e "${YELLOW}Latest Metrics:${NC}"
        tail -30 "$LATEST_LOG" | grep -E "(recall@|qps/|Mode |Build completed)" | tail -10 || echo "No metrics yet..."
        
    else
        echo -e "${YELLOW}No benchmark logs found${NC}"
    fi
    
    echo ""
    echo -e "${BLUE}----------------------------------------------------------------------${NC}"
    
    if [[ -n "$LATEST_RESULTS" ]]; then
        echo -e "${YELLOW}Results Directory:${NC} $LATEST_RESULTS"
        echo ""
        echo "Completed logs:"
        ls -1 "$LATEST_RESULTS"/*.log 2>/dev/null | wc -l || echo "0"
        echo ""
        
        if [[ -f "$LATEST_RESULTS/SUMMARY.md" ]]; then
            echo -e "${GREEN}SUMMARY.md generated ✓${NC}"
        fi
    fi
    
    echo ""
    echo -e "${BLUE}======================================================================"
    echo -e "Commands:"
    echo -e "  [r] Refresh now"
    echo -e "  [l] Show full log (tail -f)"
    echo -e "  [s] Show system stats (CPU, memory)"
    echo -e "  [k] Kill benchmark suite"
    echo -e "  [q] Quit monitor"
    echo -e "======================================================================${NC}"
}

# Show system stats
show_stats() {
    clear
    echo -e "${BLUE}System Stats${NC}"
    echo ""
    
    echo -e "${YELLOW}CPU Usage (top processes):${NC}"
    ps aux --sort=-%cpu | head -10
    echo ""
    
    echo -e "${YELLOW}Memory Usage:${NC}"
    free -h
    echo ""
    
    echo -e "${YELLOW}Disk Usage:${NC}"
    df -h "$PROJECT_ROOT" | tail -1
    echo ""
    
    echo -e "${YELLOW}Temperature:${NC}"
    if command -v sensors &> /dev/null; then
        sensors | grep -E "(Core|Package)" || echo "Not available"
    else
        echo "Install lm-sensors to see temperature"
    fi
    
    echo ""
    echo "Press any key to return..."
    read -n 1 -s
}

# Main loop
main() {
    while true; do
        show_dashboard
        
        # Auto-refresh or wait for input
        read -t 10 -n 1 INPUT || INPUT=""
        
        case $INPUT in
            r|R)
                # Refresh now
                continue
                ;;
            l|L)
                # Tail log
                LATEST_LOG=$(find_latest_log)
                if [[ -n "$LATEST_LOG" ]]; then
                    clear
                    echo "Following $LATEST_LOG (Ctrl+C to return)..."
                    echo ""
                    tail -f "$LATEST_LOG"
                fi
                ;;
            s|S)
                # Show stats
                show_stats
                ;;
            k|K)
                # Kill benchmarks
                echo ""
                read -p "Kill all benchmark processes? (y/N) " -n 1 -r
                echo
                if [[ $REPLY =~ ^[Yy]$ ]]; then
                    pkill -f "run_all_official_benchmarks.sh" || true
                    pkill -f "go test.*SIFT1M" || true
                    echo -e "${GREEN}Benchmarks terminated${NC}"
                    sleep 2
                fi
                ;;
            q|Q)
                # Quit
                clear
                echo "Monitor stopped. Benchmarks continue running in background."
                exit 0
                ;;
        esac
    done
}

# Run
main
