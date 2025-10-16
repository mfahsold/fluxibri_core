---
title: "Environment Files DRY/KISS Refactoring"
summary: "Consolidate 7 .env files down to 2 (+ 1 template) for true single source of truth"
date: 2025-10-16
category: refactoring
---

# Environment Files DRY/KISS Refactoring

## Problem Statement

**Current State**: 7 .env files with massive duplication (1510 total lines)
```
/.env                      457 lines  (gitignored, production defaults)
/.env.local                151 lines  (gitignored, local overrides)
/.env.example              403 lines  (tracked, template)
/.envrc                      1 line   (tracked, direnv)
/deploy/compose/.env       140 lines  (DUPLICATE - unnecessary)
/deploy/compose/.env.local 140 lines  (DUPLICATE - unnecessary)
/deploy/compose/.env.runtime 218 lines (generated - should be gitignored)
/cmd/fluxibri/.env.local     1 line   (WRONG LOCATION)
```

**Issues**:
1. **Not DRY**: Timeout values duplicated across 3 files (`/.env.local`, `/deploy/compose/.env`, `/docker-compose.yml`)
2. **Configuration Drift**: Changes to `.env.local` don't propagate unless `quickstart.sh` runs
3. **Confusion**: Developers don't know which file to edit
4. **Maintenance Burden**: Must update multiple files for single config change
5. **Violates Documented Pattern**: `docs/technical/guides/Environment.md` says single hierarchy, but we have forks

## Root Cause

`scripts/quickstart/prepare.sh` contains this function:
```bash
sync_env_local_to_compose() {
  # Docker Compose doesn't follow symlinks for .env files, so we must copy
  # Docker Compose also only reads ".env" by default, not ".env.local"
  cp "$env_local" "$compose_env"
  cp "$env_local" "$compose_env_local"
}
```

**This is based on FALSE ASSUMPTIONS**:
1. Docker Compose **DOES** read files listed in `env_file:` directive (including `.env.local`)
2. `docker-compose.yml` already uses `env_file: - ../../.env.local` (relative path works fine)
3. The copying creates stale duplicates that drift from source

## DRY/KISS Solution

### Architecture

**Single Source of Truth Hierarchy** (per `docs/technical/guides/Environment.md`):

1. **`viper.SetDefault()` in `pkg/config/config.go`** - Code defaults
2. **`/.env`** - Production defaults (gitignored, created from `.env.example`)
3. **`/.env.local`** - Local overrides (gitignored, optional)
4. **Process env vars** - Runtime/CI overrides
5. **`config.toml`** - Optional structured config (not used currently)

### Files to KEEP

| File | Status | Purpose | Lines |
|------|--------|---------|-------|
| `/.env` | Gitignored | Production defaults | ~457 |
| `/.env.local` | Gitignored | Local dev overrides | ~151 |
| `/.env.example` | Tracked | Template for new devs | ~403 |
| `/.envrc` | Tracked | direnv auto-loading | 1 |
| **TOTAL** | | | **~1012** |

### Files to DELETE

| File | Reason | Current Size |
|------|--------|--------------|
| `/deploy/compose/.env` | Duplicate of `/.env` (docker-compose reads from root) | 140 lines |
| `/deploy/compose/.env.local` | Duplicate of `/.env.local` (docker-compose reads from root) | 140 lines |
| `/deploy/compose/.env.runtime` | Generated file, should be in .gitignore | 218 lines |
| `/cmd/fluxibri/.env.local` | Wrong location, not loaded by config system | 1 line |
| **SAVINGS** | | **-499 lines** |

### Code Changes Required

#### 1. Update `.gitignore`
```diff
 .env.local
+deploy/compose/.env
+deploy/compose/.env.local
+deploy/compose/.env.runtime
```

#### 2. Remove `sync_env_local_to_compose()` from `scripts/quickstart/prepare.sh`

**Current (lines 271-294)**:
```bash
sync_env_local_to_compose() {
  local repo_root env_local compose_env compose_env_local
  repo_root="$(cd "$(dirname "$BASH_SOURCE")/../.." && pwd)"
  env_local="$repo_root/.env.local"
  compose_env="$repo_root/deploy/compose/.env"
  compose_env_local="$repo_root/deploy/compose/.env.local"
  
  if [[ ! -f "$env_local" ]]; then
    flux_log_warn ".env.local not found in repo root - skipping compose sync"
    return 0
  fi
  
  # Remove symlink if it exists (Docker Compose ignores symlinks)
  if [[ -L "$compose_env_local" ]]; then
    rm -f "$compose_env_local"
    flux_log_info "Removed symlink at deploy/compose/.env.local"
  fi
  
  # Copy .env.local to both .env and .env.local in deploy/compose/
  cp "$env_local" "$compose_env"
  cp "$env_local" "$compose_env_local"
  flux_log_info "Synced .env.local to deploy/compose/.env"
}
```

**Replacement**:
```bash
# REMOVED: Docker Compose reads .env and .env.local directly from repository root
# via env_file: directives in docker-compose.yml. No copying needed.
```

#### 3. Verify `docker-compose.yml` is correct (already is!)

```yaml
x-service-defaults: &fluxibri-service
  env_file:
    - ../../.env        # Reads from repo root
    - ../../.env.local  # Reads from repo root (when exists)
  restart: unless-stopped
```

✅ **No changes needed** - already correct!

#### 4. Remove call to `sync_env_local_to_compose()` in prepare.sh

**Current (line ~299)**:
```bash
ensure_docker_tag
ensure_docker_registry
ensure_model_cache_absolute
sync_env_local_to_compose  # <-- DELETE THIS LINE
```

**Replacement**:
```bash
ensure_docker_tag
ensure_docker_registry
ensure_model_cache_absolute
# sync_env_local_to_compose removed - docker-compose reads from repo root directly
```

### Validation Steps

1. **Delete duplicate files**:
   ```bash
   rm -f deploy/compose/.env deploy/compose/.env.local deploy/compose/.env.runtime
   rm -f cmd/fluxibri/.env.local
   ```

2. **Restart stack**:
   ```bash
   docker compose -p compose restart
   ```

3. **Verify environment variables**:
   ```bash
   docker exec compose-orchestrator-1 env | grep "COMPLEXITY_SIMPLE_TIMEOUT_SEC"
   # Should show: COMPLEXITY_SIMPLE_TIMEOUT_SEC=30 (from /.env)
   ```

4. **Test query**:
   ```bash
   ./fluxibri ask "What is 5 + 5?"
   # Should complete in ~5s with 30s timeout
   ```

### Benefits

1. **True DRY**: Single source of truth for each config value
2. **No Drift**: Changes to `.env` or `.env.local` apply immediately on restart
3. **Clear Hierarchy**: Matches documented pattern in `Environment.md`
4. **Simpler Mental Model**: Developers edit root `.env.local`, changes auto-apply
5. **Faster Quickstart**: No file copying step
6. **Fewer Bugs**: No stale duplicate files

### Migration Path

**For Developers**:
1. Copy any custom values from `deploy/compose/.env.local` → `/.env.local`
2. Delete `deploy/compose/.env*` files
3. Run `./scripts/quickstart.sh --prepare-only` to verify
4. Restart stack: `./fluxibri up --quick`

**For CI/CD**:
- No changes needed (already uses env vars or root `.env`)

### Compliance with AGENTS.md

This refactoring aligns with:

> **Configuration (MANDATORY Viper pattern)**:
> - **Init**: `config.LoadAll()` once in `main()`.
> - **Access**: `viper.GetString()`, `viper.GetInt()`, etc.
> - **Hierarchy**: ENV vars > `.env.local` > `config.toml` > `.env` > defaults.

The hierarchy is now enforced by:
1. Docker Compose `env_file:` reads root `.env` and `.env.local`
2. Viper loads the same files in Go code
3. No intermediate copying or forking

### Testing Checklist

- [ ] Delete duplicate .env files
- [ ] Update .gitignore
- [ ] Remove sync function from prepare.sh
- [ ] Restart orchestrator: `docker compose restart orchestrator`
- [ ] Verify timeout: `docker exec compose-orchestrator-1 env | grep COMPLEXITY`
- [ ] Test simple query: `./fluxibri ask "test"`
- [ ] Verify no errors in orchestrator logs
- [ ] Update CHANGELOG.md with this refactoring
- [ ] Update Environment.md to clarify NO duplicates needed

## References

- **Pattern**: `docs/technical/guides/Environment.md` (configuration precedence)
- **Docker Compose**: https://docs.docker.com/compose/environment-variables/#the-env_file-attribute
- **DRY Principle**: Don't Repeat Yourself - single source of truth
- **KISS Principle**: Keep It Simple, Stupid - fewest files needed
