"""Shared local Powergate HTTP, thinking-control, and reply helpers.

Stdlib-only primitives reused across ``fluxibri/``, ``harness/``, ``voice/``,
and ``scripts/`` so every client normalizes Powergate URLs, disables proxies
and redirects for loopback requests, suppresses hybrid-reasoning tokens
consistently, and extracts text replies with the same contract.
"""

from __future__ import annotations

import ipaddress
import json
import re
from typing import Any, Mapping, Optional
import urllib.parse
import urllib.request

from .config import default_gate_url, gate_base_url

DEFAULT_MAX_JSON_BYTES = 2 * 1024 * 1024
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
