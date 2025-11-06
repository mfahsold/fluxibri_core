#!/bin/bash
# add_missing_env_vars.sh
# Adds critical missing environment variables to .env.local
# Run this after reviewing ENV_REVIEW_2025-10-19.md

set -e

echo "🔍 Adding missing environment variables to .env.local..."

# Backup existing .env.local
cp .env.local .env.local.backup.$(date +%Y%m%d-%H%M%S)
echo "✅ Backed up .env.local"

# Add the missing variables
cat >> .env.local << 'EOF'

# =============================================================================
# Event-Based Timeout Configuration (Added 2025-10-19)
# Phase 2 Implementation - Sliding Window Pattern
# =============================================================================
INACTIVITY_TIMEOUT_SIMPLE_SEC=210   # 2×TTFT + 50% margin (ARM64 69s baseline)
INACTIVITY_TIMEOUT_MEDIUM_SEC=300   # 2× typical medium query TTFT
INACTIVITY_TIMEOUT_COMPLEX_SEC=420  # 2× typical complex query TTFT

ABSOLUTE_TIMEOUT_SIMPLE_SEC=300     # 5 min max (10× typical 30s generation)
ABSOLUTE_TIMEOUT_MEDIUM_SEC=600     # 10 min max (10× typical 60s generation)
ABSOLUTE_TIMEOUT_COMPLEX_SEC=900    # 15 min max (10× typical 90s generation)

# =============================================================================
# Build Configuration (Added 2025-10-19 - DRY Pattern per AGENTS.md)
# =============================================================================
MAKE_JOBS=0                    # 0 = auto-detect (use all cores)
CMAKE_BUILD_PARALLEL_LEVEL=0   # 0 = auto-detect

# =============================================================================
# Docker Image Tagging (Added 2025-10-19 - Never hardcode TAG=latest)
# =============================================================================
TAG=auto  # Auto-derives from git rev-parse --short HEAD

# =============================================================================
# Hugging Face Authentication (Added 2025-10-19 - REQUIRED for model downloads)
# =============================================================================
# HF_TOKEN=hf_your_token_here  # UNCOMMENT and add your token from https://huggingface.co/settings/tokens
# HUGGINGFACE_TOKEN=${HF_TOKEN}

# =============================================================================
# Latent Reasoner Full Configuration (Added 2025-10-19)
# =============================================================================
LATENT_REASONER_HOST=localhost
LATENT_REASONER_PORT=5001
LATENT_MODEL_SIZE=32
LATENT_MODEL_VECTOR_DIM=256

# =============================================================================
# Stream Stop Sequences (Added 2025-10-19 - Model-Specific)
# =============================================================================
STREAM_STOP_SEQUENCES="<end_of_turn>"

# =============================================================================
# Node Registry Backend (Added 2025-10-19 - Multi-Node Support)
# =============================================================================
NODE_REGISTRY_BACKEND=file  # Options: file (default), redis (multi-node)
NODE_IP=127.0.0.1
NODE_ZONE=default
HEARTBEAT_INTERVAL_SEC=30

# =============================================================================
# Pico Tier Configuration (Added 2025-10-19 - Ultra-Lightweight Worker)
# =============================================================================
JOB_QUEUE_PICO=jobs.pico
PICO_RETRIEVAL_TIMEOUT_SEC=3
PICO_EMBEDDING_TIMEOUT_SEC=2
PICO_QUESTION_TIMEOUT_SEC=1

# =============================================================================
# Worker Health Port Configuration (Added 2025-10-19 - Per-Tier HTTP Health)
# =============================================================================
WORKER_HEALTH_PORT_MICRO=8083
WORKER_HEALTH_PORT_SMALL=8082
WORKER_HEALTH_PORT_BIG=8081
WORKER_HEALTH_PORT_PICO=8084

EOF

echo "✅ Added missing variables to .env.local"
echo ""
echo "⚠️  IMPORTANT: Don't forget to add your Hugging Face token!"
echo "   1. Get token from: https://huggingface.co/settings/tokens"
echo "   2. Edit .env.local and uncomment the HF_TOKEN lines"
echo "   3. Replace 'hf_your_token_here' with your actual token"
echo ""
echo "📋 Review ENV_REVIEW_2025-10-19.md for complete analysis"
echo ""
echo "🔧 To apply changes, restart your stack:"
echo "   ./fluxibri down"
echo "   ./fluxibri up --quick --non-interactive"
