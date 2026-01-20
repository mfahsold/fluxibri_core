#!/usr/bin/env bash
set -euo pipefail

# Send dummy energy signals to the API server to exercise energy-aware logic
# Usage: scripts/ops/energy_dummy_feed.sh --api http://localhost:8100

API=${1:-${FLUXIBRI_API_URL:-http://localhost:8100}}

echo "Sending dummy energy signals to $API"

curl -s -X POST "$API/v1/chat/completions" \
  -H "Content-Type: application/json" \
  -H "X-Energy-Solar: {\"generation_w\": 2500}" \
  -H "X-Energy-Battery: {\"percent\": 85, \"available_mwh\": 8.5}" \
  -H "X-Energy-Price: {\"eur_kwh\": 0.18}" \
  -d '{"model":"auto","messages":[{"role":"user","content":"Explain renewable energy briefly"}],"stream":false}' | jq . || true

echo "Posted signal: solar=2500W, battery=85%"

curl -s -X POST "$API/v1/chat/completions" \
  -H "Content-Type: application/json" \
  -H "X-Energy-Solar: {\"generation_w\": 0}" \
  -H "X-Energy-Battery: {\"percent\": 15, \"available_mwh\": 1.5}" \
  -H "X-Energy-Price: {\"eur_kwh\": 0.65}" \
  -d '{"model":"auto","messages":[{"role":"user","content":"What is 2+2?"}],"stream":false}' | jq . || true

echo "Posted signal: solar=0W, battery=15%"
