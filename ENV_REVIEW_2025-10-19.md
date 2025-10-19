---
title: "Environment Configuration Review"
summary: "Comparison of .env.example updates vs current .env.local configuration"
updated: 2025-10-19
---

# Environment Configuration Review (2025-10-19)

## Executive Summary

The `.env.example` file has **~50 new configuration variables** added recently. Your `.env.local` is missing several important new features and configurations.

**Current State**:
- `.env.example`: 527 lines (canonical reference with all features)
- `.env.local`: 246 lines (your active configuration)
- **Missing**: ~50+ new variables from recent updates

## Critical Missing Variables

### 🚨 Event-Based Timeout Configuration (YOUR IMPLEMENTATION!)

**CRITICAL**: You implemented this feature but the variables aren't in your `.env.local`!

```bash
# Add to .env.local:
INACTIVITY_TIMEOUT_SIMPLE_SEC=210   # 2×TTFT + 50% margin (ARM64 69s baseline)
INACTIVITY_TIMEOUT_MEDIUM_SEC=300   # 2× typical medium query TTFT
INACTIVITY_TIMEOUT_COMPLEX_SEC=420  # 2× typical complex query TTFT

ABSOLUTE_TIMEOUT_SIMPLE_SEC=300     # 5 min max (10× typical 30s generation)
ABSOLUTE_TIMEOUT_MEDIUM_SEC=600     # 10 min max (10× typical 60s generation)
ABSOLUTE_TIMEOUT_COMPLEX_SEC=900    # 15 min max (10× typical 90s generation)
```

**Impact**: Without these, your event-based timeout system will use fallback values from old `COMPLEXITY_*_TIMEOUT_SEC` variables.

### 📋 New Features You're Missing

#### 1. Pico Tier Configuration (New Worker Tier)
```bash
# Add to .env.local:
JOB_QUEUE_PICO=jobs.pico
PICO_RETRIEVAL_TIMEOUT_SEC=3
PICO_EMBEDDING_TIMEOUT_SEC=2
PICO_QUESTION_TIMEOUT_SEC=1
```

**Status**: Pico tier is defined in `.env.example` but you haven't configured it.

#### 2. Worker Health Port Configuration
```bash
# Add to .env.local (if you need non-default ports):
WORKER_HEALTH_PORT_MICRO=8083
WORKER_HEALTH_PORT_SMALL=8082
WORKER_HEALTH_PORT_BIG=8081
WORKER_HEALTH_PORT_PICO=8084
```

**Status**: Using defaults is fine, but good to know these exist for multi-node deployments.

#### 3. Latent Reasoner Enhanced Configuration
```bash
# Already have LATENT_REASONER_ENABLED=1 ✅
# But missing:
LATENT_REASONER_HOST=localhost
LATENT_REASONER_PORT=5001
LATENT_MODEL_SIZE=32
LATENT_MODEL_VECTOR_DIM=256
```

**Status**: You have latent reasoner enabled but missing host/port configuration.

#### 4. Voice Operations Configuration
```bash
# Add to .env.local (if using voice features):
VOICE_DEFAULT_LANGUAGE=en
VOICE_DEFAULT_VOICE=default
VOICE_VAD_THRESHOLD=0.5
```

**Status**: You have `VOICE_CHANNELS=1` and `VOICE_SAMPLE_RATE=16000` but missing the new voice config.

#### 5. Cascade Confidence Scoring (Research-Backed)
```bash
# Missing from .env.local:
CASCADE_CONFIDENCE_BASE_MICRO=0.70
CASCADE_CONFIDENCE_BASE_SMALL=0.85
CASCADE_CONFIDENCE_BASE_BIG=0.95
CASCADE_CONFIDENCE_MAX=0.99
CASCADE_CONFIDENCE_UNCERTAINTY_PENALTY=0.15
CASCADE_CONFIDENCE_STRUCTURED_TASK_BOOST=0.10
CASCADE_CONFIDENCE_LENGTH_PENALTY_SHORT=0.05
CASCADE_CONFIDENCE_LENGTH_PENALTY_MEDIUM=0.03
CASCADE_CONFIDENCE_LENGTH_THRESHOLD_SHORT=50
CASCADE_CONFIDENCE_LENGTH_THRESHOLD_MEDIUM=100
```

**Status**: These tune the cascade decision-making based on Orca 2 / FrugalGPT research.

#### 6. Build Configuration (DRY Pattern)
```bash
# Add to .env.local:
MAKE_JOBS=0                    # 0 = auto-detect (use all cores)
CMAKE_BUILD_PARALLEL_LEVEL=0   # 0 = auto-detect
```

**Status**: Per AGENTS.md, never hardcode build parallelism. These respect the Viper hierarchy.

#### 7. Hugging Face Token (REQUIRED)
```bash
# CRITICAL: Add to .env.local:
HF_TOKEN=hf_your_token_here
HUGGINGFACE_TOKEN=${HF_TOKEN}  # Mirror for compatibility
```

**Status**: You have model paths but missing HF token config. Quickstart requires this.

#### 8. Node Registry Backend Selection
```bash
# Add to .env.local:
NODE_REGISTRY_BACKEND=file  # Options: file (default), redis (multi-node)
NODE_IP=127.0.0.1
NODE_ZONE=default
HEARTBEAT_INTERVAL_SEC=30
```

**Status**: New feature for multi-node cluster support.

#### 9. Stream Stop Sequences (Model-Specific)
```bash
# Add to .env.local:
STREAM_STOP_SEQUENCES="<end_of_turn>"  # Comma-separated stop tokens
```

**Status**: Controls streaming worker output termination.

#### 10. TAG Configuration (Docker Image Tagging)
```bash
# Add to .env.local:
TAG=auto  # Auto-derives from git rev-parse --short HEAD
```

**Status**: Per CHANGELOG, never hardcode `TAG=latest`. Use `auto` or explicit git hash.

## Variables You Have That Aren't in .env.example

These are custom/deprecated variables you should review:

```bash
# Your .env.local has these, not in .env.example:
TIMEOUT_COLD_START_SEC=0
TIMEOUT_SAFETY_MARGIN=0.50
INFERENCE_TOKENS_PER_SECOND=0.4
JOB_QUEUE_VOICE=jobs.voice  # Voice tier queue
LLAMA_SERVER_ENDPOINT="http://localhost:8081"  # You use CGO, not HTTP
GGML_ATTACH_OPENCL=0
GGML_USE_VULKAN=0
GGML_VULKAN_DEVICE=0
PHI3_PATH=/home/matthias/fluxibri-models/phi-3.5-mini-instruct
MISTRAL_PATH=/home/matthias/fluxibri-models/mistral-7b-instruct-v0.2
MICRO_PATH=/home/matthias/fluxibri-models/tinyllama-1.1b-chat
```

**Action**: Some of these may be deprecated. Compare with `.env.example` to see if they've been renamed/replaced.

## Recommended Actions

### Priority 1: Critical (Do Now)

1. **Add Event-Based Timeout Variables** (your implementation!):
   ```bash
   # Add to .env.local:
   INACTIVITY_TIMEOUT_SIMPLE_SEC=210
   INACTIVITY_TIMEOUT_MEDIUM_SEC=300
   INACTIVITY_TIMEOUT_COMPLEX_SEC=420
   ABSOLUTE_TIMEOUT_SIMPLE_SEC=300
   ABSOLUTE_TIMEOUT_MEDIUM_SEC=600
   ABSOLUTE_TIMEOUT_COMPLEX_SEC=900
   ```

2. **Add Hugging Face Token**:
   ```bash
   echo "HF_TOKEN=hf_your_token_here" >> .env.local
   echo "HUGGINGFACE_TOKEN=\${HF_TOKEN}" >> .env.local
   ```

3. **Add TAG Configuration**:
   ```bash
   echo "TAG=auto" >> .env.local
   ```

4. **Add Build Configuration** (DRY pattern per AGENTS.md):
   ```bash
   echo "MAKE_JOBS=0" >> .env.local
   echo "CMAKE_BUILD_PARALLEL_LEVEL=0" >> .env.local
   ```

### Priority 2: Feature Enablement (Optional)

5. **Add Cascade Confidence Scoring** (research-backed tuning):
   ```bash
   # Copy from .env.example:
   CASCADE_CONFIDENCE_BASE_MICRO=0.70
   CASCADE_CONFIDENCE_BASE_SMALL=0.85
   CASCADE_CONFIDENCE_BASE_BIG=0.95
   # ... (copy all CASCADE_CONFIDENCE_* variables)
   ```

6. **Add Pico Tier Configuration** (if using pico tier):
   ```bash
   JOB_QUEUE_PICO=jobs.pico
   PICO_RETRIEVAL_TIMEOUT_SEC=3
   PICO_EMBEDDING_TIMEOUT_SEC=2
   PICO_QUESTION_TIMEOUT_SEC=1
   ```

7. **Add Latent Reasoner Full Config**:
   ```bash
   LATENT_REASONER_HOST=localhost
   LATENT_REASONER_PORT=5001
   LATENT_MODEL_SIZE=32
   LATENT_MODEL_VECTOR_DIM=256
   ```

### Priority 3: Documentation/Cleanup

8. **Review Deprecated Variables**:
   - Check if `TIMEOUT_COLD_START_SEC`, `TIMEOUT_SAFETY_MARGIN` are still used
   - Verify `PHI3_PATH`, `MISTRAL_PATH`, `MICRO_PATH` vs new `*_MODEL_PATH` pattern
   - Remove `LLAMA_SERVER_ENDPOINT` if using CGO backend exclusively

9. **Sync with .env.example**:
   ```bash
   # Generate a diff to see all differences:
   diff -u <(grep "^[A-Z_]*=" .env.local | sort) <(grep "^[A-Z_]*=" .env.example | sort)
   ```

## Quick Fix Script

Here's a script to add the critical missing variables:

```bash
#!/bin/bash
# add_missing_env_vars.sh

cat >> .env.local << 'EOF'

# =============================================================================
# Event-Based Timeout Configuration (Added 2025-10-19)
# =============================================================================
INACTIVITY_TIMEOUT_SIMPLE_SEC=210   # 2×TTFT + 50% margin (ARM64 69s baseline)
INACTIVITY_TIMEOUT_MEDIUM_SEC=300   # 2× typical medium query TTFT
INACTIVITY_TIMEOUT_COMPLEX_SEC=420  # 2× typical complex query TTFT

ABSOLUTE_TIMEOUT_SIMPLE_SEC=300     # 5 min max (10× typical 30s generation)
ABSOLUTE_TIMEOUT_MEDIUM_SEC=600     # 10 min max (10× typical 60s generation)
ABSOLUTE_TIMEOUT_COMPLEX_SEC=900    # 15 min max (10× typical 90s generation)

# =============================================================================
# Build Configuration (Added 2025-10-19 - DRY Pattern)
# =============================================================================
MAKE_JOBS=0                    # 0 = auto-detect (use all cores)
CMAKE_BUILD_PARALLEL_LEVEL=0   # 0 = auto-detect

# =============================================================================
# Docker Image Tagging (Added 2025-10-19)
# =============================================================================
TAG=auto  # Auto-derives from git rev-parse --short HEAD

# =============================================================================
# Hugging Face Authentication (Added 2025-10-19)
# =============================================================================
# HF_TOKEN=hf_your_token_here  # UNCOMMENT and add your token
# HUGGINGFACE_TOKEN=${HF_TOKEN}

# =============================================================================
# Latent Reasoner Full Configuration (Added 2025-10-19)
# =============================================================================
LATENT_REASONER_HOST=localhost
LATENT_REASONER_PORT=5001
LATENT_MODEL_SIZE=32
LATENT_MODEL_VECTOR_DIM=256

# =============================================================================
# Stream Stop Sequences (Added 2025-10-19)
# =============================================================================
STREAM_STOP_SEQUENCES="<end_of_turn>"

# =============================================================================
# Node Registry Backend (Added 2025-10-19 - Multi-Node Support)
# =============================================================================
NODE_REGISTRY_BACKEND=file  # Options: file (default), redis (multi-node)
NODE_IP=127.0.0.1
NODE_ZONE=default
HEARTBEAT_INTERVAL_SEC=30

EOF

echo "✅ Added missing variables to .env.local"
echo "⚠️  Don't forget to set your HF_TOKEN!"
```

## Summary

**Total new variables**: ~50 in `.env.example` not in your `.env.local`

**Critical missing** (fix now):
1. Event-based timeout config (6 variables) - **YOUR IMPLEMENTATION!**
2. Hugging Face token (2 variables)
3. TAG configuration (1 variable)
4. Build configuration (2 variables)

**Feature enhancements** (optional):
1. Cascade confidence scoring (10 variables)
2. Pico tier support (4 variables)
3. Latent reasoner full config (4 variables)
4. Voice operations (3 variables)
5. Node registry backend (4 variables)

**Action**: Run the quick fix script above or manually add the critical variables, then restart your stack to pick up the new configuration.

**Reference**: See `.env.example` for complete documentation of all variables with comments explaining each option.
