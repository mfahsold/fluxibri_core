#!/usr/bin/env bash
# Quick status check for running benchmarks

set -euo pipefail

latest_log=$(find . -maxdepth 1 -name "benchmark_run_*.log" -type f -printf '%T@ %p\n' 2>/dev/null | sort -rn | head -1 | cut -d' ' -f2 || true)
pids=$(pgrep -f 'run_all_official_benchmarks.sh' || true)

if [[ -n "$pids" ]]; then
    echo "✓ Benchmarks RUNNING"
    echo "PID: ${pids//$'\n'/ }"
    echo ""
    if [[ -n "$latest_log" && -f "$latest_log" ]]; then
        size=$(du -h "$latest_log" | cut -f1)
        echo "Log: $latest_log ($size)"
        echo ""
        echo "Latest:"
        mapfile -t recent_lines < <(tail -20 "$latest_log" | grep -E "(Benchmark|Mode|recall@|Completed)" || true)
        if (( ${#recent_lines[@]} > 5 )); then
            recent_lines=("${recent_lines[@]: -5}")
        fi
        if (( ${#recent_lines[@]} > 0 )); then
            printf '%s\n' "${recent_lines[@]}"
        else
            echo "(no recent benchmark entries)"
        fi
    fi
else
    echo "✗ Benchmarks NOT RUNNING"
    if [[ -n "$latest_log" && -f "$latest_log" ]]; then
        echo ""
        echo "Last log: $latest_log"
        echo "Check with: tail -f $latest_log"
    fi
fi
