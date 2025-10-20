---
title: "Docker Hub Outage - October 20, 2025"
summary: Documentation of Docker Hub HTTP 503 outage and resolution
updated: 2025-10-20
---

## Docker Hub Outage - October 20, 2025

### Incident Summary

**Time**: 2025-10-20 11:20 CEST  
**Status**: Docker Hub returning HTTP 503 (Service Unavailable)  
**Impact**: Unable to pull base images (python:3.13-slim, golang:1.25, docker/dockerfile:1.4/1.6)  
**Affected**: All Docker image builds requiring external base images

### Error Symptoms

```bash
$ docker pull python:3.13-slim
Error response from daemon: Head "https://registry-1.docker.io/v2/library/python/manifests/3.13-slim": 
received unexpected HTTP status: 503 Service Unavailable
```

Quickstart output shows:
```
⚠️    ✗ Failed to pull python:3.13-slim from Docker Hub (may be offline)
⚠️    ✗ Failed to pull golang:1.25 from Docker Hub (may be offline)
⚠️  Some base images failed to populate; builds may fail if Docker Hub is unreachable
```

### Verification of Fluxibri Systems

✅ **Registry mirror configuration**: Working correctly  
✅ **Prepopulation logic**: Executing correctly (warnings appeared)  
✅ **Error handling**: Graceful degradation (build failed cleanly with clear error)  
✅ **Local registry**: Running and accessible (http://localhost:5000)  

```bash
# Local registry shows Fluxibri images but no base images
$ curl -s http://localhost:5000/v2/_catalog | jq '.repositories[]'
"fluxibri-api_server"
"fluxibri-base"
"fluxibri-context_builder"
"fluxibri-embed_server"
"fluxibri-energy_manager"
"fluxibri-latentreasoner"
"fluxibri-orchestrator"
"fluxibri-retriever"
"fluxibri-worker_big"
"fluxibri-worker_micro"
"fluxibri-worker_small"

# Base images missing (expected during initial prepopulation)
$ curl -s http://localhost:5000/v2/python/tags/list
{"errors":[{"code":"NAME_UNKNOWN","message":"repository name not known to registry"}]}
```

### Resolution

**Option 1: Wait for Docker Hub Recovery** (recommended)

```bash
# Check if Docker Hub is back online
while ! docker pull python:3.13-slim 2>&1 | grep -q "Downloaded newer image"; do
  echo "$(date): Docker Hub still down, retrying in 60s..."
  sleep 60
done
echo "$(date): Docker Hub is back! Re-running quickstart..."

# Once available, re-run quickstart
./scripts/bootstrap/quickstart.sh --force-build --prebuild-all
```

**Option 2: Use Alternative Registry** (advanced)

If you have access to a Docker Hub mirror or alternative registry:

1. Configure Docker daemon (`/etc/docker/daemon.json`):
```json
{
  "registry-mirrors": [
    "https://your-mirror.example.com"
  ]
}
```

2. Restart Docker daemon:
```bash
sudo systemctl restart docker
```

3. Re-run quickstart:
```bash
./scripts/bootstrap/quickstart.sh --force-build --prebuild-all
```

**Option 3: Pre-populate from Local Cache** (if images exist locally)

```bash
# Check if base images exist in local Docker cache
docker images | grep -E "python.*3.13-slim|golang.*1.25|dockerfile.*1\.[46]"

# If found, manually tag and push to local registry
docker tag python:3.13-slim localhost:5000/python:3.13-slim
docker push localhost:5000/python:3.13-slim

docker tag golang:1.25 localhost:5000/golang:1.25
docker push localhost:5000/golang:1.25

docker tag docker/dockerfile:1.4 localhost:5000/docker/dockerfile:1.4
docker push localhost:5000/docker/dockerfile:1.4

docker tag docker/dockerfile:1.6 localhost:5000/docker/dockerfile:1.6
docker push localhost:5000/docker/dockerfile:1.6

# Then re-run build
./scripts/bootstrap/quickstart.sh --force-build --prebuild-all
```

### Lessons Learned

1. **Prepopulation logic works correctly**: The warning messages confirm the prepopulation function executed and detected the outage
2. **BuildKit mirror configuration is active**: The builder inspection shows the registry mirror is configured
3. **Graceful failure**: The system didn't crash - it warned and failed cleanly with a clear error message
4. **Documentation gap**: We should add a "Docker Hub offline" troubleshooting section to the main README

### Next Steps for Code Improvements

1. ✅ **DONE**: Registry mirror configuration generation
2. ✅ **DONE**: Automatic prepopulation logic with failure detection
3. **TODO**: Add retry logic with exponential backoff for transient Docker Hub failures
4. **TODO**: Add check for locally cached images before attempting pull
5. **TODO**: Document offline/air-gapped installation procedure using pre-downloaded images

### References

- BuildKit registry mirror docs: https://docs.docker.com/build/buildkit/configure/#registry-mirror
- Docker Hub status: https://status.docker.com/
- Related changelog: `CHANGELOG_pkgconfig_dry_kiss.md` (registry mirror implementation)
