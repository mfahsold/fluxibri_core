---
title: "Hybrid NPU Environment Samples"
summary: Reference environment snippets for Axera hybrid workers and llama.cpp fallbacks
updated: 2025-10-28
---

Fluxibri keeps the canonical configuration in `.env`, `.env.local`, and `.env.example`. Historical variants that previously lived alongside those files have been moved here so the repository root stays DRY.

## Axera Hybrid Worker Backup (.env.local.backup.20251027\_121102)

```env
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
```

## NPU Quickstart Template (.env.npu.example)

```env
# Fluxibri NPU Hybrid Worker Configuration Example
# Copy this to .env.local and customize for your environment

# ============================================================================
# NPU Backend (AX8850 via ax-llm)
# ============================================================================

# API endpoint for ax-llm server (auto-started or external)
AXERA_API_ADDR=http://localhost:8000
AXERA_API_PORT=8000

# Model directory with ONNX models
AX_LLM_MODEL_DIR=models/ax_llm

# Model to use (must be in AX_LLM_MODEL_DIR)
# Options: qwen2.5-1.5b.onnx, minicpm-1.2b.onnx, smollm2-360m.onnx
AXERA_MODEL=qwen2.5-1.5b.onnx

# Context size (tokens)
AXERA_CONTEXT_SIZE=2048

# Max tokens per request
AXERA_MAX_TOKENS=512

# Temperature (0.0-1.0, lower = more deterministic)
AXERA_TEMPERATURE=0.7

# Top-p (nucleus sampling, 0.0-1.0)
AXERA_TOP_P=0.95

# ============================================================================
# Backend Selection & Routing
# ============================================================================

# Priority order: try NPU first, fallback to CPU
BACKEND_PRIORITY=axera,llamacpp

# Auto-select best backend based on query complexity
AUTO_BACKEND_SELECTION=true

# ============================================================================
# Circuit Breaker (Automatic Failover Management)
# ============================================================================

# Failure threshold before switching to fallback
# After N consecutive failures, circuit opens
CIRCUIT_BREAKER_THRESHOLD=5

# Time to wait before trying the backend again (seconds)
# NOTE (2025-10-26): Expressed in seconds for consistency with the rest of the stack
CIRCUIT_BREAKER_TIMEOUT=60

# Health check interval (seconds)
# How often to verify backend is healthy
HEALTH_CHECK_INTERVAL=30

# ============================================================================
# Fallback Backend (CPU via llama.cpp)
# ============================================================================

# llama.cpp binary path
LLAMACPP_BIN_PATH=./bin/llama-server

# Fallback model (GGUF format)
# Use when NPU is unavailable or overloaded
LLAMACPP_MODEL_PATH=models/mistral-7b-instruct-q4.gguf

# llama.cpp server port
LLAMACPP_PORT=8001

# ============================================================================
# Performance & Metrics
# ============================================================================

# Enable performance tracking
ENABLE_METRICS=true

# Prometheus metrics endpoint
METRICS_ADDR=localhost:9090

# Track timing: time-to-first-token (TTFT)
TRACK_TTFT=true

# Track token generation speed (tokens/sec)
TRACK_SPEED=true

# Sample requests for latency tracking (0.0-1.0)
METRICS_SAMPLE_RATE=0.5

# ============================================================================
# Logging & Debugging
# ============================================================================

# Log level: debug, info, warn, error
LOG_LEVEL=info

# Log circuit breaker state changes
LOG_CIRCUIT_BREAKER=true

# Log backend selection decisions
LOG_BACKEND_SELECTION=true

# ============================================================================
# Expected Performance Metrics
# ============================================================================

# When properly configured, expect:
#
# NPU Backend (ax-llm on AX8850):
#   - TTFT: ~539ms (time to first token)
#   - Speed: ~10.6 tok/s (tokens per second)
#   - Power: 2-4W
#   - Model: Qwen2.5-1.5B
#
# CPU Fallback (llama.cpp):
#   - TTFT: ~1200ms
#   - Speed: ~4.2 tok/s
#   - Power: 5-7W
#   - Model: Mistral-7B-Q4
#
# Expected speedup: 2.5x with NPU

# ============================================================================
# Testing & Validation Commands
# ============================================================================

# 1. Verify configuration is valid:
#    go run cmd/config_validator/main.go --validate-npu-config

# 2. Test direct API (requires ax-llm running on port 8000):
#    python3 scripts/test/demo_npu_direct.py

# 3. Run integration tests:
#    python3 scripts/test/demo_npu_integration.py

# 4. Start full hybrid worker:
#    ./fluxibri up --quick

# 5. Send test prompt:
#    ./fluxibri ask "What is machine learning?"

# 6. Monitor performance:
#    ./fluxibri status
#    ./fluxibri metrics

# 7. Test failover (stop ax-llm server):
#    docker stop ax-llm-server
#    ./fluxibri ask "Still works?"  # Should use CPU fallback

# ============================================================================
# Quick Setup Checklist
# ============================================================================

# ✓ Copy this file to .env.local
# ✓ Update AXERA_API_ADDR if ax-llm runs elsewhere
# ✓ Update LLAMACPP_MODEL_PATH to your llama.cpp model
# ✓ Run: python3 scripts/test/demo_npu_integration.py
# ✓ Run: ./scripts/quickstart.sh (rebuilds with new backend)
# ✓ Run: ./fluxibri up
# ✓ Test: ./fluxibri ask "Hello NPU!"

# ============================================================================
# Reference: Directory Structure
# ============================================================================

# models/
#   ax_llm/
#     qwen2.5-1.5b.onnx          ← NPU model (ONNX format)
#     minicpm-1.2b.onnx          ← Alternative NPU model
#   mistral-7b-instruct-q4.gguf  ← CPU fallback model (GGUF format)

# pkg/worker/backends/
#   axera_llm_wrapper.go         ← NPU backend implementation
#   selector.go                  ← Circuit breaker & routing
#   detector.go                  ← Device detection
#   llamacpp_fallback.go         ← CPU backend

# scripts/
#   quickstart_npu_practical.sh  ← Quick setup guide
#   deploy/
#     setup_ax_llm_integration.sh  ← Automated setup (uses Docker or CMake)
#     start_ax_llm_server.sh      ← Server launcher
#   test/
#     demo_npu_direct.py         ← Direct API testing
#     demo_npu_integration.py    ← Full integration tests
#     test_ax_llm_integration.py ← Unit tests
```

For current configuration requirements, refer to `docs/technical/guides/Config_Pattern_Comparison.md`. Keep secrets and developer-specific overrides in `.env.local`, and avoid reintroducing auxiliary `.env*` files at the repository root.
