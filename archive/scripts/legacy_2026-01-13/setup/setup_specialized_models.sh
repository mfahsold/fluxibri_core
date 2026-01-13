#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2025 The Fluxibri Authors
# SPDX-License-Identifier: AGPL-3.0-or-later

# =============================================================================
# Setup Specialized Models for Fluxibri
# =============================================================================
# Downloads and configures: Qwen2.5-Coder, GOT-OCR 2.0, Stable Diffusion XL
# Usage: ./scripts/setup_specialized_models.sh [--coding] [--ocr] [--diffusion]
#
# Energy Profiles:
#   - Coding:    Medium (4-6GB RAM, 3-8s latency, Ollama)
#   - OCR:       Medium-High (3-5GB RAM, 2-5s latency, Ollama)
#   - Diffusion: High (8-12GB VRAM, 10-60s latency, requires GPU)
# =============================================================================

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"

# Load docker compose wrapper (handles .env.compose loading)
source "${SCRIPT_DIR}/docker_compose_wrapper.sh"

# Load environment variables from .env (for OLLAMA_URL, etc.)
if [ -f "${REPO_ROOT}/.env" ]; then
    set -a  # Auto-export all variables
    source "${REPO_ROOT}/.env"
    set +a
fi

# Load local overrides from .env.local (if exists)
if [ -f "${REPO_ROOT}/.env.local" ]; then
    set -a
    source "${REPO_ROOT}/.env.local"
    set +a
fi

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Default: install all models
INSTALL_CODING=true
INSTALL_OCR=true
INSTALL_DIFFUSION=false  # Default OFF (requires GPU)

# Parse arguments
while [[ $# -gt 0 ]]; do
  case $1 in
    --coding-only)
      INSTALL_CODING=true
      INSTALL_OCR=false
      INSTALL_DIFFUSION=false
      shift
      ;;
    --ocr-only)
      INSTALL_CODING=false
      INSTALL_OCR=true
      INSTALL_DIFFUSION=false
      shift
      ;;
    --diffusion-only)
      INSTALL_CODING=false
      INSTALL_OCR=false
      INSTALL_DIFFUSION=true
      shift
      ;;
    --with-diffusion)
      INSTALL_DIFFUSION=true
      shift
      ;;
    --help)
      echo "Usage: $0 [OPTIONS]"
      echo ""
      echo "Options:"
      echo "  --coding-only      Install only Qwen2.5-Coder (default: all except diffusion)"
      echo "  --ocr-only         Install only GOT-OCR 2.0"
      echo "  --diffusion-only   Install only Stable Diffusion XL"
      echo "  --with-diffusion   Include Stable Diffusion in default install"
      echo "  --help             Show this help message"
      exit 0
      ;;
    *)
      echo -e "${RED}❌ Unknown option: $1${NC}"
      echo "Run with --help for usage information"
      exit 1
      ;;
  esac
done

# Load environment
source "${REPO_ROOT}/.env" 2>/dev/null || true
source "${REPO_ROOT}/.env.local" 2>/dev/null || true

# Function to check if Ollama is running
check_ollama() {
  # CRITICAL: Use localhost when running from HOST (shell script context)
  # docker-compose.yml environment overrides with ollama:11434 for CONTAINERS
  local OLLAMA_HOST="http://localhost:11434"
  
  echo -e "🔍 Checking Ollama availability at ${OLLAMA_HOST}..."
  
  if curl -s "${OLLAMA_HOST}/api/tags" > /dev/null 2>&1; then
    echo -e "${GREEN}✅ Ollama is running${NC}"
    return 0
  else
    echo -e "${YELLOW}⚠️  Ollama is not running. Starting via docker compose...${NC}"
    docker_compose up -d ollama
    
    # Wait for Ollama to start (container needs time to initialize)
    echo -e "${BLUE}⏳ Waiting for Ollama to initialize...${NC}"
    sleep 10
    
    # Retry connection
    local retries=0
    while [ $retries -lt 30 ]; do
      if curl -s "${OLLAMA_HOST}/api/tags" > /dev/null 2>&1; then
        echo -e "${GREEN}✅ Ollama started successfully${NC}"
        return 0
      fi
      sleep 2
      retries=$((retries + 1))
    done
    
    echo -e "${RED}❌ Failed to start Ollama after 60s${NC}"
    echo -e "${YELLOW}💡 Check logs: docker logs fluxibri-ollama-1${NC}"
    return 1
  fi
}

# Pull model via Ollama
pull_ollama_model() {
  local model_name="$1"
  local description="$2"
  
  echo -e "${BLUE}📥 Pulling ${description}: ${model_name}${NC}"
  
  # Check if already exists (via docker exec)
  if docker exec fluxibri-ollama-1 ollama list | grep -q "^${model_name}"; then
    echo -e "${GREEN}✅ ${description} already installed${NC}"
    return 0
  fi
  
  # Pull the model via docker exec (more reliable than API)
  echo -e "${YELLOW}⏳ Downloading ${model_name} (this may take several minutes)...${NC}"
  if docker exec fluxibri-ollama-1 ollama pull "${model_name}"; then
    echo -e "${GREEN}✅ ${description} installed successfully${NC}"
    return 0
  else
    echo -e "${RED}❌ Failed to pull ${description}${NC}"
    return 1
  fi
}

# Install Coding Model (Qwen2.5-Coder)
install_coding_model() {
  echo ""
  echo -e "${BLUE}═══════════════════════════════════════════════════${NC}"
  echo -e "${BLUE}   Installing Code Generation Model${NC}"
  echo -e "${BLUE}═══════════════════════════════════════════════════${NC}"
  
  local coding_model="${OLLAMA_CODING_MODEL:-qwen2.5-coder:7b-instruct}"
  pull_ollama_model "${coding_model}" "Qwen2.5-Coder (Code Generation)"
  
  # Verify installation
  if docker exec fluxibri-ollama-1 ollama list | grep -q "qwen2.5-coder"; then
    echo -e "${GREEN}✅ Coding model verified in Ollama${NC}"
  else
    echo -e "${RED}❌ Coding model verification failed${NC}"
    return 1
  fi
}

# Install OCR Model (GOT-OCR 2.0)
install_ocr_model() {
  echo ""
  echo -e "${BLUE}═══════════════════════════════════════════════════${NC}"
  echo -e "${BLUE}   Installing OCR Model${NC}"
  echo -e "${BLUE}═══════════════════════════════════════════════════${NC}"
  
  local ocr_model="${OLLAMA_OCR_MODEL:-got-ocr2:580m}"
  
  echo -e "${YELLOW}⚠️  NOTE: GOT-OCR 2.0 may not be available in Ollama registry yet.${NC}"
  echo -e "${YELLOW}    Alternative: Use Qwen2-VL for multimodal OCR tasks${NC}"
  
  # Try GOT-OCR first, fallback to Qwen2-VL
  if ! pull_ollama_model "${ocr_model}" "GOT-OCR 2.0 (Document OCR)"; then
    echo -e "${YELLOW}⚠️  Falling back to Qwen2-VL for OCR tasks...${NC}"
    pull_ollama_model "qwen2-vl:7b" "Qwen2-VL (Vision-Language Model)"
  fi
}

# Install Stable Diffusion
install_diffusion_model() {
  echo ""
  echo -e "${BLUE}═══════════════════════════════════════════════════${NC}"
  echo -e "${BLUE}   Installing Stable Diffusion (Image Generation)${NC}"
  echo -e "${BLUE}═══════════════════════════════════════════════════${NC}"
  
  echo -e "${YELLOW}⚠️  Stable Diffusion requires:${NC}"
  echo -e "${YELLOW}    - NVIDIA GPU with 8GB+ VRAM${NC}"
  echo -e "${YELLOW}    - Docker profile: --profile diffusion${NC}"
  echo -e "${YELLOW}    - ~10GB disk space for SDXL model${NC}"
  
  # Start Stable Diffusion WebUI container
  echo -e "${BLUE}🚀 Starting Stable Diffusion WebUI...${NC}"
  docker_compose --profile diffusion up -d stable-diffusion
  
  # Wait for model download (this can take 5-10 minutes)
  echo -e "${YELLOW}⏳ Waiting for SDXL model download (this may take 10+ minutes)...${NC}"
  local max_wait=600  # 10 minutes
  local waited=0
  while [ $waited -lt $max_wait ]; do
    if curl -sf http://localhost:7860/sdapi/v1/sd-models >/dev/null 2>&1; then
      echo -e "${GREEN}✅ Stable Diffusion WebUI is ready${NC}"
      return 0
    fi
    sleep 10
    waited=$((waited + 10))
    echo -e "${YELLOW}⏳ Still waiting... ($waited/$max_wait seconds)${NC}"
  done
  
  echo -e "${RED}❌ Timeout waiting for Stable Diffusion WebUI${NC}"
  echo -e "${YELLOW}ℹ️  Check logs: docker logs fluxibri-stable-diffusion-1${NC}"
  return 1
}

# Main installation flow
main() {
  echo -e "${GREEN}╔═══════════════════════════════════════════════════╗${NC}"
  echo -e "${GREEN}║   Fluxibri Specialized Models Setup              ║${NC}"
  echo -e "${GREEN}╚═══════════════════════════════════════════════════╝${NC}"
  
  # Check prerequisites
  if ! command -v docker >/dev/null 2>&1; then
    echo -e "${RED}❌ Docker is not installed${NC}"
    exit 1
  fi
  
  if ! command -v curl >/dev/null 2>&1; then
    echo -e "${RED}❌ curl is not installed${NC}"
    exit 1
  fi
  
  # Install selected models
  if [ "$INSTALL_CODING" = true ] || [ "$INSTALL_OCR" = true ]; then
    check_ollama || exit 1
  fi
  
  if [ "$INSTALL_CODING" = true ]; then
    install_coding_model || exit 1
  fi
  
  if [ "$INSTALL_OCR" = true ]; then
    install_ocr_model || exit 1
  fi
  
  if [ "$INSTALL_DIFFUSION" = true ]; then
    install_diffusion_model || exit 1
  fi
  
  # Summary
  echo ""
  echo -e "${GREEN}╔═══════════════════════════════════════════════════╗${NC}"
  echo -e "${GREEN}║   Installation Complete! 🎉                       ║${NC}"
  echo -e "${GREEN}╚═══════════════════════════════════════════════════╝${NC}"
  
  echo ""
  echo -e "${BLUE}📋 Installed Models:${NC}"
  [ "$INSTALL_CODING" = true ] && echo -e "  ${GREEN}✅${NC} llmd-coding (Qwen2.5-Coder)"
  [ "$INSTALL_OCR" = true ] && echo -e "  ${GREEN}✅${NC} llmd-ocr (GOT-OCR 2.0 / Qwen2-VL)"
  [ "$INSTALL_DIFFUSION" = true ] && echo -e "  ${GREEN}✅${NC} llmd-diffusion (Stable Diffusion XL)"
  
  echo ""
  echo -e "${BLUE}🚀 Next Steps:${NC}"
  echo -e "  1. Rebuild API server: ${YELLOW}docker_compose build api_server${NC}"
  echo -e "  2. Rebuild orchestrator: ${YELLOW}docker_compose build orchestrator${NC}"
  echo -e "  3. Restart stack: ${YELLOW}./fluxibri down && ./fluxibri up${NC}"
  echo -e "  4. Test models in Open Web UI: ${YELLOW}http://localhost:3000${NC}"
  
  echo ""
  echo -e "${BLUE}📖 Documentation:${NC}"
  echo -e "  - Energy Profiles: docs/technical/guides/Specialized_Models.md"
  echo -e "  - Model Selection: docs/technical/architecture/Energy_Aware_Routing.md"
}

main "$@"
