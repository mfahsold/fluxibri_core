---
title: "LLM API Usage (llama-box Fleet)"
summary: "Canonical usage patterns and endpoint guidance for Fluxibri's tiered LLM API"
updated: 2026-03-07
---

# LLM API Usage (llama-box Fleet)

Guide for using the local LLM inference API in the cluster. Fluxibri provides a tiered model architecture to balance reasoning capability, multimodal features, and energy efficiency.

**Status: PRODUCTION (Multi-Tier)** - Inference fleet with Eco, Performance, and Distributed tiers operational.

## Canonical Usage (When to Use What)

| You are... | Use | Why |
| :--- | :--- | :--- |
| **In-cluster app or pod** | LiteLLM Unified Proxy (`litellm:4000`) | Single entry point, automatic tier routing, auth via `$LITELLM_API_KEY` |
| **Dev workstation** | NodePort discovery (see [External Access](#external-access-dynamic-discovery)) | Dynamic port lookup, no hardcoded IPs |
| **Debugging a specific tier** | Direct tier ClusterIP (see [Direct Tier Access](#direct-tier-access-in-cluster)) | Bypass proxy for latency profiling or tier-specific troubleshooting |

> **Rule of thumb:** Always use the Unified Proxy unless you have a specific reason to bypass it (e.g., profiling a single tier or debugging routing issues).

## Inference Tiers

Fluxibri serves models across three distinct functional tiers:

| Tier | Service | Model Class | Best For... | Energy Profile |
| :--- | :--- | :--- | :--- | :--- |
| **Eco** | `llama-box-api-eco` | Small (0.5B) | Fast classification, simple logic, low power | Very Low |
| **Performance** | `llama-box-api-performance` | 2B-VL (vision) | Standard reasoning, GPU speed | Medium |
| **Distributed** | `llama-box-api-distributed` | Large (32B) | Deep reasoning, sharded inference, complex tasks | High |

## Architecture Overview

The LLM stack uses **llama-box** (llama.cpp server) in a heterogeneous configuration:

- **Eco (Single-Node CPU)**: Optimized for 24/7 background tasks on CPU nodes.
- **Performance (GPU Offload)**: Runs **Qwen2-VL-2B** on Jetson for fast reasoning. Supports vision (`mmproj`) for image and video analysis.
- **Distributed (RPC-Based)**: Shards heavy weights (32B) across the entire cluster using RPC workers.

## Model Selection (DRY)

Model inventory is runtime state. Do **not** hardcode model names in docs or apps.
Always query the API if you need to verify which backend is active:

```bash
# Recommended: Query via Unified Proxy
curl -s http://litellm.llama-box-system.svc.cluster.local:4000/v1/models \
  -H "Authorization: Bearer $LITELLM_API_KEY" | jq '.data[].id'
```

For canonical endpoint references, see:

- [docs/3_reference/Service_Endpoints.md](../../3_reference/Service_Endpoints.md)

## API Endpoints

The recommended way to access LLMs is through the **LiteLLM Unified Proxy**. It provides a single entry point and abstracts the tiered architecture.

### Recommended (Unified Proxy)

| Endpoint | Auth | Notes |
| :--- | :--- | :--- |
| `http://litellm.llama-box-system.svc.cluster.local:4000/v1` | `$LITELLM_API_KEY` | Entry point for all tiers |

### Direct Tier Access (In-Cluster)

If you need to bypass the proxy, use the tier-specific Services:

```bash
# Eco Tier
LLM_API_ECO="http://llama-box-api-eco.llama-box-system.svc.cluster.local:8080"

# Performance Tier (Vision)
LLM_API_PERF="http://llama-box-api-performance.llama-box-system.svc.cluster.local:8080"

# Distributed Tier (High Reasoning)
LLM_API_DIST="http://llama-box-api-distributed.llama-box-system.svc.cluster.local:8080"
```

### Cross-Namespace Access (In-Cluster Pods)

For pods in other namespaces (e.g., `montage-ai`) accessing the Unified Proxy:

```bash
# Service DNS (from any namespace)
LITELLM_URL="http://litellm.llama-box-system.svc.cluster.local:4000/v1"

# Auth
LITELLM_API_KEY="$LITELLM_API_KEY"  # from Secret or env

# Verify connectivity
curl -s "$LITELLM_URL/models" -H "Authorization: Bearer $LITELLM_API_KEY" | jq '.data[].id'
```

For local debugging via port-forward:

```bash
kubectl port-forward -n llama-box-system svc/litellm 4000:4000
curl -s http://localhost:4000/v1/models -H "Authorization: Bearer $LITELLM_API_KEY"
```

### External Access (dynamic discovery)

To access a tier from a dev machine through the cluster NodePort:

```bash
NODE_IP=$(kubectl get nodes -o jsonpath='{.items[0].status.addresses[?(@.type=="InternalIP")].address}')

# Discover NodePorts dynamically
PORT_ECO=$(kubectl get svc -n llama-box-system llama-box-api-eco -o jsonpath='{.spec.ports[0].nodePort}')
PORT_PERF=$(kubectl get svc -n llama-box-system llama-box-api-performance -o jsonpath='{.spec.ports[0].nodePort}')
PORT_DIST=$(kubectl get svc -n llama-box-system llama-box-api-distributed -o jsonpath='{.spec.ports[0].nodePort}')
```

---

## Chat Completions

### Performance Tier (Vision-Capable)

The Performance tier runs Qwen2-VL-2B on Jetson for fast multimodal reasoning.

> Vision (`mmproj`) is fully operational. To check capabilities: `curl -s $LLM_API_PERF/v1/models | jq '.data[0]'`.

**Image Analysis:**

```bash
# Verify model name first
MODEL_ID=$(curl -s $LLM_API_PERF/v1/models | jq -r '.data[0].id')

curl -s $LLM_API_PERF/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d "{
    \"model\": \"$MODEL_ID\",
    \"messages\": [
      {
        \"role\": \"user\",
        \"content\": [
          {\"type\": \"text\", \"text\": \"What is in this image?\"},
          {\"type\": \"image_url\", \"image_url\": {\"url\": \"https://upload.wikimedia.org/wikipedia/commons/thumb/d/dd/Gfp-wisconsin-madison-the-nature-boardwalk.jpg/2560px-Gfp-wisconsin-madison-the-nature-boardwalk.jpg\"}}
        ]
      }
    ]
  }"
```

**Video Analysis (Frame Extraction Strategy):**

Qwen2-VL supports video understanding by processing a sequence of frames.

1. **Extract Frames**: Use `ffmpeg` to sample keyframes (e.g., 1 frame per second).
2. **Send as Image Sequence**: Pass the frames as multiple `image_url` items in the content array.

```bash
# 1. Extract frames (example)
ffmpeg -i input.mp4 -vf "fps=1,scale=320:-1" -q:v 2 frames/out_%03d.jpg

# 2. Construct Payload (Conceptual)
# {
#   "role": "user",
#   "content": [
#     {"type": "text", "text": "Describe the events in this video."},
#     {"type": "image_url", "image_url": "data:image/jpeg;base64,...(frame1)..."},
#     {"type": "image_url", "image_url": "data:image/jpeg;base64,...(frame2)..."},
#     ...
#   ]
# }
```

### Distributed Tier (System-Level Reasoner)

Use this for complex analysis or planning tasks:

```bash
curl -s $LLM_API_DIST/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "<model-id>",
    "messages": [
      {"role": "user", "content": "Conduct a qualitative audit of the Kademlia routing logic."}
    ],
    "temperature": 0.1
  }'
```

### Streaming Response

```bash
curl -sN $LLM_API/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "<model-id>",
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

# Set LLM_API before running (see API Endpoint section)
client = OpenAI(
  base_url=f"{os.environ['LLM_API']}/v1",
  api_key="not-needed"
)

# Chat completion (Discover model - DRY)
models = requests.get(f"{os.environ['LLM_API']}/v1/models").json()
model_id = models["data"][0]["id"]

response = client.chat.completions.create(
    model=model_id,
    messages=[{"role": "user", "content": "Hello!"}],
    max_tokens=100
)
print(response.choices[0].message.content)

# Streaming
stream = client.chat.completions.create(
    model=model_id,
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
    "model": "<model-id>",
    "prompt": "The capital of Germany is",
    "max_tokens": 50,
    "temperature": 0.0
  }' | jq -r '.choices[0].text'
```

---

## Parameters

| Parameter | Type | Default | Description |
| --------- | ---- | ------- | ----------- |
| `model` | string | - | Model name (e.g., discover via v1/models) |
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
# LLM API Endpoint
# In-cluster: derive via kubectl (see above)
# External: use dynamic discovery (see above)
# export LLM_API="http://<node-ip>:<node-port>"

# Quick chat request
llm() {
  curl -s $LLM_API/v1/chat/completions \
    -H "Content-Type: application/json" \
    -d "{
      \"model\": \"<model-id>\",
      \"messages\": [{\"role\": \"user\", \"content\": \"$*\"}]
    }" | jq -r '.choices[0].message.content'
}

# Streaming chat
llms() {
  curl -sN $LLM_API/v1/chat/completions \
    -H "Content-Type: application/json" \
    -d "{
      \"model\": \"<model-id>\",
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
      \"model\": \"<model-id>\",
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

# Check if the external NodePort is listening (discover dynamically)
NODE_IP=$(kubectl get nodes -o jsonpath='{.items[0].status.addresses[?(@.type=="InternalIP")].address}')
NODE_PORT=$(kubectl get svc -n llama-box-system llama-box-api-distributed -o jsonpath='{.spec.ports[0].nodePort}')
curl -s "http://${NODE_IP}:${NODE_PORT}/health"
```

### Model download issues

```bash
# Check worker logs for download progress
kubectl logs -n llama-box-system <worker-pod> | grep -i "download\|model"
```

### Slow responses

Check which architecture you're using - ARM64 is slower than AMD64:

| Architecture | Speed |
| ------------ | ----- |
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

## Canonical Discovery Snippet (Portable)

Use this pattern in scripts and CI to avoid hardcoding model IDs or endpoints.

### Cluster-Internal (Pod/Job)

```bash
# 1. Pick a tier (distributed, performance, or eco)
TIER="distributed"

# 2. Get endpoint and model ID dynamically
export OPENAI_API_BASE="http://llama-box-api-${TIER}.llama-box-system.svc.cluster.local:8080/v1"
export OPENAI_MODEL=$(curl -s "${OPENAI_API_BASE}/models" | jq -r '.data[0].id')

echo "Using Model: $OPENAI_MODEL at $OPENAI_API_BASE"
```

### External (Dev Machine)

```bash
# Pick a tier
TIER="distributed"

# Discover NodePort + IP
NODE_IP=$(kubectl get nodes -o jsonpath='{.items[0].status.addresses[?(@.type=="InternalIP")].address}')
PORT=$(kubectl get svc -n llama-box-system "llama-box-api-${TIER}" -o jsonpath='{.spec.ports[0].nodePort}')

export OPENAI_API_BASE="http://${NODE_IP}:${PORT}/v1"
export OPENAI_MODEL=$(curl -s "${OPENAI_API_BASE}/models" | jq -r '.data[0].id')

echo "Using Model: $OPENAI_MODEL at $OPENAI_API_BASE"
```

---

## See Also

- [DEVELOPER_QUICKSTART.md](../../../DEVELOPER_QUICKSTART.md) - Build environment setup
- [LLM Inference Stack Guide](../../3_reference/LLM_Inference_Stack_Guide.md) - Full documentation
- [llama-box Migration](../../../deploy/k3s/llama-box/MIGRATION.md) - Architecture details
- [RPC Testing Guide](../../../deploy/k3s/llama-box/RPC-TESTING.md) - RPC distributed inference testing
