#!/bin/bash
# scripts/deploy/download_models.sh
# Download models for Fluxibri hybrid worker (CPU + NPU)
# Small model (CPU/NPU): TinyLlama 1.1B or Qwen2.5-1.5B
# Large model (CPU fallback): Mistral 7B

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
echo -e "${BLUE}║  Fluxibri Hybrid Worker - Model Downloader                     ║${NC}"
echo -e "${BLUE}║  Raspberry Pi 5 + AX8850 NPU                                  ║${NC}"
echo -e "${BLUE}╚════════════════════════════════════════════════════════════════╝${NC}"
echo ""

# =============================================================================
# LLAMA.CPP MODELS (CPU Fallback)
# =============================================================================

echo -e "${BLUE}[Step 1/3] CPU Fallback Models (llama.cpp GGUF)${NC}"
echo ""

echo -e "${YELLOW}Option 1: TinyLlama 1.1B (SMALL - 637 MB)${NC}"
echo "  • Fastest on Raspberry Pi 5 (CPU-only)"
echo "  • TTFT: ~800-1000ms on 4 cores"
echo "  • Token rate: 3-4 tok/s"
echo "  • Use for: Quick testing, lightweight fallback"
echo ""

echo -e "${YELLOW}Option 2: Mistral 7B Q4 (LARGE - 4 GB)${NC}"
echo "  • Better quality responses"
echo "  • TTFT: ~2000-3000ms on 4 cores"
echo "  • Token rate: 2-3 tok/s"
echo "  • Use for: Production fallback, better accuracy"
echo ""

read -p "Select CPU model (1=TinyLlama, 2=Mistral7B, default=1): " cpu_choice
cpu_choice=${cpu_choice:-1}

case $cpu_choice in
    1)
        echo -e "${GREEN}→ Downloading TinyLlama 1.1B...${NC}"
        CPU_MODEL="tinyllama-1.1b-chat-v1.0-q8_0.gguf"
        CPU_MODEL_URL="https://huggingface.co/TheBloke/TinyLlama-1.1B-Chat-v1.0-GGUF/resolve/main/$CPU_MODEL"
        CPU_MODEL_SIZE="637M"
        ;;
    2)
        echo -e "${GREEN}→ Downloading Mistral 7B Q4...${NC}"
        CPU_MODEL="mistral-7b-instruct-v0.2.Q4_K_M.gguf"
        CPU_MODEL_URL="https://huggingface.co/TheBloke/Mistral-7B-Instruct-v0.2-GGUF/resolve/main/$CPU_MODEL"
        CPU_MODEL_SIZE="4.2GB"
        ;;
    *)
        echo -e "${RED}Invalid choice${NC}"
        exit 1
        ;;
esac

echo "  Model: $CPU_MODEL"
echo "  Size: $CPU_MODEL_SIZE"
echo "  Destination: $LLAMA_MODELS_DIR/"
echo ""

if [ ! -f "$LLAMA_MODELS_DIR/$CPU_MODEL" ]; then
    echo -e "${BLUE}Downloading...${NC}"
    cd "$LLAMA_MODELS_DIR"
    wget -q --show-progress "$CPU_MODEL_URL" -O "$CPU_MODEL"
    echo -e "${GREEN}✓ Downloaded: $CPU_MODEL${NC}"
else
    echo -e "${GREEN}✓ Already exists: $CPU_MODEL${NC}"
fi
echo ""

# =============================================================================
# AXERA NPU MODELS (Primary)
# =============================================================================

echo -e "${BLUE}[Step 2/3] NPU Models (Axera AX8850 ONNX)${NC}"
echo ""

echo -e "${YELLOW}Available NPU Models from AXERA-TECH:${NC}"
echo "  • Qwen2.5-1.5B-Instruct (RECOMMENDED)"
echo "  • MiniCPM-1.2B"
echo "  • SmolLM2-135M"
echo ""

echo -e "${YELLOW}Source: HuggingFace AXERA-TECH Organization${NC}"
echo "  https://huggingface.co/AXERA-TECH"
echo ""

read -p "Download Qwen2.5-1.5B ONNX model? (y/n, default=y): " npu_choice
npu_choice=${npu_choice:-y}

if [ "$npu_choice" = "y" ] || [ "$npu_choice" = "Y" ]; then
    echo -e "${GREEN}→ Downloading Qwen2.5-1.5B (ONNX)...${NC}"
    NPU_MODEL="Qwen2.5-1.5B-Instruct"
    NPU_MODEL_URL="https://huggingface.co/AXERA-TECH/$NPU_MODEL-ONNX/resolve/main"
    
    echo "  Model: $NPU_MODEL (ONNX format)"
    echo "  Size: ~3.2 GB"
    echo "  Destination: $AXERA_MODELS_DIR/"
    echo ""
    
    if [ ! -d "$AXERA_MODELS_DIR/$NPU_MODEL" ]; then
        echo -e "${BLUE}Note: ONNX model download requires HuggingFace CLI${NC}"
        echo "  Install: pip install huggingface-hub"
        echo "  Or download manually from:"
        echo "  $NPU_MODEL_URL"
        echo ""
        echo -e "${YELLOW}For now, using CPU fallback (llama.cpp)${NC}"
        echo -e "${YELLOW}NPU support will be added in Phase 2 (after AXCL SDK setup)${NC}"
    fi
else
    echo -e "${YELLOW}Skipping NPU models (CPU-only mode)${NC}"
fi
echo ""

# =============================================================================
# SUMMARY & NEXT STEPS
# =============================================================================

echo -e "${BLUE}[Step 3/3] Configuration Summary${NC}"
echo ""
echo -e "${GREEN}✓ Models Directory:${NC}"
echo "  CPU (llama.cpp): $LLAMA_MODELS_DIR/"
ls -lh "$LLAMA_MODELS_DIR/" 2>/dev/null || echo "  (empty, download above)"
echo ""

echo -e "${GREEN}✓ Configuration:${NC}"
echo "  LLAMACPP_MODEL_DIR=$LLAMA_MODELS_DIR"
echo "  LLAMACPP_DEFAULT_MODEL=$CPU_MODEL"
echo "  LLAMACPP_HTTP_PORT=8126"
echo "  LLAMACPP_THREADS=4"
echo ""

echo -e "${BLUE}════════════════════════════════════════════════════════════════${NC}"
echo -e "${YELLOW}NEXT STEPS TO TEST INFERENCE:${NC}"
echo ""
echo "1. Build llama-server (if not done):"
echo "   cd third_party/llama.cpp"
echo "   cmake -B build -DGGML_OPENMP=ON"
echo "   make -C build -j4"
echo ""
echo "2. Start llama-server in background:"
echo "   ./third_party/llama.cpp/build/bin/llama-server \\"
echo "     --model $LLAMA_MODELS_DIR/$CPU_MODEL \\"
echo "     --port 8126 \\"
echo "     --threads 4 \\"
echo "     --ctx-size 2048 \\"
echo "     -ngl 0  # CPU-only on Raspberry Pi"
echo ""
echo "3. Test HTTP endpoint (in another terminal):"
echo "   curl -s http://localhost:8126/completion \\"
echo "     -d '{\"prompt\": \"What is machine learning?\", \"n_predict\": 50}' \\"
echo "     | jq ."
echo ""
echo "4. Or use the test script:"
echo "   python3 scripts/test/test_inference_http.py"
echo ""
echo -e "${BLUE}════════════════════════════════════════════════════════════════${NC}"

echo -e "${GREEN}✓ Model download complete!${NC}"
