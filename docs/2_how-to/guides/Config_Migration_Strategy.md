---
title: "# Config Migration Strategy"
updated: 2026-01-09
---

# # Config Migration Strategy

# ## Current State (Before Migration)

**What Works:** - ✅ `config.LoadAll()` exists and is robust - Loads
`.env` via `LoadEnv()` - Initializes Viper defaults via `Load()` -
Handles `.env.local` overlay - Supports `config.toml` for persistent
settings - Enables `viper.AutomaticEnv()` for env var precedence

**Problems:** - ❌ Inconsistent usage: some places call
`config.LoadAll()`, others use `godotenv.Load()` directly - ❌ Mix of
`os.Getenv()` and `viper.GetString()` across codebase - ❌ Test
workaround `NO_DOTENV` scattered in 20+ test files - ❌
`cmd/fluxibri/main.go` imports `godotenv` directly instead of using
`config.LoadAll()` - ❌ No typed accessors (GetInt, GetBool) - manual
string parsing everywhere

# ## Viper Best Practices

**Configuration Hierarchy (highest to lowest precedence):** 1.
Environment variables (runtime, highest priority) 2. `.env.local`
(machine-specific overrides, gitignored) 3. `config.toml`
(project-specific persistent config, committed) 4. `.env` (development
defaults, committed) 5. `viper.SetDefault()` (code defaults, lowest
priority)

**Access Pattern:**

``` go
// ✅ GOOD: Always use Viper
port := viper.GetInt("REDIS_PORT")
host := viper.GetString("REDIS_HOST")
enabled := viper.GetBool("WEB_RESEARCH_ENABLED")

// ❌ BAD: Direct os.Getenv bypasses Viper
port := os.Getenv("REDIS_PORT")  // Loses defaults, type safety
# Find all os.Getenv usage
rg 'os\\.Getenv\\("(\\w+)"\)' --type go -g '!vendor' -g '!third_party'

# Semi-automated replacement (review each!)
sd 'os\\.Getenv\\("(\\w+)"\)' 'viper.GetString("$1")' file.go
```

# ## Phase 3: Structured Binding & Validation (Week 3)

-   Introduce `config.Bind(prefix, target)` so packages can decode
    namespaced settings into typed structs. This unlocks validation via
    methods such as `Validate()` or `go-playground/validator` without
    sprinkling manual parsing code. See `pkg/config/bind.go` and the
    accompanying tests for the reference implementation.

-   Update new binaries to bind their configuration into structs before
    use. Example:

    ``` go
    type WorkerConfig struct {
        Threads int    `mapstructure:"threads"`
        Queue   string `mapstructure:"queue"`
    }

    var cfg WorkerConfig
    if err := config.Bind("worker", &cfg); err != nil {
        return err
    }
    if err := cfg.Validate(); err != nil {
        return err
    }
    ```

-   Document the pattern in `Environment.md` and encourage unit tests
    that cover validation errors.

# ## Future Phase: Secrets Integration (post-MVP)

We do not manage production secrets yet, but the architecture is ready
for it. Next steps once a secrets manager is chosen (Vault, AWS Secrets
Manager, etc.):

1.  Extend `config.LoadAll()` with an optional secrets fetch step that
    overrides Viper settings (Secrets → env → `.env.local` → `.env` →
    defaults).
2.  Ensure services refresh secrets periodically (`config.LoadAll()`
    already supports re-entry) and expose health/readiness checks that
    validate required keys.
3.  Mask secret-backed values in diagnostics
    (`fluxibri env-info --json`, log lines, panic output).
4.  Publish runbooks describing rotation cadence, auditing, and incident
    response based on the Google SRE Workbook (2020) recommendations.

**Initialization Pattern:**

``` go
// ✅ GOOD: Single initialization point
func main() {
    if err := config.LoadAll(); err != nil {
        log.Fatal(err)
    }
    // Now all config is loaded, defaults set, env vars precedence applied
    port := viper.GetInt("REDIS_PORT")  // Works reliably
}

// ❌ BAD: Manual godotenv
func main() {
    godotenv.Load()  // Incomplete, no defaults, no Viper setup
    port := os.Getenv("REDIS_PORT")  // String, no fallback
}
```

# ## Migration Plan

# ### Phase 1: Core Infrastructure (Week 1)

**1.1: Add Typed Helpers** (`pkg/config/helpers.go`)

``` go
// GetStringWithFallback returns viper value or fallback if empty
func GetStringWithFallback(key, fallback string) string {
    if v := viper.GetString(key); v != "" {
        return v
    }
    return fallback
}

// MustGetString returns value or panics if empty (for critical config)
func MustGetString(key string) string {
    if v := viper.GetString(key); v != "" {
        return v
    }
    panic(fmt.Sprintf("%s is required but not set", key))
}
```

**1.2: Migrate `cmd/fluxibri/main.go`** - Remove
`import "github.com/joho/godotenv"` - Replace manual `.env` loading with
early `config.LoadAll()` - Change all `os.Getenv()` to
`viper.GetString()`

**1.3: Document Pattern** (update `AGENTS.md`, `README.md`)

``` md
# # Environment Configuration

**Always use Viper for config access:**
- Call `config.LoadAll()` once at program start
- Use `viper.GetString()`, `viper.GetInt()`, `viper.GetBool()` for access
- Never call `godotenv.Load()` or `os.Getenv()` directly

**Precedence:** ENV vars > `.env.local` > `config.toml` > `.env` > defaults
```

# ### Phase 2: Test Infrastructure (Week 2)

**2.1: Replace `NO_DOTENV` Workaround**

``` go
// ❌ OLD: Global workaround
t.Setenv("NO_DOTENV", "1")

// ✅ NEW: Proper test isolation
func TestSomething(t *testing.T) {
    viper.Reset()  // Clear state
    t.Setenv("REDIS_PORT", "6379")  // Set test values
    viper.AutomaticEnv()  // Re-enable env reading

    port := viper.GetInt("REDIS_PORT")  // Reliable
}
```

**2.2: Create Test Helper** (`testhelpers/config.go`)

``` go
// WithCleanConfig runs test with isolated Viper state
func WithCleanConfig(t *testing.T, envVars map[string]string, fn func()) {
    t.Helper()
    viper.Reset()
    defer viper.Reset()

    for k, v := range envVars {
        t.Setenv(k, v)
    }
    viper.AutomaticEnv()
    fn()
}
```

**2.3: Migrate Tests Systematically** - Priority: `tests/*_test.go`
files with `NO_DOTENV` - Remove `NO_DOTENV` checks - Use `viper.Reset()`
for isolation - Validate with `make test-quick`

# ### Phase 3: Codebase Migration (Week 3-4)

**3.1: High-Impact Files** (50+ `os.Getenv` calls each) -
`cmd/fluxibri/main.go` - `cmd/fluxibri/install_stack.go` -
`pkg/llm_service/service.go`

**3.2: Service Binaries** (`cmd/*/main.go`) -
`cmd/orchestrator/main.go` - `cmd/retriever/main.go` -
`cmd/latentreasoner/latentreasoner.go` - `cmd/energy_manager/main.go` -
Workers: `cmd/worker_*/main.go`

**3.3: Library Packages** (`pkg/*`) - Search pattern:
`grep -r "os\.Getenv" pkg/` - Replace with `viper.GetString()` or config
helpers - Verify no regressions with unit tests

**Migration Script:**

``` bash
# Find all os.Getenv usage
rg 'os\.Getenv\("(\w+)"\)' --type go -g '!vendor' -g '!third_party'

# Semi-automated replacement (review each!)
sd 'os\.Getenv\("(\w+)"\)' 'viper.GetString("$1")' file.go
```

# ## Testing Strategy

**Unit Tests:**

``` bash
make test-quick  # Fast, no CGO
make test        # Full suite with llama.cpp
```

**Integration Tests:**

``` bash
./scripts/quickstart.sh --force-build --prebuild-all
./fluxibri up --quick
./fluxibri ask "test config loading"
```

**Smoke Tests:**

``` bash
# Verify all env vars resolve
./fluxibri env export | grep REDIS_PORT
./fluxibri env export | grep WEB_RESEARCH_ENABLED

# Check docker compose stack
docker compose -f deploy/compose/docker-compose.yml config
docker compose -f deploy/compose/docker-compose.yml up -d
docker compose logs orchestrator | grep -i config
```

# ## Rollback Plan

If migration breaks production: 1. Revert commits:
`git revert <migration-commit-range>` 2. Old pattern still works:
`os.Getenv()` reads process env 3. `LoadAll()` is additive - doesn't
break existing code 4. Tests validate each phase before proceeding

# ## Success Criteria

-   ✅ Zero direct `godotenv.Load()` calls outside `pkg/config`
-   ✅ \<10 remaining `os.Getenv()` calls (only for stdlib/system vars
    like `HOME`, `PATH`)
-   ✅ No `NO_DOTENV` in test files
-   ✅ All services start successfully with `./fluxibri up`
-   ✅ Full test suite passes (`make test`)
-   ✅ `AGENTS.md` documents new pattern

# ## Timeline

-   **Week 1:** Core infrastructure (helpers, main.go, docs)
-   **Week 2:** Test infrastructure (remove NO_DOTENV)
-   **Week 3-4:** Systematic codebase migration
-   **Week 5:** Validation, smoke tests, documentation updates

# ## References

-   Viper documentation: https://github.com/spf13/viper
-   Existing implementation: `pkg/config/env.go:636` (`LoadAll()`)
-   Config tests: `pkg/config/load_all_test.go`
