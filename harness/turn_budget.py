"""Pure observational turn-budget metering and idempotent stale-tool pruning.

This module contains zero I/O, zero clocks, and stdlib-only pure functions so
``harness/ask.py``, ``harness/pi_adapter.py``, and ``harness/swarm.py`` share
one deterministic source of truth for:

1. Estimating prompt/message token footprints and summarizing KV context usage,
   tool-round progress, and Powergate's response-header verdict
   (``X-Power-Tier``, ``X-Power-Tokens``, ``X-Power-Surplus-W``) in one crisp
   observational line.
2. Compacting oversized older tool results (oldest -> newest) when estimated
   context exceeds a safe ceiling fraction of the active channel's window,
   preserving recent tool outputs and all explicit confinement/security markers
   (such as ``PRIVATE_RESULT``).

Powergate remains the sole decision authority for admission, energy policy, and
routing. Nothing here computes energy thresholds or overrides a gate verdict.
"""

from __future__ import annotations

from collections.abc import Collection, Iterable, Mapping, Sequence
from dataclasses import dataclass
import hashlib
import json
import math
import re
from typing import Any, Dict, List, Optional, Tuple


# Consistent with harness/memory_base.py and harness/conversation.py.
CHARS_PER_TOKEN = 4
MESSAGE_OVERHEAD_TOKENS = 4

# Conservative fallback matching the smallest active text KV slot (8K).
DEFAULT_CONSERVATIVE_CONTEXT_WINDOW = 8192
DEFAULT_PRUNE_TRIGGER_RATIO = 0.65
DEFAULT_KEEP_RECENT_TOOL_RESULTS = 2
DEFAULT_MIN_PRUNE_CHARS = 240

PRUNED_TOOL_MARKER = "[fluxibri:pruned-tool-output"
_SAFE_TOKEN_RE = re.compile(r"[^A-Za-z0-9_.:/-]+")

TOOL_ROLES = frozenset({"tool", "toolResult"})

# Ordered confinement markers preserved verbatim whenever present on a pruned
# tool output. "[PRIVATE_RESULT]" precedes "PRIVATE_RESULT" so bracketed tags
# stay intact without duplicating the bare token.
SECURITY_MARKERS: Tuple[str, ...] = (
    "[PRIVATE_RESULT]",
    "PRIVATE_RESULT",
    "[fluxibri-private-context]",
    "PRIVATE_CONTEXT",
    "LOCAL_ONLY",
    "NO_EXFIL",
)

_SECURITY_MARKER_PATTERN = "|".join(re.escape(marker) for marker in SECURITY_MARKERS)
_PRUNED_HANDLE_RE = re.compile(
    r"^\[fluxibri:pruned-tool-output (?:tool=[A-Za-z0-9_.:/-]{1,48} )?"
    r"(?:id=[A-Za-z0-9_.:/-]{1,48} )?"
    r"(?:status=(?:ok|error) )?"
    r"chars=\d+ sha256=[0-9a-f]{12}"
    rf"(?P<markers>(?: (?:{_SECURITY_MARKER_PATTERN})){{0,{len(SECURITY_MARKERS)}}})\]$"
)

# Mirrors private_result=true declarations in fluxibri/tools.json without disk
# I/O. Callers that already loaded fluxibri.tool_catalog may pass
# PRIVATE_RESULT_TOOLS explicitly.
DEFAULT_PRIVATE_RESULT_TOOLS = frozenset({
    "power_status",
    "system_status",
    "memory_search",
    "note_list",
    "note_read",
    "document_read",
    "document_export",
    "dossier_settings",
    "workspace_list",
    "workspace_read",
    "workspace_write",
})

# Mirrors effect="repeat_safe_write" declarations in fluxibri/tools.json
# without disk I/O. Durable write receipts stay verbatim in context so the
# model never forgets confirmed writes or replays them blindly.
DEFAULT_DURABLE_WRITE_TOOLS = frozenset({
    "memory_save",
    "note_write",
    "document_export",
    "dossier_settings",
    "workspace_write",
})

_IMAGE_DATA_URI_TOKENS = 256


def _is_strict_int(value: Any) -> bool:
    return isinstance(value, int) and not isinstance(value, bool)


def _is_finite_number(value: Any) -> bool:
    if isinstance(value, bool) or not isinstance(value, (int, float)):
        return False
    return math.isfinite(float(value))


def _nonneg_int(value: Any, default: int = 0) -> int:
    if isinstance(value, bool) or value is None or value == "":
        return default
    if isinstance(value, int):
        return value if value >= 0 else default
    if isinstance(value, str):
        stripped = value.strip()
        if not stripped:
            return default
        try:
            parsed = int(stripped)
        except ValueError:
            return default
        return parsed if parsed >= 0 else default
    return default


def _finite_float(value: Any) -> Optional[float]:
    if isinstance(value, bool) or value is None or value == "":
        return None
    try:
        parsed = float(value)
    except (TypeError, ValueError):
        return None
    return parsed if math.isfinite(parsed) else None


def _utf8_tokens(text: str) -> int:
    if not text:
        return 0
    raw = text.encode("utf-8", errors="replace")
    return (len(raw) + CHARS_PER_TOKEN - 1) // CHARS_PER_TOKEN


def _json_safe(value: Any) -> Any:
    """Normalize arbitrary Python containers (incl. mixed-type dict keys) for deterministic JSON."""
    if value is None or isinstance(value, (str, int, float, bool)):
        return value
    if isinstance(value, (bytes, bytearray)):
        return value.decode("utf-8", errors="replace")
    if isinstance(value, Mapping):
        if all(isinstance(k, str) for k in value):
            return {k: _json_safe(v) for k, v in value.items()}
        items = sorted(
            ((str(k), type(k).__qualname__, _json_safe(v)) for k, v in value.items()),
            key=lambda entry: (entry[0], entry[1]),
        )
        return [[key_str, key_type, val] for key_str, key_type, val in items]
    if isinstance(value, (list, tuple)):
        return [_json_safe(item) for item in value]
    if isinstance(value, (set, frozenset)):
        normalized = [_json_safe(item) for item in value]
        return sorted(normalized, key=lambda item: (type(item).__qualname__, str(item)))
    return str(value)


def _safe_json_dumps(value: Any) -> str:
    return json.dumps(
        _json_safe(value),
        ensure_ascii=False,
        sort_keys=True,
        separators=(",", ":"),
        default=str,
    )


def estimate_tokens(value: Any) -> int:
    """Estimate tokens deterministically from UTF-8 byte length (zero I/O)."""
    if value is None:
        return 0
    if isinstance(value, str):
        return _utf8_tokens(value)
    if isinstance(value, (bytes, bytearray)):
        if not value:
            return 0
        return (len(value) + CHARS_PER_TOKEN - 1) // CHARS_PER_TOKEN
    if isinstance(value, (list, tuple)):
        total = 0
        for part in value:
            if isinstance(part, Mapping):
                ptype = part.get("type")
                if ptype == "text" and "text" in part:
                    total += estimate_tokens(part.get("text"))
                    continue
                if ptype == "image_url":
                    image = part.get("image_url")
                    url = image.get("url", "") if isinstance(image, Mapping) else str(image or "")
                    if isinstance(url, str) and url.startswith("data:"):
                        total += _IMAGE_DATA_URI_TOKENS
                    else:
                        total += estimate_tokens(url) + 16
                    continue
            total += estimate_tokens(part)
        return total
    if isinstance(value, Mapping):
        return _utf8_tokens(_safe_json_dumps(value))
    return _utf8_tokens(str(value))


def estimate_messages_tokens(messages: Any) -> int:
    """Estimate total tokens across a sequence of chat/tool messages."""
    if not isinstance(messages, Sequence) or isinstance(messages, (str, bytes, bytearray)):
        return 0
    total = 0
    for message in messages:
        if not isinstance(message, Mapping):
            total += MESSAGE_OVERHEAD_TOKENS + estimate_tokens(message)
            continue
        total += MESSAGE_OVERHEAD_TOKENS
        total += estimate_tokens(message.get("role"))
        total += estimate_tokens(message.get("content"))
        name = message.get("name") if message.get("name") is not None else message.get("toolName")
        if name:
            total += estimate_tokens(name)
        call_id = (
            message.get("tool_call_id")
            if message.get("tool_call_id") is not None
            else message.get("toolCallId")
        )
        if call_id:
            total += estimate_tokens(call_id)
        tool_calls = message.get("tool_calls")
        if tool_calls:
            total += estimate_tokens(tool_calls)
    return total


def resolve_context_window(
    channels_payload: Any = None,
    channel_name: str = "",
    *,
    fallback: int = DEFAULT_CONSERVATIVE_CONTEXT_WINDOW,
) -> int:
    """Resolve an active channel's context window from a passive ``/channels`` payload.

    Returns ``channel_name``'s positive integer ``context_window`` when known,
    else the conservative minimum positive text-channel ``context_window``,
    else ``fallback``. Never performs I/O or mutates inputs.
    """
    safe_fallback = fallback if _is_strict_int(fallback) and fallback > 0 else 0
    if not isinstance(channels_payload, Mapping):
        return safe_fallback
    channels = channels_payload.get("channels")
    if not isinstance(channels, list):
        return safe_fallback
    wanted = str(channel_name or "").strip()
    text_windows: List[int] = []
    for item in channels:
        if not isinstance(item, Mapping):
            continue
        cw = item.get("context_window")
        if not (_is_strict_int(cw) and cw > 0):
            continue
        if wanted and str(item.get("name") or "").strip() == wanted:
            return cw
        capability = str(item.get("capability") or "text").strip().lower()
        if capability == "text":
            text_windows.append(cw)
    if text_windows:
        return min(text_windows)
    return safe_fallback


def parse_power_headers(
    headers: Optional[Mapping[str, Any]],
) -> Tuple[str, int, Optional[float]]:
    """Extract Powergate's observational response-header verdict.

    Reads ``X-Power-Tier``, ``X-Power-Tokens``, and ``X-Power-Surplus-W``
    (case-insensitively, plus normalized receipt keys ``tier``, ``tokens``,
    ``surplus_w``). Purely observational: never computes energy policy.
    """
    if not isinstance(headers, Mapping):
        return "", 0, None
    folded = {str(key).strip().lower(): value for key, value in headers.items()}

    raw_tier = folded.get("x-power-tier")
    if raw_tier in (None, ""):
        raw_tier = folded.get("tier") or folded.get("served_tier") or ""
    tier = str(raw_tier).strip().lower() if isinstance(raw_tier, str) else ""

    raw_tokens = folded.get("x-power-tokens")
    if raw_tokens in (None, ""):
        raw_tokens = folded.get("tokens")
    if raw_tokens in (None, ""):
        raw_tokens = folded.get("granted_tokens")
    tokens = _nonneg_int(raw_tokens, default=0)

    raw_surplus = folded.get("x-power-surplus-w")
    if raw_surplus in (None, ""):
        raw_surplus = folded.get("surplus_w")
    surplus_w = _finite_float(raw_surplus)

    return tier, tokens, surplus_w


@dataclass(frozen=True)
class TurnBudget:
    """Immutable, purely observational snapshot of one turn's KV and gate state."""

    used_tokens: int = 0
    context_window: int = 0
    tool_round: int = 0
    max_tool_rounds: int = 0
    power_tier: str = ""
    power_tokens: int = 0
    power_surplus_w: Optional[float] = None
    pruned_count: int = 0
    saved_tokens: int = 0

    @property
    def context_percent(self) -> Optional[float]:
        if self.context_window <= 0:
            return None
        return round((self.used_tokens * 100.0) / self.context_window, 1)

    @property
    def remaining_tokens(self) -> Optional[int]:
        if self.context_window <= 0:
            return None
        return max(0, self.context_window - self.used_tokens)

    def to_dict(self) -> Dict[str, Any]:
        """Prompt-free bounded dictionary suitable for telemetry and live events."""
        data: Dict[str, Any] = {
            "used_tokens": self.used_tokens,
            "context_window": self.context_window,
            "tool_round": self.tool_round,
            "max_tool_rounds": self.max_tool_rounds,
            "power_tier": self.power_tier,
            "power_tokens": self.power_tokens,
            "pruned_count": self.pruned_count,
            "saved_tokens": self.saved_tokens,
        }
        if self.context_percent is not None:
            data["context_pct"] = self.context_percent
        if self.power_surplus_w is not None:
            data["power_surplus_w"] = self.power_surplus_w
        return data

    @classmethod
    def observe(
        cls,
        messages: Any = None,
        *,
        used_tokens: Optional[int] = None,
        context_window: int = 0,
        tool_round: int = 0,
        max_tool_rounds: int = 0,
        headers: Optional[Mapping[str, Any]] = None,
        pruned_count: int = 0,
        saved_tokens: int = 0,
    ) -> "TurnBudget":
        """Build a normalized ``TurnBudget`` from messages and Powergate headers."""
        estimated = (
            _nonneg_int(used_tokens, default=0)
            if used_tokens is not None
            else estimate_messages_tokens(messages)
        )
        window = context_window if _is_strict_int(context_window) and context_window > 0 else 0
        tier, granted, surplus_w = parse_power_headers(headers)
        return cls(
            used_tokens=estimated,
            context_window=window,
            tool_round=_nonneg_int(tool_round, default=0),
            max_tool_rounds=_nonneg_int(max_tool_rounds, default=0),
            power_tier=tier,
            power_tokens=granted,
            power_surplus_w=surplus_w,
            pruned_count=_nonneg_int(pruned_count, default=0),
            saved_tokens=_nonneg_int(saved_tokens, default=0),
        )


def format_turn_meter(budget: TurnBudget) -> str:
    """Format one crisp, deterministic observational meter line for a turn."""
    if budget.context_window > 0:
        pct = int(round((budget.used_tokens * 100.0) / budget.context_window))
        ctx_part = f"ctx={budget.used_tokens}/{budget.context_window} ({pct}%)"
    else:
        ctx_part = f"ctx={budget.used_tokens}/unbounded"

    if budget.max_tool_rounds > 0:
        round_part = f"round={budget.tool_round}/{budget.max_tool_rounds}"
    else:
        round_part = f"round={budget.tool_round}"

    gate_bits: List[str] = []
    if budget.power_tier:
        gate_bits.append(budget.power_tier)
    if budget.power_tokens > 0:
        gate_bits.append(f"{budget.power_tokens}tok")
    if budget.power_surplus_w is not None and math.isfinite(budget.power_surplus_w):
        gate_bits.append(f"{int(round(budget.power_surplus_w)):+d}W")
    gate_part = "gate=" + ("/".join(gate_bits) if gate_bits else "pending")

    parts = [f"[turn-budget] {ctx_part}", round_part, gate_part]
    if budget.pruned_count > 0:
        parts.append(f"pruned={budget.pruned_count} (-{budget.saved_tokens}tok)")
    return " | ".join(parts)


@dataclass(frozen=True)
class PruneStats:
    """Deterministic accounting returned alongside pruned messages."""

    before_tokens: int
    after_tokens: int
    pruned_count: int
    saved_tokens: int
    triggered: bool
    context_window: int
    trigger_tokens: int


def _deep_clone(value: Any) -> Any:
    """Recursively copy JSON-like structures without mutating caller inputs."""
    if isinstance(value, Mapping):
        return {k: _deep_clone(v) for k, v in value.items()}
    if isinstance(value, list):
        return [_deep_clone(item) for item in value]
    if isinstance(value, tuple):
        return tuple(_deep_clone(item) for item in value)
    return value


def _extract_text_block_list(content: Any) -> Optional[str]:
    if not isinstance(content, list) or not content:
        return None
    texts: List[str] = []
    for item in content:
        if not isinstance(item, Mapping):
            return None
        if item.get("type") != "text" or not isinstance(item.get("text"), str):
            return None
        texts.append(item["text"])
    return "\n".join(texts)


def is_pruned_tool_output(content: Any) -> bool:
    """True when ``content`` is already a deterministic pruned-tool handle."""
    if isinstance(content, str):
        text = content.strip()
    else:
        extracted = _extract_text_block_list(content)
        if extracted is None:
            return False
        text = extracted.strip()
    match = _PRUNED_HANDLE_RE.match(text)
    if not match:
        return False
    marker_tail = (match.group("markers") or "").strip()
    if marker_tail:
        seen = marker_tail.split(" ")
        if len(seen) != len(set(seen)):
            return False
    return True


def _canonical_tool_content(content: Any) -> Tuple[str, bool]:
    """Return ``(canonical_text, preserve_text_block_list)`` for tool content."""
    if isinstance(content, str):
        return content, False
    block_text = _extract_text_block_list(content)
    if block_text is not None:
        return block_text, True
    if content is None:
        return "", False
    return _safe_json_dumps(content), False


def _safe_handle_token(raw: Any, *, max_len: int = 48) -> str:
    cleaned = _SAFE_TOKEN_RE.sub("_", str(raw or "").strip()).strip("_")
    return cleaned[:max_len]


def _preserved_security_markers(
    message: Mapping[str, Any],
    canonical_text: str,
    private_tools: Collection[str],
) -> List[str]:
    markers: List[str] = []
    tool_name = str(message.get("name") or message.get("toolName") or "").strip()
    is_private = (
        message.get("private_result") is True
        or (bool(tool_name) and tool_name in private_tools)
    )
    has_bracketed_private = "[PRIVATE_RESULT]" in canonical_text
    if has_bracketed_private:
        markers.append("[PRIVATE_RESULT]")
    elif is_private or "PRIVATE_RESULT" in canonical_text:
        markers.append("PRIVATE_RESULT")

    for marker in SECURITY_MARKERS:
        if marker in ("[PRIVATE_RESULT]", "PRIVATE_RESULT"):
            continue
        if marker in canonical_text and marker not in markers:
            markers.append(marker)
    return markers


def _build_pruned_handle(
    message: Mapping[str, Any],
    canonical_text: str,
    private_tools: Collection[str],
) -> str:
    digest = hashlib.sha256(
        canonical_text.encode("utf-8", errors="replace")
    ).hexdigest()[:12]
    parts = [PRUNED_TOOL_MARKER]
    tool_name = _safe_handle_token(message.get("name") or message.get("toolName"))
    if tool_name:
        parts.append(f"tool={tool_name}")
    call_id = _safe_handle_token(
        message.get("tool_call_id") or message.get("toolCallId")
    )
    if call_id:
        parts.append(f"id={call_id}")
    is_error = message.get("isError") is True or message.get("is_error") is True
    parts.append("status=error" if is_error else "status=ok")
    parts.append(f"chars={len(canonical_text)}")
    parts.append(f"sha256={digest}")
    markers = _preserved_security_markers(message, canonical_text, private_tools)
    if markers:
        parts.extend(markers)
    return " ".join(parts) + "]"


def prune_stale_tool_outputs_with_stats(
    messages: Iterable[Any],
    *,
    context_window: Any,
    trigger_ratio: float = DEFAULT_PRUNE_TRIGGER_RATIO,
    target_ratio: Optional[float] = None,
    keep_recent_tool_results: int = DEFAULT_KEEP_RECENT_TOOL_RESULTS,
    min_tool_chars: int = DEFAULT_MIN_PRUNE_CHARS,
    private_tools: Collection[str] = DEFAULT_PRIVATE_RESULT_TOOLS,
    protected_tools: Collection[str] = DEFAULT_DURABLE_WRITE_TOOLS,
) -> Tuple[List[Any], PruneStats]:
    """Prune stale oversized tool outputs deterministically and return stats.

    Properties:
    - Pure and non-mutating: returns deep-copied messages; never modifies input.
    - Strictly idempotent: ``prune(prune(msgs, ...), ...) == prune(msgs, ...)``.
    - Fail-safe no-op on zero, negative, non-int, boolean, or unbounded
      ``context_window`` (and on invalid ``trigger_ratio``).
    - Preserves system, user, and assistant messages verbatim, never prunes
      durable write receipts (``protected_tools``), protects the most recent
      ``keep_recent_tool_results`` prunable tool messages verbatim, and
      retains all explicit confinement markers (e.g. ``PRIVATE_RESULT``).
    """
    if isinstance(messages, (str, bytes, bytearray, Mapping)):
        return [], PruneStats(0, 0, 0, 0, False, 0, 0)
    try:
        cloned = [_deep_clone(item) for item in messages]
    except TypeError:
        return [], PruneStats(0, 0, 0, 0, False, 0, 0)

    before_tokens = estimate_messages_tokens(cloned)

    if not (_is_strict_int(context_window) and context_window > 0):
        return cloned, PruneStats(before_tokens, before_tokens, 0, 0, False, 0, 0)

    if not _is_finite_number(trigger_ratio) or not (0.0 < float(trigger_ratio) <= 1.0):
        return cloned, PruneStats(before_tokens, before_tokens, 0, 0, False, context_window, 0)

    eff_trigger = float(trigger_ratio)
    if target_ratio is None:
        eff_target = eff_trigger
    elif not _is_finite_number(target_ratio) or float(target_ratio) <= 0.0:
        return cloned, PruneStats(before_tokens, before_tokens, 0, 0, False, context_window, 0)
    else:
        eff_target = min(eff_trigger, float(target_ratio))

    trigger_tokens = int(context_window * eff_trigger)
    target_tokens = int(context_window * eff_target)
    if trigger_tokens <= 0 or before_tokens <= trigger_tokens:
        return cloned, PruneStats(
            before_tokens, before_tokens, 0, 0, False, context_window, trigger_tokens
        )

    keep_recent = (
        max(0, keep_recent_tool_results)
        if _is_strict_int(keep_recent_tool_results)
        else DEFAULT_KEEP_RECENT_TOOL_RESULTS
    )
    min_chars = (
        max(0, min_tool_chars)
        if _is_strict_int(min_tool_chars)
        else DEFAULT_MIN_PRUNE_CHARS
    )
    private_set = frozenset(str(name) for name in private_tools if name)
    protected_set = frozenset(str(name) for name in protected_tools if name)

    tool_indices = [
        idx
        for idx, msg in enumerate(cloned)
        if isinstance(msg, dict)
        and msg.get("role") in TOOL_ROLES
        and str(msg.get("name") or msg.get("toolName") or "").strip() not in protected_set
    ]
    eligible_indices = (
        tool_indices if keep_recent == 0 else tool_indices[:-keep_recent]
    )

    current_tokens = before_tokens
    pruned_count = 0
    saved_tokens = 0

    for idx in eligible_indices:
        if current_tokens <= target_tokens:
            break
        msg = cloned[idx]
        raw_content = msg.get("content")
        if is_pruned_tool_output(raw_content):
            continue
        canonical_text, as_block_list = _canonical_tool_content(raw_content)
        if len(canonical_text) < min_chars:
            continue
        handle = _build_pruned_handle(msg, canonical_text, private_set)
        new_content: Any = [{"type": "text", "text": handle}] if as_block_list else handle
        orig_tokens = estimate_tokens(raw_content)
        new_tokens = estimate_tokens(new_content)
        if new_tokens >= orig_tokens:
            continue
        msg["content"] = new_content
        delta = orig_tokens - new_tokens
        current_tokens -= delta
        pruned_count += 1
        saved_tokens += delta

    return cloned, PruneStats(
        before_tokens=before_tokens,
        after_tokens=current_tokens,
        pruned_count=pruned_count,
        saved_tokens=saved_tokens,
        triggered=True,
        context_window=context_window,
        trigger_tokens=trigger_tokens,
    )


def prune_stale_tool_outputs(
    messages: Iterable[Any],
    *,
    context_window: Any,
    trigger_ratio: float = DEFAULT_PRUNE_TRIGGER_RATIO,
    target_ratio: Optional[float] = None,
    keep_recent_tool_results: int = DEFAULT_KEEP_RECENT_TOOL_RESULTS,
    min_tool_chars: int = DEFAULT_MIN_PRUNE_CHARS,
    private_tools: Collection[str] = DEFAULT_PRIVATE_RESULT_TOOLS,
    protected_tools: Collection[str] = DEFAULT_DURABLE_WRITE_TOOLS,
) -> List[Any]:
    """Deterministically compact oldest oversized stale tool outputs when over budget.

    Strictly idempotent: ``prune_stale_tool_outputs(prune_stale_tool_outputs(m, ...), ...)``
    equals ``prune_stale_tool_outputs(m, ...)``.
    """
    pruned, _stats = prune_stale_tool_outputs_with_stats(
        messages,
        context_window=context_window,
        trigger_ratio=trigger_ratio,
        target_ratio=target_ratio,
        keep_recent_tool_results=keep_recent_tool_results,
        min_tool_chars=min_tool_chars,
        private_tools=private_tools,
        protected_tools=protected_tools,
    )
    return pruned


def append_prompt_section(base: str, section: str) -> str:
    """Append a non-empty prompt section once without duplicating identical blocks."""
    head = str(base or "").strip()
    addition = str(section or "").strip()
    if not addition:
        return head
    if not head:
        return addition
    if addition in head:
        return head
    return head + "\n\n" + addition
