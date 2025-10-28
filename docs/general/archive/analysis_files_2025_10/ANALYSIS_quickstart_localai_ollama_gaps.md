# Quickstart LocalAI/Ollama Integration - Gap Analysis

**Date**: 2025-10-21 **Context**: LocalAI/Ollama backend integration
(Tasks #1-9) completed, but quickstart.sh needs architectural updates

# # Executive Summary

**Status**: 🔴 **INCOMPLETE** - quickstart.sh is NOT fully prepared for
LocalAI/Ollama architecture

**Current State**: - ✅ LocalAI/Ollama services defined in
docker-compose.yml (lines 312-373) - ✅ Basic validation added to
prepare.sh (validate_localai_ollama_backends function) - ✅ Environment
variables configured in .env/.env.example - ❌ **NO model download logic
for LocalAI/Ollama** - ❌ **NO health check integration** for
LocalAI/Ollama services - ❌ **NO backend registry loading**
validation - ❌ **NO service startup orchestration** (dependency
order) - ❌ **NO integration tests** for new backends in quickstart flow

**Impact**: Users running
`./scripts/bootstrap/quickstart.sh && ./fluxibri up --quick` will
encounter: 1. LocalAI service starts but has NO models loaded → 500
errors 2. Ollama service starts but has NO models pulled → connection
failures 3. Orchestrator may fail to load backends.yaml → backend
selection errors 4. No visibility into which backends are actually
operational

------------------------------------------------------------------------

# # Detailed Gap Analysis

# ## 1. Model Download Logic (CRITICAL GAP)

**Current State**: - `prepare.sh` has `maybe_download_models()` function
(lines 962-1006) - Only downloads models for `MODEL_CACHE` paths
(llama.cpp GGUF files) - Uses `./fluxibri model env --download` command

**Missing**: - ❌ LocalAI model preparation (YAML configs or startup
model pull) - ❌ Ollama model pull commands (`ollama pull llama3:8b`) -
❌ Validation that LocalAI/Ollama models are actually accessible

**Required Implementation**:

``` bash
# In prepare.sh after maybe_download_models()

maybe_pull_localai_models() {
  if [[ "${LOCALAI_ENABLED:-0}" != "1" ]]; then
    return 0
  fi

  local model="${LOCALAI_MODEL:-phi-2}"
  local model_dir="${MODEL_CACHE}/localai"

# Check if model config exists or if we need to download
  if [[ ! -f "${model_dir}/${model}.yaml" ]]; then
    flux_log_info "Preparing LocalAI model configuration for ${model}..."
    mkdir -p "$model_dir"

# Option 1: Use LocalAI's model gallery (if available)
# Option 2: Create minimal YAML config for GGUF model
# Option 3: Rely on LOCALAI_STARTUP_MODEL env var (current approach)

    flux_log_warn "LocalAI model ${model} not found in ${model_dir}"
    flux_log_info "Models will be auto-downloaded on first LocalAI startup"
    flux_log_info "Configure via LOCALAI_STARTUP_MODEL or place YAML in ${model_dir}"
  fi
}

maybe_pull_ollama_models() {
  if [[ "${OLLAMA_ENABLED:-0}" != "1" ]]; then
    return 0
  fi

  local model="${OLLAMA_MODEL:-llama3:8b}"

# Check if ollama CLI is available (might be in Docker or host)
  if ! command -v ollama >/dev/null 2>&1; then
    flux_log_warn "ollama CLI not available on host"
    flux_log_info "Models will be pulled when Ollama container starts"
    flux_log_info "Or run: docker exec -it compose-ollama-1 ollama pull ${model}"
    return 0
  fi

# Attempt to pull model if ollama CLI available
  flux_log_info "Checking Ollama model ${model}..."
  if ! ollama list | grep -q "^${model}"; then
    flux_log_info "Pulling Ollama model ${model} (this may take a while)..."
    if ollama pull "$model"; then
      flux_log_success "✅ Ollama model ${model} ready"
    else
      flux_log_warn "Failed to pull ${model} - will retry in container"
    fi
  else
    flux_log_success "✅ Ollama model ${model} already present"
  fi
}
```

**Location**: Add after `maybe_download_models()` around line 1010

------------------------------------------------------------------------

# ## 2. Backend Registry Validation (HIGH PRIORITY)

**Current State**: - `backends.yaml.example` exists with 9 backend
definitions - `backends.yaml` was just updated (copied from example) -
NO validation that orchestrator can actually load this file

**Missing**: - ❌ Validation that `deploy/config/backends.yaml` exists
and is valid YAML - ❌ Check that orchestrator can parse backend
definitions - ❌ Verification that required backends match
WORKER\_\*\_BACKEND mappings

**Required Implementation**:

``` bash
# In prepare.sh

validate_backend_registry() {
  local registry_file="${repo_root}/deploy/config/backends.yaml"

  if [[ ! -f "$registry_file" ]]; then
    flux_log_warn "Backend registry not found: $registry_file"
    flux_log_info "Copying from example..."
    cp "${registry_file}.example" "$registry_file"
  fi

# Validate YAML syntax
  if command -v yq >/dev/null 2>&1; then
    if ! yq eval '.' "$registry_file" >/dev/null 2>&1; then
      flux_log_error "Invalid YAML in $registry_file"
      return 1
    fi
  fi

# Check that referenced backends exist for worker mappings
  local required_backends=()
  [[ "${LOCALAI_ENABLED:-0}" == "1" ]] && required_backends+=("localai_cpu" "localai_vulkan")
  [[ "${OLLAMA_ENABLED:-0}" == "1" ]] && required_backends+=("ollama_default" "ollama_gpu")

  for backend in "${required_backends[@]}"; do
    if ! grep -q "name: $backend" "$registry_file"; then
      flux_log_warn "Backend $backend not found in registry (required by worker mappings)"
    fi
  done

  flux_log_success "✅ Backend registry validated"
}
```

**Location**: Add before `qs_phase_complete` around line 1220

------------------------------------------------------------------------

# ## 3. Service Health Checks (MEDIUM PRIORITY)

**Current State**: - docker-compose.yml defines health checks for
LocalAI and Ollama - NO integration with quickstart flow to wait for
services - `./fluxibri up` may start before backends are ready

**Missing**: - ❌ Wait for LocalAI/Ollama health endpoints before
declaring success - ❌ Timeout handling if services don't become
healthy - ❌ Clear error messages if health checks fail

**Required Implementation**:

``` bash
# In deploy.sh or new quickstart/health_check.sh

wait_for_localai_health() {
  if [[ "${LOCALAI_ENABLED:-0}" != "1" ]]; then
    return 0
  fi

  local url="${LOCALAI_URL:-http://localhost:8080}"
  local max_wait=60  # seconds
  local elapsed=0

  flux_log_info "Waiting for LocalAI to be healthy at ${url}..."

  while (( elapsed < max_wait )); do
    if curl -sf "${url}/readiness" >/dev/null 2>&1; then
      flux_log_success "✅ LocalAI is healthy"
      return 0
    fi
    sleep 2
    elapsed=$((elapsed + 2))
  done

  flux_log_error "LocalAI did not become healthy after ${max_wait}s"
  flux_log_info "Check logs: docker logs compose-localai-1"
  return 1
}

wait_for_ollama_health() {
  if [[ "${OLLAMA_ENABLED:-0}" != "1" ]]; then
    return 0
  fi

  local url="${OLLAMA_URL:-http://localhost:11434}"
  local max_wait=30
  local elapsed=0

  flux_log_info "Waiting for Ollama to be healthy at ${url}..."

  while (( elapsed < max_wait )); do
    if curl -sf "${url}/api/tags" >/dev/null 2>&1; then
      flux_log_success "✅ Ollama is healthy"
      return 0
    fi
    sleep 2
    elapsed=$((elapsed + 2))
  done

  flux_log_error "Ollama did not become healthy after ${max_wait}s"
  return 1
}
```

**Location**: Add to `deploy.sh` or create
`scripts/quickstart/health_check.sh`

------------------------------------------------------------------------

# ## 4. Service Startup Orchestration (LOW PRIORITY)

**Current State**: - docker-compose starts all services in parallel - NO
explicit dependency ordering for LocalAI/Ollama - May cause race
conditions if orchestrator starts before backends

**Missing**: - ❌ Explicit depends_on relationships in
docker-compose.yml - ❌ Startup sequencing (Redis → LocalAI/Ollama →
Orchestrator → Workers)

**Recommendation**: Update docker-compose.yml to add:

``` yaml
services:
  orchestrator:
    depends_on:
      redis:
        condition: service_healthy
      localai:
        condition: service_healthy  # Only if LOCALAI_ENABLED=1
      ollama:
        condition: service_healthy  # Only if OLLAMA_ENABLED=1
```

**Caveat**: This requires profiles or conditional compose (future
enhancement)

------------------------------------------------------------------------

# ## 5. PRD Accuracy Issues

**Current PRD Claims** (lines 69-72): \> **Current Status (October
2025)** \> - 🚧 **Scheduler & Integration Iteration**: Planning
completed for LocalAI/Ollama energy-aware routing and containerized
end-to-end tests (see
docs/technical/plans/Ollama_Energy_Testing_Iteration.md). Implementation
scheduled next.

**Reality**: - ✅ LocalAI/Ollama adapters implemented (Tasks #1-9) - ✅
E2E tests created (pkg/orchestrator/e2e_localai_test.go) - ✅ Docker
Compose services configured - ❌ **NOT** integrated into quickstart
flow - ❌ **NOT** validated end-to-end with `./fluxibri up`

**Required Update**:

``` markdown
**Current Status (October 2025)**

**Production validation complete**:
- ✅ **LocalAI/Ollama Backend Integration** (October 2025): Phase 1 COMPLETE
  - LocalAI adapter: OpenAI-compatible REST API with streaming support
  - Ollama adapter: REST API for curated model management
  - Docker Compose services with health checks, resource limits
  - E2E test suite (3 test functions, 7 subtests)
  - Configuration: 32 new environment variables
  - **Status**: Code complete, quickstart integration IN PROGRESS
- ✅ **Worker Cascade MVP**: 92% improvement validated (9.4s avg latency)
- ✅ **Latent Steering Phase 1**: Foundation deployed (158 papers, llama.cpp integration)
- ✅ **Multi-Backend Architecture**: Designed and tested (85% unit test pass rate)
- ✅ **Status Streaming**: Redis PubSub operational (tier selection visibility)
- ✅ **Warm Cache**: 57-60% speedup validated (LLAMA_CACHE_PROMPT=1)
- 🚧 **Quickstart Integration**: Model downloads, health checks, deploy orchestration (scheduled next)
```

------------------------------------------------------------------------

# # Implementation Priority

# ## P0 (Immediate - Blocking Stack Startup)

1.  ✅ Fix `envcompose-helper` binary format error (rebuild)
2.  ❌ Add LocalAI/Ollama model download logic to `prepare.sh`
3.  ❌ Validate `backends.yaml` exists and is parseable
4.  ❌ Add health check waits to deployment flow

# ## P1 (High - User Experience)

5.  ❌ Update PRD to reflect actual implementation status
6.  ❌ Add model pull commands to deployment docs
7.  ❌ Create troubleshooting guide for LocalAI/Ollama failures

# ## P2 (Medium - Nice to Have)

8.  ❌ Service startup orchestration (depends_on with conditions)
9.  ❌ Integration tests for full quickstart + deploy flow
10. ❌ Automated E2E tests in CI/CD

------------------------------------------------------------------------

# # Recommended Action Plan

# ## Phase 1: Immediate Fixes (30-60 minutes)

1.  Rebuild `envcompose-helper` binary
2.  Add `maybe_pull_localai_models()` and `maybe_pull_ollama_models()`
    to `prepare.sh`
3.  Add `validate_backend_registry()` to `prepare.sh`
4.  Test: `./scripts/bootstrap/quickstart.sh --prepare-only`

# ## Phase 2: Deploy Integration (30-45 minutes)

5.  Add `wait_for_localai_health()` and `wait_for_ollama_health()` to
    `deploy.sh`
6.  Update `./fluxibri up` command to wait for backend health
7.  Test: `./scripts/bootstrap/quickstart.sh && ./fluxibri up --quick`

# ## Phase 3: Documentation (15-30 minutes)

8.  Update PRD Section "Current Status" with actual implementation
9.  Add LocalAI/Ollama troubleshooting to User Guide
10. Document manual model pull commands for offline scenarios

# ## Phase 4: Validation (30 minutes)

11. Run full stack:
    `./scripts/bootstrap/quickstart.sh && ./fluxibri up --quick`
12. Test inference: `./fluxibri ask "hello world"`
13. Verify all services healthy: `docker ps`, health check endpoints
14. Commit and push all changes

------------------------------------------------------------------------

# # Test Plan

# ## Smoke Test (Minimum Viable)

``` bash
# 1. Clean state
docker compose -f deploy/compose/docker-compose.yml down -v

# 2. Run quickstart
QUICKSTART_ALLOW_DIRTY=1 ./scripts/bootstrap/quickstart.sh

# 3. Start stack
./fluxibri up --quick

# 4. Verify services
docker ps | grep -E "localai|ollama|orchestrator"
curl -sf http://localhost:8080/readiness  # LocalAI
curl -sf http://localhost:11434/api/tags  # Ollama

# 5. Test inference
./fluxibri ask "what is 2+2?"

# Expected: Answer generated via LocalAI or Ollama backend
```

# ## Integration Test (Comprehensive)

``` bash
# Run E2E tests
go test -tags=e2e ./pkg/orchestrator -run TestE2E_LocalAI -v
go test -tags=e2e ./pkg/orchestrator -run TestE2E_Ollama -v

# Verify backend selection
./fluxibri ask "complex math problem" --debug
# Expected: Should see backend selection logic in logs
```

------------------------------------------------------------------------

# # Conclusion

**The quickstart.sh integration is \~40% complete**. The core
LocalAI/Ollama code works (adapters, tests, compose), but the
**deployment automation is missing**:

-   ❌ Model downloads
-   ❌ Health check waits
-   ❌ Backend registry validation

**Estimated work to completion**: 2-3 hours

**Blocker for MLP**: YES - users cannot successfully run `./fluxibri up`
without manual intervention

**Recommendation**: Complete Phases 1-2 before declaring LocalAI/Ollama
integration "done"
