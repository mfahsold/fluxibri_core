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
title: "Environment Configuration Review"
summary: Guide for aligning local overrides with the modular .env fragment layout introduced in Phase 1A
updated: 2025-10-20

**Status**: Pico tier is defined in `.env.example` but you haven't configured it.

#### 2. Worker Health Port Configuration
```bash
# Add to .env.local (if you need non-default ports):
The environment layout now relies on eight reusable fragments. Align your `.env.local` by sourcing the fragments first and then applying overrides. Most of the variables you previously copied into `.env.local` are already covered by the shared fragments.
**Status**: Using defaults is fine, but good to know these exist for multi-node deployments.

#### 3. Latent Reasoner Enhanced Configuration
Every section below now references a fragment. If you source the fragment, you inherit the defaults automatically. Only override values that must differ from the team configuration.

### 🚨 Event-Based Timeout Configuration

Sourced by: `.env.timeouts`

Add overrides only if you need custom timing:

```bash
# Optional overrides after sourcing .env.timeouts
INACTIVITY_TIMEOUT_COMPLEX_SEC=480
ABSOLUTE_TIMEOUT_COMPLEX_SEC=960
```

### 📋 Worker Tier Configuration

Sourced by: `.env.workers`

Typical override (rare):

```bash
# Custom queue name for voice tier
JOB_QUEUE_VOICE=jobs.voice
```

### Latent Reasoner, Voice, Cascade Confidence

Sourced by: `.env.models` (latent paths) and `.env.system` (voice/cascade knobs). Only override if your hardware layout differs.

3. **Add TAG Configuration**:
   ```bash
Review custom variables after adopting fragments:
   ```

# Local-only variables (keep if still needed)
LLAMA_SERVER_ENDPOINT=http://localhost:8081
GGML_USE_VULKAN=0
GGML_VULKAN_DEVICE=0
TIMEOUT_SAFETY_MARGIN=0.50
```

Ensure each value has a documented reason. If the fragment already covers the same setting, drop the manual override.

## Recommended Actions

1. Update `.env.local` to begin with the fragment sourcing block.
2. Remove variables that now live inside the fragments unless you truly need different values.
3. Keep secrets (HF token, registry passwords) underneath the sourcing block.
4. Run the canonical workflow to confirm the new layout:
   CASCADE_CONFIDENCE_BASE_SMALL=0.85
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
