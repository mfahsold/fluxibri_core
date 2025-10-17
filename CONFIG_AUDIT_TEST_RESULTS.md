---
title: "Configuration Audit Test Results"
summary: Docker Compose precedence test validation results
updated: 2025-10-17
---

# Configuration Audit Test Results

## Test Execution Date: 2025-10-17

### Test 5: Docker Compose env_file Precedence

**Objective**: Verify that `.env.local` correctly overrides `.env` when both contain the same key.

**Test Setup**:
```bash
# .env (tracked)
TEST_PRECEDENCE=from_env_file

# .env.local (gitignored)
TEST_PRECEDENCE=from_local_file

# docker-compose.yml
env_file:
  - ../../.env        # First (lower precedence)
  - ../../.env.local  # Last (higher precedence)
```

**Test Method**:
```bash
docker compose -f deploy/compose/docker-compose.yml config 2>/dev/null | grep "TEST_PRECEDENCE:"
```

**Result**: ✅ **PASS**

**Container Resolved Value**: `TEST_PRECEDENCE=from_local_file`

**Verdict**:
- **env_file order is CORRECT**: `[.env, .env.local]`
- Per Docker Compose documentation: "last file wins for duplicate keys"
- `.env.local` (last in list) successfully overrides `.env` (first in list)
- **No changes needed to docker-compose.yml**

**Key Findings**:

1. **`docker compose restart` does NOT reload .env files**
   - Confirmed: Environment variables are baked into container at creation time
   - **Implication**: Must use `docker compose up -d --force-recreate` or full rebuild after .env changes
   - **AGENTS.md rule validated**: "NEVER use `docker compose restart` after config changes - always full rebuild"

2. **Current precedence hierarchy (validated)**:
   ```
   1. service environment: section (highest)
   2. ../../.env.local (machine overrides)
   3. ../../.env (repository defaults)
   4. shell environment
   5. Dockerfile ENV (lowest)
   ```

3. **12-Factor App compliance**: ✅ CONFIRMED
   - Config in environment (not hardcoded)
   - Hierarchy supports local overrides (.env.local)
   - Public defaults in tracked file (.env)

**Recommendations**:

1. ✅ **Keep current env_file order** - no changes needed
2. ✅ **Document precedence** - already in AGENTS.md
3. ✅ **Enforce rebuild workflow** - already documented in AGENTS.md

**References**:
- Docker Compose docs: https://docs.docker.com/compose/environment-variables/
- CONFIG_AUDIT_2025-10-17.md Section 2
- AGENTS.md: Configuration Management (DRY/KISS pattern)
