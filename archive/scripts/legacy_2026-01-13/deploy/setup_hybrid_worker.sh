#!/bin/bash
# scripts/deploy/setup_hybrid_worker.sh
# Quick setup script for Fluxibri Hybrid Worker (Axera NPU + llama.cpp fallback) on Raspberry Pi 5

set -euo pipefail

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

echo -e "${BLUE}=== Fluxibri Hybrid Worker Setup ===${NC}"
echo "Target: Raspberry Pi 5 with Axera AX8850 NPU"
echo "Architecture: AX8850 NPU (primary) + llama.cpp CPU (fallback)"
echo ""

# Step 1: Environment Detection
echo -e "${BLUE}[Step 1/6] Detecting system environment...${NC}"

# Check Raspberry Pi
if ! grep -q "Raspberry Pi" /proc/device-tree/model 2>/dev/null; then
    echo -e "${YELLOW}[WARN] Not running on Raspberry Pi (detected: $(cat /proc/device-tree/model 2>/dev/null || echo 'unknown'))${NC}"
fi

# Check CPU cores
CPU_CORES=$(nproc)
echo -e "${GREEN}✓ CPU cores: $CPU_CORES${NC}"

# Check RAM
TOTAL_RAM_MB=$(grep MemTotal /proc/meminfo | awk '{print $2/1024}' | cut -d. -f1)
echo -e "${GREEN}✓ Total RAM: ${TOTAL_RAM_MB}MB${NC}"

# Step 2: Check Axera NPU
echo -e "${BLUE}[Step 2/6] Checking Axera AX8850 NPU...${NC}"

if lspci 2>/dev/null | grep -q "1ab0"; then
    echo -e "${GREEN}✓ AX8850 NPU detected via lspci${NC}"
    AXERA_FOUND=1
elif [ -e /dev/axcl0 ] || [ -e /dev/axera0 ]; then
    echo -e "${GREEN}✓ AX8850 NPU device file found${NC}"
    AXERA_FOUND=1
else
    echo -e "${YELLOW}[WARN] AX8850 NPU not detected (will fallback to CPU-only)${NC}"
    AXERA_FOUND=0
fi

# Step 3: Check llama.cpp
echo -e "${BLUE}[Step 3/6] Checking llama.cpp availability...${NC}"

if command -v llama-server &> /dev/null; then
    LLAMACPP_VERSION=$(llama-server --version 2>&1 | head -1)
    echo -e "${GREEN}✓ llama-server found: $LLAMACPP_VERSION${NC}"
    LLAMACPP_FOUND=1
elif command -v llama-cli &> /dev/null; then
    echo -e "${YELLOW}[WARN] Found llama-cli but not llama-server (will build)${NC}"
    LLAMACPP_FOUND=0
else
    echo -e "${YELLOW}[WARN] llama.cpp not found (will need to build)${NC}"
    LLAMACPP_FOUND=0
fi

# Step 4: Setup .env.local configuration
echo -e "${BLUE}[Step 4/6] Setting up .env.local...${NC}"

ENV_LOCAL_FILE="${HOME}/.env.local"
if [ ! -f "$ENV_LOCAL_FILE" ]; then
    ENV_LOCAL_FILE=".env.local"
fi

if [ ! -f "$ENV_LOCAL_FILE" ]; then
    touch "$ENV_LOCAL_FILE"
    echo -e "${GREEN}✓ Created .env.local${NC}"
else
    cp "$ENV_LOCAL_FILE" "$ENV_LOCAL_FILE.backup.$(date +%Y%m%d_%H%M%S)"
    echo -e "${GREEN}✓ Backed up existing .env.local${NC}"
fi

# Write hybrid worker configuration
cat >> "$ENV_LOCAL_FILE" << 'EOF'

# ========== Hybrid Worker Configuration (Axera NPU + llama.cpp) ==========
# Phase: Scenario C - Hybrid Backend Architecture
# Updated: 2025-10-27

# AX8850 NPU Configuration
AXERA_ENABLE=1
AXCL_ROOT=/opt/axcl
AX_LLM_MODEL_DIR=/models/axera
AX_LLM_TOKENIZER_URL=http://127.0.0.1:12345
AX_LLM_DEFAULT_MODEL=Qwen2.5-1.5B-Instruct
AX_LLM_MAX_BATCH_SIZE=1
AX_LLM_MAX_CONTEXT_LEN=2048
AX_LLM_TIMEOUT_MS=5000

# llama.cpp Fallback Configuration
LLAMACPP_ENABLE=1
LLAMACPP_MODEL_DIR=/models/llama
LLAMACPP_HTTP_PORT=8126
LLAMACPP_THREADS=4
LLAMACPP_CTX_SIZE=2048
LLAMACPP_ENABLE_GPU=0
LLAMACPP_DEFAULT_MODEL=model.gguf

# Hybrid Selector Configuration
BACKEND_PRIORITY=axera,llamacpp
CIRCUIT_BREAKER_FAILURE_THRESHOLD=5
CIRCUIT_BREAKER_RESET_TIMEOUT=60s
HEALTH_CHECK_INTERVAL=30s

# Worker Communication
WORKER_METRICS_PORT=8127
WORKER_LOG_LEVEL=info
WORKER_HEALTH_CHECK_TIMEOUT=10s

# =========================================================================
EOF

echo -e "${GREEN}✓ .env.local updated with hybrid worker config${NC}"

# Step 5: Prepare model directories
echo -e "${BLUE}[Step 5/6] Preparing model directories...${NC}"

# Use local workspace directories instead of /models (permission issue)
WORKSPACE_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
AXERA_MODELS_DIR="$WORKSPACE_DIR/models/axera"
LLAMA_MODELS_DIR="$WORKSPACE_DIR/models/llama"

mkdir -p "$AXERA_MODELS_DIR" "$LLAMA_MODELS_DIR"
echo -e "${GREEN}✓ Created model directories:${NC}"
echo -e "  - Axera: $AXERA_MODELS_DIR"
echo -e "  - llama.cpp: $LLAMA_MODELS_DIR"

# Update .env.local to use local paths
sed -i "s|AX_LLM_MODEL_DIR=/models/axera|AX_LLM_MODEL_DIR=$AXERA_MODELS_DIR|g" "$ENV_LOCAL_FILE"
sed -i "s|LLAMACPP_MODEL_DIR=/models/llama|LLAMACPP_MODEL_DIR=$LLAMA_MODELS_DIR|g" "$ENV_LOCAL_FILE"
echo -e "${GREEN}✓ Updated .env.local with local model paths${NC}"

# Step 6: Summary and next steps
echo -e "${BLUE}[Step 6/6] Setup Summary${NC}"
echo ""
echo -e "Hybrid Worker Configuration:"
echo -e "  ${GREEN}✓ Backend Priority: AX8850 NPU (primary) → llama.cpp (fallback)${NC}"
if [ "$AXERA_FOUND" -eq 1 ]; then
    echo -e "  ${GREEN}✓ AX8850 NPU: AVAILABLE${NC}"
else
    echo -e "  ${YELLOW}⚠ AX8850 NPU: NOT DETECTED (CPU-only fallback active)${NC}"
fi
if [ "$LLAMACPP_FOUND" -eq 1 ]; then
    echo -e "  ${GREEN}✓ llama.cpp Fallback: AVAILABLE${NC}"
else
    echo -e "  ${YELLOW}⚠ llama.cpp: BUILD REQUIRED${NC}"
fi
echo -e "  ${GREEN}✓ Model directories (local):${NC}"
echo -e "     - Axera: $AXERA_MODELS_DIR"
echo -e "     - llama.cpp: $LLAMA_MODELS_DIR"
echo -e "  ${GREEN}✓ Configuration: $ENV_LOCAL_FILE${NC}"
echo ""

echo -e "${YELLOW}Next Steps:${NC}"
echo "1. Download models:"
echo "   - For AX8850 NPU: Download ONNX models from AXERA-TECH HuggingFace"
echo "   - For llama.cpp: Download GGUF models to /models/llama/"
echo ""
echo "2. If llama.cpp not found, build it:"
echo "   cd third_party/llama.cpp"
echo "   cmake -B build -DGGML_OPENMP=ON"
echo "   make -C build -j\$(nproc)"
echo "   ln -s ./build/bin/llama-server /usr/local/bin/"
echo ""
echo "3. Start the hybrid worker:"
echo "   ./bin/worker-hybrid --backend-priority=axera,llamacpp"
echo ""
echo "4. Verify health checks:"
echo "   curl -s http://localhost:8127/health | jq ."
echo ""

echo -e "${GREEN}=== Setup Complete ===${NC}"
