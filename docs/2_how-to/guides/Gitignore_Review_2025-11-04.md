---
title: ".gitignore Review and Build Artifacts Audit"
summary: Issues found in repository configuration and recommendations for cleanup
updated: 2025-11-04
---

# .gitignore Review and Build Artifacts Audit

## Executive Summary

**Status**: ⚠️ **CRITICAL ISSUES FOUND**

- **5 large compiled binaries** (65MB + 39MB + 39MB + 32MB + 9MB = **184MB**) are tracked in git
- **1 warp binary artifact** (1.1KB) is tracked in git
- **.gitignore is well-structured** but binaries were committed before rules were added
- **ghcr.io is NOT being used** - all deployments use `localhost:5000` local registry
- **GitHub Actions workflows are disabled** (in `.github/workflows.disabled/`)

## Issues Found

### 🔴 Critical: Compiled Binaries Tracked in Git

These ELF executables should NEVER be in version control:

| Binary                                  | Size  | Architecture | Status           |
| --------------------------------------- | ----- | ------------ | ---------------- |
| `fluxibri-test`                         | 65MB  | x86-64       | ❌ Tracked in git |
| `fluxibri-simple`                       | 39MB  | x86-64       | ❌ Tracked in git |
| `warp-mcp`                              | 32MB  | x86-64       | ❌ Tracked in git |
| `axera-worker`                          | 15MB  | ARM64        | ❌ Tracked in git |
| `search_endpoint`                       | 9MB   | ARM64        | ❌ Tracked in git |
| `cmd/orchestrator/orchestrator`         | 39MB  | x86-64       | ❌ Tracked in git |
| `context_builder/index.warp.warp.y.bin` | 1.1KB | Binary       | ❌ Tracked in git |

**Total waste**: ~184MB of binary data in git history

**Impact**:
- Repository clone is slow (downloads all binary history)
- GitHub storage quota consumed unnecessarily  
- Binary conflicts during merges
- Security risk (binaries may contain embedded secrets/paths)

### 🟡 Moderate: ghcr.io Not Configured

**Current state**:
```bash
# .env (line 47-48)
REGISTRY=localhost:5000
TAG=a9e14de1-dirty
```

**Issues**:
1. All Docker images pushed to **localhost:5000** (local-only registry)
2. No multi-node deployment possible (other machines can't pull images)
3. GitHub Container Registry (ghcr.io) is referenced in docs but not used
4. Release workflow exists (`.github/workflows.disabled/release-skeleton.yml`) but disabled

**Docker Compose files reference**:
- ✅ `deploy/compose.warp-mcp.yml`: Uses `${DOCKER_REGISTRY:-ghcr.io/mfahsold}` (good!)
- ❌ `deploy/compose/docker-compose.yml`: Uses `${REGISTRY}/fluxibri-*` (localhost:5000)
- ❌ All K3s manifests assume `ghcr.io` but no images are pushed there

### 🟢 Good: .gitignore Structure

The `.gitignore` file is **well-organized** with:
- Clear section headers (OS artifacts, build outputs, models, logs, etc.)
- Comprehensive binary exclusions (`*.o`, `*.a`, `*.so`, `*.exe`, etc.)
- Model weights excluded (`*.gguf`, `*.safetensors`, etc.)
- Environment files excluded (`.env`, `.env.local`)

**However**: Binaries were committed **before** `.gitignore` rules were added, so they remain tracked.

## Recommendations

### 1. Remove Binaries from Git History (HIGH PRIORITY)

**Option A: BFG Repo-Cleaner** (recommended for large files):
```bash
# Install BFG
wget https://repo1.maven.org/maven2/com/madgag/bfg/1.14.0/bfg-1.14.0.jar
java -jar bfg-1.14.0.jar --delete-files "fluxibri-test" .
java -jar bfg-1.14.0.jar --delete-files "fluxibri-simple" .
java -jar bfg-1.14.0.jar --delete-files "warp-mcp" .
java -jar bfg-1.14.0.jar --delete-files "axera-worker" .
java -jar bfg-1.14.0.jar --delete-files "search_endpoint" .
java -jar bfg-1.14.0.jar --delete-files "index.warp.warp.y.bin" .

# Clean up
git reflog expire --expire=now --all
git gc --prune=now --aggressive

# Force push (REQUIRES TEAM COORDINATION!)
git push origin main --force
```

**Option B: git filter-repo** (more modern):
```bash
# Install git-filter-repo
pip install git-filter-repo

# Remove binaries
git filter-repo --path fluxibri-test --invert-paths
git filter-repo --path fluxibri-simple --invert-paths
git filter-repo --path warp-mcp --invert-paths
git filter-repo --path axera-worker --invert-paths
git filter-repo --path search_endpoint --invert-paths
git filter-repo --path context_builder/index.warp.warp.y.bin --invert-paths

# Force push
git push origin main --force
```

**Option C: Immediate workaround** (if force-push not possible):
```bash
# Just remove from working tree (stays in history)
git rm --cached fluxibri-test fluxibri-simple warp-mcp axera-worker search_endpoint
git rm --cached context_builder/index.warp.warp.y.bin
git rm --cached cmd/orchestrator/orchestrator

# Add to .gitignore (already there, but ensure coverage)
echo "
# Root-level compiled binaries (NEVER commit!)
/fluxibri-test
/fluxibri-simple
/warp-mcp
/axera-worker
/search_endpoint
cmd/**/orchestrator
" >> .gitignore

# Commit removal
git add .gitignore
git commit -m "chore: Remove compiled binaries from git tracking

- Remove 184MB of ELF executables from version control
- Binaries should be built locally or via CI/CD
- Update .gitignore to prevent re-adding

Related binaries:
- fluxibri-test (65MB)
- fluxibri-simple (39MB)
- warp-mcp (32MB)
- axera-worker (15MB)
- search_endpoint (9MB)
- cmd/orchestrator/orchestrator (39MB)
- context_builder/index.warp.warp.y.bin (1.1KB)

Note: History still contains binaries (184MB). Full cleanup
requires git filter-repo and force-push coordination."
```

### 2. Configure ghcr.io for Multi-Node Deployment (MEDIUM PRIORITY)

**Step 1: Create GitHub Personal Access Token (PAT)**
```bash
# Go to: https://github.com/settings/tokens/new
# Scopes needed:
#   - write:packages
#   - read:packages
#   - delete:packages (optional, for cleanup)
# Save token as: GITHUB_TOKEN or GHCR_TOKEN
```

**Step 2: Login to ghcr.io**
```bash
# On Pi 5 and laptop
echo $GHCR_TOKEN | docker login ghcr.io -u mfahsold --password-stdin
```

**Step 3: Update .env for production**
```bash
# Edit .env.local (not .env, to keep local dev separate)
cat >> .env.local <<'EOF'
# Production registry for multi-node K3s
REGISTRY=ghcr.io/mfahsold/fluxibri
TAG=$(git rev-parse --short HEAD)
EOF
```

**Step 4: Push existing images to ghcr.io**
```bash
# Retag and push current images
source .env.local
for service in orchestrator api_server retriever embed_server axera-worker; do
  docker tag localhost:5000/fluxibri-${service}:${TAG} ${REGISTRY}-${service}:${TAG}
  docker push ${REGISTRY}-${service}:${TAG}
  docker tag ${REGISTRY}-${service}:${TAG} ${REGISTRY}-${service}:latest
  docker push ${REGISTRY}-${service}:latest
done
```

**Step 5: Update K3s to use ghcr.io**
```bash
# On Pi 5, create imagePullSecret
kubectl create secret docker-registry ghcr-secret \
  --docker-server=ghcr.io \
  --docker-username=mfahsold \
  --docker-password=$GHCR_TOKEN \
  --docker-email=your-email@example.com \
  -n kubeai-system

# Update deployments to reference ghcr.io images
# (Already documented in docs/2_how-to/deploy/K3s_Best_Practices.md)
```

**Step 6: Enable GitHub Actions for automated builds**
```bash
# Move workflow from disabled to active
mv .github/workflows.disabled/release-skeleton.yml .github/workflows/release.yml

# Update workflow to build multi-arch images
# See recommendation #3 below
```

### 3. Update .gitignore to Catch More Artifacts (LOW PRIORITY)

Add these patterns to prevent future issues:

```gitignore
# =============================================================================
# Additional build artifacts (2025-11-04 audit)
# =============================================================================

# Root-level test binaries
/*_test
/test_*
!/scripts/test_*  # Keep test scripts

# Common Go binary output patterns
/cmd/**/cmd
/cmd/**/*.test
/internal/**/*.test

# Warp-Core generated binaries (not just .warp.gob)
**/*.warp.*.bin
context_builder/index.*

# Docker build cache artifacts
.buildx-cache/
**/.buildx-cache/

# Temporary build outputs
*.tmp.go
*.debug
*.stripped
```

### 4. Document Build and Release Process (MEDIUM PRIORITY)

Create a new guide explaining:
1. How to build binaries locally (`./scripts/quickstart.sh`)
2. How CI/CD builds and pushes to ghcr.io
3. How to switch between local registry and ghcr.io
4. Multi-arch build process (ARM64 + x86_64)

Example documentation structure:
```markdown
# Build and Release Guide

## Local Development
- Use: REGISTRY=localhost:5000
- Build: ./scripts/quickstart.sh
- Test: ./fluxibri up

## Production/Multi-Node
- Use: REGISTRY=ghcr.io/mfahsold/fluxibri
- Build: GitHub Actions (on tag push)
- Deploy: kubectl apply -f deploy/k3s/
```

## Immediate Action Items

### Must Do (Before Next Commit)
1. ✅ Remove binaries from git tracking:
   ```bash
   git rm --cached fluxibri-test fluxibri-simple warp-mcp axera-worker search_endpoint
   git rm --cached context_builder/index.warp.warp.y.bin
   git rm --cached cmd/orchestrator/orchestrator
   ```

2. ✅ Commit removal:
   ```bash
   git commit -m "chore: Remove 184MB of compiled binaries from git"
   ```

### Should Do (This Week)
3. ⚠️ Configure ghcr.io authentication on all nodes
4. ⚠️ Push current images to ghcr.io
5. ⚠️ Test multi-node deployment with ghcr.io images

### Nice to Have (This Month)
6. 💡 Clean git history with BFG/filter-repo (requires force-push coordination)
7. 💡 Enable GitHub Actions for automated builds
8. 💡 Create build/release documentation

## Testing Checklist

After making changes:

```bash
# 1. Verify binaries are ignored
git status | grep -E "(fluxibri-test|warp-mcp|axera-worker)"
# Should show: nothing

# 2. Test local build still works
./scripts/quickstart.sh --force-build
./fluxibri up --quick

# 3. Test ghcr.io push (if configured)
docker push ghcr.io/mfahsold/fluxibri-orchestrator:$(git rev-parse --short HEAD)

# 4. Test K3s can pull from ghcr.io
kubectl run test --image=ghcr.io/mfahsold/fluxibri-orchestrator:latest --rm -it -- /bin/sh
```

## Related Files

- **Main config**: `.gitignore` (407 lines, well-structured)
- **Build config**: `deploy/config/docker-bake.hcl`
- **Compose files**: `deploy/compose/docker-compose.yml`
- **K3s manifests**: `deploy/k3s/*.yaml`
- **Disabled workflows**: `.github/workflows.disabled/release-skeleton.yml`
- **Best practices doc**: `docs/2_how-to/deploy/K3s_Best_Practices.md`

## Questions for Discussion

1. **Force-push acceptable?** Cleaning git history requires `git push --force`. Is this OK for the team?
2. **Public ghcr.io images?** Should fluxibri images be public or private on ghcr.io?
3. **CI/CD priority?** Should we enable GitHub Actions now or defer until Phase 2?
4. **Release versioning?** Use semantic versioning (v1.0.0) or git hash tags?

## Summary

**Current State**: 
- ❌ 184MB binaries in git
- ❌ No ghcr.io usage despite docs mentioning it
- ✅ Well-structured .gitignore
- ⚠️ GitHub Actions disabled

**Recommended State**:
- ✅ Binaries removed from git (history cleaned)
- ✅ ghcr.io configured for multi-node deployments
- ✅ CI/CD enabled for automated builds
- ✅ Documentation updated with build/release process

**Estimated Effort**:
- Binary removal: 30 minutes (immediate) or 2 hours (history cleanup)
- ghcr.io setup: 1 hour
- CI/CD enablement: 2-3 hours
- Documentation: 1-2 hours
- **Total**: 4-8 hours
