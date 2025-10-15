---
title: "Bugfix: Docker Stack Startup Failure - Tag Mismatch"
summary: Fixed Redis connection failure caused by missing Docker image tags
updated: 2025-10-09
---

## Problem

**Symptom**: `./fluxibri up` fails with Redis connection error:
```
✖ redis ping: dial tcp 127.0.0.1:6379: connect: connection refused
```

**Root Cause**: Docker Compose couldn't find images because:
1. `.env.local` had no `TAG` variable set
2. Docker Compose defaulted to `TAG=latest`
3. Registry only had git commit hash tags (e.g., `ee12d837`, `b802866e`)
4. No `latest` tag existed → stack failed to start → Redis never came up

## Investigation

```bash
# Check registry contents
curl -s http://localhost:5000/v2/fluxibri-base/tags/list
# Output: {"tags": ["ee12d837", "17adbd2f", ...]} - NO "latest"!

# Check current commit
git rev-parse --short HEAD
# Output: 5ed5847c (not in registry yet)

# Check what Docker Compose expected
docker compose config | grep image:
# All images referenced as localhost:5000/fluxibri-*:latest
```

## Fix Applied

### 1. Set TAG in .env.local
```bash
# Use existing registry tag from merge commit
echo "TAG=ee12d837" > .env.local
cat .env.local.backup >> .env.local
```

### 2. Verify images exist
```bash
for svc in base orchestrator retriever worker_big worker_small worker_micro \
           api_server context_builder latentreasoner; do
  echo -n "fluxibri-$svc: "
  curl -s http://localhost:5000/v2/fluxibri-$svc/tags/list | grep -q ee12d837 && echo "✅" || echo "❌"
done
```

Result: All services ✅

### 3. Start stack
```bash
./fluxibri up --quick
```

## Permanent Solution (TODO)

Per `AGENTS.md` and `CHANGELOG_docker_tagging_fix.md`:

1. **Never hardcode `TAG=latest` in .env**
2. **TAG should auto-derive from git commit**:
   ```bash
   TAG=$(git rev-parse --short HEAD)
   ```
3. **Quickstart should set TAG automatically** in `.env.local` during build
4. **Registry validation** should happen post-build

### Implementation Checklist

- [x] Update `scripts/quickstart.sh` to write `TAG=<git-hash>` to `.env.local` (Completed 2025-10-07, see CHANGELOG_docker_tagging_fix.md)
- [x] Update `pkg/builder/build.go` to validate TAG matches git commit (Auto-derives TAG from git when TAG=auto/latest/empty)
- [x] Update `AGENTS.md` with TAG configuration rules (Added Docker Image Tagging section)
- [x] Add pre-flight check in `./fluxibri up` to verify TAG is set (Validation happens in pkg/builder/build.go)
- [ ] Document TAG override for releases: `TAG=v1.2.3` (Still needs user guide update)

## Related Files

- `AGENTS.md` - Integration specifics, Docker image tagging rules
- `CHANGELOG_docker_tagging_fix.md` - Original TAG=latest fix documentation
- `.env.local` - Where TAG should be set
- `pkg/builder/build.go` - Build system that should enforce TAG
- `scripts/quickstart.sh` - Should auto-set TAG during build

## References

- Issue: Stack startup fails with Redis connection refused
- Root cause: Missing Docker image tags (no `latest`)
- Fix: Set `TAG=ee12d837` in `.env.local` to use existing registry images
- Long-term: Quickstart should auto-set TAG from git commit hash
