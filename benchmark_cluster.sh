#!/bin/sh
# Benchmark Script for Fluxibri Cluster

RUN_BENCH() {
    TIER="$1"
    HOST="$2"
    MODEL="$3"
    PROMPT="$4"
    MAX_TOKENS="$5"

    echo "\n========================================================"
    echo "BENCHMARKING: $TIER"
    echo "URL: $HOST"
    echo "Model: $MODEL"
    echo "Task: $PROMPT"
    echo "--------------------------------------------------------"

    # JSON Payload
    PAYLOAD=$(cat <<JSON
{
  "model": "$MODEL",
  "messages": [
    {"role": "user", "content": "$PROMPT"}
  ],
  "max_tokens": $MAX_TOKENS
}
JSON
)

    # Request
    RESPONSE=$(curl -s "$HOST/v1/chat/completions"       -H "Content-Type: application/json"       -d "$PAYLOAD")

    # Metrics Extraction
    # Using python/jq if available, falling back to grep/sed hacks for raw alpine
    
    # Try to extract content snippet
    CONTENT=$(echo "$RESPONSE" | grep -o '"content":"[^"]*' | cut -d'"' -f4 | head -c 100)
    
    # Extract Timings
    # content_tokens = predicted_n
    TOKENS=$(echo "$RESPONSE" | grep -o '"predicted_n":[0-9]*' | cut -d':' -f2)
    MS=$(echo "$RESPONSE" | grep -o '"predicted_ms":[0-9.]*' | cut -d':' -f2)
    
    # Prompt Timings
    P_TOKENS=$(echo "$RESPONSE" | grep -o '"prompt_n":[0-9]*' | cut -d':' -f2)
    P_MS=$(echo "$RESPONSE" | grep -o '"prompt_ms":[0-9.]*' | cut -d':' -f2)

    echo "Response Snippet: $CONTENT..."
    
    if [ -n "$TOKENS" ] && [ -n "$MS" ]; then
        # Calculate T/s using awk
        TPS=$(awk "BEGIN {printf \"%.2f\", $TOKENS / ($MS / 1000)}")
        echo "Generation: $TOKENS tokens in $MS ms"
        echo ">> SPEED: $TPS tokens/sec <<"
    else
        echo "⚠️  No timing data found. Raw Response:"
        echo "$RESPONSE"
    fi
    
    if [ -n "$P_TOKENS" ] && [ -n "$P_MS" ]; then
        PTPS=$(awk "BEGIN {printf \"%.2f\", $P_TOKENS / ($P_MS / 1000)}")
        echo "Prompt Proc: $P_TOKENS tokens in $P_MS ms"
        echo ">> PROMPT SPEED: $PTPS tokens/sec <<"
    fi
}

apk add --no-cache curl >/dev/null 2>&1

# 1. ECO TIER (Jetson Orin - 1.5B)
RUN_BENCH "Eco Tier (Jetson Orin)"   "http://llama-box-api-eco.llama-box-system:8080"   "qwen2.5-1.5b-instruct"   "List the first 10 prime numbers."   100

# 2. PERFORMANCE TIER (AMD 7900 XTX - 7B VL)
RUN_BENCH "Performance Tier (AMD 7900 XTX)"   "http://llama-box-api-performance.llama-box-system:8080"   "performance"   "Describe the visual style of Cyberpunk 2077 in two sentences."   150

# 3. DISTRIBUTED TIER (Cluster RPC - 32B)
RUN_BENCH "Distributed Tier (Cluster RPC)"   "http://llama-box-api-distributed.llama-box-system:8080"   "distributed"   "Explain the difference between TCP and UDP protocols."   200

