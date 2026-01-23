# LLM API Usage (llama-box)

Guide for using the local LLM inference API in the cluster.

**Status: PRODUCTION** - Single-node inference operational.

## Architecture Overview

The LLM stack uses **llama-box** (llama.cpp server) with an RPC-based architecture:

- **Single-node mode (Stable)**: Each worker runs an independent llama-server instance
- **RPC Distributed mode (Experimental)**: RPC coordinator distributes layers across RPC workers

**Current Model**: Qwen 0.5B (`qwen2-0.5b-instruct-q4_k_m.gguf`)

> **Note**: RPC distributed inference is experimental. A patch is in progress to replace
> `GGML_ASSERT` crashes with graceful error handling for network failures. Single-node
> inference is stable and recommended for production use.

## API Endpoint

The LLM API is exposed via NodePort on all cluster nodes:

```bash
# Primary endpoint (any node works)
export LLM_API="http://192.168.1.16:30080"

# Alternative nodes
# http://192.168.1.37:30080  (codeai-worker-amd64)
# http://192.168.1.240:30080 (codeai)
```

### Cluster-Internal Access
```bash
# Service DNS
http://llama-rpc-api.llama-box-system.svc.cluster.local:8080
```

## Quick Test

```bash
# Check API status
curl -s $LLM_API/health

# List available models
curl -s $LLM_API/v1/models | jq
```

---

## Chat Completions (OpenAI-compatible)

### Simple Request

```bash
curl -s $LLM_API/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "qwen",
    "messages": [
      {"role": "user", "content": "Explain Kubernetes in one sentence."}
    ]
  }' | jq '.choices[0].message.content'
```

### With System Prompt

```bash
curl -s $LLM_API/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "qwen",
    "messages": [
      {"role": "system", "content": "You are a helpful coding assistant."},
      {"role": "user", "content": "Write a Python function that checks if a number is prime."}
    ],
    "temperature": 0.7,
    "max_tokens": 500
  }' | jq -r '.choices[0].message.content'
```

### Streaming Response

```bash
curl -sN $LLM_API/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "qwen",
    "messages": [
      {"role": "user", "content": "Count from 1 to 10."}
    ],
    "stream": true
  }'
```

---

## Python SDK

```python
from openai import OpenAI

# Connect to any worker
client = OpenAI(
    base_url="http://192.168.1.16:30080/v1",
    api_key="not-needed"
)

# Chat completion
response = client.chat.completions.create(
    model="qwen",
    messages=[{"role": "user", "content": "Hello!"}],
    max_tokens=100
)
print(response.choices[0].message.content)

# Streaming
stream = client.chat.completions.create(
    model="qwen",
    messages=[{"role": "user", "content": "Tell me a story"}],
    stream=True
)
for chunk in stream:
    if chunk.choices[0].delta.content:
        print(chunk.choices[0].delta.content, end="")
```

---

## Completions (Legacy)

```bash
curl -s $LLM_API/v1/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "qwen",
    "prompt": "The capital of Germany is",
    "max_tokens": 50,
    "temperature": 0.0
  }' | jq -r '.choices[0].text'
```

---

## Parameters

| Parameter | Type | Default | Description |
|-----------|------|---------|-------------|
| `model` | string | - | Model name (e.g., "qwen") |
| `messages` | array | - | Chat history with role/content |
| `temperature` | float | 0.8 | Creativity (0.0 = deterministic) |
| `max_tokens` | int | -1 | Max output tokens (-1 = unlimited) |
| `top_p` | float | 0.95 | Nucleus sampling |
| `stream` | bool | false | Enable streaming output |
| `stop` | array | null | Stop sequences |

---

## Bash Functions for Quick Access

Add to your `~/.bashrc`:

```bash
# LLM API Endpoint (pick any worker)
export LLM_API="http://192.168.1.16:30080"

# Quick chat request
llm() {
  curl -s $LLM_API/v1/chat/completions \
    -H "Content-Type: application/json" \
    -d "{
      \"model\": \"qwen\",
      \"messages\": [{\"role\": \"user\", \"content\": \"$*\"}]
    }" | jq -r '.choices[0].message.content'
}

# Streaming chat
llms() {
  curl -sN $LLM_API/v1/chat/completions \
    -H "Content-Type: application/json" \
    -d "{
      \"model\": \"qwen\",
      \"messages\": [{\"role\": \"user\", \"content\": \"$*\"}],
      \"stream\": true
    }" | grep -oP '(?<="content":")[^"]*' | tr -d '\n'
  echo
}

# Code assistant
llmcode() {
  curl -s $LLM_API/v1/chat/completions \
    -H "Content-Type: application/json" \
    -d "{
      \"model\": \"qwen\",
      \"messages\": [
        {\"role\": \"system\", \"content\": \"You are an experienced software developer. Respond concisely with code.\"},
        {\"role\": \"user\", \"content\": \"$*\"}
      ],
      \"temperature\": 0.3
    }" | jq -r '.choices[0].message.content'
}
```

Usage:
```bash
llm "What is a Kubernetes Pod?"
llms "Count from 1 to 5"
llmcode "Python: HTTP GET request with requests library"
```

---

## Troubleshooting

### API not reachable

```bash
# Check pod status
kubectl get pods -n llama-box-system -o wide

# View logs
kubectl logs -n llama-box-system -l app=llama-box

# Check if the external NodePort is listening (use any cluster node IP)
export LLM_API_URL="http://<node-ip>:30080"
curl -s "$LLM_API_URL/health"
```

### Model download issues

```bash
# Check worker logs for download progress
kubectl logs -n llama-box-system <worker-pod> | grep -i "download\|model"
```

### Slow responses

Check which architecture you're using - ARM64 is slower than AMD64:

| Architecture | Speed |
|--------------|-------|
| AMD64 (x86) | ~100-108 tok/s |
| ARM64 (Jetson) | ~37 tok/s |
| ARM64 (Pi) | ~30 tok/s |

---

## RPC Distributed Mode (Experimental)

For workloads requiring larger models than single-node memory allows:

```bash
# Deploy RPC stack (recommended via Makefile)
make deploy-llama-box-rpc

# Or via Kustomize
kubectl apply -k deploy/k3s/llama-box/rpc/

# Switch between modes
make switch-llama-box-rpc
make switch-llama-box-single

# Check coordinator status
kubectl -n llama-box-system get pods -l component=rpc-coordinator

# Check worker status
kubectl -n llama-box-system get pods -l component=rpc-worker
```

**Important**: RPC distributed mode is under active development. A graceful error handling patch is being developed to replace `GGML_ASSERT` crashes with proper error codes when RPC workers become unreachable due to network failures.

For detailed RPC testing instructions, see [RPC-TESTING.md](../../../deploy/k3s/llama-box/RPC-TESTING.md).

---

## See Also

- [DEVELOPER_QUICKSTART.md](../../DEVELOPER_QUICKSTART.md) - Build environment setup
- [LLM Inference Stack Guide](../../3_reference/LLM_Inference_Stack_Guide.md) - Full documentation
- [llama-box Migration](../../../deploy/k3s/llama-box/MIGRATION.md) - Architecture details
- [RPC Testing Guide](../../../deploy/k3s/llama-box/RPC-TESTING.md) - RPC distributed inference testing
