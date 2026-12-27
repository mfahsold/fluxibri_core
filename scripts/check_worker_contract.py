#!/usr/bin/env python3
"""Exercise the OpenAI-compatible worker contract without printing content.

    python3 scripts/check_worker_contract.py --base http://127.0.0.1:8099 \
        --model unsloth-pilot --expect-text-only

Checks /healthz, /v1/models, non-stream chat, SSE streaming, tool-call shape,
invalid-request errors and optional multimodal rejection. The JSON report
contains timings and pass/fail booleans only, never prompts or answers.
Standard library only; no model is started by this script.
"""

from __future__ import annotations

import argparse
import json
from pathlib import Path
import sys
import time
import urllib.error
import urllib.request

REPO = Path(__file__).resolve().parents[1]
if str(REPO) not in sys.path:
    sys.path.insert(0, str(REPO))

from fluxibri.artifact_promotion import CANONICAL_RUNTIMES, normalize_runtime  # noqa: E402

RUNTIME_PROFILES = ("auto", "generic", *CANONICAL_RUNTIMES)


def normalize_contract_runtime(value):
    cleaned = str(value or "").strip().lower()
    if cleaned in ("auto", "generic"):
        return cleaned
    canonical = normalize_runtime(cleaned)
    if canonical:
        return canonical
    raise argparse.ArgumentTypeError(
        "unsupported runtime %r (expected one of: %s)"
        % (value, ", ".join(RUNTIME_PROFILES))
    )

TINY_PNG = ("data:image/png;base64,"
            "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/")
WEATHER_TOOL = [{
    "type": "function",
    "function": {
        "name": "get_weather",
        "description": "Weather for one city",
        "parameters": {
            "type": "object",
            "properties": {"city": {"type": "string"}},
            "required": ["city"],
        },
    },
}]


def _request(url, payload=None, timeout=120.0):
    data = None if payload is None else json.dumps(payload).encode("utf-8")
    request = urllib.request.Request(
        url, data=data, method="POST" if data is not None else "GET",
        headers={"Content-Type": "application/json"} if data is not None else {})
    started = time.perf_counter()
    try:
        with urllib.request.urlopen(request, timeout=timeout) as response:
            raw = response.read()
            return response.status, dict(response.headers), raw, time.perf_counter() - started
    except urllib.error.HTTPError as error:
        raw = error.read()
        return error.code, dict(error.headers), raw, time.perf_counter() - started


def _json(raw):
    try:
        return json.loads(raw.decode("utf-8"))
    except (UnicodeDecodeError, ValueError):
        return None


def check(base, model="", timeout=120.0, require_tools=False, expect_text_only=False,
          runtime="auto"):
    canonical_runtime = normalize_runtime(runtime) or str(runtime or "auto").strip().lower()
    base = base.rstrip("/")
    if base.endswith("/v1"):
        base = base[:-3]
    report = {"base": base, "runtime": canonical_runtime, "checks": {}, "timings": {}, "ok": False}
    checks = report["checks"]

    status, _headers, raw, elapsed = _request(base + "/healthz", timeout=min(timeout, 10))
    health = _json(raw)
    report["timings"]["health_ms"] = round(elapsed * 1000, 2)
    checks["health"] = bool(status == 200 and isinstance(health, dict)
                            and health.get("status") == "ok")

    status, _headers, raw, elapsed = _request(base + "/v1/models", timeout=min(timeout, 15))
    models = _json(raw)
    ids = []
    if isinstance(models, dict) and isinstance(models.get("data"), list):
        ids = [item.get("id") for item in models["data"]
               if isinstance(item, dict) and isinstance(item.get("id"), str)]
    model_id = model if model else (ids[0] if ids else "")
    checks["models"] = bool(status == 200 and ids and (not model or model in ids))
    report["model_ids"] = ids
    report["model"] = model_id
    if not model_id:
        return report

    payload = {
        "model": model_id,
        "messages": [{"role": "user", "content": "Antworte mit genau: OK"}],
        "max_tokens": 8,
        "temperature": 0.0,
        "stream": False,
    }
    status, _headers, raw, elapsed = _request(base + "/v1/chat/completions", payload, timeout)
    body = _json(raw)
    choices = body.get("choices") if isinstance(body, dict) else None
    message = choices[0].get("message") if isinstance(choices, list) and choices and isinstance(choices[0], dict) else {}
    checks["chat_nonstream"] = bool(
        status == 200 and isinstance(body, dict) and body.get("object") == "chat.completion"
        and isinstance(message, dict) and isinstance(message.get("content"), str)
        and isinstance(body.get("usage"), dict)
    )
    report["timings"]["chat_nonstream_ms"] = round(elapsed * 1000, 2)
    report["nonstream_finish_reason"] = choices[0].get("finish_reason") if isinstance(choices, list) and choices and isinstance(choices[0], dict) else None

    payload["stream"] = True
    status, _headers, raw, elapsed = _request(base + "/v1/chat/completions", payload, timeout)
    lines = [line for line in raw.decode("utf-8", "replace").splitlines() if line.startswith("data: ")]
    chunks = []
    done = bool(lines and lines[-1].strip() == "data: [DONE]")
    for line in lines:
        if line.strip() == "data: [DONE]":
            continue
        parsed = _json(line[6:].encode("utf-8"))
        if isinstance(parsed, dict):
            chunks.append(parsed)
    content = "".join(
        ((chunk.get("choices") or [{}])[0].get("delta") or {}).get("content", "") or ""
        for chunk in chunks if isinstance(chunk, dict))
    final = next((((chunk.get("choices") or [{}])[0]).get("finish_reason")
                  for chunk in reversed(chunks)
                  if isinstance(chunk, dict) and (chunk.get("choices") or [{}])[0].get("finish_reason")), None)
    checks["chat_stream"] = bool(status == 200 and chunks and done and final is not None)
    report["timings"]["chat_stream_ms"] = round(elapsed * 1000, 2)
    report["stream_chunks"] = len(chunks)
    report["stream_finish_reason"] = final

    tools_payload = {
        "model": model_id,
        "messages": [{"role": "user", "content": "What is the weather in Berlin? Use the tool."}],
        "tools": WEATHER_TOOL,
        "max_tokens": 48,
        "temperature": 0.0,
        "stream": False,
    }
    status, _headers, raw, elapsed = _request(base + "/v1/chat/completions", tools_payload, timeout)
    body = _json(raw)
    choice = (body.get("choices") or [{}])[0] if isinstance(body, dict) else {}
    tool_calls = (choice.get("message") or {}).get("tool_calls") if isinstance(choice, dict) else None
    valid_tool = True
    if isinstance(tool_calls, list) and tool_calls:
        call = tool_calls[0]
        function = call.get("function") if isinstance(call, dict) else None
        valid_tool = bool(isinstance(function, dict) and function.get("name") == "get_weather"
                          and isinstance(function.get("arguments"), str))
    checks["tools"] = bool(status == 200 and (not require_tools or valid_tool))
    report["timings"]["tools_ms"] = round(elapsed * 1000, 2)
    report["tool_calls"] = bool(isinstance(tool_calls, list) and tool_calls)
    report["tool_calls_valid"] = bool(valid_tool)

    status, headers, raw, elapsed = _request(
        base + "/v1/chat/completions", {"model": model_id, "messages": []}, timeout=min(timeout, 15))
    body = _json(raw)
    checks["invalid_request"] = bool(
        status == 400 and isinstance(body, dict) and isinstance(body.get("error"), dict)
        and isinstance(body["error"].get("message"), str))
    report["timings"]["invalid_request_ms"] = round(elapsed * 1000, 2)

    status, headers, raw, elapsed = _request(
        base + "/v1/responses/input_tokens",
        {"model": model_id, "input": [{"role": "user", "content": "Hallo Welt"}]},
        timeout=min(timeout, 15))
    body = _json(raw)
    valid_count = bool(
        status == 200 and isinstance(body, dict)
        and isinstance(body.get("input_tokens"), int) and body["input_tokens"] > 0)
    report["timings"]["token_count_ms"] = round(elapsed * 1000, 2)
    report["token_count_supported"] = valid_count
    if canonical_runtime in ("llama-cpp", "tarkh"):
        # llama.cpp and Tarkh builds may not expose Powergate's counting API; an explicit
        # 404/405/501 means "not advertised" rather than a broken contract.
        checks["token_count"] = valid_count or status in (404, 405, 501)
    else:
        checks["token_count"] = valid_count

    vision_payload = {
        "model": model_id,
        "messages": [{"role": "user", "content": [
            {"type": "text", "text": "Describe the image."},
            {"type": "image_url", "image_url": {"url": TINY_PNG}},
        ]}],
        "max_tokens": 4,
    }
    status, headers, raw, elapsed = _request(base + "/v1/chat/completions", vision_payload, timeout)
    body = _json(raw)
    code = ((body or {}).get("error") or {}).get("code") if isinstance(body, dict) else None
    report["vision_status"] = status
    report["vision_error_code"] = code
    if expect_text_only:
        checks["vision_rejected"] = bool(status == 400 and code is not None)
    else:
        checks["vision_handled"] = status in (200, 400, 415)
    report["ok"] = all(checks.values())
    return report


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--base", default="http://127.0.0.1:8099")
    parser.add_argument("--model", default="")
    parser.add_argument("--timeout", type=float, default=120.0)
    parser.add_argument("--require-tools", action="store_true")
    parser.add_argument("--expect-text-only", action="store_true")
    parser.add_argument("--runtime", default="auto",
                        type=normalize_contract_runtime,
                        help="runtime contract profile (auto, generic, llama-cpp, unsloth-mlx, tarkh; accepts legacy spellings)")
    args = parser.parse_args(argv)
    report = check(args.base, args.model, args.timeout,
                   require_tools=args.require_tools,
                   expect_text_only=args.expect_text_only,
                   runtime=args.runtime)
    print(json.dumps(report, ensure_ascii=False, indent=2))
    return 0 if report["ok"] else 1


if __name__ == "__main__":
    sys.exit(main())
