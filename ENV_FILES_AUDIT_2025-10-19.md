---
title: "Environment Files Audit (October 19, 2025)"
summary: Comprehensive audit of .env, .env.example, .env.local, and .env.local.example files for duplicates, inconsistencies, and missing documentation
updated: 2025-10-19
---

## Executive Summary

**Status**: ⚠️ **ISSUES FOUND** - Multiple configuration inconsistencies between env files that violate DRY principle

**Key Findings**:
1. **Critical Gap**: Phase 2 extracted worker configuration variables (7 vars) missing from `.env` (in `.env.example` only)
2. **Critical Gap**: Worker tier configuration (PICO_*, WORKER_HEALTH_*) missing from `.env`
3. **Consistency Issue**: Phase 1 job queue variables (JOB_QUEUE_*) missing from `.env`
4. **Documentation Mismatch**: `.env.local` has values not documented in `.env.local.example`

## Files Audited

- ✅ `.env` - 106 variables (tracked in git, production defaults)
- ✅ `.env.example` - 116 variables (documentation template)
- ✅ `.env.local` - 20 variables (machine-specific, gitignored)
- ✅ `.env.local.example` - 140+ documented options
- ✅ `.envrc` - direnv configuration

## Issues Identified

### Issue 1: Phase 2 Variables Missing from `.env` (CRITICAL)

**Location**: Phase 2 configuration (WRK-CF-004) extracted defaults

**Missing Variables** (in `.env.example` but NOT in `.env`):
```
✅ LATENT_REASONER_HOST=localhost
✅ LATENT_REASONER_PORT=5001
✅ LATENT_MODEL_SIZE=32
✅ LATENT_MODEL_VECTOR_DIM=256
✅ VOICE_DEFAULT_LANGUAGE=en
✅ VOICE_DEFAULT_VOICE=default
✅ VOICE_VAD_THRESHOLD=0.5
```

**Impact**: These variables should be in `.env` with defaults, not just `.env.example`

**Root Cause**: Phase 2 (WRK-CF-004) added these to `.env.example` and `init.go` but didn't add them to `.env`

**Fix**: Add all 7 variables to `.env` with their default values

---

### Issue 2: Worker Tier Configuration Missing from `.env` (CRITICAL)

**Location**: Phase 1 worker tier configuration

**Missing Variables** (in `.env.example` but NOT in `.env`):
```
✅ JOB_QUEUE_PICO=jobs.pico          (JOB_QUEUE_MICRO/SMALL/BIG exist in .env)
✅ WORKER_HEALTH_PORT_MICRO=8083
✅ WORKER_HEALTH_PORT_SMALL=8082
✅ WORKER_HEALTH_PORT_BIG=8081
✅ WORKER_HEALTH_PORT_PICO=8084
✅ PICO_RETRIEVAL_TIMEOUT_SEC=3
✅ PICO_EMBEDDING_TIMEOUT_SEC=2
✅ PICO_QUESTION_TIMEOUT_SEC=1
```

**Impact**: Pico tier and health port configuration has no defaults in `.env` (only in `.env.example`)

**Root Cause**: Phase 1 added worker configuration but `.env` was not fully updated

**Fix**: Add all missing worker tier variables to `.env` with defaults

---

### Issue 3: Documentation Inconsistency in `.env.local.example`

**Problem**: `.env.local` has active values (WHISPER_BIN, WHISPER_MODEL_PATH, VOICE_*) that are not documented in `.env.local.example`

**Current `.env.local` values**:
```properties
VOICE_CHANNELS=1
VOICE_SAMPLE_RATE=16000
WHISPER_BIN=/home/codeai/fluxibri_core/local_tools/whisper/bin/whisper
WHISPER_MODEL_PATH=/home/codeai/fluxibri_core/local_tools/whisper/models/ggml-small.en-q5_1.bin
```

**Missing from `.env.local.example`**: Documentation for voice processing configuration

**Fix**: Add VOICE_* and WHISPER_* variables to both `.env` and `.env.local.example` with documentation

---

### Issue 4: Duplicate Values Between `.env` and `.env.local`

**Expected Duplicates** (machine-specific overrides):
```
BIG_MODEL_PATH              ✅ (different path in .env.local)
ENERGY_MODE                 ✅ (override)
FLUXIBRI_BACKEND            ✅ (override)
HF_TOKEN                    ✅ (personal token)
MICRO_MODEL_PATH            ✅ (different path in .env.local)
MICRO_PATH                  ✅ (different path in .env.local)
MISTRAL_PATH                ✅ (different path in .env.local)
MODEL_CACHE                 ✅ (different path in .env.local)
REGISTRY                    ✅ (override)
SMALL_MODEL_PATH            ✅ (different path in .env.local)
```

**Status**: ✅ ALL EXPECTED - These are intentional machine-specific overrides (DRY compliant)

---

### Issue 5: Commented vs Uncommented Variables

**Commented in `.env`** (available but inactive):
```properties
# GGML_ATTACH_OPENCL=0
# GGML_USE_VULKAN=0
# GGML_VULKAN_DEVICE=0
# EMBED_GRPC_ADDR=localhost:8125
# EMBED_INSECURE=1
```

**Status**: ✅ CORRECT - These should be overridden in `.env.local`, not `.env` (DRY principle)

---

## Summary of Required Fixes

### Fix #1: Add Phase 2 Variables to `.env`
Add after "PICO tier timeout configuration" section:

```bash
LATENT_REASONER_HOST=localhost
LATENT_REASONER_PORT=5001
LATENT_MODEL_SIZE=32
LATENT_MODEL_VECTOR_DIM=256
VOICE_DEFAULT_LANGUAGE=en
VOICE_DEFAULT_VOICE=default
VOICE_VAD_THRESHOLD=0.5
```

### Fix #2: Add Missing Worker Tier Variables to `.env`
Add to worker configuration section:

```bash
JOB_QUEUE_PICO=jobs.pico
WORKER_HEALTH_PORT_MICRO=8083
WORKER_HEALTH_PORT_SMALL=8082
WORKER_HEALTH_PORT_BIG=8081
WORKER_HEALTH_PORT_PICO=8084
PICO_RETRIEVAL_TIMEOUT_SEC=3
PICO_EMBEDDING_TIMEOUT_SEC=2
PICO_QUESTION_TIMEOUT_SEC=1
```

### Fix #3: Add Voice Configuration to `.env`
Add voice processing section with defaults:

```bash
# Voice Operations Configuration (Voice Tier)
VOICE_CHANNELS=1
VOICE_SAMPLE_RATE=16000
VOICE_VAD_WINDOW_MS=512
```

### Fix #4: Document Voice/Whisper in `.env.local.example`
Add comprehensive documentation section for voice configuration

### Fix #5: Verify All Defaults Are In Viper
Confirm all variables have `viper.SetDefault()` calls in `pkg/config/config.go` or `pkg/worker/init/init.go`

---

## Checklist for Fixes

- [ ] Add Phase 2 variables to `.env` (7 vars)
- [ ] Add PICO/worker health configuration to `.env` (8 vars)
- [ ] Add voice configuration to `.env` (3 vars)
- [ ] Document voice/whisper in `.env.local.example`
- [ ] Verify `.env.example` matches `.env` layout (same section order)
- [ ] Verify all variables have Viper defaults in code
- [ ] Run env file validation script
- [ ] Test quickstart with updated env files
- [ ] Update CHANGELOG with env file fixes

---

## DRY Principle Compliance

**Current Status**: 
- ✅ `.env` = repository defaults (tracked in git)
- ✅ `.env.local` = machine-specific overrides (gitignored)
- ✅ `.env.example` = documentation template
- ✅ `.env.local.example` = override examples
- ⚠️ Some Phase 2 variables missing from `.env` (violations of DRY)

**After Fixes**: All variables will be properly distributed:
- Production defaults → `.env`
- Documentation → `.env.example`
- Developer examples → `.env.local.example`
- Machine overrides → `.env.local`

---

## Files to Update

1. `.env` - Add Phase 2 + worker + voice variables
2. `.env.local.example` - Document voice/whisper configuration
3. (Optional) `.env.example` - Verify consistency with `.env`
4. Possibly `pkg/config/config.go` - Ensure Viper.SetDefault() for all new vars

---

## References

- **AGENTS.md**: DRY/KISS principle for configuration management (ENV files section)
- **Config_Pattern_Comparison.md**: Configuration hierarchy documentation
- **Phase 2 Work**: WRK-CF-004 (Extract hardcoded defaults to Viper)
