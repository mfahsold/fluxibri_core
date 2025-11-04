# Open WebUI Configuration for llm-d Distributed Inference

This guide provides best practices for configuring Open WebUI to use
fluxibri's llm-d distributed inference system as a custom
OpenAI-compatible backend.

# # ⚡ Quick Start (Phase 1 - Recommended)

**TL;DR**: Use **direct OpenAI-compatible integration** for simplest
setup with best performance.

``` bash
# 1. Stack already configured for direct integration
./fluxibri up --quick

# 2. Open browser: http://localhost:3000
# 3. Select model: llmd-micro, llmd-small, or llmd-big
# 4. Start chatting!

# 5. Test E2E flow
./scripts/test_open_webui_integration.sh
```

**Why Phase 1 is recommended**: - ✅ **Simplest setup**: Open WebUI →
api_server:8100/v1 (one network hop) - ✅ **Lowest latency**: No
middleware overhead - ✅ **Fully functional**: llm-d tier cascade,
energy routing, streaming all work - ✅ **Pre-configured**:
docker-compose.yml already set up with correct endpoints

**When to use Pipelines (Phase 2/3)** ⏸️: - ❌ **Don't use** for basic
llm-d integration (official docs recommend against it) - ✅ **Use when**
you need: Rate limiting, LLM monitoring (Langfuse/Datadog), automatic
translation, security filtering - See [Pipelines Framework
section](#pipelines-framework-phase-23-optional) for details

------------------------------------------------------------------------

# # Overview

**Open WebUI** is an extensible, self-hosted AI interface that supports
OpenAI-compatible APIs. **fluxibri's llm-d** is a distributed inference
gateway implementing tier-based routing (micro → small → big) with
energy-aware fallback and SSE streaming.

**Integration Goal**: Route Open WebUI chat requests through llm-d's
OpenAI-compatible API instead of directly to Ollama/OpenAI.

# # Architecture (Phase 1 - Direct Integration)

    User (Browser)
        ↓
    Open WebUI (port 3000)
        ↓ HTTP POST /v1/chat/completions
    fluxibri API Server (port 8100)  ← OPENAI_API_BASE_URL
        ↓ gRPC
    Orchestrator (port 9090) + llm-d Gateway
        ↓ Tier Cascade
    [micro → small → big] InferencePools
        ↓
    Ollama/vLLM Backends

**Key Difference from Pipelines Architecture**: - **Phase 1**: Open
WebUI talks directly to api_server (recommended) - **Phase 2/3**: Open
WebUI → Pipelines middleware → api_server (optional, for value-add
features)

------------------------------------------------------------------------

# # Configuration Methods

Open WebUI supports **three methods** for configuring custom
OpenAI-compatible backends. **Use Method 1 for Phase 1**.

# ## Method 1: Docker Compose Environment Variables (✅ Recommended for Phase 1)

**Best for**: Docker Compose deployments (default fluxibri setup).

**Already configured!** The stack is pre-configured with direct
integration. No manual changes needed.

# ### Current Configuration (deploy/compose/docker-compose.yml)

``` yaml
services:
  open-webui:
    image: ghcr.io/open-webui/open-webui:main
    ports:
      - "3000:8080"
    environment:
# PHASE 1: Direct OpenAI-compatible integration (recommended)
      OPENAI_API_BASE_URL: "http://api_server:8100/v1"
      OPENAI_API_KEY: "dummy"  # llm-d doesn't require authentication

# WebUI configuration
      WEBUI_NAME: "Fluxibri llm-d Gateway"
      DEFAULT_MODELS: "llmd-micro,llmd-small,llmd-big"

# Security & Privacy (CRITICAL)
      WEBUI_SECRET_KEY: "${WEBUI_SECRET_KEY}"  # Set in .env.local (32+ random bytes)
      SCARF_NO_ANALYTICS: "true"               # Disable analytics
      DO_NOT_TRACK: "true"                     # Respect privacy
      ANONYMIZED_TELEMETRY: "false"            # No telemetry

# Database persistence
      DATABASE_URL: "sqlite:////app/backend/data/webui.db"

# Disable Ollama direct connection (use llm-d orchestration)
      ENABLE_OLLAMA_API: "false"
    depends_on:
      - api_server
      - redis
    volumes:
      - open_webui_data:/app/backend/data
    deploy:
      resources:
        limits:
          memory: 2G      # Prevent memory leaks from crashing host
          cpus: "1.0"
        reservations:
          memory: 512M
    healthcheck:
      test: ["CMD-SHELL", "curl -sf http://localhost:8080/health || exit 1"]
      interval: 30s
      timeout: 10s
      retries: 3
      start_period: 45s  # Wait for DB migration (15-30s typical)
```

**Key Security Features** (added 2025-10-28): - ✅ **WEBUI_SECRET_KEY**:
32-byte random key for session encryption - ✅ **Telemetry disabled**:
No analytics, tracking, or anonymous stats - ✅ **Explicit
DATABASE_URL**: Prevents accidental `/tmp/` database - ✅ **Resource
limits**: Prevents memory leaks from crashing host - ✅ **Startup grace
period**: 45s allows DB migration to complete

# ### Verification Steps

**1. Start the stack**:

``` bash
./fluxibri up --quick
```

**2. Check Open WebUI is running**:

``` bash
docker ps | grep open-webui
# Expected: open-webui container with status "Up X seconds"
```

**3. Verify models endpoint**:

``` bash
curl http://localhost:8100/v1/models | jq '.data[] | {id, tier, type}'
```

Expected output:

``` json
{
  "id": "llmd-micro",
  "tier": "micro",
  "type": "chat"
}
{
  "id": "llmd-small",
  "tier": "small",
  "type": "chat"
}
{
  "id": "llmd-big",
  "tier": "big",
  "type": "chat"
}
```

**4. Run E2E integration test**:

``` bash
./scripts/test_open_webui_integration.sh
```

**5. Access Open WebUI**: - Open browser: http://localhost:3000 - Create
account or sign in - Select model: **llmd-micro** (fastest),
**llmd-small** (balanced), or **llmd-big** (best quality) - Send a test
message: "Hello, test tier cascade"

# ### Environment Variable Reference

  -----------------------------------------------------------------------------
  Variable                Default Value                      Purpose
  ----------------------- ---------------------------------- ------------------
  `OPENAI_API_BASE_URL`   `http://api_server:8100/v1`        llm-d gateway
                                                             endpoint (Phase 1)

  `OPENAI_API_KEY`        `dummy`                            Placeholder (llm-d
                                                             ignores auth)

  `WEBUI_NAME`            `Fluxibri llm-d Gateway`           UI display name

  `DEFAULT_MODELS`        `llmd-micro,llmd-small,llmd-big`   Available tier
                                                             models

  `ENABLE_OLLAMA_API`     `false`                            Disable direct
                                                             Ollama (use llm-d)
  -----------------------------------------------------------------------------

**Network Context**: - **Inside containers**: Use Docker service names
(`api_server:8100`) - **From host**: Use `localhost:8100`

------------------------------------------------------------------------

# ## Method 2: Admin Panel UI Configuration (Recommended for Existing Installations)

**Best for**: Open WebUI already running, want to add fluxibri as an
additional backend.

# ### Configuration Steps

1.  **Access Admin Panel**:

    - Open http://localhost:3000
    - Log in with admin credentials
    - Navigate to **Settings** → **Connections** → **OpenAI API**

2.  **Add Custom API Connection**:

    **API URL**: `http://host.docker.internal:8100/v1` *(Use
    `host.docker.internal` if Open WebUI runs in Docker,
    `localhost:8100` for native installations)*

    **API Key**: `dummy` or leave blank

3.  **Test Connection**:

    - Click **Test Connection** button
    - Should show: ✅ "Connection successful"
    - If fails: Check `docker logs open-webui` and
        `docker logs compose-api_server-1`

4.  **Verify Models**:

    - Navigate to **Workspace** → **Models**
    - Should see llm-d tiers: `micro`, `small`, `big`
    - If models don't appear: Check API server implements `/v1/models`
        endpoint

**Troubleshooting**: - **"Connection refused"**: API server not
reachable from Open WebUI container - Verify:
`docker exec -it open-webui ping api_server` - Fix: Add
`--add-host=host.docker.internal:host-gateway` to Open WebUI docker run
command - **"Invalid API key"**: llm-d requires authentication - Check:
`.env` or `.env.local` for `LLMD_API_KEY` setting - Fix: Set
`OPENAI_API_KEY` in Open WebUI to match

------------------------------------------------------------------------

# ## Method 3: Pipelines Framework (Advanced - For Custom Logic)

**Best for**: Need custom pre-processing, filtering, or routing logic
before llm-d.

**Note**: This method adds complexity. Only use if you need
Pipelines-specific features (rate limiting, translation, toxic message
filtering, etc.).

# ### Overview

[Open WebUI Pipelines](https://github.com/open-webui/pipelines) is a
plugin framework for custom logic. You can create a pipeline that
forwards requests to llm-d.

# ### Configuration Steps

1.  **Deploy Pipelines service**:

``` yaml
# Add to deploy/compose/docker-compose.yml
services:
  pipelines:
    image: ghcr.io/open-webui/pipelines:main
    container_name: pipelines
    ports:
      - "9099:9099"
    volumes:
      - pipelines:/app/pipelines
    environment:
      - PIPELINES_API_KEY=0p3n-w3bu!
    restart: unless-stopped

volumes:
  pipelines:
```

2.  **Create llm-d forwarding pipeline**
    (`pipelines/llmd_proxy_pipeline.py`):

``` python
"""
title: llm-d Distributed Inference Pipeline
author: fluxibri
version: 1.0.0
required_open_webui_version: 0.3.0
"""

from typing import List, Union, Generator, Iterator
import requests
import json

class Pipeline:
    def __init__(self):
        self.name = "llm-d Distributed Inference"
        self.llmd_base_url = "http://api_server:8100/v1"

    async def on_startup(self):
        print(f"llm-d Pipeline initialized: {self.llmd_base_url}")

    async def on_shutdown(self):
        print("llm-d Pipeline shutting down")

    def pipe(
        self, user_message: str, model_id: str, messages: List[dict], body: dict
    ) -> Union[str, Generator, Iterator]:
# Forward request to llm-d gateway
        try:
            response = requests.post(
                f"{self.llmd_base_url}/chat/completions",
                json={
                    "model": model_id,
                    "messages": messages,
                    "stream": body.get("stream", False),
                    **body  # Pass through other parameters
                },
                stream=body.get("stream", False)
            )

            if body.get("stream"):
# Stream SSE responses
                for line in response.iter_lines():
                    if line:
                        yield line.decode('utf-8')
            else:
# Return complete response
                return response.json()

        except Exception as e:
            return f"Error connecting to llm-d: {str(e)}"
```

3.  **Configure Open WebUI to use Pipelines**:
    - **Admin Panel** → **Settings** → **Connections** → **OpenAI
        API**
    - **API URL**: `http://pipelines:9099`
    - **API Key**: `0p3n-w3bu!`
4.  **Upload pipeline**:
    - **Admin Panel** → **Settings** → **Pipelines**
    - **Upload File**: Select `llmd_proxy_pipeline.py`

**When to use Pipelines**: - ✅ Need rate limiting, content filtering,
or translation - ✅ Want to pre-process requests before llm-d - ✅ Need
to intercept/modify responses - ❌ Just want basic llm-d integration
(use Method 1 or 2 instead)

------------------------------------------------------------------------

# # Model Configuration

# ## Exposing llm-d Tiers as Separate Models

fluxibri's llm-d uses **tier-based routing** (micro, small, big). You
can expose these as separate models in Open WebUI:

# ### Option A: Use Tier Names Directly

**API Server Response** (`GET /v1/models`):

``` json
{
  "object": "list",
  "data": [
    {
      "id": "micro",
      "object": "model",
      "created": 1698793600,
      "owned_by": "fluxibri"
    },
    {
      "id": "small",
      "object": "model",
      "created": 1698793600,
      "owned_by": "fluxibri"
    },
    {
      "id": "big",
      "object": "model",
      "created": 1698793600,
      "owned_by": "fluxibri"
    }
  ]
}
```

**Result**: Users see "micro", "small", "big" in model selector.

# ### Option B: User-Friendly Display Names

**Implementation**: Add `name` field to model metadata:

``` json
{
  "id": "micro",
  "object": "model",
  "name": "Fluxibri Micro (Fast, Energy-Efficient)",
  "description": "TinyLlama 1.1B - Best for simple queries, low latency",
  "owned_by": "fluxibri"
}
```

**Requires**: Custom model metadata endpoint in API server.

------------------------------------------------------------------------

# # Pipelines Framework (Phase 2/3 - Optional)

**⚠️ RECOMMENDATION**: **Do NOT use Pipelines for basic llm-d
integration**. The official Pipelines documentation explicitly states:

> "If your goal is simply to add support for additional providers like
> Anthropic or basic filters, you likely don't need Pipelines."

# ## When to Use Pipelines

**Use Pipelines when**: - ✅ You need **computationally heavy
middleware** (complex Python logic offloaded from Open WebUI) - ✅ You
need **custom pre/post-processing**: Rate limiting, content filtering,
automatic translation - ✅ You need **LLM monitoring**: Langfuse,
Datadog, Opik integration - ✅ You need **security filtering**: Prompt
injection detection, toxic content filtering

**Don't use Pipelines when**: - ❌ You just want OpenAI-compatible
provider integration (use Phase 1 direct integration) - ❌ You want
simple model routing (llm-d already does this) - ❌ You want low latency
(Pipelines adds extra network hop)

# ## Pipelines Architecture

    Open WebUI (port 3000)
        ↓
    Pipelines Middleware (port 9099)
        ↓ inlet() → Custom Logic → outlet()
    fluxibri API Server (port 8100)
        ↓
    llm-d Tier Cascade

# ## Key Features

**Bidirectional Communication** ✅: -
`async def inlet(body: dict, user: dict) -> dict:` - Pre-processing
(modify request) - `async def outlet(body: dict, user: dict) -> dict:` -
Post-processing (modify response) -
`yield {"event": {"type": "status", "data": {...}}}` - Progress updates
during streaming

**Configuration Management**: - `class Valves(BaseModel):` -
User-configurable parameters (like environment variables) - Editable via
Open WebUI Admin Panel → Settings → Pipelines - **Global per pipeline**
(not per-user, but user context available in hooks)

**Example Use Cases** (from official examples): - Rate limiting per user
(`rate_limit_filter_pipeline.py`) - Automatic translation
(`libretranslate_filter_pipeline.py`) - LLM monitoring
(`langfuse_filter_pipeline.py`, `opik_filter_pipeline.py`) - Toxic
content filtering (`detoxify_filter_pipeline.py`)

# ## Example: llm-d Pipelines Filter

**Hypothetical use case**: Add rate limiting to prevent API abuse.

``` python
# pipelines/llmd_filter.py
from pydantic import BaseModel
from typing import List, Optional

class Pipeline:
    class Valves(BaseModel):
        pipelines: List[str] = ["*"]  # Apply to all models
        priority: int = 0
        LLMD_BASE_URL: str = "http://api_server:8100"
        RATE_LIMIT_PER_USER: int = 10  # Requests per minute

    def __init__(self):
        self.type = "filter"
        self.name = "llm-d Rate Limiter"
        self.valves = self.Valves()
        self.user_requests = {}  # Track per-user requests

    async def inlet(self, body: dict, user: Optional[dict] = None) -> dict:
# Rate limiting logic (before llm-d)
        user_id = user.get("id") if user else "anonymous"

        if self.rate_limited(user_id):
            raise Exception(f"Rate limit exceeded: {self.valves.RATE_LIMIT_PER_USER}/min")

        self.log_request(user_id)
        return body  # Pass request to llm-d

    async def outlet(self, body: dict, user: Optional[dict] = None) -> dict:
# Post-processing (after llm-d response)
# Example: Log response metrics, add custom metadata
        return body
```

**Deployment**:

``` yaml
# deploy/compose/docker-compose.yml
services:
  pipelines:
    image: ghcr.io/open-webui/pipelines:main
    ports:
      - "9099:9099"
    environment:
      PIPELINES_API_KEY: "your-secret-key"
      LLMD_BASE_URL: "http://api_server:8100"
    volumes:
      - ./pipelines:/app/pipelines  # Mount custom pipelines

  open-webui:
    environment:
# Change Phase 1 to use Pipelines middleware
      OPENAI_API_BASE_URL: "http://pipelines:9099"  # Not api_server anymore
      OPENAI_API_KEY: "your-secret-key"
```

**Trade-offs**: - ✅ **Pros**: Custom logic, monitoring, rate limiting -
❌ **Cons**: Extra network hop (\~10-50ms latency), additional
container, complexity

# ## Migration Path: Phase 1 → Phase 2/3

**When you're ready**:

1.  Deploy Pipelines container (see docker-compose snippet above)
2.  Create custom filter pipeline (e.g., `llmd_filter.py`)
3.  Update `OPENAI_API_BASE_URL` in Open WebUI config: `api_server:8100`
    → `pipelines:9099`
4.  Test: Verify middleware hooks execute (check Pipelines logs)
5.  Monitor: Check latency impact, resource usage

**Documentation**: See official Pipelines repo for full examples:
https://github.com/open-webui/pipelines

------------------------------------------------------------------------

# # Testing the Integration

# ## 1. Verify API Server Endpoint

``` bash
# From host
curl http://localhost:8100/v1/models

# Expected output:
# {"object":"list","data":[{"id":"micro",...}]}
```

# ## 2. Test Chat Completion via cURL

``` bash
curl -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "micro",
    "messages": [
      {"role": "user", "content": "Hello, test llm-d integration"}
    ],
    "stream": false
  }'
```

**Expected**: JSON response with `choices[0].message.content`.

# ## 3. Test Streaming

``` bash
curl -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "small",
    "messages": [
      {"role": "user", "content": "Explain distributed inference"}
    ],
    "stream": true
  }'
```

**Expected**: SSE stream with `data: {"choices":[...]}` chunks.

# ## 4. Test via Open WebUI

1.  Open http://localhost:3000
2.  Select "micro" model from dropdown
3.  Send message: "Hello, test distributed inference"
4.  Verify:
    - ✅ Response appears in chat
    - ✅ Check `docker logs compose-orchestrator-1` for tier selection
        logs
    - ✅ Check SSE streaming works (response appears incrementally)

------------------------------------------------------------------------

# # Troubleshooting

# ## Issue 1: "Connection Refused" from Open WebUI

**Symptoms**:

    ERROR: Failed to fetch models from http://api_server:8100/v1/models

**Root Cause**: Open WebUI container can't reach `api_server` service.

**Solutions**:

1.  **Verify Docker network**:

    ``` bash
    docker network inspect compose_default
# Should show both open-webui and api_server
    ```

2.  **Test connectivity**:

    ``` bash
    docker exec -it open-webui sh -c 'wget -O- http://api_server:8100/v1/models'
    ```

3.  **Fix DNS resolution**:

    - Add to `docker-compose.yml`:

        ``` yaml
        services:
          open-webui:
            networks:
              - default
        ```

4.  **Use `host.docker.internal` for host services**:

    ``` yaml
    environment:
      - OPENAI_API_BASE_URL=http://host.docker.internal:8100/v1
    extra_hosts:
      - "host.docker.internal:host-gateway"
    ```

------------------------------------------------------------------------

# ## Issue 2: Models Don't Appear in Open WebUI

**Symptoms**: - Open WebUI shows "No models available" - Model selector
is empty

**Root Cause**: API server doesn't implement `/v1/models` endpoint
correctly.

**Solutions**:

1.  **Verify endpoint exists**:

    ``` bash
    curl http://localhost:8100/v1/models
    ```

2.  **Check API server logs**:

    ``` bash
    docker logs compose-api_server-1 --tail=50
# Look for: "GET /v1/models" requests
    ```

3.  **Implement `/v1/models` endpoint**:

    ``` go
    // pkg/api/server.go
    router.GET("/v1/models", handleListModels)

    func handleListModels(c *gin.Context) {
        models := []map[string]interface{}{
            {"id": "micro", "object": "model", "owned_by": "fluxibri"},
            {"id": "small", "object": "model", "owned_by": "fluxibri"},
            {"id": "big", "object": "model", "owned_by": "fluxibri"},
        }
        c.JSON(200, map[string]interface{}{
            "object": "list",
            "data": models,
        })
    }
    ```

------------------------------------------------------------------------

# ## Issue 3: SSE Streaming Not Working

**Symptoms**: - Response appears all at once (not incrementally) -
Browser shows "EventSource failed" errors

**Root Cause**: SSE headers not set correctly or buffering issues.

**Solutions**:

1.  **Verify SSE headers**:

    ``` bash
    curl -N -X POST http://localhost:8100/v1/chat/completions \
      -H "Content-Type: application/json" \
      -d '{"model":"micro","messages":[{"role":"user","content":"test"}],"stream":true}'
    ```

    **Expected headers**:

        Content-Type: text/event-stream
        Cache-Control: no-cache
        Connection: keep-alive

2.  **Check for buffering**:

    - Nginx/reverse proxy may buffer responses
    - Add to nginx config: `proxy_buffering off;`

3.  **Enable debug logging**:

    ``` bash
# In .env.local
    LOG_LEVEL=debug

# Restart API server
    docker compose -f deploy/compose/docker-compose.yml restart api_server
    ```

------------------------------------------------------------------------

# ## Issue 4: Tier Cascade Not Triggering

**Symptoms**: - All requests go to `micro` tier - No fallback to `small`
or `big` on complex queries

**Root Cause**: Query complexity classifier not working or tier
configuration missing.

**Solutions**:

1.  **Check orchestrator logs**:

    ``` bash
    docker logs compose-orchestrator-1 --tail=100 | grep "tier selection"
# Should show: "Selected tier: micro/small/big based on complexity"
    ```

2.  **Test with complex query**:

    ``` bash
    curl -X POST http://localhost:8100/v1/chat/completions \
      -H "Content-Type: application/json" \
      -d '{
        "model": "micro",
        "messages": [{
          "role": "user",
          "content": "Write a detailed analysis of quantum computing architectures, comparing superconducting qubits, trapped ions, and topological qubits. Include error correction schemes and scalability challenges."
        }],
        "stream": false
      }'
    ```

    **Expected**: Orchestrator logs show tier escalation
    (`micro → small → big`).

3.  **Verify tier configuration**:

    ``` bash
# Check llm-d InferencePool endpoints are registered
    redis-cli -h localhost -p 6379
    > KEYS fluxibri:pools:*
# Should show: fluxibri:pools:micro, fluxibri:pools:small, fluxibri:pools:big
    ```

------------------------------------------------------------------------

# ## Issue 5: Authentication Errors

**Symptoms**:

    ERROR: 401 Unauthorized - Invalid API key

**Root Cause**: API server requires authentication but Open WebUI uses
wrong/missing key.

**Solutions**:

1.  **Check API server auth config**:

    ``` bash
    grep "API_KEY\|AUTH" .env .env.local
    ```

2.  **Disable auth for testing**:

    ``` bash
# In .env.local
    LLMD_REQUIRE_AUTH=false

# Restart API server
    docker compose -f deploy/compose/docker-compose.yml restart api_server
    ```

3.  **Set correct API key in Open WebUI**:

    - **Admin Panel** → **Settings** → **Connections** → **OpenAI
        API**
    - **API Key**: Copy value from `.env.local` → `LLMD_API_KEY`

------------------------------------------------------------------------

# # Performance Optimization

# ## Enable HTTP/2

**Benefits**: Reduced latency for streaming, multiplexing

**Configuration**:

``` yaml
# deploy/compose/docker-compose.yml
services:
  api_server:
    environment:
      - HTTP2_ENABLED=true
```

**Verification**:

``` bash
curl -I --http2 http://localhost:8100/v1/models
# Should show: HTTP/2 200
```

------------------------------------------------------------------------

# ## Connection Pooling

**Issue**: Creating fresh llm-d client per request adds latency.

**Solution**: Reuse existing client (already implemented in
`pkg/orchestrator/llmd_stream.go:93-115`).

**Verification**:

``` bash
# Check orchestrator logs for client reuse
docker logs compose-orchestrator-1 | grep "Reusing existing llmd client"
```

------------------------------------------------------------------------

# ## Enable Caching

**Use case**: Repeated queries (e.g., "What is fluxibri?")

**Implementation**: Add Redis-based response cache in API server.

**Example**:

``` go
// pkg/api/cache.go
func getCachedResponse(queryHash string) (string, bool) {
    val, err := redisClient.Get(ctx, "cache:"+queryHash).Result()
    return val, err == nil
}
```

------------------------------------------------------------------------

# # Security Considerations

# ## 1. API Key Authentication

**Production setup**:

``` bash
# .env.local
LLMD_API_KEY=<generate strong random key>
LLMD_REQUIRE_AUTH=true
```

**Open WebUI config**:

``` yaml
environment:
  - OPENAI_API_KEY=${LLMD_API_KEY}
```

------------------------------------------------------------------------

# ## 2. Rate Limiting

**Protect against abuse**:

``` yaml
# Use Pipelines rate limit filter
# pipelines/rate_limit_pipeline.py
MAX_REQUESTS_PER_MINUTE = 30
```

**Or use nginx rate limiting**:

``` nginx
limit_req_zone $binary_remote_addr zone=llmd:10m rate=10r/s;

location /v1/chat/completions {
    limit_req zone=llmd burst=20;
    proxy_pass http://api_server:8100;
}
```

------------------------------------------------------------------------

# ## 3. CORS Configuration

**Issue**: Browser blocks requests due to CORS policy.

**Solution**: Configure API server CORS headers.

``` go
// pkg/api/server.go
router.Use(cors.New(cors.Config{
    AllowOrigins: []string{"http://localhost:3000"},
    AllowMethods: []string{"GET", "POST"},
    AllowHeaders: []string{"Content-Type", "Authorization"},
}))
```

------------------------------------------------------------------------

# # Production Deployment Checklist

-   [ ] **TLS/HTTPS enabled** for Open WebUI (required for PWA,
    microphone, location features)
-   [ ] **API authentication** configured (`LLMD_API_KEY` set)
-   [ ] **Rate limiting** enabled (prevent abuse)
-   [ ] **Monitoring** configured (Prometheus metrics for llm-d)
-   [ ] **Backup strategy** for Open WebUI database
    (`open-webui:/app/backend/data`)
-   [ ] **Reverse proxy** configured (Nginx/Caddy) with:
    - SSL termination
    - Compression (gzip/brotli)
    - Caching for static assets
    - WebSocket support for SSE streaming
-   [ ] **Health checks** configured:
    - Open WebUI: `http://localhost:3000/health`
    - API server: `http://localhost:8100/health`
    - Orchestrator: gRPC health check
-   [ ] **Logging** centralized (syslog, Loki, or similar)
-   [ ] **Resource limits** set (Docker memory/CPU limits)

------------------------------------------------------------------------

# # Example Production Docker Compose

``` yaml
version: "3.8"

services:
  open-webui:
    image: ghcr.io/open-webui/open-webui:main
    container_name: open-webui
    ports:
      - "3000:8080"
    volumes:
      - open-webui:/app/backend/data
    environment:
      - OPENAI_API_BASE_URL=http://api_server:8100/v1
      - OPENAI_API_KEY=${LLMD_API_KEY}
      - ENABLE_OLLAMA_API=false
      - ENABLE_OPENAI_API=true
      - WEBUI_SECRET_KEY=${WEBUI_SECRET_KEY}  # For session encryption
    depends_on:
      - api_server
    restart: unless-stopped
    networks:
      - fluxibri
    healthcheck:
      test: ["CMD", "wget", "-q", "--spider", "http://localhost:8080/health"]
      interval: 30s
      timeout: 10s
      retries: 3

  nginx:
    image: nginx:alpine
    container_name: nginx
    ports:
      - "443:443"
      - "80:80"
    volumes:
      - ./nginx.conf:/etc/nginx/nginx.conf:ro
      - ./certs:/etc/nginx/certs:ro
    depends_on:
      - open-webui
    restart: unless-stopped
    networks:
      - fluxibri

networks:
  fluxibri:
    driver: bridge

volumes:
  open-webui:
```

**Nginx config** (`nginx.conf`):

``` nginx
upstream open-webui {
    server open-webui:8080;
}

upstream api-server {
    server api_server:8100;
}

server {
    listen 443 ssl http2;
    server_name your-domain.com;

    ssl_certificate /etc/nginx/certs/fullchain.pem;
    ssl_certificate_key /etc/nginx/certs/privkey.pem;

# Open WebUI
    location / {
        proxy_pass http://open-webui;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;

# WebSocket support for SSE
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";

# Disable buffering for SSE
        proxy_buffering off;
        proxy_cache off;
    }

# API server (optional external access)
    location /api/ {
        proxy_pass http://api-server/v1/;
        proxy_set_header Host $host;
        proxy_buffering off;
    }
}

server {
    listen 80;
    server_name your-domain.com;
    return 301 https://$host$request_uri;
}
```

------------------------------------------------------------------------

# # Monitoring and Observability

# ## Prometheus Metrics

**Metrics exposed by llm-d**:

# Tier selection
    llmd_tier_selection_total{tier="micro|small|big"}

# Latency
    llmd_request_duration_seconds{tier="micro|small|big"}

# Errors
    llmd_errors_total{tier="micro|small|big",error_type="timeout|network|model"}

# Cascade events
    llmd_cascade_attempts_total{from_tier="micro|small",to_tier="small|big"}

**Grafana Dashboard**:

1.  Import dashboard from `docs/monitoring/grafana_llmd_dashboard.json`
2.  Configure Prometheus data source
3.  View metrics:
    - Request rate per tier
    - P50/P95/P99 latency
    - Error rate and types
    - Tier cascade frequency

------------------------------------------------------------------------

# # Troubleshooting

# ## Models Not Showing in Open Web UI

**Symptom**: Open Web UI shows no models or only "unknown-voice-model"

**Diagnosis**:
``` bash
# Check API endpoint directly
curl -s http://localhost:8100/v1/models | jq '.data | length'
# Expected: 4 (llmd-micro, llmd-small, llmd-big, voice)
# If 1: API server needs rebuild
```

**Root Causes**:

### 1. API Server Running Old Image (Most Common)

**Problem**: Container using outdated image without llm-d model definitions

**Solution**:
``` bash
# Check image age
docker inspect fluxibri-api_server-1 --format='{{.Created}}'

# Rebuild API server
cd /home/codeai/fluxibri_core
source .env
docker buildx bake -f deploy/config/docker-bake.hcl api_server --push

# Force recreate container with new image
REGISTRY=localhost:5000 TAG=latest \
  docker compose -f deploy/compose/docker-compose.yml \
  up -d --force-recreate --no-deps api_server

# Verify
sleep 5
curl -s http://localhost:8100/v1/models | jq '.data[].id'
```

### 2. Build Failed Due to Syntax Errors

**Problem**: Go compilation fails, old binary stays in image

**Solution**:
``` bash
# Check for syntax errors
go build -o /tmp/test_api ./cmd/api_server

# Common issue: SPDX header typo in main_test.go
# Fix: Ensure line 1 is `// SPDX-FileCopyrightText` (double slash)
```

### 3. Docker Compose Not Loading .env Variables

**Problem**: `REGISTRY` and `TAG` not set during build

**Solution**:
``` bash
# Explicit environment variables
REGISTRY=localhost:5000 TAG=$(git rev-parse --short HEAD) \
  docker compose -f deploy/compose/docker-compose.yml build api_server
```

# ## Connection Refused Errors

**Symptom**: Open Web UI shows "Connection refused" or "Failed to connect"

**Diagnosis**:
``` bash
# Check API server is running
docker ps --filter "name=api_server" --format "{{.Status}}"

# Check logs
docker logs fluxibri-api_server-1 --tail=50 | grep -i "listening"
# Expected: "OpenAI-compatible API listening on :8100"
```

**Solution**:
``` bash
# Verify docker-compose.yml has correct service name
# Open Web UI: OPENAI_API_BASE_URL: "http://api_server:8100/v1"
# (NOT "http://localhost:8100/v1" - localhost doesn't work in containers)

# Restart stack
docker compose -f deploy/compose/docker-compose.yml restart
```

# ## Streaming Not Working

**Symptom**: Responses appear all at once instead of token-by-token

**Check**: Browser DevTools Network tab
- Request should have `Accept: text/event-stream`
- Response should have `Content-Type: text/event-stream`

**Solution**: Ensure `ENABLE_STREAMING=1` in Open Web UI environment

# ## Wrong Model Used

**Symptom**: Selected llmd-small but got llmd-micro response

**Diagnosis**: Check orchestrator logs for tier selection
``` bash
docker logs fluxibri-orchestrator-1 | grep -i "tier selected"
```

**Solution**: Verify `model` field in request matches Open Web UI selection

------------------------------------------------------------------------

# # References

-   **Open WebUI Documentation**: https://docs.openwebui.com/
-   **Open WebUI GitHub**: https://github.com/open-webui/open-webui
-   **Pipelines Framework**: https://github.com/open-webui/pipelines
-   **fluxibri llm-d Architecture**:
    `docs/technical/architecture/Multi_Backend_Strategy.md`
-   **E2E Testing Guide**:
    `docs/how-to/testing/E2E_DISTRIBUTED_INFERENCE_TESTING.md`
-   **OpenAI API Specification**:
    https://platform.openai.com/docs/api-reference

------------------------------------------------------------------------

# # Next Steps

1.  **Choose configuration method** (Method 1 for Docker Compose
    recommended)
2.  **Update docker-compose.yml** with Open WebUI environment variables
3.  **Verify `/v1/models` endpoint** exists in API server
4.  **Test connection** via Admin Panel or cURL
5.  **Test tier cascade** with simple and complex queries
6.  **Monitor metrics** to verify distributed inference is working
7.  **Document custom configuration** in your local `.env.local`

For troubleshooting, see
`docs/technical/tasks/FIX_SUMMARY_stack_startup_and_api.md` for common
Docker networking issues.
