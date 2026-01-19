# LLM API Usage (llama-box)

Guide for using the local LLM inference API in the cluster.

**Status: PRODUCTION** - 7/8 worker nodes operational.

## API Endpoints

Each worker node runs an independent llama-server with OpenAI-compatible API:

| Node | Endpoint | Architecture |
|------|----------|--------------|
| codeai-fluxibriserver | `http://192.168.1.16:50051` | AMD64 |
| codeai-worker-amd64 | `http://192.168.1.37:50051` | AMD64 |
| codeaijetson-desktop | `http://192.168.1.15:50051` | ARM64 |
| raspillm8850 | `http://192.168.1.12:50051` | ARM64 |
| codeai | `http://192.168.1.240:50051` | AMD64 |
| codeai-esprimo-q958 | `http://192.168.1.157:50051` | AMD64 |

Set your preferred endpoint:
```bash
export LLM_API="http://192.168.1.16:50051"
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
    base_url="http://192.168.1.16:50051/v1",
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
export LLM_API="http://192.168.1.16:50051"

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

# Check if worker is listening
curl -s http://192.168.1.16:50051/health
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

## See Also

- [DEVELOPER_QUICKSTART.md](../../DEVELOPER_QUICKSTART.md) - Build environment setup
- [LLM Inference Stack Guide](../../3_reference/LLM_Inference_Stack_Guide.md) - Full documentation
- [llama-box Migration](../../../deploy/k3s/llama-box/MIGRATION.md) - Architecture details
