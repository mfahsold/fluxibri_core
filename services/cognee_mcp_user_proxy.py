#!/usr/bin/env python3
"""
Cognee MCP User Header Proxy

Purpose:
- Bridge OpenWebUI MCP requests to Cognee MCP
- Inject X-User-ID derived from trusted request context
- Export Prometheus metrics for Grafana dashboards
"""

from __future__ import annotations

import os
import time
import uuid
from typing import Optional

import httpx
import jwt
from fastapi import FastAPI, Request, Response
from fastapi.responses import JSONResponse, StreamingResponse
from prometheus_client import CONTENT_TYPE_LATEST, Counter, Gauge, Histogram, generate_latest

app = FastAPI(title="Cognee MCP User Proxy", version="1.0.0")

COGNEE_UPSTREAM = os.getenv("COGNEE_MCP_UPSTREAM", "http://cognee-mcp:8000")
USER_ID_HEADER = os.getenv("OPENWEBUI_USER_ID_HEADER", "X-OpenWebUI-User-Id")
FORWARD_AUTH = os.getenv("FORWARD_AUTHORIZATION", "true").lower() == "true"
JWT_SECRET = os.getenv("OPENWEBUI_JWT_SECRET", "")
JWT_ALGORITHM = os.getenv("OPENWEBUI_JWT_ALGORITHM", "HS256")
DEFAULT_USER_ID = os.getenv("DEFAULT_USER_ID", "anonymous")
REQUEST_TIMEOUT = float(os.getenv("PROXY_TIMEOUT_SECONDS", "120"))

REQUESTS_TOTAL = Counter(
    "cognee_proxy_requests_total",
    "Total proxy requests",
    ["endpoint", "method", "status"],
)
REQUEST_LATENCY = Histogram(
    "cognee_proxy_request_duration_seconds",
    "Proxy request latency",
    ["endpoint", "method"],
    buckets=(0.05, 0.1, 0.25, 0.5, 1, 2, 5, 10, 30),
)
ACTIVE_STREAMS = Gauge("cognee_proxy_active_streams", "Active SSE streams")
UPSTREAM_HEALTH = Gauge("cognee_proxy_upstream_health", "Cognee upstream health (1=up, 0=down)")
USER_MAPPED = Counter(
    "cognee_proxy_user_mapping_total",
    "User mapping events",
    ["source"],
)


def _from_authorization(auth_header: str) -> Optional[str]:
    if not auth_header or not auth_header.lower().startswith("bearer "):
        return None

    token = auth_header.split(" ", 1)[1].strip()
    try:
        if JWT_SECRET:
            payload = jwt.decode(token, JWT_SECRET, algorithms=[JWT_ALGORITHM])
        else:
            payload = jwt.decode(token, options={"verify_signature": False})
    except Exception:
        return None

    for key in ("user_id", "sub", "id", "uid"):
        value = payload.get(key)
        if value:
            return str(value)
    return None


def resolve_user_id(request: Request) -> str:
    explicit = request.headers.get("X-User-ID")
    if explicit:
        USER_MAPPED.labels(source="x-user-id").inc()
        return explicit

    openwebui_header = request.headers.get(USER_ID_HEADER)
    if openwebui_header:
        USER_MAPPED.labels(source="openwebui-header").inc()
        return openwebui_header

    auth = request.headers.get("Authorization", "")
    parsed = _from_authorization(auth)
    if parsed:
        USER_MAPPED.labels(source="authorization-jwt").inc()
        return parsed

    USER_MAPPED.labels(source="default").inc()
    return DEFAULT_USER_ID


@app.get("/health")
async def health() -> JSONResponse:
    req_id = str(uuid.uuid4())
    try:
        async with httpx.AsyncClient(timeout=10.0) as client:
            upstream = await client.get(f"{COGNEE_UPSTREAM}/health", headers={"X-Request-ID": req_id})
            ok = upstream.status_code == 200
            UPSTREAM_HEALTH.set(1 if ok else 0)
            if ok:
                return JSONResponse({"status": "ok", "upstream": "ok", "request_id": req_id})
            return JSONResponse(
                {"status": "degraded", "upstream": "error", "status_code": upstream.status_code, "request_id": req_id},
                status_code=503,
            )
    except Exception as exc:
        UPSTREAM_HEALTH.set(0)
        return JSONResponse(
            {"status": "degraded", "upstream": "unreachable", "error": str(exc), "request_id": req_id},
            status_code=503,
        )


@app.get("/metrics")
async def metrics() -> Response:
    payload = generate_latest()
    return Response(content=payload, media_type=CONTENT_TYPE_LATEST)


@app.api_route("/sse", methods=["GET", "POST"])
async def sse_proxy(request: Request):
    start = time.perf_counter()
    req_id = str(uuid.uuid4())
    user_id = resolve_user_id(request)

    upstream_headers = {
        "X-User-ID": user_id,
        "X-Request-ID": req_id,
        "Accept": request.headers.get("accept", "text/event-stream"),
    }

    if FORWARD_AUTH and request.headers.get("Authorization"):
        upstream_headers["Authorization"] = request.headers["Authorization"]

    endpoint_label = "/sse"
    method_label = request.method
    ACTIVE_STREAMS.inc()

    async def stream_generator():
        status_label = "5xx"
        try:
            timeout = httpx.Timeout(connect=10.0, read=REQUEST_TIMEOUT, write=10.0, pool=10.0)
            async with httpx.AsyncClient(timeout=timeout) as client:
                if request.method == "POST":
                    body = await request.body()
                    upstream_request = client.build_request(
                        "POST",
                        f"{COGNEE_UPSTREAM}/sse",
                        headers=upstream_headers,
                        content=body,
                    )
                else:
                    upstream_request = client.build_request(
                        "GET",
                        f"{COGNEE_UPSTREAM}/sse",
                        headers=upstream_headers,
                        params=dict(request.query_params),
                    )

                async with client.send(upstream_request, stream=True) as upstream_response:
                    status = upstream_response.status_code
                    status_label = "2xx" if 200 <= status < 300 else ("4xx" if 400 <= status < 500 else "5xx")
                    async for chunk in upstream_response.aiter_bytes():
                        if chunk:
                            yield chunk
        finally:
            duration = time.perf_counter() - start
            REQUEST_LATENCY.labels(endpoint=endpoint_label, method=method_label).observe(duration)
            REQUESTS_TOTAL.labels(endpoint=endpoint_label, method=method_label, status=status_label).inc()
            ACTIVE_STREAMS.dec()

    return StreamingResponse(stream_generator(), media_type="text/event-stream")


@app.api_route("/{path:path}", methods=["GET", "POST", "PUT", "PATCH", "DELETE"])
async def passthrough(path: str, request: Request) -> Response:
    start = time.perf_counter()
    endpoint_label = f"/{path}" if path else "/"
    method_label = request.method
    req_id = str(uuid.uuid4())
    user_id = resolve_user_id(request)

    upstream_headers = {
        "X-User-ID": user_id,
        "X-Request-ID": req_id,
    }
    if request.headers.get("content-type"):
        upstream_headers["Content-Type"] = request.headers["content-type"]
    if FORWARD_AUTH and request.headers.get("Authorization"):
        upstream_headers["Authorization"] = request.headers["Authorization"]

    status_label = "5xx"
    try:
        async with httpx.AsyncClient(timeout=REQUEST_TIMEOUT) as client:
            response = await client.request(
                method=request.method,
                url=f"{COGNEE_UPSTREAM}/{path}",
                headers=upstream_headers,
                params=dict(request.query_params),
                content=await request.body(),
            )
            status = response.status_code
            status_label = "2xx" if 200 <= status < 300 else ("4xx" if 400 <= status < 500 else "5xx")
            return Response(content=response.content, status_code=status, media_type=response.headers.get("content-type"))
    finally:
        duration = time.perf_counter() - start
        REQUEST_LATENCY.labels(endpoint=endpoint_label, method=method_label).observe(duration)
        REQUESTS_TOTAL.labels(endpoint=endpoint_label, method=method_label, status=status_label).inc()


if __name__ == "__main__":
    import uvicorn

    uvicorn.run(app, host="0.0.0.0", port=8010, reload=False)
