---
title: "Micro Worker Configuration - Final KISS Fix"
summary: "Separated HOST paths (CLI validation) from CONTAINER paths (worker runtime)"
updated: 2025-10-21
---

# Micro Worker Path Configuration - KISS Solution

## Problem
Worker was crashing because of path confusion:
- CLI validation runs on **HOST** → needs `/home/matthias/fluxibri-models/...`
- Worker runtime is in **CONTAINER** → needs `/models/...` (mount point)
- Variables were inconsistent, causing "permission denied" errors

## Solution Applied

### 1. `.env.local` - HOST PATHS (for CLI validation)
```bash
MODEL_CACHE=/home/matthias/fluxibri-models
MICRO_MODEL_PATH=/home/matthias/fluxibri-models/tinyllama-1.1b-chat/tinyllama-1.1b-chat-v1.0.Q4_0.gguf
SMALL_MODEL_PATH=/home/matthias/fluxibri-models/tinyllama-1.1b-chat/tinyllama-1.1b-chat-v1.0.Q4_0.gguf
BIG_MODEL_PATH=/home/matthias/fluxibri-models/mistral-7b-instruct-v0.2/mistral-7b-instruct-v0.2.Q4_K_M.gguf
```
✓ CLI validates these paths exist on host
✓ Pass validation before starting containers

### 2. `docker-compose.yml` - CONTAINER PATHS (overrides for workers)
Added to `x-container-env:` section:
```yaml
# Model paths (containers see /models mount, not /home/matthias)
MICRO_MODEL_PATH: "/models/tinyllama-1.1b-chat/tinyllama-1.1b-chat-v1.0.Q4_0.gguf"
SMALL_MODEL_PATH: "/models/tinyllama-1.1b-chat/tinyllama-1.1b-chat-v1.0.Q4_0.gguf"
BIG_MODEL_PATH: "/models/mistral-7b-instruct-v0.2/mistral-7b-instruct-v0.2.Q4_K_M.gguf"
```
✓ Override happens when container starts
✓ Workers see correct `/models/...` paths
✓ Docker mount: `${MODEL_CACHE}:/models:ro` makes files available

## How It Works

```
┌─────────────────────────────────────────────┐
│ LOCAL DEVELOPMENT MACHINE                   │
│                                             │
│  CLI: ./fluxibri ask "hello"               │
│  ↓                                          │
│  Reads .env.local                           │
│  ✓ Validates: /home/matthias/... (HOST)    │
│  ✓ Pass validation                          │
│                                             │
│  Starts docker-compose                      │
│  ↓                                          │
│  docker-compose loads:                      │
│  • env_file: .env, .env.local               │
│  • environment: (x-container-env overrides) │
│                                             │
└──────────┬──────────────────────────────────┘
           │
           ↓
┌─────────────────────────────────────────────┐
│ INSIDE CONTAINER (worker_micro)            │
│                                             │
│  Worker receives environment:               │
│  MICRO_MODEL_PATH=/models/tinyllama.../... │
│  ↓                                          │
│  Opens file: /models/tinyllama.../...      │
│  ✓ Finds file via Docker mount              │
│  ✓ Loads model successfully                 │
│  ✓ CPU usage starts (inference runs)        │
│                                             │
└─────────────────────────────────────────────┘
```

## Key Points

✅ **DRY Principle**: Single source for paths (${MODEL_CACHE})
✅ **KISS**: Simple path transform in docker-compose
✅ **Clear Separation**: Host validation vs. Container runtime
✅ **Model Choices**:
   - MICRO: TinyLlama 1.1B (smallest, ARM64-optimized)
   - SMALL: TinyLlama 1.1B (proven stable on ARM64)
   - BIG: Mistral 7B (full model)

## Files Modified

1. `.env.local` - Use HOST paths for validation
2. `docker-compose.yml` - Add container path overrides to `x-container-env`

## Result

✅ **FIXED** - Worker receives correct paths and loads models
✅ **CLEAN** - No duplication, single source of truth
✅ **LOGICAL** - Clear separation of concerns
