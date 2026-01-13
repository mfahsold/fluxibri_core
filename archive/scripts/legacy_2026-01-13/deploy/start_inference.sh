#!/bin/bash
# scripts/deploy/start_inference.sh
# Build llama-server and start inference endpoint

set -euo pipefail

# Colors
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m'

WORKSPACE_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
LLAMACPP_DIR="$WORKSPACE_DIR/third_party/llama.cpp"
MODELS_DIR="$WORKSPACE_DIR/models/llama"

echo -e "${BLUE}╔════════════════════════════════════════════════════════════════╗${NC}"
echo -e "${BLUE}║  Fluxibri - Start Inference Endpoint                           ║${NC}"
echo -e "${BLUE}║  Build llama-server and start on port 8126                    ║${NC}"
echo -e "${BLUE}╚════════════════════════════════════════════════════════════════╝${NC}"
echo ""

# Step 1: Check if llama.cpp exists
echo -e "${BLUE}[Step 1/3] Checking llama.cpp...${NC}"

if [ ! -d "$LLAMACPP_DIR" ]; then
    echo -e "${YELLOW}✗ llama.cpp not found at: $LLAMACPP_DIR${NC}"
    echo "  Clone it: git submodule update --init --recursive"
    exit 1
fi

echo -e "${GREEN}✓ llama.cpp found: $LLAMACPP_DIR${NC}"
echo ""

# Step 2: Check if llama-server binary exists
echo -e "${BLUE}[Step 2/3] Checking llama-server binary...${NC}"

LLAMASERVER="$LLAMACPP_DIR/build/bin/llama-server"

if [ ! -f "$LLAMASERVER" ]; then
    echo -e "${YELLOW}Building llama-server...${NC}"
    echo "  (this may take 5-10 minutes on Raspberry Pi 5)"
    echo ""
    
    cd "$LLAMACPP_DIR"
    cmake -B build -DGGML_OPENMP=ON
    make -C build -j4
    
    if [ ! -f "$LLAMASERVER" ]; then
        echo -e "${YELLOW}✗ Build failed${NC}"
        exit 1
    fi
fi

echo -e "${GREEN}✓ llama-server ready: $LLAMASERVER${NC}"
echo ""

# Step 3: Select and start model
echo -e "${BLUE}[Step 3/3] Starting inference...${NC}"
echo ""

# Find available models
TINYLLAMA="$MODELS_DIR/tinyllama-1.1b-chat-v1.0-q8_0.gguf"
MISTRAL="$MODELS_DIR/mistral-7b-instruct-v0.2.Q4_K_M.gguf"

if [ -f "$TINYLLAMA" ]; then
    echo -e "${GREEN}✓ TinyLlama 1.1B available${NC}"
    DEFAULT_MODEL="$TINYLLAMA"
    MODEL_NAME="TinyLlama 1.1B (FAST)"
elif [ -f "$MISTRAL" ]; then
    echo -e "${GREEN}✓ Mistral 7B available${NC}"
    DEFAULT_MODEL="$MISTRAL"
    MODEL_NAME="Mistral 7B (QUALITY)"
else
    echo -e "${YELLOW}✗ No models found in $MODELS_DIR${NC}"
    echo "  Download with: bash scripts/deploy/download_models_auto.sh"
    exit 1
fi

echo ""
echo -e "${YELLOW}Selected Model: $MODEL_NAME${NC}"
echo "  File: $(basename "$DEFAULT_MODEL")"
echo "  Size: $(du -h "$DEFAULT_MODEL" | cut -f1)"
echo ""

echo -e "${BLUE}════════════════════════════════════════════════════════════════${NC}"
echo -e "${GREEN}🚀 Starting llama-server${NC}"
echo -e "${BLUE}════════════════════════════════════════════════════════════════${NC}"
echo ""

echo "Config:"
echo "  Model: $DEFAULT_MODEL"
echo "  Port: 8126"
echo "  Threads: 4"
echo "  Context: 2048"
echo ""

echo "Command:"
echo "  $LLAMASERVER \\"
echo "    --model $DEFAULT_MODEL \\"
echo "    --port 8126 \\"
echo "    --threads 4 \\"
echo "    --ctx-size 2048 \\"
echo "    -ngl 0"
echo ""

echo -e "${YELLOW}Server starting on http://localhost:8126${NC}"
echo -e "${YELLOW}Test with: curl -s http://localhost:8126/health | jq .${NC}"
echo ""

# Start server
exec "$LLAMASERVER" \
  --model "$DEFAULT_MODEL" \
  --port 8126 \
  --threads 4 \
  --ctx-size 2048 \
  -ngl 0
