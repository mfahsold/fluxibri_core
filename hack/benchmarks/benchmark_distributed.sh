#!/bin/sh
apk add --no-cache curl >/dev/null 2>&1

echo "BENCHMARKING: Distributed Tier (Cluster RPC)"
echo "--------------------------------------------"

PAYLOAD='{"model": "distributed", "messages": [{"role": "user", "content": "Explain the difference between TCP and UDP protocols."}], "max_tokens": 150}'

START=$(date +%s)
RESPONSE=$(curl -s "http://llama-box-api-distributed.llama-box-system:8080/v1/chat/completions"   -H "Content-Type: application/json"   -d "$PAYLOAD")
END=$(date +%s)

echo "Total Time: $((END-START)) seconds"
echo "$RESPONSE" | grep -o '"predicted_n":[0-9]*'
echo "$RESPONSE" | grep -o '"predicted_ms":[0-9.]*'
