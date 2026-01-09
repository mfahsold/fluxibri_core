---
title: "Developer Onboarding Findings & Fixes# Developer Onboarding Findings & Fixes"
updated: 2026-01-09
---

------------------------------------------------------------------------

title: "Developer Onboarding Findings & Fixes"title: "Developer
Onboarding Findings & Fixes"

summary: "Documented issues found during quickstart.sh debugging and
their resolutions"summary: "Documented issues found during quickstart.sh
debugging and their resolutions"

updated: 2025-10-18updated: 2025-10-18

------------------------------------------------------------------------

# Developer Onboarding Findings & Fixes# Developer Onboarding Findings & Fixes

This document captures the issues discovered and fixed during the
debugging of `quickstart.sh` to ensure smooth onboarding for new
developers.This document captures the issues discovered and fixed during
the debugging of `quickstart.sh` to ensure smooth onboarding for new
developers.

# # Issues Found & Resolutions## Issues Found & Resolutions

# ## 1. Missing Model Configuration Variables### 1. Missing Model Configuration Variables

**Problem:** `quickstart.sh` failed with "Missing model configuration"
warnings for newly added models.**Problem:** `quickstart.sh` failed with
"Missing model configuration" warnings for newly added models.

**Root Cause:** New model repositories were added to `.env.example` but
corresponding `_PATH` variables were missing.**Root Cause:** New model
repositories were added to `.env.example` but corresponding `_PATH`
variables were missing.

**Files Affected:Files Affected:**

-   `.env.example` - Missing `_PATH` variables

-   `.env` - Missing `_PATH` variables- `.env.example` - Missing `_PATH`
    variables

-   `scripts/quickstart/prepare.sh` - Array bug (`model_pairs` vs
    `pairs`)- `.env` - Missing `_PATH` variables

-   `scripts/quickstart/prepare.sh` - Array bug (`model_pairs` vs
    `pairs`)

**Resolution:**

-   Added all missing `_PATH` variables to both `.env.example` and
    `.env`**Resolution:**

-   Added corresponding path aliases (`*_PATH` variables)

-   Fixed array variable name bug in `prepare.sh`- Added all missing
    `_PATH` variables to both `.env.example` and `.env`

-   Added corresponding path aliases (`*_PATH` variables)

**Impact:** New developers can now run `quickstart.sh` without model
configuration errors.- Fixed array variable name bug in `prepare.sh`

# ## 2. Incorrect Model Repository URLs**Impact:** New developers can now run `quickstart.sh` without model configuration errors.

**Problem:** `CODER_ALT_MODEL_REPO` pointed to non-existent repository
`bartowski/deepseek-coder-6.7b-instruct-GGUF`.### 2. Incorrect Model
Repository URLs

**Root Cause:** Repository name was incorrect - the actual repository is
`bartowski/deepseek-coder-6.7B-kexer-GGUF`.**Problem:**
`CODER_ALT_MODEL_REPO` pointed to non-existent repository
`bartowski/deepseek-coder-6.7b-instruct-GGUF`.

**Files Affected:Root Cause:** Repository name was incorrect - the
actual repository is `bartowski/deepseek-coder-6.7B-kexer-GGUF`.

-   `.env.example`

-   `.env`**Files Affected:**

**Resolution:**- `.env.example`

-   Updated repository URL to correct location- `.env`

-   Updated corresponding model path to match actual filename

**Resolution:**

**Impact:** Model downloads now succeed instead of failing with 404
errors.

-   Updated repository URL to correct location

# ## 3. Missing Debug Logging Function- Updated corresponding model path to match actual filename

**Problem:** `prepare.sh` called undefined function `flux_log_debug`,
causing script failures.**Impact:** Model downloads now succeed instead
of failing with 404 errors.

**Root Cause:** `flux_log_debug` was not defined in the common library
functions.### 3. Missing Debug Logging Function

**Files Affected:Problem:** `prepare.sh` called undefined function
`flux_log_debug`, causing script failures.

-   `scripts/quickstart/prepare.sh`

**Root Cause:** `flux_log_debug` was not defined in the common library
functions.

**Resolution:**

-   Added fallback definition for `flux_log_debug` (similar to
    `deploy.sh`)**Files Affected:**

-   Function silently returns when debug logging is not available

-   `scripts/quickstart/prepare.sh`

**Impact:** Scripts no longer fail with "command not found" errors.

**Resolution:**

# ## 4. ONNX Runtime Installation Issues

-   Added fallback definition for `flux_log_debug` (similar to
    `deploy.sh`)

**Problem:** ONNX installation failed with "cannot overwrite directory"
errors.- Function silently returns when debug logging is not available

**Root Cause:** Script attempted to copy headers into existing
directories without cleanup.**Impact:** Scripts no longer fail with
"command not found" errors.

**Files Affected:**\### 4. ONNX Runtime Installation Issues

-   `scripts/install_onnxruntime.sh`

**Problem:** ONNX installation failed with "cannot overwrite directory"
errors.

**Resolution:**

-   Added proper directory cleanup before installation**Root Cause:**
    Script attempted to copy headers into existing directories without
    cleanup.

-   Ensured headers are installed in correct `onnxruntime/` subdirectory

-   Fixed gcc include path to match installation location**Files
    Affected:**

**Impact:** ONNX Runtime installs successfully on both ARM and AMD
systems.- `scripts/install_onnxruntime.sh`

# ## 5. Slow Go Build Performance**Resolution:**

**Problem:** CGO builds took 50+ seconds, causing timeouts and
interruptions.- Added proper directory cleanup before installation

-   Ensured headers are installed in correct `onnxruntime/` subdirectory

**Root Cause:** Parallel compilation was set too high for CGO-intensive
builds.- Fixed gcc include path to match installation location

**Files Affected:Impact:** ONNX Runtime installs successfully on both
ARM and AMD systems.

-   `scripts/quickstart/build.sh`

# ## 5. Slow Go Build Performance

**Resolution:**

-   Reduced parallelism from 4 to 2 workers for llama.cpp
    builds**Problem:** CGO builds took 50+ seconds, causing timeouts and
    interruptions.

-   Maintained higher parallelism for non-CGO builds

**Root Cause:** Parallel compilation was set too high for CGO-intensive
builds.

**Impact:** Builds complete faster and more reliably.

**Files Affected:**

# # Key Insights for New Developers

-   `scripts/quickstart/build.sh`

# ## 1. Environment Configuration Hierarchy

**Resolution:**


    .env.example (template) ← .env (committed defaults) ← .env.local (developer overrides)- Reduced parallelism from 4 to 2 workers for llama.cpp builds

    ```- Maintained higher parallelism for non-CGO builds

    - Always check all three files when debugging configuration issues**Impact:** Builds complete faster and more reliably.

    - `.env.local` overrides everything and is gitignored

# # Key Insights for New Developers

# ## 2. Model Configuration Pattern

# ## 1. Environment Configuration Hierarchy

    ```bash

# Repository definition```

    MODEL_NAME_REPO=owner/repo-name.env.example (template) ← .env (committed defaults) ← .env.local (developer overrides)

# Path alias

MODEL_NAME_PATH=\${MODEL_CACHE}/local-directory- Always check all three
files when debugging configuration issues

-   `.env.local` overrides everything and is gitignored

# Full path

MODEL_NAME_PATH=\${MODEL_NAME_PATH}/filename.gguf### 2. Model
Configuration Pattern


    ```bash

# ## 3. Quickstart.sh Phases# Repository definition

    MODEL_NAME_REPO=owner/repo-name

    - **Prepare**: Environment setup, model validation

    - **Build**: Compile Go code, build llama.cpp, install dependencies# Path alias

    - **Preflight**: Final validation before useMODEL_NAME_PATH=${MODEL_CACHE}/local-directory

# ## 4. Common Failure Points# Full path

    MODEL_NAME_PATH=${MODEL_NAME_PATH}/filename.gguf

    - Missing `HF_TOKEN` in `.env.local````

    - Incorrect model repository URLs

    - Build stamp caching (use `--force-build` to bypass)### 3. Quickstart.sh Phases

    - Docker registry connectivity issues

    - **Prepare**: Environment setup, model validation

# ## 5. Debugging Commands- **Build**: Compile Go code, build llama.cpp, install dependencies

    - **Preflight**: Final validation before use

    ```bash

# Check environment### 4. Common Failure Points

    ./fluxibri env

    - Missing `HF_TOKEN` in `.env.local`

# Validate models- Incorrect model repository URLs

    ./fluxibri model ensure- Build stamp caching (use `--force-build` to bypass)

    - Docker registry connectivity issues

# Check build status

    make llama### 5. Debugging Commands

    go build ./cmd/fluxibri

    ```bash

# View logs# Check environment

    tail -f logs/quickstart_*.log./fluxibri env

# Validate models

# # Testing Results./fluxibri model ensure

After fixes, `quickstart.sh` now:# Check build status

make llama

-   ✅ Completes without "Missing model configuration" errorsgo build
    ./cmd/fluxibri

-   ✅ Downloads models successfully (when HF_TOKEN is configured)

-   ✅ Builds Go binaries within reasonable time# View logs

-   ✅ Installs ONNX Runtime correctlytail -f logs/quickstart\_\*.log

-   ✅ Provides clear error messages for remaining issues\`\`\`

# # Recommendations for Future Development## Testing Results

1.  **Add Model Validation**: Implement automatic validation of
    repository URLs during setupAfter fixes, `quickstart.sh` now:

2.  **Improve Error Messages**: Make error messages more actionable for
    new developers

3.  **Add Health Checks**: Include basic functionality tests in
    quickstart- ✅ Completes without "Missing model configuration"
    errors

4.  **Document Dependencies**: Clearly list all required external
    dependencies- ✅ Downloads models successfully (when HF_TOKEN is
    configured)

5.  **Automate Token Setup**: Guide users through HF_TOKEN setup if
    missing- ✅ Builds Go binaries within reasonable time

-   ✅ Installs ONNX Runtime correctly

# # Files Modified- ✅ Provides clear error messages for remaining issues

-   `.env.example` - Added missing model configurations##
    Recommendations for Future Development

-   `.env` - Added missing model configurations

-   `scripts/quickstart/prepare.sh` - Fixed array bug, added debug
    function1. **Add Model Validation**: Implement automatic validation
    of repository URLs during setup

-   `scripts/install_onnxruntime.sh` - Fixed installation issues2.
    **Improve Error Messages**: Make error messages more actionable for
    new developers

-   `scripts/quickstart/build.sh` - Optimized build parallelism3. **Add
    Health Checks**: Include basic functionality tests in quickstart

-   `README.md` - Added comprehensive developer onboarding section4.
    **Document Dependencies**: Clearly list all required external
    dependencies

5.  **Automate Token Setup**: Guide users through HF_TOKEN setup if
    missing

# # Files Modified

-   `.env.example` - Added missing model configurations
-   `.env` - Added missing model configurations
-   `scripts/quickstart/prepare.sh` - Fixed array bug, added debug
    function
-   `scripts/install_onnxruntime.sh` - Fixed installation issues
-   `scripts/quickstart/build.sh` - Optimized build parallelism
-   `README.md` - Added comprehensive developer onboarding section

# Developer Onboarding Findings & Fixes

This document captures the issues discovered and fixed during the
debugging of `quickstart.sh` to ensure smooth onboarding for new
developers.

# # Issues Found & Resolutions

# ## 1. Missing Model Configuration Variables

**Problem:** `quickstart.sh` failed with "Missing model configuration"
warnings for newly added models.

**Root Cause:** New model repositories were added to `.env.example` but
corresponding `_PATH` variables were missing.

**Files Affected:** - `.env.example` - Missing `_PATH` variables -
`.env` - Missing `_PATH` variables - `scripts/quickstart/prepare.sh` -
Array bug (`model_pairs` vs `pairs`)

**Resolution:** - Added all missing `_PATH` variables to both
`.env.example` and `.env` - Added corresponding path aliases (`*_PATH`
variables) - Fixed array variable name bug in `prepare.sh`

**Impact:** New developers can now run `quickstart.sh` without model
configuration errors.

# ## 2. Incorrect Model Repository URLs

**Problem:** `CODER_ALT_MODEL_REPO` pointed to non-existent repository
`bartowski/deepseek-coder-6.7b-instruct-GGUF`.

**Root Cause:** Repository name was incorrect - the actual repository is
`bartowski/deepseek-coder-6.7B-kexer-GGUF`.

**Files Affected:** - `.env.example` - `.env`

**Resolution:** - Updated repository URL to correct location - Updated
corresponding model path to match actual filename

**Impact:** Model downloads now succeed instead of failing with 404
errors.

# ## 3. Missing Debug Logging Function

**Problem:** `prepare.sh` called undefined function `flux_log_debug`,
causing script failures.

**Root Cause:** `flux_log_debug` was not defined in the common library
functions.

**Files Affected:** - `scripts/quickstart/prepare.sh`

**Resolution:** - Added fallback definition for `flux_log_debug`
(similar to `deploy.sh`) - Function silently returns when debug logging
is not available

**Impact:** Scripts no longer fail with "command not found" errors.

# ## 4. ONNX Runtime Installation Issues

**Problem:** ONNX installation failed with "cannot overwrite directory"
errors.

**Root Cause:** Script attempted to copy headers into existing
directories without cleanup.

**Files Affected:** - `scripts/install_onnxruntime.sh`

**Resolution:** - Added proper directory cleanup before installation -
Ensured headers are installed in correct `onnxruntime/` subdirectory -
Fixed gcc include path to match installation location

**Impact:** ONNX Runtime installs successfully on both ARM and AMD
systems.

# ## 5. Slow Go Build Performance

**Problem:** CGO builds took 50+ seconds, causing timeouts and
interruptions.

**Root Cause:** Parallel compilation was set too high for CGO-intensive
builds.

**Files Affected:** - `scripts/quickstart/build.sh`

**Resolution:** - Reduced parallelism from 4 to 2 workers for llama.cpp
builds - Maintained higher parallelism for non-CGO builds

**Impact:** Builds complete faster and more reliably.

# # Key Insights for New Developers

# ## 1. Environment Configuration Hierarchy

    .env.example (template) ← .env (committed defaults) ← .env.local (developer overrides)

-   Always check all three files when debugging configuration issues
-   `.env.local` overrides everything and is gitignored

# ## 2. Model Configuration Pattern

``` bash
# Repository definition
MODEL_NAME_REPO=owner/repo-name

# Path alias
MODEL_NAME_PATH=${MODEL_CACHE}/local-directory

# Full path
MODEL_NAME_PATH=${MODEL_NAME_PATH}/filename.gguf
```

# ## 3. Quickstart.sh Phases

-   **Prepare**: Environment setup, model validation
-   **Build**: Compile Go code, build llama.cpp, install dependencies
-   **Preflight**: Final validation before use

# ## 4. Common Failure Points

-   Missing `HF_TOKEN` in `.env.local`
-   Incorrect model repository URLs
-   Build stamp caching (use `--force-build` to bypass)
-   Docker registry connectivity issues

# ## 5. Debugging Commands

``` bash
# Check environment
./fluxibri env

# Validate models
./fluxibri model ensure

# Check build status
make llama
go build ./cmd/fluxibri

# View logs
tail -f logs/quickstart_*.log
```

# # Testing Results

After fixes, `quickstart.sh` now: - ✅ Completes without "Missing model
configuration" errors - ✅ Downloads models successfully (when HF_TOKEN
is configured) - ✅ Builds Go binaries within reasonable time - ✅
Installs ONNX Runtime correctly - ✅ Provides clear error messages for
remaining issues

# # Recommendations for Future Development

1.  **Add Model Validation**: Implement automatic validation of
    repository URLs during setup
2.  **Improve Error Messages**: Make error messages more actionable for
    new developers
3.  **Add Health Checks**: Include basic functionality tests in
    quickstart
4.  **Document Dependencies**: Clearly list all required external
    dependencies
5.  **Automate Token Setup**: Guide users through HF_TOKEN setup if
    missing

# # Files Modified

-   `.env.example` - Added missing model configurations
-   `.env` - Added missing model configurations
-   `scripts/quickstart/prepare.sh` - Fixed array bug, added debug
    function
-   `scripts/install_onnxruntime.sh` - Fixed installation issues
-   `scripts/quickstart/build.sh` - Optimized build parallelism
-   `README.md` - Added comprehensive developer onboarding section
