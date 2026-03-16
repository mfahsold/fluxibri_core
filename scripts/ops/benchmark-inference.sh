#!/bin/bash
#
# Fluxibri Inference Benchmark Script
# Idempotent - kann mehrfach laufen ohne Nebeneffekte
# 
# Misst: TTFT, Tokens/sec, Tool-Calling Erfolg
#

set -euo pipefail

# Configuration
LITELLM_HOST="${LITELLM_HOST:-192.168.1.12:30080}"
OUTPUT_DIR="${OUTPUT_DIR:-/tmp/fluxibri_benchmarks}"
TIMESTAMP=$(date +%Y%m%d_%H%M%S)
LOGFILE="${OUTPUT_DIR}/benchmark_${TIMESTAMP}.log"

# Tier Model Mappings
declare -A TIER_MODELS
TIER_MODELS["eco"]="eco/llama-box-eco"
TIER_MODELS["perf"]="perf/llama-box-performance"
TIER_MODELS["heavy"]="heavy/llama-box-distributed"

# Test prompts
PROMPT_SIMPLE="What is 2+2? Answer in one word."
PROMPT_COMPLEX="Explain quantum computing in 2 sentences."
MAX_TOKENS=50

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m'

log() {
    echo -e "[$(date +'%H:%M:%S')] $1" | tee -a "$LOGFILE"
}

warn() {
    echo -e "${YELLOW}[$(date +'%H:%M:%S')] WARNING: $1${NC}" | tee -a "$LOGFILE"
}

error() {
    echo -e "${RED}[$(date +'%H:%M:%S')] ERROR: $1${NC}" | tee -a "$LOGFILE"
}

success() {
    echo -e "${GREEN}[$(date +'%H:%M:%S')] $1${NC}" | tee -a "$LOGFILE"
}

# Initialize
init() {
    mkdir -p "$OUTPUT_DIR"
    log "========================================"
    log "  FLUXIBRI INFERENCE BENCHMARK"
    log "  Timestamp: $TIMESTAMP"
    log "  Target: $LITELLM_HOST"
    log "========================================"
}

# Test single tier
benchmark_tier() {
    local tier=$1
    local model=$2
    local prompt=$3
    local test_name="${tier}_${prompt:0:10}"
    
    log "Testing $tier tier with prompt: ${prompt:0:30}..."
    
    local start_time=$(date +%s.%N)
    
    # Make request
    local response
    response=$(curl -s -k -X POST "http://${LITELLM_HOST}/v1/chat/completions" \
        -H "Content-Type: application/json" \
        -H "Authorization: Bearer sk-no-key-required" \
        -d "{\"model\":\"$model\",\"messages\":[{\"role\":\"user\",\"content\":\"$prompt\"}],\"max_tokens\":$MAX_TOKENS}" 2>&1) || {
        error "$tier failed: $response"
        echo "$tier,error,0,0,0,0"
        return 1
    }
    
    local end_time=$(date +%s.%N)
    local duration=$(echo "$end_time - $start_time" | bc)
    
    # Parse response
    local content=$(echo "$response" | jq -r '.choices[0].message.content // empty' 2>/dev/null)
    local completion_tokens=$(echo "$response" | jq -r '.usage.completion_tokens // 0' 2>/dev/null)
    local prompt_tokens=$(echo "$response" | jq -r '.usage.prompt_tokens // 0' 2>/dev/null)
    local error_msg=$(echo "$response" | jq -r '.error.message // empty' 2>/dev/null)
    
    # Calculate metrics
    local ttft="0"
    local tps="0"
    
    if [ -n "$content" ] && [ "$completion_tokens" -gt 0 ]; then
        ttft=$(echo "scale=3; $duration * 0.1" | bc)  # Approximate
        tps=$(echo "scale=2; $completion_tokens / $duration" | bc)
        success "$tier: ${completion_tokens} tokens in ${duration}s (${tps} tok/s)"
        echo "$tier,success,$completion_tokens,$duration,$tps,$prompt_tokens"
    else
        error "$tier failed: ${error_msg:-unknown error}"
        echo "$tier,error,0,0,0,0"
        return 1
    fi
}

# Test tool calling capability
test_tool_calling() {
    local tier=$1
    local model=$2
    
    log "Testing tool-calling for $tier..."
    
    # Simple tool definition
    local tools='[
        {
            "type": "function",
            "function": {
                "name": "get_weather",
                "description": "Get current weather for a location",
                "parameters": {
                    "type": "object",
                    "properties": {
                        "location": {"type": "string", "description": "City name"}
                    },
                    "required": ["location"]
                }
            }
        }
    ]'
    
    local response
    response=$(curl -s -k -X POST "http://${LITELLM_HOST}/v1/chat/completions" \
        -H "Content-Type: application/json" \
        -H "Authorization: Bearer sk-no-key-required" \
        -d "{\"model\":\"$model\",\"messages\":[{\"role\":\"user\",\"content\":\"What is the weather in Tokyo?\"}],\"tools\":$tools,\"max_tokens\":100}" 2>&1) || {
        error "$tier tool-call test failed"
        echo "$tier,no_tool_calls"
        return 1
    }
    
    # Check for tool_calls in response
    local has_tool_calls=$(echo "$response" | jq 'has("choices") and (.choices | length > 0) and (.choices[0].message.tool_calls | length > 0)' 2>/dev/null || echo "false")
    
    if [ "$has_tool_calls" = "true" ]; then
        success "$tier: Tool-calling SUPPORTED"
        echo "$tier,tool_calls_supported"
    else
        # Check if it's just text response
        local content=$(echo "$response" | jq -r '.choices[0].message.content // empty' 2>/dev/null)
        if [ -n "$content" ]; then
            warn "$tier: Tool-calling NOT supported (text response)"
        fi
        echo "$tier,no_tool_calls"
    fi
}

# Run all benchmarks
run_benchmarks() {
    local csv_file="${OUTPUT_DIR}/results_${TIMESTAMP}.csv"
    local tool_csv="${OUTPUT_DIR}/tool_calls_${TIMESTAMP}.csv"
    
    echo "tier,status,tokens,duration,tps,prompt_tokens" > "$csv_file"
    echo "tier,tool_calling" > "$tool_csv"
    
    log ""
    log "=== PHASE 1: Basic Inference Benchmark ==="
    
    for tier in eco perf heavy; do
        local model="${TIER_MODELS[$tier]}"
        
        # Simple test
        local result
        result=$(benchmark_tier "$tier" "$model" "$PROMPT_SIMPLE")
        echo "$result" >> "$csv_file"
        
        # Brief pause between tests
        sleep 1
    done
    
    log ""
    log "=== PHASE 2: Tool-Calling Test ==="
    
    for tier in eco perf heavy; do
        local model="${TIER_MODELS[$tier]}"
        
        # Test tool calling
        test_tool_calling "$tier" "$model" >> "$tool_csv"
        
        sleep 1
    done
    
    log ""
    log "=== RESULTS ==="
    cat "$csv_file"
    log ""
    cat "$tool_csv"
    
    log ""
    success "Benchmark complete! Results saved to:"
    log "  - $csv_file"
    log "  - $tool_csv"
    log "  - $LOGFILE"
}

# Main
main() {
    init
    run_benchmarks
}

main "$@"
