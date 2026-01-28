# Planning Document: MCP Eternal Memory Fix & Refactoring

## Status Overview
The `mcp-memory` server is currently operational but failing the handshake with LiteLLM due to a `405 Method Not Allowed` error on `POST /sse`.

## Root Cause Analysis
- **Transport Mismatch**: LiteLLM sends JSON-RPC messages via `POST /sse`. FastMCP (via Starlette) expects `GET /sse` for the stream and `/messages` for the POST messages.
- **Middleware Constraint**: Previous `421` and `400` errors were caused by MCP security middleware which doesn't play well with Kubernetes Service-internal traffic.

## Proposed Fixes
1.  **Refactor Server Logic**:
    - Update `mcp-memory-server.py` to explicitly route `POST /sse` to the internal message handler.
    - Add comprehensive docstrings and comments.
    - Consolidate all security monkeypatches into a clean, well-explained block.
2.  **Clean Up Workspace**:
    - Delete all versioned copies (`v5` to `v10`) to comply with DRY principles.
3.  **Governance**:
    - Record changes in `CHANGELOG.md`.

## Implementation Steps
1.  **Phase 1: Code Refinement**
    - Modify `mcp-memory-server.py` to handle `POST /sse`.
    - Add type hints and docstrings.
2.  **Phase 2: Cleanup**
    - `rm mcp-memory-server.v*.py`
3.  **Phase 3: Deployment**
    - Update ConfigMap and restart deployment.
4.  **Phase 4: Validation**
    - Verify LiteLLM tool registration.

## Timeline
- **Fix Implementation**: 2026-01-28
- **Validation**: 2026-01-28
