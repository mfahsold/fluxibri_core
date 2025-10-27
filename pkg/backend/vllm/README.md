---
title: "vLLM Backend Adapter"
summary: "HTTP adapter for vLLM inference server integration with Fluxibri orchestrator"
updated: 2025-10-27
---

## Overview

The vLLM backend adapter provides integration between Fluxibri's orchestrator and vLLM inference servers, supporting:

- **OpenAI-compatible API** (`/v1/chat/completions`, `/v1/models`)
- **Streaming and non-streaming** responses
- **GPU acceleration** with CUDA/ROCm
- **Advanced features**: FlashAttention, PagedAttention, continuous batching

## Architecture

```text
Orchestrator (backend_selector.go)
    ↓
VLLMAdapter (pkg/backend/vllm/adapter.go)
    ↓
HTTP Client → vLLM Server (localhost:8000 or K8s service)
```

## Configuration

Environment variables:

```bash
# vLLM server endpoint
VLLM_ENDPOINT=http://localhost:8000

# Backend selection
FLUXIBRI_BACKEND=vllm  # or localai, ollama

# GPU configuration (for vLLM)
VLLM_GPU_MEMORY_UTILIZATION=0.9
VLLM_MAX_MODEL_LEN=4096
VLLM_TENSOR_PARALLEL_SIZE=1
```

## Usage

### Docker Compose

Add vLLM service to `deploy/compose/docker-compose.yml`:

```yaml
services:
  vllm:
    image: vllm/vllm-openai:latest
    ports:
      - "8000:8000"
    environment:
      - MODEL_NAME=meta-llama/Llama-3.1-8B-Instruct
    deploy:
      resources:
        reservations:
          devices:
            - driver: nvidia
              count: 1
              capabilities: [gpu]
```

### Kubernetes

Use llm-d Helm charts for production deployment:

```bash
# Install prerequisites
cd third_party/llm-d/guides/prereq/client-setup
./install-deps.sh

# Deploy vLLM with InferencePool
cd ../../guides/inference-scheduling
helmfile apply -n fluxibri-system
```

## Implementation Status

- [x] HTTP client structure
- [x] OpenAI API compatibility
- [ ] Streaming support (in progress)
- [ ] Health checks
- [ ] Metrics collection
- [ ] Error handling
- [ ] Integration tests

## References

- [vLLM Documentation](https://docs.vllm.ai/)
- [llm-d Integration Guide](https://github.com/llm-d/llm-d)
- [OpenAI API Spec](https://platform.openai.com/docs/api-reference)
