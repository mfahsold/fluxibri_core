#!/usr/bin/env bash
# Quick status check for running benchmarks

LOG=$(find . -maxdepth 1 -name "benchmark_run_*.log" -type f -printf '%T@ %p\n' 2>/dev/null | sort -rn | head -1 | cut -d' ' -f2)

if pgrep -f "run_all_official_benchmarks.sh" > /dev/null; then
    echo "✓ Benchmarks RUNNING"
    echo "PID: $(pgrep -f 'run_all_official_benchmarks.sh' | tr '\n' ' ')"
    echo ""
    if [[ -n "$LOG" ]]; then
        echo "Log: $LOG ($(du -h "$LOG" | cut -f1))"
        echo ""
        echo "Latest:"
        tail -20 "$LOG" | grep -E "(Benchmark|Mode|recall@|Completed)" | tail -5
    fi
else
    echo "✗ Benchmarks NOT RUNNING"
    if [[ -n "$LOG" ]]; then
        echo ""
        echo "Last log: $LOG"
        echo "Check with: tail -f $LOG"
    fi
fi
