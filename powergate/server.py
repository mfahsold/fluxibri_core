#!/usr/bin/env python3
"""OpenAI-compatible gate in front of a local model server.

Reads a balcony-plant signal (PV watts, house load, battery state), asks
budget.decide() whether inference is affordable right now, and either proxies
the request upstream or answers 503 with a Retry-After. Standard library only,
so it runs on the Jetson and on a laptop without a virtualenv.

Usage:
  python3 powergate/server.py --check [--env-file PATH]
  python3 powergate/server.py [--env-file PATH]

--check validates the configuration, prints what the gate would do, and exits
without binding a port; systemd runs it as ExecStartPre. --env-file reads
KEY=VALUE pairs like an EnvironmentFile, with the real environment winning.

Environment (all optional except ENERGY_ENDPOINT when gating is on):
  ENERGY_ENDPOINT    http://exporter:9100/energy, JSON snapshot
  ENERGY_TIMEOUT     seconds per signal fetch, default 3
  ENERGY_TTL         seconds a snapshot stays fresh, default 10
  ENERGY_STALE_MAX   maximum age of a usable signal, default 30 seconds
  UPSTREAM_BASE      default http://127.0.0.1:8080/v1
  POWERGATE_BIND     default 127.0.0.1
  POWERGATE_LISTEN_BACKLOG  pending TCP connections before accept (default 32)
  POWERGATE_CONTEXT_COUNT_TIMEOUT_S  seconds to wait for a context token count (default 5)
  POWERGATE_PORT     default 8091 (the one gate port, docs/architecture.md)
  POWERGATE_MODE     on (default) or off to bypass gating
  POLICY_JSON        JSON object overriding Policy fields
  BYPASS_TOKEN       when set, X-Power-Bypass must match to skip gating
  MODEL_SMALL        tier model; "channel:name" pins it to a channel
  MODEL_LARGE        tier model (tier defaults live in policy.py)
  CHANNELS_JSON      JSON {name: {base, capability, timeout_s?, session_base?,
                     models?[], max_inflight?, host_group?, io_host_group?,
                     default?, text_only?, family?, accelerator?, size_class?}};
                     the capability (text, vision, voice, image or model3d)
                     determines the energy class. Without it the single
                     UPSTREAM_BASE is the whole table.
  MODEL_POOLS_JSON   optional same-tier model peers for automatic text routing
  MODEL_VISION       alias for the vision channel (required when one exists)
  VOICE_ALIAS        alias for the voice session (required when a voice
                     channel exists; legacy name: MODEL_VOICE)

Gate-native endpoints: /healthz, /power, /channels, and voice sessions:
  POST /v1/session        {"capability":"voice"} -> grant (id, seconds, url)
  POST /v1/session/renew  {"grant_id":...} -> extension or 410 (revoked)
  POST /v1/session/end    {"grant_id":...} -> release the slot
  GET  /v1/session/<id>   grant status while it lives
A grant is held in memory only: a gate restart drops it, and clients renew.
Voice audio is never proxied; the granted client talks to the voice server
directly. One concurrent voice session.
"""

import argparse
import hashlib
import hmac
import http.client
import json
import math
import os
from dataclasses import dataclass, replace as _replace
import re
import secrets
import socket
import signal
import sys
import threading
import time
import urllib.error
import urllib.parse
import urllib.request
from collections import deque
from http.server import BaseHTTPRequestHandler
from typing import Optional

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

import config  # noqa: E402 - path set above
from context_budget import count_request, fit_completion, reserve_completion  # noqa: E402 - path set above
from http_server import BoundHTTPServer  # noqa: E402 - path set above
from policy import (  # noqa: E402 - path set above
    Signals,
    decide,
    decide_vision,
    decide_voice,
    refusal_code,
    surplus_w,
)
from forecast import TREND_RETENTION_S, estimate  # noqa: E402 - path set above
from fleet_scheduler import (  # noqa: E402 - path set above
    LatencyTracker,
    Worker,
    auto_concurrency,
    worker_free_slots,
)
from dynamic_inflight import dynamic_max_inflight  # noqa: E402 - path set above
from reservations import Reservations  # noqa: E402 - path set above
from routing import (CHAT_COMPLETIONS_PATH, MODEL3D_TASK, SWARM_ROUTE,  # noqa: E402 - path set above
                     image_parts, is_image_path, pool_routes, select_route)

from telemetry import sample_timestamp, signals_from  # noqa: E402 - path set above

VOICE_POWER_BUSY = "not enough surplus for voice alongside active model requests"
VOICE_IMAGE_BUSY = "a local image render is in progress"
MAX_REQUEST_BODY_BYTES = 32 * 1024 * 1024
MAX_SAMPLER_BODY_BYTES = 1 * 1024 * 1024
MAX_UPSTREAM_BODY_BYTES = 32 * 1024 * 1024
CLIENT_SOCKET_TIMEOUT_S = 30
WARM_PROBE_TIMEOUT_S = 0.5
WARM_PROBE_CACHE_S = 1.0
CONTEXT_COUNT_TIMEOUT_S = 5
MODEL_LOADING_RETRY_S = 5
MAX_COUNT_REPLY_BYTES = 4096
MAX_TRACE_ID_LEN = 64
MAX_TOKEN_COUNT = (1 << 64) - 1
MAX_SSE_INSPECT_LINE_BYTES = 65_536
_SAFE_ID_RE = re.compile(r"[A-Za-z0-9._-]{1,64}")
_ASCII_WS_BYTES = b" \t\r\n\x0c"
UNSUPPORTED_ENDPOINT_MESSAGE = (
    "Unsupported endpoint; Powergate serves /v1/chat/completions, "
    "/v1/models, /v1/images/*, and /v1/session*."
)


def sanitize_trace_id(supplied: Optional[str] = "") -> Optional[str]:
    """Validate optional X-Fluxibri-Trace: ASCII [A-Za-z0-9._-], max 64 chars."""
    if supplied is None or not isinstance(supplied, str):
        return None
    value = supplied.strip(" \t")
    if _SAFE_ID_RE.fullmatch(value):
        return value
    return None


def effective_trace_id(supplied: Optional[str], req_id: str) -> str:
    """Return validated caller trace_id, falling back to the gate request_id."""
    return sanitize_trace_id(supplied) or req_id


def _nonneg_u64(value) -> Optional[int]:
    if type(value) is int and 0 <= value <= MAX_TOKEN_COUNT:
        return value
    return None


def extract_json_usage(data: bytes):
    """Extract optional (prompt_tokens, completion_tokens) from OpenAI JSON bytes."""
    if not data:
        return None, None
    trimmed = data.strip(_ASCII_WS_BYTES)
    if not trimmed.startswith(b"{") or b'"usage"' not in trimmed:
        return None, None
    try:
        payload = json.loads(trimmed.decode("utf-8"), parse_constant=_reject_json_constant)
    except (UnicodeDecodeError, ValueError):
        return None, None
    if not isinstance(payload, dict):
        return None, None
    usage = payload.get("usage")
    if not isinstance(usage, dict):
        return None, None
    return (
        _nonneg_u64(usage.get("prompt_tokens")),
        _nonneg_u64(usage.get("completion_tokens")),
    )


def _sse_data_payload(raw: bytes) -> Optional[bytes]:
    trimmed = raw.strip(_ASCII_WS_BYTES)
    if not trimmed.startswith(b"data:"):
        return None
    return trimmed[5:].strip(_ASCII_WS_BYTES)


class SseInspector:
    """Bounded line-by-line SSE inspector (<= 64 KiB, zero full-body buffering)."""

    def __init__(self):
        self._pending = bytearray()
        self._overflow = False
        self.saw_done = False
        self.saw_data = False
        self.prompt_tokens: Optional[int] = None
        self.completion_tokens: Optional[int] = None

    @property
    def usage(self):
        return (self.prompt_tokens, self.completion_tokens)

    def _inspect_line(self, raw: bytes):
        payload = _sse_data_payload(raw)
        if payload is None:
            return
        if payload == b"[DONE]":
            self.saw_done = True
            return
        if payload:
            self.saw_data = True
            prompt_tok, completion_tok = extract_json_usage(payload)
            if prompt_tok is not None:
                self.prompt_tokens = prompt_tok
            if completion_tok is not None:
                self.completion_tokens = completion_tok

    def feed(self, chunk: bytes):
        if not chunk:
            return
        pos = 0
        length = len(chunk)
        while pos < length:
            nl = chunk.find(b"\n", pos)
            if nl == -1:
                part = chunk[pos:]
                if not self._overflow:
                    if len(self._pending) + len(part) <= MAX_SSE_INSPECT_LINE_BYTES:
                        self._pending.extend(part)
                    else:
                        room = MAX_SSE_INSPECT_LINE_BYTES - len(self._pending)
                        if room > 0:
                            self._pending.extend(part[:room])
                        if _sse_data_payload(bytes(self._pending)):
                            self.saw_data = True
                        self._pending.clear()
                        self._overflow = True
                break
            part = chunk[pos:nl]
            if not self._overflow:
                if len(self._pending) + len(part) <= MAX_SSE_INSPECT_LINE_BYTES:
                    if self._pending:
                        self._pending.extend(part)
                        self._inspect_line(bytes(self._pending))
                    else:
                        self._inspect_line(part)
                else:
                    room = MAX_SSE_INSPECT_LINE_BYTES - len(self._pending)
                    if room > 0:
                        self._pending.extend(part[:room])
                    if _sse_data_payload(bytes(self._pending)):
                        self.saw_data = True
            self._pending.clear()
            self._overflow = False
            pos = nl + 1

    def finish(self):
        if not self._overflow and self._pending:
            self._inspect_line(bytes(self._pending))
        self._pending.clear()
        self._overflow = False


def is_supported_post_path(path):
    """True for the documented POST routes handled by Powergate."""
    return (
        path == CHAT_COMPLETIONS_PATH
        or is_image_path(path)
        or path in ("/v1/session", "/v1/session/renew", "/v1/session/end")
    )


class WarmProbe:
    """Read-only health probes for on-demand workers.

    A probe never starts a backend. It asks the worker's own
    ``/healthz`` endpoint for a short bounded time and caches the answer
    so repeated decisions do not stampede a sleeping node.
    """

    def __init__(self, timeout=WARM_PROBE_TIMEOUT_S, cache_s=WARM_PROBE_CACHE_S):
        self.timeout = float(timeout)
        self.cache_s = float(cache_s)
        self.cache = {}

    def running(self, channel):
        if not channel.on_demand:
            return True
        key = channel.base
        now = time.monotonic()
        entry = self.cache.get(key)
        if entry is not None and now - entry[0] < self.cache_s:
            return entry[1]
        parsed = urllib.parse.urlsplit(channel.base)
        url = urllib.parse.urlunsplit((parsed.scheme, parsed.netloc, "/healthz", "", ""))
        try:
            with config.network.open_endpoint(url, timeout=self.timeout) as response:
                if response.getcode() != 200:
                    result = False
                else:
                    raw = response.read(4097)
                    if len(raw) > 4096:
                        result = False
                    else:
                        data = json.loads(raw)
                        result = isinstance(data, dict) and data.get("backend_running") is True
        except (OSError, ValueError, json.JSONDecodeError):
            result = False
        self.cache[key] = (now, result)
        return result


def _is_timeout_error(error):
    """True when a request failed because the worker did not answer in time."""
    reason = getattr(error, "reason", error)
    if isinstance(error, (TimeoutError, socket.timeout)):
        return True
    if isinstance(reason, (TimeoutError, socket.timeout)):
        return True
    return "timed out" in str(reason).lower() or "timeout" in type(reason).__name__.lower()


def upstream_url(base, path):
    """Join the configured base and the client path without duplicating /v1.

    The base is documented with a /v1 suffix (llama.cpp's root), while clients
    send OpenAI paths that start with /v1 as well. Blind concatenation produced
    /v1/v1/chat/completions and a 404 the caller could not explain.
    """
    if base.endswith("/v1") and path.startswith("/v1/"):
        return base + path[3:]
    return base + path


def _reject_json_constant(_value):
    raise ValueError("invalid JSON constant")


def validate_chat_completions_body(body):
    """Validate POST /v1/chat/completions JSON body before routing or waking workers.

    Returns ``(payload, None)`` when valid, or ``(None, error_message)`` when
    the body is empty, invalid JSON, not a JSON object, or lacks a non-empty
    ``messages`` array of JSON objects.
    """
    if not body:
        return None, "chat completions request body must be a valid JSON object"
    try:
        payload = json.loads(body.decode("utf-8"), parse_constant=_reject_json_constant)
    except (UnicodeDecodeError, ValueError):
        return None, "chat completions request body must be a valid JSON object"
    if not isinstance(payload, dict):
        return None, "chat completions request body must be a valid JSON object"
    messages = payload.get("messages")
    if not isinstance(messages, list) or not messages:
        return None, "chat completions request requires a non-empty messages array"
    if any(not isinstance(item, dict) for item in messages):
        return None, "each entry in messages must be a JSON object"
    return payload, None


def augment_models_list(settings, headers, data):
    """Append configured pool aliases, swarm, and channel:model routes to /v1/models."""
    try:
        payload = json.loads(data.decode("utf-8"), parse_constant=_reject_json_constant)
    except (UnicodeDecodeError, ValueError):
        return headers, data
    if not isinstance(payload, dict):
        return headers, data
    items = payload.get("data")
    if not isinstance(items, list):
        return headers, data
    seen = {
        item["id"]
        for item in items
        if isinstance(item, dict) and isinstance(item.get("id"), str)
    }

    def push_model(model_id, owned_by, extra=None):
        if model_id and model_id not in seen:
            seen.add(model_id)
            entry = {
                "id": model_id,
                "object": "model",
                "owned_by": owned_by,
            }
            if extra:
                entry.update(extra)
            items.append(entry)

    for alias in sorted(settings.model_aliases):
        push_model(alias, "fluxibri-pool")
    push_model(SWARM_ROUTE, "fluxibri-pool")
    for name in sorted(settings.channels):
        channel = settings.channels[name]
        if channel.capability in ("text", "vision"):
            meta = {}
            if channel.family:
                meta["family"] = channel.family
            if channel.accelerator:
                meta["accelerator"] = channel.accelerator
            if channel.size_class:
                meta["size_class"] = channel.size_class
            channel_models = list(channel.models)
            extra_routed = sorted({
                served
                for chan, served in settings.routes.values()
                if chan == channel.name and served and served not in channel_models
            })
            channel_models.extend(extra_routed)
            for model in channel_models:
                push_model("%s:%s" % (channel.name, model), "fluxibri-channel", meta)

    try:
        encoded = json.dumps(payload).encode("utf-8")
    except (TypeError, ValueError):
        return headers, data
    filtered_headers = [
        (key, value)
        for key, value in headers
        if key.lower() != "content-length"
    ]
    return filtered_headers, encoded


@dataclass(frozen=True)
class PowerReading:
    signals: Signals
    age: Optional[float] = 0.0
    error: str = ""
    stale: bool = False
    source: str = "unknown"


class Sampler:
    """Caches the plant snapshot so a burst of requests costs one fetch.

    Every real fetch is also recorded as a (time, surplus) point, which is
    what /power reports as a trend. This is a regression over observed
    signals, not a forecast: it can say "the surplus rose 40 W/min for the
    last ten minutes", it cannot know a cloud is coming. Too few samples
    means no number at all, never a guessed one.
    """

    def __init__(self, endpoint, timeout, ttl, policy, stale_max=30.0):
        self.endpoint = endpoint
        self.timeout = timeout
        self.ttl = ttl
        self.policy = policy
        self.stale_max = stale_max
        self.lock = threading.Lock()
        self.signals = Signals()
        self.checked_at = None
        self.sample_at = None
        self.source_timestamp = None
        self.source = "unknown"
        self.last_error = ""
        self.invalid_sample = False
        self.samples = deque(maxlen=512)

    def snapshot(self):
        with self.lock:
            now = time.monotonic()
            if self.checked_at is None or now - self.checked_at >= self.ttl:
                self._fetch()
                now = time.monotonic()
                self.checked_at = now
            age = None if self.sample_at is None else now - self.sample_at
            stale = self.invalid_sample or age is None or age > self.stale_max
            error = self.last_error
            if stale and not error:
                error = "exporter sample is older than ENERGY_STALE_MAX"
            return PowerReading(self.signals, age, error, stale, self.source)

    def _fetch(self):
        if not self.endpoint:
            self.last_error = "ENERGY_ENDPOINT not configured"
            return
        try:
            with config.network.open_endpoint(self.endpoint, timeout=self.timeout) as response:
                body = response.read(MAX_SAMPLER_BODY_BYTES + 1)
        except (OSError, http.client.HTTPException) as exc:
            self.last_error = str(exc)
            return
        if len(body) > MAX_SAMPLER_BODY_BYTES:
            self.invalid_sample = True
            self.last_error = "exporter response exceeds 1 MiB"
            return
        now = time.monotonic()
        try:
            payload = json.loads(body)
            signals = signals_from(payload)
            source_time = sample_timestamp(payload)
            source_age = 0.0 if source_time is None else time.time() - source_time
            repeated_source = source_time is not None and source_time == self.source_timestamp
            if source_time is not None and self.source_timestamp is not None:
                if source_time < self.source_timestamp:
                    raise ValueError("exporter timestamp moved backwards")
                if repeated_source:
                    source_age = max(source_age, now - self.sample_at)
            if source_age < -self.ttl:
                raise ValueError("exporter timestamp is in the future")
            if source_age > self.stale_max:
                raise ValueError("exporter sample is older than ENERGY_STALE_MAX")
            surplus = surplus_w(signals, self.policy)
            if not math.isfinite(surplus):
                raise ValueError("sample and policy do not yield a finite surplus")
        except ValueError as exc:
            self.invalid_sample = True
            self.last_error = str(exc)
            return
        self.signals = signals
        self.source = ("simulated" if payload.get("source") == "simulated" or "sim_clock_s" in payload
                       else "exporter")
        self.source_timestamp = source_time
        self.sample_at = now - max(0.0, source_age)
        self.invalid_sample = False
        self.last_error = ""
        if not repeated_source and (not self.samples or self.sample_at > self.samples[-1][0]):
            self._record(self.sample_at, surplus)

    def _record(self, when, surplus):
        cutoff = when - TREND_RETENTION_S
        self.samples.append((when, surplus))
        while self.samples and self.samples[0][0] < cutoff:
            self.samples.popleft()

    def forecast(self, threshold=None):
        """Copy the observed history and its projection time under one lock."""
        with self.lock:
            points = tuple(self.samples)
            now = time.monotonic()
        return estimate(points, now=now, threshold=threshold)


class Circuits:
    """Per-channel upstream health: closed -> open -> half-open.

    It can only refuse, never reroute: while a channel is open the set of
    requests allowed to it is empty, and after the cooldown exactly one probe
    is let through. A success closes it; a failed probe opens it again.
    """

    def __init__(self, failures: int = 3, cooldown_s: float = 30.0):
        self.failures = failures
        self.cooldown_s = float(cooldown_s)
        self._lock = threading.Lock()
        self._rows = {}

    def wait_seconds(self, channel: str) -> int:
        """Read-only check: seconds to wait without claiming a half-open probe."""
        now = time.monotonic()
        with self._lock:
            row = self._rows.get(channel)
            if not row or not row["open_until"]:
                return 0
            if now < row["open_until"]:
                return max(1, int(row["open_until"] - now + 0.999))
            if row["probing"]:
                return max(1, int(row["open_until"] + self.cooldown_s - now + 0.999))
            return 0

    def blocked(self, channel: str, attempt=None) -> int:
        """Seconds to wait, or 0 when a request may run (one probe if half-open)."""
        now = time.monotonic()
        with self._lock:
            row = self._rows.get(channel)
            if not row or not row["open_until"]:
                return 0
            if now < row["open_until"]:
                return max(1, int(row["open_until"] - now + 0.999))
            if row["probing"]:
                return max(1, int(row["open_until"] + self.cooldown_s - now + 0.999))
            row.update(probing=True, probe_attempt=attempt)
            return 0

    def record(self, channel: str, ok: bool, attempt=None, *,
               outcome: Optional[str] = None, status: Optional[int] = None) -> None:
        now = time.monotonic()
        with self._lock:
            row = self._rows.setdefault(
                channel, {"failures": 0, "open_until": 0.0, "probing": False,
                          "probe_attempt": None, "last_outcome": None,
                          "last_status": None})
            if (row["open_until"] and attempt is not None
                    and (not row["probing"] or row["probe_attempt"] != attempt)):
                return
            if outcome:
                row["last_outcome"] = outcome
            if status is not None:
                row["last_status"] = int(status)
            if ok:
                row.update(failures=0, open_until=0.0, probing=False, probe_attempt=None)
                return
            if row["probing"]:
                row.update(open_until=now + self.cooldown_s, probing=False,
                           probe_attempt=None, failures=0)
                return
            if row["open_until"] and now < row["open_until"]:
                return  # already open: one verdict per cooldown
            row["failures"] += 1
            if row["failures"] >= self.failures:
                row.update(open_until=now + self.cooldown_s, failures=0)

    def snapshot(self):
        with self._lock:
            return {name: {"open": bool(row["open_until"]),
                           "failures": row["failures"],
                           "last_outcome": row["last_outcome"],
                           "last_status": row["last_status"]}
                    for name, row in self._rows.items()}

    def cancel_probe(self, channel, attempt):
        """A disconnected caller provides no backend health verdict."""
        with self._lock:
            row = self._rows.get(channel)
            if row and row["probing"] and row["probe_attempt"] == attempt:
                row.update(probing=False, probe_attempt=None)

    def record_loading(self, channel, attempt):
        """Record a neutral loading response without hiding previous failures."""
        with self._lock:
            row = self._rows.setdefault(
                channel, {"failures": 0, "open_until": 0.0, "probing": False,
                          "probe_attempt": None, "last_outcome": None,
                          "last_status": None})
            if (row["open_until"] and
                    (not row["probing"] or row["probe_attempt"] != attempt)):
                return
            row.update(last_outcome="model_loading", last_status=503)
            if row["probing"]:
                row.update(probing=False, probe_attempt=None)


class ChannelLedger:
    """Display-only watt-hours per channel: the arithmetic is P x t, nothing else.

    It never gates anything - the background budget stays in EnergyMeter - but
    it turns the estimated ``draw_w`` into an observable number, so the
    estimates can be calibrated instead of believed.
    """

    def __init__(self):
        self._lock = threading.Lock()
        self._rows = {}

    def charge(self, channel: str, draw_w: float, seconds: float) -> None:
        if seconds <= 0:
            return
        with self._lock:
            row = self._rows.setdefault(
                channel, {"wh": 0.0, "seconds": 0.0, "requests": 0})
            row["requests"] += 1
            row["seconds"] += seconds
            if draw_w > 0:
                row["wh"] += draw_w * seconds / 3600.0

    def snapshot(self):
        with self._lock:
            # Raw numbers: the ledger is arithmetic and a caller may want to
            # prove wh == draw_w * seconds / 3600, which rounding would break.
            return {name: {"wh": row["wh"], "seconds": row["seconds"],
                           "requests": row["requests"]}
                    for name, row in self._rows.items()}


class EnergyMeter:
    """Wh accounting for background traffic: E = sum of P * t, per request,
    reset at the household's midnight. Budget semantics follow codecarbon
    (soft warn, hard stop), the arithmetic follows the SCI spec's E term.
    The gate cannot know a model's duration before it runs, so it charges
    what actually happened and refuses what no longer fits."""

    def __init__(self):
        self._lock = threading.Lock()
        self._day = None
        self._used = 0.0

    def _roll(self):
        today = time.strftime("%Y-%m-%d")
        if today != self._day:
            self._day, self._used = today, 0.0

    def snapshot(self, budget_wh):
        if budget_wh <= 0:
            return None
        with self._lock:
            self._roll()
            return {"budget_wh": round(budget_wh, 4),
                    "used_wh": round(self._used, 4),
                    "remaining_wh": round(budget_wh - self._used, 4)}

    def exhausted(self, budget_wh):
        with self._lock:
            self._roll()
            return self._used >= budget_wh

    def charge(self, wh):
        if wh <= 0:
            return
        with self._lock:
            self._roll()
            self._used += wh


def seconds_to_midnight():
    """Seconds to the next local midnight. Calendar arithmetic, not
    86400-minus: a DST day is 23 or 25 hours long, and a Retry-After that
    sleeps through midnight is a day of budget wasted."""
    now = time.localtime()
    end = time.mktime((now.tm_year, now.tm_mon, now.tm_mday + 1, 0, 0, 0, 0, 0, -1))
    return max(60, int(end - time.time()))


_LOG_LOCK = threading.Lock()


def _log_text(value, limit=512):
    """Keep client-supplied values bounded and on one physical log line."""
    text = str(value)
    if len(text) > limit:
        text = text[:limit] + "..."
    return "".join(ch if ch.isprintable() else "\\u%04x" % ord(ch) for ch in text)


def gate_log(event, **fields):
    """One greppable line per decision, next to the access log on stderr.

    Values are ``key=value``; text with spaces is quoted.  Prompt content
    never goes here - counts, model names, watts and verdicts do.
    """
    parts = []
    for key, value in fields.items():
        if value is None:
            continue
        if key == "grant" and value != "-":
            value = hashlib.sha256(str(value).encode()).hexdigest()[:16]
        if isinstance(value, bool):
            text = "true" if value else "false"
        elif isinstance(value, float):
            text = "%.1f" % value
        else:
            text = _log_text(value)
        if not text or any(ch.isspace() or ch in '="' for ch in text):
            text = '"' + text.replace('"', "'") + '"'
        parts.append("%s=%s" % (key, text))
    with _LOG_LOCK:
        sys.stderr.write("%s %s %s\n" % (
            time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
            event, " ".join(parts)))


def request_id(supplied: str = "") -> str:
    """Correlate a client request with its log lines; never trust the header."""
    value = str(supplied or "").strip()
    if re.fullmatch(r"[A-Za-z0-9._-]{1,64}", value):
        return value
    return "r_" + secrets.token_hex(4)


class Handler(BaseHTTPRequestHandler):
    timeout = CLIENT_SOCKET_TIMEOUT_S
    protocol_version = "HTTP/1.1"
    sampler = None
    settings = None
    reservations = Reservations()
    energy = EnergyMeter()
    circuits = Circuits()
    ledger = ChannelLedger()
    latencies = LatencyTracker()
    warm_probe = WarmProbe()
    active_lock = threading.Lock()
    active_requests = {}
    # How often a request wanted a channel that was cooling down.  A host-side
    # lease reads this to decide whether starting an on-demand unit is useful;
    # it is a demand signal, never a permission.
    wanted = {}

    def log_message(self, fmt, *args):
        sys.stderr.write("%s %s\n" % (self.address_string(), _log_text(fmt % args, 2048)))

    def log_error(self, fmt, *args):
        # BaseHTTPRequestHandler error messages can include the raw request
        # line, including credentials in a query. Keep only the status code.
        value = args[0] if args else ""
        status = str(int(value)) if isinstance(value, int) else str(value)
        if not re.fullmatch(r"[0-9]{3}", status):
            status = "-"
        self.log_message("protocol_error status=%s", status)

    def log_request(self, code="-", size="-"):
        # Queries can contain credentials or user data and are not necessary
        # for the access record. Never log a session grant in the path.
        path = getattr(self, "path", "-").partition("?")[0]
        if path.startswith("/v1/session/"):
            path = "/v1/session/<grant>"
        self.log_message('"%s %s %s" %s %s',
                         _log_text(getattr(self, "command", "-")),
                         _log_text(path).replace('"', "'"), _log_text(self.request_version),
                         str(code), str(size))

    def begin_request(self):
        """Every request gets one id, echoed in the answer and in the log."""
        self.request_id = request_id(self.headers.get("X-Request-ID", ""))
        self.trace_id = sanitize_trace_id(self.headers.get("X-Fluxibri-Trace", ""))

    def send_json(self, status, body, extra_headers=None):
        blob = json.dumps(body).encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(blob)))
        if getattr(self, "request_id", ""):
            self.send_header("X-Fluxibri-Request", self.request_id)
        if getattr(self, "trace_id", None):
            self.send_header("X-Fluxibri-Trace", self.trace_id)
        for key, value in (extra_headers or {}).items():
            self.send_header(key, value)
        self.end_headers()
        self.wfile.write(blob)

    def collect_signals(self):
        if self.settings.mode == "off":
            return PowerReading(Signals(pv_w=10_000, load_w=0), source="development")
        return self.sampler.snapshot()

    @staticmethod
    def path_and_query(path):
        head, sep, query = path.partition("?")
        return head, urllib.parse.parse_qs(query) if sep else {}

    def job_class(self, default="interactive"):
        """X-Job-Class: interactive (default) or background; anything else 400s."""
        raw = self.headers.get("X-Job-Class", default).strip().lower() or default
        if raw not in ("interactive", "background"):
            self.send_json(400, {"error": {
                "type": "job_class", "message":
                    "X-Job-Class must be interactive or background, got %r" % raw}})
            return None
        return raw

    def do_GET(self):
        self.begin_request()
        route, query = self.path_and_query(self.path)
        if self.headers.get("X-Fluxibri-Task") is not None:
            return self.reject_body(400, "X-Fluxibri-Task requires POST chat completions")
        if is_image_path(route):
            return self.send_json(405, {"error": {"type": "bad_request", "message": "use POST"}})
        if route == "/healthz":
            return self.send_json(200, {"status": "ok", "mode": self.settings.mode,
                                        "image": self.settings.channel_for_capability("image") is not None})
        if route == "/network":
            return self.send_json(200, self.settings.network_profile)
        if route == "/power":
            wanted = (query.get("class") or ["interactive"])[0]
            if wanted not in ("interactive", "background"):
                return self.send_json(400, {"error": {
                    "type": "job_class", "message": "class must be interactive or background"}})
            reading = self.collect_signals()
            signals, stale = reading.signals, reading.stale
            decision = decide(signals, self.settings.policy, self.settings.models,
                              job_class=wanted)
            if wanted == "background" and decision.allowed and not stale:
                # The same ledger verdict the proxy applies, so /power never
                # promises a route the budget cannot honour.
                blocked = self.budget_block(self.settings.channels[
                    self.settings.route_for(decision.model)[0]])
                if blocked:
                    decision = _replace(decision, allowed=False, reason=blocked[0],
                                        retry_after_s=blocked[1])
            decision = self.settings.policy.with_signal_freshness(decision, stale=stale)
            threshold = self.settings.policy.solar_floor_w(wanted)
            trend, start_s, len_s = self.sampler.forecast(None if stale else threshold)
            burst_min = self.settings.policy.burst_min_surplus_w
            burst_allowed = (
                True if self.settings.mode == "off"
                else (not stale and bool(decision.allowed)
                      and math.isfinite(burst_min) and burst_min >= 0
                      and surplus_w(signals, self.settings.policy) >= burst_min)
            )
            payload = {
                "mode": self.settings.mode,
                "source": reading.source,
                "signals": signals.to_dict(),
                "decision": decision.__dict__,
                "burst": {
                    "allowed": burst_allowed,
                    "min_surplus_w": float(burst_min),
                },
                "trend": trend,
                "next_window_s": None if decision.allowed else start_s,
                "window_len_s": len_s,
                "affordable_above_w": threshold,
                "energy": self.energy.snapshot(self.settings.policy
                                               .background_energy_budget_wh),
                "age_s": round(reading.age, 1) if reading.age is not None else None,
                "error": reading.error,
            }
            # Baseline voice eligibility without reserving a slot or choosing a speech tier.
            voice_channel = next((c for c in self.settings.channels.values()
                                  if c.capability == "voice"), None)
            if voice_channel is not None and self.settings.voice_model:
                policy = self.settings.policy
                voice = decide_voice(signals, policy, self.settings.voice_model)
                busy, fits, image_busy = self.reservations.voice_status(
                    policy.voice_draw_w, surplus_w(signals, policy), voice_channel.physical_group)
                voice = policy.with_signal_freshness(voice, stale=stale)
                if voice.allowed and (image_busy or not fits):
                    voice = _replace(voice, allowed=False, seconds=0,
                                     reason=VOICE_IMAGE_BUSY if image_busy else VOICE_POWER_BUSY)
                payload["voice"] = {
                    "allowed": voice.allowed, "reason": voice.reason,
                    "code": None if voice.allowed else refusal_code(voice.reason),
                    "seconds": voice.seconds, "surplus_w": voice.surplus_w, "busy": busy,
                    "image_busy": image_busy, "retry_after_s": voice.retry_after_s,
                }
            # Vision has its own forward-pass threshold, independent of the text
            # battery and tariff paths. Publish that verdict so /power never
            # looks like a promise for an image request the gate will refuse.
            if self.settings.vision_model:
                policy = self.settings.policy
                vision = decide_vision(signals, policy, self.settings.vision_model)
                vision = policy.with_signal_freshness(vision, stale=stale)
                payload["vision"] = {
                    "allowed": vision.allowed, "reason": vision.reason,
                    "code": None if vision.allowed else refusal_code(vision.reason),
                    "model": vision.model, "surplus_w": vision.surplus_w,
                    "min_surplus_w": policy.vision_min_surplus_w,
                    "retry_after_s": vision.retry_after_s,
                }
            return self.send_json(200, payload)
        if route == "/channels":
            channels_out = []
            ledger = self.ledger.snapshot()
            circuit_rows = self.circuits.snapshot()
            occupied, voice_busy = self.reservations.snapshot()
            voice_io_group = self.reservations.active_voice_io_group()
            image_busy_groups = self.reservations.image_busy_groups()
            default_channel_name = self.settings.default_channel().name
            for c in self.settings.channels.values():
                # Mirror the models table so callers can see what routes
                # to this channel without guessing the table.
                model_names = sorted(
                    m for m, (chan, _upstream) in self.settings.routes.items()
                    if chan == c.name
                )
                if c.capability in (MODEL3D_TASK, "image"):
                    model_names = sorted(set(model_names) | set(c.models))
                circuit_row = circuit_rows.get(c.name, {})
                circuit_open = self.circuits.wait_seconds(c.name) > 0
                voice_yield = bool(
                    voice_io_group and c.capability == "text" and c.physical_group == voice_io_group
                )
                channels_out.append({
                    "name": c.name, "capability": c.capability,
                    "energy_class": c.energy_class, "base": c.base, "host_group": c.physical_group,
                    "timeout_s": c.timeout, "draw_w": c.draw_w,
                    "io_host_group": c.io_host_group,
                    "default": c.name == default_channel_name,
                    "on_demand": c.on_demand, "text_only": c.text_only,
                    "backend_running": self.warm_probe.running(c),
                    **({"context_window": c.context_window} if c.context_window else {}),
                    **({"family": c.family} if c.family else {}),
                    **({"accelerator": c.accelerator} if c.accelerator else {}),
                    **({"size_class": c.size_class} if c.size_class else {}),
                    "models": model_names, "energy": ledger.get(c.name),
                    "inflight": occupied.get(c.base, 0),
                    "max_inflight": dynamic_max_inflight(
                        self.latencies.latency_ms(c.name),
                        self.settings.max_inflight(c),
                    ) or None,
                    "wanted": self.wanted.get(c.name, 0),
                    "circuit_open": circuit_open,
                    "circuit_failures": circuit_row.get("failures", 0),
                    "last_outcome": circuit_row.get("last_outcome"),
                    "last_status": circuit_row.get("last_status"),
                    "latency_ms": self.latencies.latency_ms(c.name),
                    "voice_yield": voice_yield,
                })
            swarm_members = self.settings.swarm_members()
            swarm_workers = []
            host_ids = {}
            for idx, member in enumerate(swarm_members):
                ch_name, _served = self.settings.route_for(member.model)
                ch = self.settings.channels[ch_name]
                hgroup = ch.physical_group
                hid = host_ids.setdefault(hgroup, len(host_ids))
                base_slots = self.settings.max_inflight(ch)
                circuit_row = circuit_rows.get(ch_name, {})
                observed_down = circuit_row.get("last_outcome") in (
                    "upstream_error", "upstream_truncated")
                swarm_workers.append(Worker(
                    id=idx,
                    host_group=hid,
                    capability_ok=(ch.capability == "text"),
                    online=(self.circuits.wait_seconds(ch.name) == 0
                            and not observed_down),
                    active_slots=occupied.get(ch.base, 0),
                    max_slots=dynamic_max_inflight(
                        self.latencies.latency_ms(ch.name), base_slots),
                    on_demand=ch.on_demand,
                    backend_running=(not ch.on_demand) or self.warm_probe.running(ch),
                    host_image_busy=(hgroup in image_busy_groups),
                    host_voice_yield=bool(voice_io_group and hgroup == voice_io_group),
                ))
            aliases = [SWARM_ROUTE] + sorted(
                name for name in self.settings.model_aliases if name != SWARM_ROUTE
            )
            with self.active_lock:
                now_m = time.monotonic()
                active_out = [
                    {
                        "id": entry["id"],
                        "requested": entry["requested"],
                        "channel": entry["channel"],
                        "model": entry["model"],
                        "pool": entry["pool"],
                        "required_tier": entry["required_tier"],
                        "warm": entry["warm"],
                        "phase": entry["phase"],
                        "elapsed_ms": max(0, int((now_m - entry["started"]) * 1000)),
                        "rejected": list(entry["rejected"]),
                        **({"surplus_w": entry["surplus_w"]} if entry.get("surplus_w") is not None else {}),
                    }
                    for entry in sorted(self.active_requests.values(), key=lambda e: e["started"])
                ]
            return self.send_json(200, {
                "channels": channels_out,
                "active": active_out,
                "voice_busy": voice_busy,
                "energy": ledger,
                "aliases": aliases,
                "swarm": {
                    "route": SWARM_ROUTE,
                    "nodes": len(swarm_workers),
                    "online_nodes": sum(
                        1 for w in swarm_workers
                        if w.online and not w.host_image_busy and not w.host_voice_yield
                    ),
                    "resident_slots": sum(
                        worker_free_slots(w, include_on_demand=False) for w in swarm_workers
                    ),
                    "total_slots": sum(
                        worker_free_slots(w, include_on_demand=True) for w in swarm_workers
                    ),
                    "auto_workers": auto_concurrency(swarm_workers, 16, include_on_demand=True),
                    "members": [m.model for m in swarm_members],
                },
            })
        if route.startswith("/v1/session/"):
            grant = self.reservations.voice_grant(route.rsplit("/", 1)[1])
            if grant is None:
                return self.send_json(410, {"error": {"type": "grant",
                                                      "message": "no such grant or expired"}})
            return self.send_json(200, {"alive": True, "capability": "voice",
                                        "model": grant.model, "seconds_left": grant.seconds_left,
                                        "tts_tier": grant.tts_tier})
        received = self.read_body()
        if received is not None:
            self.proxy(*received, gated=False)

    def do_POST(self):
        self.begin_request()
        path = self.path_and_query(self.path)[0]
        if not is_supported_post_path(path):
            received = self.read_body()
            if received is None:
                return
            return self.send_json(
                404,
                {"error": {
                    "type": "unsupported_endpoint",
                    "code": "unsupported_endpoint",
                    "message": UNSUPPORTED_ENDPOINT_MESSAGE,
                }},
                {
                    "X-Fluxibri-Error-Type": "unsupported_endpoint",
                    "X-Fluxibri-Error-Code": "unsupported_endpoint",
                },
            )
        task = self.headers.get("X-Fluxibri-Task")
        if task is not None and path != CHAT_COMPLETIONS_PATH:
            return self.reject_body(400, "X-Fluxibri-Task requires POST chat completions")
        if task == MODEL3D_TASK and self.client_address[0] not in ("127.0.0.1", "::1"):
            return self.reject_body(403, "model3d requests require a local client")
        if is_image_path(path) and self.client_address[0] not in ("127.0.0.1", "::1"):
            return self.reject_body(403, "image requests require a local client")
        received = self.read_body()
        if received is None:
            return
        body, payload = received
        if is_image_path(path) and not isinstance(payload, dict):
            return self.reject_body(400, "image requests require a JSON object")
        if task == MODEL3D_TASK and not isinstance(payload, dict):
            return self.reject_body(400, "model3d requests require a JSON object")
        if path == "/v1/session":
            return self.session_start(payload)
        if path == "/v1/session/renew":
            return self.session_renew(payload)
        if path == "/v1/session/end":
            return self.session_end(payload)
        self.proxy(body, payload, gated=True)

    def bypassed(self):
        token = self.settings.bypass
        supplied = self.headers.get("X-Power-Bypass", "")
        return bool(token) and hmac.compare_digest(supplied.encode(), token.encode())

    def refuse(self, decision, error):
        # "power" is the gate saying not now; "power_budget" stays reserved
        # for the ledger's spent-for-today verdict, so clients can tell a
        # dark hour from a full day. The code is the stable machine-readable
        # reason (insufficient_surplus, background_wait, stale_signal).
        code = refusal_code(decision.reason)
        return self.send_json(503, {
            "error": {"type": "power", "code": code,
                      "message": decision.reason,
                      "retry_after_s": decision.retry_after_s},
            "power": {**decision.__dict__, "code": code, "error": error},
        }, {"Retry-After": str(decision.retry_after_s),
            "X-Fluxibri-Error-Type": "power",
            "X-Fluxibri-Error-Code": code})

    def read_body(self):
        lengths = self.headers.get_all("Content-Length", ["0"])
        if self.headers.get("Transfer-Encoding") is not None or len(lengths) != 1:
            return self.reject_body(400, "send a single Content-Length without Transfer-Encoding")
        try:
            length = int(lengths[0])
        except ValueError:
            length = -1
        if length < 0:
            return self.reject_body(400, "invalid Content-Length")
        if length > MAX_REQUEST_BODY_BYTES:
            return self.reject_body(413, "request body exceeds 32 MiB")
        try:
            body = self.rfile.read(length) if length else b""
        except socket.timeout:
            return self.reject_body(408, "request body read timed out")
        if len(body) != length:
            return self.reject_body(400, "incomplete request body")
        try:
            payload = json.loads(body.decode("utf-8")) if body else None
        except ValueError:
            payload = None
        return body, payload

    def reject_body(self, status, message):
        self.close_connection = True
        self.send_json(status, {"error": {"type": "request_body", "message": message}},
                       {"Connection": "close"})

    def session_start(self, payload):
        request = payload if isinstance(payload, dict) else {}
        capability = request.get("capability", "voice")
        if capability != "voice":
            gate_log("gate.session", id=self.request_id, action="start",
                     capability=capability, allowed=False,
                     reason="only voice needs a session")
            return self.send_json(400, {"error": {
                "type": "session", "message":
                    "only voice needs a session; %s is gated per request" % capability}})
        adaptive_tts = request.get("adaptive_tts", False)
        if type(adaptive_tts) is not bool:
            return self.send_json(400, {"error": {
                "type": "session", "message": "adaptive_tts must be a boolean"}})
        channel = self.settings.channel_for_capability("voice")
        if channel is None or not self.settings.voice_model:
            gate_log("gate.session", id=self.request_id, action="start",
                     capability="voice", allowed=False,
                     reason="no voice channel configured", retry_after_s=3600)
            return self.send_json(503, {
                "error": {"type": "session", "message": "no voice channel configured"},
            }, {"Retry-After": "3600"})
        decision = None
        available = None
        policy = self.settings.policy
        if not self.bypassed():
            reading = self.collect_signals()
            signals, stale = reading.signals, reading.stale
            decision = decide_voice(signals, policy, self.settings.voice_model)
            decision = policy.with_signal_freshness(decision, stale=stale)
            if not decision.allowed:
                gate_log("gate.session", id=self.request_id, action="start",
                         capability="voice", channel=channel.name,
                         model=self.settings.voice_model, allowed=False,
                         surplus_w=decision.surplus_w,
                         reason=decision.reason,
                         retry_after_s=decision.retry_after_s)
                return self.refuse(decision, reading.error)
            seconds = decision.seconds
            available = surplus_w(signals, policy)
        else:
            seconds = int(policy.voice_max_minutes * 60)
        grant, blocked = self.reservations.start_voice(
            self.settings.voice_model, seconds, policy, available, channel.physical_group,
            adaptive_tts=adaptive_tts, io_host_group=channel.io_host_group)
        if blocked in ("power", "image"):
            reason = VOICE_IMAGE_BUSY if blocked == "image" else VOICE_POWER_BUSY
            gate_log("gate.session", id=self.request_id, action="start",
                     capability="voice", channel=channel.name,
                     model=self.settings.voice_model, allowed=False,
                     surplus_w=decision.surplus_w if decision else None, reason=reason, retry_after_s=5)
            return self.send_json(503, {"error": {
                "type": "power_busy", "message": reason,
            }}, {"Retry-After": "5", "X-Fluxibri-Error-Type": "power_busy"})
        if blocked == "busy":
            gate_log("gate.session", id=self.request_id, action="start",
                     capability="voice", channel=channel.name,
                     model=self.settings.voice_model, allowed=False,
                     reason="one voice session at a time", retry_after_s=30)
            return self.send_json(429, {"error": {
                "type": "session", "message": "one voice session at a time; end the other first",
            }}, {"Retry-After": "30"})
        gate_log("gate.session", id=self.request_id, action="start",
                 capability="voice", grant=grant.id, channel=channel.name,
                 model=self.settings.voice_model, allowed=True, seconds=seconds,
                 surplus_w=decision.surplus_w if decision else None,
                 reason=decision.reason if decision else "gating bypassed",
                 bypass=decision is None or self.settings.mode == "off",
                 tts_tier=grant.tts_tier, draw_w=grant.draw_w)
        return self.send_json(200, {
            "ok": True, "grant_id": grant.id, "capability": "voice",
            "model": self.settings.voice_model, "base_url": channel.base,
            "session_base": channel.session_base or channel.base,
            "seconds_left": grant.seconds_left, "tts_tier": grant.tts_tier,
        })

    def expired_session(self, grant_id):
        gate_log("gate.session", id=self.request_id, action="renew",
                 grant=grant_id or "-", allowed=False,
                 reason="grant expired or unknown", retry_after_s=30)
        return self.send_json(410, {"error": {
            "type": "session", "message": "grant expired or unknown; the voice "
                "session must end with a spoken goodbye, then ask again"}})

    def session_renew(self, payload):
        grant_id = (payload or {}).get("grant_id", "") if isinstance(payload, dict) else ""
        grant = self.reservations.voice_grant(grant_id)
        if grant is None:
            return self.expired_session(grant_id)
        policy = self.settings.policy
        bypass = self.bypassed()
        if bypass:
            grant, _ = self.reservations.renew_voice(
                grant_id, int(policy.voice_max_minutes * 60), policy, None)
        else:
            reading = self.collect_signals()
            signals, stale = reading.signals, reading.stale
            decision = decide_voice(signals, policy, grant.model)
            decision = policy.with_signal_freshness(decision, stale=stale)
            if not decision.allowed:
                self.reservations.end_voice(grant_id)
                return self.revoked_session(grant_id, decision, reading.error)
            grant, blocked = self.reservations.renew_voice(
                grant_id, decision.seconds, policy, surplus_w(signals, policy))
            if blocked == "power":
                decision = _replace(decision, allowed=False, tier="idle", seconds=0,
                                    reason=VOICE_POWER_BUSY, retry_after_s=5)
                return self.revoked_session(grant_id, decision, reading.error)
        if grant is None:
            return self.expired_session(grant_id)
        left = grant.seconds_left
        gate_log("gate.session", id=self.request_id, action="renew",
                 grant=grant_id, allowed=True, seconds_left=left,
                 bypass=bypass or self.settings.mode == "off",
                 tts_tier=grant.tts_tier, draw_w=grant.draw_w)
        return self.send_json(200, {"ok": True, "seconds_left": left, "tts_tier": grant.tts_tier})

    def revoked_session(self, grant_id, decision, error):
        reason = "revoked: " + decision.reason
        gate_log("gate.session", id=self.request_id, action="renew",
                 grant=grant_id, allowed=False, surplus_w=decision.surplus_w,
                 reason=reason, retry_after_s=decision.retry_after_s)
        return self.send_json(410, {
            "error": {"type": "session", "message": reason},
            "power": {**decision.__dict__, "error": error},
        })

    def session_end(self, payload):
        grant_id = (payload or {}).get("grant_id", "") if isinstance(payload, dict) else ""
        released = self.reservations.end_voice(grant_id)
        gate_log("gate.session", id=self.request_id, action="end",
                 grant=grant_id or "-", released=bool(released))
        return self.send_json(200, {"ok": True, "released": released})

    def budget_block(self, channel):
        """The ledger's refusal for background traffic, or None. One
        implementation behind /power and the proxy, so a promise and a
        delivery can never drift. A channel without draw_w is refused,
        not guessed: unknown energy is not zero energy."""
        budget = self.settings.policy.background_energy_budget_wh
        if budget <= 0:
            return None
        if channel is None or channel.draw_w <= 0:
            name = channel.name if channel else "(none)"
            return ("channel %r has no measured draw_w: its energy cannot "
                    "be accounted for" % name, 3600)
        if self.energy.exhausted(budget):
            return ("background energy budget spent for today", seconds_to_midnight())
        return None

    def _log_route(self, route, job_class, metered, payload=None, **extra):
        fields = route.log_fields()
        fields.update(
            id=self.request_id, job_class=job_class, bypass=not metered, mode=self.settings.mode,
            image_parts=image_parts(payload) or None)
        if isinstance(payload, dict):
            messages, tools = payload.get("messages"), payload.get("tools")
            fields.update(
                max_tokens=payload.get("max_tokens"),
                messages=len(messages) if isinstance(messages, list) else None,
                tools=len(tools) if isinstance(tools, list) else None,
                stream=bool(payload.get("stream")))
        gate_log("gate.request", **fields, **extra)

    def proxy(self, body, payload, *, gated, context_tried=(), context_fitted=False):
        job_class = self.job_class() if gated else "interactive"
        if job_class is None:
            return  # job_class() already answered 400
        path = self.path_and_query(self.path)[0]
        task = self.headers.get("X-Fluxibri-Task")
        if gated and path == CHAT_COMPLETIONS_PATH and not context_tried:
            if task is not None and task != MODEL3D_TASK:
                return self.send_json(400, {"error": {
                    "type": "bad_request",
                    "message": "X-Fluxibri-Task is only supported for model3d chat completions"}})
            validated, bad_message = validate_chat_completions_body(body)
            if bad_message is not None:
                return self.send_json(400, {"error": {
                    "type": "bad_request",
                    "message": bad_message}})
            payload = validated
        metered = gated and (is_image_path(path) or task == MODEL3D_TASK or not self.bypassed())
        # A retry starts with a fresh energy verdict, then reserves a peer.
        signals, stale, error = None, False, ""
        if metered:
            reading = self.collect_signals()
            signals, stale, error = reading.signals, reading.stale, reading.error
        route = select_route(payload=payload, job_class=job_class,
                             metered=metered, settings=self.settings,
                             signals=signals, stale=stale, error=error,
                             path=path, task=task,
                             required_tier=self.headers.get(
                                 "X-Required-Tier", ""))
        if route.status >= 400:
            if gated:
                self._log_route(route, job_class, metered)
            if route.refused:
                return self.refuse(route.decision, error)
            extra = ({"Retry-After": str(route.retry_after_s)}
                     if route.retry_after_s and route.status == 503 else None)
            return self.send_json(route.status, {"error": {
                "type": route.error_type,
                "message": route.error_message}}, extra)
        if not gated:
            if (path == "/v1/models" and route.channel.on_demand
                    and not self.warm_probe.running(route.channel)):
                resp_headers, data = augment_models_list(
                    self.settings,
                    [("Content-Type", "application/json")],
                    b'{"object":"list","data":[]}',
                )
                return self.emit(200, resp_headers, data,
                                 {"X-Fluxibri-Request": self.request_id})
            status, resp_headers, data = self.forward(body, route.channel)
            if path == "/v1/models" and status == 200:
                resp_headers, data = augment_models_list(self.settings, resp_headers, data)
            return self.emit(status, resp_headers, data,
                             {"X-Fluxibri-Request": self.request_id})

        budget_wh = self.settings.policy.background_energy_budget_wh
        if metered and job_class == "background" and budget_wh:
            # Pool peers have known draw inside the primary's envelope. The
            # energy ledger is checked before reserving a half-open probe.
            blocked = self.budget_block(route.channel)
            if blocked:
                reason, retry = blocked
                denied = _replace(route, status=503, error_type="power_budget",
                                  error_message=reason, retry_after_s=retry)
                self._log_route(denied, job_class, metered)
                return self.send_json(503, {"error": {
                    "type": "power_budget", "message": reason,
                    "budget_wh": budget_wh}}, {"Retry-After": str(retry)})

        candidates = pool_routes(route, payload, self.settings, path)
        has_strictly_wider = False
        if context_tried and context_fitted:
            candidates = [context_tried[0][0]]
        elif context_tried and not context_fitted:
            tried_bases = {previous.channel.base for previous, _ in context_tried}
            max_tried_window = max(previous.channel.context_window for previous, _ in context_tried)
            last_details = (context_tried[-1][1][3]
                            if len(context_tried[-1][1]) > 3 and isinstance(context_tried[-1][1][3], dict)
                            else {})
            reserved_tokens = last_details.get("answer_tokens") or 0
            untried = [
                candidate for candidate in candidates
                if candidate.channel.context_window
                and candidate.channel.base not in tried_bases
                and (candidate.channel.context_window - candidate.channel.context_margin_tokens) > reserved_tokens
            ]
            wider = [candidate for candidate in untried
                     if candidate.channel.context_window > max_tried_window]
            has_strictly_wider = bool(wider)
            candidates = wider or untried
            if not candidates:
                # No untried worker can take the whole grant. Serve the request
                # on the counted worker with the widest window that still has
                # room (tie-breaking in acquisition order) instead of refusing
                # what it can answer.
                best = self._best_fitted_candidate(context_tried)
                if best is None:
                    return self.context_refusal(context_tried[-1][1])
                best_route, _, best_room = best
                if isinstance(payload, dict):
                    payload = dict(payload)
                    fit_completion(payload, best_room, best_room)
                candidates = [best_route]
                context_fitted = True
        available = surplus_w(signals, self.settings.policy) if metered else None
        # A battery or tariff grant can pay for one small request. It cannot
        # extend that grant to concurrent work on additional workers.
        single = (metered and route.decision.tier == "small"
                  and available < self.settings.policy.small_threshold_w)
        started = time.monotonic()
        # Read-only health probes for on-demand candidates; they never wake a
        # sleeping worker. The reservation then sees the warm/cold state.
        warm = None
        if any(candidate.channel.on_demand for candidate in candidates):
            warm = {
                candidate.channel.base: self.warm_probe.running(candidate.channel)
                for candidate in candidates if candidate.channel.on_demand
            }
        # An alias is a list of workers of different strength: the first free
        # one answers. A tier pool is a group of the same kind: the least
        # loaded one answers.
        ordered = route.pool in self.settings.model_aliases
        chosen, blocked = self.reservations.acquire(
            candidates, self.settings, self.circuits, available_w=available, single=single,
            attempt=started, ordered=ordered, latencies=self.latencies, warm=warm)
        if blocked:
            if context_tried:
                if not context_fitted and not has_strictly_wider:
                    best = self._best_fitted_candidate(context_tried)
                    if best is not None:
                        best_route, best_refusal, best_room = best
                        fitted_payload = dict(payload) if isinstance(payload, dict) else payload
                        if isinstance(fitted_payload, dict):
                            fit_completion(fitted_payload, best_room, best_room)
                        return self.proxy(
                            body, fitted_payload, gated=gated,
                            context_tried=((best_route, best_refusal),),
                            context_fitted=True,
                        )
                return self.context_refusal(context_tried[-1][1])
            kind, wait = blocked
            channel = route.channel.name
            if kind == "circuit":
                self.wanted[channel] = self.wanted.get(channel, 0) + 1
                status, error_type = 503, "upstream"
                reason = "channel %r is cooling down after upstream errors" % channel
            elif kind == "busy":
                status, error_type = 429, "capacity"
                reason = "all eligible model slots are busy"
            else:
                status, error_type = 503, "power_busy"
                reason = "not enough surplus for this model alongside active work"
            denied = _replace(route, status=status, error_type=error_type,
                              error_message=reason, retry_after_s=wait,
                              candidate_count=len(candidates),
                              rejected=tuple(candidate.channel.name
                                             for candidate in candidates),
                              warm=None)
            self._log_route(denied, job_class, metered,
                            circuit="open" if kind == "circuit" else None)
            return self.send_json(status, {"error": {
                "type": error_type, "message": reason}},
                {"Retry-After": str(wait), "X-Fluxibri-Error-Type": error_type})
        try:
            if chosen is not None:
                log_route = _replace(
                    chosen,
                    candidate_count=len(candidates),
                    rejected=tuple(
                        candidate.channel.name
                        for candidate in candidates
                        if candidate.channel.name != chosen.channel.name
                    ),
                    warm=((not chosen.channel.on_demand)
                          or bool(warm and warm.get(chosen.channel.base))),
                    score=self.reservations.last_score(chosen.channel),
                )
            else:
                log_route = _replace(
                    route,
                    candidate_count=len(candidates),
                    rejected=tuple(candidate.channel.name for candidate in candidates),
                    warm=None,
                )
            if chosen is not None:
                is_warm = bool(log_route.warm) if log_route.warm is not None else True
                with self.active_lock:
                    self.active_requests[self.request_id] = {
                        "id": self.request_id,
                        "requested": log_route.requested,
                        "channel": chosen.channel.name,
                        "model": log_route.served_model,
                        "pool": log_route.pool,
                        "required_tier": log_route.required_tier,
                        "warm": is_warm,
                        "phase": "generating" if is_warm else "waking",
                        "started": started,
                        "surplus_w": log_route.decision.surplus_w if log_route.decision is not None else None,
                        "rejected": tuple(log_route.rejected or ()),
                    }
            rejection = self.forward_admitted(body, payload, log_route, job_class, metered, started)
        finally:
            with self.active_lock:
                self.active_requests.pop(self.request_id, None)
            if chosen is not None:
                self.reservations.release(chosen.channel)
        if rejection:
            if not context_fitted and rejection[1] == "context_window":
                tried = context_tried + ((chosen, rejection),)
                return self.proxy(body, payload, gated=gated, context_tried=tried)
            return self.context_refusal(rejection)

    def _best_fitted_candidate(self, context_tried):
        best = None
        for previous, refusal in context_tried:
            room = self.room_left(previous, refusal)
            if room is None:
                continue
            key = previous.channel.context_window
            if best is None or key > best[0]:
                best = (key, previous, refusal, room)
        return None if best is None else best[1:]

    def room_left(self, previous, refusal):
        """How many answer tokens the counted worker still has room for."""
        details = refusal[3] if len(refusal) > 3 and isinstance(refusal[3], dict) else {}
        prompt = details.get("input_tokens")
        if type(prompt) is not int:
            return None
        channel = previous.channel
        room = channel.context_window - prompt - channel.context_margin_tokens
        return room if room >= 1 else None

    def context_refusal(self, rejection):
        status, kind, message, details, headers = rejection
        return self.send_json(status, {"error": {"type": kind, "message": message, **details}},
                              {**headers, "X-Fluxibri-Error-Type": kind})

    def forward_admitted(self, body, payload, route, job_class, metered, started):
        channel, routed = route.channel, route.served_model
        headers = {}
        decision = route.decision
        if decision is not None:
            headers["X-Power-Tier"] = decision.tier
            headers["X-Power-Surplus-W"] = str(int(decision.surplus_w))
            headers["X-Power-Model"] = decision.model
            headers["X-Power-Job-Class"] = job_class
            # The grant itself, not only the tier name: a client sizes its
            # request (tool rounds) by it once per turn.
            headers["X-Power-Tokens"] = str(decision.max_tokens)
        elif route.pool:
            headers["X-Power-Model"] = routed
        headers["X-Fluxibri-Request"] = self.request_id
        if getattr(self, "trace_id", None):
            headers["X-Fluxibri-Trace"] = self.trace_id
        headers["X-Fluxibri-Channel"] = channel.name
        if route.warm is not None:
            headers["X-Fluxibri-Warm"] = "true" if route.warm else "false"
        if (metered and job_class == "background"
                and self.settings.policy.background_energy_budget_wh > 0):
            headers["X-Power-Wh-Remaining"] = str(self.energy.snapshot(
                self.settings.policy.background_energy_budget_wh)["remaining_wh"])
        if isinstance(payload, dict):
            payload = route.upstream_payload(payload)
            counted = channel.context_window and self.path_and_query(self.path)[0] == CHAT_COMPLETIONS_PATH
            if counted:
                error, granted = self.check_context(payload, channel)
                if error:
                    status, kind, message, details = error[:4]
                    error_headers = error[4] if len(error) > 4 else {}
                    headers.update(error_headers)
                    log_details = {key: value for key, value in details.items()
                                   if key not in ("channel", "retry_after_s")}
                    self._log_route(_replace(
                        route, status=status, error_type=kind, error_message=message,
                        retry_after_s=details.get("retry_after_s", route.retry_after_s),
                    ), job_class, metered, payload=payload, **log_details)
                    self.finish_forward(channel, metered, job_class, started, status, False, kind)
                    return (status, kind, message, details, headers)
            if counted and decision is not None:
                # The worker was counted, so the gate knows the allowance it
                # really gets: the policy grant, the caller's cap and the
                # worker's window had their say. Report that number.
                effective = payload.get("max_tokens")
                if type(effective) is int:
                    headers["X-Power-Tokens"] = str(effective)
            body = json.dumps(payload).encode("utf-8")
        self._log_route(route, job_class, metered, payload=payload)
        if (isinstance(payload, dict) and payload.get("stream") is True
                and self.path.startswith("/v1/chat")):
            # the answer flows as SSE; tier headers still travel, refusals
            # never got here (they are answered above, before any byte)
            return self.forward_stream(body, channel, headers, metered, job_class, started)
        status, resp_headers, data = self.forward(body, channel)
        with self.active_lock:
            entry = self.active_requests.get(self.request_id)
            if entry is not None:
                entry["phase"] = "generating"
        outcome = self.response_outcome(status, data)
        prompt_tokens, completion_tokens = (
            extract_json_usage(data) if 200 <= status < 300 else (None, None)
        )
        self.finish_forward(channel, metered, job_class, started, status, False, outcome,
                            prompt_tokens=prompt_tokens, completion_tokens=completion_tokens)
        return self.emit(status, resp_headers, data, headers)

    def check_context(self, payload, channel):
        """Check the selected worker under the same reservation as generation.

        Returns the refusal and the granted allowance, or ``(None, None)``
        when the worker was not asked to count.
        """
        request = count_request(channel.context_counter, payload)
        if request is None:
            return None, None
        reserved = reserve_completion(payload, self.settings.policy.large_max_tokens)
        path, count_payload = request
        body = json.dumps(count_payload).encode("utf-8")
        timeout = min(channel.timeout, float(getattr(
            self.settings, "context_count_timeout_s", CONTEXT_COUNT_TIMEOUT_S)))
        try:
            opener = urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirects())
            request = self.build_request(body, channel, path=path)
            with opener.open(request, timeout=timeout) as response:
                raw = response.read(MAX_COUNT_REPLY_BYTES + 1)
            value = json.loads(raw) if len(raw) <= MAX_COUNT_REPLY_BYTES else None
            prompt = value.get("input_tokens") if isinstance(value, dict) else None
            if type(prompt) is not int or prompt < 1:
                raise ValueError("invalid input token count")
        except (OSError, http.client.HTTPException, ValueError) as error:
            if isinstance(error, urllib.error.HTTPError):
                error.close()
            if channel.on_demand and _is_timeout_error(error):
                retry = MODEL_LOADING_RETRY_S
                return ((503, "model_loading",
                         "The selected on-demand worker is loading its model; "
                         "the request was not sent yet. Retry after the delay.",
                         {"code": "model_loading", "loading": True,
                          "retry_after_s": retry, "channel": channel.name,
                          "timeout_s": timeout},
                         {"Retry-After": str(retry),
                          "X-Fluxibri-Error-Code": "model_loading"}), None)
            message = ("The selected on-demand worker could not start or verify its "
                       "input token count; the request was not sent."
                       if channel.on_demand else
                       "The selected worker could not verify its input token count; "
                       "the request was not sent.")
            return ((503, "context_unavailable", message,
                     {"code": "context_unavailable", "channel": channel.name},
                     {"Retry-After": str(MODEL_LOADING_RETRY_S),
                      "X-Fluxibri-Error-Code": "context_unavailable"}), None)
        margin = channel.context_margin_tokens
        # The window decides how much answer the worker can still hold. The
        # policy budget is a ceiling, not a demand: a worker with a small
        # window cannot take the whole grant. The refusal lets the caller
        # try a wider worker first; if there is none, the request is served
        # with the room that is left (see proxy).
        room = channel.context_window - prompt - margin
        if room < 1:
            return ((413, "context_window", "The prompt and answer allowance exceed the worker's context window.",
                     {"input_tokens": prompt, "answer_tokens": 0,
                      "context_window": channel.context_window,
                      **({"context_margin_tokens": margin} if margin else {})}), None)
        if reserved > room:
            return ((413, "context_window", "The prompt and answer allowance exceed the worker's context window.",
                     {"input_tokens": prompt, "answer_tokens": reserved,
                      "context_window": channel.context_window,
                      **({"context_margin_tokens": margin} if margin else {})}), None)
        return None, None

    def finish_forward(self, channel, metered, job_class, started, status, streaming,
                       outcome, first_data_ms=None, prompt_tokens=None,
                       completion_tokens=None):
        seconds = time.monotonic() - started
        if outcome == "model_loading":
            self.circuits.record_loading(channel.name, started)
        elif outcome in ("client_closed", "context_unavailable"):
            self.circuits.cancel_probe(channel.name, started)
        else:
            self.circuits.record(channel.name,
                                 ok=outcome in ("complete", "context_window", "client_error"),
                                 attempt=started, outcome=outcome, status=status)
            if outcome == "complete":
                self.latencies.record(channel.name, seconds)
        if metered:
            self.ledger.charge(channel.name, channel.draw_w, seconds)
            if job_class == "background":
                self.energy.charge(channel.draw_w * seconds / 3600.0)
        gate_log("gate.forward", id=self.request_id,
                 trace_id=effective_trace_id(getattr(self, "trace_id", None), self.request_id),
                 channel=channel.name,
                 status=status, stream=streaming, outcome=outcome,
                 first_data_ms=first_data_ms, duration_ms=round(seconds * 1000),
                 prompt_tokens=prompt_tokens, completion_tokens=completion_tokens)

    def route(self, model):
        channel_name, upstream_model = self.settings.route_for(model)
        return self.settings.channels[channel_name], upstream_model

    def build_request(self, body, channel, *, path=None):
        url = upstream_url(channel.base, path or self.path)
        request = urllib.request.Request(url, data=body or None, method=self.command)
        sent = set()
        for key, value in self.headers.items():
            if key.lower() in ("host", "content-length", "connection",
                               "x-required-tier", "x-power-bypass", "x-fluxibri-task",
                               "x-request-id", "x-fluxibri-request", "x-fluxibri-trace"):
                continue
            sent.add(key.lower())
            request.add_header(key, value)
        # A keyed upstream gets its header from the channel when the caller
        # does not supply one. The gate never returns the configured key.
        for key, value in (channel.headers or {}).items():
            if key.lower() not in sent and key.lower() not in (
                    "x-request-id", "x-fluxibri-request", "x-fluxibri-trace"):
                request.add_header(key, value)
        # The gate's validated correlation ID owns both headers across every
        # attempt, regardless of caller or configured upstream header values.
        request.add_header("X-Request-ID", self.request_id)
        request.add_header("X-Fluxibri-Request", self.request_id)
        if getattr(self, "trace_id", None):
            request.add_header("X-Fluxibri-Trace", self.trace_id)
        return request

    @staticmethod
    def is_model_loading(status, data):
        if status != 503 or len(data) > 65536:
            return False
        try:
            payload = json.loads(data)
            detail = payload.get("detail") if isinstance(payload, dict) else None
            return isinstance(detail, dict) and detail.get("code") == "model_loading"
        except (ValueError, UnicodeDecodeError):
            return False

    @classmethod
    def response_outcome(cls, status, data):
        if cls.is_model_loading(status, data):
            return "model_loading"
        if 200 <= status < 300:
            return "complete"
        if status >= 500:
            return "upstream_error"
        return "client_error"

    def emit(self, status, resp_headers, data, extra_headers):
        """One buffered answer to the client — the shape the streaming path
        falls back to when the upstream errored before any event."""
        # Some workers signal a cold model in a FastAPI-style JSON detail.
        # Expose that exact state in a header too, without treating arbitrary
        # 503s or failed starts as a model that is still loading.
        extra_headers = dict(extra_headers)
        if getattr(self, "trace_id", None) and not any(
                key.lower() == "x-fluxibri-trace" for key in extra_headers):
            extra_headers["X-Fluxibri-Trace"] = self.trace_id
        if self.is_model_loading(status, data):
            extra_headers["X-Fluxibri-Error-Code"] = "model_loading"
        self.send_response(status)
        overridden = {key.lower() for key in extra_headers}
        for key, value in resp_headers:
            if key.lower() in overridden or key.lower() in (
                    "transfer-encoding", "connection", "content-length", "x-fluxibri-trace"):
                continue
            self.send_header(key, value)
        for key, value in extra_headers.items():
            self.send_header(key, value)
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def forward_stream(self, body, channel, extra_headers, metered, job_class, started):
        """Forward immediately and distinguish a completed stream from a dropped one."""
        try:
            response = self.open_upstream(body, channel)
        except (OSError, http.client.HTTPException) as exc:
            self.finish_forward(channel, metered, job_class, started, 502, False, "upstream_error")
            return self.emit(502, [("Content-Type", "application/json")],
                             self.upstream_error(channel, str(exc)), extra_headers)
        with self.active_lock:
            entry = self.active_requests.get(self.request_id)
            if entry is not None:
                entry["phase"] = "generating"
        if response.headers.get_content_type() != "text/event-stream" or response.status >= 400:
            status, headers, data = self.read_upstream(response, channel)
            outcome = self.response_outcome(status, data)
            prompt_tokens, completion_tokens = (
                extract_json_usage(data) if 200 <= status < 300 else (None, None)
            )
            self.finish_forward(channel, metered, job_class, started, status, False, outcome,
                                prompt_tokens=prompt_tokens, completion_tokens=completion_tokens)
            return self.emit(status, headers, data, extra_headers)

        outcome, first_data_ms, done = None, None, False
        inspector = SseInspector()
        try:
            self.send_response(response.status)
            self.send_header("Content-Type", "text/event-stream")
            self.send_header("Cache-Control", "no-cache")
            self.send_header("Connection", "close")
            self.close_connection = True
            for key, value in extra_headers.items():
                self.send_header(key, value)
            self.end_headers()
            while True:
                try:
                    line = response.readline()
                except (OSError, http.client.HTTPException):
                    outcome = "upstream_error"
                    break
                if not line:
                    outcome = "upstream_truncated"
                    break
                inspector.feed(line)
                stripped = line.strip()
                if stripped.startswith(b"data:"):
                    data = stripped[5:].strip()
                    if data == b"[DONE]":
                        done = True
                    elif data and first_data_ms is None:
                        first_data_ms = round((time.monotonic() - started) * 1000)
                self.wfile.write(line)
                self.wfile.flush()
                if done and not stripped:
                    outcome = "complete"
                    break
            if outcome in ("upstream_error", "upstream_truncated"):
                message = self.upstream_error(channel, "stream ended before its completion marker")
                self.wfile.write(b"\n\nevent: error\ndata: " + message + b"\n\n")
                self.wfile.flush()
        except OSError:
            outcome = outcome or "client_closed"
        finally:
            response.close()
            inspector.finish()
            prompt_tokens, completion_tokens = inspector.usage
            self.finish_forward(channel, metered, job_class, started, response.status,
                                True, outcome, first_data_ms=first_data_ms,
                                prompt_tokens=prompt_tokens,
                                completion_tokens=completion_tokens)

    @staticmethod
    def upstream_error(channel, detail):
        return json.dumps({"error": {"type": "upstream",
                                     "message": "%s: %s" % (channel.name, detail)}}).encode()

    def open_upstream(self, body, channel):
        try:
            if channel.capability in ("image", MODEL3D_TASK):
                opener = urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirects())
                return opener.open(self.build_request(body, channel), timeout=channel.timeout)
            return config.network.open_endpoint(self.build_request(body, channel), timeout=channel.timeout)
        except urllib.error.HTTPError as error:
            if (channel.capability == MODEL3D_TASK or config.network.is_tailnet(channel.base)) and 300 <= error.code < 400:
                error.close()
                raise OSError("the worker returned a redirect") from error
            return error

    def read_upstream(self, response, channel):
        with response:
            try:
                data = response.read(MAX_UPSTREAM_BODY_BYTES + 1)
                if len(data) > MAX_UPSTREAM_BODY_BYTES:
                    return 502, [("Content-Type", "application/json")], self.upstream_error(
                        channel, "upstream response exceeds 32 MiB")
                return response.status, list(response.headers.items()), data
            except (OSError, http.client.HTTPException) as exc:
                return 502, [("Content-Type", "application/json")], self.upstream_error(channel, str(exc))

    def forward(self, body, channel=None):
        channel = channel or self.settings.default_channel()
        try:
            return self.read_upstream(self.open_upstream(body, channel), channel)
        except (OSError, http.client.HTTPException) as exc:
            return 502, [("Content-Type", "application/json")], self.upstream_error(channel, str(exc))


class NoRedirects(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, message, headers, new_url):
        return None


class PowergateHTTPServer(BoundHTTPServer):
    def __init__(self, settings):
        # TCPServer calls listen() during construction.
        self.request_queue_size = settings.listen_backlog
        super().__init__((settings.bind, settings.port), Handler)


def parse_args(argv=None):
    parser = argparse.ArgumentParser(
        description="Power-gated OpenAI proxy for a local model server.")
    parser.add_argument("--env-file", metavar="PATH",
                        help="read KEY=VALUE pairs first; the environment wins")
    parser.add_argument("--check", action="store_true",
                        help="validate the configuration and exit without binding")
    return parser.parse_args(argv)


def main(argv=None):
    args = parse_args(argv)
    environ = dict(os.environ)
    try:
        if args.env_file:
            for key, value in config.read_env_file(args.env_file).items():
                environ.setdefault(key, value)
        network_path = os.path.join(os.path.dirname(args.env_file), "network.json") if args.env_file else None
        settings = config.load(environ, network_path=network_path)
    except config.ConfigError as exc:
        print("configuration is not valid:", file=sys.stderr)
        for problem in exc.problems:
            print("  - " + problem, file=sys.stderr)
        return 2

    for warning in settings.warnings:
        print("warning: " + warning, file=sys.stderr)
    if args.check:
        print(config.describe(settings))
        return 0

    Handler.settings = settings
    Handler.sampler = Sampler(settings.endpoint, settings.timeout, settings.ttl,
                              settings.policy, stale_max=settings.stale_max)
    Handler.reservations = Reservations()  # a restart drops all reservations
    Handler.circuits = Circuits()
    Handler.ledger = ChannelLedger()
    Handler.latencies = LatencyTracker()
    Handler.wanted = {}
    try:
        server = PowergateHTTPServer(settings)
    except OSError as exc:
        print("cannot bind %s:%d: %s" % (settings.bind, settings.port, exc), file=sys.stderr)
        print("another service on that port? set POWERGATE_PORT, or stop the model "
              "server first.", file=sys.stderr)
        return 1

    print("powergate on %s:%d -> %s (mode=%s, listen backlog=%d, channels: %s)"
          % (settings.bind, settings.port, settings.upstream, settings.mode, settings.listen_backlog,
             ", ".join("%s/%s" % (c.name, c.capability)
                       for c in settings.channels.values())), file=sys.stderr)
    # The routing table once per start: a decision line is only readable if
    # the reader knows which name maps to which channel.
    print("  routes: " + (", ".join(
        "%s -> %s" % (model, channel)
        for model, (channel, _upstream) in sorted(settings.routes.items()))
        or "(none)"), file=sys.stderr)

    def stop(signum, _frame):
        print("powergate stopping (signal %d)" % signum, file=sys.stderr)
        threading.Thread(target=server.shutdown, daemon=True).start()

    signal.signal(signal.SIGTERM, stop)
    signal.signal(signal.SIGINT, stop)
    try:
        server.serve_forever()
    finally:
        server.server_close()
    return 0


if __name__ == "__main__":
    sys.exit(main())
