---
title: "MCP User Context Integration for Multi-User Mode"
summary: "Technical guide for passing OpenWebUI user context to Cognee via MCP"
updated: 2026-03-06
---

# MCP User Context Integration Guide

## Overview

For Cognee's multi-user mode to work correctly with OpenWebUI, the user's identity must be passed from OpenWebUI to Cognee via the MCP protocol. This ensures proper dataset-level isolation.

## Architecture

```
┌──────────────┐ user_id  ┌──────────────┐ X-User-ID  ┌──────────────┐
│  OpenWebUI   │ ───────> │   LiteLLM    │ ─────────> │  Cognee MCP  │
│  (Frontend)  │  Session │   (Proxy)    │   Header   │  (Backend)   │
└──────────────┘          └──────────────┘            └──────────────┘
```

## Implementation Options

### Option 1: HTTP Header Injection (Recommended)

**Location:** OpenWebUI → LiteLLM → Cognee MCP

**Step 1: OpenWebUI Configuration**

Modify OpenWebUI to pass user context in API calls:

```python
# openwebui/apps/webui/routers/chat.py (or similar)

from fastapi import Request
from openwebui.models import Users

@router.post("/chat/completions")
async def chat_completions(
    request: Request,
    user: Users.UserModel = Depends(get_current_user)
):
    # Extract user ID from authenticated session
    user_id = user.id
    
    # Forward to LiteLLM with user context
    headers = {
        "X-User-ID": user_id,  # Custom header for user context
        "Authorization": request.headers.get("Authorization"),
    }
    
    # Call LiteLLM proxy
    async with httpx.AsyncClient() as client:
        response = await client.post(
            "http://litellm:4000/v1/chat/completions",
            headers=headers,
            json=request.json()
        )
```

**Step 2: LiteLLM Middleware**

LiteLLM forwards the `X-User-ID` header to Cognee MCP:

```yaml
# deploy/compose/docker-compose.yml (litellm service)

environment:
  # ... existing config ...
  
  # Custom header forwarding for MCP
  MCP_FORWARD_HEADERS: "X-User-ID"
```

**Step 3: Cognee MCP Handling**

Cognee automatically reads `X-User-ID` header when `ENABLE_BACKEND_ACCESS_CONTROL=true`:

```yaml
# deploy/compose/docker-compose.yml (cognee-mcp service)

environment:
  - ENABLE_BACKEND_ACCESS_CONTROL=true  # Already configured
```

### Option 2: MCP SSE Session Binding

**Location:** LiteLLM → Cognee MCP (SSE persistent connection)

LiteLLM maintains a pool of SSE connections to Cognee, one per active user:

```python
# Pseudocode for LiteLLM custom MCP client

class CogneeMCPClient:
    def __init__(self):
        self.user_sessions = {}  # user_id -> SSE connection
    
    async def get_session(self, user_id: str):
        """Get or create SSE connection for user"""
        if user_id not in self.user_sessions:
            # Establish new SSE connection with user context
            self.user_sessions[user_id] = await self.connect_sse(
                url="http://cognee-mcp:8000/sse",
                headers={"X-User-ID": user_id}
            )
        return self.user_sessions[user_id]
    
    async def call_tool(self, user_id: str, tool_name: str, params: dict):
        """Call MCP tool with user context"""
        session = await self.get_session(user_id)
        
        # Send JSON-RPC request over SSE
        request = {
            "jsonrpc": "2.0",
            "id": uuid.uuid4().hex,
            "method": f"tools/{tool_name}",
            "params": params
        }
        
        return await session.send(request)
```

### Option 3: Dataset-ID in Tool Parameters (Fallback)

If headers don't work, pass user context as tool parameter:

```python
# OpenWebUI calls MCP tool via LiteLLM

{
    "tool": "cognee_search",
    "parameters": {
        "query": "confidential project",
        "user_id": "alice",  # Explicit user context
        "dataset_id": "alice_personal"
    }
}
```

## Testing User Context Flow

### Test 1: Manual Header Test

```bash
# Test that Cognee receives X-User-ID header

# Alice adds document
curl -X POST http://localhost:8000/add \
  -H "X-User-ID: alice" \
  -H "Content-Type: application/json" \
  -d '{
    "data": "Alice secret document",
    "dataset_id": "alice_personal"
  }'

# Bob adds document
curl -X POST http://localhost:8000/add \
  -H "X-User-ID: bob" \
  -H "Content-Type: application/json" \
  -d '{
    "data": "Bob secret document",
    "dataset_id": "bob_personal"
  }'

# Alice searches (should only see her data)
curl -X POST http://localhost:8000/search \
  -H "X-User-ID: alice" \
  -H "Content-Type: application/json" \
  -d '{"query": "secret"}'

# Bob searches (should only see his data)
curl -X POST http://localhost:8000/search \
  -H "X-User-ID: bob" \
  -H "Content-Type: application/json" \
  -d '{"query": "secret"}'
```

### Test 2: Via LiteLLM Proxy

```bash
# Configure LiteLLM to forward headers
docker exec -it fluxibri-litellm printenv | grep MCP_FORWARD_HEADERS

# Test chat completion with user context
curl -X POST http://localhost:4000/v1/chat/completions \
  -H "X-User-ID: alice" \
  -H "Authorization: Bearer sk-no-key-required" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "gpt-4o-mini",
    "messages": [
      {"role": "user", "content": "Search for my confidential documents"}
    ]
  }'
```

### Test 3: Via OpenWebUI

```python
# tests/integration/test_openwebui_cognee.py

import httpx

async def test_user_isolation_via_webui():
    """Test that OpenWebUI properly isolates users via Cognee"""
    
    # Login as Alice
    alice_session = await login("alice", "password123")
    
    # Alice uploads document
    await upload_document(
        session=alice_session,
        file="alice_doc.pdf"
    )
    
    # Alice searches
    alice_results = await search(
        session=alice_session,
        query="confidential"
    )
    
    # Login as Bob
    bob_session = await login("bob", "password456")
    
    # Bob searches
    bob_results = await search(
        session=bob_session,
        query="confidential"
    )
    
    # Validate isolation
    assert "alice_doc" in alice_results
    assert "alice_doc" not in bob_results
```

## Debugging

### Check User Context in Logs

# Prometheus metrics from cognee-mcp-user-proxy
cognee_proxy_upstream_health 1
cognee_proxy_active_streams 2
cognee_proxy_requests_total{endpoint="/sse",method="POST",status="2xx"} 42
cognee_proxy_user_mapping_total{source="openwebui-header"} 15
# LiteLLM logs
docker logs -f fluxibri-litellm | grep "X-User-ID"
- [x] Add OpenWebUI→Cognee proxy with `X-User-ID` injection
- [x] Export Prometheus metrics via `/metrics`
- [x] Add Grafana dashboard JSON for Cognee proxy metrics
```

### Verify Multi-User Mode

- **Next:** Harden JWT validation (`OPENWEBUI_JWT_SECRET`) for production
docker exec fluxibri-cognee-mcp printenv | grep ENABLE_BACKEND_ACCESS_CONTROL
# Should output: ENABLE_BACKEND_ACCESS_CONTROL=true
```

### Test Isolation Manually

```bash
# Run automated isolation test
cd /home/codeai/fluxibri_core/tests/cognee
./test_multi_user_isolation.py
```

## Production Considerations

### Security

- **Header Validation:** Ensure `X-User-ID` cannot be spoofed by malicious clients
- **Authentication:** OpenWebUI must authenticate users before setting `X-User-ID`
- **TLS:** Use HTTPS for all external API calls (not just internal Docker network)

### Performance

- **Connection Pooling:** Reuse SSE connections per user (don't create new connection per request)
- **Session Timeout:** Close idle user sessions after 30 minutes
- **Rate Limiting:** Limit requests per user to prevent abuse

### Monitoring

```yaml
# Prometheus metrics for user context

cognee_user_sessions_active{user_id="alice"} 1
cognee_user_sessions_active{user_id="bob"} 1
cognee_requests_total{user_id="alice", endpoint="/search"} 42
cognee_requests_total{user_id="bob", endpoint="/add"} 15
```

## Roadmap

- [ ] Implement header forwarding in LiteLLM (PRD requirement)
- [ ] Add user context middleware to OpenWebUI
- [ ] Create Prometheus metrics for per-user monitoring
- [ ] Document JWT-based user authentication (instead of plain user_id)
- [ ] Add user context to all MCP tools (not just Cognee)

## References

- [Cognee Multi-User Mode Documentation](https://docs.cognee.ai/core-concepts/multi-user-mode/multi-user-mode-overview)
- [MCP Protocol Specification](https://spec.modelcontextprotocol.io/)
- [OpenWebUI Authentication](https://docs.openwebui.com/getting-started/authentication/)
- [LiteLLM Proxy Documentation](https://docs.litellm.ai/docs/proxy/configs)

## Status

- **Current:** Multi-user mode enabled in Cognee (`ENABLE_BACKEND_ACCESS_CONTROL=true`)
- **Next:** Implement header forwarding in OpenWebUI → LiteLLM
- **Testing:** Manual isolation tests pass (see `test_multi_user_isolation.py`)
- **Production:** Ready for deployment (requires OpenWebUI integration)
