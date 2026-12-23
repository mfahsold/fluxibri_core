"""Shared retry policy for transient Powergate responses.

Keeps the client-side interpretation of ``429`` and ``503`` identical across
Ask, Voice/dossier, 3D and the TUI: capacity and context errors are bounded,
while an on-demand model that is still loading may be retried for a longer
bounded window with explicit progress. Pure functions; callers own clocks and
sleeps.
"""

from __future__ import annotations

from typing import Any, Dict, Mapping, Optional

LOADING_ERROR_TYPE = "model_loading"
RETRYABLE_TYPES = frozenset({"context_unavailable", "capacity", "busy", "model_loading"})
LOADING_WAIT_S = 90.0
MAX_TRANSIENT_ATTEMPTS = 3


def gate_error(payload: Any) -> Mapping[str, Any]:
    if isinstance(payload, Mapping):
        error = payload.get("error")
        if isinstance(error, Mapping):
            return error
    return {}


def error_type(payload: Any) -> str:
    return str(gate_error(payload).get("type") or "")


def is_model_loading(status: int, payload: Any) -> bool:
    error = gate_error(payload)
    return status == 503 and (
        str(error.get("type") or "") == LOADING_ERROR_TYPE
        or str(error.get("code") or "") == LOADING_ERROR_TYPE
        or error.get("loading") is True
    )


def is_retryable(status: int, payload: Any) -> bool:
    if status == 429:
        return True
    if status != 503:
        return False
    error = gate_error(payload)
    return (str(error.get("type") or "") in RETRYABLE_TYPES
            or str(error.get("code") or "") == LOADING_ERROR_TYPE
            or bool(error.get("loading")))


def _header(headers: Optional[Mapping[str, Any]], name: str) -> str:
    if not headers:
        return ""
    wanted = name.lower()
    for key, value in headers.items():
        if str(key).lower() == wanted:
            return str(value or "")
    return ""


def _seconds(value: Any) -> float:
    try:
        number = float(str(value or "").strip())
    except (TypeError, ValueError):
        return 0.0
    if number != number or number < 0:
        return 0.0
    return number


def retry_delay(status: int, payload: Any, headers: Optional[Mapping[str, Any]],
                attempt: int) -> float:
    """Seconds to wait before the next attempt; honours Retry-After first."""
    loading = is_model_loading(status, payload)
    raw = _header(headers, "Retry-After")
    if not raw:
        error = gate_error(payload)
        raw = error.get("retry_after_s", "")
    delay = _seconds(raw)
    if delay <= 0:
        delay = 5.0 * (attempt + 1)
    cap = 15.0 if loading else 30.0
    return max(2.0, min(delay, cap))


def retry_action(status: int, payload: Any, headers: Optional[Mapping[str, Any]], *,
                 attempt: int, loading_started: Optional[float], now: float,
                 loading_wait_s: float = LOADING_WAIT_S,
                 max_attempts: int = MAX_TRANSIENT_ATTEMPTS) -> Optional[Dict[str, Any]]:
    """Return the next retry action, or None when the client should stop.

    Loading errors get a separate bounded wait budget, so an on-demand cold
    start (tens of seconds) is not mistaken for a broken worker. Other
    transient refusals keep the historical small attempt budget.
    """
    if not is_retryable(status, payload):
        return None
    loading = is_model_loading(status, payload)
    if loading:
        started = now if loading_started is None else loading_started
        if now - started >= loading_wait_s:
            return None
        return {"loading": True, "loading_started": started,
                "delay": retry_delay(status, payload, headers, attempt)}
    if attempt >= max_attempts - 1:
        return None
    return {"loading": False, "loading_started": loading_started,
            "delay": retry_delay(status, payload, headers, attempt)}
