#!/usr/bin/env python3
"""
Cognee MCP User Header Proxy

Purpose:
- Bridge OpenWebUI MCP requests to Cognee MCP
- Inject X-User-ID derived from trusted request context
- Export Prometheus metrics for Grafana dashboards
"""

from __future__ import annotations

import json
import os
import time
import uuid
from typing import Any, Optional
from urllib.parse import urlparse

import httpx
import jwt
from fastapi import FastAPI, Request, Response
from fastapi.responses import JSONResponse, StreamingResponse
from prometheus_client import CONTENT_TYPE_LATEST, Counter, Gauge, Histogram, generate_latest

app = FastAPI(title="Cognee MCP User Proxy", version="1.0.0")

COGNEE_UPSTREAM = os.getenv("COGNEE_MCP_UPSTREAM", "http://cognee-mcp:8000")
_UPSTREAM_URL = urlparse(COGNEE_UPSTREAM)
UPSTREAM_HOST_HEADER = os.getenv(
    "COGNEE_UPSTREAM_HOST_HEADER",
    f"localhost:{_UPSTREAM_URL.port or (443 if _UPSTREAM_URL.scheme == 'https' else 80)}",
)
USER_ID_HEADER = os.getenv("OPENWEBUI_USER_ID_HEADER", "X-OpenWebUI-User-Id")
FORWARD_AUTH = os.getenv("FORWARD_AUTHORIZATION", "true").lower() == "true"
JWT_SECRET = os.getenv("OPENWEBUI_JWT_SECRET", "")
JWT_ALGORITHM = os.getenv("OPENWEBUI_JWT_ALGORITHM", "HS256")
DEFAULT_USER_ID = os.getenv("DEFAULT_USER_ID", "anonymous")
REQUEST_TIMEOUT = float(os.getenv("PROXY_TIMEOUT_SECONDS", "120"))
ORG_DATASET = os.getenv("ORG_DATASET_NAME", "org_shared")
ADMIN_ROLE = "admin"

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


def _decode_jwt(auth_header: str) -> Optional[dict]:
    """Decode JWT from Authorization header, return full payload or None."""
    if not auth_header or not auth_header.lower().startswith("bearer "):
        return None

    token = auth_header.split(" ", 1)[1].strip()
    try:
        if JWT_SECRET:
            return jwt.decode(token, JWT_SECRET, algorithms=[JWT_ALGORITHM])
        else:
            return jwt.decode(token, options={"verify_signature": False})
    except Exception:
        return None


def _user_id_from_payload(payload: dict) -> Optional[str]:
    for key in ("user_id", "sub", "id", "uid"):
        value = payload.get(key)
        if value:
            return str(value)
    return None


def _role_from_payload(payload: dict) -> str:
    return str(payload.get("role", "user"))


def resolve_user_context(request: Request) -> tuple[str, str]:
    """Resolve (user_id, role) from request headers/JWT.

    Returns (user_id, role) where role is 'admin' or 'user'.
    """
    explicit = request.headers.get("X-User-ID")
    if explicit:
        USER_MAPPED.labels(source="x-user-id").inc()
        role = request.headers.get("X-User-Role", "user")
        return explicit, role

    openwebui_header = request.headers.get(USER_ID_HEADER)
    if openwebui_header:
        USER_MAPPED.labels(source="openwebui-header").inc()
        # Try to get role from JWT even when user ID comes from header
        auth = request.headers.get("Authorization", "")
        payload = _decode_jwt(auth)
        role = _role_from_payload(payload) if payload else "user"
        return openwebui_header, role

    auth = request.headers.get("Authorization", "")
    payload = _decode_jwt(auth)
    if payload:
        uid = _user_id_from_payload(payload)
        if uid:
            USER_MAPPED.labels(source="authorization-jwt").inc()
            return uid, _role_from_payload(payload)

    USER_MAPPED.labels(source="default").inc()
    return DEFAULT_USER_ID, "user"


def resolve_user_id(request: Request) -> str:
    """Legacy compat: resolve only user_id."""
    uid, _ = resolve_user_context(request)
    return uid


def user_dataset_name(user_id: str) -> str:
    """Personal dataset name convention."""
    return f"user_{user_id}"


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
        "Host": UPSTREAM_HOST_HEADER,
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

                upstream_response = await client.send(upstream_request, stream=True)
                try:
                    status = upstream_response.status_code
                    status_label = "2xx" if 200 <= status < 300 else ("4xx" if 400 <= status < 500 else "5xx")
                    async for chunk in upstream_response.aiter_bytes():
                        if chunk:
                            yield chunk
                finally:
                    await upstream_response.aclose()
        finally:
            duration = time.perf_counter() - start
            REQUEST_LATENCY.labels(endpoint=endpoint_label, method=method_label).observe(duration)
            REQUESTS_TOTAL.labels(endpoint=endpoint_label, method=method_label, status=status_label).inc()
            ACTIVE_STREAMS.dec()

    return StreamingResponse(stream_generator(), media_type="text/event-stream")


def _is_write_to_org_dataset(path: str, body: bytes) -> bool:
    """Check if request tries to write to the org_shared dataset."""
    if path not in ("add", "cognify", "delete"):
        return False
    try:
        data = json.loads(body)
        return data.get("dataset_name") == ORG_DATASET or data.get("dataset_id") == ORG_DATASET
    except Exception:
        return False


def _normalize_scope(value: str | None) -> str:
    scope = (value or "hybrid").strip().lower()
    if scope in {"personal", "org", "hybrid"}:
        return scope
    return "hybrid"


def _resolve_search_scopes(scope: str) -> list[str]:
    if scope == "personal":
        return ["personal"]
    if scope == "org":
        return ["org"]
    return ["personal", "org"]


def _search_dataset_for_scope(scope: str, user_id: str) -> str:
    return ORG_DATASET if scope == "org" else user_dataset_name(user_id)


def _replace_search_dataset(body: bytes, dataset_name: str) -> bytes:
    try:
        payload = json.loads(body) if body else {}
    except Exception:
        payload = {}

    if not isinstance(payload, dict):
        payload = {}

    payload["dataset_name"] = dataset_name
    payload["dataset_id"] = dataset_name
    return json.dumps(payload).encode("utf-8")


def _response_content_type(headers: dict[str, Any]) -> str | None:
    value = headers.get("content-type")
    return str(value) if value else None


def _merge_search_responses(
    responses: list[tuple[str, int, bytes, dict[str, Any]]],
) -> tuple[int, bytes, str | None]:
    if not responses:
        payload = {"scope": "hybrid", "datasets": [], "results": []}
        return 200, json.dumps(payload).encode("utf-8"), "application/json"

    if len(responses) == 1:
        _, status_code, content, headers = responses[0]
        return status_code, content, _response_content_type(headers)

    entries: list[dict[str, Any]] = []
    merged_results: list[Any] = []
    content_type = _response_content_type(responses[0][3])
    statuses = [status for _, status, _, _ in responses]

    for scope_name, status, content, _ in responses:
        body_text = content.decode("utf-8", errors="replace")
        parsed: Any
        try:
            parsed = json.loads(body_text)
        except Exception:
            parsed = {"raw": body_text}

        items: list[Any] = []
        if isinstance(parsed, dict):
            for key in ("results", "items", "data", "matches", "documents"):
                value = parsed.get(key)
                if isinstance(value, list):
                    items = value
                    break
        elif isinstance(parsed, list):
            items = parsed

        for item in items:
            if isinstance(item, dict):
                enriched = dict(item)
                enriched.setdefault("scope", scope_name)
                merged_results.append(enriched)
            else:
                merged_results.append({"scope": scope_name, "value": item})

        entries.append(
            {
                "scope": scope_name,
                "status": status,
                "result_count": len(items),
                "payload": parsed,
            }
        )

    if all(200 <= status < 300 for status in statuses):
        merged_payload = {
            "scope": "hybrid",
            "datasets": [scope for scope, _, _, _ in responses],
            "results": merged_results,
            "entries": entries,
        }
        return 200, json.dumps(merged_payload).encode("utf-8"), "application/json"

    first_non_2xx = next((status for status in statuses if not 200 <= status < 300), 502)
    error_payload = {
        "error": "Hybrid search failed for one or more scopes",
        "scope": "hybrid",
        "entries": entries,
    }
    return first_non_2xx, json.dumps(error_payload).encode("utf-8"), "application/json"


async def _proxy_search(
    request: Request,
    path: str,
    req_id: str,
    user_id: str,
    upstream_headers: dict[str, str],
    body: bytes,
) -> Response:
    scope = _normalize_scope(request.query_params.get("scope"))
    scopes = _resolve_search_scopes(scope)

    timeout = httpx.Timeout(connect=10.0, read=REQUEST_TIMEOUT, write=10.0, pool=10.0)
    responses: list[tuple[str, int, bytes, dict[str, Any]]] = []

    async with httpx.AsyncClient(timeout=timeout) as client:
        for scope_name in scopes:
            dataset_name = _search_dataset_for_scope(scope_name, user_id)
            scoped_body = _replace_search_dataset(body, dataset_name)
            scoped_headers = dict(upstream_headers)
            scoped_headers["X-Search-Scope"] = scope_name
            scoped_headers["X-Search-Dataset"] = dataset_name
            scoped_headers["X-Request-ID"] = f"{req_id}:{scope_name}"

            response = await client.request(
                method=request.method,
                url=f"{COGNEE_UPSTREAM}/{path}",
                headers=scoped_headers,
                params={k: v for k, v in request.query_params.items() if k != "scope"},
                content=scoped_body,
            )
            responses.append((scope_name, response.status_code, response.content, dict(response.headers)))

    status_code, content, content_type = _merge_search_responses(responses)
    return Response(content=content, status_code=status_code, media_type=content_type)


@app.api_route("/{path:path}", methods=["GET", "POST", "PUT", "PATCH", "DELETE"])
async def passthrough(path: str, request: Request) -> Response:
    start = time.perf_counter()
    endpoint_label = f"/{path}" if path else "/"
    method_label = request.method
    req_id = str(uuid.uuid4())
    user_id, role = resolve_user_context(request)
    body = await request.body()

    # Org-dataset write protection: only admins may write to org_shared
    if _is_write_to_org_dataset(path, body) and role != ADMIN_ROLE:
        return JSONResponse(
            {"error": "Forbidden: only admins can write to the organization knowledge base"},
            status_code=403,
        )

    upstream_headers = {
        "X-User-ID": user_id,
        "X-Request-ID": req_id,
        "Host": UPSTREAM_HOST_HEADER,
    }
    if request.headers.get("content-type"):
        upstream_headers["Content-Type"] = request.headers["content-type"]
    if FORWARD_AUTH and request.headers.get("Authorization"):
        upstream_headers["Authorization"] = request.headers["Authorization"]

    status_label = "5xx"
    try:
        if path == "search" and request.method == "POST":
            response = await _proxy_search(
                request=request,
                path=path,
                req_id=req_id,
                user_id=user_id,
                upstream_headers=upstream_headers,
                body=body,
            )
            status = response.status_code
            status_label = "2xx" if 200 <= status < 300 else ("4xx" if 400 <= status < 500 else "5xx")
            return response

        async with httpx.AsyncClient(timeout=REQUEST_TIMEOUT) as client:
            response = await client.request(
                method=request.method,
                url=f"{COGNEE_UPSTREAM}/{path}",
                headers=upstream_headers,
                params=dict(request.query_params),
                content=body,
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
