---
title: "Junior Task: Sync Worker TAG with Coordinator Build"
summary: Update scripts/setup_worker_node.sh to sync worker node TAG with coordinator build version
updated: 2025-10-27
assignee: Junior Developer
status: pending
priority: high
estimate: 30 minutes
---

# Junior Task: Sync Worker TAG with Coordinator Build

**Status**: Pending
**Priority**: High
**Estimate**: 30 minutes
**Assignee**: Junior Developer

## Problem Statement

Remote-worker bootstrap still writes `TAG=latest`, which violates the reproducible tagging rule in AGENTS.md and breaks when the registry only hosts commit-hash tags.

## Current Implementation Issues

The worker setup script `scripts/setup_worker_node.sh` currently attempts TAG synchronization but has these problems:

- **No comment trimming**: `grep "^TAG="` doesn't strip trailing `#` comments
- **Poor source tracking**: No indication where the TAG value came from
- **Weak fallback messaging**: Basic warning when using "unknown"

## Why This Matters

- **Reproducible Deployments**: Workers should use exact same images as coordinator
- **AGENTS.md Compliance**: Follows Docker tagging contract (no `:latest` hardcoded)
- **Manifest Not Found Prevention**: Avoids deployment failures when registry lacks `:latest` tag
- **Lockstep Environments**: Ensures all services use identical container versions

## Implementation Steps

### 1. Enhance TAG Retrieval Logic
```bash
# In scripts/setup_worker_node.sh, replace the current TAG retrieval with:
echo "  ├─ Fetching Docker TAG from coordinator..."

# Fetch TAG with proper comment trimming and source tracking
TAG_SSH_OUTPUT=$(ssh "${COORDINATOR_USER}@${COORDINATOR_IP}" "
    # Try .env.local first (highest priority)
    if grep -q '^TAG=' ${COORDINATOR_PATH}/.env.local 2>/dev/null; then
        echo 'SOURCE:.env.local'
        grep '^TAG=' ${COORDINATOR_PATH}/.env.local 2>/dev/null | cut -d'=' -f2 | sed 's/#.*$//' | tr -d '\t '
    # Fallback to .env
    elif grep -q '^TAG=' ${COORDINATOR_PATH}/.env 2>/dev/null; then
        echo 'SOURCE:.env'
        grep '^TAG=' ${COORDINATOR_PATH}/.env 2>/dev/null | cut -d'=' -f2 | sed 's/#.*$//' | tr -d '\t '
    # Last resort: git hash
    elif git --git-dir=${COORDINATOR_PATH}/.git rev-parse --short HEAD &>/dev/null; then
        echo 'SOURCE:git'
        git --git-dir=${COORDINATOR_PATH}/.git rev-parse --short HEAD
    else
        echo 'SOURCE:none'
        echo 'unknown'
    fi
")

# Parse the SSH output
TAG_SOURCE=$(grep "^SOURCE:" <<< "$TAG_SSH_OUTPUT" | cut -d':' -f2)
TAG=$(grep -v "^SOURCE:" <<< "$TAG_SSH_OUTPUT" | head -1 | tr -d '\n\r')
```

### 2. Add Proper Validation and Logging
```bash
# Validate and warn about TAG=latest
if [[ "$TAG" == "latest" ]]; then
    TAG="unknown"  # Never allow latest in workers
    log_warn "❌ Coordinator configured TAG=latest, forcing unknown - update coordinator first!"
elif [[ "$TAG" == "unknown" && "$TAG_SOURCE" == "none" ]]; then
    log_warn "⚠️  No TAG configured on coordinator - using unknown version"
elif [[ -z "$TAG" ]]; then
    TAG="unknown"
    log_warn "⚠️  Failed to retrieve TAG from coordinator - using unknown version"
else
    log_info "✅ TAG='${TAG}' (sourced from coordinator ${TAG_SOURCE})"
fi
```

### 3. Document TAG Source in Worker Config
```bash
# Create .env.worker with TAG source documentation
cat > "${WORKER_DIR}/.env.worker" << EOF
# Worker Node Environment (Auto-generated on $(date))
# TAG (${TAG}) sourced from: coordinator ${TAG_SOURCE}
WORKER_NODE_IP=${WORKER_NODE_IP}
COORDINATOR_IP=${COORDINATOR_IP}
REDIS_PASSWORD=${REDIS_PASSWORD}
WORKER_NODE_ID=worker_small_${WORKER_NODE_IP}
# ... rest of config
TAG=${TAG}
# ... rest of config
EOF
```

## Verification Steps

### 1. Unit Test with Mock Coordinator
```bash
# Test against coordinator with proper TAG configuration
echo "TAG=abc1234" > /tmp/test_coordinator.env.local
# Run setup script and verify TAG=abc1234 in .env.worker
```

### 2. Uncommitted Changes Test
```bash
# Test with dirty git status
# Modify a file, run setup script, verify TAG includes -dirty suffix
```

### 3. Fallback Test
```bash
# Test with coordinator without TAG
# Remove TAG from coordinator's .env files
# Run setup script and verify TAG=unknown with warning message
```

### 4. Integration Test
```bash
# Smoke test: setup worker against real coordinator
# Verify docker pull succeeds with actual git-hash TAG
# Verify docker inspect shows correct image tag
```

## Success Criteria

- ✅ `scripts/setup_worker_node.sh` parses coordinator TAG with comment stripping
- ✅ `.env.worker` documents TAG source origin with comments
- ✅ Appropriate warnings issued for unknown/missing TAG
- ✅ Docker pull succeeds with coordinator's actual build TAG
- ✅ Manual smoke test passes: `./fluxibri ask 'test' --tier small` works
- ✅ No more `TAG=latest` hardcoded anywhere in deployment scripts

## Related Files

- `scripts/setup_worker_node.sh` - Main implementation
- `AGENTS.md` - Docker tagging contract reference
- `docs/general/archive/changelogs/CHANGELOG_docker_tagging_fix.md` - Historic fix

## Next Steps

After completion, this task contributes to the Phase 3 PRD goal of consistent llm-d stack without dual-mode crutches, by ensuring distributed worker deployments always use the exact same container images as their coordinators.
