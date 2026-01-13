#!/usr/bin/env bash
# Run a quick vLLM benchmark against a running HTTP server.
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"

flux_require_command curl jq bc

URL=${1:-http://localhost:8000}
PROMPT=${PROMPT:-Benchmark}

start=$(date +%s.%N)
resp=$(curl -sf -X POST "$URL/generate" -H 'Content-Type: application/json' \
  -d '{"prompt":"'"$PROMPT"'","stream":false}')
end=$(date +%s.%N)

elapsed=$(echo "$end - $start" | bc -l)
TOKENS=$(echo "$resp" | jq '[.tokens] | flatten | length')
TPS=$(echo "scale=2; $TOKENS / $elapsed" | bc -l)

printf 'Tokens per second: %s\n' "$TPS"
text=$(echo "$resp" | jq -r '.text // .outputs[0].text // ""')
[[ -n $text ]] && printf 'First output: %s\n' "$text"
