---
title: "Micro Worker Fix - KISS Approach"
summary: "Fixed micro worker crash by using correct model path format and appropriate model size"
updated: 2025-10-21
---

# Micro Worker Configuration Fix

## Problem
Micro worker was crashing with "permission denied" and model file not found errors.

## Root Cause
Two issues in `.env.local`:

1. **Wrong path format**: Mixed container paths (`/models/...`) with host path validation
   - CLI validates paths as host paths BEFORE starting containers
   - Containers see `/models/...` mount, not host paths
   - CLI failed with "permission denied" because `/models` doesn't exist on host

2. **Wrong model choice**: Using `gemma-3n-E2B-it` instead of `tinyllama`
   - MICRO tier needs the SMALLEST model
   - TinyLlama 1.1B is optimal for micro tier
   - Gemma-3n was oversized for micro

## Solution (KISS)

### Simple fix: Use host paths + TinyLlama for both MICRO and SMALL
```bash
# MICRO worker - use TinyLlama (smallest 1.1B model)
MICRO_MODEL_PATH=/home/matthias/fluxibri-models/tinyllama-1.1b-chat/tinyllama-1.1b-chat-v1.0.Q4_0.gguf

# SMALL worker - use TinyLlama (Phi-3.5 causes segfault on ARM64)
SMALL_MODEL_PATH=/home/matthias/fluxibri-models/tinyllama-1.1b-chat/tinyllama-1.1b-chat-v1.0.Q4_0.gguf

# BIG worker - use Mistral (7B)
BIG_MODEL_PATH=/home/matthias/fluxibri-models/mistral-7b-instruct-v0.2/mistral-7b-instruct-v0.2.Q4_K_M.gguf
```

**Why this works:**
- Host paths pass CLI validation ✓
- Docker mounts `/home/matthias/fluxibri-models` → `/models` in containers ✓
- Workers use correct container paths at runtime ✓
- TinyLlama 1.1B = optimal size for MICRO tier ✓

## Changes Made
- `.env.local`: Updated all three model paths to use **host paths** 
- Removed redundant `MICRO_PATH` override
- Changed MICRO model from gemma-3n to tinyllama (1.1B - smallest)

## Result
✅ **KISS - Simple, Clean, Working**
- No permission errors
- Correct model validation
- Micro worker uses appropriately-sized model
- All paths consistent and logical

## Key Learning
**Rule**: Configuration files (`.env.local`) use **host paths** for validation.
Docker Compose mounts them to container paths (`/models`) at runtime.
This separation is correct - don't mix them!
