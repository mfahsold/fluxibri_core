---
title: "Model Tier Selection Guide"
summary: "How to configure and swap llama.cpp models for eco, performance, and heavy tiers"
updated: 2026-03-16
---

# Model Tier Selection

Fluxibri uses a centralized configuration system to manage model selections across three inference tiers. This makes it easy to swap models without editing multiple deployment files.

> Scope note: This guide covers llama.cpp tier selection only. Cognee `cognify` tool-calling runtime status (vLLM selected, SGLang blocked) is tracked in `docs/2_how-to/deploy/SGLang_Tool_Calling_Decision_2026-03-16.md`.

## Architecture

```
┌─────────────────────────────────────────────────────────────┐
│                    model-tier-selection.yaml                 │
│  (Single Source of Truth for active model per tier)         │
└─────────────────────────────────────────────────────────────┘
                              │
        ┌─────────────────────┼─────────────────────┐
        ▼                     ▼                     ▼
┌───────────────┐    ┌─────────────────┐    ┌───────────────┐
│  Eco Server   │    │ Perf Server     │    │ Heavy Server  │
│  (CPU)        │    │ (Jetson/Vision) │    │ (RPC Cluster) │
└───────────────┘    └─────────────────┘    └───────────────┘
```

## Current Model Selection

| Tier | Model ID | Model File | Context Size | Target Hardware |
|------|----------|------------|--------------|-----------------|
| **eco** | `tiny-v1` | `Qwen_Qwen2.5-0.5B-Instruct-GGUF_qwen2.5-0.5b-instruct-q4_k_m.gguf` | 8192 | Any CPU |
| **performance** | `performance-v2` | `Qwen2-VL-2B-Instruct-Q4_K_M.gguf` | 2048 | NVIDIA Jetson |
| **heavy** | `heavy-v1` | `Qwen3-30B-A3B-Q4_K_M.gguf` | 8192 | AMD ROCm Cluster |

> **Note:** Eco tier uses `tiny-v1` because `Qwen3-2B-Instruct` requires HuggingFace authentication. Models with authentication requirements need manual download or HF token setup.

## Available Models

### Eco Tier (CPU-only)

| Model ID | Description | Size |
|----------|-------------|------|
| `eco-qwen3-2b` | Qwen3 2B, excellent reasoning | ~1.5GB |
| `eco-phi3-mini` | Microsoft Phi-3 Mini | ~2.3GB |
| `eco-qwen3b` | Qwen2.5 3B (legacy) | ~1.9GB |
| `eco-v1` | Qwen2.5 1.5B | ~1GB |
| `tiny-v1` | **Current** - Qwen2.5 0.5B | ~400MB |

### Performance Tier (Vision-capable)

| Model ID | Description | Size |
|----------|-------------|------|
| `performance-v2` | **Current** - Qwen2-VL 2B Vision | ~1.5GB |
| `performance-v1` | Qwen2.5-VL 7B Vision | ~4.3GB |

### Heavy Tier (Distributed/RPC)

| Model ID | Description | Size |
|----------|-------------|------|
| `heavy-v1` | **Current** - Qwen3-30B-A3B MoE | ~19GB |
| `heavy-legacy` | Qwen2.5-32B Dense | ~19GB (sharded) |

## How to Swap Models

### Method 1: Edit ConfigMap (Recommended)

```bash
# Edit the model tier selection ConfigMap
kubectl edit configmap model-tier-selection -n llama-box-system
```

Change values:

```yaml
data:
  eco: "tiny-v1"                # Model ID from model-registry
  eco-model-file: "Qwen_Qwen2.5-0.5B-Instruct-GGUF_qwen2.5-0.5b-instruct-q4_k_m.gguf"
  eco-ctx-size: "8192"
```

Then restart the deployment:

```bash
kubectl rollout restart deployment/llama-box-eco -n llama-box-system
kubectl rollout restart deployment/llama-box-performance -n llama-box-system  
kubectl rollout restart deployment/llama-box-distributed -n llama-box-system
```

### Method 2: Edit YAML and Reapply

Edit `deploy/k3s/llama-box/models/model-tier-selection.yaml`:

```yaml
data:
  # Change this line to swap eco model
  eco: "eco-phi3-mini"
  eco-model-file: "Phi-3-mini-4k-instruct-Q4_K_M.gguf"
```

Then apply:

```bash
kubectl apply -k deploy/k3s/llama-box/
kubectl rollout restart deployment/llama-box-eco -n llama-box-system
```

## Adding New Models

### Step 1: Add to Model Registry

Edit `deploy/k3s/llama-box/models/model-registry.yaml`:

```yaml
data:
  # Add new model configuration
  eco-my-custom-model: |
    MODEL_FILE="my-custom-model-Q4_K_M.gguf"
    MODEL_URL="https://huggingface.co/..."
```

### Step 2: Update Tier Selection

Edit `deploy/k3s/llama-box/models/model-tier-selection.yaml`:

```yaml
data:
  eco: "eco-my-custom-model"
  eco-model-file: "my-custom-model-Q4_K_M.gguf"
```

### Step 3: Deploy

```bash
kubectl apply -k deploy/k3s/llama-box/
kubectl rollout restart deployment/llama-box-eco -n llama-box-system
```

## Configuration Reference

### model-tier-selection.yaml

| Key | Description | Example |
|-----|-------------|---------|
| `eco` | Model ID for eco tier | `tiny-v1` |
| `eco-model-file` | GGUF filename | `Qwen_Qwen2.5-0.5B-Instruct-GGUF_qwen2.5-0.5b-instruct-q4_k_m.gguf` |
| `eco-ctx-size` | Context window size | `8192` |
| `performance` | Model ID for perf tier | `performance-v2` |
| `performance-model-file` | GGUF filename | `Qwen2-VL-2B-Instruct-Q4_K_M.gguf` |
| `performance-mmproj-file` | Vision projector file | `mmproj-Qwen2-VL-2B-Instruct-f16.gguf` |
| `performance-ctx-size` | Context window size | `2048` |
| `heavy` | Model ID for heavy tier | `heavy-v1` |
| `heavy-model-file` | GGUF filename | `Qwen3-30B-A3B-Q4_K_M.gguf` |
| `heavy-model-path` | Model directory prefix | `/models/llama-box/` |
| `heavy-ctx-size` | Context window size | `8192` |

> Important: `heavy-v1` is the current llama.cpp heavy tier selection, but this does not guarantee Cognee `cognify` tool-call schema compatibility. Track that runtime decision separately in `docs/2_how-to/deploy/SGLang_Tool_Calling_Decision_2026-03-16.md`.

## DRY Principle

This configuration follows the DRY (Don't Repeat Yourself) principle:

- **Single source of truth**: All tier configurations in one file
- **Model registry**: All model download URLs in one ConfigMap
- **Easy maintenance**: Change model in one place, applies to all servers

## Troubleshooting

### Model Download Fails

Check the init container logs:

```bash
kubectl logs -n llama-box-system deployment/llama-box-eco -c download-model
```

### Model File Not Found

Verify the model file exists on the host:

```bash
ls -la /var/lib/llama-box-models/llama-box/
```

### Wrong Model Loaded

Check which model is being used:

```bash
kubectl exec -n llama-box-system deployment/llama-box-eco -- cat /etc/config/model-tier-selection/eco
```
