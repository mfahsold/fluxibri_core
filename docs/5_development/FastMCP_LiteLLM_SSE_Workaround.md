---
title: "FastMCP & LiteLLM SSE Compatibility Guide"
summary: "Technical details on fixing POST /sse 405 Method Not Allowed errors when bridging FastMCP and LiteLLM."
updated: 2026-03-05
---

# FastMCP & LiteLLM SSE Integration Workaround (March 2026)

## The Problem: 405 Method Not Allowed

When connecting **LiteLLM** to a Python-based **FastMCP** server using Server-Sent Events (SSE), you may encounter HTTP `405 Method Not Allowed` errors.

This occurs due to a protocol mismatch in how SSE connections are initiated and used by different libraries:
1. **FastMCP (native Starlette `mcp.sse_app()`):** Expects an initial `GET /sse` to establish the stream, and a subsequent `POST /messages` to send JSON-RPC payloads.
2. **LiteLLM (and some other Gateways):** Attempts to establish the stream and send messages using a `POST /sse` request.

Because FastMCP's default `mcp.sse_app()` Starlette application only maps the `GET` method to the `/sse` route, when LiteLLM fires a `POST` request to `/sse`, the web server rejects it.

## The Solution: Custom Starlette Route Injection

To bypass this without altering LiteLLM's internal MCP engine, we intercept the FastMCP `sse_app` payload before passing it to `uvicorn`, modifying its internal routing table to explicitly map `POST /sse` to the `/messages` handler.

### Implementation Pattern

This code must be used as the server entrypoint instead of the standard `mcp.run()`:

```python
import uvicorn
from starlette.routing import Route
from mcp.server.fastmcp import FastMCP

mcp = FastMCP("OpenBrainGateway")

# Add your MCP tools...
@mcp.tool()
def example_tool():
    return "example"

if __name__ == "__main__":
    # 1. Retrieve the underlying Starlette ASI App
    app = mcp.sse_app()
    
    # 2. Extract the default /messages endpoint handler from FastMCP
    messages_endpoint = None
    for route in app.routes:
        if route.path == "/messages" and "POST" in getattr(route, "methods", []):
            messages_endpoint = route.endpoint
            break
            
    # 3. Inject a fake Route that maps POST /sse to the messages endpoint
    if messages_endpoint:
        app.routes.append(Route("/sse", endpoint=messages_endpoint, methods=["POST"]))
        print("🔧 Injected custom POST /sse route for LiteLLM compatibility.")
    else:
        print("⚠️ Could not find /messages POST route to inject.")

    # 4. Boot via Uvicorn manually, binding to 0.0.0.0
    uvicorn.run(app, host="0.0.0.0", port=8080)
```

## Secondary Lesson: Modern FastMCP `.run()` Limitations

Recent updates to the `FastMCP` class have removed the ability to forcefully map the network host via standard kwargs (e.g., `mcp.run(host="0.0.0.0", port=8080)` now fails or ignores the host parameter, binding exclusively to `127.0.0.1`). 

In a Docker/Kubernetes containerized environment, mapping to `127.0.0.1` makes the service unreachable to other containers. **Extracting the `sse_app()` and launching it manually via Uvicorn (as shown above) safely bypasses this interface limitation and enforces the `0.0.0.0` binding.**
