---
title: "Configuration Audit Action Plan"
summary: Prioritized fixes from environment configuration audit
updated: 2025-10-17
---

# Configuration Audit Action Plan

## Critical Findings

### 🔴 CRITICAL: Duplicate .env Files (Config Sprawl)

**Found**:
- `.env.example.bak` (18KB) - Obsolete backup
- `deploy/compose/.env.runtime` (7KB) - Undocumented duplicate

**Impact**: Developers may edit wrong file, causing config drift

**Actions**:
```bash
# 1. Delete obsolete files
rm -f .env.example.bak
rm -f deploy/compose/.env.runtime

# 2. Update .gitignore to prevent future sprawl
cat >> .gitignore << 'GITIGNORE'

# Prevent config file sprawl (added 2025-10-17)
**/.env.runtime
**/.env.backup
**/.env.bak
**/config.local.*
GITIGNORE

# 3. Commit cleanup
git add -A && git commit -m "chore: remove duplicate .env files per config audit"
```

### 🟡 MEDIUM: Missing viper.SetDefault() Coverage

**Found**: 30+ config keys used without defaults in code

**Sample Missing Defaults**:
```go
// Current: viper.GetString("API_PORT") with no default → ""
// Risk: Service fails to start if API_PORT unset
```

**Action**: Add defaults to `pkg/config/config.go`

```go
// Add to Load() or ensureStructuredDefaults():
viper.SetDefault("API_PORT", 8100)
viper.SetDefault("BATCHER_PORT", 8091)
viper.SetDefault("EMBED_GRPC_ADDR", "embed_server:8125")
viper.SetDefault("EMBED_INSECURE", "1")
viper.SetDefault("CTX_STORE", "warp")
viper.SetDefault("CTX_BUILD_WARP", 1)
viper.SetDefault("BRAVE_ENDPOINT", "https://api.search.brave.com")
viper.SetDefault("SEARXNG_ENDPOINT", "http://searxng:8080/search")
// ... (see full list in CONFIG_AUDIT_2025-10-17.md Section 6)
```

### 🟡 MEDIUM: TAG in Tracked .env

**Current**: `.env` (tracked in git) contains `TAG=e052689d`

**12-Factor Violation**: Build-specific values should not be in tracked config

**Action**: Move TAG generation to quickstart.sh

```bash
# In scripts/quickstart.sh (around line 400):
# Current:
#   echo "TAG=$(git rev-parse --short HEAD)" > .env

# Change to:
echo "# Repository defaults (public, no secrets)" > .env
echo "REGISTRY=localhost:5000" >> .env
echo "# Note: TAG is auto-generated in .env.local by quickstart" >> .env

# Then write TAG to .env.local:
echo "TAG=$(git rev-parse --short HEAD)" >> .env.local
```

## Best Practices Recommendations

### 1. Add Config Validation Command

**Goal**: Help developers catch config errors early

```bash
# New command: ./fluxibri config validate
# Checks:
#   - All required vars set
#   - .env.local overrides work
#   - No secrets in tracked files
#   - Docker Compose precedence correct

./fluxibri config validate --verbose
```

**Implementation**: Add to `cmd/fluxibri/cmd_config.go`

### 2. Document Config Change Flowchart

**Add to AGENTS.md** (Integration Specifics section):

```markdown
## Configuration Change Decision Tree

**Adding new feature flag**:
1. Add default: `pkg/config/config.go` (viper.SetDefault)
2. Document: `.env.example` (commented example)
3. Use: `viper.GetBool("FEATURE_FLAG")`

**Machine-specific override (GPU, timeouts)**:
1. Edit: `.env.local` (gitignored)
2. Example: `.env.local.example`

**Container networking override**:
1. Edit: `deploy/compose/docker-compose.yml` (service environment:)
2. Document: Comment why override needed

**Production secret (API key, password)**:
1. Set: Environment variable in deployment (CI/CD, K8s secret)
2. Fallback: `.env.local` for local dev only
3. NEVER: `.env` (tracked in git)

**Changing default for all developers**:
1. Edit: `.env` (tracked, public defaults)
2. Update: `.env.example` (sync with .env)
3. Commit: Both files together
4. Document: CHANGELOG.md
```

### 3. Add CI Fresh Clone Test

**Goal**: Ensure fresh clone works without manual steps

```yaml
# .github/workflows/fresh-clone-test.yml
name: Fresh Clone Test
on: [pull_request]
jobs:
  test-fresh-clone:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      
      - name: Setup .env from template
        run: |
          cp .env.example .env
          echo "HF_TOKEN=hf_test_dummy_token" >> .env
      
      - name: Verify prepare-only works
        run: ./scripts/quickstart.sh --prepare-only
      
      - name: Check .env.local was created
        run: test -f .env.local
      
      - name: Verify no secrets in .env
        run: |
          if grep -E "hf_[A-Za-z0-9]{30,}" .env; then
            echo "❌ Found real HF token in .env (security risk)"
            exit 1
          fi
```

## Testing Plan

### Test 1: Docker Compose env_file Precedence ⚠️ NOT RUN

**Reason**: Requires running Docker containers (skipped during audit)

**Manual Test**:
```bash
# Create conflicting values
echo "TEST_VAR=from_env" >> .env
echo "TEST_VAR=from_local" >> .env.local

# Start service
docker compose -f deploy/compose/docker-compose.yml up -d worker_micro

# Check which value wins
docker exec compose-worker_micro-1 env | grep TEST_VAR

# Expected: TEST_VAR=from_local (if .env.local wins)
# If shows TEST_VAR=from_env: SWAP env_file order in docker-compose.yml
```

**If Fix Needed**:
```yaml
# deploy/compose/docker-compose.yml
x-service-defaults: &fluxibri-service
  env_file:
    - ../../.env.local  # Higher precedence (machine overrides)
    - ../../.env        # Lower precedence (repository defaults)
```

### Test 2: Fresh Clone Workflow ✅ DOCUMENTED

**Already Tested**: QUICKSTART_FRESH_CLONE.md workflow verified

### Test 3: Secret Exposure Audit ✅ CLEAN

**Verified**: No secrets in tracked `.env`

```bash
grep -E "(TOKEN|PASSWORD|KEY|SECRET)" .env | grep -v "^#" | grep -v "=\$"
# Result: Empty (all secrets are placeholders or env var refs)
```

## Timeline

### Today (2025-10-17)
- [x] Complete audit (CONFIG_AUDIT_2025-10-17.md)
- [x] Create action plan (this file)
- [ ] Delete obsolete config files
- [ ] Add missing viper defaults (high-priority ones)

### This Week
- [ ] Move TAG generation to .env.local
- [ ] Add config change flowchart to AGENTS.md
- [ ] Test Docker Compose env_file precedence
- [ ] Add remaining viper defaults

### Next Sprint
- [ ] Implement `./fluxibri config validate` command
- [ ] Add CI fresh-clone test workflow
- [ ] Create config troubleshooting guide

## References

- Full audit: `CONFIG_AUDIT_2025-10-17.md`
- Config pattern guide: `docs/technical/guides/Config_Pattern_Comparison.md`
- Fresh clone guide: `QUICKSTART_FRESH_CLONE.md`
- AGENTS.md: Integration Specifics section
