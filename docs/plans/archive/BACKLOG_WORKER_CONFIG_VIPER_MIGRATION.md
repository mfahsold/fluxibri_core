# Worker Framework Configuration Hardlog

# # Executive Summary

**Total Issues Found**: 26 hardcoded/unsafe config access points - ❌ 9
`os.Getenv()` violations (breaks Viper precedence) - ❌ 8 hardcoded port
numbers (8081-8084, 9000, 6379) - ❌ 5 hardcoded default values
(localhost, jobs.\*, 3s timeout) - ❌ 4 hardcoded timeout durations
(1s-5s)

**Status**: ⚠️ BLOCKING for Step 5.2 integration testing

------------------------------------------------------------------------

# # Issue Categories

# ## Category 1: os.Getenv() Violations (Rule CF-001)

**File**: `pkg/worker/init/init.go`

  --------------------------------------------------------------------------------------------
  Line           Variable                 Current         Should Be             Impact
  -------------- ------------------------ --------------- --------------------- --------------
  72             JOB_QUEUE_MICRO          `os.Getenv()`   `viper.GetString()`   No .env.local
                                                                                override

  81             JOB_QUEUE_SMALL          `os.Getenv()`   `viper.GetString()`   No .env.local
                                                                                override

  90             JOB_QUEUE_BIG            `os.Getenv()`   `viper.GetString()`   No .env.local
                                                                                override

  99             JOB_QUEUE_PICO           `os.Getenv()`   `viper.GetString()`   No .env.local
                                                                                override

  215            Model paths              `os.Getenv()`   `viper.GetString()`   No .env.local
                                                                                override

  231            REDIS_HOST               `os.Getenv()`   `viper.GetString()`   No .env.local
                                                                                override

  236            REDIS_PORT               `os.Getenv()`   `viper.GetString()`   No .env.local
                                                                                override

  247            ORCHESTRATOR_HOST        `os.Getenv()`   `viper.GetString()`   No .env.local
                                                                                override

  252            ORCHESTRATOR_GRPC_PORT   `os.Getenv()`   `viper.GetString()`   No .env.local
                                                                                override
  --------------------------------------------------------------------------------------------

**Fix Pattern**:

``` go
// ❌ BEFORE
redisHost := os.Getenv("REDIS_HOST")
if redisHost == "" {
    redisHost = "localhost"
}

// ✅ AFTER
viper.SetDefault("REDIS_HOST", "localhost")
redisHost := viper.GetString("REDIS_HOST")
```

**Affected Functions**: - `LoadConfig()` - 4 violations -
`GetModelPath()` - 1 violation - `ValidateEnvironment()` - 4 violations

------------------------------------------------------------------------

# ## Category 2: Hardcoded Port Numbers

**File**: `pkg/worker/init/init.go`

  Tier    Line   Port     Current   Should Be
  ------- ------ -------- --------- ------------
  micro   75     Health   `8083`    Config var
  small   84     Health   `8082`    Config var
  big     93     Health   `8081`    Config var
  pico    102    Health   `8084`    Config var

**File**: `pkg/worker/init/init.go` (defaults)

  Service        Line   Port    Current   Should Be
  -------------- ------ ------- --------- ------------
  Redis          237    Cache   `6379`    Config var
  Orchestrator   260    gRPC    `9000`    Config var

**File**: `pkg/worker/operations/pico.go`

  Service        Line   Port   Current   Should Be
  -------------- ------ ------ --------- ------------
  Orchestrator   68     gRPC   `9000`    Config var

**Fix Pattern**:

``` go
// ❌ BEFORE
cfg.HealthPort = 8083

// ✅ AFTER
viper.SetDefault("WORKER_MICRO_HEALTH_PORT", 8083)
cfg.HealthPort = viper.GetInt("WORKER_MICRO_HEALTH_PORT")
```

------------------------------------------------------------------------

# ## Category 3: Hardcoded Default Values

**File**: `pkg/worker/init/init.go`

  ---------------------------------------------------------------------------
  Line           Variable       Value           Type           Should Be
                                                               Config
  -------------- -------------- --------------- -------------- --------------
  74-76          Queue names    `jobs.micro`,   String         YES
                                `jobs.small`,                  
                                etc.                           

  232            Redis host     `localhost`     String         YES

  237            Redis port     `6379`          String         YES

  248            Orchestrator   `localhost`     String         YES
                 host                                          

  260            Orchestrator   `9000`          String         YES
                 port                                          
  ---------------------------------------------------------------------------

**Fix Pattern**:

``` go
// ❌ BEFORE
if cfg.Queue == "" {
    cfg.Queue = "jobs.micro"
}

// ✅ AFTER
viper.SetDefault("JOB_QUEUE_MICRO", "jobs.micro")
cfg.Queue = viper.GetString("JOB_QUEUE_MICRO")
```

------------------------------------------------------------------------

# ## Category 4: Hardcoded Timeout Durations

**File**: `pkg/worker/operations/pico.go`

  Line   Context              Duration   Current     Should Be
  ------ -------------------- ---------- ----------- ------------
  166    Retrieval            3s         Hardcoded   Config var
  206    Embedding            2s         Hardcoded   Config var
  231    Question embedding   1s         Hardcoded   Config var

**Fix Pattern**:

``` go
// ❌ BEFORE
ctx, cancel := context.WithTimeout(ctx, 3*time.Second)

// ✅ AFTER
viper.SetDefault("LATENT_RETRIEVAL_TIMEOUT_MS", 3000)
timeout := time.Duration(viper.GetInt("LATENT_RETRIEVAL_TIMEOUT_MS")) * time.Millisecond
ctx, cancel := context.WithTimeout(ctx, timeout)
```

------------------------------------------------------------------------

# ## Category 5: Missing Viper Initialization

**File**: `pkg/worker/init/init.go`

**Problem**: No `config.LoadAll()` call before accessing config

**Impact**: Viper may not have read `.env.local` or `config.toml` when
LoadConfig() runs

**Fix**:

``` go
func init() {
    // Ensure Viper is initialized with full precedence hierarchy
    if err := config.LoadAll(); err != nil {
        logging.Logger.Sugar().Warnw("Failed to load config", "error", err)
        // Continue - allow ENV vars as fallback
    }
}
```

------------------------------------------------------------------------

# # Backlog Tasks (Priority Order)

# ## P0 - CRITICAL (Blocking integration tests)

# ### WRK-CF-001: Replace os.Getenv() in init/init.go

-   **Status**: 🔴 Not started
-   **Effort**: 1h (9 replacements)
-   **Files**: `pkg/worker/init/init.go`
-   **Tasks**:
        1.  Replace 4 `os.Getenv("JOB_QUEUE_*")` with `viper.GetString()`
        2.  Replace `os.Getenv(modelEnv)` with `viper.GetString()`
        3.  Replace 2 Redis config `os.Getenv()` with `viper.GetString()`
        4.  Replace 2 Orchestrator config `os.Getenv()` with
        `viper.GetString()`
        5.  Add `viper.SetDefault()` calls for all 9 variables
        6.  Add unit tests for Viper precedence
-   **Acceptance**: All `os.Getenv()` removed; tests pass for ENV vars
    \> .env.local \> .env

# ### WRK-CF-002: Migrate hardcoded health ports to Viper

-   **Status**: 🔴 Not started
-   **Effort**: 30m (4 ports + config vars)
-   **Files**: `pkg/worker/init/init.go`, `.env.example`
-   **Tasks**:
        1.  Convert `8083`, `8082`, `8081`, `8084` to config vars
        2.  Add tier-specific health port env vars to `.env.example`
        3.  Add `viper.SetDefault()` for each tier
        4.  Document in config guide
-   **Acceptance**: All health ports configurable via
    `.env`/`.env.local`

# ### WRK-CF-003: Migrate hardcoded service ports to Viper

-   **Status**: 🔴 Not started
-   **Effort**: 30m (3 ports)
-   **Files**: `pkg/worker/init/init.go`, `.env.example`
-   **Tasks**:
        1.  Convert Redis port `6379` to config var
        2.  Convert Orchestrator port `9000` to config var
        3.  Add to `.env.example` with defaults
        4.  Update validation logic
-   **Acceptance**: All service ports configurable; defaults preserved

# ## P1 - HIGH (Affects configuration flexibility)

# ### WRK-CF-004: Migrate hardcoded default values to Viper

-   **Status**: 🔴 Not started
-   **Effort**: 1h (5 defaults + tests)
-   **Files**: `pkg/worker/init/init.go`, `pkg/config/defaults.go`
-   **Tasks**:
        1.  Extract 5 hardcoded defaults (`localhost`, `jobs.*`, port
        defaults)
        2.  Add to config package or `.env` defaults
        3.  Document precedence for each
        4.  Add integration tests for .env override
-   **Acceptance**: All defaults configurable; no magic strings in code

# ### WRK-CF-005: Migrate hardcoded timeouts to Viper (pico operations)

-   **Status**: 🔴 Not started
-   **Effort**: 45m (3 timeouts + config)
-   **Files**: `pkg/worker/operations/pico.go`, `.env.example`
-   **Tasks**:
        1.  Extract 3 hardcoded timeouts (1s, 2s, 3s)
        2.  Create tier-specific timeout config vars
        3.  Add to `.env.example`
        4.  Add unit tests with mock timeouts
-   **Acceptance**: All timeouts configurable; unit tests pass with
    custom values

# ### WRK-CF-006: Initialize Viper in worker init package

-   **Status**: 🔴 Not started
-   **Effort**: 20m (init function + tests)
-   **Files**: `pkg/worker/init/init.go`
-   **Tasks**:
        1.  Add `func init()` to call `config.LoadAll()`
        2.  Handle errors gracefully (warn, continue)
        3.  Add unit tests to verify Viper state
        4.  Document in code comments
-   **Acceptance**: `config.LoadAll()` guaranteed before any
    `viper.Get*()` calls

# ## P2 - MEDIUM (Quality & consistency)

# ### WRK-CF-007: Add config documentation to .env.example

-   **Status**: 🔴 Not started
-   **Effort**: 30m (docs)
-   **Files**: `.env.example`, `.env.local.example`
-   **Tasks**:
        1.  Document all new worker config vars
        2.  Add comments for each (purpose, valid ranges)
        3.  Add example values in `.env.local.example`
        4.  Link to config guide
-   **Acceptance**: `.env.example` complete for all worker tiers

# ### WRK-CF-008: Create worker configuration integration tests

-   **Status**: 🔴 Not started
-   **Effort**: 1h30m (tests + fixtures)
-   **Files**: `pkg/worker/init/init_test.go` (new)
-   **Tasks**:
        1.  Test Viper precedence (ENV \> .env.local \> .env)
        2.  Test all hardcoded→config migrations
        3.  Test graceful defaults when config missing
        4.  Test validation error cases
-   **Acceptance**: ≥80% coverage; all precedence paths tested

# ### WRK-CF-009: Add config migration guide for operators

-   **Status**: 🔴 Not started
-   **Effort**: 45m (docs)
-   **Files**: `docs/technical/guides/Worker_Configuration_Guide.md`
    (new)
-   **Tasks**:
        1.  Document all worker config vars
        2.  Add troubleshooting section for common misconfigurations
        3.  Add examples for multi-tier deployments
        4.  Link from deployment guides
-   **Acceptance**: Guide covers all config vars; includes
    troubleshooting

# ## P3 - LOW (Refactoring & cleanup)

# ### WRK-CF-010: Audit and clean up remaining os.Getenv() in codebase

-   **Status**: 🔴 Not started
-   **Effort**: 1h (search + replace across repo)
-   **Files**: Entire codebase
-   **Tasks**:
        1.  Search for remaining `os.Getenv()` calls outside worker package
        2.  Identify exceptions (system vars like HOME, PATH)
        3.  File issues for non-system os.Getenv() usage
        4.  Update coding standards doc
-   **Acceptance**: All app config uses Viper; only system vars use
    os.Getenv()

# ### WRK-CF-011: Create Viper config constants package

-   **Status**: 🔴 Not started
-   **Effort**: 1h (new package)
-   **Files**: `pkg/config/constants.go` (new),
    `pkg/worker/config/constants.go` (update)
-   **Tasks**:
        1.  Extract config key constants to single location
        2.  Add type-safe wrapper functions
        3.  Use across all worker packages
        4.  Update style guide
-   **Acceptance**: No magic strings; all config keys typed

------------------------------------------------------------------------

# # Implementation Plan

# ## Phase 1: Critical Fixes (P0)

**Timeline**: \~2 hours **Objective**: Unblock integration testing

1.  ✅ WRK-CF-001: Replace os.Getenv() (9 fixes)
2.  ✅ WRK-CF-002: Health ports to Viper (4 ports)
3.  ✅ WRK-CF-003: Service ports to Viper (3 ports)
4.  ✅ WRK-CF-006: Initialize Viper in init (1 func)

**Blockers**: None **Risks**: Low (straightforward replacements)

# ## Phase 2: Flexibility & Documentation (P1)

**Timeline**: \~2.5 hours **Objective**: Complete configuration
flexibility

5.  ✅ WRK-CF-004: Hardcoded defaults to Viper (5 defaults)
6.  ✅ WRK-CF-005: Hardcoded timeouts to Viper (3 timeouts)
7.  ✅ WRK-CF-007: Document in .env.example
8.  ✅ WRK-CF-008: Integration tests (10+ test cases)

**Blockers**: Phase 1 complete **Risks**: Medium (requires test
fixtures)

# ## Phase 3: Quality & Guidelines (P2-P3)

**Timeline**: \~2.5 hours **Objective**: Consistency & long-term
maintenance

9.  ✅ WRK-CF-009: Configuration guide (new doc)
10. ✅ WRK-CF-010: Codebase audit (search + triage)
11. ✅ WRK-CF-011: Constants package (type safety)

**Blockers**: Phase 1-2 complete **Risks**: Low (no code changes needed
in Phase 3)

------------------------------------------------------------------------

# # Acceptance Criteria (All Phases)

# ## Functional

-   [ ] All 9 `os.Getenv()` calls replaced with `viper.GetString()`
-   [ ] All 8 hardcoded ports configurable via `.env`/`.env.local`
-   [ ] All 5 hardcoded defaults configurable
-   [ ] All 3 hardcoded timeouts configurable
-   [ ] Viper initialized before any config access
-   [ ] Full precedence hierarchy works (ENV \> .env.local \> .env \>
    defaults)

# ## Testing

-   [ ] ≥80% config code coverage (tests for all Viper paths)
-   [ ] Precedence tests verify ENV vars override .env.local
-   [ ] .env.local tests verify override of .env defaults
-   [ ] Error handling tests for missing config
-   [ ] Integration tests with real .env files

# ## Documentation

-   [ ] `.env.example` includes all worker config vars
-   [ ] `.env.local.example` shows override examples
-   [ ] Worker configuration guide created
-   [ ] AGENTS.md rules CF-001/CF-002 documented in code comments
-   [ ] CHANGELOG entry notes Viper migration

# ## Code Quality

-   [ ] No magic strings in code (use config constants)
-   [ ] No hardcoded default values (use `viper.SetDefault()`)
-   [ ] Consistent error handling for missing config
-   [ ] golangci-lint passes (no hardcoded value warnings)
-   [ ] go fmt applied

------------------------------------------------------------------------

# # Risk Assessment

# ## Low Risk

-   Replacing `os.Getenv()` with `viper.GetString()` (backward
    compatible)
-   Adding `viper.SetDefault()` calls (only used when env not set)
-   Documentation changes

# ## Medium Risk

-   Timeout migration in pico ops (affects performance; needs testing)
-   New integration tests (may need config fixtures)

# ## Mitigation

-   Keep `viper.SetDefault()` values matching current hardcoded defaults
-   Test all timeout changes with realistic payloads
-   Create test fixtures from existing .env files

------------------------------------------------------------------------

# # Dependencies

# ## External

-   pkg/config module (exists; has LoadAll, GetStringWithFallback)
-   viper library (already imported)
-   spf13/viper v1.15+ (check go.mod)

# ## Internal

-   AGENTS.md rules CF-001, CF-002 (already referenced)
-   .env, .env.example, .env.local.example (must update)

------------------------------------------------------------------------

# # References

**Related Issues**: - VIPER_WIRING_AUDIT.md (audit findings) -
WORKER_MIGRATION_STEP5_SUMMARY.md (migration context)

**Standards**: - AGENTS.md Rule CF-001: Viper-only config access -
AGENTS.md Rule CF-002: Environment variable precedence -
docs/technical/guides/Config_Pattern_Comparison.md

**Code Examples**: - pkg/config/config.go (LoadAll,
GetStringWithFallback) - pkg/orchestrator/\* (Viper usage reference)

------------------------------------------------------------------------

**Status**: 🔴 READY FOR IMPLEMENTATION **Total Effort**: \~6 hours (P0:
2h, P1: 2.5h, P2-P3: 2.5h) **Prerequisite**: Step 5 migration complete
