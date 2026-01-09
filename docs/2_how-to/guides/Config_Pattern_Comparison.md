---
title: "# Config Pattern Comparison: Before vs After"
updated: 2026-01-09
---

title: "Config Pattern Comparison" summary: Before/After comparison of
old vs new config patterns updated: 2025-10-20 ---

# # Config Pattern Comparison: Before vs After

# ## Problem Example (BEFORE - Current State)

**cmd/fluxibri/main.go** (lines 1-100):

``` go
package main

import (
    "github.com/joho/godotenv"  // ❌ Direct import
    "github.com/spf13/viper"
    "os"
)

func main() {
    // ❌ Manual .env loading - incomplete, no defaults
    godotenv.Load()

    // ❌ Mix of os.Getenv and viper.GetString
    host := os.Getenv("REDIS_HOST")        // No fallback!
    port := os.Getenv("REDIS_PORT")        // String, not int!
    enabled := os.Getenv("WEB_RESEARCH_ENABLED")  // String "1" not bool true!

    // ❌ Manual parsing everywhere
    if port == "" {
        port = "6379"  // Hardcoded default scattered
    }

    // ❌ No type safety
    portInt, _ := strconv.Atoi(port)  // Manual conversion

    // ❌ Boolean check is fragile
    if enabled == "1" || enabled == "true" {  // Inconsistent
        // ...
    }
}
```

**Problems:** 1. **No single source of truth**: Defaults scattered
across files 2. **Type safety lost**: Everything is string, manual
parsing required 3. **No precedence**: env vars don't override .env
values reliably 4. **Test pollution**: NO_DOTENV workaround in 20+ files
5. **Inconsistent**: Some use viper, some use os.Getenv

------------------------------------------------------------------------

# ## Solution (AFTER - Best Practice)

**cmd/fluxibri/main.go** (modernized):

``` go
package main

import (
    "github.com/mfahsold/fluxibri_core/pkg/config"  // ✅ Use config package
    "github.com/spf13/viper"
)

func main() {
    // ✅ Single initialization point - loads everything
    if err := config.LoadAll(); err != nil {
        log.Fatal(err)
    }

    // ✅ Type-safe accessors with automatic fallback
    host := viper.GetString("REDIS_HOST")      // Respects hierarchy
    port := viper.GetInt("REDIS_PORT")         // Returns int 6379
    enabled := viper.GetBool("WEB_RESEARCH_ENABLED")  // Returns bool true

    // ✅ Defaults are set in config.Load(), not scattered
    // No manual fallback needed - viper has defaults

    // ✅ Or use helpers for explicit fallback
    timeout := config.GetDurationWithFallback("JOB_TIMEOUT", 60*time.Second)

    // ✅ Boolean just works
    if enabled {
        // ...
    }
}
```

**What config.LoadAll() does:**

``` go
// pkg/config/env.go
func LoadAll() error {
    LoadEnv()      // 1. Load .env, .env.local → os.Setenv
    Load()         // 2. Set viper defaults, read config.toml, enable AutomaticEnv
    EnsureWarpEnv() // 3. Special handling for Warp paths
    return nil
}
```

**Configuration Hierarchy** (highest to lowest priority):

        1. ENV vars (runtime)           ← Highest (developer/CI override)
        2. .env.local (gitignored)      ← Machine-specific
        3. config.toml (committed)      ← Project settings
        4. .env (committed)             ← Development defaults
        5. viper.SetDefault() in code   ← Lowest (fallback)

------------------------------------------------------------------------

# ## Real Example: Redis Connection

**BEFORE (❌ Fragile):**

``` go
// Scattered across 10+ files:
host := os.Getenv("REDIS_HOST")
if host == "" {
    host = "localhost"  // Default duplicated everywhere
}
port := os.Getenv("REDIS_PORT")
if port == "" {
    port = "6379"
}
pw := os.Getenv("REDIS_PASSWORD")  // No fallback, can be empty

addr := host + ":" + port  // Manual construction
```

**AFTER (✅ Robust):**

``` go
// pkg/config/config.go has RedisAddr() helper:
addr := config.RedisAddr()  // Returns "localhost:6379" with all rules applied
pw := config.RedisPassword()  // Checks viper, respects hierarchy

// Or direct viper access:
host := viper.GetString("REDIS_HOST")  // Default "localhost" from Load()
port := viper.GetInt("REDIS_PORT")     // Default 6379 from Load()
```

**What happens:**

``` bash
# No .env file, no env vars:
$ ./fluxibri up
# Uses: localhost:6379 (defaults from viper.SetDefault)

# With .env file:
$ cat .env
REDIS_HOST=redis.local
REDIS_PORT=6380

$ ./fluxibri up
# Uses: redis.local:6380 (from .env)

# With .env.local override:
$ cat .env.local
REDIS_PORT=16379

$ ./fluxibri up
# Uses: redis.local:16379 (HOST from .env, PORT from .env.local)
```

# # Configuration Inventory (2025-10-20)

  -------------------------------------------------------------------------------------------------------------------------
  Domain          Default Location (Tracked)      Local Override      Representative Keys                Notes
  --------------- ------------------------------- ------------------- ---------------------------------- ------------------
  Build &         `.env` (`MAKE_JOBS`,            `.env.local` for    `MAKE_JOBS`,                       Defaults commit to
  Toolchain       `CMAKE_BUILD_PARALLEL_LEVEL`,   hardware-specific   `CMAKE_BUILD_PARALLEL_LEVEL`,      repo for
                  `DOCKER_BUILDKIT`)              limits              `DOCKER_BUILDKIT`,                 reproducibility;
                                                                      `COMPOSE_DOCKER_CLI_BUILD`         developers
                                                                                                         throttle locally
                                                                                                         when needed.

  Model Assets    `.env` (paths/repos),           `.env.local` for    `MODEL_CACHE`, `*_MODEL_PATH`,     Keep canonical
                  `pkg/config/config.go` defaults alternative caches  `*_MODEL_REPO`                     cache layout in
                                                                                                         git to support
                                                                                                         Quickstart; only
                                                                                                         adjust absolute
                                                                                                         paths locally.

  Runtime         `.env` for host addresses,      `.env.local` when   `ORCHESTRATOR_ADDR`,               Host defaults stay
  Services        `deploy/compose/**` for         ports conflict      `RETRIEVER_ADDR`,                  on `localhost`;
                  container overrides                                 `LATENT_REASONER_ADDR`,            Docker compose
                                                                      `PROM_PORT`                        overrides inject
                                                                                                         service names.

  Observability & `.env`                          `.env.local` to     `LOG_LEVEL`, `LOG_TOKEN_STREAM`,   Shared defaults
  Logging                                         reduce noise        `ENABLE_PPROF`                     keep verbose logs
                                                                                                         during
                                                                                                         development; quiet
                                                                                                         modes are opt-in
                                                                                                         locally.

  Feature Flags & `config.toml` (structured       `.env.local` for    `LATENT_REASONER_ENABLED`,         Track flag
  Experimental    defaults) once promoted;        opt-in trials       `WEB_RESEARCH_ENABLED`,            lifecycle in docs;
  Toggles         interim values in `.env`                            `ENABLE_BACKCHANNEL`               move mature
                                                                                                         features into
                                                                                                         structured config.

  External        `.env.example` with commented   `.env.local` (never `SEARXNG_ENDPOINT`, `HF_TOKEN`,    Populate sensitive
  Integrations    templates                       committed)          `WEB_RESEARCH_PROVIDER_PRIORITY`   tokens only
                                                                                                         locally; rotate
                                                                                                         via future secrets
                                                                                                         backend when
                                                                                                         network policy
                                                                                                         changes.

  Registry &      `.env`, `pkg/config/config.go`  `.env.local` for    `REGISTRY`, `TAG`,                 Defaults point to
  Packaging       helpers                         experimental        `KO_DOCKER_REPO`                   local registry to
                                                  registries                                             avoid accidental
                                                                                                         pushes; overriding
                                                                                                         requires explicit
                                                                                                         local intent.

  Energy &        `.env` for shared research      `.env.local`        `ENG_*`, `POWER_BUDGET`,           Repo values mirror
  Scheduler       defaults                        (site-specific      `ENERGY_MODE`                      current study
  Tuning                                          data)                                                  baselines; site
                                                                                                         telemetry lives
                                                                                                         outside git until
                                                                                                         datasets
                                                                                                         stabilise.
  -------------------------------------------------------------------------------------------------------------------------

# ## Audit Approach

1.  Enumerate variables from `pkg/config/config.go` default setters,
    committed `.env`, and `config.toml` (when present).
2.  Categorise each key by sensitivity and scope (team default vs. local
    override) using the table above as seed taxonomy.
3.  Document ownership and rotation policy per group in
    `docs/2_how-to/guides/Config_Pattern_Comparison.md` before
    promoting code changes.

# # Placement Rules (2025-10-20 refresh)

-   Configuration continues to follow the 12-Factor App guideline: keep
    deploy-time config in the environment while shipping sensible
    defaults in code so services boot reliably everywhere.
    citeturn5search9
-   Viper defaults now cover behavior-critical knobs (timeouts, worker
    queues, logging) to provide type-safe fallbacks even when `.env` is
    missing, mirroring best-practice guidance from modern Go
    configuration playbooks. citeturn8search0
-   Shared onboarding values (model caches, registry endpoints) stay in
    `.env` to document the canonical shape of the environment template,
    echoing platform guidance on versioned configuration profiles.
    citeturn6search0
-   Workstation-specific or sensitive overrides move to `.env.local`,
    aligning with environment-layering recommendations for keeping
    secrets and machine state out of version control.
    citeturn2search5
-   Detailed key-by-key placement recommendations live in
    `docs/7_archive/analysis/Config_Defaults_Proposal_2025-10-20.md` and
    should be consulted before trimming `.env`.

``` bash
# With environment variable override:
$ REDIS_HOST=prod.redis.com ./fluxibri up
# Uses: prod.redis.com:16379 (HOST from ENV, PORT from .env.local)
```

**Precedence guarantees:** - ENV var **always wins** (for CI/runtime
override) - `.env.local` **overrides** `.env` (for local dev machine) -
Defaults **never block** user config

------------------------------------------------------------------------

# ## Test Pattern Comparison

**BEFORE (❌ NO_DOTENV workaround):**

``` go
func TestSomething(t *testing.T) {
    // ❌ Global workaround to prevent .env pollution
    t.Setenv("NO_DOTENV", "1")

    // ❌ Manual env setting
    t.Setenv("REDIS_PORT", "6379")

    // ❌ Still uses os.Getenv (no viper)
    port := os.Getenv("REDIS_PORT")  // String "6379"

    // ❌ Manual parsing
    portInt, _ := strconv.Atoi(port)
}
```

**AFTER (✅ Clean isolation):**

``` go
func TestSomething(t *testing.T) {
    // ✅ Reset viper state for clean test
    viper.Reset()
    defer viper.Reset()

    // ✅ Set defaults for test
    viper.SetDefault("REDIS_PORT", 6379)

    // ✅ Set test-specific value
    t.Setenv("REDIS_PORT", "6379")
    viper.AutomaticEnv()  // Re-enable env reading

    // ✅ Type-safe access
    port := viper.GetInt("REDIS_PORT")  // int 6379

    // No parsing, no string conversions, no NO_DOTENV hack
}
```

------------------------------------------------------------------------

# ## Migration Checklist

\*\*For each service binary (cmd/\*/main.go):\*\* - \[ \] Remove
`import "github.com/joho/godotenv"` - \[ \] Add early `config.LoadAll()`
call in main() - \[ \] Replace `os.Getenv(key)` with
`viper.GetString(key)` - \[ \] Use `viper.GetInt()`, `viper.GetBool()`
for typed access - \[ \] Remove manual default fallbacks (they're in
config.Load())

\*\*For libraries (pkg/\*):\*\* - \[ \] Replace `os.Getenv()` with
`viper.GetString()` or config helpers - \[ \] Use
`config.GetStringWithFallback()` for explicit fallback - \[ \]
Exception: System vars (HOME, PATH, USER) can use `os.Getenv()`

**For tests:** - \[ \] Remove `t.Setenv("NO_DOTENV", "1")` - \[ \] Add
`viper.Reset()` at test start - \[ \] Use `viper.SetDefault()` for test
values - \[ \] Call `viper.AutomaticEnv()` after t.Setenv()

------------------------------------------------------------------------

# ## Quick Win: Single File Demo

**Test the pattern now** without migrating everything:

``` bash
# Create simple test program
cat > test_config.go <<'EOF'
package main

import (
    "fmt"
    "github.com/mfahsold/fluxibri_core/pkg/config"
    "github.com/spf13/viper"
)

func main() {
    // Load all config
    if err := config.LoadAll(); err != nil {
        panic(err)
    }

    // Test typed access
    fmt.Println("REDIS_HOST:", viper.GetString("REDIS_HOST"))
    fmt.Println("REDIS_PORT:", viper.GetInt("REDIS_PORT"))
    fmt.Println("WEB_RESEARCH_ENABLED:", viper.GetBool("WEB_RESEARCH_ENABLED"))

    // Test helpers
    timeout := config.GetDurationWithFallback("JOB_TIMEOUT", 60*time.Second)
    fmt.Println("JOB_TIMEOUT:", timeout)
}
EOF

go run test_config.go
# Output shows config hierarchy working correctly
```

------------------------------------------------------------------------

# ## Summary

**What we gain:** - ✅ **Single source of truth**: All defaults in
config.Load() - ✅ **Type safety**: viper.GetInt() returns int, not
string - ✅ **Predictable precedence**: ENV \> .env.local \> config.toml
\> .env \> defaults - ✅ **Clean tests**: No NO_DOTENV hacks - ✅
**Consistent**: Same pattern everywhere

**What we remove:** - ❌ Direct `godotenv.Load()` calls - ❌ Manual
default fallbacks scattered everywhere - ❌ String→int/bool parsing
boilerplate - ❌ NO_DOTENV test workaround - ❌ Inconsistent env var
access

**Migration effort:** - Phase 1: Core infrastructure ✅ **DONE**
(helpers created, tested) - Phase 2: Update docs (AGENTS.md) -
**Next** - Phase 3: Migrate main.go - **After docs** - Phase 4:
Systematic codebase migration - **Gradual**

# ## Quick Win: Decode into structs

``` bash
cat > bind_demo.go <<'EOF'
package main

import (
    "fmt"

    "github.com/mfahsold/fluxibri_core/pkg/config"
    "github.com/spf13/viper"
)

type workerConfig struct {
    Threads int    `mapstructure:"threads"`
    Queue   string `mapstructure:"queue"`
}

func (c workerConfig) Validate() error {
    if c.Threads <= 0 {
        return fmt.Errorf("threads must be > 0")
    }
    if c.Queue == "" {
        return fmt.Errorf("queue must be set")
    }
    return nil
}

func main() {
    viper.Set("worker.threads", 4)
    viper.Set("worker.queue", "jobs.voice")

    var cfg workerConfig
    if err := config.Bind("worker", &cfg); err != nil {
        panic(err)
    }
    if err := cfg.Validate(); err != nil {
        panic(err)
    }
    fmt.Printf("worker: %+v\n", cfg)
}

# ## Quick Win: Decode into structs

```bash
cat > bind_demo.go <<'EOC'
package main

import (
    "fmt"

    "github.com/mfahsold/fluxibri_core/pkg/config"
    "github.com/spf13/viper"
)

type workerConfig struct {
    Threads int    `mapstructure:"threads"`
    Queue   string `mapstructure:"queue"`
}

func (c workerConfig) Validate() error {
    if c.Threads <= 0 {
        return fmt.Errorf("threads must be > 0")
    }
    if c.Queue == "" {
        return fmt.Errorf("queue must be set")
    }
    return nil
}

func main() {
    viper.Set("worker.threads", 4)
    viper.Set("worker.queue", "jobs.voice")

    var cfg workerConfig
    if err := config.Bind("worker", &cfg); err != nil {
        panic(err)
    }
    if err := cfg.Validate(); err != nil {
        panic(err)
    }
    fmt.Printf("worker: %+v\n", cfg)
}
EOC

go run bind_demo.go
rm bind_demo.go
```
