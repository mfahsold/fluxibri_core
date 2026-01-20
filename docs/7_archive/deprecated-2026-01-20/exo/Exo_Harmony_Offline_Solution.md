---
title: "Exo Harmony Offline Solution - Implementation Guide"
summary: "Complete solution for running Exo with openai-harmony in offline/air-gapped environments"
updated: 2026-01-06
version: "1.0.0"
---

# Exo Harmony Offline Solution

## Problem Statement

**Issue:** `openai_harmony.HarmonyError: error downloading or loading vocab file`

**Root Cause:**
- The `openai-harmony` library (Rust-compiled Python bindings) attempts to download vocabulary files from Azure blob storage at runtime
- URL: `https://openaipublic.blob.core.windows.net/encodings/o200k_base.tiktoken`
- File size: 3.6 MB (3,613,922 bytes)
- This fails in air-gapped/offline environments or when URL is blocked/rate-limited

**Impact:**
- Exo pods crash with `CrashLoopBackOff` during API initialization
- `from exo.master.api import API` triggers `load_harmony_encoding()` at module import time
- No fallback mechanism in openai-harmony library

## Solution: TIKTOKEN_ENCODINGS_BASE Environment Variable

### Overview

The solution uses OpenAI's official environment variable `TIKTOKEN_ENCODINGS_BASE` to provide offline vocabulary files.

**References:**
- [vLLM GPT-OSS Recipe](https://docs.vllm.ai/projects/recipes/en/latest/OpenAI/GPT-OSS.html)
- [Harmony GitHub - public_encodings.rs#L127-L137](https://github.com/openai/harmony/blob/main/src/tiktoken_ext/public_encodings.rs#L127-L137)
- [HuggingFace Discussion Thread](https://huggingface.co/openai/gpt-oss-120b/discussions/39)

### Implementation

#### Dockerfile Multi-Stage Build

```dockerfile
###############################################
# Stage 1: Download Harmony vocab file
###############################################
FROM python:3.13-slim as harmony-downloader

RUN apt-get update && apt-get install -y --no-install-recommends \
    wget ca-certificates \
    && rm -rf /var/lib/apt/lists/*

# Download o200k_base.tiktoken (Harmony vocab file)
RUN mkdir -p /encodings && \
    wget https://openaipublic.blob.core.windows.net/encodings/o200k_base.tiktoken \
    -O /encodings/o200k_base.tiktoken && \
    ls -lah /encodings/

###############################################
# Stage 2: Final image
###############################################
FROM python:3.13-slim

# Copy Harmony vocab from stage 1
COPY --from=harmony-downloader /encodings /encodings

# Set TIKTOKEN_ENCODINGS_BASE to use offline vocab
ENV TIKTOKEN_ENCODINGS_BASE=/encodings

# ... rest of Dockerfile ...

# Verify Harmony can load offline
RUN python - <<'PY'
import os
print(f"TIKTOKEN_ENCODINGS_BASE={os.environ.get('TIKTOKEN_ENCODINGS_BASE')}")
print(f"Vocab file exists: {os.path.exists('/encodings/o200k_base.tiktoken')}")
from openai_harmony import load_harmony_encoding, HarmonyEncodingName
enc = load_harmony_encoding(HarmonyEncodingName.HARMONY_GPT_OSS)
print("✅ Harmony loaded successfully (offline mode)")
PY
```

#### Kubernetes Deployment

**Environment Variable (Optional - already set in Dockerfile):**
```yaml
apiVersion: apps/v1
kind: DaemonSet
metadata:
  name: exo
spec:
  template:
    spec:
      containers:
      - name: exo
        image: registry.registry.svc.cluster.local:5000/exo:harmony-solution-20260106
        env:
        - name: TIKTOKEN_ENCODINGS_BASE
          value: "/encodings"  # Already set in Dockerfile, but can override
```

### Alternative Solutions (Not Implemented)

#### Option 2: TIKTOKEN_RS_CACHE_DIR

Uses cached vocab with hashed filename:

```dockerfile
RUN mkdir -p /tiktoken_cache && \
    wget https://openaipublic.blob.core.windows.net/encodings/o200k_base.tiktoken \
    -O /tiktoken_cache/fb374d419588a4632f3f557e76b4b70aebbca790

ENV TIKTOKEN_RS_CACHE_DIR=/tiktoken_cache
```

**Cons:**
- Filename must be SHA1 hash of URL: `fb374d419588a4632f3f557e76b4b70aebbca790`
- More complex, harder to debug
- Hash may change if OpenAI updates URL

#### Option 3: Direct tiktoken Replacement

Patch Exo code to use tiktoken directly:

```python
# Original (broken offline)
from openai_harmony import load_harmony_encoding, HarmonyEncodingName
encoding = load_harmony_encoding(HarmonyEncodingName.HARMONY_GPT_OSS)

# Patched (works offline)
import tiktoken
encoding = tiktoken.get_encoding("o200k_base")
```

**Cons:**
- Requires code patches to upstream Exo
- Harmony wrapper provides additional features (response streaming, format validation)
- Maintenance burden when Exo updates

## Validation

### Build-Time Verification

The Dockerfile includes a test step that verifies Harmony loads successfully:

```
[build] TIKTOKEN_ENCODINGS_BASE=/encodings
[build] Vocab file exists: True
[build] ✅ Harmony loaded successfully (offline mode)
```

### Runtime Verification

Check container logs for successful API initialization:

```bash
kubectl logs -n kubeai-system deployment/exo-api --tail=50 | grep -i harmony
```

Expected output (no errors):
```
INFO:     Loading Harmony encoding for GPT-OSS
INFO:     API server starting on 0.0.0.0:8000
```

### Testing API Endpoints

```bash
# Test model listing (LAN Ingress)
curl https://exo.fluxibri.lan/v1/models

# Test chat completions (Internal Service)
curl -X POST http://exo-api.exo-system.svc.cluster.local:52415/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "llama-3.2-3b",
    "messages": [{"role": "user", "content": "Hello"}]
  }'
```

## Environment Variables Reference

| Variable | Purpose | Default | Notes |
|----------|---------|---------|-------|
| `TIKTOKEN_ENCODINGS_BASE` | Directory containing `o200k_base.tiktoken` | None | **Recommended solution** |
| `TIKTOKEN_RS_CACHE_DIR` | Cache directory for hashed vocab files | `~/.cache/tiktoken_rs` | Alternative, requires hash |
| `TIKTOKEN_CACHE_DIR` | Python tiktoken cache (NOT used by Harmony) | `~/.cache/tiktoken` | ❌ Does not work with Rust bindings |

## Troubleshooting

### Error: "failed to download or load vocab file"

**Symptom:** Container crashes at startup with HarmonyError

**Diagnosis:**
```bash
kubectl logs <pod-name> | grep -A 5 "HarmonyError"
```

**Solutions:**
1. Verify `TIKTOKEN_ENCODINGS_BASE` is set: `echo $TIKTOKEN_ENCODINGS_BASE`
2. Verify vocab file exists in container: `ls -lah /encodings/o200k_base.tiktoken`
3. Verify file size: Should be exactly 3,613,922 bytes
4. Check file permissions: Should be readable (644)

### Error: File exists but still tries to download

**Cause:** Using `TIKTOKEN_CACHE_DIR` instead of `TIKTOKEN_ENCODINGS_BASE`

**Solution:** Use correct environment variable for Rust bindings:
```bash
# ❌ WRONG (Python tiktoken)
export TIKTOKEN_CACHE_DIR=/encodings

# ✅ CORRECT (Rust openai-harmony)
export TIKTOKEN_ENCODINGS_BASE=/encodings
```

### Slow startup / Network timeout

**Cause:** Environment variable not set, Harmony trying to download from internet

**Solution:**
1. Add `TIKTOKEN_ENCODINGS_BASE=/encodings` to Dockerfile ENV
2. Or add to Kubernetes deployment spec
3. Verify with: `kubectl exec <pod> -- env | grep TIKTOKEN`

## Build Instructions

### ARM64 Native Build (Raspberry Pi, Snapdragon, Jetson)

```bash
docker build --no-cache \
  -t registry.registry.svc.cluster.local:5000/exo:harmony-solution-arm64 \
  -f Dockerfile.exo-harmony-solution \
  .
```

Build time: ~10-15 minutes

### AMD64 Native Build

```bash
# Build on AMD64 worker node (avoid QEMU emulation)
ssh <user>@<NFS_SERVER_IP> 'bash -s' <<'SSH'
cd /tmp && rm -rf exo-build && mkdir exo-build && cd exo-build
git clone --depth=1 https://github.com/exo-explore/exo.git .
docker build --no-cache \
  -t registry.registry.svc.cluster.local:5000/exo:harmony-solution-amd64 \
  -f Dockerfile.exo-harmony-solution \
  .
docker push registry.registry.svc.cluster.local:5000/exo:harmony-solution-amd64
SSH
```

Build time: ~15-20 minutes

### Multi-Arch Build (Requires Distributed BuildKit)

```bash
docker buildx build \
  --platform linux/amd64,linux/arm64 \
  --builder distributed-builder \
  --no-cache \
  --push \
  -t registry.registry.svc.cluster.local:5000/exo:harmony-solution-multiarch \
  -f Dockerfile.exo-harmony-solution \
  .
```

## Deployment

### Update DaemonSet Image

```bash
kubectl set image daemonset/exo-node \
  exo=registry.registry.svc.cluster.local:5000/exo:harmony-solution-20260106 \
  -n kubeai-system
```

### Verify Rollout

```bash
# Watch pod status
kubectl rollout status daemonset/exo-node -n kubeai-system

# Check all pods Running
kubectl get pods -n kubeai-system -l app=exo -o wide

# Verify no CrashLoopBackOff
kubectl get pods -n kubeai-system -l app=exo --field-selector status.phase!=Running
```

### Test Inference

```bash
# Get pod name
POD=$(kubectl get pods -n kubeai-system -l app=exo -o name | head -1)

# Test API health
kubectl exec -n kubeai-system $POD -- curl -s localhost:8000/health

# Test model listing
kubectl exec -n kubeai-system $POD -- curl -s localhost:8000/v1/models | jq '.data[].id'
```

## Changelog

### 2026-01-06 - Initial Implementation

- ✅ Implemented TIKTOKEN_ENCODINGS_BASE solution
- ✅ Multi-stage Dockerfile with vocab pre-download
- ✅ Build-time verification step
- ✅ ARM64 and AMD64 native builds
- ✅ Deployed to 7-node cluster
- ✅ All pods Running, no CrashLoopBackOff

### Known Issues

- None currently

### Future Improvements

- [ ] Add vocab file checksum verification
- [ ] Monitor for OpenAI vocab file URL changes
- [ ] Add fallback to alternative vocab sources
- [ ] Consider bundling vocab in image registry metadata

## References

1. **vLLM GPT-OSS Recipe** - Official OpenAI documentation for offline Harmony
   https://docs.vllm.ai/projects/recipes/en/latest/OpenAI/GPT-OSS.html

2. **OpenAI Harmony GitHub** - Source code showing TIKTOKEN_ENCODINGS_BASE usage
   https://github.com/openai/harmony/blob/main/src/tiktoken_ext/public_encodings.rs#L127-L137

3. **HuggingFace Community Solution** - Real-world implementation examples
   https://huggingface.co/openai/gpt-oss-120b/discussions/39

4. **Exo GitHub Repository**
   https://github.com/exo-explore/exo

## License

This guide follows Fluxibri project licensing (see LICENSE file).

---

**Status:** ✅ Production-ready (2026-01-06)
**Tested:** ARM64 (RPi5, Snapdragon, Jetson) + AMD64 (x86_64 workers)
**Cluster:** 7 nodes, all Running
