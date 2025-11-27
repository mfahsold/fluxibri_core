# Worker Configuration Viper Wiring Audit Results

# # ❌ CRITICAL ISSUES FOUND

# ## Issue 1: Init Package Uses os.Getenv() (RULE VIOLATION)

**Location**: `pkg/worker/init/init.go:60-115` (LoadConfig function)

**Problem**:

``` go
// ❌ VIOLATION - Direct os.Getenv() calls
func LoadConfig(tier string) WorkerConfig {
    cfg.Queue = os.Getenv("JOB_QUEUE_MICRO")      // Line 72
    cfg.Queue = os.Getenv("JOB_QUEUE_SMALL")      // Line 81
    cfg.Queue = os.Getenv("JOB_QUEUE_BIG")        // Line 90
    cfg.Queue = os.Getenv("JOB_QUEUE_PICO")       // Line 99
    return os.Getenv(modelEnv)                     // Line 215
    redisHost := os.Getenv("REDIS_HOST")          // Line 231
    redisPort := os.Getenv("REDIS_PORT")          // Line 236
    orchHost := os.Getenv("ORCHESTRATOR_HOST")   // Line 247
    orchPort := os.Getenv("ORCHESTRATOR_GRPC_PORT") // Line 252
}
```

**Why It Matters** (from AGENTS.md): - **Rule CF-001**: "Viper-only
config access (`viper.GetString()`, never `os.Getenv()` for application
config)" - **Rule CF-002**: Environment variable precedence hierarchy
(5-tier: ENV vars \> `.env.local` \> `config.toml` \> `.env` \>
defaults) - **Impact**: Skips `.env.local` and `config.toml`
configurations entirely; breaks precedence hierarchy

**Expected Pattern** (per AGENTS.md):

``` go
// ✅ CORRECT - Use Viper with Fallback Helper
func LoadConfig(tier string) WorkerConfig {
    cfg.Queue = viper.GetString("JOB_QUEUE_MICRO")
    redisHost := viper.GetString("REDIS_HOST")
    // With fallback pattern:
    modelPath := config.GetStringWithFallback("MICRO_MODEL_PATH", defaultPath)
}
```

# ## Issue 2: Viper Not Initialized in Init Package

**Problem**: - No `config.LoadAll()` call in `pkg/worker/init/init.go` -
No `viper.AutomaticEnv()` call to enable ENV var precedence - Operations
layer (micro.go, pico.go) uses Viper but init layer doesn't

**Impact**: - Operations will fail if config not loaded elsewhere - No
guarantee Viper is initialized before init functions called

# ## Issue 3: Inconsistent Config Access Pattern

**Current State**:

    init/init.go ——→ Uses os.Getenv() directly
    operations/micro.go ——→ Uses viper.GetString()
    operations/pico.go ——→ Uses viper.GetString()
    runner/runner.go ——→ No config access

**Should Be**:

    All layers ——→ Use Viper (unified)

# # Configuration Audit Results

# ## What's Using os.Getenv() ❌

  ------------------------------------------------------------------------------------
  Package        File           Function       Variables                Count
  -------------- -------------- -------------- ------------------------ --------------
  init           init.go        LoadConfig     JOB_QUEUE\_\*            4

  init           init.go        LoadConfig     REDIS_HOST, REDIS_PORT   2

  init           init.go        LoadConfig     ORCHESTRATOR_HOST,       2
                                               ORCHESTRATOR_GRPC_PORT   

  init           init.go        GetModelPath   Model env vars           1

  **Total**                                                             **9
                                                                        violations**
  ------------------------------------------------------------------------------------

# ## What's Using viper.GetString() ✅

  ------------------------------------------------------------------------------
  Package        File           Function       Variables          Count
  -------------- -------------- -------------- ------------------ --------------
  operations     micro.go       Setup          LATENT\_\* and     11
                                               model vars         

  operations     pico.go        Setup          LATENT_STORE\_*,   5
                                               ORCHESTRATOR\_*,   
                                               WARP_STORE\_\*     

  config         registry.go    Validation     QueueEnv, config   2
                                               keys               

  **Total**                                                       **18 uses**
  ------------------------------------------------------------------------------

# # Variables That Need Viper Conversion

# ## Tier-Specific Queue Configuration

-   ❌ `JOB_QUEUE_MICRO` - currently `os.Getenv()`
-   ❌ `JOB_QUEUE_SMALL` - currently `os.Getenv()`
-   ❌ `JOB_QUEUE_BIG` - currently `os.Getenv()`
-   ❌ `JOB_QUEUE_PICO` - currently `os.Getenv()`
-   ❌ `JOB_QUEUE_VOICE` - currently `os.Getenv()` (not checked, but
    likely)

# ## Model Path Configuration

-   ❌ `MICRO_MODEL_PATH` - currently `os.Getenv()`
-   ❌ `SMALL_MODEL_PATH` - currently `os.Getenv()`
-   ❌ `BIG_MODEL_PATH` - currently `os.Getenv()`
-   ❌ `PICO_MODEL_PATH` - currently `os.Getenv()`

# ## Infrastructure Configuration

-   ❌ `REDIS_HOST` - currently `os.Getenv()`
-   ❌ `REDIS_PORT` - currently `os.Getenv()`
-   ❌ `ORCHESTRATOR_HOST` - currently `os.Getenv()`
-   ❌ `ORCHESTRATOR_GRPC_PORT` - currently `os.Getenv()`

# ## Latent Model Configuration ✅ (Already using Viper)

-   ✅ `LATENT_REASONER_HOST` - viper.GetString()
-   ✅ `LATENT_REASONER_PORT` - viper.GetString()
-   ✅ `LATENT_MODEL_LATENT_SIZE` - viper.GetString()
-   ✅ `LATENT_MODEL_VECTOR_DIM` - viper.GetString()
-   ✅ `LATENT_MODEL_PATH` - viper.GetString()
-   ✅ `LATENT_DECODE_MODEL_PATH` - viper.GetString()

# # Recommended Fixes (Priority Order)

# ## P1 - CRITICAL (breaks precedence hierarchy)

Replace all 9 `os.Getenv()` calls in `pkg/worker/init/init.go` with
Viper equivalents:

``` go
// ❌ BEFORE
cfg.Queue = os.Getenv("JOB_QUEUE_MICRO")
if cfg.Queue == "" {
    cfg.Queue = "jobs.micro"
}

// ✅ AFTER
viper.SetDefault("JOB_QUEUE_MICRO", "jobs.micro")
cfg.Queue = viper.GetString("JOB_QUEUE_MICRO")
```

# ## P2 - HIGH (ensures initialization)

Add Viper initialization to init package:

``` go
// At top of LoadConfig or in init() function:
import (
    "github.com/mfahsold/fluxibri_core/pkg/config"
    "github.com/spf13/viper"
)

func init() {
    // Ensure Viper is initialized with config precedence
    if err := config.LoadAll(); err != nil {
        // Log warning - Viper may not be fully configured
    }
}
```

# ## P3 - MEDIUM (consistency)

Update init.go to use helper from pkg/config for fallback patterns:

``` go
// Use config package helpers that already handle Viper + fallback
modelPath := config.GetStringWithFallback("MICRO_MODEL_PATH", "/models/default")
redisHost := config.GetStringWithFallback("REDIS_HOST", "localhost")
```

# # Validation Checklist

-   [ ] All `os.Getenv()` calls removed from `pkg/worker/init/init.go`
-   [ ] All config access uses `viper.GetString()` with proper defaults
-   [ ] `config.LoadAll()` called before worker init (in runner or main)
-   [ ] Integration tests verify `.env.local` overrides work
-   [ ] Integration tests verify precedence: ENV vars \> `.env.local` \>
    `.env`
-   [ ] No hardcoded defaults; use viper.SetDefault() instead
-   [ ] CHANGELOG entry notes Viper migration for worker config

# # References

**AGENTS.md Rules Violated**: - Rule CF-001: "Viper-only config
access" - Rule CF-002: "Environment variable precedence documentation"

**Design Document**:
`docs/technical/guides/Config_Pattern_Comparison.md`

**Helper Functions Available** in `pkg/config/`: - `LoadAll()` -
Initialize Viper with full precedence hierarchy -
`GetStringWithFallback(key, default)` - Get with explicit fallback -
`MustGetString(key)` - Get or fatal if missing

# # Impact Analysis

**If Not Fixed**: - `.env.local` overrides for workers won't work -
`config.toml` won't be read for worker config - Developers can't
override worker config locally without editing `PATH=/usr/bin:/bin` -
CI/CD secrets must be set as ENV vars (no `.env.local` alternative) -
Multi-environment deployments harder to manage

**If Fixed**: - Full config precedence hierarchy works for all workers -
Developers can `.env.local` override any worker setting - Operations can
use `config.toml` for structured config - Matches AGENTS.md standards
(Rule CF-001, CF-002) - Consistent with rest of Fluxibri codebase

------------------------------------------------------------------------

**Audit Date**: 2025-10-19 **Status**: ❌ **BLOCKING** - Violates
mandatory Rule CF-001 from AGENTS.md **Recommendation**: Fix before Step
5.2 integration testing
