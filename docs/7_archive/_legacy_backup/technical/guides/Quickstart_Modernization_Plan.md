# Quickstart.sh Modernization Plan (2025-10-17)

# # 🚫 Scope Exclusions

**IMPORTANT**: This plan explicitly **EXCLUDES** the following: - ❌
**GitHub Actions integration** (too expensive for current use-case) - ❌
**CI/CD cloud services** (actions/cache, AWS S3, etc.) - ❌ **Remote
build execution** (GitHub Codespaces, cloud builders)

**Focus**: Local developer experience optimization with **zero external
costs**.

# # Executive Summary

The `scripts/bootstrap/quickstart.sh` is already well-structured
(modular phases, cache mechanism, parallel execution) but can be
significantly improved with:

1.  **Git-based change detection** (vs. timestamp-based)
2.  **Component-aware selective rebuilds** (only rebuild what changed)
3.  **Robust cache invalidation** (prevent stale Docker layers)
4.  **Better ENV variable handling** (atomic loading, validation)

**Priority**: Phase 1 (Git-based change detection) addresses the most
critical issue encountered today: Docker cache not being properly
invalidated when Dockerfile changes.

**Cost**: \$0 (all optimizations are local filesystem-based)

# # Current Architecture Analysis

# ## Strengths ✅

-   **Modular pipeline**: Clean separation into phases
    (prepare/build/test/preflight)
-   **Cache mechanism**: Skips phases based on timestamps
    (`.quickstart_stamp_*`)
-   **Parallel execution**: Can run build and preflight concurrently
-   **Comprehensive error handling**: Traps and detailed failure
    summaries
-   **Flexible configuration**: Rich command-line options (`--force-*`,
    `--skip-*`)

# ## Weaknesses ❌

1.  **Timestamp-based change detection is fragile**:
    - Git operations (checkout, pull, rebase) don't update file mtimes
        reliably
    - Docker build cache ignores file changes if timestamps are stale
    - Example: Today's Dockerfile fix wasn't applied despite
        `--force-build` because Docker cached old layers
2.  **No component-aware rebuilds**:
    - Changes to `pkg/orchestrator/` force rebuild of ALL components
    - Wastes time rebuilding unrelated services
3.  **Docker cache invalidation is implicit**:
    - Relies on Docker's internal heuristics (layer hash comparison)
    - No explicit check for Dockerfile changes
    - Result: Stale cache layers persist across builds
4.  **ENV variable handling is error-prone**:
    - Multiple sourcing points (`.env`, `.env.local`, shell exports)
    - No validation that required variables are set
    - Docker builds fail silently with empty TAG/REGISTRY

# # Phase 1: Git-Based Change Detection (HIGHEST PRIORITY)

# ## Problem Statement

**Current Implementation** (`scripts/quickstart/common.sh:98`):

``` bash
qs_sources_changed_since_stamp() {
  local stamp="$1"; shift
  [[ ! -f "$stamp" ]] && return 0
  for path in "$@"; do
    if [[ -d "$path" ]]; then
      if find "$path" -type f -newer "$stamp" -print -quit | grep -q .; then
        return 0
      fi
    elif [[ -f "$path" ]]; then
      [[ "$path" -nt "$stamp" ]] && return 0
    fi
  done
  return 1
}
```

**Issues:** - `find -newer` compares mtimes, which git doesn't update on
checkout - `[[ -nt ]]` fails for files restored from git (old mtime
preserved) - No awareness of git history (can't detect reverts,
cherry-picks)

# ## Solution: Git-Diff-Based Change Detection

**New Implementation**:

``` bash
# Git-based change detection with component awareness
qs_git_changed_components() {
  local ref="${1:-HEAD~1}"  # Default: compare to previous commit
  local -A components=()    # Associative array for component tracking

# Get changed files from git
  local -a changed_files
  if ! mapfile -t changed_files < <(git diff --name-only "$ref" 2>/dev/null); then
    flux_log_warn "Git diff failed (not a git repo or detached HEAD?)"
    return 1  # Fallback to timestamp detection
  fi

  [[ ${#changed_files[@]} -eq 0 ]] && return 1  # No changes

# Categorize changes by component
  for file in "${changed_files[@]}"; do
    case "$file" in
# Go CLI binaries
      cmd/fluxibri/*|cmd/config_helper/*|cmd/llama_flags/*)
        components[cli]=1
        ;;
# Go packages
      pkg/orchestrator/*|pkg/worker/*|pkg/llm_service/*)
        components[orchestrator]=1
        ;;
      pkg/retriever/*|pkg/warpstore/*)
        components[retriever]=1
        ;;
      pkg/*)
        components[pkg_common]=1
        ;;
# Docker infrastructure
      infra/docker/*)
# Dockerfile changes ALWAYS invalidate Docker cache
        components[docker_infra]=1
        ;;
      deploy/compose/*.yml)
        components[docker_compose]=1
        ;;
      Dockerfile|Dockerfile.*)
        components[dockerfile]=1
        ;;
# Configuration
      *.env|*.env.*|config.toml|*.yaml|*.yml)
        components[config]=1
        ;;
# llama.cpp submodule
      third_party/llama.cpp/*)
        components[llama_cpp]=1
        ;;
# Documentation (skip rebuild)
      docs/*|*.md|README*|LICENSE*)
        components[docs]=1
        ;;
    esac
  done

# Export component flags for caller
  local component
  for component in "${!components[@]}"; do
    echo "$component"
  done

  return 0
}

# Enhanced phase decision logic
should_run_phase_git() {
  local force_flag=$1 phase=$2
  shift 2

# Always run if forced
  (( force_flag )) && return 0

# Try git-based detection first
  local -a changed_components
  if mapfile -t changed_components < <(qs_git_changed_components); then
    flux_log_debug "Git detected changes in components: ${changed_components[*]}"

# Determine if this phase should run based on changed components
    case "$phase" in
      prepare)
# Prepare runs if llama.cpp, config, or Go packages changed
        for comp in "${changed_components[@]}"; do
          case "$comp" in
            llama_cpp|pkg_common|config) return 0 ;;
          esac
        done
        ;;
      build)
# Build runs if CLI, Go packages, Docker files, or llama.cpp changed
        for comp in "${changed_components[@]}"; do
          case "$comp" in
            cli|orchestrator|retriever|pkg_common|docker_infra|dockerfile|docker_compose|llama_cpp)
              return 0
              ;;
          esac
        done
        ;;
      preflight)
# Preflight runs if CLI or config changed
        for comp in "${changed_components[@]}"; do
          case "$comp" in
            cli|config) return 0 ;;
          esac
        done
        ;;
      quick-tests|smoke-tests)
# Tests run if any source files changed (skip docs-only changes)
        for comp in "${changed_components[@]}"; do
          [[ "$comp" != "docs" ]] && return 0
        done
        ;;
    esac

# No relevant changes detected
    flux_log_debug "Phase '$phase' skipped: no relevant component changes"
    return 1
  fi

# Fallback to original timestamp method
  flux_log_debug "Git detection unavailable, using timestamp fallback"
  local stamp
  stamp="$(qs_stamp_path "$phase")"
  qs_sources_changed_since_stamp "$stamp" "$@" && return 0 || return 1
}
```

# ## Integration Strategy

**Step 1**: Add new functions to `scripts/quickstart/common.sh` **Step
2**: Update `scripts/bootstrap/quickstart.sh:should_run_phase()` to call
`should_run_phase_git()` first **Step 3**: Keep original
`qs_sources_changed_since_stamp()` as fallback for non-git environments

**Backward Compatibility**: - Git detection is opt-in (falls back to
timestamps if git fails) - Existing `--force-*` flags override all
detection logic - Timestamps still used when git is unavailable (CI
artifacts, tarballs)

# # Phase 2: Docker Cache Invalidation (HIGH PRIORITY)

# ## Problem Statement

**Today's Issue**: Dockerfile changed (`-DGGML_VULKAN=OFF`), but Docker
build used cached layers with old flags (`-DGGML_VULKAN=ON`).

**Root Cause**: - Docker BuildKit caches intermediate layers based on
layer content hashes - Dockerfile RUN commands are hashed as-is (the
shell script text) - If the shell script text doesn't change, cache is
reused - BUT: The shell script may produce different results if ENV
variables changed!

**Example**:

``` dockerfile
RUN default_cmake_args='-DGGML_VULKAN=ON'; \
    cmake_args="${LLAMA_CMAKE_ARGS:-$default_cmake_args}"; \
    cmake $cmake_args ...
```

If we change this to `-DGGML_VULKAN=OFF`, Docker should rebuild. But if
the **layer is already cached** from a previous build (before the
change), Docker may reuse it!

# ## Solution: Explicit Cache Busting

**Approach 1: Cache-buster ARG** (recommended for Dockerfiles):

``` dockerfile
# Add near top of Dockerfile
ARG CACHE_BUST
ENV CACHE_BUST=${CACHE_BUST}

# Later in llama-build stage:
RUN echo "Cache-bust: ${CACHE_BUST}" && \
    default_cmake_args='-DGGML_VULKAN=OFF -DGGML_OPENCL=OFF'; \
    ...
```

**Usage**:

``` bash
docker buildx build --build-arg CACHE_BUST="$(date +%s)" ...
```

**Approach 2: Git-aware cache invalidation** (recommended for
quickstart.sh):

``` bash
qs_docker_cache_should_invalidate() {
  local phase="$1"
  local -a changed_components

  mapfile -t changed_components < <(qs_git_changed_components)

# Always invalidate Docker cache if Dockerfile or infra changed
  for comp in "${changed_components[@]}"; do
    case "$comp" in
      dockerfile|docker_infra)
        flux_log_info "Docker cache invalidation required: $comp changed"
        return 0
        ;;
    esac
  done

  return 1
}

# In build phase:
if qs_docker_cache_should_invalidate "build"; then
  flux_log_warn "Dockerfile changes detected, forcing --no-cache rebuild"
  docker_build_args+=(--no-cache)
fi
```

**Approach 3: Checksum-based validation** (most robust):

``` bash
qs_dockerfile_checksum() {
  find infra/docker -name "Dockerfile*" -type f -exec sha256sum {} + | sha256sum | cut -d' ' -f1
}

qs_docker_cache_valid() {
  local cache_file=".quickstart_stamp_dockerfile_checksum"
  local current_checksum
  current_checksum="$(qs_dockerfile_checksum)"

  if [[ ! -f "$cache_file" ]]; then
    echo "$current_checksum" > "$cache_file"
    return 1  # First run, cache invalid
  fi

  local cached_checksum
  cached_checksum="$(cat "$cache_file")"

  if [[ "$cached_checksum" != "$current_checksum" ]]; then
    flux_log_warn "Dockerfile checksum changed: $cached_checksum → $current_checksum"
    echo "$current_checksum" > "$cache_file"
    return 1  # Checksum mismatch, cache invalid
  fi

  return 0  # Checksum match, cache valid
}
```

# ## Recommended Implementation

**Hybrid approach**: 1. Use **git-diff detection** for fast component
changes 2. Add **checksum validation** for Dockerfiles (catches manual
edits) 3. Use **--no-cache flag** when either detects changes

``` bash
# Enhanced build phase
if should_run_phase_git "$force_build" "build" "${build_sources[@]}"; then
  docker_build_args=()

# Check if Docker cache should be invalidated
  if qs_docker_cache_should_invalidate || ! qs_docker_cache_valid; then
    flux_log_warn "Docker cache invalidation triggered"
    docker_build_args+=(--no-cache)
  fi

# Build with dynamic cache control
  "$qs_dir/build.sh" "${docker_build_args[@]}" "$@"
fi
```

# # Phase 3: ENV Variable Validation (MEDIUM PRIORITY)

# ## Problem Statement

**Today's Issue**: Docker build failed with empty `TAG` variable,
producing cryptic error:

    ERROR: invalid tag "localhost:5000/fluxibri-worker_micro:": invalid reference format

**Root Cause**: - `.env` not sourced correctly in subshell - Docker
Compose warnings ignored (`TAG variable is not set`) - No explicit
validation that required variables are present

# ## Solution: Strict ENV Validation

**Pre-build validation**:

``` bash
qs_validate_env() {
  local -a required_vars=(
    REGISTRY
    TAG
    FLUXIBRI_BACKEND
    MODEL_CACHE
  )

  local -a missing=()
  local var
  for var in "${required_vars[@]}"; do
    if [[ -z "${!var:-}" ]]; then
      missing+=("$var")
    fi
  done

  if [[ ${#missing[@]} -gt 0 ]]; then
    flux_log_error "Required environment variables not set: ${missing[*]}"
    flux_log_info "Ensure .env and .env.local are properly configured"
    flux_log_info "Run: ./fluxibri install --yes"
    return 1
  fi

# Validate TAG format (git hash or version tag)
  if [[ ! "$TAG" =~ ^[a-f0-9]{7,}(-dirty)?$|^v[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
    flux_log_warn "TAG format unusual: '$TAG' (expected git hash or v1.2.3)"
  fi

  return 0
}

# Call early in quickstart.sh main flow
if ! qs_validate_env; then
  flux_log_error "Environment validation failed"
  exit 1
fi
```

**Atomic ENV loading**:

``` bash
qs_load_env_atomic() {
  local repo_root
  repo_root="$(qs_repo_root)"

# Load .env first (repository defaults)
  if [[ -f "$repo_root/.env" ]]; then
    set -a  # Auto-export all variables
# shellcheck disable=SC1091
    source "$repo_root/.env"
    set +a
  else
    flux_log_error ".env file not found (run ./fluxibri install)"
    return 1
  fi

# Override with .env.local (machine-specific)
  if [[ -f "$repo_root/.env.local" ]]; then
    set -a
# shellcheck disable=SC1091
    source "$repo_root/.env.local"
    set +a
  fi

# Validate after loading
  qs_validate_env
}
```

# # Implementation Roadmap

# ## Sprint 1: Critical Fixes (2-3 days)

**Goals:** - Fix immediate Docker cache invalidation issue - Add
git-based change detection - Validate ENV variables before build

**Tasks:** 1. Add `qs_git_changed_components()` to
`scripts/quickstart/common.sh` 2. Update `should_run_phase()` to try git
detection first 3. Add `qs_dockerfile_checksum()` for cache validation
4. Add `qs_validate_env()` and call it early in quickstart.sh 5. Add
`--no-cache` flag when Dockerfile changes detected 6. Test: Change
Dockerfile, verify `--no-cache` is used 7. Test: Change only docs,
verify Docker build is skipped

# ## Sprint 2: Component-Aware Rebuilds (2-3 days)

**Goals:** - Selective rebuilds based on changed components - Reduce
build time for isolated changes

**Tasks:** 1. Extend component categorization (orchestrator vs retriever
vs worker) 2. Map components to Docker targets 3. Build only affected
targets 4. Test: Change `pkg/orchestrator/`, verify only orchestrator
rebuilt 5. Test: Change `pkg/retriever/`, verify only retriever rebuilt

# ## Sprint 3: Observability & Monitoring (2-3 days)

**Goals:** - JSON structured logging - Build duration tracking - Better
error context

**Tasks:** 1. Add `flux_log_json()` function for structured logs 2.
Track phase durations (prepare/build/test) 3. Export metrics to file
(for CI/CD consumption) 4. Add request IDs for traceability 5. Test:
Parse JSON logs with jq

# ## Sprint 4: Local Cache Optimization (2-3 days) \[OPTIONAL\]

**Goals:** - Local filesystem cache for builds - Team cache sharing via
NFS/SMB - Zero-cost performance optimization

**Tasks:** 1. Implement content-addressed local cache
(`~/.cache/fluxibri/`) 2. Add cache archiving for successful builds 3.
Support shared cache via network mounts (optional) 4. Test: Verify
70-90% speedup on repeat builds

# # Testing Strategy

# ## Unit Tests

**Change Detection Tests**:

``` bash
# Test git-based detection
git checkout -b test-branch
echo "test" >> pkg/orchestrator/server.go
qs_git_changed_components | grep "orchestrator"

# Test component categorization
echo "test" >> docs/README.md
qs_git_changed_components | grep -v "orchestrator"  # Should be empty
```

**ENV Validation Tests**:

``` bash
# Test missing variable
unset TAG
qs_validate_env  # Should fail

# Test valid setup
export TAG="abc1234"
qs_validate_env  # Should pass
```

# ## Integration Tests

**Full Rebuild Test**:

``` bash
# Clean slate
rm -f .quickstart_stamp_*
./scripts/quickstart.sh --build-only

# Change Dockerfile
sed -i 's/VULKAN=OFF/VULKAN=ON/' infra/docker/llama_build/Dockerfile
./scripts/quickstart.sh --build-only  # Should rebuild with --no-cache

# Verify logs
grep "Docker cache invalidation" logs/*.log
```

**Selective Rebuild Test**:

``` bash
# Build baseline
./scripts/quickstart.sh --build-only

# Change only docs
echo "test" >> docs/README.md
time ./scripts/quickstart.sh --build-only  # Should be instant (no rebuild)

# Change orchestrator
echo "test" >> pkg/orchestrator/server.go
time ./scripts/quickstart.sh --build-only  # Should rebuild orchestrator only
```

# # Metrics & Success Criteria

# ## Performance Metrics

-   **Docs-only change rebuild time**: \< 5 seconds (skip Docker builds)
-   **Single-component change rebuild time**: \< 3 minutes (rebuild only
    affected service)
-   **Full rebuild time**: \< 20 minutes (unchanged, baseline)

# ## Reliability Metrics

-   **Cache invalidation false negatives**: 0% (always rebuild when
    needed)
-   **Cache invalidation false positives**: \< 5% (acceptable to rebuild
    unnecessarily)
-   **ENV validation catch rate**: 100% (all missing variables detected)

# ## Developer Experience Metrics

-   **Time to diagnose build failure**: \< 2 minutes (structured logs,
    clear error messages)
-   **Rebuild confidence**: "I trust the build system" (subjective,
    survey)

# # Migration Plan

# ## Phase 0: Preparation (Day 0)

1.  **Backup current quickstart.sh**:
    `cp scripts/bootstrap/quickstart.sh scripts/bootstrap/quickstart.sh.v1.backup`
2.  **Create feature branch**:
    `git checkout -b feature/quickstart-modernization`
3.  **Document current behavior**: Run baseline tests, record timings

# ## Phase 1: Git Detection (Days 1-2)

1.  Add new functions to `scripts/quickstart/common.sh`
2.  Update `should_run_phase()` with fallback logic
3.  Test locally with various change scenarios
4.  Commit with comprehensive tests

# ## Phase 2: Cache Invalidation (Day 3)

1.  Add checksum validation functions
2.  Integrate `--no-cache` flag logic
3.  Test with Dockerfile changes
4.  Commit with validation tests

# ## Phase 3: ENV Validation (Day 4)

1.  Add `qs_validate_env()` function
2.  Call early in main flow
3.  Test with missing/invalid variables
4.  Commit with error handling tests

# ## Phase 4: Integration & Documentation (Day 5)

1.  Run full test suite
2.  Update `docs/technical/guides/Build_System.md`
3.  Create migration guide for CI/CD users
4.  Merge to main branch

# ## Rollback Plan

If modernization introduces regressions:

1.  **Immediate**: Revert to `scripts/bootstrap/quickstart.sh.v1.backup`
2.  **Short-term**: Fix specific issue in feature branch
3.  **Long-term**: Gradual rollout (feature flags for new behavior)

# # Conclusion

The quickstart.sh modernization will significantly improve:

1.  **Reliability**: Git-based change detection prevents stale cache
    issues
2.  **Performance**: Component-aware rebuilds save 10-15 minutes on
    isolated changes
3.  **Developer Experience**: Clear error messages, fast feedback loops

**Recommendation**: Start with Phase 1 (git detection) and Phase 2
(cache invalidation) as they address the most critical issues
encountered today.

**Next Steps**: 1. Review this plan with team 2. Prioritize phases based
on pain points 3. Create feature branch and start implementation 4. Run
comprehensive tests before merging

------------------------------------------------------------------------

**Document Version**: 1.0 **Date**: 2025-10-17 **Author**: AI Assistant
(GitHub Copilot) **Status**: Proposal (pending review)
