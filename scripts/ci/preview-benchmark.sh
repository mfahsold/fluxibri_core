#!/usr/bin/env bash
#
# preview-benchmark.sh - Run Montage-AI preview fast-path benchmarks
#
# This script runs a series of preview generation requests against a Montage-AI
# instance and collects performance metrics for SLO verification.
#
# Usage:
#   BASE_URL=http://montage-ai.fluxibri.lan RUNS=10 ./preview-benchmark.sh
#
# Environment Variables:
#   BASE_URL      - Base URL for Montage-AI service (default: http://localhost:8080)
#   NUM_RUNS      - Number of benchmark iterations (default: 10)
#   FFMPEG_HWACCEL - Hardware acceleration mode (default: none)
#
# Outputs:
#   benchmark-results.json  - Raw benchmark data (JSON)
#   benchmark-summary.txt   - Human-readable summary
#   metrics-snapshot.txt    - /metrics endpoint snapshot

set -euo pipefail

# Configuration
BASE_URL="${BASE_URL:-http://localhost:8080}"
NUM_RUNS="${NUM_RUNS:-10}"
FFMPEG_HWACCEL="${FFMPEG_HWACCEL:-none}"

# Output files
RESULTS_FILE="benchmark-results.json"
SUMMARY_FILE="benchmark-summary.txt"
METRICS_FILE="metrics-snapshot.txt"
ERROR_LOG="benchmark-error.log"

# Colors
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
RED='\033[0;31m'
NC='\033[0m' # No Color

log() {
    echo -e "${GREEN}[$(date +'%Y-%m-%d %H:%M:%S')]${NC} $*"
}

warn() {
    echo -e "${YELLOW}[$(date +'%Y-%m-%d %H:%M:%S')] WARN:${NC} $*"
}

error() {
    echo -e "${RED}[$(date +'%Y-%m-%d %H:%M:%S')] ERROR:${NC} $*" >&2
}

# Check if service is accessible
log "Checking service accessibility: ${BASE_URL}"
if ! curl -sf "${BASE_URL}/api/status" > /dev/null; then
    error "Service not accessible at ${BASE_URL}"
    error "Please verify the service is running and the URL is correct"
    exit 1
fi

log "Service is accessible"

# Fetch /metrics snapshot
log "Fetching /metrics snapshot..."
if curl -sf "${BASE_URL}/metrics" > "${METRICS_FILE}"; then
    log "Metrics snapshot saved to ${METRICS_FILE}"
else
    warn "Failed to fetch /metrics endpoint"
fi

# Initialize results array
echo "[]" > "${RESULTS_FILE}"

# Run benchmarks
log "Running ${NUM_RUNS} preview generation benchmarks..."
total_time=0
success_count=0
failure_count=0

for i in $(seq 1 "${NUM_RUNS}"); do
    log "Run ${i}/${NUM_RUNS}..."
    
    start_time=$(date +%s.%N)
    
    # Make preview request (adjust payload as needed)
    response=$(curl -sf -X POST "${BASE_URL}/api/preview/generate" \
        -H "Content-Type: application/json" \
        -d '{"video_url": "test-video.mp4", "duration": 5}' \
        2>&1) || {
        error "Preview generation failed on run ${i}"
        echo "${response}" >> "${ERROR_LOG}"
        ((failure_count++))
        continue
    }
    
    end_time=$(date +%s.%N)
    duration=$(echo "${end_time} - ${start_time}" | bc)
    total_time=$(echo "${total_time} + ${duration}" | bc)
    ((success_count++))
    
    # Append to results
    log "Run ${i} completed in ${duration}s"
    echo "{\"run\": ${i}, \"duration_seconds\": ${duration}, \"status\": \"success\"}" | \
        jq -s '. + input' "${RESULTS_FILE}" > "${RESULTS_FILE}.tmp" && \
        mv "${RESULTS_FILE}.tmp" "${RESULTS_FILE}"
done

# Calculate statistics
log "Calculating statistics..."
if command -v jq &> /dev/null; then
    avg_time=$(jq '[.[].duration_seconds] | add / length' "${RESULTS_FILE}")
    min_time=$(jq '[.[].duration_seconds] | min' "${RESULTS_FILE}")
    max_time=$(jq '[.[].duration_seconds] | max' "${RESULTS_FILE}")
    
    # Calculate p50 and p95 (approximate)
    p50=$(jq '[.[].duration_seconds] | sort | .[length/2 | floor]' "${RESULTS_FILE}")
    p95=$(jq '[.[].duration_seconds] | sort | .[(length * 0.95) | floor]' "${RESULTS_FILE}")
else
    warn "jq not found, skipping statistics calculation"
    avg_time="N/A"
    min_time="N/A"
    max_time="N/A"
    p50="N/A"
    p95="N/A"
fi

# Write summary
cat > "${SUMMARY_FILE}" << EOF_SUMMARY
Montage-AI Preview Benchmark Summary
=====================================

Configuration:
  Base URL: ${BASE_URL}
  Runs: ${NUM_RUNS}
  FFMPEG_HWACCEL: ${FFMPEG_HWACCEL}

Results:
  Success: ${success_count}
  Failures: ${failure_count}
  Success Rate: $(echo "scale=2; ${success_count} * 100 / ${NUM_RUNS}" | bc)%

Performance:
  Average: ${avg_time}s
  Min: ${min_time}s
  Max: ${max_time}s
  p50 (median): ${p50}s
  p95: ${p95}s

SLO Targets (for reference):
  p50 < 1.5s (1500ms)
  p95 < 2.5s (2500ms)
  Success Rate > 99%

Status: $(if [ "${failure_count}" -eq 0 ] && [ "$(echo "${p50} < 1.5" | bc)" -eq 1 ]; then echo "PASS"; else echo "REVIEW REQUIRED"; fi)
EOF_SUMMARY

# Print summary
cat "${SUMMARY_FILE}"

# Exit with appropriate code
if [ "${failure_count}" -gt 0 ]; then
    error "Benchmark completed with ${failure_count} failures"
    exit 1
fi

log "Benchmark completed successfully"
exit 0
