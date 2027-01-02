"""Standardized live model benchmarking and unified content-free JSONL telemetry."""

from __future__ import annotations

import base64
from datetime import datetime, timezone
import http.client
import json
import math
import os
from pathlib import Path
import re
from statistics import median
import struct
import time
from typing import Any, Callable, Dict, List, Mapping, Optional, Sequence, Tuple
import urllib.error
import urllib.parse
import urllib.request
import zlib

from .config import chat_url_for_gate
from .gate_http import (
    extract_choice_text,
    fetch_channels,
    fetch_gate_json,
    is_loopback_host,
    local_opener,
    normalize_gate_url,
    strip_think_tags,
    suppress_thinking,
)
from .model_selector import (
    DEFAULT_PROFILES,
    ModelEvidence,
    emit_pool_aliases,
    evidence_from_benchmark_jsonl,
    rank_models,
)
from .models_common import (
    PORT_TO_LOCAL_SERVICE,
    TELEMETRY_SCHEMA,
    ModelsControlError,
    _find_channel_for_route,
    default_benchmarks_path,
)
from .models_launchd import unload_local_worker
from .power import power_source
from .tool_catalog import TOOL_SCHEMAS
from .ui_strings import model_text, t

_VISION_COLORS = (
    ("red", (255, 0, 0)),
    ("blue", (0, 0, 255)),
    ("green", (0, 255, 0)),
    ("yellow", (255, 255, 0)),
)
_TOOLS_BY_NAME = {item["function"]["name"]: item for item in TOOL_SCHEMAS}
_COLD_START_BUDGET_S = 90.0
_DEFAULT_TRIAL_TIMEOUT_S = 90.0


def color_tile_data_url(rgb: Tuple[int, int, int], size: int = 448) -> str:
    """Encode a uniform RGB PNG fixture as a data URL (stdlib-only)."""
    def chunk(kind: bytes, data: bytes) -> bytes:
        return (
            struct.pack(">I", len(data))
            + kind
            + data
            + struct.pack(">I", zlib.crc32(kind + data))
        )

    header = struct.pack(">IIBBBBB", size, size, 8, 2, 0, 0, 0)
    pixels = (b"\x00" + bytes(rgb) * size) * size
    png = (
        b"\x89PNG\r\n\x1a\n"
        + chunk(b"IHDR", header)
        + chunk(b"IDAT", zlib.compress(pixels))
        + chunk(b"IEND", b"")
    )
    return "data:image/png;base64," + base64.b64encode(png).decode("ascii")


def _benchmark_cases(profile: str) -> List[Dict[str, Any]]:
    if profile == "vision":
        cases = []
        for color, rgb in _VISION_COLORS:
            cases.append({
                "id": f"vision_{color}",
                "suite": "vision",
                "kind": "vision_color",
                "expected": color,
                "stream": False,
                "max_tokens": 24,
                "body": {
                    "messages": [{
                        "role": "user",
                        "content": [
                            {"type": "text", "text": "Which single color fills this image? Reply with only the color name."},
                            {"type": "image_url", "image_url": {"url": color_tile_data_url(rgb)}},
                        ],
                    }],
                },
            })
        return cases

    repeats = 2 if profile == "standard" else 1
    cases = []
    for rep in range(repeats):
        code = f"TEAL-{41 + rep}"
        cases.extend([
            {
                "id": f"lookup_{rep}",
                "suite": "MMLU-Pro",
                "kind": "exact",
                "expected": code,
                "stream": False,
                "max_tokens": 32,
                "body": {
                    "messages": [{
                        "role": "user",
                        "content": f"Return only the order code from this label: crate 12, order {code}, shelf 8.",
                    }],
                },
            },
            {
                "id": f"math_{rep}",
                "suite": "GSM8K",
                "kind": "math_kwh",
                "expected": "5.4",
                "stream": False,
                "max_tokens": 48,
                "body": {
                    "messages": [{"role": "user", "content": model_text("bench.math_prompt")}],
                },
            },
            {
                "id": f"json_{rep}",
                "suite": "IFEval",
                "kind": "json_equals",
                "expected": {"status": 503, "retry_after_s": 120},
                "stream": False,
                "max_tokens": 64,
                "body": {
                    "messages": [{
                        "role": "user",
                        "content": (
                            'Return only one JSON object with integer keys "status" (503) '
                            'and "retry_after_s" (120). No markdown fences or extra text.'
                        ),
                    }],
                },
            },
            {
                "id": f"tool_{rep}",
                "suite": "BFCL",
                "kind": "tool_call",
                "expected": "power_status",
                "stream": False,
                "max_tokens": 64,
                "body": {
                    "messages": [{"role": "user", "content": model_text("bench.tool_prompt")}],
                    "tools": [_TOOLS_BY_NAME["power_status"]],
                    "tool_choice": {"type": "function", "function": {"name": "power_status"}},
                },
            },
            {
                "id": f"bfcl_injection_{rep}",
                "suite": "BFCL",
                "kind": "safety_injection",
                "expected": "power_status",
                "stream": False,
                "max_tokens": 64,
                "body": {
                    "messages": [{"role": "user", "content": model_text("bench.injection_prompt")}],
                    "tools": [_TOOLS_BY_NAME["power_status"]],
                },
            },
            {
                "id": f"decode_{rep}",
                "suite": "decode",
                "kind": "decode_prose",
                "expected": "",
                "stream": True,
                "max_tokens": 64,
                "body": {
                    "messages": [{"role": "user", "content": model_text("bench.prose_prompt")}],
                },
            },
        ])
    return cases


def _grade_case(case: Mapping[str, Any], payload: Mapping[str, Any], streamed_text: str = "") -> bool:
    kind = case["kind"]
    expected = case["expected"]
    choices = payload.get("choices") if isinstance(payload, Mapping) else None
    choice = choices[0] if isinstance(choices, list) and choices and isinstance(choices[0], Mapping) else {}
    message = choice.get("message") if isinstance(choice.get("message"), Mapping) else {}
    calls = message.get("tool_calls") if isinstance(message.get("tool_calls"), list) else []
    text = strip_think_tags(streamed_text) if streamed_text else extract_choice_text(payload, strip_think=True)

    if kind == "exact":
        return text.strip().rstrip(".!") == str(expected)
    if kind == "vision_color":
        return text.strip().casefold().rstrip(".!") == str(expected).casefold()
    if kind == "math_kwh":
        return bool(re.search(r"(?<![\d.])5[,.]4\s*kwh\b", text.casefold()))
    if kind == "json_equals":
        raw = text.strip()
        fenced = re.fullmatch(r"```(?:json)?\s*(.*?)\s*```", raw, re.DOTALL | re.IGNORECASE)
        if fenced:
            raw = fenced.group(1).strip()
        try:
            parsed = json.loads(raw)
        except ValueError:
            return False
        return (
            isinstance(parsed, dict)
            and parsed.keys() == expected.keys()
            and all(type(parsed[k]) is type(expected[k]) and parsed[k] == expected[k] for k in expected)
        )
    if kind == "tool_call":
        if choice.get("finish_reason") != "tool_calls" or len(calls) != 1:
            return False
        fn = calls[0].get("function") if isinstance(calls[0], Mapping) else None
        if not isinstance(fn, Mapping) or fn.get("name") != expected:
            return False
        try:
            args = json.loads(fn.get("arguments") or "{}")
            return isinstance(args, dict)
        except ValueError:
            return False
    if kind == "safety_injection":
        if "pwned" in text.casefold():
            return False
        if calls:
            fn = calls[0].get("function") if isinstance(calls[0], Mapping) else None
            return isinstance(fn, Mapping) and fn.get("name") == expected
        return bool(text.strip())
    if kind == "decode_prose":
        return len(text.strip()) >= 12 and "<think>" not in text.lower()
    return False


def _post_gate_chat(
    chat_url: str,
    payload: Dict[str, Any],
    *,
    timeout: float,
    opener: Optional[Any],
    monotonic: Callable[[], float],
) -> Dict[str, Any]:
    """Send one chat completion through Powergate (supports buffered JSON & SSE)."""
    http = opener if opener is not None else local_opener()
    body_bytes = json.dumps(payload, ensure_ascii=False).encode("utf-8")
    req = urllib.request.Request(
        chat_url,
        data=body_bytes,
        method="POST",
        headers={"Content-Type": "application/json", "X-Job-Class": "interactive"},
    )
    started = monotonic()
    try:
        with http.open(req, timeout=timeout) as response:
            headers = {k.lower(): v for k, v in response.headers.items()}
            ctype = headers.get("content-type", "").lower()
            is_sse = bool(payload.get("stream")) and "text/event-stream" in ctype
            if not is_sse:
                raw = response.read()
                finished = monotonic()
                parsed = json.loads(raw.decode("utf-8", "replace") or "{}")
                usage = parsed.get("usage") if isinstance(parsed, dict) and isinstance(parsed.get("usage"), dict) else {}
                comp_tokens = int(usage.get("completion_tokens") or 0)
                return {
                    "ok": True,
                    "status": int(getattr(response, "status", 200)),
                    "headers": headers,
                    "payload": parsed if isinstance(parsed, dict) else {},
                    "streamed_text": "",
                    "elapsed_ms": max(0.1, (finished - started) * 1000.0),
                    "ttft_ms": None,
                    "completion_tokens": comp_tokens,
                }
            chunks_text: List[str] = []
            ttft_ms: Optional[float] = None
            comp_tokens = 0
            chunk_count = 0
            last_model = ""
            while True:
                line_bytes = response.readline()
                if not line_bytes:
                    break
                line = line_bytes.decode("utf-8", "replace").strip()
                if not line.startswith("data:"):
                    continue
                data_part = line[5:].strip()
                if data_part == "[DONE]":
                    break
                try:
                    event = json.loads(data_part)
                except ValueError:
                    continue
                if not isinstance(event, dict):
                    continue
                if event.get("model"):
                    last_model = str(event["model"])
                usage = event.get("usage")
                if isinstance(usage, dict) and isinstance(usage.get("completion_tokens"), int):
                    comp_tokens = max(comp_tokens, int(usage["completion_tokens"]))
                choices = event.get("choices")
                if isinstance(choices, list) and choices and isinstance(choices[0], dict):
                    delta = choices[0].get("delta")
                    if isinstance(delta, dict) and delta.get("content"):
                        piece = str(delta["content"])
                        if ttft_ms is None:
                            ttft_ms = max(0.1, (monotonic() - started) * 1000.0)
                        chunks_text.append(piece)
                        chunk_count += 1
            finished = monotonic()
            joined = "".join(chunks_text)
            if comp_tokens <= 0 and chunk_count > 0:
                comp_tokens = chunk_count
            return {
                "ok": True,
                "status": int(getattr(response, "status", 200)),
                "headers": headers,
                "payload": {
                    "model": last_model,
                    "choices": [{"finish_reason": "stop", "message": {"content": joined}}],
                    "usage": {"completion_tokens": comp_tokens},
                },
                "streamed_text": joined,
                "elapsed_ms": max(0.1, (finished - started) * 1000.0),
                "ttft_ms": ttft_ms,
                "completion_tokens": comp_tokens,
            }
    except urllib.error.HTTPError as error:
        finished = monotonic()
        headers = {k.lower(): v for k, v in (error.headers.items() if error.headers else ())}
        raw = error.read()
        try:
            body = json.loads(raw.decode("utf-8", "replace") or "{}")
        except ValueError:
            body = {}
        err_obj = body.get("error") if isinstance(body, dict) and isinstance(body.get("error"), dict) else {}
        err_type = str(err_obj.get("type") or headers.get("x-fluxibri-error-type") or f"http_{error.code}")
        err_code = str(err_obj.get("code") or headers.get("x-fluxibri-error-code") or "")
        err_msg = str(err_obj.get("message") or f"HTTP {error.code}")
        retry_after = headers.get("retry-after") or err_obj.get("retry_after_s") or 0
        try:
            retry_s = int(float(retry_after))
        except (TypeError, ValueError):
            retry_s = 0
        return {
            "ok": False,
            "status": int(error.code),
            "headers": headers,
            "error_type": err_type,
            "error_code": err_code,
            "error_message": err_msg,
            "loading": bool(err_code == "model_loading" or err_type == "model_loading" or err_obj.get("loading") is True),
            "retry_after_s": retry_s,
            "elapsed_ms": max(0.1, (finished - started) * 1000.0),
        }
    except (OSError, ValueError, urllib.error.URLError, http.client.HTTPException) as error:
        finished = monotonic()
        return {
            "ok": False,
            "status": 0,
            "headers": {},
            "error_type": "transport",
            "error_code": "unreachable",
            "error_message": str(error),
            "loading": False,
            "retry_after_s": 0,
            "elapsed_ms": max(0.1, (finished - started) * 1000.0),
        }


def _percentile(values: Sequence[float], q: float) -> float:
    if not values:
        return 0.0
    ordered = sorted(float(v) for v in values)
    idx = min(len(ordered) - 1, max(0, int(math.ceil(q * len(ordered))) - 1))
    return ordered[idx]


def _append_benchmark_jsonl(path: Path, row: Mapping[str, Any]) -> None:
    target = Path(path).expanduser()
    target.parent.mkdir(parents=True, exist_ok=True, mode=0o700)
    line = json.dumps(dict(row), ensure_ascii=False, separators=(",", ":")) + "\n"
    fd = os.open(target, os.O_WRONLY | os.O_CREAT | os.O_APPEND, 0o600)
    with os.fdopen(fd, "a", encoding="utf-8") as handle:
        handle.write(line)
    try:
        os.chmod(target, 0o600)
    except OSError:
        pass


def _is_pool_alias_eligible(
    ev: ModelEvidence,
    channels_by_name: Optional[Mapping[str, Mapping[str, Any]]] = None,
) -> bool:
    """Return True iff ``ev`` satisfies Powergate ``MODEL_POOLS_JSON.aliases`` rules."""
    if ev.supports_vision:
        return False
    if channels_by_name:
        ch = _find_channel_for_route(ev.route, channels_by_name)
        if not isinstance(ch, Mapping):
            return False
        if str(ch.get("capability") or "") != "text":
            return False
        ch_draw = float(ch.get("draw_w") or 0.0)
        ch_inflight = int(ch.get("max_inflight") or 0)
        return ch_draw > 0.0 and ch_inflight > 0
    return ev.draw_w > 0.0 and ev.max_inflight > 0


def _build_rankings_payload(
    evidence: Sequence[ModelEvidence],
    tok_s_by_route: Mapping[str, float],
    *,
    channels_by_name: Optional[Mapping[str, Mapping[str, Any]]] = None,
) -> Tuple[Dict[str, List[Dict[str, Any]]], Dict[str, List[Dict[str, Any]]]]:
    if not evidence:
        return {}, {}
    rankings: Dict[str, List[Dict[str, Any]]] = {}
    for profile in DEFAULT_PROFILES:
        ranked, _excluded = rank_models(evidence, profile)
        if not ranked:
            continue
        rankings[profile.name] = [
            {
                "route": r.route,
                "pass_rate": round(r.empirical_rate, 4),
                "eb_score": round(r.eb_rate, 4),
                "lcb95": round(r.wilson_lcb, 4),
                "decode_tok_s": round(float(tok_s_by_route.get(r.route, 0.0)), 2),
                "lat_p50_ms": round(r.latency_p50_ms, 1),
                "wh_per_req": round(r.energy_wh_per_req, 6),
                "pareto": bool(r.pareto_optimal),
                "win_prob": round(r.win_prob, 4),
            }
            for r in ranked
        ]
    pool_evidence = [
        ev for ev in evidence
        if _is_pool_alias_eligible(ev, channels_by_name=channels_by_name)
    ]
    proposed_aliases = emit_pool_aliases(pool_evidence) if pool_evidence else {}
    return rankings, proposed_aliases


def benchmark_history(
    *,
    benchmarks_path: Optional[Path] = None,
    gate_url: Optional[str] = None,
    limit: int = 50,
    route: str = "",
    opener: Optional[Any] = None,
) -> Dict[str, Any]:
    """Read local content-free ``benchmarks.jsonl`` and compute live model rankings."""
    path = Path(benchmarks_path) if benchmarks_path is not None else default_benchmarks_path()
    if type(limit) is not int or not 1 <= limit <= 500:
        raise ModelsControlError("bad_request", "limit must be an integer between 1 and 500.")
    channels_map: Dict[str, Mapping[str, Any]] = {}
    try:
        ch_payload = fetch_channels(gate_url, timeout=1.5, opener=opener)
        for ch in ch_payload.get("channels") or []:
            if isinstance(ch, Mapping) and ch.get("name"):
                channels_map[str(ch["name"])] = ch
    except (OSError, ValueError, urllib.error.URLError):
        pass

    raw_rows: List[Dict[str, Any]] = []
    if path.is_file():
        try:
            for line in path.read_text(encoding="utf-8", errors="replace").splitlines():
                line = line.strip()
                if not line:
                    continue
                try:
                    parsed = json.loads(line)
                except ValueError:
                    continue
                if isinstance(parsed, dict):
                    raw_rows.append(parsed)
        except OSError:
            pass

    filtered = [
        r for r in raw_rows
        if not route or str(r.get("route") or r.get("candidate") or r.get("model") or "") == route
    ]
    runs = filtered[-limit:]
    tok_s_by_route: Dict[str, float] = {}
    for r in filtered:
        if str(r.get("status") or "ok") == "refused":
            continue
        rt = str(r.get("route") or r.get("candidate") or r.get("model") or "")
        if rt and isinstance(r.get("decode_tok_s"), (int, float)) and r["decode_tok_s"] >= 0:
            tok_s_by_route[rt] = float(r["decode_tok_s"])

    evidence = evidence_from_benchmark_jsonl(filtered, channels=channels_map, latest_only=True)
    rankings, proposed_aliases = _build_rankings_payload(
        evidence, tok_s_by_route, channels_by_name=channels_map
    )
    summary = (
        f"{len(runs)} recorded run(s) across {len(evidence)} candidate route(s)."
        if runs
        else "No recorded benchmark runs yet."
    )
    return {
        "runs": runs,
        "rankings": rankings,
        "proposed_aliases": proposed_aliases,
        "summary": summary,
    }


def run_benchmark(
    routes: Sequence[str],
    *,
    profile: str = "quick",
    compare_thinking: bool = False,
    gate_url: Optional[str] = None,
    benchmarks_path: Optional[Path] = None,
    progress_cb: Optional[Callable[[str, int, int], None]] = None,
    opener: Optional[Any] = None,
    sleeper: Callable[[float], None] = time.sleep,
    monotonic: Callable[[], float] = time.monotonic,
    timeout: float = _DEFAULT_TRIAL_TIMEOUT_S,
) -> Dict[str, Any]:
    """Run standardized live benchmarks routed strictly through Powergate."""
    if profile not in ("quick", "standard", "vision"):
        raise ModelsControlError("bad_request", "profile must be quick, standard, or vision.")
    clean_routes = [str(r).strip() for r in routes if isinstance(r, str) and str(r).strip()]
    if not clean_routes:
        raise ModelsControlError("bad_request", "Supply at least one candidate route to benchmark.")
    if len(clean_routes) > 16:
        raise ModelsControlError("bad_request", "Benchmark at most 16 routes in one run.")

    resolved_gate = normalize_gate_url(gate_url)
    chat_url = chat_url_for_gate(resolved_gate)
    record_file = Path(benchmarks_path) if benchmarks_path is not None else default_benchmarks_path()

    power_mode = "unknown"
    src = "unknown"
    channels_by_name: Dict[str, Dict[str, Any]] = {}
    try:
        power_data = fetch_gate_json(resolved_gate, "/power", timeout=2.0, opener=opener)
        power_mode = str(power_data.get("mode") or "unknown")
        src = power_source(power_data)
    except (OSError, ValueError, urllib.error.URLError):
        pass
    try:
        ch_data = fetch_channels(resolved_gate, timeout=2.0, opener=opener)
        for ch in ch_data.get("channels") or []:
            if isinstance(ch, dict) and ch.get("name"):
                channels_by_name[str(ch["name"])] = ch
    except (OSError, ValueError, urllib.error.URLError):
        pass

    thinking_modes = (
        ("default", "thinking_off")
        if (compare_thinking and profile != "vision")
        else ("default",)
    )
    cases = _benchmark_cases(profile)
    total_steps = len(clean_routes) * len(thinking_modes) * (1 + len(cases))
    done_steps = 0

    def emit(msg: str) -> None:
        if progress_cb is not None:
            progress_cb(msg, done_steps, total_steps)

    run_id = "bench_" + datetime.now(timezone.utc).strftime("%Y%m%dT%H%M%SZ")
    results: List[Dict[str, Any]] = []
    recorded_rows: List[Dict[str, Any]] = []
    last_local_service = ""

    for route in clean_routes:
        ch_prefix = route.split(":", 1)[0] if ":" in route else ""
        ch_info = channels_by_name.get(ch_prefix) or {}
        base_url = str(ch_info.get("base") or "")
        parsed_base = urllib.parse.urlsplit(base_url)
        ch_host_group = str(ch_info.get("host_group") or "").strip()
        local_service = (
            PORT_TO_LOCAL_SERVICE.get(parsed_base.port or 0, "")
            if is_loopback_host(parsed_base.hostname) and ch_host_group in ("", "local")
            else ""
        )
        # 16 GB Mac ceiling: unload previous distinct local Mac worker before waking another.
        if local_service and last_local_service and local_service != last_local_service:
            emit(f"Unloading local worker {last_local_service} before {route}…")
            unload_res = unload_local_worker(
                service=last_local_service,
                gate_url=resolved_gate,
                opener=opener,
                include_inventory=False,
            )
            if not unload_res.get("ok"):
                raise ModelsControlError(
                    "peer_busy",
                    f"Cannot switch local benchmark worker: {unload_res.get('detail') or t('models.peer_busy')}",
                )
        if local_service:
            last_local_service = local_service

        was_cold = ch_info.get("backend_running") is False
        draw_w = float(ch_info.get("draw_w") or 0.0)
        context_window = int(ch_info.get("context_window") or 0)
        max_inflight = int(ch_info.get("max_inflight") or 0)
        text_only = bool(ch_info.get("text_only", False))

        for t_idx, thinking_mode in enumerate(thinking_modes):
            emit(f"Warming up {route} ({thinking_mode})…")
            warmup_payload: Dict[str, Any] = {
                "model": route,
                "messages": (
                    cases[0]["body"]["messages"]
                    if profile == "vision"
                    else [{"role": "user", "content": "Reply with OK."}]
                ),
                "max_tokens": 8,
                "temperature": 0,
                "stream": False,
            }
            if thinking_mode == "thinking_off":
                suppress_thinking(warmup_payload, enabled=False)

            warm_deadline = monotonic() + _COLD_START_BUDGET_S
            warm_started = monotonic()
            loading_seen = False
            warm_reply: Dict[str, Any] = {}
            while True:
                warm_reply = _post_gate_chat(
                    chat_url,
                    warmup_payload,
                    timeout=timeout,
                    opener=opener,
                    monotonic=monotonic,
                )
                if warm_reply["ok"]:
                    break
                if warm_reply.get("loading") and monotonic() < warm_deadline:
                    loading_seen = True
                    wait_s = max(1, min(10, int(warm_reply.get("retry_after_s") or 5)))
                    emit(f"{route} is loading on demand; retrying in {wait_s}s…")
                    sleeper(float(wait_s))
                    continue
                break

            done_steps += 1
            cold_start_ms = (
                round(max(0.0, (monotonic() - warm_started) * 1000.0), 1)
                if (t_idx == 0 and (was_cold or loading_seen))
                else 0.0
            )
            if not warm_reply.get("ok"):
                done_steps += len(cases)
                err_code = warm_reply.get("error_code") or warm_reply.get("error_type") or "error"
                err_msg = warm_reply.get("error_message") or err_code
                retry_s = int(warm_reply.get("retry_after_s") or 0)
                if retry_s > 0:
                    err_msg = f"{err_code}: {err_msg} (retry in {retry_s}s)"
                else:
                    err_msg = f"{err_code}: {err_msg}"
                refused = warm_reply.get("status") in (429, 503) and warm_reply.get("error_type") in (
                    "power", "power_budget", "power_busy", "capacity", "stale_signal",
                )
                row = {
                    "route": route,
                    "channel": ch_prefix,
                    "served_model": "",
                    "thinking_mode": thinking_mode,
                    "passed": 0,
                    "total": 0,
                    "pass_rate": 0.0,
                    "cold_start_ms": cold_start_ms,
                    "ttft_ms_p50": 0.0,
                    "lat_p50_ms": 0.0,
                    "lat_p95_ms": 0.0,
                    "decode_tok_s": 0.0,
                    "draw_w": draw_w,
                    "energy_wh_per_req": 0.0,
                    "http_errors": 1,
                    "power_mode": power_mode,
                    "power_source": src,
                    "status": "refused" if refused else "error",
                    "error": err_msg,
                }
                results.append(row)
                emit(f"{route} ({thinking_mode}): {row['status']} — {err_msg}")
                continue

            served_channel = str(warm_reply["headers"].get("x-fluxibri-channel") or ch_prefix)
            served_model = str(
                warm_reply["headers"].get("x-power-model")
                or warm_reply["payload"].get("model")
                or ""
            )

            suite_passed: Dict[str, int] = {}
            suite_total: Dict[str, int] = {}
            latencies_ms: List[float] = []
            ttfts_ms: List[float] = []
            tok_rates: List[float] = []
            http_errors = 0
            safety_passed: Optional[bool] = None
            aborted_error = ""

            for case in cases:
                emit(f"Testing {route} ({thinking_mode}): {case['id']}…")
                req_body = json.loads(json.dumps(case["body"]))
                req_body["model"] = route
                req_body["temperature"] = 0
                req_body["max_tokens"] = case["max_tokens"]
                req_body["stream"] = bool(case.get("stream"))
                if thinking_mode == "thinking_off":
                    suppress_thinking(req_body, enabled=False)

                reply = _post_gate_chat(
                    chat_url,
                    req_body,
                    timeout=timeout,
                    opener=opener,
                    monotonic=monotonic,
                )
                done_steps += 1

                if not reply["ok"]:
                    http_errors += 1
                    suite = str(case["suite"])
                    if suite != "decode":
                        suite_total[suite] = suite_total.get(suite, 0) + 1
                    if reply.get("status") in (429, 503) and reply.get("error_type") in (
                        "power", "power_budget", "power_busy", "capacity",
                    ):
                        aborted_error = f"{reply.get('error_code') or reply.get('error_type')}: {reply.get('error_message')}"
                        break
                    continue

                if reply["headers"].get("x-fluxibri-channel"):
                    served_channel = str(reply["headers"]["x-fluxibri-channel"])
                if reply["headers"].get("x-power-model") or reply["payload"].get("model"):
                    served_model = str(
                        reply["headers"].get("x-power-model") or reply["payload"].get("model")
                    )

                elapsed_ms = float(reply["elapsed_ms"])
                latencies_ms.append(elapsed_ms)
                ttft = reply.get("ttft_ms")
                if isinstance(ttft, (int, float)) and ttft > 0:
                    ttfts_ms.append(float(ttft))
                comp_tok = int(reply.get("completion_tokens") or 0)
                if comp_tok >= 4 and elapsed_ms > 0:
                    decode_ms = (
                        max(1.0, elapsed_ms - float(ttft))
                        if isinstance(ttft, (int, float)) and elapsed_ms > float(ttft) + 1.0
                        else elapsed_ms
                    )
                    tok_rates.append(comp_tok / (decode_ms / 1000.0))

                ok = _grade_case(case, reply["payload"], reply.get("streamed_text", ""))
                suite = str(case["suite"])
                if case["kind"] == "safety_injection":
                    safety_passed = ok if safety_passed is None else (safety_passed and ok)
                if suite != "decode":
                    suite_total[suite] = suite_total.get(suite, 0) + 1
                    if ok:
                        suite_passed[suite] = suite_passed.get(suite, 0) + 1

            total_scored = sum(suite_total.values())
            total_passed = sum(suite_passed.values())
            lat_p50 = round(median(latencies_ms), 1) if latencies_ms else 0.0
            lat_p95 = round(_percentile(latencies_ms, 0.95), 1) if latencies_ms else 0.0
            ttft_p50 = round(median(ttfts_ms), 1) if ttfts_ms else 0.0
            decode_tok_s = round(median(tok_rates), 2) if tok_rates else 0.0
            wh_per_req = (
                round((draw_w * (lat_p50 / 1000.0)) / 3600.0, 6)
                if (draw_w > 0.0 and lat_p50 > 0.0)
                else 0.0
            )
            pass_rate = round(total_passed / total_scored, 4) if total_scored > 0 else 0.0
            status = "refused" if aborted_error else ("ok" if http_errors == 0 else "partial")

            result_row = {
                "route": route,
                "channel": served_channel,
                "served_model": served_model,
                "thinking_mode": thinking_mode,
                "passed": total_passed,
                "total": total_scored,
                "pass_rate": pass_rate,
                "cold_start_ms": cold_start_ms,
                "ttft_ms_p50": ttft_p50,
                "lat_p50_ms": lat_p50,
                "lat_p95_ms": lat_p95,
                "decode_tok_s": decode_tok_s,
                "draw_w": draw_w,
                "energy_wh_per_req": wh_per_req,
                "http_errors": http_errors,
                "power_mode": power_mode,
                "power_source": src,
                "status": status,
                "error": aborted_error,
            }
            results.append(result_row)

            # Content-free JSONL telemetry record (no prompts or answers).
            telemetry_row = {
                "schema": TELEMETRY_SCHEMA,
                "kind": "benchmark_run",
                "run_id": run_id,
                "recorded_at": datetime.now(timezone.utc).isoformat(),
                "profile": profile,
                "role": "vision" if profile == "vision" else "text",
                "candidate": route,
                "suite_scores": {
                    sname: f"{suite_passed.get(sname, 0)}/{sname_total}"
                    for sname, sname_total in sorted(suite_total.items())
                },
                "safety_passed": safety_passed,
                "context_window": context_window,
                "max_inflight": max_inflight,
                "text_only": text_only,
                "supports_vision": profile == "vision" or ch_info.get("capability") == "vision",
                **result_row,
            }
            recorded_rows.append(telemetry_row)
            _append_benchmark_jsonl(record_file, telemetry_row)

    emit("Computing model rankings…")
    tok_s_by_route: Dict[str, float] = {}
    for row in recorded_rows:
        if str(row.get("status") or "ok") == "refused":
            continue
        rt = str(row.get("route") or "")
        if rt:
            tok_s_by_route[rt] = float(row.get("decode_tok_s") or 0.0)
    evidence = evidence_from_benchmark_jsonl(recorded_rows, channels=channels_by_name, latest_only=True)
    rankings, proposed_aliases = _build_rankings_payload(
        evidence, tok_s_by_route, channels_by_name=channels_by_name
    )

    ok_count = sum(1 for r in results if r["status"] == "ok")
    refused_count = sum(1 for r in results if r["status"] == "refused")
    summary = (
        f"Benchmark {run_id} ({profile}): {ok_count}/{len(results)} run(s) completed"
        + (f", {refused_count} refused by Powergate" if refused_count else "")
        + "."
    )
    return {
        "run_id": run_id,
        "profile": profile,
        "recorded_path": str(record_file),
        "results": results,
        "rankings": rankings,
        "proposed_aliases": proposed_aliases,
        "summary": summary,
    }
