---
title: "Fluxibri API Reference"
summary: "Complete API reference for Fluxibri v0.0.1 - Single Source of Truth"
version: "v0.0.1"
status: "AUTHORITATIVE - Single Source of Truth"
updated: "2025-10-28"
---

# 📚 Fluxibri API Reference

**Status:** ✅ **Single Source of Truth** for Fluxibri v0.0.1 API
**Version:** v0.0.1
**Last Updated:** October 26, 2025
**Implementation Progress:** 87% Complete

> **Quick Links:**
> [README.md](README.md) | [ARCHITECTURE_CURRENT.md](ARCHITECTURE_CURRENT.md) | [INDEX.md](INDEX.md)

---

## Table of Contents

1. [Overview](#overview)
2. [OpenAI-Compatible REST API](#openai-compatible-rest-api)
   - [Authentication](#authentication)
   - [Chat Completions](#post-v1chatcompletions)
   - [Embeddings](#post-v1embeddings)
   - [Audio Transcriptions](#post-v1audiotranscriptions)
   - [Voice Orders](#post-apiv1voice-order)
   - [Health & Status](#health-and-status-endpoints)
3. [gRPC Services](#grpc-services)
   - [Orchestrator Service](#orchestrator-service)
   - [Retriever Service](#retriever-service)
   - [Voice Service](#voice-service)
4. [Error Handling](#error-handling)
5. [Rate Limiting](#rate-limiting)
6. [Client Examples](#client-examples)
7. [Best Practices](#best-practices)

---

## Overview

Fluxibri provides two primary API surfaces:

1. **OpenAI-Compatible REST API** (Port 8100)
   - Drop-in replacement for OpenAI API
   - HTTP/JSON endpoints
   - Streaming via Server-Sent Events (SSE)
   - Zero-configuration OpenAI SDK compatibility

2. **gRPC Services** (Ports 9000+)
   - High-performance internal communication
   - Service-to-service coordination
   - Advanced features (RAG, cascading, energy-aware routing)

### Architecture Context

```
┌──────────────────────────────────────────────────────────┐
│  External Clients (OpenAI SDK, curl, custom apps)       │
└────────────────────┬─────────────────────────────────────┘
                     │ HTTP POST /v1/chat/completions
                     ↓
┌──────────────────────────────────────────────────────────┐
│  API Server (cmd/api_server/) - Port 8100               │
│  • OpenAI-compatible REST endpoints                      │
│  • Request validation & streaming responses              │
└────────────────────┬─────────────────────────────────────┘
                     │ gRPC (mTLS)
                     ↓
┌──────────────────────────────────────────────────────────┐
│  Orchestrator (cmd/orchestrator/) - Port 9000           │
│  • Worker cascade routing (micro → small → big)          │
│  • Self-RAG pattern (adaptive retrieval)                 │
│  • Energy-aware scheduling                               │
└────────────────────┬─────────────────────────────────────┘
                     │ HTTP
                     ↓
┌──────────────────────────────────────────────────────────┐
│  Backends: ollama (8080), Ollama (11434), llama.cpp    │
└──────────────────────────────────────────────────────────┘
```

**See Also:** [ARCHITECTURE_CURRENT.md](ARCHITECTURE_CURRENT.md) for complete system architecture

---

## OpenAI-Compatible REST API

### Base URL

```
http://localhost:8100/v1
```

**Production:** Use HTTPS with reverse proxy (nginx, Caddy, Traefik)
**Configuration:** Set `API_PORT` environment variable to change port

---

### Authentication

#### API Key (Optional)

Fluxibri supports optional API key authentication via `Authorization` header:

```bash
curl http://localhost:8100/v1/chat/completions \
  -H "Authorization: Bearer your_api_key" \
  -H "Content-Type: application/json" \
  -d '{"messages":[{"role":"user","content":"Hello"}]}'
```

**Environment Variable:**
```bash
API_KEY=your_secure_api_key
```

**Security Notes:**
- API key validation performed via constant-time comparison (`crypto/subtle`)
- Leave `API_KEY` unset for local development (no authentication required)
- Use HTTPS in production to protect API keys in transit

**Implementation:** `cmd/api_server/main.go:259-280`

---

### POST /v1/chat/completions

OpenAI-compatible chat completions endpoint. Supports both streaming and non-streaming responses.

**Endpoint:** `POST /v1/chat/completions`
**Content-Type:** `application/json`

#### Request Body

```json
{
  "messages": [
    {"role": "system", "content": "You are a helpful assistant."},
    {"role": "user", "content": "What is the capital of France?"}
  ],
  "stream": false,
  "max_tokens": 100,
  "temperature": 0.7,
  "conversation_id": "optional-session-id"
}
```

**Parameters:**

| Field | Type | Required | Default | Description |
|-------|------|----------|---------|-------------|
| `messages` | array | ✅ Yes | - | Array of message objects with `role` and `content` |
| `stream` | boolean | No | `false` | Enable streaming via Server-Sent Events |
| `max_tokens` | integer | No | - | Maximum tokens to generate |
| `temperature` | float | No | `0.7` | Sampling temperature (0.0-2.0) |
| `conversation_id` | string | No | - | Session ID for conversation memory (requires Redis) |

**Message Roles:**

- `system` - System prompt (optional)
- `user` - User message
- `assistant` - Previous assistant response (conversation history)

#### Unified Session Contract (Open WebUI · n8n · ComfyUI)

Fluxibri reuses one `session_id` / `conversation_id` contract across the entire stack so every channel benefits from the same Redis-backed memory:

- **Format**: ULID (26 chars, lexicographically sortable). Generated once per thread and reused until TTL expiry.
- **Storage**: Redis (`session:<channel>:<id>`) holds normalized message history + metadata; Open WebUI mirrors the ID inside its SQLite/Postgres `conversations` table, ComfyUI stores it under `extra_pnginfo.session_id`, and n8n exposes it as an execution variable.
- **Propagation**:
  - Open WebUI threads automatically pass `conversation_id` to the KubeAI gateway via the seeded backend config.
  - n8n workflows copy the same ID through webhook params/headers into HTTP Request nodes that call `/v1/chat/completions`.
  - ComfyUI workflows attach the ID to job metadata so image artifacts can be surfaced back inside the same chat thread.
- **TTL / Retention**: Redis keys default to 1 hour (configurable via `SESSION_MEMORY_TTL_SEC`), while Open WebUI keeps DB history for 7 days and n8n follows per-workflow execution retention.
- **Observability**: Prometheus metrics include a hashed `session_id` label so multi-service traces remain debuggable without exposing raw identifiers.

Clients outside these services should adopt the same ULID contract and pass `conversation_id` on every request to benefit from shared memory.

#### Response (Non-Streaming)

```json
{
  "choices": [
    {
      "message": {
        "role": "assistant",
        "content": "The capital of France is Paris."
      },
      "finish_reason": "stop",
      "index": 0
    }
  ],
  "sources": [
    {
      "doc_id": "doc-123",
      "title": "Geography Facts",
      "url": "https://example.com/geography",
      "score": 0.92
    }
  ]
}
```

**Fields:**
- `choices` - Array of completion choices (currently always 1 choice)
- `choices[].message` - Generated response message
- `choices[].finish_reason` - Why generation stopped: `stop` (natural end) or `length` (max tokens)
- `sources` - Retrieved documents used for RAG (only if retrieval was performed)

#### Response (Streaming)

**Content-Type:** `text/event-stream`

```
data: {"choices":[{"delta":{"content":"The"},"index":0}]}

data: {"choices":[{"delta":{"content":" capital"},"index":0}]}

data: {"choices":[{"delta":{"content":" of"},"index":0}]}

data: [DONE]
```

**SSE Format:**
- Each line starts with `data: `
- Token chunks sent as JSON with `delta.content`
- Stream ends with `data: [DONE]`

#### Examples

**Non-Streaming (curl):**

```bash
curl -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "messages": [
      {"role": "user", "content": "Explain quantum computing in one sentence"}
    ]
  }' | jq
```

**Streaming (curl):**

```bash
curl -N -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "messages": [
      {"role": "user", "content": "Write a haiku about AI"}
    ],
    "stream": true
  }'
```

**OpenAI Python SDK:**

```python
from openai import OpenAI

# Configure SDK to use Fluxibri
client = OpenAI(
    base_url="http://localhost:8100/v1",
    api_key="not-needed"  # Optional, can be any string
)

# Non-streaming
response = client.chat.completions.create(
    model="not-used",  # Fluxibri ignores model parameter
    messages=[
        {"role": "system", "content": "You are a helpful assistant."},
        {"role": "user", "content": "What is machine learning?"}
    ],
    max_tokens=200,
    temperature=0.7
)

print(response.choices[0].message.content)

# Streaming
stream = client.chat.completions.create(
    model="not-used",
    messages=[{"role": "user", "content": "Count to 10"}],
    stream=True
)

for chunk in stream:
    if chunk.choices[0].delta.content:
        print(chunk.choices[0].delta.content, end="", flush=True)
```

**Node.js (Fetch API):**

```javascript
// Non-streaming
async function chatCompletion(messages) {
  const response = await fetch('http://localhost:8100/v1/chat/completions', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ messages })
  });

  const data = await response.json();
  return data.choices[0].message.content;
}

// Streaming
async function streamChat(messages) {
  const response = await fetch('http://localhost:8100/v1/chat/completions', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ messages, stream: true })
  });

  const reader = response.body.getReader();
  const decoder = new TextDecoder();

  while (true) {
    const { done, value } = await reader.read();
    if (done) break;

    const chunk = decoder.decode(value);
    const lines = chunk.split('\n').filter(line => line.startsWith('data: '));

    for (const line of lines) {
      const data = line.slice(6); // Remove "data: "
      if (data === '[DONE]') return;

      const json = JSON.parse(data);
      const content = json.choices[0]?.delta?.content;
      if (content) process.stdout.write(content);
    }
  }
}

// Usage
await chatCompletion([
  { role: 'user', content: 'What is the meaning of life?' }
]);
```

**Fluxibri CLI:**

```bash
# Using the built-in CLI tool
go run ./cmd/fluxibri api chat "Hello, how are you?" --stream
```

#### Implementation Details

- **Code:** `cmd/api_server/main.go:429-539`
- **Backend:** Routes to Orchestrator gRPC service (`GenerateStream` or `Generate`)
- **RAG Integration:** Automatically includes retrieved sources if RAG was triggered
- **Conversation Memory:** Persists turns to Redis if `conversation_id` provided
- **Latency:** p50 ~120ms (excluding LLM inference time)

**Known Limitations (v0.0.1):**
- ⚠️ Only uses last message in `messages[]` array (conversation history not yet fully implemented)
- ⚠️ `model` parameter currently ignored (routed via worker cascade logic)
- ⚠️ `temperature` parameter passed but not always honored by all backends

---

### POST /v1/embeddings

Generate text embeddings for semantic search and retrieval.

**Endpoint:** `POST /v1/embeddings`
**Content-Type:** `application/json`

#### Request Body

```json
{
  "input": "Fluxibri is an energy-aware AI orchestration system"
}
```

**Parameters:**

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `input` | string | ✅ Yes | Text to embed |

#### Response

```json
{
  "data": [
    {
      "embedding": [0.0123, -0.0456, 0.0789, ...]
    }
  ]
}
```

**Fields:**
- `data[].embedding` - Float32 vector (dimension depends on embedding model)

#### Examples

**curl:**

```bash
curl -X POST http://localhost:8100/v1/embeddings \
  -H "Content-Type: application/json" \
  -d '{"input":"machine learning"}' | jq '.data[0].embedding | length'
```

**Python:**

```python
from openai import OpenAI

client = OpenAI(
    base_url="http://localhost:8100/v1",
    api_key="not-needed"
)

response = client.embeddings.create(
    input="sustainable AI infrastructure",
    model="not-used"
)

embedding = response.data[0].embedding
print(f"Embedding dimension: {len(embedding)}")
```

#### Implementation Details

- **Code:** `cmd/api_server/main.go:540-570`
- **Backend:** Uses `llmservice.NewFromEnv()` with `FLUXIBRI_BACKEND` configuration
- **Model:** Configured via `EMBEDDING_MODEL` environment variable
- **Lazy Initialization:** Embedding service initialized on first request

**Configuration:**

```bash
FLUXIBRI_BACKEND=ollama  # or ollama, llama-server
EMBEDDING_MODEL=nomic-embed-text  # Model name
ollama_ENDPOINT=http://localhost:8080
```

---

### POST /v1/audio/transcriptions

Speech-to-text transcription (Whisper-compatible endpoint).

**Endpoint:** `POST /v1/audio/transcriptions`
**Content-Type:** `application/json`

#### Request Body

```json
{
  "audio_path": "/path/to/audio.wav",
  "language": "en",
  "sample_rate": 16000,
  "channels": 1,
  "prompt": "Optional transcription hint"
}
```

**Parameters:**

| Field | Type | Required | Default | Description |
|-------|------|----------|---------|-------------|
| `audio_path` | string | ✅ Yes | - | Path to audio file on server |
| `language` | string | No | Auto-detect | Language code (ISO 639-1) |
| `sample_rate` | integer | No | Auto-detect | Audio sample rate in Hz |
| `channels` | integer | No | Auto-detect | Number of audio channels |
| `prompt` | string | No | - | Context hint for transcription |

#### Response

```json
{
  "text": "This is the full transcription of the audio.",
  "segments": [
    {
      "start": 0.0,
      "end": 2.5,
      "text": "This is the full"
    },
    {
      "start": 2.5,
      "end": 5.0,
      "text": "transcription of the audio."
    }
  ]
}
```

**Fields:**
- `text` - Complete transcription
- `segments` - Timestamped segments with start/end times (seconds)

#### Examples

**curl:**

```bash
curl -X POST http://localhost:8100/v1/audio/transcriptions \
  -H "Content-Type: application/json" \
  -d '{
    "audio_path": "/tmp/recording.wav",
    "language": "en"
  }' | jq
```

**Python:**

```python
import requests

response = requests.post(
    'http://localhost:8100/v1/audio/transcriptions',
    json={
        'audio_path': '/tmp/meeting.wav',
        'language': 'en',
        'sample_rate': 16000
    }
)

data = response.json()
print(f"Transcription: {data['text']}")
print(f"Segments: {len(data['segments'])}")
```

#### Implementation Details

- **Code:** `cmd/api_server/main.go:572-612`
- **Backend:** Routes to Orchestrator gRPC `Transcribe` method
- **Audio Formats:** WAV, MP3, FLAC, OGG (depends on backend configuration)
- **Model:** Whisper (via faster-whisper, whisper.cpp, or compatible backends)

**Note:** This endpoint expects the audio file to be accessible on the server filesystem. For audio upload, use the `/api/v1/voice-order` endpoint instead.

---

### POST /api/v1/voice-order

Complete voice ordering pipeline: transcription, parsing, and optional TTS response.

**Endpoint:** `POST /api/v1/voice-order`
**Content-Type:** `application/json`

#### Request Body

```json
{
  "audio": "base64_encoded_audio_data",
  "sample_rate": 16000,
  "channels": 1,
  "language": "en",
  "conversation_id": "order-session-123",
  "location_id": "store-42",
  "enable_tts": true
}
```

**Parameters:**

| Field | Type | Required | Default | Description |
|-------|------|----------|---------|-------------|
| `audio` | string (bytes) | ✅ Yes | - | Raw audio bytes (not base64 in request) |
| `sample_rate` | integer | No | 16000 | Audio sample rate in Hz |
| `channels` | integer | No | 1 | Number of audio channels |
| `language` | string | No | Auto-detect | Language code |
| `conversation_id` | string | No | - | Session ID for multi-turn ordering |
| `location_id` | string | No | - | Store/location identifier |
| `enable_tts` | boolean | No | `false` | Generate TTS audio response |

#### Response

```json
{
  "use_legacy_pipeline": false,
  "transcript": "I would like two large coffees and a croissant",
  "parsed_text": "Order: 2x coffee (large), 1x croissant",
  "needs_clarification": false,
  "items": [
    {"item": "coffee", "quantity": 2, "size": "large"},
    {"item": "croissant", "quantity": 1}
  ],
  "tts_audio": "base64_encoded_wav_data",
  "tts_encoding": "base64_wav",
  "sample_rate_hz": 22050,
  "channels": 1
}
```

**Fields:**
- `use_legacy_pipeline` - Always `false` in v0.0.1
- `transcript` - Raw transcription of audio input
- `parsed_text` - Structured interpretation of the order
- `needs_clarification` - Whether system needs more information
- `items` - Parsed order items (if applicable)
- `tts_audio` - Base64-encoded TTS response audio (if `enable_tts` was true)
- `tts_encoding` - Audio encoding format (always `base64_wav`)

#### Examples

**Python:**

```python
import requests
import base64

# Read audio file
with open('order.wav', 'rb') as f:
    audio_bytes = f.read()

response = requests.post(
    'http://localhost:8100/api/v1/voice-order',
    json={
        'audio': audio_bytes,  # Send raw bytes, not base64
        'sample_rate': 16000,
        'enable_tts': True
    }
)

data = response.json()
print(f"Transcript: {data['transcript']}")
print(f"Parsed: {data['parsed_text']}")

if data['tts_audio']:
    # Decode and save TTS response
    tts_wav = base64.b64decode(data['tts_audio'])
    with open('response.wav', 'wb') as f:
        f.write(tts_wav)
```

#### Implementation Details

- **Code:** `cmd/api_server/main.go:624-676`
- **Backend:** Routes to Voice Service gRPC `ProcessVoiceOrder` method
- **Pipeline:** Transcription → Intent parsing → (optional) TTS generation
- **Use Case:** Drive-through ordering, voice assistants, conversational interfaces

**Configuration:**

```bash
VOICE_SERVICE_HOST=localhost
VOICE_SERVICE_PORT=59052
```

---

### Health and Status Endpoints

#### GET /health

Liveness probe - returns 200 if the API server process is running.

**Endpoint:** `GET /health`

**Response:**

```json
{
  "status": "healthy"
}
```

**Use Case:** Kubernetes liveness probe, Docker health checks

**Implementation:** `cmd/api_server/main.go:678-682`

---

#### GET /ready

Readiness probe - verifies critical dependencies (Redis, gRPC connections).

**Endpoint:** `GET /ready`

**Response (Ready):**

```json
{
  "status": "ready",
  "checks": [
    {"service": "redis", "status": "ok"},
    {"service": "orchestrator_grpc", "status": "ok"}
  ]
}
```

**Response (Not Ready):**

```json
{
  "status": "not_ready",
  "checks": [
    {"service": "redis", "status": "failed", "error": "connection refused"},
    {"service": "orchestrator_grpc", "status": "ok"}
  ]
}
```

**Use Case:** Kubernetes readiness probe, load balancer health checks

**Implementation:** `cmd/api_server/main.go:684-750`

---

#### GET /v1/audio/status

Voice service status and configuration.

**Endpoint:** `GET /v1/audio/status`

**Response:**

```json
{
  "available": true,
  "stt_enabled": true,
  "tts_enabled": true,
  "models": {
    "whisper": "base.en",
    "piper": "en_US-lessac-medium"
  }
}
```

**Implementation:** `cmd/api_server/main.go:614-622`

---

## gRPC Services

Fluxibri's internal services communicate via gRPC with mTLS encryption.

### Service Discovery

Services register with Redis-based service discovery:

```bash
# List registered services
redis-cli KEYS "fluxibri:services:*"

# Example output:
# fluxibri:services:api_server:api-hostname-12345
# fluxibri:services:orchestrator:orch-hostname-67890
```

**TTL:** 30 seconds (services send heartbeats every 10s)

**See:** [ARCHITECTURE_CURRENT.md - Service Discovery](ARCHITECTURE_CURRENT.md#service-discovery)

---

### Orchestrator Service

**Port:** 9000 (gRPC)
**Proto:** `proto/fluxibri/orchestrator/orchestrator.proto`

#### Methods

##### GenerateStream

Stream LLM responses with real-time token generation.

**Proto Definition:**

```protobuf
rpc GenerateStream(GenerateRequest) returns (stream GenerateResponse);

message GenerateRequest {
  string prompt = 1;
  string model = 2;
  int32 max_tokens = 3;
  float temperature = 4;
  repeated ChatMessage messages = 5;
  map<string, string> metadata = 6;
}

message GenerateResponse {
  string text = 1;
  bool done = 2;
  map<string, float> usage = 3;
}
```

**Example (Go):**

```go
package main

import (
    "context"
    "fmt"
    "io"
    "log"

    pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
    "google.golang.org/grpc"
    "google.golang.org/grpc/credentials/insecure"
)

func main() {
    conn, err := grpc.Dial("localhost:9000",
        grpc.WithTransportCredentials(insecure.NewCredentials()))
    if err != nil {
        log.Fatal(err)
    }
    defer conn.Close()

    client := pb.NewLLMServiceClient(conn)

    stream, err := client.GenerateStream(context.Background(), &pb.GenerateRequest{
        Prompt:    "Explain renewable energy",
        MaxTokens: 100,
    })
    if err != nil {
        log.Fatal(err)
    }

    for {
        resp, err := stream.Recv()
        if err == io.EOF {
            break
        }
        if err != nil {
            log.Fatal(err)
        }
        fmt.Print(resp.Text)
        if resp.Done {
            break
        }
    }
}
```

---

##### Ask (RAG-Enhanced Query)

Retrieval-augmented generation with session memory.

**Proto Definition:**

```protobuf
rpc Ask(QueryRequest) returns (QueryResponse);

message QueryRequest {
  string session_id = 1;
  string query_text = 2;
  int32 top_k = 3;
}

message QueryResponse {
  string answer_text = 1;
  repeated RetrievedDoc retrieved_docs = 2;
  string session_id = 3;
}

message RetrievedDoc {
  string doc_id = 1;
  string content = 2;
  float score = 3;
  map<string, string> metadata = 4;
}
```

**Example (Python):**

```python
import grpc
from fluxibri_core import orchestrator_pb2, orchestrator_pb2_grpc

channel = grpc.insecure_channel('localhost:9000')
stub = orchestrator_pb2_grpc.OrchestratorStub(channel)

response = stub.Ask(orchestrator_pb2.QueryRequest(
    session_id="user-session-123",
    query_text="What is the project roadmap?",
    top_k=5
))

print(f"Answer: {response.answer_text}")
print(f"Sources used: {len(response.retrieved_docs)}")

for doc in response.retrieved_docs:
    print(f"  - {doc.metadata.get('title', doc.doc_id)}: {doc.score:.3f}")
```

**Features:**
- **Self-RAG:** Automatically decides when retrieval is needed (75s → <10s for simple queries)
- **Session Memory:** Maintains conversation context per `session_id`
- **Citation Block:** Appends `Sources: [doc-id, ...]` to response text

**Configuration:**

```bash
# Self-RAG settings
SELF_RAG_ENABLED=true
SELF_RAG_THRESHOLD=0.5

# Session memory
SESSION_MEMORY_MAX_SENTENCES=10
SESSION_MEMORY_TTL_SEC=3600

# Retrieval settings
WARP_STORE_PATH=/opt/fluxibri/warp_store
RETRIEVAL_TOP_K=5
```

---

##### Health

gRPC health check endpoint.

**Proto Definition:**

```protobuf
rpc Health(HealthCheckRequest) returns (HealthCheckResponse);

message HealthCheckRequest {}

message HealthCheckResponse {
  string status = 1;  // "SERVING" or "NOT_SERVING"
  map<string, string> service_status = 2;
}
```

**Example (grpcurl):**

```bash
grpcurl -plaintext localhost:9000 grpc.health.v1.Health/Check
```

**Response:**

```json
{
  "status": "SERVING",
  "service_status": {
    "LLMService": "SERVING",
    "Orchestrator": "SERVING",
    "NodeRegistry": "SERVING",
    "BackchannelService": "SERVING"
  }
}
```

---

### Retriever Service

**Port:** 9001 (gRPC)
**Proto:** `proto/fluxibri/retriever/retriever.proto`

#### Methods

##### Retrieve

Semantic search over indexed documents.

**Proto Definition:**

```protobuf
rpc Retrieve(RetrievalRequest) returns (RetrievalResponse);

message RetrievalRequest {
  string query = 1;
  int32 top_k = 2;
  float score_threshold = 3;
  string context_type = 4;
}

message RetrievalResponse {
  repeated Document documents = 1;
}

message Document {
  string id = 1;
  string content = 2;
  float score = 3;
  map<string, string> metadata = 4;
}
```

**Example (Go):**

```go
ctx := context.Background()
conn, _ := grpc.Dial("localhost:9001", grpc.WithInsecure())
client := pb.NewRetrievalServiceClient(conn)

resp, err := client.Retrieve(ctx, &pb.RetrievalRequest{
    Query:          "energy-aware scheduling",
    TopK:           10,
    ScoreThreshold: 0.7,
})

for _, doc := range resp.Documents {
    fmt.Printf("[%.3f] %s\n", doc.Score, doc.Content)
}
```

---

##### Index

Index new documents for retrieval.

**Proto Definition:**

```protobuf
rpc Index(IndexRequest) returns (IndexResponse);

message IndexRequest {
  repeated Document documents = 1;
}

message IndexResponse {
  int32 indexed_count = 1;
  repeated string failed_ids = 2;
}
```

**Configuration:**

```bash
RETRIEVER_CONTEXT_STORE=warp  # or 'redis'
WARP_STORE_PATH=/opt/fluxibri/warp_store
WARP_REFINE=true
WARP_USE_TREE=true
```

---

### Voice Service

**Port:** 59052 (gRPC)
**Proto:** `proto/fluxibri/voice/voice.proto`

#### Methods

##### Transcribe

Speech-to-text transcription.

**Proto Definition:**

```protobuf
rpc Transcribe(AudioRequest) returns (TranscriptionResponse);

message AudioRequest {
  bytes audio_data = 1;
  string language = 2;
  int32 sample_rate = 3;
  int32 channels = 4;
}

message TranscriptionResponse {
  string text = 1;
  repeated Segment segments = 2;
}

message Segment {
  float start = 1;
  float end = 2;
  string text = 3;
}
```

---

##### Synthesize

Text-to-speech synthesis.

**Proto Definition:**

```protobuf
rpc Synthesize(SynthesisRequest) returns (AudioResponse);

message SynthesisRequest {
  string text = 1;
  string voice = 2;
  float speed = 3;
}

message AudioResponse {
  bytes audio_data = 1;
  int32 sample_rate = 2;
  AudioEncoding encoding = 3;
}

enum AudioEncoding {
  AUDIO_ENCODING_LINEAR16 = 0;
  AUDIO_ENCODING_OPUS = 1;
}
```

---

##### ProcessVoiceOrder

Complete voice ordering pipeline (transcribe + parse + TTS).

**Proto Definition:**

```protobuf
rpc ProcessVoiceOrder(ProcessVoiceOrderRequest) returns (ProcessVoiceOrderResponse);

message ProcessVoiceOrderRequest {
  AudioBlob audio = 1;
  string conversation_id = 2;
  string location_id = 3;
  bool enable_tts = 4;
}

message ProcessVoiceOrderResponse {
  string transcript = 1;
  string parsed_text = 2;
  bool needs_clarification = 3;
  AudioBlob tts = 4;
}
```

**Configuration:**

```bash
VOICE_SERVICE_PORT=59052
WHISPER_MODEL_PATH=/opt/fluxibri/models/whisper
PIPER_MODEL_PATH=/opt/fluxibri/models/piper
```

---

## Error Handling

### HTTP Status Codes

| Code | Meaning | When It Occurs |
|------|---------|----------------|
| 200 | OK | Request succeeded |
| 400 | Bad Request | Invalid JSON, missing required fields |
| 401 | Unauthorized | Invalid or missing API key (if `API_KEY` is set) |
| 405 | Method Not Allowed | Wrong HTTP method (e.g., GET on POST endpoint) |
| 429 | Too Many Requests | Rate limit exceeded |
| 500 | Internal Server Error | Backend error, gRPC failure |
| 502 | Bad Gateway | Unable to reach orchestrator or backend |
| 503 | Service Unavailable | Service starting up or shutting down |

### gRPC Status Codes

| Code | Name | Meaning |
|------|------|---------|
| 0 | OK | Success |
| 1 | CANCELLED | Request cancelled |
| 2 | UNKNOWN | Unknown error |
| 3 | INVALID_ARGUMENT | Invalid request parameters |
| 4 | DEADLINE_EXCEEDED | Timeout |
| 5 | NOT_FOUND | Resource not found |
| 7 | PERMISSION_DENIED | Authentication failure |
| 14 | UNAVAILABLE | Service unavailable |
| 16 | UNAUTHENTICATED | Missing credentials |

### Error Response Format

**REST API:**

```json
{
  "error": {
    "code": "INVALID_REQUEST",
    "message": "The provided request is invalid",
    "details": {
      "field": "messages",
      "issue": "required"
    }
  }
}
```

**gRPC:**

Errors returned via standard gRPC status with `code`, `message`, and optional `details`.

**Example (Go):**

```go
resp, err := client.GenerateStream(ctx, req)
if err != nil {
    st, ok := status.FromError(err)
    if ok {
        fmt.Printf("gRPC error: code=%s, message=%s\n",
            st.Code(), st.Message())
    }
}
```

---

## Rate Limiting

### Default Limits

Rate limits are applied per IP address:

| Endpoint | Requests/Minute | Burst |
|----------|-----------------|-------|
| `/v1/chat/completions` | 100 | 20 |
| `/v1/embeddings` | 1000 | 100 |
| `/v1/audio/*` | 50 | 10 |

### Configuration

```bash
# Rate limiting (requests per minute)
RATE_LIMIT_CHAT_RPM=100
RATE_LIMIT_EMBEDDINGS_RPM=1000
RATE_LIMIT_AUDIO_RPM=50

# Burst limits (short-term spike allowance)
RATE_LIMIT_CHAT_BURST=20
RATE_LIMIT_EMBEDDINGS_BURST=100
RATE_LIMIT_AUDIO_BURST=10

# Disable rate limiting (development only)
RATE_LIMIT_ENABLED=false
```

### Rate Limit Headers

When rate limited, responses include:

```
X-RateLimit-Limit: 100
X-RateLimit-Remaining: 0
X-RateLimit-Reset: 1640000000
Retry-After: 60
```

**Status:** 429 Too Many Requests

---

## Client Examples

### Python (OpenAI SDK)

```python
from openai import OpenAI

client = OpenAI(
    base_url="http://localhost:8100/v1",
    api_key="not-needed"
)

# Chat completion
response = client.chat.completions.create(
    model="not-used",
    messages=[
        {"role": "system", "content": "You are a helpful assistant."},
        {"role": "user", "content": "Explain neural networks"}
    ],
    max_tokens=200,
    temperature=0.7
)

print(response.choices[0].message.content)

# Embeddings
embedding_response = client.embeddings.create(
    input="semantic search query",
    model="not-used"
)

print(f"Embedding: {embedding_response.data[0].embedding[:5]}...")
```

---

### Go (gRPC Client)

```go
package main

import (
    "context"
    "fmt"
    "log"

    pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
    "google.golang.org/grpc"
    "google.golang.org/grpc/credentials/insecure"
)

func main() {
    conn, err := grpc.Dial("localhost:9000",
        grpc.WithTransportCredentials(insecure.NewCredentials()))
    if err != nil {
        log.Fatal(err)
    }
    defer conn.Close()

    client := pb.NewOrchestratorClient(conn)

    // RAG query
    resp, err := client.Ask(context.Background(), &pb.QueryRequest{
        SessionId: "my-session",
        QueryText: "What are the system requirements?",
        TopK:      5,
    })
    if err != nil {
        log.Fatal(err)
    }

    fmt.Printf("Answer: %s\n", resp.AnswerText)
    fmt.Printf("Sources: %d documents\n", len(resp.RetrievedDocs))
}
```

---

### JavaScript/TypeScript (Fetch)

```typescript
// Chat completion
async function chat(messages: Array<{role: string, content: string}>) {
  const response = await fetch('http://localhost:8100/v1/chat/completions', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ messages })
  });

  const data = await response.json();
  return data.choices[0].message.content;
}

// Streaming
async function streamChat(messages: Array<{role: string, content: string}>) {
  const response = await fetch('http://localhost:8100/v1/chat/completions', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ messages, stream: true })
  });

  const reader = response.body.getReader();
  const decoder = new TextDecoder();

  while (true) {
    const { done, value } = await reader.read();
    if (done) break;

    const chunk = decoder.decode(value);
    const lines = chunk.split('\n').filter(line => line.startsWith('data: '));

    for (const line of lines) {
      const data = line.slice(6);
      if (data === '[DONE]') return;

      try {
        const json = JSON.parse(data);
        const content = json.choices[0]?.delta?.content;
        if (content) console.log(content);
      } catch (e) {
        // Skip parse errors
      }
    }
  }
}

// Usage
const answer = await chat([
  { role: 'user', content: 'What is energy-aware AI?' }
]);
console.log(answer);
```

---

### curl (Command-Line)

```bash
# Chat completion (non-streaming)
curl -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "messages": [
      {"role": "user", "content": "Hello, world!"}
    ]
  }' | jq '.choices[0].message.content'

# Chat completion (streaming)
curl -N -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "messages": [{"role": "user", "content": "Count to 10"}],
    "stream": true
  }'

# Embeddings
curl -X POST http://localhost:8100/v1/embeddings \
  -H "Content-Type: application/json" \
  -d '{"input":"example text"}' | jq '.data[0].embedding | length'

# Health check
curl http://localhost:8100/health | jq

# Readiness check
curl http://localhost:8100/ready | jq
```

---

## Best Practices

### 1. Connection Management

**Do:**
- Reuse HTTP connections (use connection pooling)
- Maintain persistent gRPC connections for high-throughput scenarios
- Set appropriate timeouts (recommend 30s for chat, 60s for long-form generation)

**Don't:**
- Create new connections for every request
- Use infinite timeouts (always set reasonable limits)

**Example (Python):**

```python
import httpx

# Reuse connection across requests
client = httpx.Client(base_url="http://localhost:8100")

for i in range(100):
    response = client.post('/v1/chat/completions', json={
        'messages': [{'role': 'user', 'content': f'Question {i}'}]
    })
    print(response.json()['choices'][0]['message']['content'])

client.close()
```

---

### 2. Error Handling

**Do:**
- Check status codes before parsing response
- Implement exponential backoff for retries (429, 500, 503)
- Log errors with full context (request ID, timestamp, parameters)
- Handle streaming errors mid-response

**Don't:**
- Blindly retry on all errors (respect 4xx client errors)
- Ignore rate limit headers

**Example (Python with retries):**

```python
import time
from openai import OpenAI

client = OpenAI(base_url="http://localhost:8100/v1", api_key="not-needed")

def chat_with_retry(messages, max_retries=3):
    for attempt in range(max_retries):
        try:
            return client.chat.completions.create(
                model="not-used",
                messages=messages
            )
        except Exception as e:
            if attempt == max_retries - 1:
                raise

            # Exponential backoff: 2^attempt seconds
            wait_time = 2 ** attempt
            print(f"Retry {attempt + 1}/{max_retries} after {wait_time}s...")
            time.sleep(wait_time)

response = chat_with_retry([
    {'role': 'user', 'content': 'Hello'}
])
```

---

### 3. Streaming Best Practices

**Do:**
- Use streaming for long-form responses (>100 tokens)
- Buffer partial tokens gracefully
- Display partial results to users for better UX
- Handle `[DONE]` marker properly

**Don't:**
- Parse incomplete JSON (wait for complete delta objects)
- Block UI while waiting for stream to complete

**Example (Python streaming with graceful handling):**

```python
from openai import OpenAI

client = OpenAI(base_url="http://localhost:8100/v1", api_key="not-needed")

stream = client.chat.completions.create(
    model="not-used",
    messages=[{'role': 'user', 'content': 'Write a long story'}],
    stream=True
)

full_response = ""
for chunk in stream:
    if chunk.choices[0].delta.content:
        content = chunk.choices[0].delta.content
        full_response += content
        print(content, end="", flush=True)  # Display as it arrives

print(f"\n\nFull response length: {len(full_response)} chars")
```

---

### 4. Performance Optimization

**Do:**
- Batch embeddings when possible (index multiple documents at once)
- Cache frequently requested embeddings
- Use conversation_id for multi-turn chats (enables session memory)
- Monitor `/metrics` endpoint for performance insights

**Don't:**
- Send full conversation history in every request (use `conversation_id` instead)
- Request max_tokens significantly higher than needed

**Example (Batching embeddings):**

```python
# Instead of this (slow):
for text in texts:
    embedding = client.embeddings.create(input=text)
    # Process...

# Do this (fast):
# Note: Current Fluxibri v0.0.1 only accepts single input
# Future versions will support batch embeddings
```

---

### 5. Security Best Practices

**Do:**
- Use HTTPS in production (configure reverse proxy)
- Set `API_KEY` environment variable for authentication
- Use mTLS for gRPC communication (production deployments)
- Rotate API keys periodically
- Run API server in isolated network segment

**Don't:**
- Expose API server directly to internet without reverse proxy
- Commit API keys to version control
- Use self-signed certificates in production

**Example (nginx reverse proxy with HTTPS):**

```nginx
# /etc/nginx/sites-available/fluxibri
server {
    listen 443 ssl http2;
    server_name api.example.com;

    ssl_certificate /etc/letsencrypt/live/api.example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/api.example.com/privkey.pem;

    location / {
        proxy_pass http://localhost:8100;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;

        # Required for streaming
        proxy_buffering off;
        proxy_cache off;
    }
}
```

---

### 6. Monitoring and Observability

**Do:**
- Monitor `/health` and `/ready` endpoints
- Track response latency and error rates
- Set up alerts for high error rates or long latency
- Use structured logging for easier debugging

**Example (Prometheus metrics):**

```bash
# Scrape Fluxibri metrics
curl http://localhost:9000/metrics

# Key metrics to monitor:
# - http_request_duration_seconds (API latency)
# - grpc_server_handled_total (gRPC request count)
# - fluxibri_worker_active (active workers)
# - fluxibri_cascade_fallbacks_total (cascade routing)
```

---

## Troubleshooting

### Common Issues

#### Connection Refused

**Symptom:** `curl: (7) Failed to connect to localhost port 8100`

**Causes:**
1. API server not running
2. Wrong port configuration
3. Firewall blocking port

**Solutions:**

```bash
# Check if API server is running
ps aux | grep api_server

# Check port binding
netstat -tuln | grep 8100

# Start API server
go run ./cmd/api_server

# Or via Docker Compose
docker-compose up api_server
```

---

#### Authentication Failed

**Symptom:** HTTP 401 Unauthorized

**Causes:**
1. `API_KEY` environment variable set but wrong key provided
2. Missing `Authorization` header

**Solutions:**

```bash
# Check if API_KEY is set
echo $API_KEY

# Unset for local development (no auth)
unset API_KEY

# Or provide correct key
curl -H "Authorization: Bearer your_api_key" ...
```

---

#### Timeout Errors

**Symptom:** Request times out after 30 seconds

**Causes:**
1. Backend model loading (first request can be slow)
2. Large max_tokens value
3. Network latency to backend

**Solutions:**

```bash
# Increase timeout (Python)
client = OpenAI(
    base_url="http://localhost:8100/v1",
    timeout=60.0  # 60 seconds
)

# Check backend status
curl http://localhost:8080/health  # ollama
curl http://localhost:11434/api/tags  # Ollama

# Monitor orchestrator logs
docker logs fluxibri-orchestrator -f
```

---

#### Rate Limit Exceeded

**Symptom:** HTTP 429 Too Many Requests

**Causes:**
1. Sending requests too fast
2. Burst limit exceeded

**Solutions:**

```bash
# Check rate limit headers
curl -I http://localhost:8100/v1/chat/completions

# Increase limits (development)
export RATE_LIMIT_CHAT_RPM=500
export RATE_LIMIT_CHAT_BURST=100

# Or disable rate limiting
export RATE_LIMIT_ENABLED=false
```

---

#### Empty or Malformed Responses

**Symptom:** `{"choices":[{"message":{"role":"assistant","content":""},"finish_reason":"stop"}]}`

**Causes:**
1. Backend not responding
2. Model not loaded
3. Orchestrator routing failure

**Solutions:**

```bash
# Check orchestrator logs
docker logs fluxibri-orchestrator -f

# Test backend directly
curl http://localhost:8080/v1/chat/completions \
  -d '{"model":"qwen2.5-3b","messages":[{"role":"user","content":"test"}]}'

# Check service discovery
redis-cli KEYS "fluxibri:services:*"

# Verify worker registration
redis-cli GET "fluxibri:services:worker:worker-micro-1"
```

---

### Debug Logging

Enable debug logging for detailed troubleshooting:

```bash
# API Server debug logs
DEBUG=1 go run ./cmd/api_server

# Or via environment variable
export LOG_LEVEL=debug
docker-compose up api_server

# Orchestrator debug logs
export DEBUG_ORCHESTRATOR=1
go run ./cmd/orchestrator
```

---

### Log Locations

- **Docker Compose:** `docker logs <container_name>`
- **Standalone binaries:** `logs/` directory
- **System service:** `journalctl -u fluxibri-api-server -f`

---

## Additional Resources

- **[README.md](README.md)** - Project overview and quickstart
- **[ARCHITECTURE_CURRENT.md](ARCHITECTURE_CURRENT.md)** - Complete system architecture
- **[INDEX.md](INDEX.md)** - Documentation navigation hub
- **[DEVELOPMENT_BACKLOG.md](DEVELOPMENT_BACKLOG.md)** - Remaining work and roadmap
- **[docs/technical/](docs/technical/)** - Detailed technical documentation

---

## API Versioning

**Current Version:** v1
**Stability:** Beta (v0.0.1 implementation is 87% complete)

### Version Policy

- API version included in URL path (`/v1/...`)
- Breaking changes increment major version (`/v2/...`)
- Backward-compatible changes within same major version
- Deprecated endpoints include `X-Deprecation-Warning` header with sunset date

### Upcoming Changes (v0.1.0)

- ✅ Full conversation history support in `/v1/chat/completions`
- ✅ Proper `temperature` parameter handling across all backends
- ✅ Streaming parameter fixes (currently partially implemented)
- ✅ Token counting accuracy improvements

**Target Release:** December 15, 2025

**See:** [IMPLEMENTATION_ROADMAP.md](docs/archive/implementations/IMPLEMENTATION_ROADMAP.md) for detailed timeline

---

## Support and Contributing

### Reporting Issues

1. **Check Logs:** Review API server and orchestrator logs
2. **Test Endpoints:** Use `/health` and `/ready` to verify status
3. **Minimal Example:** Create minimal reproducible example
4. **Report:** Open issue at [GitHub Issues](https://github.com/mfahsold/fluxibri_core/issues)

### API Improvements

API improvements are tracked in [DEVELOPMENT_BACKLOG.md](DEVELOPMENT_BACKLOG.md):

- **P0-4:** CLI tool completion (gRPC integration)
- **P1-2:** API compatibility fixes (streaming, temperature)
- **P1-3:** Integration testing framework
- **P2-1:** Troubleshooting playbook

---

**This API reference is the authoritative source for Fluxibri v0.0.1 API documentation.**
**Last Updated:** October 26, 2025
**Maintained By:** Fluxibri Core Team
