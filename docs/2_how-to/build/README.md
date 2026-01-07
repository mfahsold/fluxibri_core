---
title: "Build & Deploy Guide"
summary: "Single source of truth for building and deploying images in Fluxibri"
updated: 2026-01-08
---

# Build & Deploy Guide

**DRY Principle:** This is the **ONLY** entry point for all build documentation. All workflows start here.

---

## 🎯 What's Your Use Case?

**Choose your path below:**

| Scenario | Next Step |
| --- | --- |
| **First time building & deploying?** | → [Quick Start (3 min)](#-quick-start-3-minutes) ↓ |
| **Debugging build failures?** | → [Troubleshooting](#-troubleshooting) |
| **Understanding multi-arch builds?** | → [Distributed Build & Deploy Guide](Distributed_Build_Deploy_Guide.md) |
| **Exploring advanced topics?** | → [Advanced Topics](#-advanced-topics) |
| **Optimizing for specific hardware?** | → [Multi-Arch Build Guide](Multi_Arch_Build_Complete_Reference.md) |

---

## 🎯 Quick Start (3 Minutes)

### Prerequisites

- Docker with buildx installed
- kubectl configured for Fluxibri cluster
- Access to registry: `192.168.1.12:5000`

### Build & Deploy Workflow

```bash
# 1. Set environment (30 seconds)
export REGISTRY=192.168.1.12:5000  # MUST be this exact URL
export IMAGE_NAME=my-app
export IMAGE_TAG=latest

# 2. Build multi-arch (2 minutes)
docker buildx build \
  --builder distributed-builder \
  --platform linux/amd64,linux/arm64 \
  -t $REGISTRY/$IMAGE_NAME:$IMAGE_TAG \
  --push \
  .

# 3. Deploy (30 seconds)
kubectl set image deployment/my-app my-app=$REGISTRY/$IMAGE_NAME:$IMAGE_TAG

# 4. Verify
kubectl rollout status deployment/my-app
curl http://my-app.fluxibri.lan  # Check service responds
```

**Done!** Your multi-arch image is running on the cluster.

---

## 🚨 Common Mistakes

| Problem | Solution |
| --- | --- |
| **Wrong Registry URL** | MUST be `192.168.1.12:5000` (no exceptions) |
| **Builder Not Found** | Run: `bash scripts/setup-distributed-buildkit.sh` |
| **ImagePullBackOff** | Check registry: `curl http://192.168.1.12:5000/v2/_catalog` |
| **Hardcoded URLs in YAML** | Use Kustomize `images:` field, never hardcode |

---

## 📚 Advanced Topics

**Only read these if the quick start isn't enough:**

- **[Distributed Build & Deploy Guide](Distributed_Build_Deploy_Guide.md)** - Complete reference (15 min read)
- **[Multi-Arch Build Guide](Multi_Arch_Build_Complete_Reference.md)** - Technical deep-dive (30 min read)

---

## 🛠️ Quick Reference

### Environment Setup

```bash
export REGISTRY=192.168.1.12:5000
export BUILDER=distributed-builder
```

### Common Commands

```bash
# Check builders
docker buildx ls

# Check registry
curl -s http://192.168.1.12:5000/v2/_catalog | jq

# Verify image
docker buildx imagetools inspect $REGISTRY/myapp:latest

# Deploy
kubectl set image deployment/myapp myapp=$REGISTRY/myapp:latest
```

### Build Scripts

- `scripts/build-example-multiarch.sh` - Reference implementation with validation
- `scripts/setup-distributed-buildkit.sh` - One-time builder setup

---

## 🆘 Troubleshooting

**Builder not found:**

```bash
bash scripts/setup-distributed-buildkit.sh
```

**Registry connection refused:**

```bash
curl http://192.168.1.12:5000/v2/_catalog
```

**Wrong registry URL:**

```bash
# Check environment
echo $REGISTRY  # Must be 192.168.1.12:5000
```

**Full troubleshooting:** See [Distributed Build & Deploy Guide](Distributed_Build_Deploy_Guide.md#troubleshooting)

---

## 🔗 Related Documentation

- [Registry TLS Setup](../setup/Registry_TLS_Complete_Setup.md)
- [Montage-AI Integration Example](../../../deploy/k3s/montage-ai/FLUXIBRI_INTEGRATION_FEEDBACK.md)
- [AGENTS.md](../../../AGENTS.md) - DRY principles and best practices
- [Config Global](../../../deploy/k3s/config-global.yaml) - Cluster configuration

---

## 📝 For AI Agents

This document provides the **single source of truth** for build operations. Key points:

- Registry URL: `192.168.1.12:5000` (enforced, no alternatives)
- Builder: `distributed-builder` (native ARM64 + AMD64)
- Validation: Build scripts check registry before starting
- Deployment: Use Kustomize, never hardcode registry URLs
- Documentation: This README is the only entry point (DRY)
