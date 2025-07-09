#!/usr/bin/env bash
# Run a quick vLLM benchmark against a running HTTP server.
# Usage: ./scripts/run_vllm_benchmark.sh [url]
set -euo pipefail
cd "$(dirname "$0")/.."

URL=${1:-http://localhost:8000}
PROMPT=${PROMPT:-Benchmark}

start=$(date +%s.%N)
resp=$(curl -sf -X POST "$URL/generate" -H 'Content-Type: application/json' \
  -d '{"prompt":"'"$PROMPT"'","stream":false}')
end=$(date +%s.%N)

elapsed=$(echo "$end - $start" | bc -l)
TOKENS=$(echo "$resp" | jq '[.tokens] | flatten | length')
TPS=$(echo "scale=2; $TOKENS / $elapsed" | bc -l)

echo "Model load time: N/A"
echo "Tokens per second: $TPS"
echo "First output: $(echo "$resp" | jq -r '.text // .outputs[0].text')"
