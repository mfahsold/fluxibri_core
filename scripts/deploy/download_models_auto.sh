#!/bin/bash
# scripts/deploy/download_models_auto.sh
# Automatically download models for Fluxibri hybrid worker
# Downloads: TinyLlama 1.1B (small, fast) + Mistral 7B (large, quality)

set -euo pipefail

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m'

# Configuration
WORKSPACE_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
LLAMA_MODELS_DIR="$WORKSPACE_DIR/models/llama"
AXERA_MODELS_DIR="$WORKSPACE_DIR/models/axera"

# Create directories
mkdir -p "$LLAMA_MODELS_DIR" "$AXERA_MODELS_DIR"

echo -e "${BLUE}╔════════════════════════════════════════════════════════════════╗${NC}"
echo -e "${BLUE}║  Fluxibri Hybrid Worker - Auto Model Downloader                ║${NC}"
echo -e "${BLUE}║  Raspberry Pi 5 + AX8850 NPU                                  ║${NC}"
echo -e "${BLUE}╚════════════════════════════════════════════════════════════════╝${NC}"
echo ""

# =============================================================================
# MODEL 1: TinyLlama 1.1B (SMALL - FAST)
# =============================================================================

echo -e "${BLUE}[1/2] Downloading TinyLlama 1.1B (SMALL - FAST)${NC}"
echo "  • Size: 637 MB (Q8_0 quantization)"
echo "  • TTFT: ~800ms on Raspberry Pi 5"
echo "  • Token rate: 3-4 tok/s"
echo "  • Use for: Quick testing, lightweight model"
echo ""

TINYLLAMA_MODEL="tinyllama-1.1b-chat-v1.0-q8_0.gguf"
TINYLLAMA_URL="https://huggingface.co/TheBloke/TinyLlama-1.1B-Chat-v1.0-GGUF/resolve/main/$TINYLLAMA_MODEL"

if [ ! -f "$LLAMA_MODELS_DIR/$TINYLLAMA_MODEL" ]; then
    echo -e "${YELLOW}Downloading $TINYLLAMA_MODEL...${NC}"
    cd "$LLAMA_MODELS_DIR"
    
    # Try wget with timeout
    if wget -q --show-progress --timeout=30 "$TINYLLAMA_URL" -O "$TINYLLAMA_MODEL" 2>/dev/null; then
        echo -e "${GREEN}✓ Downloaded: $TINYLLAMA_MODEL${NC}"
    else
        echo -e "${YELLOW}⚠ Could not download TinyLlama (network issue)${NC}"
        echo -e "${YELLOW}  Download manually from: $TINYLLAMA_URL${NC}"
    fi
else
    echo -e "${GREEN}✓ Already exists: $TINYLLAMA_MODEL${NC}"
fi
echo ""

# =============================================================================
# MODEL 2: Mistral 7B Q4 (LARGE - QUALITY)
# =============================================================================

echo -e "${BLUE}[2/2] Downloading Mistral 7B Q4 (LARGE - QUALITY)${NC}"
echo "  • Size: 4.2 GB (Q4_K_M quantization)"
echo "  • TTFT: ~2-3 seconds on Raspberry Pi 5"
echo "  • Token rate: 2-3 tok/s"
echo "  • Use for: Production, better answer quality"
echo ""

MISTRAL_MODEL="mistral-7b-instruct-v0.2.Q4_K_M.gguf"
MISTRAL_URL="https://huggingface.co/TheBloke/Mistral-7B-Instruct-v0.2-GGUF/resolve/main/$MISTRAL_MODEL"

if [ ! -f "$LLAMA_MODELS_DIR/$MISTRAL_MODEL" ]; then
    echo -e "${YELLOW}Downloading $MISTRAL_MODEL...${NC}"
    echo -e "${YELLOW}(This will take 10-15 minutes on a typical internet connection)${NC}"
    cd "$LLAMA_MODELS_DIR"
    
    # Try wget with timeout
    if wget -q --show-progress --timeout=120 "$MISTRAL_URL" -O "$MISTRAL_MODEL" 2>/dev/null; then
        echo -e "${GREEN}✓ Downloaded: $MISTRAL_MODEL${NC}"
    else
        echo -e "${YELLOW}⚠ Could not download Mistral (network issue or too slow)${NC}"
        echo -e "${YELLOW}  Download manually from: $MISTRAL_URL${NC}"
    fi
else
    echo -e "${GREEN}✓ Already exists: $MISTRAL_MODEL${NC}"
fi
echo ""

# =============================================================================
# SUMMARY
# =============================================================================

echo -e "${BLUE}════════════════════════════════════════════════════════════════${NC}"
echo -e "${GREEN}✓ Model Directory:${NC}"
echo "  Location: $LLAMA_MODELS_DIR/"
echo ""
ls -lh "$LLAMA_MODELS_DIR/" 2>/dev/null || echo "  (directory empty)"
echo ""

echo -e "${GREEN}✓ Models Available:${NC}"
[ -f "$LLAMA_MODELS_DIR/$TINYLLAMA_MODEL" ] && echo "  ✓ TinyLlama 1.1B (small, fast)" || echo "  ✗ TinyLlama 1.1B (not downloaded)"
[ -f "$LLAMA_MODELS_DIR/$MISTRAL_MODEL" ] && echo "  ✓ Mistral 7B Q4 (large, quality)" || echo "  ✗ Mistral 7B Q4 (not downloaded)"
echo ""

echo -e "${YELLOW}NEXT: Build llama-server${NC}"
echo "  cd third_party/llama.cpp"
echo "  cmake -B build -DGGML_OPENMP=ON"
echo "  make -C build -j4"
echo ""

echo -e "${YELLOW}THEN: Start inference with TinyLlama (quick test):${NC}"
echo "  ./third_party/llama.cpp/build/bin/llama-server \\"
echo "    --model $LLAMA_MODELS_DIR/$TINYLLAMA_MODEL \\"
echo "    --port 8126 --threads 4 --ctx-size 2048 -ngl 0"
echo ""

echo -e "${YELLOW}OR: Start inference with Mistral (better quality):${NC}"
echo "  ./third_party/llama.cpp/build/bin/llama-server \\"
echo "    --model $LLAMA_MODELS_DIR/$MISTRAL_MODEL \\"
echo "    --port 8126 --threads 4 --ctx-size 2048 -ngl 0"
echo ""

echo -e "${BLUE}════════════════════════════════════════════════════════════════${NC}"
