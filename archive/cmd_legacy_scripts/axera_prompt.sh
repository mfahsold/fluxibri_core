#!/bin/bash
# Axera Quick Prompt - Works with any available inference backend
# Fallback chain: Ollama → LocalAI → Direct llama.cpp

set -e

MODEL="${AXERA_MODEL:-mistral}"
PROMPT="$@"
VERBOSE="${VERBOSE:-0}"

if [ -z "$PROMPT" ]; then
    cat <<'EOF'
╔════════════════════════════════════════════════════════════════════════╗
║                   AXERA QUICK PROMPT TOOL                             ║
║                  (Works with any backend)                             ║
╚════════════════════════════════════════════════════════════════════════╝

Usage: axera_prompt.sh "your prompt here"

Examples:
  axera_prompt.sh "What is 2+2?"
  axera_prompt.sh "Explain quantum computing"
  VERBOSE=1 axera_prompt.sh "Hello"

Environment:
  AXERA_MODEL     - Model to use (default: mistral)
  AXERA_API_ADDR  - Ollama API URL (default: http://localhost:11434)
  VERBOSE         - Enable verbose output (default: 0)

Supported Backends (auto-detected):
  1. Ollama (http://localhost:11434)
  2. LocalAI (http://localhost:8080)
  3. Direct llama.cpp inference

EOF
    exit 1
fi

# Try Ollama
try_ollama() {
    if [ "$VERBOSE" = "1" ]; then
        echo "[*] Trying Ollama backend..." >&2
    fi
    
    OLLAMA_URL="${AXERA_API_ADDR:-http://localhost:11434}"
    
    # Check if Ollama is running
    if ! timeout 2 curl -s "$OLLAMA_URL/api/tags" >/dev/null 2>&1; then
        return 1
    fi
    
    if [ "$VERBOSE" = "1" ]; then
        echo "[+] Ollama is running" >&2
    fi
    
    # Try to send the prompt
    RESPONSE=$(curl -s -X POST "$OLLAMA_URL/api/generate" \
        -H "Content-Type: application/json" \
        --max-time 120 \
        -d "{
            \"model\": \"$MODEL\",
            \"prompt\": $(echo "$PROMPT" | jq -R -s '.'),
            \"stream\": false,
            \"temperature\": 0.7
        }" 2>/dev/null || echo "")
    
    if [ -z "$RESPONSE" ]; then
        return 1
    fi
    
    # Extract result - handle both .response and .content fields
    RESULT=$(echo "$RESPONSE" | python3 -c "
import sys, json
try:
    data = json.load(sys.stdin)
    print(data.get('response', data.get('content', '')))
except:
    print('')
" 2>/dev/null)
    
    if [ -n "$RESULT" ]; then
        echo "$RESULT"
        return 0
    fi
    
    return 1
}

# Try LocalAI (OpenAI-compatible API)
try_localai() {
    if [ "$VERBOSE" = "1" ]; then
        echo "[*] Trying LocalAI backend..." >&2
    fi
    
    LOCALAI_URL="http://localhost:8080"
    
    # Check if LocalAI is running
    if ! timeout 2 curl -s "$LOCALAI_URL/v1/models" >/dev/null 2>&1; then
        return 1
    fi
    
    if [ "$VERBOSE" = "1" ]; then
        echo "[+] LocalAI is running" >&2
    fi
    
    # Send prompt via OpenAI-compatible API
    RESPONSE=$(curl -s -X POST "$LOCALAI_URL/v1/chat/completions" \
        -H "Content-Type: application/json" \
        --max-time 120 \
        -d "{
            \"model\": \"$MODEL\",
            \"messages\": [{\"role\": \"user\", \"content\": $(echo "$PROMPT" | jq -R -s '.')}],
            \"temperature\": 0.7,
            \"max_tokens\": 256,
            \"stream\": false
        }" 2>/dev/null || echo "")
    
    if [ -z "$RESPONSE" ]; then
        return 1
    fi
    
    # Extract content from choices[0].message.content
    RESULT=$(echo "$RESPONSE" | python3 -c "
import sys, json
try:
    data = json.load(sys.stdin)
    print(data['choices'][0]['message']['content'])
except:
    print('')
" 2>/dev/null)
    
    if [ -n "$RESULT" ]; then
        echo "$RESULT"
        return 0
    fi
    
    return 1
}

# Direct llama.cpp inference as last resort
try_llama_cpp() {
    if [ "$VERBOSE" = "1" ]; then
        echo "[*] Trying direct llama.cpp inference..." >&2
    fi
    
    # Look for llama binaries in common locations
    LLAMA_PATHS=(
        "/home/codeai/fluxibri_core/third_party/llama.cpp/build/bin/llama-cli"
        "/usr/local/bin/llama-cli"
        "/usr/bin/llama-cli"
        "$(which llama-cli 2>/dev/null || echo '')"
    )
    
    LLAMA_CLI=""
    for path in "${LLAMA_PATHS[@]}"; do
        if [ -x "$path" ]; then
            LLAMA_CLI="$path"
            break
        fi
    done
    
    if [ -z "$LLAMA_CLI" ]; then
        return 1
    fi
    
    if [ "$VERBOSE" = "1" ]; then
        echo "[+] Found llama-cli at $LLAMA_CLI" >&2
    fi
    
    MODEL_PATH="$HOME/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf"
    
    if [ ! -f "$MODEL_PATH" ]; then
        return 1
    fi
    
    if [ "$VERBOSE" = "1" ]; then
        echo "[+] Using model: $MODEL_PATH" >&2
    fi
    
    # Run inference
    RESULT=$("$LLAMA_CLI" \
        -m "$MODEL_PATH" \
        -n 256 \
        -t 4 \
        -ngl 99 \
        -temp 0.7 \
        -p "$PROMPT" \
        2>/dev/null || echo "")
    
    if [ -n "$RESULT" ]; then
        echo "$RESULT"
        return 0
    fi
    
    return 1
}

# Main execution
if [ "$VERBOSE" = "1" ]; then
    echo "Prompt: $PROMPT" >&2
    echo "Trying backends..." >&2
fi

# Try each backend in order
echo ""
echo "========================================================================"
echo "Query: $PROMPT"
echo "========================================================================"
echo ""

if try_ollama; then
    echo ""
    echo "========================================================================"
    echo ""
    exit 0
elif try_localai; then
    echo ""
    echo "========================================================================"
    echo ""
    exit 0
elif try_llama_cpp; then
    echo ""
    echo "========================================================================"
    echo ""
    exit 0
else
    echo ""
    echo "========================================================================"
    echo "❌ No inference backend available!"
    echo ""
    echo "Available options:"
    echo "  1. Start Ollama: ollama serve"
    echo "  2. Start LocalAI: localai start"
    echo "  3. Build llama.cpp: cd third_party/llama.cpp && make"
    echo ""
    echo "========================================================================"
    echo ""
    exit 1
fi
