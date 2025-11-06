# # Problem Summary

The `quickstart.sh` script fails during the build phase with the
following error:

    ❌ Command failed. Tailing last 20 lines of output:
    Usage:
      fluxibri install stack [flags]
    ...
    ❌ ./scripts/bootstrap/quickstart.sh:1139: "$qs_dir/build.sh" "${args[@]}"
    ❌ Quickstart failed in build phase

The root cause: The `fluxibri install stack` command (called from
`scripts/quickstart/build.sh:586-595`) is validating required
configuration variables in `.env` and **13 CRITICAL variables are
missing**.

------------------------------------------------------------------------

# # Root Cause Analysis

# ## The Failing Command Chain

1.  **User runs**: `./scripts/bootstrap/quickstart.sh`
2.  **Quickstart executes**: `scripts/quickstart/build.sh`
3.  **Build script runs**:
    `./fluxibri install stack --mode docker --build --compose=false --push=false --platform "$platforms" -v`
4.  **Install stack command fails**: Validation in
    `cmd/fluxibri/install_stack.go:360-375` detects missing required
    variables

# ## Required Variables (from `install_stack.go:354-363`)

The `install stack` command requires these 13 variables to be present in
`.env`:

    - MODEL_CACHE                    ✅ PRESENT
    - SMALL_MODEL_PATH               ✅ PRESENT (in .env.local)
    - MICRO_MODEL_PATH               ✅ PRESENT (in .env.local)
    - BIG_MODEL_PATH                 ✅ PRESENT (in .env.local)
    - FLUXIBRI_BACKEND               ✅ PRESENT (in .env.local)
    - REDIS_URL                      ❌ MISSING
    - REDIS_HOST                     ❌ MISSING
    - ORCHESTRATOR_HOST              ❌ MISSING
    - ORCHESTRATOR_GRPC_PORT         ❌ MISSING
    - ORCHESTRATOR_ADDR              ❌ MISSING
    - STREAM_STOP_SEQUENCES          ❌ MISSING
    - NODE_REGISTRY_BACKEND          ❌ MISSING
    - PHI3_PATH                      ✅ PRESENT (in .env.local)

**Total Missing: 6 critical variables**

------------------------------------------------------------------------

# # Configuration Hierarchy Issue

The problem is in the **Viper configuration precedence chain**. When
`install stack` runs, it looks for variables in this order:

1.  ✅ Process environment variables (runtime, CI/CD) - **NOT SET**
2.  ✅ `.env.local` (machine-specific overrides) - **PARTIAL DATA**
    (models only)
3.  ❌ `.env` (repository defaults) - **INCOMPLETE** (missing 6
    variables)
4.  ❌ Built-in defaults (viper.SetDefault() in pkg/config/config.go) -
    **LIKELY INCOMPLETE**

# ## Current State

**`.env` file contains**: - Registry config ✅ - Model paths
(SMALL_MODEL_REPO, MICRO_MODEL_REPO, etc.) ✅ - Hugging Face config ✅ -
Model cache path ✅ - **But MISSING**: Redis, Orchestrator, Stream,
Registry variables

**`.env.local` contains**: - Actual model file paths (e.g.,
`MICRO_MODEL_PATH=/home/codeai/...`) - TLS certificates - Backend
config - **But does NOT contain**: Redis, Orchestrator config (never
committed there)

# ## The Core Issue

The `.env` file appears to be copied from `.env.example`, which has: 1.
⚠️ **Placeholder values** for HF_TOKEN: `HF_TOKEN=hf_your_token_here` 2.
✅ Model repository configs 3. ✅ Model path configs 4. ❌ **MISSING
ENTIRELY**: Redis, Orchestrator, and Stream configuration sections

The `.env.local` file has been customized with actual model paths, but
it **does NOT include the missing Redis/Orchestrator vars** because
developers typically only override values that differ from `.env`.

------------------------------------------------------------------------

# # What's Missing from `.env`

# ## 1. Redis Configuration (3 variables)

These should be added to `.env` after the "Redis Configuration" section
header (currently at line 103):

``` bash
# REDIS_URL is constructed as: redis://[:password@]host:port/db
# For development: localhost:6379 (host connects to Docker port mapping)
# For containers: redis://redis:6379/0 (service name resolution in compose network)
REDIS_URL=redis://localhost:6379/0
REDIS_HOST=localhost
REDIS_PORT=6379

# REDIS_PASSWORD for authentication (optional, empty string for dev)
# Production setups MUST set a strong password
REDIS_PASSWORD=

# Set to 0 to use Redis protocol directly, 1 for other backends (reserved for future)
REDIS_DB=0
```

# ## 2. Orchestrator Configuration (3 variables)

These should be added to a new section: "Orchestrator Configuration":

``` bash
# Orchestrator (gRPC job router) listening address
# Development: localhost:9000 (host CLI connects to Docker port mapping)
# Production: Use service name or hostname
ORCHESTRATOR_HOST=localhost
ORCHESTRATOR_GRPC_PORT=9000
ORCHESTRATOR_ADDR=localhost:9000

# Orchestrator HTTP API port (for health checks, metrics)
ORCHESTRATOR_HTTP_PORT=8100
```

# ## 3. Streaming Configuration (1 variable)

This should be added to a new section: "Streaming & Output
Configuration":

``` bash
# Stop sequences for streaming responses (model-specific)
# Common examples:
# - Llama/Mistral: "<|end_of_turn|>" or "</s>"
# - Phi: "<|end|>"
# - Qwen: "<|im_end|>"
# Multiple sequences can be separated by newline: "<seq1>\n<seq2>"
STREAM_STOP_SEQUENCES="<end_of_turn>"
```

# ## 4. Registry Backend Configuration (1 variable)

This should be added to a new section: "Node Management":

``` bash
# Node registry backend for distributed deployments
# Options: "file" (single-host, default), "redis" (multi-node, distributed)
# Set to "redis" when deploying multi-worker setups with orchestrator controller
NODE_REGISTRY_BACKEND=file
```

------------------------------------------------------------------------

# # Configuration Flow During Quickstart

# ## Current Broken Flow

    User runs: ./scripts/bootstrap/quickstart.sh
        ↓
    scripts/quickstart/prepare.sh
        ✅ Checks model configuration (ONNX_MODEL_REPO, etc.)
        ✅ Downloads missing models via `fluxibri model env --download`
        ✅ Prepares environment
        ↓
    scripts/quickstart/build.sh
        ✅ Builds llama.cpp
        ✅ Compiles Go binaries
        ✅ Validates build artifacts
        ↓
    scripts/quickstart/build.sh line 586:
        Calls: ./fluxibri install stack --mode docker --build --compose=false
            ↓
        cmd/fluxibri/install_stack.go RunE() function
            ✅ Loads .env file
            ✅ Sets defaults for FLUXIBRI_BACKEND, TAG
            ❌ VALIDATION FAILS: Missing 6 required variables
            ❌ Returns error with missing variable list
        ↓
    ❌ Quickstart fails with: "exit status 1"

# ## Why The Error Message is Confusing

The error output shows:

    Usage:
      fluxibri install stack [flags]

This is the **cobra command help text**, NOT the actual validation
error. The actual error message is in the JSON structured log:

``` json
{"level":"fatal","timestamp":"2025-10-20T15:03:25+02:00","msg":"exit status 1","service":"fluxibri"}
```

The real error (missing variables) gets swallowed because: 1. The
`fluxibri install stack` command encounters validation failure 2.
Instead of printing the detailed error, it returns exit code 1 3. Cobra
prints the usage help as a fallback 4. The detailed error is **not
captured in the log snapshot shown to the user**

------------------------------------------------------------------------

# # Evidence from Code

# ## Source: `cmd/fluxibri/install_stack.go` lines 354-375

``` go
requiredVars := []string{
    "MODEL_CACHE",
    "SMALL_MODEL_PATH",
    "MICRO_MODEL_PATH",
    "BIG_MODEL_PATH",
    "FLUXIBRI_BACKEND",
    "REDIS_URL",
    "REDIS_HOST",
    "ORCHESTRATOR_HOST",
    "ORCHESTRATOR_GRPC_PORT",
    "ORCHESTRATOR_ADDR",
    "STREAM_STOP_SEQUENCES",
    "NODE_REGISTRY_BACKEND",
    "PHI3_PATH",
}
var missing []string
for _, key := range requiredVars {
    val := runtimeEnv[key]
    if val == "" {
        missing = append(missing, key)
    }
}
if len(missing) > 0 {
    // Error message construction
    var sb strings.Builder
    sb.WriteString("❌ REQUIRED VARIABLES missing from .env file:\n")
    for _, k := range missing {
        sb.WriteString("  ")
        sb.WriteString(k)
        sb.WriteString("\n")
    }
    sb.WriteString("\nPlease run the quickstart script to prepare your environment...\n")
    return errors.New(sb.String())
}
```

------------------------------------------------------------------------

# # Why This Happened

# ## 1. Configuration Divergence

The project added new service components (Orchestrator, Redis, Stream
support) that require configuration variables, but:

-   ✅ The Go code in `install_stack.go` was updated to validate these
    new variables
-   ✅ The `.env.example` file might have stubs for these sections
-   ❌ **BUT** the actual `.env` file in the repository is either:
    - Outdated copy of an older `.env.example`, OR
    - Missing the entire sections for Redis/Orchestrator/Stream config

# ## 2. Model Configuration vs. Service Configuration

The prepare phase validates **model configuration** (checking
ONNX_MODEL_REPO, SMALL_MODEL_REPO, etc.): - This works because
`.env.example` has model repo configs - Models can be auto-downloaded if
repos are defined

But the build phase validates **service configuration** (Redis,
Orchestrator, etc.): - This FAILS because the variables were added to
the validation list - But the `.env` file doesn't have defaults for
these

# ## 3. Viper Bridge Issue

When `./fluxibri install stack` runs, it uses the viper_bridge in the
quickstart script: - The bridge is supposed to load `.env` and make
variables available to Viper - But the validation in `install_stack.go`
checks `runtimeEnv` dictionary - The dictionary is populated from `.env`
file reading, **not from Viper defaults**

------------------------------------------------------------------------

# # Solution Paths

# ## Path A: Update `.env` (RECOMMENDED)

Add the missing configuration variables to `.env` with sensible defaults
for single-host development:

**File: `.env` (after line \~103)**

``` bash
# =============================================================================
# Redis Configuration (Job Queue & State Backbone)
# =============================================================================
# Development: Use localhost (host CLI connects to Docker port 6379)
# Production: Set REDIS_PASSWORD for security
REDIS_URL=redis://localhost:6379/0
REDIS_HOST=localhost
REDIS_PORT=6379
REDIS_DB=0
REDIS_PASSWORD=

# =============================================================================
# Orchestrator Configuration (gRPC Job Router)
# =============================================================================
# Orchestrator listening addresses (development: localhost, production: hostname/IP)
ORCHESTRATOR_HOST=localhost
ORCHESTRATOR_GRPC_PORT=9000
ORCHESTRATOR_ADDR=localhost:9000
ORCHESTRATOR_HTTP_PORT=8100

# =============================================================================
# Streaming & Output Configuration
# =============================================================================
# Stop sequences for streaming inference (model-specific)
# Phi-3.5: "<|end|>"
# Mistral/Llama: "</s>" or "<end_of_turn>"
# Qwen: "<|im_end|>"
STREAM_STOP_SEQUENCES="<end_of_turn>"

# =============================================================================
# Node Management
# =============================================================================
# Registry backend for multi-node deployments
# "file" = single-host (default), "redis" = multi-node with orchestrator controller
NODE_REGISTRY_BACKEND=file
```

# ## Path B: Disable Validation (TEMPORARY, NOT RECOMMENDED)

The validation could be made optional with an `--skip-validation` flag,
but this masks configuration issues.

# ## Path C: Use Viper Defaults (CODE CHANGE)

Modify `install_stack.go` to fall back to Viper defaults instead of
requiring explicit `.env` entries:

``` go
// Instead of checking runtimeEnv only
val := runtimeEnv[key]
if val == "" {
    // Fall back to Viper
    val = viper.GetString(key)
}
if val == "" {
    missing = append(missing, key)
}
```

This would require all required vars to have `viper.SetDefault()` in
`pkg/config/config.go`.

------------------------------------------------------------------------

# # Recommended Fix (Path A + Documentation Update)

# ## Step 1: Add Missing Config to `.env`

Use the `.env` section template provided above in "Solution Paths → Path
A".

# ## Step 2: Update `.env.example`

Ensure the example file has complete sections for all service
configuration, not just models.

# ## Step 3: Add to CHANGELOG

``` markdown
- **Fixed**: Missing service configuration variables in `.env` causing `fluxibri install stack` validation failure
  - Added: REDIS_URL, REDIS_HOST, ORCHESTRATOR_HOST, ORCHESTRATOR_GRPC_PORT, ORCHESTRATOR_ADDR, STREAM_STOP_SEQUENCES, NODE_REGISTRY_BACKEND
  - These variables are required for Docker Compose stack deployment
  - See AGENTS.md Configuration Management section for hierarchy and precedence rules
```

# ## Step 4: Update Documentation

Update `docs/technical/guides/Environment.md` to document all required
variables with descriptions of: - What each variable controls - Default
values for development - How to override for production - When to use
each option

------------------------------------------------------------------------

# # Validation Checklist

After applying fixes, verify:

-   [ ] `.env` file contains all 13 required variables
-   [ ] `.env` has sensible defaults for single-host development
-   [ ] Running `./scripts/quickstart.sh` succeeds to completion
-   [ ] Running `./fluxibri up --quick` starts the stack
-   [ ] Running `./fluxibri ask "test query"` returns a response
-   [ ] `.env.example` is in sync with `.env` (same sections, same
    variables)
-   [ ] CHANGELOG.md updated with fix explanation
-   [ ] Documentation updated with environment variable descriptions

------------------------------------------------------------------------

# # Additional Context

# ## Configuration Hierarchy (from AGENTS.md)

The Viper configuration precedence is: 1. **Process env vars**
(highest) - `REDIS_URL=... ./fluxibri ...` 2. `.env.local` -
machine-specific overrides (gitignored) 3. `.env` - repository defaults
(tracked in git) 4. `config.toml` - optional structured config 5.
`viper.SetDefault()` calls - code defaults (lowest)

The `install_stack` command reads the hierarchy by: 1. Loading `.env`
file into `runtimeEnv` map 2. Checking `runtimeEnv` for each required
variable 3. **NOT** checking Viper defaults or fallbacks

This is a design limitation: the validation happens too early in the
initialization process, before Viper is fully initialized.

------------------------------------------------------------------------

# # Summary

**Root Cause**: 6 critical configuration variables (REDIS_URL,
ORCHESTRATOR_HOST, etc.) are missing from `.env` file.

**Where Error Occurs**: Line 354-375 in `cmd/fluxibri/install_stack.go`
during `fluxibri install stack` command execution.

**Why It's Confusing**: The actual error message gets swallowed and
cobra prints the help text instead.

**Impact**: Unable to run quickstart.sh - build phase fails when trying
to validate Docker Compose stack configuration.

**Solution**: Add missing variables to `.env` with sensible development
defaults, update `.env.example` to match, and document in AGENTS.md.
