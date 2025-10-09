---
title: "Multi-Backend Quick Start"
summary: Quick guide to test the multi-backend inference system
updated: 2025-10-09
---

# Multi-Backend Quick Start

This guide shows how to quickly test the new multi-backend inference system.

## Prerequisites

- Fluxibri built and configured (`./scripts/quickstart.sh` completed)
- For vLLM/SGLang: NVIDIA GPU with CUDA support
- Hugging Face token set in `.env` (`HF_TOKEN`)

## Option 1: Test with llama.cpp (Default)

The easiest way to test - works on any hardware (CPU, Vulkan, CUDA):

```bash
# 1. Ensure backend selector is disabled (default mode)
echo "ENABLE_BACKEND_SELECTOR=0" >> .env.local

# 2. Start Fluxibri
./fluxibri up --quick

# 3. Test inference
./fluxibri ask "Hello, test the llama.cpp backend"
```

## Option 2: Test with vLLM (NVIDIA GPUs only)

High-performance inference (71% faster than llama.cpp):

```bash
# 1. Configure vLLM in .env.local
cat >> .env.local << 'EOF'
ENABLE_BACKEND_SELECTOR=1
BACKEND_SELECTION_MODE=performance
VLLM_MODEL=mistralai/Mistral-7B-Instruct-v0.2
VLLM_PORT=8000
VLLM_GPU_MEMORY=0.9
EOF

# 2. Start vLLM server
docker compose --profile backends up -d vllm_server

# 3. Wait for model download and warmup (2-5 minutes first time)
docker logs -f vllm_server

# 4. Test vLLM endpoint
curl http://localhost:8000/v1/models

# 5. Start Fluxibri workers (they will auto-select vLLM)
./fluxibri up --quick

# 6. Test inference
./fluxibri ask "Test vLLM backend performance"
```

## Option 3: Test with SGLang (Structured outputs)

Best for JSON/schema-based generation:

```bash
# 1. Configure SGLang in .env.local
cat >> .env.local << 'EOF'
ENABLE_BACKEND_SELECTOR=1
SGLANG_MODEL=meta-llama/Llama-3.1-8B-Instruct
SGLANG_PORT=30000
EOF

# 2. Start SGLang server
docker compose --profile backends up -d sglang_server

# 3. Wait for warmup
docker logs -f sglang_server

# 4. Test SGLang endpoint
curl http://localhost:30000/health

# 5. Start Fluxibri
./fluxibri up --quick

# 6. Test structured output
./fluxibri ask "Generate JSON: {\"name\": \"test\", \"value\": 123}"
```

## Option 4: Programmatic Backend Selection

Test the backend selector directly in Go code:

```go
package main

import (
    "context"
    "fmt"
    "github.com/mfahsold/fluxibri_core/pkg/backends"
)

func main() {
    // Create selector with default profiles
    selector := backends.NewBackendSelector(
        backends.DefaultProfiles(),
        backends.BackendLlamaCpp, // fallback
    )

    // Test voice mode selection (prefers low latency)
    voiceCriteria := backends.SelectionCriteria{
        QueryComplexity: 0.3,
        AvailableDevices: []string{"cuda"},
        MaxLatencyMS: 50,
        VoiceMode: true,
    }
    
    backend, err := selector.SelectBackend(context.Background(), voiceCriteria)
    if err != nil {
        panic(err)
    }
    fmt.Printf("Voice mode selected: %s\n", backend)
    
    // Test structured output selection
    structuredCriteria := backends.SelectionCriteria{
        QueryComplexity: 0.6,
        AvailableDevices: []string{"cuda"},
        RequiredFeatures: []string{"structured_output"},
    }
    
    backend, err = selector.SelectBackend(context.Background(), structuredCriteria)
    if err != nil {
        panic(err)
    }
    fmt.Printf("Structured output selected: %s\n", backend)
}
```

Save as `test_selector.go` and run:

```bash
go run test_selector.go
```

Expected output:
```
Voice mode selected: vllm
Structured output selected: sglang
```

## Verifying Backend Selection

Check which backend is actually being used:

```bash
# Check worker logs
docker logs worker_big 2>&1 | grep -i backend

# Check orchestrator routing
docker logs orchestrator 2>&1 | grep -i "selected backend"

# Query Prometheus metrics
curl http://localhost:9090/api/v1/query?query=backend_requests_total
```

## Troubleshooting

### vLLM won't start

```bash
# Check GPU availability
nvidia-smi

# Check vLLM logs
docker logs vllm_server

# Common issues:
# - Out of VRAM: Reduce VLLM_GPU_MEMORY (try 0.7)
# - CUDA version mismatch: Update NVIDIA drivers
# - Model download failed: Check HF_TOKEN
```

### SGLang errors

```bash
# Check logs
docker logs sglang_server

# Verify model exists
ls -lh ~/fluxibri-models/meta-llama-3.1-8b-instruct/

# Test endpoint directly
curl -X POST http://localhost:30000/generate \
  -H "Content-Type: application/json" \
  -d '{"text": "Hello", "sampling_params": {"max_new_tokens": 10}}'
```

### Backend selector not working

```bash
# Verify env vars
grep ENABLE_BACKEND_SELECTOR .env.local

# Check backend registry file exists
ls -la deploy/config/backends.yaml

# Test selector manually
go run docs/technical/guides/Multi_Backend_Quick_Start.md  # see Option 4
```

## Performance Comparison

Run a quick benchmark to compare backends:

```bash
# Test llama.cpp (baseline)
time ./fluxibri ask "Write a haiku about AI"

# Test vLLM (should be ~70% faster)
ENABLE_BACKEND_SELECTOR=1 BACKEND_SELECTION_MODE=performance \
  time ./fluxibri ask "Write a haiku about AI"

# Test SGLang (best for structured outputs)
ENABLE_BACKEND_SELECTOR=1 BACKEND_SELECTION_MODE=auto \
  time ./fluxibri ask "Generate JSON: {\"topic\": \"AI\", \"lines\": 3}"
```

## Next Steps

- Read full documentation: `docs/technical/guides/Multi_Backend_Usage.md`
- Review backend profiles: `deploy/config/backends.yaml`
- See implementation details: `docs/technical/architecture/Multi_Backend_Implementation_Summary.md`
- Integration tests: `tests/integration/backends_test.go` (TODO)

## Environment Variables Reference

| Variable | Default | Description |
|----------|---------|-------------|
| `ENABLE_BACKEND_SELECTOR` | `0` | Enable intelligent backend selection |
| `BACKEND_SELECTION_MODE` | `auto` | Selection mode: auto, manual, performance, energy |
| `DEFAULT_BACKEND` | `llama.cpp` | Fallback backend |
| `VLLM_ENDPOINT` | `http://localhost:8000` | vLLM server URL |
| `SGLANG_ENDPOINT` | `http://localhost:30000` | SGLang server URL |
| `WORKER_BIG_BACKEND` | _(empty)_ | Override for big worker |
| `BACKEND_REGISTRY_FILE` | `deploy/config/backends.yaml` | Backend profiles |

See `.env.example` for complete list.
