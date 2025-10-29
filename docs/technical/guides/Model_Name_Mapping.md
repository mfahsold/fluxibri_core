---
title: "Model Name Mapping Guide"
summary: Complete reference for OpenAI-style model names to backend model mappings in Fluxibri
updated: 2025-10-28
---

# Model Name Mapping Guide

**Purpose**: This document explains how Fluxibri maps client-provided model names (OpenAI-style like `llmd-coding`) to actual backend model identifiers (Ollama like `qwen2.5-coder:7b-instruct`).

**Added**: 2025-10-28 for Cline integration (GitHub Copilot coding assistant compatibility)

**Key Files**:
- `proto/fluxibri/orchestrator/grpc_api.proto` - `QueryRequest.model_name` field definition
- `pkg/orchestrator/server.go` - `resolveModelName()` function
- `pkg/orchestrator/worker_cascade.go` - Model propagation to inference backends

---

## Quick Reference

### OpenAI-Style Names → Ollama Models

| **Client Model Name** | **Resolved Ollama Model** | **Environment Variable** | **Default Value** | **Use Case** |
|----------------------|---------------------------|--------------------------|-------------------|--------------|
| `llmd-micro` | `qwen2.5:0.5b` | `LLMD_MICRO_MODEL` | `qwen2.5:0.5b` | Fast, simple queries (8K context) |
| `llmd-small` | `qwen2.5:7b` | `LLMD_SMALL_MODEL` | `qwen2.5:7b` | Balanced (16K context) - **DEFAULT** |
| `llmd-big` | `qwen2.5:14b` | `LLMD_BIG_MODEL` | `qwen2.5:14b` | High-quality, complex queries (32K context) |
| `llmd-coding` | `qwen2.5-coder:7b-instruct` | `OLLAMA_CODING_MODEL` | `qwen2.5-coder:7b-instruct` | Code generation, debugging (131K context) |
| `llmd-ocr` | `llava:7b` | `OLLAMA_OCR_MODEL` | `llava:7b` | Multimodal image understanding (4K context) |

### Alternative Models (for reference)

| **Ollama Model** | **Parameters** | **Context** | **Special Features** | **When to Use** |
|------------------|----------------|-------------|----------------------|-----------------|
| `command-r:35b-instruct` | 35B | 128K | Function calling, JSON mode | Cline/agentic workflows requiring tool use |
| `mixtral:8x7b-instruct` | 47B | 32K | MoE architecture, multilingual | High-quality answers, code |
| `hermes-2-pro-mistral:7b` | 7B | 32K | Function calling optimized | Lightweight tool calling |
| `qwen2.5:14b` | 14B | 32K | General purpose, math | Complex reasoning |
| `codegemma:7b` | 7B | 8K | Code-focused | Alternative coding model |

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
    │   └─ Returns "qwen2.5-coder:7b-instruct"
    ├─ Attaches to Context (contextKeyExplicitModel)
    └─ Executes Worker Cascade
        ↓
Worker Cascade (worker_cascade.go)
    ├─ Reads explicitModel from Context
    ├─ Sets job.Model = "qwen2.5-coder:7b-instruct"
    └─ Passes to Backend
        ↓
Ollama Backend (:11434)
    └─ Runs inference with specified model
```

---

## Configuration Examples

### Development Setup (.env.local)

```bash
# Use smaller, faster models for development
LLMD_MICRO_MODEL="qwen2.5:0.5b"
LLMD_SMALL_MODEL="qwen2.5:3b"
LLMD_BIG_MODEL="qwen2.5:7b"
OLLAMA_CODING_MODEL="qwen2.5-coder:7b-instruct"
OLLAMA_OCR_MODEL="llava:7b"
```

### Production Setup (.env)

```bash
# Use high-quality models for production
LLMD_MICRO_MODEL="qwen2.5:3b"
LLMD_SMALL_MODEL="qwen2.5:7b"
LLMD_BIG_MODEL="qwen2.5:32b"
OLLAMA_CODING_MODEL="command-r:35b-instruct"  # Function calling support
OLLAMA_OCR_MODEL="llava:13b"
```

### Cline Configuration (requires function calling)

```json
{
  "cline.customProviders": [{
    "name": "Fluxibri",
    "provider": "openai-compatible",
    "baseUrl": "http://localhost:8100/v1",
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

- **2025-10-28**: Initial version (Cline integration support)
  - Added `QueryRequest.model_name` proto field
  - Implemented `resolveModelName()` mapping function
  - Propagated model through Context → Job → Backend
  - Documented OpenAI-style tier names → Ollama model mappings
