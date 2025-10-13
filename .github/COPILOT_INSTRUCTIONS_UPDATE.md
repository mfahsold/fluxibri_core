---
title: "Copilot Instructions Update Summary"
summary: Changes made to .github/copilot-instructions.md based on recent debugging work
updated: 2025-10-13
---

# Copilot Instructions Update Summary

## Changes Made

Updated `.github/copilot-instructions.md` to reflect **actual current architecture** discovered during October 13, 2025 debugging session.

### 1. Backend Architecture Correction ✅

**BEFORE (Incorrect)**:
```
**NEW: vLLM-First Inference Architecture** (October 2025):
- **worker_pico**: ONNX (CPU-only, minimal inference for edge cases)
- **worker_micro**: vLLM (GPU-accelerated, latent computing)
- **worker_small**: vLLM (GPU-accelerated, general purpose)
- **worker_big**: vLLM (GPU-accelerated, high performance)
- **embeddings**: llama.cpp (via embed_server only, NOT for inference)
- **llama.cpp REMOVED** from inference workers (batch size issues solved)
```

**AFTER (Correct)**:
```
**CRITICAL: Backend Architecture Reality Check** (October 2025):
- **ACTUAL STATE**: Workers currently use **llama.cpp CGO bindings** (in-process, no HTTP)
  - FLUXIBRI_BACKEND=llama.cpp (default) → pkg/llm_service/llama_native.go (581 lines CGO)
  - Build tags: //go:build cgo && llama - must compile with -tags llama
  - Direct memory access, no network overhead, 5-10× faster than HTTP
  - Model loading: /models/*.gguf files loaded into process memory
- **Future Migration**: vLLM planned for Phase 2 (not yet deployed)
```

**Why**: Recent debugging revealed workers are NOT using vLLM. They use in-process CGO bindings to llama.cpp. The vLLM architecture is planned but not deployed.

### 2. Multi-Backend Strategy Clarification ✅

**BEFORE**:
```
**Multi-Backend Strategy** (Phase 2 active):
- **vLLM**: PRIMARY backend for all inference workers (micro/small/big)
  - CUDA-only, 71% faster throughput (60 vs 35 TPS on RTX 4090)
  - Config: FLUXIBRI_BACKEND=vllm, VLLM_ENDPOINT=http://vllm_server:8000
- **llama.cpp**: DEPRECATED for inference, only used for embeddings
```

**AFTER**:
```
**Multi-Backend Strategy** (Roadmap - NOT YET DEPLOYED):
- **Current Default**: llama.cpp CGO bindings (in-process)
  - Build: CGO_ENABLED=1 go build -tags llama
  - Config: FLUXIBRI_BACKEND=llama.cpp (default)
  - Implementation: pkg/llm_service/llama_native.go (581 lines)
- **Future Backends** (Phase 2+, configured but not active):
  - **vLLM**: CUDA-only, 71% faster throughput (planned for micro/small/big)
  - **ONNX**: CPU-only for worker_pico
  - **SGLang**: 6.4× throughput for structured outputs (Phase 3)
- **Backend Selection**: pkg/llm_service/service.go:NewFromEnv() has explicit cases:
  case "llama.cpp", "llama":  // ← DEFAULT, routes to CGO
  case "llama-server":        // ← HTTP fallback if needed
  case "vllm", "tensorrt":    // ← Future Phase 2
```

**Why**: Document actual current state vs. future roadmap to prevent confusion.

### 3. New Debugging Section ✅

**ADDED**: Complete debugging pattern from real October 13 incident:

```markdown
**Debugging Worker Inference Issues** (Real Example - October 2025):
- **Symptom**: Queries return "unable to derive an answer" with confidence=0
- **Wrong Hypothesis**: Orchestrator validation too strict (❌ time sink!)
- **Actual Root Cause**: Worker backend misconfiguration (HTTP connection refused)
- **Debug Pattern**:
  1. Add temporary logging to pkg/orchestrator/worker_cascade.go
  2. Check worker logs for backend selection
  3. Verify actual service initialization
  4. Test backend directly
- **Key Insight**: Empty worker output is usually backend failure, NOT validation failure
- **Quick Test**: Simple query should work if backend is healthy
```

**Why**: This real debugging pattern will save hours for future AI agents hitting the same issue.

### 4. Docker Build Troubleshooting ✅

**ADDED**: Common Docker caching pitfall:

```markdown
- **Docker image not updating with code changes** → Docker may cache layers even with --no-cache
  - Check running container image: docker inspect compose-worker_small-1 | grep Image
  - Verify new image exists: docker images | grep worker_small (check timestamp)
  - Force rebuild: docker compose -f deploy/compose/docker-compose.yml build --no-cache worker_small
  - **Critical**: After rebuild, MUST restart container: docker compose -p compose restart worker_small
  - Verify new code loaded: Check logs for recent diagnostic messages (e.g., emoji-tagged logs)
```

**Why**: During debugging, discovered that rebuilding Docker images doesn't automatically update running containers.

## Impact

These changes prevent future AI agents from:

1. **Assuming vLLM is active** when it's not (wasting time debugging non-existent services)
2. **Missing the HTTP connection pattern** that indicates backend misconfiguration
3. **Forgetting to restart containers** after rebuilding Docker images
4. **Chasing validation logic** when the real issue is backend initialization

## Files Modified

- `.github/copilot-instructions.md` (4 sections updated, ~40 lines changed)

## Next Steps

Future updates should:

1. **Update when vLLM is actually deployed** - Change "Roadmap - NOT YET DEPLOYED" to "Phase 2 Active"
2. **Add performance benchmarks** once vLLM migration completes
3. **Document migration path** from llama.cpp CGO to vLLM for reference
4. **Keep debugging patterns** - add new real examples as discovered

## Verification

To verify the instructions are accurate:

```bash
# 1. Check actual backend in use
docker logs compose-worker_small-1 2>&1 | grep -E "BACKEND|llama.cpp"

# 2. Verify CGO bindings exist
ls -la pkg/llm_service/llama_native.go

# 3. Check build tags
head -1 pkg/llm_service/llama_native.go  # Should show: //go:build cgo && llama

# 4. Test simple query
./fluxibri ask "What is 2+2?"  # Should get actual answer via CGO, not HTTP error
```

## Related Documents

- `RAG_FIX_COMPLETE_SUMMARY.md` - Full debugging journey that revealed these issues
- `PLAN_IN_PROCESS_LLAMA.md` - Migration plan for CGO backend fix
- `AGENTS.md` - Canonical rules (unchanged, still correct)
- `pkg/llm_service/service.go` - Backend selection code with recent fixes

---

**Status**: ✅ Complete  
**Confidence**: 100% (based on actual debugging evidence from October 13, 2025)  
**Breaking Changes**: None (documentation only, no code changes)
