"""Shared local Powergate HTTP, thinking-control, and reply helpers.

Stdlib-only primitives reused across ``fluxibri/``, ``harness/``, ``voice/``,
and ``scripts/`` so every client normalizes Powergate URLs, disables proxies
and redirects for loopback requests, suppresses hybrid-reasoning tokens
consistently, and extracts text replies with the same contract.
"""

from __future__ import annotations

import ipaddress
import json
import math
import re
import threading
import time
from typing import Any, Callable, Mapping, Optional
import urllib.parse
import urllib.request

from .config import default_gate_url, gate_base_url

DEFAULT_MAX_JSON_BYTES = 2 * 1024 * 1024
LOCAL_DISPLAY_HOST = "mac (local)"
CLOSED_THINK_RE = re.compile(r"<\s*think\b[^>]*>[\s\S]*?<\s*/\s*think\s*>\s*", re.IGNORECASE)
_UNCLOSED_THINK_RE = re.compile(r"<\s*think\b[^>]*>[\s\S]*$", re.IGNORECASE)


class NoRedirect(urllib.request.HTTPRedirectHandler):
    """Refuse HTTP redirects so local Powergate calls cannot leave loopback."""

    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


def local_opener() -> urllib.request.OpenerDirector:
    """Return an opener with system proxies and HTTP redirects disabled."""
    return urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirect())


def is_loopback_host(host: Optional[str]) -> bool:
    """True when ``host`` names this machine's loopback interface."""
    name = (host or "").strip().lower()
    if name == "localhost":
        return True
    try:
        return ipaddress.ip_address(name).is_loopback
    except ValueError:
        return False


def _channel_url_host(channel: Mapping[str, Any]) -> str:
    if not isinstance(channel, Mapping):
        return ""
    base = str(channel.get("base") or "").strip()
    if base:
        hostname = urllib.parse.urlsplit(base).hostname
        if hostname:
            return hostname
    host = str(channel.get("host") or "").strip()
    return "" if host == "?" else host


def channel_is_tunneled(channel: Mapping[str, Any]) -> bool:
    """True when a channel reaches a non-local ``host_group`` over a loopback tunnel."""
    if not isinstance(channel, Mapping):
        return False
    url_host = _channel_url_host(channel)
    if not is_loopback_host(url_host):
        return False
    capability = str(channel.get("capability") or "").strip().lower()
    host_group = str(channel.get("host_group") or "").strip()
    io_host_group = str(channel.get("io_host_group") or "").strip()
    if capability == "voice":
        remote_group = io_host_group or ("" if host_group == "local" else host_group)
    else:
        remote_group = host_group
    return bool(remote_group and remote_group != "local" and not is_loopback_host(remote_group))


def channel_display_host(channel: Mapping[str, Any]) -> str:
    """Return the logical display host for a Powergate channel.

    Voice channels prefer ``io_host_group`` (keeping ``host_group="local"`` for
    workstation image<->voice exclusion). All other channels prefer
    ``host_group``, formatting ``"local"`` (or empty with a loopback URL) as
    ``"mac (local)"`` and falling back to the URL hostname only when neither
    group is set.
    """
    if not isinstance(channel, Mapping):
        return "?"
    capability = str(channel.get("capability") or "").strip().lower()
    host_group = str(channel.get("host_group") or "").strip()
    io_host_group = str(channel.get("io_host_group") or "").strip()
    url_host = _channel_url_host(channel)

    if capability == "voice":
        if io_host_group:
            if io_host_group == "local" or is_loopback_host(io_host_group):
                return LOCAL_DISPLAY_HOST
            return io_host_group
        if url_host:
            return LOCAL_DISPLAY_HOST if is_loopback_host(url_host) else url_host
        if host_group:
            if host_group == "local" or is_loopback_host(host_group):
                return LOCAL_DISPLAY_HOST
            return host_group
        return "?"

    if host_group:
        if host_group == "local" or is_loopback_host(host_group):
            return LOCAL_DISPLAY_HOST
        return host_group
    if io_host_group:
        if io_host_group == "local" or is_loopback_host(io_host_group):
            return LOCAL_DISPLAY_HOST
        return io_host_group
    if url_host:
        return LOCAL_DISPLAY_HOST if is_loopback_host(url_host) else url_host
    return "?"


def normalize_gate_url(
    gate_url: Optional[str] = None,
    *,
    require_local: bool = False,
) -> str:
    """Normalize a Powergate base URL via ``fluxibri.config.gate_base_url``.

    Falls back to ``default_gate_url()`` when ``gate_url`` is omitted or blank.
    With ``require_local=True``, rejects non-loopback hosts, credentials,
    queries, fragments, or unexpected path suffixes.
    """
    raw = str(gate_url or "").strip()
    if not raw:
        raw = default_gate_url()
    base = gate_base_url(raw).rstrip("/")
    parsed = urllib.parse.urlsplit(base)
    if parsed.scheme not in ("http", "https") or not parsed.netloc:
        raise ValueError("Powergate URL must use http or https with a host.")
    if require_local:
        if (
            not is_loopback_host(parsed.hostname)
            or parsed.username is not None
            or parsed.password is not None
            or parsed.query
            or parsed.fragment
            or parsed.path not in ("", "/")
        ):
            raise ValueError("Request requires a local loopback Powergate URL.")
        return urllib.parse.urlunsplit((parsed.scheme, parsed.netloc, "", "", ""))
    return base


def fetch_gate_json(
    gate_url: Optional[str],
    path: str,
    *,
    timeout: float = 5.0,
    opener: Optional[Any] = None,
    require_local: bool = False,
    max_bytes: int = DEFAULT_MAX_JSON_BYTES,
) -> dict[str, Any]:
    """GET a JSON object from Powergate without proxies or redirects."""
    base = normalize_gate_url(gate_url, require_local=require_local)
    suffix = "/" + str(path or "").lstrip("/") if path else ""
    url = base + suffix
    http = opener if opener is not None else local_opener()
    with http.open(url, timeout=timeout) as response:
        raw = response.read(max_bytes + 1)
    if len(raw) > max_bytes:
        raise ValueError(f"Powergate response for {suffix or '/'} exceeded {max_bytes} bytes.")
    body = json.loads(raw.decode("utf-8"))
    if not isinstance(body, dict):
        raise ValueError(f"Powergate response for {suffix or '/'} must be a JSON object.")
    return body


def fetch_channels(
    gate_url: Optional[str] = None,
    *,
    timeout: float = 5.0,
    opener: Optional[Any] = None,
    require_local: bool = False,
) -> dict[str, Any]:
    """Fetch Powergate's passive ``/channels`` inventory."""
    return fetch_gate_json(
        gate_url,
        "/channels",
        timeout=timeout,
        opener=opener,
        require_local=require_local,
    )


def _finite_number(value: Any) -> Optional[float]:
    if type(value) not in (int, float):
        return None
    number = float(value)
    if not math.isfinite(number) or abs(number) > 10**12:
        return None
    return number


def _nonneg_int(value: Any) -> int:
    number = _finite_number(value)
    return max(0, int(number)) if number is not None else 0


def parse_warm_header(value: Any) -> Optional[bool]:
    """Parse ``X-Fluxibri-Warm`` header or JSON field into ``bool`` or ``None``."""
    if isinstance(value, bool):
        return value
    raw = str(value or "").strip().lower()
    if raw in ("true", "1"):
        return True
    if raw in ("false", "0"):
        return False
    return None


def parse_surplus_header(value: Any) -> Optional[float]:
    """Parse ``X-Power-Surplus-W`` header or JSON field into finite ``float`` or ``None``."""
    if isinstance(value, bool) or value is None or value == "":
        return None
    try:
        number = float(value)
    except (TypeError, ValueError):
        return None
    return number if math.isfinite(number) else None


def format_surplus_label(value: Any) -> str:
    """Format a surplus watt reading into a short display suffix."""
    watts = parse_surplus_header(value)
    if watts is None:
        return ""
    if abs(watts) >= 1000.0:
        return f"{watts / 1000.0:.1f} kW solar"
    return f"{int(round(watts))} W solar"


def _gate_origin_for_channels(base: Optional[str]) -> str:
    raw = str(base or "").strip()
    if not raw:
        return ""
    if raw.endswith("/chat/completions"):
        raw = raw[:-len("/chat/completions")]
    try:
        return normalize_gate_url(raw)
    except ValueError:
        return ""


def classify_channel_state(channel: Mapping[str, Any]) -> str:
    """Derive one plain state for a gate channel from passive fields only."""
    if not isinstance(channel, Mapping):
        return "unknown"
    if channel.get("circuit_open") is True:
        return "offline"
    if str(channel.get("last_outcome") or "") in ("upstream_error", "upstream_truncated"):
        return "offline"
    inflight = _nonneg_int(channel.get("inflight"))
    on_demand = channel.get("on_demand") is True
    running = channel.get("backend_running")
    if running is False:
        if on_demand:
            return "warming" if inflight > 0 else "standby"
        return "offline"
    if running is True:
        return "busy" if inflight > 0 else "ready"
    # Older gate payloads do not expose the bounded warm state.
    if on_demand:
        return "warming" if inflight > 0 else "standby"
    return "busy" if inflight > 0 else "ready"


def summarize_channels_cluster(payload: Any) -> Optional[dict[str, Any]]:
    """Project a passive Powergate ``/channels`` payload into a compact cluster summary."""
    if not isinstance(payload, Mapping):
        return None
    channels = payload.get("channels")
    if not isinstance(channels, list) or not channels:
        return None
    if any(not isinstance(item, Mapping) for item in channels):
        return None
    ready = busy = standby = warming = offline = 0
    channel_inflight = 0
    total_slots = 0
    active_channels: set[str] = set()
    for ch in channels:
        state = classify_channel_state(ch)
        ch_inflight = _nonneg_int(ch.get("inflight"))
        channel_inflight += ch_inflight
        if state == "ready":
            ready += 1
        elif state == "busy":
            busy += 1
        elif state == "standby":
            standby += 1
        elif state == "warming":
            warming += 1
        elif state == "offline":
            offline += 1
        if state not in ("offline", "unknown"):
            max_inf = _finite_number(ch.get("max_inflight"))
            total_slots += int(max_inf) if max_inf and max_inf > 0 else 1
        name = str(ch.get("name") or "").strip()
        if ch_inflight > 0 and name:
            active_channels.add(name)
    raw_active = payload.get("active")
    active_count = 0
    if isinstance(raw_active, list):
        for entry in raw_active:
            if not isinstance(entry, Mapping):
                continue
            active_count += 1
            ch_name = str(entry.get("channel") or "").strip()
            if ch_name:
                active_channels.add(ch_name)
    return {
        "kind": "cluster",
        "online": ready + busy,
        "busy": busy + warming,
        "standby": standby,
        "offline": offline,
        "inflight": max(channel_inflight, active_count),
        "total_slots": total_slots,
        "active_channels": sorted(active_channels),
    }


def fetch_cluster_summary(
    gate_url: Optional[str],
    *,
    timeout: float = 1.0,
    opener: Optional[Any] = None,
) -> Optional[dict[str, Any]]:
    """Fetch one passive ``/channels`` cluster summary, returning ``None`` on error."""
    origin = _gate_origin_for_channels(gate_url)
    if not origin:
        return None
    try:
        payload = fetch_channels(origin, timeout=timeout, opener=opener)
    except (OSError, ValueError, json.JSONDecodeError):
        return None
    return summarize_channels_cluster(payload)


class InflightPoller:
    """Passively observe Powergate's ``GET /channels`` while a turn is active.

    Never wakes any backend and performs zero idle polling: callers wrap only
    an active inference turn (``with InflightPoller(...):``). Emits changed
    compact ``cluster`` summaries and changed ``route`` / ``stage`` updates
    from ``active[]``.
    """

    def __init__(
        self,
        gate_url: Optional[str],
        *,
        emit: Callable[[dict[str, Any]], Any],
        interval_s: float = 0.7,
        timeout_s: float = 1.0,
        on_stage_text: Optional[Callable[[str], Any]] = None,
        fetch_fn: Optional[Callable[[], Mapping[str, Any]]] = None,
    ):
        self.gate_origin = _gate_origin_for_channels(gate_url)
        self._emit = emit
        self.interval_s = float(interval_s)
        self.timeout_s = float(timeout_s)
        self._on_stage_text = on_stage_text
        self._fetch_fn = fetch_fn
        self._stop = threading.Event()
        self._thread: Optional[threading.Thread] = None
        self._seen_route_key: Optional[tuple[Any, ...]] = None
        self._seen_cluster_key: Optional[tuple[Any, ...]] = None
        self._started = time.monotonic()

    def start(self) -> "InflightPoller":
        if not self.gate_origin and self._fetch_fn is None:
            return self
        self._started = time.monotonic()
        self._thread = threading.Thread(
            target=self._run,
            name="fluxibri-inflight-poller",
            daemon=True,
        )
        self._thread.start()
        return self

    def stop(self) -> None:
        self._stop.set()
        if self._thread is not None:
            self._thread.join(timeout=1.5)

    def __enter__(self) -> "InflightPoller":
        return self.start()

    def __exit__(self, *_exc: object) -> None:
        self.stop()

    def poll_once(self) -> None:
        try:
            payload = (
                self._fetch_fn()
                if self._fetch_fn is not None
                else fetch_channels(self.gate_origin, timeout=self.timeout_s)
            )
        except (OSError, ValueError, json.JSONDecodeError):
            return
        if not isinstance(payload, Mapping):
            return
        cluster = summarize_channels_cluster(payload)
        if cluster is not None:
            cluster_key = (
                cluster["online"],
                cluster["busy"],
                cluster["standby"],
                cluster["offline"],
                cluster["inflight"],
                cluster["total_slots"],
                tuple(cluster["active_channels"]),
            )
            if cluster_key != self._seen_cluster_key:
                self._seen_cluster_key = cluster_key
                self._emit(cluster)
        active = payload.get("active")
        if not isinstance(active, list) or not active:
            return
        elapsed_ms = (time.monotonic() - self._started) * 1000.0
        candidates = [
            item for item in active
            if isinstance(item, Mapping)
            and (_finite_number(item.get("elapsed_ms")) or 0.0) <= elapsed_ms + 2000.0
        ]
        item = candidates[-1] if candidates else None
        if item is None:
            return
        channel = str(item.get("channel") or "")
        model = str(item.get("model") or "")
        pool = str(item.get("pool") or "")
        tier = str(item.get("required_tier") or item.get("tier") or "")
        raw_phase = str(item.get("phase") or "")
        phase = raw_phase if raw_phase in ("waking", "generating") else ""
        parsed_warm = parse_warm_header(item.get("warm"))
        warm = parsed_warm if parsed_warm is not None else (phase != "waking")
        surplus_w = parse_surplus_header(item.get("surplus_w"))
        raw_rejected = item.get("rejected")
        rejected = (
            [str(r) for r in raw_rejected if isinstance(r, str) and r]
            if isinstance(raw_rejected, list)
            else []
        )
        raw_tokens = item.get("tokens")
        tokens = int(raw_tokens) if type(raw_tokens) is int and raw_tokens >= 0 else None
        context_window = 0
        raw_channels = payload.get("channels")
        if channel and isinstance(raw_channels, list):
            for ch in raw_channels:
                if isinstance(ch, Mapping) and str(ch.get("name") or "").strip() == channel:
                    cw = ch.get("context_window")
                    if type(cw) is int and cw > 0:
                        context_window = cw
                    break
        route_key = (str(item.get("id") or ""), channel, model, pool, warm, phase)
        if route_key == self._seen_route_key:
            return
        self._seen_route_key = route_key
        route_event = {
            "kind": "route",
            "channel": channel,
            "model": model,
            "pool": pool,
            "tier": tier,
            "warm": warm,
            "surplus_w": surplus_w,
            "phase": phase,
            "rejected": rejected,
            "tokens": tokens,
        }
        if context_window > 0:
            route_event["context_window"] = context_window
        self._emit(route_event)
        from .ui_strings import t

        surplus_note = format_surplus_label(surplus_w)
        suffix = f" · {surplus_note}" if surplus_note else ""
        if phase == "waking" and warm is False:
            label = t("ask.waking", channel=channel or "worker", model=model or "model")
            detail = label + suffix
            self._emit({
                "kind": "stage",
                "stage": "waking",
                "detail": detail,
                "label": detail,
                "channel": channel,
                "model": model,
                "warm": False,
                "surplus_w": surplus_w,
                "rejected": rejected,
            })
            if self._on_stage_text is not None:
                self._on_stage_text(detail)
        elif phase == "generating":
            if self._on_stage_text is not None:
                cli_label = t(
                    "ask.route_warm" if warm else "ask.route_cold",
                    channel=channel or "worker",
                    model=model or "model",
                )
                self._on_stage_text(cli_label + suffix)
            thinking_label = t("ask.thinking")
            self._emit({
                "kind": "stage",
                "stage": "thinking",
                "detail": thinking_label,
                "label": thinking_label,
                "channel": channel,
                "model": model,
                "warm": warm,
                "surplus_w": surplus_w,
                "rejected": rejected,
            })

    def _run(self) -> None:
        while not self._stop.is_set():
            self.poll_once()
            self._stop.wait(self.interval_s)


def suppress_thinking(payload: dict[str, Any], *, enabled: bool = False) -> dict[str, Any]:
    """Apply consistent thinking control to an OpenAI chat-completions payload.

    When ``enabled=False`` (default), sets ``reasoning_budget_tokens=0`` and
    ``chat_template_kwargs.enable_thinking=False`` while preserving any other
    template kwargs. When ``enabled=True``, sets
    ``chat_template_kwargs.enable_thinking=True`` and removes an explicit
    ``reasoning_budget_tokens=0`` suppression.
    """
    existing = payload.get("chat_template_kwargs")
    kwargs = dict(existing) if isinstance(existing, Mapping) else {}
    if enabled:
        kwargs["enable_thinking"] = True
        payload["chat_template_kwargs"] = kwargs
        budget = payload.get("reasoning_budget_tokens")
        if type(budget) is int and budget == 0:
            payload.pop("reasoning_budget_tokens", None)
    else:
        payload["reasoning_budget_tokens"] = 0
        kwargs["enable_thinking"] = False
        payload["chat_template_kwargs"] = kwargs
    return payload


def strip_think_tags(text: str) -> str:
    """Remove closed and trailing unclosed ``<think>...</think>`` blocks."""
    raw = str(text or "")
    if not raw:
        return ""
    cleaned = CLOSED_THINK_RE.sub("", raw)
    cleaned = _UNCLOSED_THINK_RE.sub("", cleaned)
    return cleaned.strip()


def extract_choice_text(payload: Any, *, strip_think: bool = True) -> str:
    """Extract the first assistant choice text from an OpenAI chat response."""
    if not isinstance(payload, Mapping):
        return ""
    choices = payload.get("choices")
    if not isinstance(choices, list) or not choices or not isinstance(choices[0], Mapping):
        return ""
    message = choices[0].get("message")
    if not isinstance(message, Mapping):
        return ""
    content = message.get("content")
    if isinstance(content, list):
        parts = [
            str(part.get("text") or "")
            for part in content
            if isinstance(part, Mapping) and part.get("type") == "text"
        ]
        text = "".join(parts)
    else:
        text = str(content or "")
    return strip_think_tags(text) if strip_think else text.strip()
