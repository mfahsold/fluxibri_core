"""Shared 3D HTTP client aligned with the image worker contract.

Mirrors ``image_runtime``: local Powergate only, bounded transient retry for
429/503 with ``context_unavailable``/``capacity``/``busy``, and a short
health cache.  The 3D scheduler (``harness/model3d.py``) uses this for its
inference and render HTTP calls so both capabilities speak one contract.
"""

from __future__ import annotations

import json
import time
import urllib.error
import urllib.parse
import urllib.request

from .image_runtime import NoRedirect, _health_cache, _health_lock, _health_ok

HEALTH_TTL = 5.0
IMAGE_TIMEOUT = 300.0
MAX_3D_REPLY = 8 * 1024 * 1024


def _gate_base(gate_url):
    gate = urllib.parse.urlsplit(gate_url)
    if gate.scheme not in ("http", "https") or gate.hostname not in ("127.0.0.1", "::1", "localhost") \
            or gate.username or gate.query or gate.fragment:
        raise ValueError("3D requests require a local Powergate.")
    prefix = gate_url.rstrip("/")
    return prefix[:-3] if prefix.endswith("/v1") else prefix


def _transient_retry(status, payload, headers, attempt, *, limit=3):
    err_type = str(((payload or {}).get("error") or {}).get("type") or "")
    retryable = status == 429 or (status == 503 and err_type in {"context_unavailable", "capacity", "busy"})
    if not retryable or attempt >= limit - 1:
        return None
    try:
        delay = float(str((headers or {}).get("Retry-After") or "").strip())
    except (TypeError, ValueError):
        delay = 0.0
    if delay <= 0:
        delay = 5.0 * (attempt + 1)
    return max(2.0, min(delay, 30.0))


def render_3d(gate_url, source_path, output_dir, *, retries=2, timeout=300.0):
    """POST a Sand3D source to the 3D render endpoint and return parsed result.

    Returns a dict with ``status``, ``payload``, ``model``, ``retry_after``,
    ``admitted`` keys, matching the image runtime contract.
    """
    base = _gate_base(gate_url)
    http = urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirect())
    if not _health_ok(gate_url, base, http):
        return {"status": 503, "payload": {"error": {"type": "model3d_unavailable",
                 "message": "3D rendering is unavailable on the local gate."}}}
    import base64, binascii
    from pathlib import Path
    with open(source_path, "rb") as handle:
        source_bytes = handle.read(128 * 1024 + 1)
    if not source_bytes or len(source_bytes) > 128 * 1024:
        raise ValueError("Sand3D source is missing or oversized.")
    body = json.dumps({"source": source_bytes.decode("utf-8")}).encode("utf-8")
    endpoint = base + "/v1/renders"
    request = urllib.request.Request(endpoint, data=body, headers={"Content-Type": "application/json"})
    attempts = max(1, retries + 1)
    for attempt in range(attempts):
        try:
            response = http.open(request, timeout=timeout)
        except urllib.error.HTTPError as error:
            response = error
        except urllib.error.URLError as error:
            if attempt < attempts - 1:
                time.sleep(min(2 ** attempt, 4))
                continue
            return {"status": 503, "payload": {"error": {"type": "model3d_unavailable",
                     "message": "3D rendering is unavailable on the local gate."}}}
        with response:
            raw = response.read(MAX_3D_REPLY + 1)
            if len(raw) > MAX_3D_REPLY:
                raise ValueError("The 3D worker returned more than 8 MiB.")
            try:
                payload = json.loads(raw)
            except (ValueError, json.JSONDecodeError):
                payload = {"error": {"type": "upstream", "message": "invalid JSON"}}
            status = response.status
            retry_after = response.headers.get("Retry-After", "")
            delay = _transient_retry(status, payload, response.headers, attempt)
            if delay is not None:
                time.sleep(delay)
                continue
            return {"status": status, "payload": payload,
                    "model": response.headers.get("X-Power-Model", ""),
                    "retry_after": retry_after,
                    "admitted": bool(response.headers.get("X-Fluxibri-Channel"))}
    return {"status": 503, "payload": {"error": {"type": "model3d_unavailable",
             "message": "3D rendering is unavailable on the local gate."}}}


def inference_3d(gate_url, model, max_tokens, prompt, reference=None, *, retries=2, timeout=540.0):
    """POST a 3D inference request through the Powergate chat completions endpoint.

    Returns a dict with ``status``, ``payload``, ``model``, ``retry_after``,
    ``admitted`` keys, matching the image runtime contract.
    """
    base = _gate_base(gate_url)
    http = urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirect())
    if not _health_ok(gate_url, base, http):
        return {"status": 503, "payload": {"error": {"type": "model3d_unavailable",
                 "message": "3D inference is unavailable on the local gate."}}}
    import base64
    content = json.dumps({"system": "sand3d", "prompt": prompt}, separators=(",", ":"))
    if reference:
        with open(reference, "rb") as source:
            data = source.read(768 * 1024 + 1)
        if len(data) > 768 * 1024:
            raise ValueError("Reference image exceeds the worker limit.")
        content = [{"type": "text", "text": content}, {"type": "image_url",
                    "image_url": {"url": "data:image/png;base64," + base64.b64encode(data).decode("ascii")}}]
    body = json.dumps({"model": model, "messages": [{"role": "user", "content": content}],
                       "stream": True, "temperature": 0, "max_tokens": max_tokens,
                       "chat_template_kwargs": {"enable_thinking": False}}).encode("utf-8")
    request = urllib.request.Request(base + "/v1/chat/completions", data=body,
                                     headers={"Content-Type": "application/json",
                                              "X-Job-Class": "background",
                                              "X-Fluxibri-Task": "model3d"})
    attempts = max(1, retries + 1)
    for attempt in range(attempts):
        try:
            response = http.open(request, timeout=timeout)
        except urllib.error.HTTPError as error:
            response = error
        except urllib.error.URLError as error:
            if attempt < attempts - 1:
                time.sleep(min(2 ** attempt, 4))
                continue
            return {"status": 503, "payload": {"error": {"type": "model3d_unavailable",
                     "message": "3D inference is unavailable on the local gate."}}}
        with response:
            raw = response.read(MAX_3D_REPLY + 1)
            if len(raw) > MAX_3D_REPLY:
                raise ValueError("The 3D worker returned more than 8 MiB.")
            try:
                payload = json.loads(raw)
            except (ValueError, json.JSONDecodeError):
                payload = {"error": {"type": "upstream", "message": "invalid JSON"}}
            status = response.status
            retry_after = response.headers.get("Retry-After", "")
            delay = _transient_retry(status, payload, response.headers, attempt)
            if delay is not None:
                time.sleep(delay)
                continue
            return {"status": status, "payload": payload,
                    "model": response.headers.get("X-Power-Model", ""),
                    "retry_after": retry_after,
                    "admitted": bool(response.headers.get("X-Fluxibri-Channel"))}
    return {"status": 503, "payload": {"error": {"type": "model3d_unavailable",
             "message": "3D inference is unavailable on the local gate."}}}
