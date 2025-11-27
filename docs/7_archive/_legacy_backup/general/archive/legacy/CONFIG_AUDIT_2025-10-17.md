# Environment Configuration Audit

# # Executive Summary

This audit reviews Fluxibri's environment configuration against: -
**12-Factor App** methodology (Config III) - **Docker Compose**
environment variable best practices - **Viper** configuration library
patterns - **Security** best practices (secret management, gitignore
coverage)

# # 1. Configuration Hierarchy ✅ COMPLIANT

# ## Current Implementation (Correct)

    Highest Precedence
    ↓
        1. Process ENV vars (runtime, CI/CD)
        2. .env.local (machine-specific, gitignored)
        3. .env (repository defaults, tracked)
        4. viper.SetDefault() (code defaults in pkg/config/config.go)
    ↓
    Lowest Precedence

# ## 12-Factor Compliance

✅ **PASS**: Environment variables are the primary config source ✅
**PASS**: Config is strictly separated from code ✅ **PASS**: No
hardcoded secrets or credentials in tracked files ✅ **PASS**: Granular
controls (not grouped as "environments")

# ## Viper Implementation (pkg/config/config.go)

``` go
// Load order (lines 150-300):
1. viper.SetDefault()      // Code defaults
2. viper.ReadInConfig()    // config.toml (if exists)
3. godotenv.Load(".env")   // Repository defaults
4. godotenv.Overload(".env.local")  // Machine overrides
5. viper.AutomaticEnv()    // Process environment
```

**Status**: ✅ **CORRECT** - Matches 12-Factor precedence

# # 2. Docker Compose env_file Precedence ⚠️ NEEDS VERIFICATION

# ## Current Implementation (deploy/compose/docker-compose.yml)

``` yaml
x-service-defaults: &fluxibri-service
  env_file:
    - ../../.env
    - ../../.env.local

x-container-env: &container-env
  REDIS_URL: "redis://redis:6379/0"  # Container override

services:
  worker_micro:
    <<: *fluxibri-service
    environment:
      <<: *container-env
      NODE_IP: "127.0.0.1"
```

# ## Docker Compose Precedence (Official Docs)

    Highest Precedence
    ↓
        1. service environment: (explicit key-value)
        2. service env_file: (last file wins)
        3. Compose file-level environment:
        4. Shell environment variables
        5. Dockerfile ENV directives
    ↓
    Lowest Precedence

# ## ⚠️ **CRITICAL FINDING**: env_file Order May Be Wrong

**Current**: `.env` then `.env.local` **Expected**: `.env.local` should
**override** `.env`

**Docker Compose behavior**: Last env_file wins for duplicate keys

**Test Required**:

``` bash
# Create conflicting values
echo "TEST_VAR=from_env" >> .env
echo "TEST_VAR=from_local" >> .env.local

# Start service
docker compose up worker_micro -d

# Check which value wins
docker exec compose-worker_micro-1 env | grep TEST_VAR
```

**Expected Result**: `TEST_VAR=from_local` **If Fails**: Swap env_file
order to `[.env.local, .env]`

# # 3. Sensitive Data Handling ✅ COMPLIANT (with caveats)

# ## Gitignore Coverage (.gitignore lines 231-241)

``` gitignore
# 8. Local environment configuration (never commit secrets)
.env
.env.local

# Deploy/compose generated/duplicate .env files
deploy/compose/.env
deploy/compose/.env.local
deploy/compose/.env.runtime
```

✅ **PASS**: All sensitive env files are gitignored

# ## Secret Distribution Pattern

  Secret Type          Storage Location         Status
  -------------------- ------------------------ -------------
  HF_TOKEN             .env.local (user sets)   ✅ Correct
  REDIS_PASSWORD       .env.local (optional)    ✅ Correct
  BRAVE_API_KEY        .env.local (optional)    ✅ Correct
  TLS_CERT/KEY paths   .env.local (dev only)    ✅ Correct
  Docker TAG           .env (auto-generated)    ⚠️ See note

**⚠️ Docker TAG in .env**: Currently `.env` is **tracked** and contains
`TAG=e052689d`. - **Risk**: Low (TAG is a git hash, not secret) - **Best
Practice Violation**: Tracked `.env` should only have **public
defaults** - **Recommendation**: Move `TAG=` to quickstart.sh →
`.env.local` generation

# ## Current .env Secret Exposure

``` bash
# Audit tracked .env for secrets
grep -E "(TOKEN|PASSWORD|KEY|SECRET)" /home/matthias/fluxibri_core/.env | grep -v "^#"
```

**Result**: ✅ **CLEAN** - No actual secrets in tracked `.env`

# # 4. Config File Sprawl ⚠️ CONSOLIDATION NEEDED

# ## Discovered Config Files

``` bash
find . -name ".env*" -o -name "config.*" -o -name "*.yaml" -o -name "*.toml" | \
  grep -v node_modules | grep -v third_party | head -20
```

**Found**: 1. `/home/matthias/fluxibri_core/.env` ← **ROOT (tracked)**
2. `/home/matthias/fluxibri_core/.env.local` ← **ROOT (gitignored)** 3.
`/home/matthias/fluxibri_core/.env.example` ← Template (tracked) 4.
`/home/matthias/fluxibri_core/.env.local.example` ← Template (tracked)
5. `/home/matthias/fluxibri_core/.env.example.bak` ← **OBSOLETE** 6.
`/home/matthias/fluxibri_core/deploy/compose/.env.runtime` ←
**DUPLICATE?** 7. `/home/matthias/fluxibri_core/config.toml` ← Optional
structured config 8. `/home/matthias/fluxibri_core/infra/nodes.yaml` ←
Worker registry (tracked) 9.
`/home/matthias/fluxibri_core/deploy/config/backends.yaml` ←
Multi-backend config

# ## ⚠️ **ISSUE**: Duplicate .env Files in Subdirectories

**deploy/compose/.env.runtime**: - **Purpose**: Unclear (gitignored, not
referenced in AGENTS.md) - **Risk**: Developers may edit wrong file -
**Recommendation**: **DELETE** or document purpose in AGENTS.md

**Action Required**:

``` bash
# Remove obsolete files
rm -f /home/matthias/fluxibri_core/.env.example.bak
rm -f /home/matthias/fluxibri_core/deploy/compose/.env.runtime

# Update .gitignore to prevent future sprawl
echo "# Prevent config file sprawl" >> .gitignore
echo "**/config.local.*" >> .gitignore
```

# # 5. Container vs Host Configuration Split ✅ DOCUMENTED

# ## Pattern (Correct)

  -------------------------------------------------------------------------
  Variable            .env (host         docker-compose.yml (container
                      default)           override)
  ------------------- ------------------ ----------------------------------
  REDIS_URL           `localhost:6379`   `redis:6379`

  REDIS_HOST          `localhost`        `redis`

  ORCHESTRATOR_ADDR   `localhost:9000`   `orchestrator:9000`

  RETRIEVER_ADDR      `localhost:9001`   `retriever:9001`
  -------------------------------------------------------------------------

# ## .env.local Override (Host CLI)

``` bash
# CRITICAL: Host CLI must override container networking
REDIS_URL=redis://localhost:6379/0
REDIS_HOST=localhost
```

**Status**: ✅ **CORRECT** - Docker Compose `environment:` overrides
`env_file:`

# ## ⚠️ Confusion Risk

Users might wonder: "Why do I need REDIS_URL in .env.local if
docker-compose overrides it?"

**Answer**: Host CLI (./fluxibri ask) reads .env.local directly, NOT
docker-compose.yml

**Documentation Update Needed**: - Add flowchart to
QUICKSTART_FRESH_CLONE.md - Clarify "Host CLI path" vs "Container path"
in .env.example

# # 6. Default Values Coverage ⚠️ PARTIAL

# ## Required Defaults (Must Exist in pkg/config/config.go)

``` go
viper.SetDefault("REDIS_HOST", "localhost")
viper.SetDefault("REDIS_PORT", 6379)
viper.SetDefault("ORCHESTRATOR_GRPC_PORT", 9000)
viper.SetDefault("JOB_TIMEOUT_SEC", 180)
viper.SetDefault("COMPLEXITY_SIMPLE_TIMEOUT_SEC", 30)
viper.SetDefault("COMPLEXITY_MEDIUM_TIMEOUT_SEC", 60)
viper.SetDefault("COMPLEXITY_COMPLEX_TIMEOUT_SEC", 90)
viper.SetDefault("FLUXIBRI_BACKEND", "llama.cpp")
viper.SetDefault("LLAMA_BATCH_SIZE", 2048)
viper.SetDefault("MODEL_CACHE", filepath.Join(os.Getenv("HOME"), "fluxibri-models"))
```

# ## Audit Required

``` bash
# Check if all vars used in code have defaults
grep -r "viper.Get" pkg/ cmd/ | \
  grep -oP 'Get\w+\("\K[^"]+' | \
  sort -u > /tmp/viper_gets.txt

grep -r "SetDefault" pkg/config/config.go | \
  grep -oP 'SetDefault\("\K[^"]+' | \
  sort -u > /tmp/viper_defaults.txt

# Find missing defaults
comm -23 /tmp/viper_gets.txt /tmp/viper_defaults.txt
```

**Action**: Run audit and add missing defaults to config.go

# # 7. Fresh Clone Workflow ✅ DOCUMENTED

# ## Current Process (QUICKSTART_FRESH_CLONE.md)

``` bash
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
cp .env.example .env
nano .env  # Set HF_TOKEN
cp .env.local.example .env.local
nano .env.local  # Choose GPU option
./scripts/quickstart.sh --force-build --prebuild-all
./fluxibri up
```

**Status**: ✅ **COMPLETE** - Well documented

# ## Missing: Automated Testing

**Recommendation**: Add CI job that tests fresh clone:

``` yaml
# .github/workflows/fresh-clone-test.yml
name: Fresh Clone Test
on: [pull_request]
jobs:
  test-fresh-clone:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - name: Copy .env.example
        run: cp .env.example .env
      - name: Set dummy HF_TOKEN
        run: echo "HF_TOKEN=hf_dummy" >> .env
      - name: Verify quickstart --prepare-only
        run: ./scripts/quickstart.sh --prepare-only
```

# # 8. Configuration Change Workflow 📋 NEEDS DOCUMENTATION

# ## Flowchart (To Be Added to AGENTS.md)

    ┌─────────────────────────────────────────────────────────────┐
    │ Where to edit config for different scenarios                │
    └─────────────────────────────────────────────────────────────┘

    SCENARIO: Adding new feature flag
    ├─ Add default: pkg/config/config.go (viper.SetDefault)
    ├─ Document: .env.example (commented example)
    └─ Use: viper.GetBool("FEATURE_FLAG")

    SCENARIO: Machine-specific override (GPU, timeouts)
    ├─ Edit: .env.local (gitignored)
    └─ Example: .env.local.example

    SCENARIO: Container networking override
    ├─ Edit: deploy/compose/docker-compose.yml (service environment:)
    └─ Document: Comment why override needed

    SCENARIO: Production secret (API key, password)
    ├─ Set: Environment variable in deployment (CI/CD, K8s secret)
    ├─ Fallback: .env.local for local dev only
    └─ NEVER: .env (tracked in git)

    SCENARIO: Changing default for all developers
    ├─ Edit: .env (tracked, public defaults)
    ├─ Update: .env.example (sync with .env)
    ├─ Commit: Both files together
    └─ Document: CHANGELOG.md

# ## Action Required

-   Add flowchart to AGENTS.md Section "Integration Specifics"
-   Cross-reference from Config_Pattern_Comparison.md
-   Update QUICKSTART_FRESH_CLONE.md "Next Steps" section

# # 9. Critical Issues Summary

  ----------------------------------------------------------------------
  Issue               Severity                    Action
  ------------------- --------------------------- ----------------------
  Docker Compose      🔴 **HIGH**                 Test precedence, swap
  env_file order                                  if needed

  Missing default     🟡 **MEDIUM**               Audit viper.Get calls,
  values                                          add defaults

  Config file sprawl  🟡 **MEDIUM**               Delete obsolete files,
  (.env.runtime)                                  update .gitignore

  TAG in tracked .env 🟡 **MEDIUM**               Move to .env.local
                                                  generation

  No automated        🟢 **LOW**                  Add CI job for fresh
  fresh-clone test                                clone validation

  Missing config      🟢 **LOW**                  Document in AGENTS.md
  change flowchart                                
  ----------------------------------------------------------------------

# # 10. Recommendations

# ## Immediate (Today)

1.  **Test Docker Compose env_file precedence** (see Section 2)
2.  **Delete obsolete config files** (.env.example.bak, .env.runtime)
3.  **Run default values audit** (see Section 6)

# ## Short-term (This Week)

4.  **Move TAG generation to quickstart.sh** (write to .env.local, not
    .env)
5.  **Add config change flowchart to AGENTS.md** (see Section 8)
6.  **Update .gitignore** to prevent config sprawl

# ## Long-term (Next Sprint)

7.  **Add CI fresh-clone test** (see Section 7)
8.  **Create config validation tool** (./fluxibri config validate)
9.  **Document container vs host paths** (add diagram to QUICKSTART)

# # 11. References

-   12-Factor App Config: https://12factor.net/config
-   Docker Compose env precedence:
    https://docs.docker.com/compose/environment-variables/envvars-precedence/
-   Viper configuration: https://github.com/spf13/viper
-   Fluxibri docs: docs/technical/guides/Config_Pattern_Comparison.md
