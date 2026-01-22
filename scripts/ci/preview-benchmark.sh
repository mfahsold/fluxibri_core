#!/usr/bin/env bash
set -euo pipefail

# Portable preview benchmark for montage-ai (infra + app teams)
# Usage: ./scripts/ci/preview-benchmark.sh BASE=http://preview.example.org RUNS=10 [--collect-metrics] [--output ./artifacts]

BASE=${BASE:-http://127.0.0.1:8080}
RUNS=${RUNS:-10}
OUTPUT=${OUTPUT:-./artifacts}
COLLECT_METRICS=false
PROM_URL=${PROM_URL:-http://127.0.0.1:9090}
TIMEOUT_SCRAPE=${TIMEOUT_SCRAPE:-120}

while [[ "$#" -gt 0 ]]; do
  case "$1" in
    --collect-metrics) COLLECT_METRICS=true; shift ;;
    --output) OUTPUT="$2"; shift 2 ;;
    *) shift ;;
  esac
done

mkdir -p "$OUTPUT"
meta_file="$OUTPUT/metadata.yml"
echo "run_time: $(date -u +%Y-%m-%dT%H:%M:%SZ)" > "$meta_file"
echo "base: $BASE" >> "$meta_file"
echo "runs: $RUNS" >> "$meta_file"

echo "Running $RUNS requests against $BASE/preview -> $OUTPUT"
seq 1 "$RUNS" | while read -r i; do
  ts_start=$(date +%s%3N)
  # capture headers + body
  curl -s -w "status=%{http_code} time_total=%{time_total}\n" -o "$OUTPUT/response_${i}.bin" "$BASE/preview" | tee -a "$OUTPUT/raw_curl.txt"
  ts_end=$(date +%s%3N)
  elapsed_ms=$((ts_end - ts_start))
  echo "$i,$elapsed_ms" >> "$OUTPUT/timings.csv"
  sleep 0.5
done

# basic summary
awk -F, '{sum+=$2; a[NR]=$2} END {if (NR>0){asort(a); p50=a[int(NR*0.5)]; p95=a[int(NR*0.95)]; printf("runs=%d mean_ms=%.0f p50_ms=%d p95_ms=%d\n", NR, sum/NR, p50, p95)} else {print "no data"}}' "$OUTPUT/timings.csv" > "$OUTPUT/summary.txt" || true

if [ "$COLLECT_METRICS" = true ]; then
  echo "Collecting Prometheus metrics (waiting up to ${TIMEOUT_SCRAPE}s for data)..."
  # prefer app histogram, fallback to infra prober
  QUERIES=(
    "histogram_quantile(0.5, sum(rate(montage_time_to_preview_seconds_bucket[5m])) by (le))"
    "histogram_quantile(0.95, sum(rate(montage_time_to_preview_seconds_bucket[5m])) by (le))"
    "histogram_quantile(0.5, sum(rate(montage_preview_probe_seconds_bucket[5m])) by (le))"
    "histogram_quantile(0.95, sum(rate(montage_preview_probe_seconds_bucket[5m])) by (le))"
    "sum(rate(montage_proxy_cache_hit_total[5m]))/sum(rate(montage_proxy_cache_request_total[5m]))"
  )

  deadline=$((SECONDS + TIMEOUT_SCRAPE))
  success=false
  while [ $SECONDS -lt $deadline ]; do
    got=0
    for q in "${QUERIES[@]}"; do
      out=$(curl -sS -g "$PROM_URL/api/v1/query?query=$(python3 -c "import urllib.parse as u; print(u.quote('''$q'''))")") || true
      echo "$out" > "$OUTPUT/prom-$(echo $q | tr ' /()' '____' | cut -c1-60).json"
      # check if data present
      if echo "$out" | grep -q '"value"\|"result"'; then
        # crude detection of returned data
        got=$((got+1))
      fi
    done
    if [ "$got" -ge 1 ]; then
      success=true
      break
    fi
    sleep 5
  done
  if [ "$success" = true ]; then
    echo "Prometheus data found — saving queries to $OUTPUT"
  else
    echo "No Prometheus data found within ${TIMEOUT_SCRAPE}s" > "$OUTPUT/prom-wait-failed.txt"
  fi
fi

echo "Artifacts:"
ls -lh "$OUTPUT" || true

echo "Done. Upload $OUTPUT/* to the montage-ai PR / Issue as artifacts (p50/p95 + logs)." 
