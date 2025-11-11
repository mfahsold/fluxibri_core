---
title: "Model Name Mapping Guide"
summary: How Fluxibri maps OpenAI-style model names onto the KubeAI gateway (production) and Petals swarm (experimental)
updated: 2025-11-11
---

# Model Name Mapping Guide

**Purpose**: Fluxibri now exposes two inference backends only:
the **KubeAI** OpenAI-compatible gateway (production) and the **Petals**
experimental swarm. This guide explains how client-facing names
(`llmd-coding`, `petals-70b`, etc.) map onto those backends.

**Added**: 2025-10-28 for Cline integration (GitHub Copilot coding assistant compatibility)

**Key Files**:
- `proto/fluxibri/orchestrator/grpc_api.proto` — `QueryRequest.model_name`
- `pkg/orchestrator/server.go` — `resolveModelName()` (maps to gateway routes)
- `pkg/orchestrator/worker_cascade.go` — propagates explicit model choice
- `scripts/petals/*.sh` — Petals swarm bootstrap utilities

---

## Quick Reference

### OpenAI-Style Names → KubeAI Gateway Routes

| **Client Model Name** | **Gateway Route** | **Env Variable** | **Default Backend Model (metadata)** | **Use Case** |
|-----------------------|-------------------|------------------|--------------------------------------|--------------|
| `llmd-micro` | `${KUBEAI_ENDPOINT}/llmd/micro` | `LLMD_MICRO_ENDPOINT` / `LLMD_MICRO_MODEL` | `qwen2.5:0.5b` | Fast, low-cost replies (≤8K context) |
| `llmd-small` | `${KUBEAI_ENDPOINT}/llmd/small` | `LLMD_SMALL_ENDPOINT` / `LLMD_SMALL_MODEL` | `qwen2.5:7b` | Balanced quality (≤16K context) |
| `llmd-big` | `${KUBEAI_ENDPOINT}/llmd/big` | `LLMD_BIG_ENDPOINT` / `LLMD_BIG_MODEL` | `qwen2.5:14b` | High quality/long reasoning (≤32K) |
| `llmd-coding` | `${KUBEAI_ENDPOINT}/llmd/coding` | `OLLAMA_CODING_MODEL` (metadata only) | `command-r:35b-instruct` | Coding + tool use (function calling) |
| `llmd-ocr` | `${KUBEAI_ENDPOINT}/llmd/ocr` | `OLLAMA_OCR_MODEL` (metadata) | `llava:7b` | Multimodal/image-aware prompts |

> The `LLMD_*` environment variables now describe how the orchestrator
> labels requests before they hit KubeAI. They no longer point at local
> Ollama containers; instead the gateway fans out to the appropriate
> vLLM pools inside the cluster.

### Experimental Petals Aliases

| **Client Model Name** | **Resolved Backend** | **Environment Variable** | **Default Value** | **Notes** |
|----------------------|----------------------|--------------------------|-------------------|-----------|
| `petals-70b` | Petals swarm (P2P) | `PETALS_MODEL_NAME` | `NousResearch/Llama-2-70b-chat-hf` | Connects via `PETALS_COORDINATOR_ADDR` + DHT prefix |
| `petals-gateway` | Petals HTTP relay | `PETALS_GATEWAY_URL` | `http://petals-gateway.fluxibri.lan` | Optional HTTP proxy for restricted networks |

---

## Architecture Flow

```
Client Request
    ↓
API Server (:8100)
    ├─ Parses req.Model ("llmd-coding")
    ├─ Passes to QueryRequest.ModelName
    └─ Sends gRPC to Orchestrator
        ↓
Orchestrator (:9000)
    ├─ Calls resolveModelName("llmd-coding")
    │   └─ Returns `${KUBEAI_ENDPOINT}/llmd/coding`
    ├─ Attaches to Context (contextKeyExplicitModel)
    └─ Executes Worker Cascade
        ↓
Gateway Adapter
    ├─ Reads explicitModel from Context
    ├─ Sets job.Model = `${KUBEAI_ENDPOINT}/llmd/coding`
    └─ Calls KubeAI Gateway
        ↓
KubeAI Gateway (OpenAI-compatible)
    └─ Routes to the chosen vLLM pool
```

Petals requests follow the same pattern, but the resolved value is a
`petals://` target understood by the swarm helpers.

---

## Configuration Examples

### Development Setup (.env.local)

```bash
# Route everything through a local/staging KubeAI gateway
KUBEAI_ENDPOINT=http://localhost:8100/v1
OPENAI_API_BASE_URL=${KUBEAI_ENDPOINT}

# Hint the orchestrator about the default queues/models (metadata only)
LLMD_MICRO_MODEL="qwen2.5:0.5b"
LLMD_SMALL_MODEL="qwen2.5:3b"
LLMD_BIG_MODEL="qwen2.5:7b"
LLMD_MICRO_ENDPOINT="${KUBEAI_ENDPOINT}/llmd/micro"
LLMD_SMALL_ENDPOINT="${KUBEAI_ENDPOINT}/llmd/small"
LLMD_BIG_ENDPOINT="${KUBEAI_ENDPOINT}/llmd/big"
OLLAMA_CODING_MODEL="qwen2.5-coder:7b-instruct"
```

### Production Setup (.env)

```bash
# Production gateway (K3s)
KUBEAI_ENDPOINT=https://kubeai.fluxibri.lan/openai/v1
OPENAI_API_BASE_URL=${KUBEAI_ENDPOINT}

# Queue metadata used for dashboards and logging
LLMD_MICRO_MODEL="qwen2.5:3b"
LLMD_SMALL_MODEL="qwen2.5:7b"
LLMD_BIG_MODEL="qwen2.5:32b"
LLMD_MICRO_ENDPOINT="${KUBEAI_ENDPOINT}/llmd/micro"
LLMD_SMALL_ENDPOINT="${KUBEAI_ENDPOINT}/llmd/small"
LLMD_BIG_ENDPOINT="${KUBEAI_ENDPOINT}/llmd/big"
OLLAMA_CODING_MODEL="command-r:35b-instruct"
```

### Petals Setup (.env.local)

```bash
# Petals swarm (experimental)
PETALS_MODEL_NAME="NousResearch/Llama-2-70b-chat-hf"
PETALS_COORDINATOR_ADDR="petals.fluxibri.lan:31330"
PETALS_GATEWAY_URL="http://petals-gateway.fluxibri.lan"
```

### Cline Configuration (requires function calling)

```json
{
  "cline.customProviders": [{
    "name": "Fluxibri",
    "provider": "openai-compatible",
    "baseUrl": "https://kubeai.fluxibri.lan/openai/v1",
    "models": [
      {"name": "llmd-coding", "contextWindow": 131072}
    ]
  }]
}
```

**CRITICAL**: Cline **requires** function calling support. Use one of:
- `command-r:35b-instruct` (recommended, 128K context)
- `mixtral:8x7b-instruct` (high quality, 32K context)
- `hermes-2-pro-mistral:7b` (lightweight, 32K context)

DO NOT use `qwen2.5-coder:7b-instruct` for Cline - it **does not** support function calling.

---

## Mapping Rules (resolveModelName Function)

### Format 1: OpenAI-Style Tier Names

```go
switch modelName {
case "llmd-micro":
    return viper.GetString("LLMD_MICRO_MODEL") || "qwen2.5:0.5b"
case "llmd-small":
    return viper.GetString("LLMD_SMALL_MODEL") || "qwen2.5:7b"
case "llmd-big":
    return viper.GetString("LLMD_BIG_MODEL") || "qwen2.5:14b"
case "llmd-coding":
    return viper.GetString("OLLAMA_CODING_MODEL") || "qwen2.5-coder:7b-instruct"
case "llmd-ocr":
    return viper.GetString("OLLAMA_OCR_MODEL") || "llava:7b"
}
```

### Format 2: Direct Ollama Names (pass-through)

```go
// Client sends:
req.Model = "command-r:35b-instruct"

// Orchestrator uses directly:
job.Model = "command-r:35b-instruct"
```

### Format 3: HuggingFace Names (pass-through)

```go
// Client sends:
req.Model = "meta-llama/Llama-3.1-8B-Instruct"

// Orchestrator uses directly (if backend supports):
job.Model = "meta-llama/Llama-3.1-8B-Instruct"
```

---

## Troubleshooting

### Problem: Cline shows "Invalid API Response" or "No tool use"

**Cause**: Model does not support function calling (e.g., qwen2.5-coder)

**Solution**:
```bash
# Update .env.local
OLLAMA_CODING_MODEL="command-r:35b-instruct"

# Download model
docker exec fluxibri-ollama-1 ollama pull command-r:35b-instruct

# Restart API server
docker restart fluxibri-api_server-1

# Test
curl -s http://localhost:8100/v1/models | jq '.data[] | select(.id=="llmd-coding")'
```

### Problem: Model responses are too short (1-39 characters)

**Cause**: Wrong model being used (e.g., `qwen2.5:0.5b` instead of `qwen2.5-coder:7b-instruct`)

**Diagnosis**:
```bash
# Check API server logs for model selection
docker logs fluxibri-api_server-1 | grep -i "model_requested"
docker logs fluxibri-orchestrator-1 | grep -i "model_override"

# Verify Ollama has the model loaded
docker exec fluxibri-ollama-1 ollama list
```

**Solution**: Verify `OLLAMA_CODING_MODEL` matches downloaded model

### Problem: "Model not found" from Ollama

**Cause**: Model not downloaded in Ollama container

**Solution**:
```bash
# List available models
docker exec fluxibri-ollama-1 ollama list

# Pull missing model
docker exec fluxibri-ollama-1 ollama pull qwen2.5-coder:7b-instruct

# Verify
docker exec fluxibri-ollama-1 ollama list | grep qwen2.5-coder
```

### Problem: Model override not working

**Diagnosis**:
```bash
# Check if model_name reaches orchestrator
docker logs fluxibri-api_server-1 | grep "model_requested"
# Expected: "model_requested":"llmd-coding"

# Check if resolveModelName succeeds
docker logs fluxibri-orchestrator-1 | grep "MODEL_SELECTION"
# Expected: "resolved_model":"qwen2.5-coder:7b-instruct"

# Check if job receives model
docker logs fluxibri-orchestrator-1 | grep "MODEL_OVERRIDE"
# Expected: "model_override":"qwen2.5-coder:7b-instruct"
```

**Solution**: Check for typos in `.env.local` and rebuild images

---

## Testing

### Verify Model Mapping

```bash
# 1. Test API endpoint returns correct models
curl -s http://localhost:8100/v1/models | jq '.data[] | {id, object, owned_by}'

# Expected output:
# {"id": "llmd-micro", "object": "model", "owned_by": "fluxibri"}
# {"id": "llmd-coding", "object": "model", "owned_by": "fluxibri"}

# 2. Test with explicit model selection
curl -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "llmd-coding",
    "messages": [{"role": "user", "content": "Write a Python hello world"}],
    "stream": false
  }' | jq '.choices[0].message.content'

# 3. Check orchestrator logs for model resolution
docker logs fluxibri-orchestrator-1 --tail=100 | grep -E "MODEL_SELECTION|MODEL_OVERRIDE"
```

### Benchmark Model Performance

```bash
# Small query (should use micro tier if no explicit model)
time ./fluxibri ask "What is 2+2?"

# Code query with explicit model
time curl -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "llmd-coding",
    "messages": [{"role": "user", "content": "Write a factorial function in Python"}]
  }' | jq -r '.choices[0].message.content'
```

---

## References

- **Proto Definition**: `proto/fluxibri/orchestrator/grpc_api.proto` (line 28-30)
- **Resolver Function**: `pkg/orchestrator/server.go:resolveModelName()`
- **Context Key**: `pkg/orchestrator/server.go:contextKeyExplicitModel`
- **Worker Cascade**: `pkg/orchestrator/worker_cascade.go` (lines 314-343, 1390-1408, 1499-1530)
- **Backend Interface**: `pkg/orchestrator/inference_backend.go:GenerateRequest.Model`

---

## Changelog

- **2025-11-11**: Consolidated backend mappings
  - Documented KubeAI gateway routes as the only production backend
  - Added Petals swarm aliases and env variables
  - Clarified configuration samples for gateway vs. swarm usage
- **2025-10-28**: Initial version (Cline integration support)
  - Added `QueryRequest.model_name` proto field
  - Implemented `resolveModelName()` mapping function
  - Propagated model through Context → Job → Backend
  - Documented OpenAI-style tier names → Ollama model mappings
