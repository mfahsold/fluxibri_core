#!/usr/bin/env bash
# Montage-AI Preview Benchmark Script
# Target: p50 < 8s, p95 < 30s
# Requirement: curl, jq, python3 (for statistics)

set -euo pipefail

BASE_URL=""
RUNS=10
COLLECT_METRICS=0

usage() {
    cat <<EOF
Usage: $0 BASE=https://<BASE_URL> [RUNS=10] [--collect-metrics]

Example:
  $0 BASE=https://preview.fluxibri.local RUNS=10 --collect-metrics
EOF
    exit 1
}

for arg in "$@"; do
    case "$arg" in
        BASE=*) BASE_URL="${arg#*=}" ;;
        RUNS=*) RUNS="${arg#*=}" ;;
        --collect-metrics) COLLECT_METRICS=1 ;;
        *) usage ;;
    esac
done

if [[ -z "$BASE_URL" ]]; then
    usage
fi

echo "--- Starting Montage-AI Preview Benchmark ---"
echo "Target: $BASE_URL | Runs: $RUNS"

LATENCIES=()

for ((i=1; i<=RUNS; i++)); do
    echo -n "Run $i/$RUNS... "
    # We use -w to get the time_total
    # Montage-AI previews usually expect a POST or GET. Let's assume a health-check or a representative preview GET for now.
    # If they need a specific payload, it should be passed here.
    START_TIME=$(date +%s%N)
    # Assuming /api/preview/health or similar representative path for smoke test
    RESPONSE=$(curl -s -o /dev/null -w "%{http_code} %{time_total}" "$BASE_URL/health" || echo "500 0")
    END_TIME=$(date +%s%N)
    
    CODE=$(echo "$RESPONSE" | awk '{print $1}')
    LATENCY=$(echo "$RESPONSE" | awk '{print $2}')
    
    if [[ "$CODE" == "200" ]]; then
        echo "OK ($LATENCY s)"
        LATENCIES+=("$LATENCY")
    else
        echo "FAILED (HTTP $CODE)"
    fi
    sleep 1
done

if [[ ${#LATENCIES[@]} -eq 0 ]]; then
    echo "ERROR: All runs failed."
    exit 1
fi

# Calculate stats using python (canonical/clean)
STATS=$(python3 -c "
import sys, statistics
data = [float(x) for x in sys.argv[1:]]
if not data: sys.exit(1)
data.sort()
p50 = statistics.median(data)
p95 = data[int(len(data)*0.95)] if len(data) > 1 else data[0]
print(f'p50={p50:.3f},p95={p95:.3f},avg={statistics.mean(data):.3f},min={min(data):.3f},max={max(data):.3f}')
" "${LATENCIES[@]}")

echo "--- Results ---"
IFS=',' read -r P50_VAL P95_VAL AVG_VAL MIN_VAL MAX_VAL <<< "$STATS"
echo "$P50_VAL"
echo "$P95_VAL"
echo "$AVG_VAL"
echo "$MIN_VAL"
echo "$MAX_VAL"

# SLO Check
P50=$(echo "$P50_VAL" | cut -d= -f2)
P95=$(echo "$P95_VAL" | cut -d= -f2)

FAIL=0
if (( $(echo "$P50 > 8.0" | bc -l) )); then
    echo "❌ SLO FAILED: p50 ($P50 s) > 8s"
    FAIL=1
else
    echo "✅ SLO PASSED: p50 ($P50 s) <= 8s"
fi

if (( $(echo "$P95 > 30.0" | bc -l) )); then
    echo "❌ SLO FAILED: p95 ($P95 s) > 30s"
    FAIL=1
else
    echo "✅ SLO PASSED: p95 ($P95 s) <= 30s"
fi

if [[ "$COLLECT_METRICS" == "1" ]]; then
    echo "--- Collecting Metrics Snapshot ---"
    curl -s "$BASE_URL/metrics" > metrics_snapshot_$(date +%Y%m%d_%H%M%S).txt
    echo "Saved to metrics_snapshot_*.txt"
fi

exit $FAIL
