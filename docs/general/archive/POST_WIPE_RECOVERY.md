---
title: "Post-Device Wipe Recovery Guide"
summary: "How to restore Fluxibri development environment after device wipe"
updated: 2025-10-21
---

# Fluxibri Core - Post-Device Wipe Recovery

## Overview

After device wipe, use this guide to restore the development environment. All code changes are in GitHub, but local config files need manual restoration.

**Key Point**: Your work is **safely backed up** in two places:
1. ✅ **GitHub** - All code changes and documentation (commits pushed)
2. ✅ **Local backups** - Config files on `/tmp/` (copy to external storage before wipe)

## Pre-Wipe Checklist ⚠️

**BEFORE wiping device, save these files to external USB/cloud storage**:

```bash
# Backup archive location
/tmp/fluxibri_backup_20251021_001652.tar.gz          (51KB - critical env files)
/tmp/fluxibri_config_backup_20251021_002038.tar.gz   (65KB - complete config)
/tmp/RESTORE_INSTRUCTIONS.txt                         (restoration guide)
```

**Latest commit pushed to GitHub**:
- Commit: `963d43999` - "fix: micro worker model path configuration"
- Branch: `main`
- Push status: ✅ Complete

## Post-Wipe Recovery Steps

### 1. Clone Fresh Repository

```bash
# After reinstalling OS
cd /home/matthias
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
```

### 2. Restore Config Files from Backup

**Option A: From USB/External Storage**
```bash
# Copy backup from external drive to /tmp
cp /mnt/usb/fluxibri_config_backup_20251021_002038.tar.gz /tmp/

# Extract into repository
tar -xzf /tmp/fluxibri_config_backup_20251021_002038.tar.gz
```

**Option B: Manually Recreate (if backup lost)**
See section "Manual Configuration" below.

### 3. Verify Restored Files

```bash
# Check critical files exist
ls -la .env
ls -la .env.local
ls -la certs/
ls -la deploy/compose/.env.compose

# Verify .env.local has HF_TOKEN
grep HF_TOKEN .env.local
```

### 4. Protect Secrets

```bash
# Ensure .env.local is not world-readable (contains HF_TOKEN)
chmod 600 .env.local .env
```

### 5. Verify Latest Code Changes

```bash
# Confirm you're on latest commit with worker fix
git log --oneline -5
# Should show: 963d43999 fix: micro worker model path configuration

# View the worker fix documentation
cat MICRO_WORKER_FIX_FINAL_KISS.md
```

### 6. Rebuild and Start Services

```bash
# Prepare environment (downloads models if needed)
./scripts/quickstart.sh --prepare-only

# Full build (with model downloads)
./scripts/quickstart.sh

# Start services
./fluxibri up --quick

# Test inference
./fluxibri ask "hello world"
```

## Manual Configuration (If Backup Lost)

If you lost the backup files, recreate `.env.local` manually:

### Critical Settings

**Hugging Face Token** (REQUIRED - get from https://huggingface.co/settings/tokens):
```bash
HF_TOKEN=hf_YOUR_TOKEN_HERE
HUGGINGFACE_TOKEN=${HF_TOKEN}
```

**Model Paths** (adjust to your setup):
```bash
MODEL_CACHE=/home/matthias/fluxibri-models
MICRO_MODEL_PATH=/home/matthias/fluxibri-models/tinyllama-1.1b-chat/tinyllama-1.1b-chat-v1.0.Q4_0.gguf
SMALL_MODEL_PATH=/home/matthias/fluxibri-models/tinyllama-1.1b-chat/tinyllama-1.1b-chat-v1.0.Q4_0.gguf
BIG_MODEL_PATH=/home/matthias/fluxibri-models/mistral-7b-instruct-v0.2/mistral-7b-instruct-v0.2.Q4_K_M.gguf
```

**Hardware Settings** (ARM64 CPU-only):
```bash
LLAMA_VULKAN=0
LLAMA_OPENCL=0
LLAMA_BLAS=1
LLAMA_N_GPU_LAYERS=0
LLAMA_OPENMP=1
BUILD_PARALLEL_LEVEL=2
CMAKE_BUILD_PARALLEL_LEVEL=2
MAKE_JOBS=2
```

**Development Overrides**:
```bash
REDIS_URL=redis://localhost:6379/0
EMBED_GRPC_ADDR=localhost:8125
EMBED_INSECURE=1
ORCHESTRATOR_INSECURE=1
WORKER_INSECURE=1
```

### Full `.env.local` Template

Create `/home/matthias/fluxibri_core/.env.local`:

```bash
# ============================================================================
# FLUXIBRI LOCAL DEVELOPMENT CONFIGURATION
# ============================================================================
# This file is GITIGNORED - contains machine-specific secrets and paths
# Update with your actual values after device wipe
# ============================================================================

# HUGGING FACE (REQUIRED - get from https://huggingface.co/settings/tokens)
HF_TOKEN=hf_YOUR_TOKEN_HERE
HUGGINGFACE_TOKEN=${HF_TOKEN}

# MODEL PATHS (HOST PATHS - for CLI validation)
MODEL_CACHE=/home/matthias/fluxibri-models
MICRO_MODEL_PATH=/home/matthias/fluxibri-models/tinyllama-1.1b-chat/tinyllama-1.1b-chat-v1.0.Q4_0.gguf
SMALL_MODEL_PATH=/home/matthias/fluxibri-models/tinyllama-1.1b-chat/tinyllama-1.1b-chat-v1.0.Q4_0.gguf
BIG_MODEL_PATH=/home/matthias/fluxibri-models/mistral-7b-instruct-v0.2/mistral-7b-instruct-v0.2.Q4_K_M.gguf

# HARDWARE CONFIGURATION (ARM64 Qualcomm Snapdragon X)
LLAMA_VULKAN=0
LLAMA_OPENCL=0
LLAMA_BLAS=1
LLAMA_N_GPU_LAYERS=0
LLAMA_OPENMP=1
LLAMA_ARM_BASELINE=armv8-a

# BUILD CONFIGURATION (prevent CPU overload)
BUILD_PARALLEL_LEVEL=2
CMAKE_BUILD_PARALLEL_LEVEL=2
MAKE_JOBS=2
QUICKSTART_PREBUILD_ALL=0

# DEVELOPMENT OVERRIDES
FLUXIBRI_BACKEND=llama.cpp
REDIS_URL=redis://localhost:6379/0
REDIS_HOST=localhost
REDIS_PORT=6379
ORCHESTRATOR_ADDR=localhost:9000
ORCHESTRATOR_INSECURE=1
EMBED_GRPC_ADDR=localhost:8125
EMBED_INSECURE=1
WORKER_INSECURE=1

# PERFORMANCE TUNING
ORCHESTRATOR_REQUEST_TIMEOUT=120s
WORKER_INFERENCE_TIMEOUT=90s
CASCADE_CONFIDENCE_THRESHOLD=0.5

# LOGGING
LOG_LEVEL=info
FLUXIBRI_DEBUG=0

# WEB RESEARCH
WEB_RESEARCH_ENABLED=1
WEB_RESEARCH_PROVIDER_PRIORITY=brave,searxng

# LATENT REASONING
LATENT_REASONER_ENABLED=1
```

### Recreate TLS Certificates

If you lost the `certs/` directory:

```bash
# Generate self-signed certificates
./scripts/setup_tls.sh

# Verify certificates created
ls -la certs/
```

## What Was Changed in Latest Commit

**Commit**: `963d43999`  
**Date**: 2025-10-21  
**Files Modified**:
1. `deploy/compose/docker-compose.yml` - Added model path overrides to `x-container-env`
2. `MICRO_WORKER_FIX_FINAL_KISS.md` - Documentation of the fix

**Why These Changes**:
- ✅ Fixed micro worker crashing due to path configuration issues
- ✅ Separated HOST paths (CLI validation) from CONTAINER paths (worker runtime)
- ✅ Workers now correctly receive `/models/...` paths when starting

See `MICRO_WORKER_FIX_FINAL_KISS.md` for complete technical details.

## Verification After Recovery

Test that system is working:

```bash
# 1. Check services started
./fluxibri status

# 2. Test inference
./fluxibri ask "What is the capital of France?"

# 3. Expected output: Response with confidence score, possibly cascading through tiers

# 4. View logs for any issues
./fluxibri logs orchestrator
```

## Important Notes

⚠️ **CRITICAL - Do NOT commit these files to Git**:
- `.env.local` - Contains HF_TOKEN (secret)
- `certs/*.key` - Private keys
- `.env.compose` - Generated at runtime

These are gitignored for security reasons. Always keep them local and backed up separately.

## Troubleshooting

**Q: HF_TOKEN is invalid after restore**  
A: Get new token from https://huggingface.co/settings/tokens, update `.env.local`, run `huggingface-cli login`

**Q: Model files not found**  
A: Run `./scripts/quickstart.sh --prepare-only` to validate and download missing models

**Q: Worker still not responding**  
A: Check logs with `docker logs compose-worker_micro-1`, verify model paths in docker-compose.yml

**Q: TLS certificate errors**  
A: Regenerate with `./scripts/setup_tls.sh`, restart services with `./fluxibri down && ./fluxibri up`

## Recovery Checklist

- [ ] Clone fresh repository
- [ ] Restore config backup from external storage
- [ ] Verify `.env.local` exists with HF_TOKEN
- [ ] Verify `certs/` directory restored
- [ ] Run `./scripts/quickstart.sh`
- [ ] Start services with `./fluxibri up --quick`
- [ ] Test with `./fluxibri ask "test query"`
- [ ] Confirm workers responding and cascading correctly

## Support

If recovery fails:

1. Check `AGENTS.md` for configuration guidelines
2. Review `MICRO_WORKER_FIX_FINAL_KISS.md` for worker-specific details
3. Run `./fluxibri self-check` for diagnostics
4. Check GitHub issues or create new one with:
   - Error output from `docker logs compose-*-1`
   - Output from `./fluxibri self-check`
   - Your `.env.local` structure (without HF_TOKEN value)

---

**Document Version**: 2025-10-21  
**Author**: AI Development Assistant  
**Last Updated**: 2025-10-21  
**Status**: Ready for device wipe ✅
