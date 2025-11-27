# # Overview

Fluxibri includes an automated environment validation system
(`scripts/validate_env.sh`) that:

-   ✅ **Auto-detects** missing `.env` file and creates it from
    `.env.example`
-   ✅ **Validates** all required configuration variables
-   ✅ **Detects** placeholder values and provides guidance
-   ✅ **Creates** missing directories (model cache, etc.)
-   ✅ **Suggests** fixes with actionable hints
-   ✅ **Integrates** seamlessly with `./scripts/quickstart.sh`

------------------------------------------------------------------------

# # Quick Usage

# ## Automatic (First Time Setup)

``` bash
# Initialize .env if missing, then validate
./scripts/validate_env.sh --init

# Expected output:
# ✅ All checks passed!
# (except HF_TOKEN which requires manual setup)
```

# ## Manual Checks

``` bash
# Check current environment
./scripts/validate_env.sh

# Attempt to fix issues
./scripts/validate_env.sh --fix

# Get help
./scripts/validate_env.sh --help
```

# ## Integrated with Quickstart

The validation automatically runs as part of `quickstart.sh`:

``` bash
# Validation runs automatically on first prepare phase
./scripts/quickstart.sh

# If validation fails, fix and re-run
./scripts/validate_env.sh --fix
./scripts/quickstart.sh
```

------------------------------------------------------------------------

# # What Gets Validated

# ## Required Variables (13 total)

  -------------------------------------------------------------------------------
  Variable                   Purpose             Example
  -------------------------- ------------------- --------------------------------
  `REDIS_URL`                Redis connection    `redis://localhost:6379/0`
                             string              

  `REDIS_HOST`               Redis hostname      `localhost`

  `ORCHESTRATOR_HOST`        Job router host     `localhost`

  `ORCHESTRATOR_GRPC_PORT`   Job router port     `9000`

  `ORCHESTRATOR_ADDR`        Combined address    `localhost:9000`

  `STREAM_STOP_SEQUENCES`    Model stop tokens   `"<end_of_turn>"`

  `NODE_REGISTRY_BACKEND`    Multi-node config   `file`

  `MODEL_CACHE`              Model storage path  `$HOME/fluxibri-models`

  `SMALL_MODEL_PATH`         Small model file    `${PHI3_PATH}/Phi-3.5-mini...`

  `MICRO_MODEL_PATH`         Micro model file    `${MICRO_PATH}/tinyllama...`

  `BIG_MODEL_PATH`           Big model file      `${MISTRAL_PATH}/mistral...`

  `FLUXIBRI_BACKEND`         Inference backend   `llama.cpp`

  `HF_TOKEN`                 Hugging Face token  `hf_...` (requires manual setup)
  -------------------------------------------------------------------------------

# ## Validation Checks

1.  **File Existence**
    - [x] `.env` file exists
    - [x] `.env.example` exists (fallback)
    - [x] All required project directories exist
2.  **Variable Validation**
    - [x] All required variables defined
    - [x] No placeholder values (e.g., `hf_your_token_here`,
        `REPLACE_ME`)
    - [x] Port numbers valid (1-65535)
    - [x] URLs properly formatted (start with scheme)
    - [x] Paths valid (start with `/`, `~`, `.`, or `$VAR`)
3.  **Directory & Permissions**
    - [x] Model cache directory exists
    - [x] Model cache directory is writable
    - [x] Project directories readable
4.  **Tools & Dependencies** (warnings, not errors)
    - ℹ️ Docker available
    - ℹ️ Docker Compose available
    - ℹ️ Go available
    - ℹ️ Git available

------------------------------------------------------------------------

# # Initialization Workflow

# ## First-Time Setup

``` bash
# 1. Clone the repo
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core

# 2. Initialize .env (creates from template)
./scripts/validate_env.sh --init

# Output:
# ✅ .env file created
# ⚠️  HF_TOKEN is placeholder - needs setup
# ✅ All other checks passed

# 3. Set your Hugging Face token
echo 'HF_TOKEN=hf_your_actual_token' >> .env.local

# 4. Run quickstart (includes validation)
./scripts/quickstart.sh

# ✅ Complete!
```

# ## Existing Setup Validation

``` bash
# Check if environment is ready
./scripts/validate_env.sh

# If issues found:
./scripts/validate_env.sh --fix

# Review and manually fix remaining issues
nano .env.local
./scripts/validate_env.sh
```

------------------------------------------------------------------------

# # Common Scenarios

# ## Scenario 1: Fresh Clone

``` bash
# User clones repo for first time
git clone ...
cd fluxibri_core

# Quickstart runs validation automatically
./scripts/quickstart.sh

# prepare phase calls validate_env.sh
# ℹ️  Validating environment configuration...
# ✅ .env created from .env.example (if missing)
# ⚠️  HF_TOKEN is placeholder
# 💡 Set in .env.local: echo 'HF_TOKEN=hf_...' >> .env.local

# User sets token and reruns
echo 'HF_TOKEN=hf_xyz' >> .env.local
./scripts/quickstart.sh

# ✅ Complete!
```

# ## Scenario 2: Major Code Changes

``` bash
# After pulling significant changes
git pull origin main

# Optional: Run explicit validation
./scripts/validate_env.sh

# If any new variables added to schema:
# validate_env.sh detects them
# ⚠️  New variable detected: NEW_FEATURE_FLAG
# 💡 Run: ./scripts/validate_env.sh --fix

./scripts/validate_env.sh --fix

# Continue with quickstart
./scripts/quickstart.sh
```

# ## Scenario 3: Troubleshooting

``` bash
# Stack won't start - check configuration
./scripts/validate_env.sh

# See specific issues with hints
❌ REDIS_PASSWORD is not writable: /secure/path (permission denied)
💡 Check permissions: chmod u+w '/secure/path'

# Fix and retry
./scripts/validate_env.sh --fix
```

# ## Scenario 4: Custom Hardware

``` bash
# User with special setup (GPU, custom paths)
./scripts/validate_env.sh

# Detects defaults are CPU-only
ℹ️  GGML_USE_VULKAN not set (GPU acceleration disabled)

# User customizes for their hardware
echo 'GGML_USE_VULKAN=1' >> .env.local
echo 'LLAMA_N_GPU_LAYERS=-1' >> .env.local

./scripts/validate_env.sh

# ✅ All checks pass!
```

------------------------------------------------------------------------

# # Exit Codes

  Code   Meaning                  Action
  ------ ------------------------ -------------------------------------
  `0`    All checks passed ✅     Ready to run quickstart
  `1`    Validation failed ⚠️ R   eview errors, fix, re-run
  `2`    Fatal error ❌           Repo corrupted or permissions issue

------------------------------------------------------------------------

# # Integration Points

# ## Automatic Integration

1.  **Quickstart Phase** (prepare.sh calls validation automatically)

    ``` bash
    ./scripts/quickstart.sh  # Runs validate_env.sh automatically
    ```

2.  **CI/CD Pipeline** (would be added to workflows)

    ``` yaml
    - name: Validate Environment
      run: ./scripts/validate_env.sh
    ```

3.  **Pre-commit Hook** (optional, can be configured)

    ``` bash
    ./scripts/validate_env.sh --quick  # Fast validation for commits
    ```

# ## Manual Invocation

``` bash
# Development workflow
./scripts/validate_env.sh --init
./scripts/validate_env.sh --fix
./scripts/validate_env.sh

# Scripting
if ./scripts/validate_env.sh; then
    ./scripts/quickstart.sh
else
    echo "Configuration issues must be fixed first"
    exit 1
fi
```

------------------------------------------------------------------------

# # Environment Variable Expansion

The validator automatically expands environment variables in paths:

``` bash
# These are all valid and equivalent:
MODEL_CACHE=$HOME/fluxibri-models
MODEL_CACHE=~/fluxibri-models
MODEL_CACHE=/home/user/fluxibri-models

# Nested variables are expanded
SMALL_MODEL_PATH=${PHI3_PATH}/Phi-3.5-mini-Instruct-Q4_K_M.gguf
# Expands to:
# /home/user/fluxibri-models/phi-3.5-mini-instruct/Phi-3.5-mini-Instruct-Q4_K_M.gguf
```

------------------------------------------------------------------------

# # Troubleshooting

# ## "401 Unauthorized" on HF_TOKEN

``` bash
# Token is invalid or expired
./scripts/validate_env.sh

# ⚠️  HF_TOKEN validation failed (401 Unauthorized)
# 💡 Get new token: https://huggingface.co/settings/tokens

# Fix:
echo 'HF_TOKEN=hf_new_token' > .env.local  # Overwrite old token
./scripts/validate_env.sh
```

# ## "Connection refused" on Model Cache

``` bash
./scripts/validate_env.sh

# ❌ Model cache directory not writable

# Fix:
mkdir -p ~/fluxibri-models
chmod u+w ~/fluxibri-models
./scripts/validate_env.sh --fix
```

# ## "Too many open files"

``` bash
# System ulimit is too low
./scripts/validate_env.sh

# ⚠️  System may hit ulimit during builds

# Fix:
ulimit -n 4096  # Increase file descriptor limit
./scripts/validate_env.sh
```

# ## Missing Docker

``` bash
./scripts/validate_env.sh

# ⚠️  Docker not found

# Install Docker:
# - Ubuntu: sudo apt-get install docker.io
# - macOS: brew install docker
# - See docs/technical/guides/Troubleshooting.md

./scripts/validate_env.sh
```

------------------------------------------------------------------------

# # Configuration Files Reference

  File             Purpose                           Tracked   Editable
  ---------------- --------------------------------- --------- -----------
  `.env`           Primary config (all developers)   ✅ Git    ✅ Yes
  `.env.local`     Machine overrides (gitignored)    ❌ No     ✅ Yes
  `.env.example`   Template/reference                ✅ Git    ⚠️ Rarely

**Hierarchy** (highest precedence first): 1. Process environment
variables 2. `.env.local` (your machine) 3. `.env` (team defaults) 4.
Code defaults

------------------------------------------------------------------------

# # FAQ

# ## Q: Do I need to run this manually?

**A:** No, it runs automatically as part of `./scripts/quickstart.sh`.
Run manually only to troubleshoot or inspect your configuration.

# ## Q: Can I skip validation?

**A:** Not recommended, but you can with:
`QUICKSTART_SKIP_CHECKS=1 ./scripts/quickstart.sh`

# ## Q: How often should I run it?

**A:** Automatically on first run, then only after significant config
changes or when troubleshooting.

# ## Q: Will it modify .env?

**A:** Only with `--init` or `--fix`. Normal `./scripts/validate_env.sh`
only checks.

# ## Q: Can I use it in CI/CD?

**A:** Yes, add `./scripts/validate_env.sh` to your CI workflow to catch
config issues early.

------------------------------------------------------------------------

# # Advanced Usage

# ## Custom Validation Rules

The script can be extended to add custom validation for project-specific
needs:

``` bash
# Example: Add to validate_env.sh for your fork
check_custom_requirements() {
    log_info "Checking custom requirements..."

    if [ -z "${CUSTOM_VAR:-}" ]; then
        log_error "CUSTOM_VAR not set"
        add_hint "Set in .env: CUSTOM_VAR=value"
        return 1
    fi

    return 0
}

# Call from main validation
```

# ## Integration with Other Tools

``` bash
# Use in shell scripts
if ./scripts/validate_env.sh >/dev/null 2>&1; then
# Configuration is valid
    ./scripts/quickstart.sh
fi

# Use in Makefiles
.PHONY: validate-env
validate-env:
    @./scripts/validate_env.sh

.PHONY: build
build: validate-env
    ./scripts/quickstart.sh
```

------------------------------------------------------------------------

**For more information:** - Quick Start: `SETUP.md` - Configuration
Guide: `docs/technical/guides/Environment.md` - Troubleshooting:
`docs/technical/guides/Troubleshooting.md`
