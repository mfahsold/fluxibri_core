# # Architecture

The DRY build framework is integrated as a reusable library that both
`build.sh` and `quickstart.sh` depend on:

    scripts/bootstrap/quickstart.sh (entry point)
    ├─ Detects source changes
    ├─ Tracks: build_sources = [build.sh, build_helpers.sh, common.sh, ...]
    ├─ If any source changed: rebuild needed
    └─ Calls: scripts/quickstart/build.sh

    scripts/quickstart/build.sh (build phase)
    ├─ Sources: scripts/lib/build_helpers.sh
    ├─ Uses: build_retry(), check_docker_health(), etc.
    ├─ For stack images: build_retry "docker buildx bake ..." --options
    └─ All retry/recovery/logging via shared framework

    scripts/lib/build_helpers.sh (framework - SINGLE SOURCE OF TRUTH)
    ├─ Logging functions (5)
    ├─ Health check functions (5)
    ├─ Recovery functions (4)
    ├─ Main retry orchestrator (1)
    └─ All exported functions

# # How It's Wired

# ## 1. build.sh Sources the Framework

**File**: `scripts/quickstart/build.sh` (line 11)

``` bash
source "$script_dir/../lib/build_helpers.sh"
```

Uses relative path from `build.sh` (in `scripts/quickstart/`) to reach
`scripts/lib/build_helpers.sh`.

# ## 2. quickstart.sh Tracks build_helpers.sh for Change Detection

**File**: `scripts/bootstrap/quickstart.sh` (line 869)

``` bash
build_sources=(
  "$repo_root/scripts/quickstart/build.sh"
  "$repo_root/scripts/lib/build_helpers.sh"        # <-- Added
  "$repo_root/scripts/quickstart/common.sh"
  "$repo_root/cmd"
  "$repo_root/pkg"
  "$repo_root/go.mod"
  "$repo_root/go.sum"
)
```

When any file in `build_sources` changes: - Quickstart detects it via
timestamp comparison - Rebuild is triggered automatically - No stale
cache when framework is updated

# ## 3. build.sh Uses Framework Functions

**File**: `scripts/quickstart/build.sh` (line \~598)

``` bash
# Before framework: 47 lines of inline retry logic
# After framework: 15 lines, clean and declarative
build_retry "$build_command" \
  --max-attempts 2 \
  --initial-delay 5 \
  --backoff-multiplier 2 \
  --pre-check true \
  --auto-recover true || return 1
```

# # Benefits of This Wiring

# ## ✅ DRY Principle

-   **Single source of truth**: All retry/recovery logic in
    `build_helpers.sh`
-   **No duplication**: Framework used by all build commands
-   **Centralized maintenance**: Update framework in one place, all
    consumers get updates

# ## ✅ Change Detection

-   **Automatic rebuild**: Modifying `build_helpers.sh` triggers build
    phase
-   **No manual invalidation**: Quickstart detects changes automatically
-   **Cache efficiency**: Only rebuild when framework actually changes

# ## ✅ Modularity

-   **Framework is library**: Can be sourced by any script
-   **build.sh is consumer**: Uses framework, focused only on build
    steps
-   **quickstart.sh is orchestrator**: Tracks dependencies, triggers
    builds

# ## ✅ Consistency

-   **All builds use same logic**: No scattered retry implementations
-   **Uniform behavior**: Every build gets same retry/recovery/logging
-   **Easy to extend**: Add new check/recovery once, available
    everywhere

# # Testing the Wiring

# ## Test 1: Framework Loads Correctly

``` bash
source scripts/quickstart/build.sh
declare -F build_log_info  # Should return: build_log_info
```

Result: ✅ Functions are exported and available

# ## Test 2: Change Detection Works

``` bash
# Modify build_helpers.sh
echo "# test comment" >> scripts/lib/build_helpers.sh

# Run quickstart with --check-only
./scripts/bootstrap/quickstart.sh --check-only

# Should detect: build_helpers.sh changed, rebuild needed
```

# ## Test 3: Quickstart Integration

``` bash
./scripts/bootstrap/quickstart.sh --build-only

# Should:
# 1. Detect build.sh and build_helpers.sh
# 2. Call build.sh which sources build_helpers.sh
# 3. Use build_retry() for stack images
# 4. Complete successfully with proper logging
```

# # File Structure

    scripts/
    ├─ bootstrap/
    │  └─ quickstart.sh                    (orchestrator - tracks all sources)
    ├─ quickstart/
    │  ├─ build.sh                          (build phase - uses framework)
    │  ├─ prepare.sh                        (prepare phase)
    │  ├─ common.sh                         (shared utilities)
    │  └─ viper_bridge.sh                   (config utilities)
    └─ lib/
       └─ build_helpers.sh                  (framework - SINGLE SOURCE OF TRUTH)

# # Integration Points

# ## Quickstart → Build.sh

**Location**: `scripts/bootstrap/quickstart.sh` line 1139

``` bash
"$qs_dir/build.sh" "${args[@]}"
```

Calls `build.sh` with arguments (--build-stack, --install-prereqs, etc.)

# ## Build.sh → Build_helpers.sh

**Location**: `scripts/quickstart/build.sh` line 11

``` bash
source "$script_dir/../lib/build_helpers.sh"
```

Imports framework functions for retry/recovery/logging

# ## Quickstart Change Detection

**Location**: `scripts/bootstrap/quickstart.sh` lines 869-876

``` bash
build_sources=(
  "$repo_root/scripts/quickstart/build.sh"
  "$repo_root/scripts/lib/build_helpers.sh"
# ... other files ...
)
```

Tracks framework for automatic rebuild on changes

# # Extending the Framework

To add a new health check or recovery strategy:

# ## 1. Edit `scripts/lib/build_helpers.sh`

``` bash
# Add new check function
check_my_system() {
  build_log_info "Checking my system..."
  if my_test; then
    build_log_success "My system OK"
    return 0
  fi
  return 1
}

# Add to check_docker_health()
checks_total=$((checks_total + 1))
if check_my_system; then
  checks_passed=$((checks_passed + 1))
fi
```

# ## 2. No Other Files Need Changes

-   `build.sh` automatically gets new check via
    `source build_helpers.sh`
-   `quickstart.sh` already tracks `build_helpers.sh` for changes
-   Framework exports all functions automatically

# ## 3. Test New Check

``` bash
source scripts/lib/build_helpers.sh
check_my_system  # Should work immediately
```

# # Maintenance

# ## File Ownership

  -------------------------------------------------------------------------------
  File                                Owner        Responsibility
  ----------------------------------- ------------ ------------------------------
  `scripts/lib/build_helpers.sh`      Build Team   Framework logic, all
                                                   retry/recovery/health logic

  `scripts/quickstart/build.sh`       Build Team   Using framework, build phases,
                                                   CLI/llama/stack

  `scripts/bootstrap/quickstart.sh`   Quickstart   Orchestration, phase
                                      Team         coordination, change detection
  -------------------------------------------------------------------------------

# ## Update Protocol

1.  **Modify framework**: Edit `scripts/lib/build_helpers.sh`
2.  **Framework change is detected**: Quickstart sees it in
    `build_sources`
3.  **Rebuild triggered**: Next quickstart run rebuilds automatically
4.  **No manual steps needed**: All consumers updated automatically

# ## Debugging

If build fails with new framework changes:

``` bash
# Enable debug output
BUILD_DEBUG=1 ./scripts/bootstrap/quickstart.sh --build-only

# Check framework loads
source scripts/lib/build_helpers.sh && check_docker_health

# Verify quickstart detected changes
./scripts/bootstrap/quickstart.sh --check-only
```

# # Summary

The DRY build framework is now properly wired into the quickstart
pipeline:

✅ **build.sh** sources `build_helpers.sh` from `scripts/lib/` ✅
**quickstart.sh** tracks `build_helpers.sh` in change detection ✅
**Framework** is single source of truth for all build operations ✅ **No
duplication** of logic across entry points ✅ **Automatic propagation**
of framework changes ✅ **Fully extensible** - add features in one place

Result: A clean, maintainable, DRY build system where all builds use the
same retry/recovery/logging logic from a central framework.
