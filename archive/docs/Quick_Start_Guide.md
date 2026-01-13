---
title: "Fluxibri Build & Deploy - Quick Start"
summary: "One-page guide to build and deploy images in Fluxibri cluster - for humans AND LLMs"
updated: 2026-01-07
---

**Goal:** Build a multi-architecture Docker image and deploy it to the Fluxibri K3s cluster in **under 5 minutes**.

---

## 🎯 The 3-Minute Workflow

### Step 1: Set Your Environment (30 seconds)

```bash
# Required: Registry and image name
export REGISTRY=192.168.1.12:5000
export IMAGE_NAME=my-app
export IMAGE_TAG=latest

# Optional: Platform selection (default: both amd64+arm64)
export PLATFORMS="linux/amd64,linux/arm64"
```

**⚠️ CRITICAL:** The registry URL **MUST** be `192.168.1.12:5000`. Any other value will fail.

### Step 2: Build (2 minutes)

```bash
# One command builds for all architectures
docker buildx build \
  --builder distributed-builder \
  --platform $PLATFORMS \
  -t $REGISTRY/$IMAGE_NAME:$IMAGE_TAG \
  --push \
  .
```

**What happens:**

- `--builder distributed-builder`: Uses cluster nodes for native builds (fast!)
- `--platform linux/amd64,linux/arm64`: Builds both architectures in parallel
- `--push`: Auto-pushes to `192.168.1.12:5000` registry

### Step 3: Deploy (30 seconds)

```bash
# Update your deployment to use the new image
kubectl set image deployment/my-app my-app=$REGISTRY/$IMAGE_NAME:$IMAGE_TAG

# Or apply fresh deployment
kubectl apply -f deploy/k3s/my-app/
```

**Done!** Your multi-arch image is now running on the cluster.

---

## 🚨 Common Mistakes (And How to Avoid Them)

### Mistake #1: Wrong Registry URL

```bash
# ❌ WRONG - This will fail
export REGISTRY=192.168.1.16:30500
export REGISTRY=localhost:5000
export REGISTRY=docker.io

# ✅ CORRECT - Only this works
export REGISTRY=192.168.1.12:5000
```

**Why it fails:** The cluster only trusts `192.168.1.12:5000`. Other registries cause `ImagePullBackOff`.

### Mistake #2: Missing Builder

```bash
# ❌ Error: "builder instance not found"
docker buildx build --builder distributed-builder ...

# ✅ Fix: Create builder first (one-time setup)
docker buildx create --name distributed-builder \
  --driver docker-container \
  --bootstrap
```

### Mistake #3: Hardcoded Registry in Code

```yaml
# ❌ WRONG - Hardcoded in deployment.yaml
containers:
  - image: 192.168.1.16:30500/my-app:latest

# ✅ CORRECT - Use environment variable
containers:
  - image: ${REGISTRY:-192.168.1.12:5000}/my-app:latest
```

**Better:** Use Kustomize to manage registry URLs (see [External App Integration Guide](../deploy/External_App_Integration_Guide.md)).

---

## 📋 Troubleshooting (2-Second Fixes)

| Problem               | Solution (Copy-Paste)                                                                    |
| --------------------- | ---------------------------------------------------------------------------------------- |
| Builder not found     | `docker buildx create --name distributed-builder --driver docker-container --bootstrap` |
| Registry connection refused | `curl http://192.168.1.12:5000/v2/_catalog` (Should return JSON, not error) |
| Image pull fails in cluster | Check: `kubectl describe pod <pod-name>` → Look for registry URL mismatch |
| Build hangs forever | Add `--progress=plain` to see what's stuck: `docker buildx build --progress=plain ...` |

---

## 🔗 Next Steps

**For quick tasks:**

- **Build only (no deploy):** Remove `--push` flag, use `--load` for local testing
- **Deploy existing image:** `kubectl set image deployment/my-app my-app=192.168.1.12:5000/my-app:v2`
- **Check what's in registry:** `curl http://192.168.1.12:5000/v2/_catalog | jq`

**For deeper understanding:**

- **Full Build Guide:** [Distributed_Build_Deploy_Guide.md](../../docs/2_how-to/build/Distributed_Build_Deploy_Guide.md) (650+ lines)
- **External Projects:** [External_App_Integration_Guide.md](../deploy/External_App_Integration_Guide.md) (370+ lines)
- **Dockerfile Best Practices:** [../../3_reference/Dockerfile_Strategies_Multi_Arch.md](../../docs/3_reference/Dockerfile_Strategies_Multi_Arch.md)

---

## 🤖 LLM-Friendly Summary

**For AI agents working with Fluxibri:**

1. **Registry URL is sacred:** `192.168.1.12:5000` - never substitute, never assume, never guess
2. **Builder name:** `distributed-builder` (create if missing: `docker buildx create ...`)
3. **Multi-arch default:** Always build `linux/amd64,linux/arm64` unless explicitly told otherwise
4. **Environment variables win:** Use `$REGISTRY`, `$IMAGE_NAME`, `$IMAGE_TAG` - never hardcode
5. **Kustomize > YAML edits:** Patch external projects, don't modify their files

**Validation command (run before claiming success):**

```bash
# Check if image is usable
kubectl run test-$IMAGE_NAME --image=$REGISTRY/$IMAGE_NAME:$IMAGE_TAG --rm -it --restart=Never -- echo "Success!"
```


---

**Last Updated:** 2026-01-07 | **Status:** Production-ready | **Cluster:** 7 nodes, all healthy
