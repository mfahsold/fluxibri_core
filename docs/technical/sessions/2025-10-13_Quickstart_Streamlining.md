---
title: "Quickstart Streamlining - Best Practices & Low-Hanging Fruits"
summary: Analysis and recommendations for improving quickstart.sh based on shell scripting best practices
updated: 2025-10-13
---

## Current Issue

**User Feedback**: Confusing messages at end of quickstart:
```
ℹ️  Stack resilience plan documented in docs/technical/guides/Stack_Resilience_Plan.md.
ℹ️  Pending changelog entry recorded in CHANGELOG_stack_resilience.md.
```

**Problem**: These files don't exist (or are outdated), messages are hardcoded leftovers.

**Location**: `scripts/bootstrap/quickstart.sh:1036-1037`

## Shell Script Best Practices (Research)

### 1. Google Shell Style Guide

**Key Points**:
- ✅ Use `set -euo pipefail` (we do this)
- ✅ Quote all variables (mostly done)
- ⚠️ Avoid unnecessary subshells (opportunity)
- ⚠️ Use functions for repeated code (opportunity)
- ✅ Use shellcheck (we do this)

**Source**: https://google.github.io/styleguide/shellguide.html

### 2. Bash Pitfalls (Greg's Wiki)

**Common Issues**:
- ⚠️ Parsing ls output (we use `find` correctly)
- ✅ Proper error handling with trap (we do this)
- ⚠️ Unnecessary use of cat (opportunity)
- ⚠️ Useless use of grep | awk (opportunity)

**Source**: https://mywiki.wooledge.org/BashPitfalls

### 3. ShellCheck Best Practices

**Patterns to Avoid**:
- SC2086: Quote variables to prevent splitting
- SC2046: Quote command substitution
- SC2006: Use $() instead of backticks
- SC2155: Separate variable assignment from declaration

**Source**: https://github.com/koalaman/shellcheck/wiki

## Low-Hanging Fruits (Prioritized)

### 🍎 Fruit #1: Remove Obsolete Messages (CRITICAL)

**Impact**: High (user confusion)  
**Effort**: 5 minutes  
**Risk**: None

**Problem**:
```bash
# scripts/bootstrap/quickstart.sh:1036-1037
flux_log_info "Stack resilience plan documented in docs/technical/guides/Stack_Resilience_Plan.md."
flux_log_info "Pending changelog entry recorded in CHANGELOG_stack_resilience.md."
```

**Solution**:
```bash
# Option A: Remove completely (if files don't exist)
# Option B: Conditional check (if they might exist)
if [[ -f "docs/technical/guides/Stack_Resilience_Plan.md" ]]; then
  flux_log_info "📖 Stack resilience plan: docs/technical/guides/Stack_Resilience_Plan.md"
fi
```

**Recommendation**: Remove completely (these are old/unused)

---

### 🍎 Fruit #2: Consolidate Repeated Log Patterns (MEDIUM)

**Impact**: Medium (code clarity)  
**Effort**: 20 minutes  
**Risk**: Low

**Problem**: Repeated patterns like:
```bash
flux_log_info "Starting X..."
some_command
flux_log_success "✅ X complete"
```

**Solution**: Helper function in `common.sh`:
```bash
# Add to scripts/quickstart/common.sh
flux_run_phase() {
  local phase_name="$1"; shift
  local phase_cmd="$@"
  
  flux_log_info "▶ ${phase_name}"
  if eval "$phase_cmd"; then
    flux_log_success "✅ ${phase_name}"
    return 0
  else
    flux_log_error "❌ ${phase_name} failed"
    return 1
  fi
}
```

**Usage**:
```bash
# Before
flux_log_info "▶ Building artefacts"
"$qs_dir/build.sh" "${args[@]}"
flux_log_success "✅ Build artefacts"

# After
flux_run_phase "Build artefacts" "$qs_dir/build.sh ${args[*]}"
```

**Note**: We already have `flux_run_step`, so this might be redundant. Check usage.

---

### 🍎 Fruit #3: Simplify TAG Tagging/Pushing Loop (MEDIUM)

**Impact**: Medium (code clarity, performance)  
**Effort**: 15 minutes  
**Risk**: Low

**Problem**: The TUI output shows repetitive pull/tag/push for each service:
```
[up] Pulling fluxibri-retriever:243d1055 from registry
[up] Tagging fluxibri-retriever as :latest
[up] Pushing fluxibri-retriever:latest to registry
[up] Pulling fluxibri-worker_small:243d1055 from registry
...
```

**Analysis**: This is coming from `./fluxibri up` (TUI), not quickstart.sh directly.

**Location**: Likely in `cmd/fluxibri/tui/` or Docker Compose logic

**Solution Options**:

A. **Parallel tagging** (if not already):
```bash
for service in "${services[@]}"; do
  docker tag "$service:$TAG" "$service:latest" &
done
wait
```

B. **Batch push** (Docker buildx):
```bash
# Use buildx for multi-service push
docker buildx bake --push
```

C. **Skip redundant pulls**:
```bash
# If image exists locally, skip pull
if ! docker image inspect "$service:$TAG" >/dev/null 2>&1; then
  docker pull "$service:$TAG"
fi
```

**Recommendation**: Check if parallelization already exists, add if not.

---

### 🍎 Fruit #4: Cache Viper Queries More Aggressively (LOW)

**Impact**: Low (performance)  
**Effort**: 10 minutes  
**Risk**: Very Low

**Problem**: Viper bridge caches for 60s, but quickstart runs <<60s usually.

**Current**:
```bash
# viper_bridge.sh
QS_VIPER_CACHE_TTL="${QS_VIPER_CACHE_TTL:-60}"
```

**Opportunity**:
- During quickstart, config doesn't change
- Can cache for entire session
- Or pre-fetch all values once

**Solution**:
```bash
# Add to viper_bridge.sh
qs_viper_prefetch() {
  # Pre-fetch common values at start
  qs_viper_get "REGISTRY" >/dev/null
  qs_viper_get "REDIS_HOST" >/dev/null
  qs_viper_get "REDIS_PORT" >/dev/null
  # Cache now warm for rest of run
}

# Call in bootstrap/quickstart.sh early
qs_viper_prefetch
```

**Benefit**: Eliminates 2-3 `go run` calls (saves ~1-2 seconds total)

---

### 🍎 Fruit #5: Add Progress Indicators for Long Operations (LOW)

**Impact**: Low (UX)  
**Effort**: 30 minutes  
**Risk**: Low

**Problem**: Some operations are silent for 10+ seconds:
- Docker image pulls
- Stack image builds
- Go compilation

**Solution**: Use spinners or progress dots:
```bash
# Add to common.sh
flux_spinner() {
  local pid=$1
  local message="$2"
  local spin='⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏'
  local i=0
  
  while kill -0 $pid 2>/dev/null; do
    i=$(( (i+1) %10 ))
    printf '\r%s %s' "${message}" "${spin:$i:1}"
    sleep 0.1
  done
  printf '\r%s ✅\n' "${message}"
}

# Usage
long_running_command &
flux_spinner $! "Building images"
wait
```

**Benefit**: Better perceived performance, less "is it frozen?" confusion

---

### 🍎 Fruit #6: Validate Prerequisites Early (LOW)

**Impact**: Low (fail-fast)  
**Effort**: 15 minutes  
**Risk**: Very Low

**Problem**: Some failures happen late in the process

**Solution**: Add comprehensive pre-flight check:
```bash
quickstart_preflight() {
  local missing=()
  
  # Required commands
  for cmd in go docker docker-compose git curl jq; do
    if ! command -v "$cmd" >/dev/null 2>&1; then
      missing+=("$cmd")
    fi
  done
  
  # Docker daemon
  if ! docker info >/dev/null 2>&1; then
    flux_log_error "Docker daemon not running"
    return 1
  fi
  
  # Registry reachable
  local registry
  registry=$(qs_viper_registry)
  if ! curl -sf "http://${registry}/v2/_catalog" >/dev/null; then
    flux_log_warn "Registry ${registry} not reachable (will try to start)"
  fi
  
  if (( ${#missing[@]} > 0 )); then
    flux_log_error "Missing required commands: ${missing[*]}"
    flux_log_info "Run: make check-prereqs"
    return 1
  fi
}
```

**Benefit**: Fail fast with clear error messages

---

### 🍎 Fruit #7: Optimize Duplicate File Reads (VERY LOW)

**Impact**: Very Low (negligible performance)  
**Effort**: 30 minutes  
**Risk**: Low

**Problem**: Some files read multiple times in loop

**Example Pattern** (hypothetical):
```bash
# Bad
for service in "${services[@]}"; do
  version=$(grep VERSION config.toml)  # Re-reads file each iteration
done

# Good
version=$(grep VERSION config.toml)  # Read once
for service in "${services[@]}"; do
  # Use $version
done
```

**Analysis Needed**: Profile to find actual occurrences

**Tool**: Use `strace` to find repeated file opens:
```bash
strace -e open,openat ./scripts/quickstart.sh 2>&1 | grep -c "config.toml"
```

---

### 🍎 Fruit #8: Add Timing Breakdown (LOW)

**Impact**: Low (observability)  
**Effort**: 20 minutes  
**Risk**: Very Low

**Problem**: Don't know where time is spent

**Solution**: Add phase timing:
```bash
# Add to bootstrap/quickstart.sh
phase_times=()

qs_phase_timed() {
  local phase_name="$1"; shift
  local start_time
  start_time=$(date +%s)
  
  "$@"
  
  local end_time duration
  end_time=$(date +%s)
  duration=$((end_time - start_time))
  phase_times+=("${phase_name}:${duration}s")
}

# At end
flux_log_info "Phase timings:"
for timing in "${phase_times[@]}"; do
  flux_log_info "  ${timing}"
done
```

**Benefit**: Identify optimization opportunities

---

## Implementation Priority

### Phase 1: Immediate (This Session) 🔥

1. **Remove obsolete messages** (Fruit #1)
   - Impact: High
   - Effort: 5 min
   - Fix user confusion

### Phase 2: Short-term (Next 1-2 Days) 📅

2. **Check TUI tagging parallelization** (Fruit #3)
   - Impact: Medium
   - Effort: 15 min
   - Visible performance improvement

3. **Validate prerequisites early** (Fruit #6)
   - Impact: Low-Medium
   - Effort: 15 min
   - Better error messages

### Phase 3: Medium-term (Next Week) 🎯

4. **Viper prefetch** (Fruit #4)
   - Impact: Low
   - Effort: 10 min
   - Minor performance gain

5. **Add timing breakdown** (Fruit #8)
   - Impact: Low
   - Effort: 20 min
   - Useful for future optimization

### Phase 4: Long-term (When Needed) 🔮

6. **Progress indicators** (Fruit #5)
   - Impact: Low (UX)
   - Effort: 30 min
   - Polish feature

7. **Consolidate log patterns** (Fruit #2)
   - Impact: Medium (code clarity)
   - Effort: 20 min
   - Refactoring task

8. **Optimize file reads** (Fruit #7)
   - Impact: Very Low
   - Effort: 30 min
   - Only if profiling shows issue

---

## Recommended Immediate Changes

### Change 1: Remove Obsolete Messages ✂️

**File**: `scripts/bootstrap/quickstart.sh:1036-1037`

**Before**:
```bash
flux_log_info "Quickstart finished provisioning. Run './fluxibri up' when you're ready to launch the TUI or re-run with --launch."
flux_log_info "Stack resilience plan documented in docs/technical/guides/Stack_Resilience_Plan.md."
flux_log_info "Pending changelog entry recorded in CHANGELOG_stack_resilience.md."
```

**After**:
```bash
flux_log_info "Quickstart finished provisioning. Run './fluxibri up' to launch the TUI."
# Removed obsolete file references
```

**Rationale**: Files don't exist, messages cause confusion.

---

### Change 2: Check Existing Parallelization 🔍

**Files to check**:
- `cmd/fluxibri/tui/up.go` - TUI up command
- `cmd/fluxibri/tui/builder.go` - Image operations
- `pkg/builder/build.go` - Build logic

**Questions**:
1. Are Docker operations already parallel?
2. Is there a sequential bottleneck?
3. Can we batch tag/push operations?

**Investigation needed before implementing.**

---

### Change 3: Add Quickstart Timing (Optional) 📊

**Value**: Know where time is spent

**Example output**:
```
✅ Quickstart pipeline complete (total: 47s)
   Phase timings:
   - Prepare environment: 3s
   - Build artefacts: 12s
   - Build stack images: 21s
   - Preflight checks: 2s
   - CLI rebuild: 9s
```

**Implementation**: Simple, low-risk enhancement.

---

## Additional Research Notes

### Shell Performance Best Practices

**Fast patterns**:
- ✅ Use bash built-ins over external commands
- ✅ Avoid pipes when possible (use process substitution)
- ✅ Cache expensive operations
- ✅ Parallelize independent tasks

**Examples**:
```bash
# Slow
cat file.txt | grep pattern | wc -l

# Fast
grep -c pattern file.txt

# Slow
for file in $(ls); do ...

# Fast
for file in *; do ...
```

### Error Handling Patterns

**Robust trap handling** (we already do this):
```bash
cleanup() {
  # Cleanup resources
}
trap cleanup EXIT ERR INT TERM
```

**Early validation** (opportunity):
```bash
[[ $# -eq 0 ]] && { usage; exit 1; }
```

### Logging Best Practices

**Structured logs** (already done):
- ✅ Consistent prefixes (ℹ️, ✅, ❌, ⚠️)
- ✅ Log levels (info, warn, error, success)
- ✅ Timestamped log files

**Color coding** (check if needed):
- Use `tput` for portable colors
- Only in interactive mode

---

## Summary of Recommendations

### Implement Now (5 minutes):
1. ✅ Remove obsolete "Stack resilience" messages

### Investigate (15 minutes):
2. 🔍 Check TUI Docker operations for parallelization opportunities

### Consider (30 minutes total):
3. 📊 Add phase timing breakdown
4. ⚡ Viper prefetch optimization
5. 🚦 Enhanced prerequisite validation

### Future:
6. 🎨 Progress indicators for long operations
7. 🔧 Consolidate repeated patterns
8. 📈 Profile and optimize file I/O

---

**Total Time Investment**:
- Immediate: 5 min
- Short-term: 40 min
- Medium-term: 60 min
- **ROI**: High (clarity) + Medium (performance)

**Expected Impact**:
- 🎯 Eliminate user confusion (immediate)
- ⚡ 10-20% performance improvement (potential)
- 📚 Better maintainability (long-term)

---

**Status**: Analysis complete, ready for implementation
**Next**: Apply Change 1 (remove obsolete messages)
