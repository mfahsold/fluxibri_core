---
title: "API Documentation"
updated: 2026-01-09
---

# API Documentation

*A hummingbird documents the flows between services.*

This document provides comprehensive API documentation for Fluxibri
Core, including gRPC services, REST endpoints, and WebSocket
connections.

# # Core Services

# ## Orchestrator Service (`orchestrator`)

The orchestrator is the central service that coordinates language model
requests and manages worker pools.

# ### gRPC Endpoints

**Service:** `fluxibri.orchestrator.LLMService`

-   **GenerateStream** - Stream LLM responses
    - **Input:** `GenerateRequest`
    - **Output:** `GenerateResponse` (streaming)
    - **Port:** 9000 (default)
-   **Generate** - Single-shot LLM generation
    - **Input:** `GenerateRequest`
    - **Output:** `GenerateResponse`
    - **Port:** 9000 (default)

**Service:** `fluxibri.orchestrator.Orchestrator`

-   **Ask** -- Retrieval-gestützte Antwort mit Session-Speicher

    - **Input:** `QueryRequest` (`session_id`, `query_text`, optional
        `top_k`)
    - **Output:** `QueryResponse` mit `answer_text`, `retrieved_docs`
        **und** der verwendeten `session_id`
    - **Antwortformat:** Der Orchestrator hängt einen Zitationsblock
        an (`Sources: [doc-id, …]`), wenn Dokumente genutzt wurden. In
        einer späteren Iteration wird dies zu `title/url/date`
        erweitert.

-   **Hinweis:** Der CLI-Befehl `fluxibri ask` startet jetzt
    standardmäßig **zustandslos**. Setze `--session <id>`, wenn du
    Verlauf und Session-Memory nutzen möchtest
    (`~/.fluxibri/chat/<id>.jsonl`). `--history` zeigt vorhandene Logs,
    `--docs` streamt die Fokus-Snippets, und `--no-progress` deaktiviert
    die neue Job-HUD. Während ein Job läuft, streamt die CLI die Tokens
    live aus `stream:<job_id>`; wenn `--no-progress` gesetzt ist, fällt
    sie auf den finalen Block zurück. Die Orchestrator-Session speichert
    Focus-Mode-Sätze pro `session_id` (`SESSION_MEMORY_MAX_SENTENCES`,
    `SESSION_MEMORY_TTL_SEC`) und kombiniert sie bei Folgeturns mit
    neuen Warp-Core Treffern.

-   **Health** - Health check endpoint

    - **Input:** `HealthCheckRequest`
    - **Output:** `HealthCheckResponse`
    - **Port:** 9000 (default)
    - **Notes:** Reports `SERVING` only when Redis and the active
        NodeRegistry backend respond; per-service statuses are exposed
        for `LLMService`, `Orchestrator`, `NodeRegistry`,
        `BackchannelService`, `APIFetcher`, and `HoneyNegotiator` so
        probes can target individual subsystems.

# ### Environment Variables

``` bash
# Orchestrator Configuration
ORCHESTRATOR_GRPC_PORT=9000
ORCHESTRATOR_HTTP_PORT=8100
ORCHESTRATOR_METRICS_PORT=8000

# Worker Pool Settings
WORKER_POOL_SIZE=10
WORKER_TIMEOUT_MS=30000
WORKER_MAX_RETRIES=3

# Model Settings
DEFAULT_MODEL=small
MODEL_CACHE_PATH=/opt/fluxibri/models
WEB_RESEARCH_ENABLED=false
WEB_RESEARCH_PROVIDER_PRIORITY=brave,searxng
WEB_RESEARCH_CACHE_TTL=5m
WEB_RESEARCH_MAX_PARALLEL_FETCHES=3
WEB_RESEARCH_MAX_SNIPPETS=6
WEB_RESEARCH_USER_AGENT="FluxibriWebResearch/1.0 (+https://fluxibri.ai)"
WEB_RESEARCH_FRESHNESS_DEFAULT=past_week
WEB_RESEARCH_DEFAULT_LANGUAGE=
WEB_RESEARCH_DEFAULT_COUNTRY=
WEB_RESEARCH_ALLOW_ROBOTS_BYPASS=0
BRAVE_API_KEY= # required when Brave is enabled
BRAVE_FRESHNESS_DEFAULT=
BRAVE_DEFAULT_LANGUAGE=
BRAVE_DEFAULT_COUNTRY=
SEARXNG_ENDPOINT=http://localhost:8080
SEARXNG_API_KEY=
PLANNER_PREVIEW_TOPK=3
PLANNER_HINT_TARGET=6
PLANNER_COVERAGE_STOP=0.75
PLANNER_CONFIDENCE_THRESHOLD=0.65
PLANNER_ESCALATE_THRESHOLD=0.25
TOOL_ALLOWLIST=
TOOL_DENYLIST=
GUARDRAIL_EVAL_HOOKS=false
```

# ## Tools: Latent Bench (CLI)

-   `fluxibri tools latent-bench --dry-run --runs 3 --json`
    - Compares synthetic latent vs. classic paths and emits Prometheus
        metrics for tokens, latency, energy, and tokens/Joule. Live mode
        will call the LatentReasoner and classic LLM services once gRPC
        stubs and workers are generated.

# ### Planner Tool: `web.research`

Fluxibri exposes a planner tool named `web.research` behind the feature
flag `WEB_RESEARCH_ENABLED`. When enabled, the orchestrator augments
retrieval results with Brave/SearxNG snippets if the primary store
returns thin context (see
`docs/5_development/plans/Web_Research_MVP_Plan.md`). Focus-mode snippets
are cached in a Warp-backed store with TTL/deduplication so healthy
turns can reuse fresh context without hitting upstream quotas.

-   **Status:** behind feature flag `WEB_RESEARCH_ENABLED` (default
    `false`).
-   **Inputs:**
    - `query` (string) -- user question to research.
    - `tier` (enum `cheap|balanced|max_fidelity`) -- maps to
        BM25-only, reranker, or reranker+focus flows.
    - `lang` (BCP47) & `country` (ISO 3166-1 alpha-2) -- optional
        locale hints.
    - `freshness` (enum, e.g. `past_day`, `past_week`) -- optional
        recency bias.
    - `max_results` (default 6) -- final snippets returned after focus
        mode.
-   **Outputs:**
    - `snippets` -- array of
        `{text, sentence_window, score, citation}`.
    - `sources` -- metadata with canonical URL, title, author,
        `datePublished`, license hints.
    - `provider_metrics` -- per-provider latency, cache hit flags,
        quota usage, and cooldown hints.
    - `cache` -- Warp archive metadata (`stored_at`, `tier`,
        `ttl_seconds`).
    - `tier_used` and `fallbacks` (e.g., Brave→SearxNG).
-   **Failure modes:**
    - `robots_blocked` -- indicates the fetcher respected `robots.txt`
        and skipped a URL.
    - `quota_exhausted` -- provider-specific quotas reached; planner
        should retry later or degrade to cached snippets.
    - `provider_unhealthy` -- all live providers are cooling down;
        planner skips live fetches and relies on the archive.
    - `guardrail_blocked` -- new guardrails rejected a URL or snippet
        (domain policy, basic PII/moderation filters).
-   **Manual smoke tests:**
        1.  `fluxibri tools web-research --query "fluxibri roadmap" --tier balanced --lang en-US --json`
        (twice). First run should return live snippets (`mode:"live"`),
        second run should hit the Warp cache (`cache.ttl_seconds`
        present, `webresearch_cache_access_total{result="hit"}`
        increments).
        2.  Repeat the command with `--tier cheap` and
        `--tier max_fidelity`; verify snippet counts (≤3 for `cheap`,
        `max_fidelity` retains focus-mode sentences) and Prometheus
        counters `webresearch_provider_latency_seconds` /
        `webresearch_provider_quota` update per tier.
        3.  Temporarily unset `BRAVE_API_KEY` (or set an invalid value) and
        rerun the query; the CLI should report a fallback to SearxNG,
        and `webresearch_provider_health{provider="brave"}` should drop
        to `0` during cooldown.
        4.  Inspect the archive directory referenced by
        `WEB_RESEARCH_WARP_PATH`; ensure a `.warp.mp4` file and manifest
        exist, then confirm snippets surface via
        `fluxibri tools web-research --tier balanced --dry-run --json`
        even after disabling network access.
-   **CLI preview:**
    `fluxibri tools web-research --query "climate neutral data centers" --tier balanced --lang en-US --dry-run --json`
    emits a dry-run context pack. Drop `--dry-run` to execute the live
    pipeline when the feature flag is enabled.

If the optional REST surface is enabled in Phase 3, it will appear under
`POST /v1/tools/web-research` mirroring the CLI contract and returning
the context pack as JSON.

Planner telemetry is exported via Prometheus metrics
(`planner_steps_total`, `planner_hints_total`,
`planner_duration_seconds`, `planner_preview_docs`,
`planner_coverage_ratio`, `planner_confidence_ratio`,
`planner_guardrail_hits`, `planner_escalations_total`,
`planner_critic_revisions_total`, `planner_errors_total`) so agents can
track plan depth, coverage, and critic escalations in alignment with the
Plan→Execute→Critic loop. Guardrail counters are emitted via
`guardrail_violations_total` grouped by reason.

# ### Planned: Escalation Metadata in API

-   gRPC: `QueryResponse` will gain an optional `escalation` block with
    `reason`, `target_node`, `target_tier`, `policy`, `coverage`, and
    `confidence`. Existing clients remain compatible.
-   REST: the Ask response will include a header `X-Fluxibri-Escalation`
    (e.g., `reason=coverage_low;target=worker_big;tier=big`) and a JSON
    `escalation` object mirroring the gRPC shape.
-   See plan: technical/plans/API_Escalation_Metadata.md

# ### Phase A Defaults (recommended)

-   `FOCUS_MODE_SENTENCES=1` und `FOCUS_MODE_MAX_SENTENCES=3` für
    satzweisen Kontext.
-   `RERANK_ENABLE=1` und `RERANK_PROVIDER=llama-server` aktivieren
    Cross‑Encoder‑Reranking (fällt auf `overlap` zurück, wenn kein
    Rerank-Endpunkt erreichbar ist).
-   Planner‑Schwellen: `PLANNER_COVERAGE_STOP=0.75`,
    `PLANNER_CONFIDENCE_THRESHOLD=0.65`,
    `PLANNER_ESCALATE_THRESHOLD=0.25`.
-   Guardrails: `TOOL_ALLOWLIST`, `TOOL_DENYLIST`,
    `GUARDRAIL_EVAL_HOOKS=true` nach Bedarf.

# ## Retriever Service (`retriever`)

The retriever service handles context retrieval using either
Redis/RediSearch or Warp-Core.

# ### gRPC Endpoints

**Service:** `fluxibri.retriever.RetrievalService`

-   **Retrieve** - Retrieve relevant context
    - **Input:** `RetrievalRequest`
    - **Output:** `RetrievalResponse`
    - **Port:** 9001 (default)
-   **Index** - Index new documents
    - **Input:** `IndexRequest`
    - **Output:** `IndexResponse`
    - **Port:** 9001 (default)

# ### Environment Variables

``` bash
# Retriever Configuration
RETRIEVER_GRPC_PORT=9001
RETRIEVER_CONTEXT_STORE=warp  # or 'redis'

# Warp-Core Settings (when CTX_STORE=warp)
WARP_STORE_PATH=/opt/fluxibri/warp_store
WARP_REFINE=true
WARP_USE_TREE=true

# Redis Settings (fallback)
REDIS_HOST=localhost
REDIS_PORT=6379
REDIS_PASSWORD=your_password
```

# ## Voice Service (`voiceworker`)

The voice service handles speech-to-text and text-to-speech operations
using WebRTC.

# ### gRPC Endpoints

**Service:** `fluxibri.voice.VoiceService`

-   **Transcribe** - Convert audio to text
    - **Input:** `AudioRequest`
    - **Output:** `TranscriptionResponse`
    - **Port:** 9002 (default)
-   **Synthesize** - Convert text to audio
    - **Input:** `SynthesisRequest`
    - **Output:** `AudioResponse`
    - **Port:** 9002 (default)

# ### Environment Variables

``` bash
# Voice Service Configuration
VOICE_GRPC_PORT=9002
WHISPER_MODEL_PATH=/opt/fluxibri/models/whisper
PIPER_MODEL_PATH=/opt/fluxibri/models/piper

# WebRTC Settings
WEBRTC_ICE_SERVERS=stun:stun.l.google.com:19302
WEBRTC_AUDIO_CODEC=opus
```

# # REST API Endpoints

# ## OpenAI-Compatible API

Fluxibri provides OpenAI-compatible REST endpoints for easy integration.

# ### Base URL

    http://localhost:8100/v1

# ### Endpoints

**POST /v1/chat/completions** - OpenAI-compatible chat completions -
Supports streaming responses - Request/Response format matches OpenAI
API

**POST /v1/embeddings** - Generate text embeddings - Used by phi-mini
service for context retrieval

**POST /v1/audio/transcriptions** - Speech-to-text transcription -
Supports various audio formats

**GET /v1/jobs/{job_id}/status** - Streams Server-Sent Events containing
job progress updates (`event`, `job_id`, `ts`, metrics) - Mirrors the
Redis `status:<job_id>` channel and includes an initial snapshot from
`job_status:<job_id>` - Response headers:
`Content-Type: text/event-stream`, `Cache-Control: no-cache`,
`Connection: keep-alive`

**POST /v1/audio/speech** - Text-to-speech synthesis - Returns audio
data

# ## Health Endpoints

**GET /health** - Overall service health - Returns 200 if all services
are healthy

**GET /health/orchestrator** - Orchestrator-specific health check

**GET /health/retriever** - Retriever-specific health check

**GET /health/voice** - Voice service health check

# ## Metrics Endpoint

**GET /metrics** - Prometheus metrics endpoint - Requires `PROM_PORT`
environment variable

# # WebSocket Endpoints

# ## Real-time Chat

**WebSocket URL:** `ws://localhost:8100/ws/chat`

Used for real-time chat interactions with streaming responses.

**Message Format:**

``` json
{
  "type": "chat_request",
  "conversation_id": "optional_id",
  "messages": [
    {
      "role": "user",
      "content": "Hello, how can you help me?"
    }
  ],
  "stream": true
}
```

# ## Voice Communication

**WebSocket URL:** `ws://localhost:8100/ws/voice`

Used for real-time voice communication with WebRTC integration.

# # Protocol Buffers

# ## Core Protobuf Definitions

The API is defined using Protocol Buffers. Key message types include:

# ### GenerateRequest

``` protobuf
message GenerateRequest {
  string prompt = 1;
  string model = 2;
  int32 max_tokens = 3;
  float temperature = 4;
  repeated ChatMessage messages = 5;
  map<string, string> metadata = 6;
}
```

# ### GenerateResponse

``` protobuf
message GenerateResponse {
  string text = 1;
  bool done = 2;
  map<string, float> usage = 3;
}
```

# ### RetrievalRequest

``` protobuf
message RetrievalRequest {
  string query = 1;
  int32 top_k = 2;
  float score_threshold = 3;
  string context_type = 4;
}
```

# # Authentication

# ## API Key Authentication

For REST endpoints, provide API key via header:

    Authorization: Bearer your_api_key

# ## gRPC Authentication

gRPC services use TLS certificates for authentication: - Client
certificates for service-to-service communication - Server certificates
for external API access

# ## Environment Variables

``` bash
# API Key (for REST endpoints)
API_KEY=your_secure_api_key

# TLS Certificates
GRPC_CERT_FILE=/opt/fluxibri/certs/server.crt
GRPC_KEY_FILE=/opt/fluxibri/certs/server.key
GRPC_CA_FILE=/opt/fluxibri/certs/ca.crt

# Worker Authentication
WORKER_CERT_FILE=/opt/fluxibri/certs/worker.crt
WORKER_KEY_FILE=/opt/fluxibri/certs/worker.key
```

# # Error Handling

# ## HTTP Status Codes

-   **200** - Success
-   **400** - Bad Request (invalid parameters)
-   **401** - Unauthorized (invalid API key)
-   **429** - Rate Limited (too many requests)
-   **500** - Internal Server Error
-   **503** - Service Unavailable

# ## gRPC Status Codes

-   **0** - OK
-   **3** - INVALID_ARGUMENT
-   **5** - NOT_FOUND
-   **7** - PERMISSION_DENIED
-   **14** - UNAVAILABLE
-   **16** - UNAUTHENTICATED

# ## Error Response Format

**REST API:**

``` json
{
  "error": {
    "code": "INVALID_REQUEST",
    "message": "The provided request is invalid",
    "details": {
      "field": "prompt",
      "issue": "required"
    }
  }
}
```

**gRPC:**

``` protobuf
message Error {
  string code = 1;
  string message = 2;
  map<string, string> details = 3;
}
```

# # Rate Limiting

# ## Default Limits

-   **Chat Completions:** 100 requests per minute
-   **Embeddings:** 1000 requests per minute
-   **Audio:** 50 requests per minute

# ## Custom Limits

Configure via environment variables:

``` bash
# Rate Limiting
RATE_LIMIT_CHAT_RPM=100
RATE_LIMIT_EMBEDDINGS_RPM=1000
RATE_LIMIT_AUDIO_RPM=50

# Burst Limits
RATE_LIMIT_CHAT_BURST=20
RATE_LIMIT_EMBEDDINGS_BURST=100
RATE_LIMIT_AUDIO_BURST=10
```

# # Monitoring and Metrics

# ## Prometheus Metrics

All services expose Prometheus metrics:

-   **grpc_server_requests_total** - gRPC request count
-   **http_requests_total** - HTTP request count
-   **request_duration_seconds** - Request latency
-   **active_connections** - Current connections
-   **worker_pool_size** - Worker pool utilization

# ## Health Checks

Services implement gRPC health checks:

``` bash
# Check orchestrator health
grpcurl -cacert certs/ca.crt localhost:9000 grpc.health.v1.Health/Check

# Check retriever health
grpcurl -cacert certs/ca.crt localhost:9001 grpc.health.v1.Health/Check
```

# # Client Libraries

# ## Go Client

``` go
package main

import (
    "context"
    "log"

    "github.com/mfahsold/fluxibri_core/pkg/proto"
    "google.golang.org/grpc"
    "google.golang.org/grpc/credentials/insecure"
)

func main() {
    conn, err := grpc.Dial("localhost:9000", grpc.WithTransportCredentials(insecure.NewCredentials()))
    if err != nil {
        log.Fatal(err)
    }
    defer conn.Close()

    client := proto.NewLLMServiceClient(conn)

    // Stream generation
    stream, err := client.GenerateStream(context.Background(), &proto.GenerateRequest{
        Prompt: "Hello, world!",
        MaxTokens: 100,
    })

    for {
        resp, err := stream.Recv()
        if err != nil {
            break
        }
        log.Print(resp.Text)
    }
}
```

# ## Python Client

``` python
import grpc
from fluxibri_core import orchestrator_pb2, orchestrator_pb2_grpc

def main():
    channel = grpc.insecure_channel('localhost:9000')
    stub = orchestrator_pb2_grpc.LLMServiceStub(channel)

# Simple generation
    response = stub.Generate(orchestrator_pb2.GenerateRequest(
        prompt="Hello, world!",
        max_tokens=100
    ))

    print(response.text)

if __name__ == '__main__':
    main()
```

# ## JavaScript/TypeScript Client

``` typescript
import { LLMServiceClient } from './proto/llm_service_grpc_pb';
import { GenerateRequest } from './proto/llm_service_pb';

const client = new LLMServiceClient('localhost:9000', grpc.credentials.createInsecure());

const request = new GenerateRequest();
request.setPrompt('Hello, world!');
request.setMaxTokens(100);

const stream = client.generateStream(request);
stream.on('data', (response) => {
  console.log(response.getText());
});
```

# # Best Practices

# ## Connection Management

1.  **Reuse Connections** - Maintain persistent connections for better
    performance
2.  **Handle Timeouts** - Implement appropriate timeouts for your use
    case
3.  **Retry Logic** - Implement exponential backoff for failed requests
4.  **Connection Pooling** - Use connection pooling for high-throughput
    applications

# ## Error Handling

1.  **Check Status Codes** - Always check HTTP/gRPC status codes
2.  **Parse Error Details** - Extract detailed error information for
    debugging
3.  **Log Errors** - Log errors with context for troubleshooting
4.  **Graceful Degradation** - Handle service unavailability gracefully

# ## Performance Optimization

1.  **Use Streaming** - Prefer streaming responses for large outputs
2.  **Batch Requests** - Batch similar requests when possible
3.  **Cache Results** - Cache frequently requested data
4.  **Monitor Metrics** - Track performance metrics for optimization

# # Troubleshooting

# ## Common Issues

**Connection Refused** - Check if services are running - Verify port
configuration - Check firewall settings

**Authentication Failed** - Verify API key configuration - Check
certificate paths - Ensure certificate validity

**Timeout Errors** - Increase timeout values - Check network latency -
Monitor service load

**Rate Limit Exceeded** - Implement request throttling - Upgrade rate
limits if needed - Distribute requests across time

# ## Debug Logging

Enable debug logging for troubleshooting:

``` bash
# Orchestrator debug
DEBUG_ORCHESTRATOR=1 ./orchestrator

# Retriever debug
DEBUG_RETRIEVER=1 ./retriever

# Voice service debug
DEBUG_VOICE=1 ./voiceworker
```

# ## Log Locations

-   **Application logs:** `logs/`
-   **System logs:** `/var/log/fluxibri/`
-   **Container logs:** `docker logs <container_name>`

# # Support

For API-related issues:

1.  **Check Logs** - Review service logs for error details
2.  **Test Endpoints** - Use health checks to verify service status
3.  **Review Configuration** - Verify environment variables and
    certificates
4.  **Report Issues** - [GitHub
    Issues](https://github.com/mfahsold/fluxibri_core/issues)

# # API Versioning

Current API version: **v1**

-   API versions are included in URL paths
-   Breaking changes increment major version
-   Deprecated endpoints show warning headers
-   Version support follows semantic versioning

------------------------------------------------------------------------

*This documentation is automatically generated and kept in sync with the
codebase. Last updated: 2025-09-28*
