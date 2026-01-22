#!/usr/bin/env bash
# Simple concurrent load generator for montage preview
set -euo pipefail
DURATION=${DURATION:-600}   # seconds
WORKERS=${WORKERS:-20}
URL=${URL:-http://127.0.0.1:8080/preview}
OUTDIR=${OUTDIR:-/tmp/preview-load-$(date -u +%Y%m%dT%H%M%SZ)}
mkdir -p "$OUTDIR"

echo "load: workers=$WORKERS duration=${DURATION}s url=$URL out=$OUTDIR"

worker() {
  local id=$1
  local end=$((SECONDS + DURATION))
  while [ $SECONDS -lt $end ]; do
    START=$(date +%s%3N)
    HTTP=$(curl -s -o /dev/null -w "%{http_code} %{time_total}" "$URL" || echo "000 9999")
    END=$(date +%s%3N)
    ELAPSED=$((END-START))
    echo "$id,$HTTP,$ELAPSED" >> "$OUTDIR/requests.csv"
  done
}

for i in $(seq 1 $WORKERS); do
  worker $i &
done
wait

echo "done; artifacts: $OUTDIR" 
