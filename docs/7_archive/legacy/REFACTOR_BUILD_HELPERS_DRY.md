------------------------------------------------------------------------

title: "Build System - DRY Refactor (Unified Retry & Health
Checks)"title: "Build System - DRY Refactor (Unified Retry & Health
Checks)"

summary: "Centralized build retry logic, Docker health checks, and
recovery strategies"summary: "Centralized build retry logic, Docker
health checks, and recovery strategies into reusable framework"

updated: 2025-10-20updated: 2025-10-20

------------------------------------------------------------------------

# # Overview## Overview

The build system previously scattered retry logic, health checks, and
recovery code across multiple scripts. This refactor consolidates all
build helpers into a single DRY (Don't Repeat Yourself) framework:
`scripts/lib/build_helpers.sh`.The build system previously had scattered
retry logic, health checks, and recovery code across multiple scripts.
This refactor consolidates all build-related helpers into a single, DRY
(Don't Repeat Yourself) framework: `scripts/lib/build_helpers.sh`.

**Key Principle**: Any build operation that might fail should use the
same retry logic, health checks, and recovery strategies.**Key
Principle**: Any build operation that might fail should use the same
retry logic, health checks, and recovery strategies.

# # What Changed## Framework Components

# ## Before (Scattered)### 1. Logging Functions (Consistent Output)

\`\`\`All logging goes to stderr with colored emoji prefixes:

scripts/quickstart/build.sh (47 lines of inline retry loop)

scripts/mitigate_docker_build.sh (266 lines, separate script)\`\`\`bash

└─ Duplicated logic across filesbuild_log_info "Starting build" \# ℹ️
info message

\`\`\`build_log_success "Build complete" \# ✅ success message

build_log_warn "Cache may be stale" \# ⚠️ warning message

# ## After (Unified)build_log_error "Build failed" \# ❌ error message

build_log_debug "Detailed info" \# 🐛 debug (only if BUILD_DEBUG=1)

\`\`\`\`\`\`

scripts/lib/build_helpers.sh (single framework, all reusable)

├─ Logging functions (4 - consistent formatting)**Why DRY**: Instead of
each script defining its own logging, they reuse common functions.

├─ Health check functions (5 - composable checks)

├─ Recovery functions (3 - automated recovery)### 2. Health Check
Functions (Composable)

├─ Main retry orchestrator (build_retry function)

└─ All exported for useEach check is independent and can be called
individually:

scripts/quickstart/build.sh (15 lines of clean code)\`\`\`bash

└─ Uses build_retry() function callcheck_docker_daemon \# Is Docker
running?

\`\`\`check_buildx_builder \# Is buildx configured?

check_registry_health \# Is registry reachable?

**Benefit**: Single source of truth, easy to maintain,
extensible.check_buildx_cache_health \# Is build cache accessible?

# # Framework Components# Combined check

check_docker_health \# Runs all 4, reports score (e.g., 4/4)

# ## Logging Functions\`\`\`

Consistent colored output with emoji prefixes:**Why DRY**: Tests in
isolation, easy to debug, easy to extend (add new check = 5 lines).

\`\`\`bash### 3. Recovery Functions (Sequential Recovery)

build_log_info "Starting build" \# ℹ️ info

build_log_success "Build complete" \# ✅ successRecovery strategies
applied in order:

build_log_warn "Cache may be stale" \# ⚠️ warning

build_log_error "Build failed" \# ❌ error\`\`\`bash

build_log_debug "Detailed info" \# 🐛 debug (BUILD_DEBUG=1
only)clean_buildx_cache \# Prune all BuildX cache

\`\`\`clean_docker_system \# Prune all unused Docker resources

wait_for_registry_ready \# Poll registry up to 30 attempts

# ## Health Check Functionsprint_recovery_instructions \# Print 6 manual steps if all else fails

    Composable checks that can run individually or together:

    **Why DRY**: Same recovery applied consistently, easy to enhance with new strategies.

    ```bash

    check_docker_daemon        # Is Docker running?### 4. Main Retry Orchestrator

    check_buildx_builder       # Is buildx configured?

    check_registry_health      # Is registry reachable?```bash

    check_buildx_cache_health  # Is build cache accessible?build_retry "docker buildx bake ..." \

    check_docker_health        # Run all 4 checks, report score  --max-attempts 2 \

    ```  --initial-delay 5 \

      --backoff-multiplier 2 \

# ## Recovery Functions  --pre-check true \

      --auto-recover true

    Automatic recovery strategies:```

    ```bash**Features**:

    clean_buildx_cache    # Prune all BuildX cache

    clean_docker_system   # Prune unused Docker resources- Pre-flight health check (optional)

    wait_for_registry_ready   # Poll registry up to 30 attempts- Automatic recovery between retries (optional)

    print_recovery_instructions  # Print manual recovery steps- Exponential backoff: 5s, 10s, 20s, ... (configurable)

    ```- Clear error messages at each step

    - Automatic recovery instructions on final failure

# ## Main Retry Function

    **Why DRY**: Single function handles all retry logic, avoids inline loops.

    ```bash

    build_retry "docker buildx bake ..." \## Usage Examples

      --max-attempts 2 \

      --initial-delay 5 \### Example 1: Stack Image Build (Quickstart)

      --backoff-multiplier 2 \

      --pre-check true \**Before**:

      --auto-recover true

    ``````bash

# 47 lines of inline retry loop in build.sh

    Features:local build_success=false

    - Pre-flight health checklocal attempt=1

    - Automatic recovery between retrieslocal max_attempts=2

    - Exponential backoff (5s → 10s → 20s, ...)

    - Clear error messageswhile (( attempt <= max_attempts )); do

    - Recovery instructions on final failure  flux_log_info "Building stack images (attempt $attempt/$max_attempts)"

      if cli_bin=$(flux_cli_path) && [[ -n "$cli_bin" ]]; then

# # Usage Example    if flux_run_step "Building stack images" "$cli_bin" install stack ...; then

          build_success=true

# ## Before (47 lines of boilerplate)      break

        fi

    ```bash  else

    local build_success=false    if flux_run_step "Building stack images" "$go_bin" run ./cmd/fluxibri install stack ...; then

    local attempt=1      build_success=true

    local max_attempts=2      break

        fi

    while (( attempt <= max_attempts )); do  fi

      flux_log_info "Building stack images (attempt $attempt/$max_attempts)"  local exit_code=$?

# ... 30+ lines of retry logic ...  flux_log_warn "Stack image build failed on attempt $attempt with exit code $exit_code"

    done  if (( attempt < max_attempts )); then

        flux_log_info "Applying Docker build mitigation..."

    if ! $build_success; then    if bash "$script_dir/../mitigate_docker_build.sh"; then

      bash "$script_dir/../mitigate_docker_build.sh" 2>&1 | grep "Recovery Steps"      flux_log_info "Mitigation complete, retrying build..."

      return 1      sleep 5

    fi    else

    ```      flux_log_error "Mitigation failed, aborting build"

          return 1

# ## After (3 lines with build_retry)    fi

      fi

    ```bash  (( attempt++ ))

    build_retry "cli install stack --mode docker --build --push=false --platform $platforms" \done

      --max-attempts 2 \if ! $build_success; then

      --auto-recover true || return 1  flux_log_error "Stack image build failed after $max_attempts attempts"

    ```  bash "$script_dir/../mitigate_docker_build.sh" 2>&1 | grep -A 100 "Recovery Steps" || true

      return 1

# # Configurationfi

# ## Command-line Options to `build_retry`

**After**:

| Option \| Default \| Purpose \|\`\`\`bash

\|--------\|---------\|---------\|# 15 lines of clean, declarative code

| `--max-attempts` \| 2 \| Number of retry attempts \|if
  cli_bin=$(flux_cli_path) && [[ -n "$cli_bin" \]\]; then

| `--initial-delay` \| 5 \| Delay before first retry (seconds) \|
  build_command="\$cli_bin install stack --mode docker --build
  --compose=false --push=false --platform \$platforms -v"

| `--backoff-multiplier` \| 2 \| Backoff multiplier (5s → 10s → 20s)
  \|else

| `--pre-check` \| true \| Run health check before build \|
  build_command="\$go_bin run ./cmd/fluxibri install stack --mode docker
  --build --compose=false --push=false --platform \$platforms -v"

| `--auto-recover` \| true \| Apply recovery between retries \|fi

# ## Environment Variablesbuild_retry "\$build_command"

--max-attempts 2\

| Variable \| Default \| Purpose \| --initial-delay 5 \\

\|----------\|---------\|---------\| --backoff-multiplier 2\

| `REGISTRY_HOST` \| 127.0.0.1 \| Registry hostname \| --pre-check true
  \\

| `REGISTRY_PORT` \| 5000 \| Registry port \| --auto-recover true \|\|
  return 1

| `BUILD_DEBUG` \| 0 \| Set to 1 for debug output \|\`\`\`

# # Extension Guide### Example 2: Adding a New Build Step

# ## Adding a New Health CheckAny new build command can immediately benefit from retry + recovery:

`bash`bash

# 1. Define in build_helpers.sh# New code: CLI rebuild

check_my_system() {cli_rebuild_cmd="go build -v -o ./fluxibri
./cmd/fluxibri"

build_log_info "Checking my system..."

if my_test; thenbuild_retry "\$cli_rebuild_cmd"\

    build_log_success "My system OK"  --max-attempts 3 \

    return 0  --initial-delay 2 \

fi --auto-recover false \|\| return 1 \# No auto-recovery for Go builds

build_log_warn "My system needs attention"\`\`\`

return 1

}**Why DRY**: Same pattern used everywhere, consistent behavior, minimal
boilerplate.

# 2. Add to check_docker_health() function### Example 3: Custom Health Checks

checks_total=\$((checks_total + 1))

if check_my_system; thenAny script needing pre-flight checks:

checks_passed=\$((checks_passed + 1))

fi\`\`\`bash

# In custom build script

# 3. Use anywheresource scripts/lib/build_helpers.sh

source scripts/lib/build_helpers.sh

check_my_system \|\| exit 1echo "Pre-flight check..."

\`\`\`check_docker_health \|\| {

build_log_warn "Health check failed, attempting recovery..."

# ## Adding a New Recovery Strategy clean_buildx_cache

exit 1

\`\`\`bash}

# 1. Define recovery function

recover_my_system() {build_log_success "All systems ready, proceeding
with build"

build_log_info "Recovering..."\`\`\`

my_recovery_step

build_log_success "Recovery complete"\## Configuration

}

All behavior is controlled via command-line options to `build_retry`:

# 2. Add to build_retry() in auto-recover section

if \[\[ "\$auto_recover" == "true" \]\]; then\| Option \| Default \|
Purpose \|

clean_buildx_cache\|--------\|---------\|---------\|

recover_my_system \# Add here\| `--max-attempts` \| 2 \| Number of retry
attempts \|

wait_for_registry_ready 10 1 \|\| true\| `--initial-delay` \| 5 \| Delay
(seconds) before first retry \|

fi\| `--backoff-multiplier` \| 2 \| Exponential backoff multiplier (5s →
10s → 20s) \|

| `--pre-check` \| true \| Run health check before build \|

# 3. All build_retry calls now use it automatically\| `--auto-recover` \| true \| Apply recovery strategies between retries \|

    Environment variables:

# # Testing

    | Variable | Default | Purpose |

# ## Test Health Checks|----------|---------|---------|

    | `REGISTRY_HOST` | 127.0.0.1 | Registry hostname for health checks |

    ```bash| `REGISTRY_PORT` | 5000 | Registry port for health checks |

    source scripts/lib/build_helpers.sh| `BUILD_DEBUG` | 0 | Set to 1 to enable debug logging |

# Individual checks## Extension Guide

    check_registry_health

# ## Adding a New Health Check

# Combined check

    check_docker_health```bash

    echo "Exit code: $?"  # 0 = all pass, 1 = some failed# 1. Define the check function

    ```check_my_thing() {

      build_log_info "Checking my thing..."

# ## Test Retry Logic

      if my_health_test; then

    ```bash    build_log_success "My thing is healthy"

    source scripts/lib/build_helpers.sh    return 0

      fi

# Succeeds immediately

    build_retry "echo 'Success'" --max-attempts 1  build_log_warn "My thing needs attention"

      return 1

# Will try twice}

    build_retry "false" --max-attempts 2  # Both will fail

# 2. Integrate into check_docker_health (edit build_helpers.sh)

# With debuggingcheck_docker_health() {

    BUILD_DEBUG=1 build_retry "docker buildx bake ..."  # ... existing checks ...

checks_total=\$((checks_total + 1))

# # Files if check_my_thing; then

    checks_passed=$((checks_passed + 1))

| File \| Purpose \| fi

\|------\|---------\|

| `scripts/lib/build_helpers.sh` \| Framework implementation (single
  source of truth) \| \# ... rest ...

| `scripts/quickstart/build.sh` \| Quickstart build phase (uses
  build_retry) \|}

| Tests \| Covered by quickstart workflow validation \|

# 3. Use in your script

# # Migrationsource scripts/lib/build_helpers.sh

check_my_thing \|\| exit 1

Old `scripts/mitigate_docker_build.sh` has been removed. Its
functionality is now in `build_helpers.sh`.\`\`\`

Any new build step should use:### Adding a New Recovery Strategy

`bash`bash

source scripts/lib/build_helpers.sh# 1. Define the recovery function

build_retry "your-build-command" --max-attempts 2 --auto-recover
truerecover_my_thing() {

\`\`\` build_log_info "Recovering from my thing..."

# # Maintenance \# Do recovery steps...

my_recovery_command

**To add a feature**:

build_log_success "Recovery complete"

1.  Add function to `scripts/lib/build_helpers.sh`}

2.  Export it: `export -f new_function`

3.  Use from any script:
    `source scripts/lib/build_helpers.sh; new_function`\# 2. Integrate
    into build_retry (edit build_helpers.sh, line \~240)

if \[\[ "\$auto_recover" == "true" \]\]; then

**To debug failures**: build_log_info "Applying automatic recovery..."

clean_buildx_cache

1.  Run with `BUILD_DEBUG=1` for detailed output recover_my_thing \# Add
    your recovery here

2.  Test individual checks: `check_registry_health`, etc.
    wait_for_registry_ready 10 1 \|\| true

3.  Look for emoji markers in output: ℹ️ ✅ ⚠️ ❌ 🐛fi

# # See Also# 3. Now all build_retry calls automatically get your recovery

    - `scripts/lib/build_helpers.sh` - Implementation

    - `scripts/quickstart/build.sh` - Usage example## Testing

    - `.clinerules/go-code-quality-implementation-rules.md` - DRY principle

# ## Test health checks in isolation

    ```bash
    source scripts/lib/build_helpers.sh

# Individual check
    check_registry_health

# Combined check (returns 0 only if all pass)
    check_docker_health
    echo "Health check exit code: $?"

# ## Test build_retry locally

``` bash
source scripts/lib/build_helpers.sh

# Will succeed immediately
build_retry "echo 'Success'" --max-attempts 1

# Will fail once, succeed on retry
build_retry "bash -c 'exit 1'" --max-attempts 2  # Will fail both times

# Will succeed with pre-check
build_retry "echo 'Ready'" --pre-check true
```

# ## Test with debugging

``` bash
BUILD_DEBUG=1 build_retry "docker buildx bake ..."
```

This prints detailed debug output for each attempt.

# # Migration Path

The old `scripts/mitigate_docker_build.sh` has been removed. Its
functionality is now in `build_helpers.sh`:

  ---------------------------------------------------------------------
  Old Code                           New Code
  ---------------------------------- ----------------------------------
  Standalone mitigation script (266  `build_helpers.sh` (single
  lines)                             framework)

  Inline retry in build.sh (47       `build_retry()` function call (1
  lines)                             line)

  Custom logging in mitigation       `build_log_*()` functions

  Custom health checks               `check_*()` functions

  Custom recovery                    `clean_*()` and recovery functions
  ---------------------------------------------------------------------

All existing scripts using `build_retry` automatically get all the new
enhancements.

# # Maintenance

**File Locations**: - Framework: `scripts/lib/build_helpers.sh` (single
source of truth) - Usage: `scripts/quickstart/build.sh` (clean
consumer) - Tests: `tests/build_helpers_test.sh` (dedicated test file)

**Adding a feature**: 1. Add function to `scripts/lib/build_helpers.sh`
2. Export it with `export -f new_function` 3. Use it from any script:
`source scripts/lib/build_helpers.sh; new_function` 4. Add test to
`tests/build_helpers_test.sh`

**Debugging failures**: 1. Run with `BUILD_DEBUG=1` for detailed output
2. Test individual checks: `check_registry_health`,
`check_buildx_builder`, etc. 3. Check build logs: Look for ℹ️ ✅ ⚠️ ❌
emoji markers in output

# # Backward Compatibility

The old inline retry logic is completely replaced. Scripts that
previously imported `mitigate_docker_build.sh` should:

1.  Add `source scripts/lib/build_helpers.sh` to their top-level imports
2.  Replace inline retry loops with `build_retry` function calls
3.  Adjust `--max-attempts`, `--initial-delay`, etc. as needed

Example migration:

``` bash
# OLD (before)
source scripts/mitigate_docker_build.sh
build_with_retry "docker buildx bake ..."

# NEW (after)
source scripts/lib/build_helpers.sh
build_retry "docker buildx bake ..." --max-attempts 2 --auto-recover true
```

# # See Also

-   `scripts/lib/build_helpers.sh` - Framework implementation
-   `scripts/quickstart/build.sh` - Usage example
-   `tests/build_helpers_test.sh` - Unit tests
-   `.clinerules/go-code-quality-implementation-rules.md` - DRY
    principle (Rule DRY-001)
