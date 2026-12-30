"""Shared presentation helpers for Fluxibri household UIs.

Used by the TUI (``fluxibri/tui.py``), the CLI (``fluxibri status``), and the
text front door (``harness/ask.py``) so Powergate decisions, wait times, and
error codes are explained consistently everywhere.
"""

from __future__ import annotations

import json
from pathlib import Path
import re
import time
from typing import Any, Collection, Dict, List, Mapping, Optional, Tuple
from urllib.parse import urlsplit

from .gate_http import CLOSED_THINK_RE as _CLOSED_THINK_RE, extract_choice_text
from .model_output import has_tool_protocol
from .search_core import SEARCH_PREVIEWS_SEPARATOR, SOURCE_INSTRUCTIONS_SEPARATOR
from .ui_strings import t

LIVE_EVENT_PREFIX = "\x02fluxibri\t"
_SOURCE_LINE_RE = re.compile(r"^Quelle:\s*(https?://\S+)", re.MULTILINE)
_SURPLUS_RE = re.compile(r"UEBERSCHUSS:\s*([+-]?\d+(?:\.\d+)?)\s*W")
_CITATION_GROUP_RE = re.compile(
    r"(?<![A-Za-z0-9_)\]=(\[,])\[(\d{1,2}(?:\s*,\s*\d{1,2})*)\](?!\()"
)
_CODE_SPAN_RE = re.compile(r"```[\s\S]*?```|`[^`\n]*`")
_LIST_LITERAL_PREFIX_RE = re.compile(r"(?:=|return|yield)\s*$")
_ORPHAN_PAREN_CITE_RE = re.compile(
    r"\s*\(\s*(?:(?:die\s+)?(?:quelle|quellen|quellenlage|beleg|belege|source|sources)\s*[:\-–—]?\s*)?\)",
    re.IGNORECASE,
)
_ORPHAN_INLINE_CITE_TAIL_RE = re.compile(
    r"(?:^|(?<=[.!?\n]))\s*(?:die\s+)?(?:quelle|quellen|quellenlage|beleg|belege|source|sources)"
    r"\s*[:\-–—]\s*[.;,]?\s*(?=\n|$)",
    re.IGNORECASE,
)
_TRAILING_CITE_LABEL_RE = re.compile(
    r"[\s,;:\-–—]+(?:die\s+)?(?:quelle|quellen|quellenlage|beleg|belege|source|sources)\s*:\s*$",
    re.IGNORECASE,
)
_UNCLOSED_THINK_RE = re.compile(r"<\s*think\b[^>]*>[\s\S]*$", re.IGNORECASE)
_CLOSED_CHANNEL_THOUGHT_RE = re.compile(
    r"<\|channel>\s*thought\b[\s\S]*?<channel\|>\s*", re.IGNORECASE
)
_UNCLOSED_CHANNEL_THOUGHT_RE = re.compile(
    r"<\|channel>\s*thought\b[\s\S]*$", re.IGNORECASE
)
_LEADING_ORPHAN_CHANNEL_END_RE = re.compile(r"^\s*<channel\|>\s*", re.IGNORECASE)
_DRAFT_TRAILING_PREFIX_MARKERS = (
    "<|channel>thought",
    "<channel|>",
    "<think",
    "<|tool_call>",
    "<|call:",
    "<tool_call",
)


def strip_model_thought_tags(text: str) -> str:
    """Strip ``<think>`` and Gemma 4 ``<|channel>thought...<channel|>`` blocks.

    Handles empty thought blocks (``<|channel>thought\\n<channel|>``), unclosed
    leading/trailing thought preambles, and orphan leading ``<channel|>`` end
    markers from any worker backend.
    """
    raw = str(text or "")
    if not raw:
        return ""
    cleaned = _CLOSED_THINK_RE.sub("", raw)
    cleaned = _CLOSED_CHANNEL_THOUGHT_RE.sub("", cleaned)
    cleaned = _UNCLOSED_THINK_RE.sub("", cleaned)
    cleaned = _UNCLOSED_CHANNEL_THOUGHT_RE.sub("", cleaned)
    cleaned = _LEADING_ORPHAN_CHANNEL_END_RE.sub("", cleaned)
    return cleaned.strip()


def clean_answer(text: str) -> str:
    """Clean final assistant prose across all front doors."""
    return strip_model_thought_tags(text)


def _trim_trailing_marker_prefix(text: str) -> str:
    """Trim a partial trailing thought/tool marker prefix while streaming."""
    lower = text.lower()
    max_trim = 0
    for marker in _DRAFT_TRAILING_PREFIX_MARKERS:
        limit = min(len(marker) - 1, len(lower))
        for size in range(limit, 0, -1):
            if lower.endswith(marker[:size]):
                if size > max_trim:
                    max_trim = size
                break
    return text[:-max_trim] if max_trim else text


def format_live_event(**fields: Any) -> str:
    """Serialize a structured live-telemetry line for GUI Ask clients."""
    return LIVE_EVENT_PREFIX + json.dumps(fields, ensure_ascii=False, separators=(",", ":"))


def strip_live_events(text: str) -> str:
    """Remove structured live-telemetry lines from plain progress/fallback text."""
    return "\n".join(
        line.rstrip("\r") for line in str(text or "").split("\n")
        if not line.startswith(LIVE_EVENT_PREFIX)
    ).strip()


def _short_domain(url: str) -> str:
    host = urlsplit(str(url or "").strip()).netloc.lower()
    if host.startswith("www."):
        host = host[4:]
    return host or "source"


class DraftStreamFilter:
    """Sanitize incremental assistant text deltas for live draft display.

    Strips ``<think>...</think>`` and Gemma 4 ``<|channel>thought...<channel|>``
    blocks, holds back while an unclosed thought block is streaming, and halts
    draft emission if raw tool-call protocol appears.
    """

    def __init__(self, min_interval_s: float = 0.06):
        self.min_interval_s = float(min_interval_s)
        self._raw = ""
        self._last_sent = ""
        self._last_at = 0.0
        self._suppressed = False
        self.in_thinking = False

    def reset(self) -> None:
        self._raw = ""
        self._last_sent = ""
        self._last_at = 0.0
        self._suppressed = False
        self.in_thinking = False

    def feed(self, delta: str, *, force: bool = False) -> Optional[str]:
        if self._suppressed or not delta:
            return None
        self._raw += delta
        cleaned = _CLOSED_THINK_RE.sub("", self._raw)
        cleaned = _CLOSED_CHANNEL_THOUGHT_RE.sub("", cleaned)
        cleaned = _LEADING_ORPHAN_CHANNEL_END_RE.sub("", cleaned)
        lower = cleaned.lower()
        think_idx = lower.find("<think")
        channel_match = re.search(r"<\|channel>\s*thought\b", lower)
        channel_idx = channel_match.start() if channel_match else -1
        open_indices = [idx for idx in (think_idx, channel_idx) if idx >= 0]
        if open_indices:
            self.in_thinking = True
            cleaned = cleaned[:min(open_indices)]
        else:
            cleaned = _trim_trailing_marker_prefix(cleaned)
            self.in_thinking = False
        lower_clean = cleaned.lower()
        for marker in ("<tool_call", "<|tool_call", "<|call:", "<function=", "```tool_call"):
            idx = lower_clean.find(marker)
            if idx >= 0:
                cleaned = cleaned[:idx]
                self._suppressed = True
                break
        if has_tool_protocol(cleaned):
            self._suppressed = True
            return None
        visible = cleaned.strip()
        if not visible or visible == self._last_sent:
            return None
        now = time.monotonic()
        if not force and (now - self._last_at) < self.min_interval_s:
            return None
        self._last_sent = visible
        self._last_at = now
        return visible


def summarize_tool_finding(name: str, args: Optional[Mapping[str, Any]], output: str, *,
                           document_result: Any = None) -> str:
    """Summarize a completed tool result into one concise English status line."""
    raw = str(output or "")
    from .i18n import is_tool_error
    if not raw or is_tool_error(raw):
        return ""
    body = raw.split(SOURCE_INSTRUCTIONS_SEPARATOR, 1)[0]
    params = args if isinstance(args, Mapping) else {}
    if name == "web_search":
        read_part = body.split(SEARCH_PREVIEWS_SEPARATOR, 1)[0]
        urls = _SOURCE_LINE_RE.findall(read_part)
        if urls:
            domains = list(dict.fromkeys(_short_domain(url) for url in urls))
            return t("ask.finding.web_search_read", count=len(urls),
                     domains=", ".join(domains[:2]))
        hits = len(re.findall(r"https?://\S+", body))
        if hits:
            return t("ask.finding.web_search_hits", count=hits)
        return t("ask.finding.web_search_empty")
    if name == "web_fetch":
        match = _SOURCE_LINE_RE.search(body)
        url = match.group(1) if match else str(params.get("url") or "")
        words = len(body.split())
        return t("ask.finding.web_fetch", domain=_short_domain(url), words=words)
    if name == "document_read":
        path_value = str(params.get("path") or "")
        if isinstance(document_result, Mapping):
            path_value = str(document_result.get("path") or path_value)
            pages = int(document_result.get("pages_read") or document_result.get("pages") or 0)
        else:
            pages = 0
        filename = Path(path_value).name if path_value else "document"
        words = len(body.split())
        if pages > 0:
            return t("ask.finding.document_read_pages", name=filename, pages=pages, words=words)
        return t("ask.finding.document_read", name=filename, words=words)
    if name == "power_status":
        if body.startswith("Testmodus:"):
            return t("ask.finding.power_status_dev")
        match = _SURPLUS_RE.search(body)
        if match:
            try:
                val = int(round(float(match.group(1))))
                return t("ask.finding.power_status_surplus", surplus=f"{val:+d}")
            except ValueError:
                pass
        return t("ask.finding.power_status")
    if name == "system_status":
        return t("ask.finding.system_status")
    if name == "memory_search":
        lines = [line for line in body.splitlines() if line.strip().startswith(("[", "-", "1.", "•"))]
        count = len(lines) if lines else (0 if "keine" in body.lower() else 1)
        return t("ask.finding.memory_search", count=count)
    if name == "memory_save":
        return t("ask.finding.memory_save")
    if name == "note_write":
        from .tools import safe_note_name
        note_name = safe_note_name(str(params.get("name") or ""))
        words = len(str(params.get("text") or "").split())
        return t("ask.finding.note_write", name=note_name, words=words)
    if name == "note_read":
        from .tools import safe_note_name
        return t("ask.finding.note_read", name=safe_note_name(str(params.get("name") or "")))
    if name == "note_list":
        count = len(re.findall(r"\.md\b", body))
        return t("ask.finding.note_list", count=count)
    if name == "workspace_list":
        match = re.search(r"\((\d+)\s+Treffer\)", body)
        if match:
            count = int(match.group(1))
        else:
            count = sum(1 for line in body.splitlines() if line.strip().startswith("- "))
        return t("ask.finding.note_list", count=count)
    if name == "workspace_read":
        first_line = body.splitlines()[0].strip() if body.strip() else ""
        match = re.match(r"^Notiz\s+\S+:\s*(.+?)\s+\(Rev\s+\d+\)", first_line)
        label = (match.group(1).strip() if match else "") or str(params.get("memo_id") or "workspace")
        return t("ask.finding.note_read", name=label[:80])
    if name == "workspace_write":
        from .edgeever_bridge import parse_workspace_receipt
        receipt = parse_workspace_receipt(body)
        label = (
            str(params.get("title") or "").strip()
            or (receipt["memo_id"] if receipt else "")
            or str(params.get("memo_id") or "workspace")
        )
        words = len(str(params.get("content") or "").split())
        return t("ask.finding.note_write", name=label[:80], words=words)
    if name == "current_time":
        return t("ask.finding.current_time")
    if name == "document_export":
        fmt = str(params.get("format") or "file").upper()
        return t("ask.finding.document_export", format=fmt)
    if name == "dossier_settings":
        return t("ask.finding.dossier_settings")
    if name == "browser_open":
        return t("ask.finding.browser_open", domain=_short_domain(str(params.get("url") or "")))
    return ""


def format_answer_sources(value: Any, *, markdown: bool = False) -> str:
    from .answer_sources import clean_sources

    lines = []
    for index, source in enumerate(clean_sources(value), 1):
        number = source.get("number", index)
        url = source["url"]
        title = source["title"].replace("[", "(").replace("]", ")")
        label = f"[{title}](<{url}>)" if markdown else f"{title} — {url}"
        line = f"[{number}] {label}"
        for key, name in (("image_url", "ask.source_photo"), ("video_url", "ask.source_video")):
            if location := source.get(key):
                label = t(name)
                line += (f" · [{label}](<{location}>)" if markdown
                         else f"\n    {label} — {location}")
        lines.append(line)
    return "\n".join([t("ask.sources"), *lines]) if lines else ""


_ANY_THOUGHT_MARKER_RE = re.compile(
    r"<\s*think\b|<\|channel>\s*thought\b|^\s*<channel\|>", re.IGNORECASE
)


def answer_with_sources(answer: str, sources: Any, *, markdown: bool = False) -> str:
    text = str(answer or "")
    cleaned = clean_answer(text) if _ANY_THOUGHT_MARKER_RE.search(text) else text
    references = format_answer_sources(sources, markdown=markdown)
    return f"{cleaned}\n\n{references}" if references else cleaned


def sanitize_out_of_range_citations(
    answer: str,
    max_source: int,
    *,
    valid_numbers: Optional[Collection[int]] = None,
) -> Tuple[str, List[int]]:
    """Strip phantom ``[n]`` citation brackets outside verified sources.

    Pure and idempotent. Returns ``(sanitized_answer, removed_numbers)`` where
    ``removed_numbers`` is sorted and deduplicated. Valid numbers inside a
    mixed citation like ``[1, 4]`` are preserved as ``[1]``; orphaned lead-ins
    such as ``Quelle: [2]`` or ``Die Quellenlage: [2].`` are cleaned cleanly.
    """
    text = str(answer or "")
    if not text:
        return "", []
    ceiling = max(0, int(max_source or 0))
    allowed = (
        {int(n) for n in valid_numbers if type(n) is int and n >= 1}
        if valid_numbers is not None
        else set(range(1, ceiling + 1))
    )
    removed: set[int] = set()

    def _sanitize_prose_segment(segment: str) -> str:
        def _replace(match: re.Match[str]) -> str:
            if _LIST_LITERAL_PREFIX_RE.search(segment[:match.start()]):
                return match.group(0)
            kept: List[str] = []
            changed = False
            for raw_num in match.group(1).split(","):
                token = raw_num.strip()
                if not token.isdigit():
                    continue
                num = int(token)
                if num in allowed:
                    kept.append(str(num))
                else:
                    removed.add(num)
                    changed = True
            if not changed:
                return match.group(0)
            return f"[{', '.join(kept)}]" if kept else ""

        return _CITATION_GROUP_RE.sub(_replace, segment)

    # Preserve fenced code blocks and inline code spans untouched.
    parts: List[str] = []
    pos = 0
    for code_match in _CODE_SPAN_RE.finditer(text):
        parts.append(_sanitize_prose_segment(text[pos:code_match.start()]))
        parts.append(code_match.group(0))
        pos = code_match.end()
    parts.append(_sanitize_prose_segment(text[pos:]))
    cleaned = "".join(parts)
    if not removed:
        return text, []

    cleaned = _ORPHAN_PAREN_CITE_RE.sub("", cleaned)
    lines: List[str] = []
    in_fence = False
    for raw_line in cleaned.splitlines():
        if raw_line.lstrip().startswith("```"):
            in_fence = not in_fence
            lines.append(raw_line)
            continue
        if in_fence:
            lines.append(raw_line)
            continue
        line = _ORPHAN_INLINE_CITE_TAIL_RE.sub("", raw_line)
        line = _TRAILING_CITE_LABEL_RE.sub("", line)
        line = re.sub(r"[ \t]{2,}", " ", line)
        line = re.sub(r"[ \t]+([.,;:!?])", r"\1", line)
        line = line.strip()
        if not line and not raw_line.strip():
            lines.append("")
        elif line:
            lines.append(line)
    # Collapse runs of >2 blank lines while preserving paragraph spacing.
    out = re.sub(r"\n{3,}", "\n\n", "\n".join(lines)).strip()
    return out, sorted(removed)


def is_short_draft(path: Path) -> bool:
    from .work_checkpoint import SHORT_DRAFT_LABEL

    try:
        with path.open(encoding="utf-8") as note:
            return note.readline(len(SHORT_DRAFT_LABEL) + 1).rstrip("\n") == SHORT_DRAFT_LABEL
    except (OSError, UnicodeError):
        return False


def format_work_status(work: Optional[Mapping[str, Any]], *, excerpts: bool = True) -> str:
    """Render a tracked work checkpoint as a readable status summary."""
    from .work_checkpoint import work_status

    status = work_status(work) if isinstance(work, dict) else None
    if not status:
        return ""
    if status.get("kind") == "dossier":
        total = int(status.get("total") or 0)
        done = int(status.get("done") or 0)
        written = int(status.get("written") or 0)
        unit = t("work.unit.words") if status.get("unit") == "words" else t("work.unit.characters")
        stage = t(f"work.stage.{status.get('stage') or 'requested'}")
        lines = [t("work.status.dossier", done=done, total=total, written=written, unit=unit, stage=stage)]
        for item in status.get("sections", []):
            index = int(item.get("index") or 0)
            heading = str(item.get("heading") or "").strip() or t("work.section.untitled")
            state = str(item.get("status") or "planned")
            if state == "done":
                length = int(item.get("length") or 0)
                line = t("work.status.section_done", index=index, heading=heading, length=length, unit=unit)
                excerpt = str(item.get("excerpt") or "").strip()
                if excerpts and excerpt:
                    line += "\n    " + excerpt
            elif state == "open":
                line = t("work.status.section_open", index=index, heading=heading)
            else:
                line = t("work.status.section_planned", index=index, heading=heading)
            lines.append(line)
        if status.get("note"):
            lines.append(t("work.status.note", name=status["note"]))
        last_error = status.get("last_error")
        if isinstance(last_error, dict) and last_error.get("message"):
            lines.append(t("work.status.last_error", message=str(last_error["message"])))
        return "\n".join(lines)

    # Generic (non-dossier) work.
    stage = t(f"work.stage.{status.get('stage') or 'requested'}")
    lines = [t("work.status.generic", stage=stage)]
    for step in status.get("steps", []):
        marker = "x" if step in set(status.get("done_steps") or []) else " "
        lines.append(f"  [{marker}] {step}")
    if status.get("note"):
        lines.append(t("work.status.note", name=status["note"]))
    last_error = status.get("last_error")
    if isinstance(last_error, dict) and last_error.get("message"):
        lines.append(t("work.status.last_error", message=str(last_error["message"])))
    return "\n".join(lines)


def format_wait(seconds: Any) -> str:
    """Format a Retry-After duration for people."""
    try:
        sec = int(round(float(seconds)))
    except (TypeError, ValueError, OverflowError):
        return ""
    if sec <= 0:
        return ""
    if sec < 90:
        return t("power.wait.seconds", seconds=sec)
    minutes = max(1, round(sec / 60))
    return t("power.wait.minutes", minutes=minutes)


def scheduler_summary(status: Mapping[str, Any]) -> str:
    state = status.get("state")
    keys = {
        "stopped": "tasks.scheduler.stopped",
        "checking": "tasks.scheduler.checking",
        "idle": "tasks.scheduler.idle",
        "queued": "tasks.scheduler.queued",
        "queue_error": "tasks.scheduler.queue_error",
        "gate_unavailable": "tasks.scheduler.gate",
        "waiting_for_power": "tasks.scheduler.power",
        "running": "tasks.scheduler.running",
        "retrying": "tasks.scheduler.retry",
    }
    message = t(keys.get(state, "tasks.scheduler.unknown"), id=status.get("task_id", ""))
    if status.get("scope") == "model3d":
        return t("tasks.scheduler.scope_model3d", status=message)
    return message


def explain_power_reason(reason: str) -> str:
    """Render a Powergate reason in plain English."""
    text = (reason or "").strip()
    low = text.lower()
    if not low:
        return t("power.unknown")
    if "development mode" in low or "phantom" in low:
        return t("power.reason.development")
    if "no production" in low and "battery below floor" in low:
        return t("power.reason.no_production_and_floor")
    if "no production" in low:
        return t("power.reason.no_production")
    if "battery below floor" in low:
        return t("power.reason.battery_floor")
    if "stale power signal" in low or "missing" in low or "unreachable" in low:
        return t("power.reason.stale_signal")
    if "does not cover" in low and "voice" in low:
        return t("power.reason.voice_not_covered")
    if "alongside active model requests" in low:
        return t("power.reason.busy")
    if "busy" in low:
        return t("power.reason.busy")
    if "background" in low and "budget" in low:
        return t("power.reason.background_budget")
    if "background" in low:
        return t("power.reason.background_waiting")
    if "not enough surplus" in low or "insufficient surplus" in low or "below" in low:
        return t("power.reason.little_surplus")
    if ("large" in low or "batch" in low) and ("cover" in low or "surplus" in low):
        return t("power.reason.full_sun")
    if "battery buffer" in low:
        return t("power.reason.battery_buffer")
    if "cheap" in low or "tariff" in low or "price" in low:
        return t("power.reason.cheap_tariff")
    if "small" in low and ("cover" in low or "surplus" in low):
        return t("power.reason.enough")
    if "allowed" in low or "granted" in low or "ok" in low:
        return t("power.reason.enough")
    return text


def explain_api_error(code: str, message: str = "") -> Tuple[str, str]:
    """Return ``(headline, actionable_tip)`` in plain German for session API errors."""
    # Every code names the same keys: <surface>.headline and <surface>.tip.
    prefixes = {
        "power_insufficient": "insufficient",
        "power_busy": "busy",
        "power_unavailable": "gate",
        "asr_unreachable": "asr",
        "tts_unreachable": "tts",
        "brain_unreachable": "brain",
    }
    prefix = prefixes.get(code)
    if prefix:
        return (t("error.%s.headline" % prefix), t("error.%s.tip" % prefix))
    return (message or t("error.unknown.headline"), t("error.unknown.tip"))


def explain_http_reply(status: int, payload: Any,
                       headers: Optional[Mapping[str, Any]] = None) -> str:
    """Render a Powergate HTTP response or refusal."""
    hdrs = headers or {}
    if status == 200:
        return clean_answer(extract_choice_text(payload)) or t("http.empty_assistant")
    error = (payload or {}).get("error", {}) if isinstance(payload, dict) else {}
    kind = error.get("type", "")
    wait = format_wait(hdrs.get("Retry-After"))
    retry = t("http.retry_wait", wait=wait) if wait else ""
    if kind == "capacity":
        return t("http.capacity", retry=retry)
    if kind == "power_busy":
        return t("http.power_busy")
    if status == 429:
        return t("http.voice_busy", retry=retry)
    if kind == "power":
        reason = explain_power_reason(error.get("message", "")).rstrip(".")
        return t("http.power", reason=reason, retry=retry)
    if kind == "power_budget":
        return t("http.power_budget", message=error.get("message", ""), retry=retry)
    if kind == "session":
        return t("http.session", message=error.get("message", t("http.session.short")))
    if kind == "unavailable":
        return t("http.unavailable",
                 message=error.get("message", t("http.unavailable.short")))
    if kind == "timeout":
        return t("http.timeout")
    if kind == "empty_assistant":
        return t("http.empty_assistant")
    if kind == "output_limit":
        return t("http.output_limit")
    if kind == "model_loading" or error.get("code") == "model_loading" or error.get("loading") is True:
        wait = format_wait(hdrs.get("Retry-After") or error.get("retry_after_s"))
        retry = t("http.retry_wait", wait=wait) if wait else ""
        return t("http.model_loading", retry=retry)
    if kind in ("context_window", "context_unavailable"):
        return t("http." + kind)
    if kind == "tool_protocol_output":
        return t("http.tool_protocol")
    if kind == "upstream":
        return t("http.upstream", message=error.get("message", "upstream"))
    if status == 503:
        raw_msg = str(error.get("message", "")).strip()
        friendly_reason = explain_power_reason(raw_msg) if raw_msg else t("http.gate_waits")
        return t("http.gated", reason=friendly_reason.rstrip("."), retry=retry)
    return t("http.unexpected", status=status, payload=error.get("message", payload))


def summarize_power_state(power: Mapping[str, Any]) -> Dict[str, Any]:
    """Normalize a ``/power`` payload into display-ready household fields."""
    signals = power.get("signals") or {}
    decision = power.get("decision") or {}
    vision = power.get("vision") or {}
    voice = power.get("voice") or {}
    energy = power.get("energy") or {}

    pv_w = float(signals.get("pv_w", 0) or 0)
    load_w = float(signals.get("load_w", 0) or 0)
    charge_w = float(signals.get("battery_charge_w", 0) or 0)
    soc = signals.get("battery_soc")
    surplus_w = float(decision.get("surplus_w", 0) or 0)
    allowed = bool(decision.get("allowed"))
    tier = str(decision.get("tier", "idle"))
    voice_busy = bool(voice.get("busy"))
    voice_ok = bool(voice.get("allowed")) and not voice_busy
    voice_seconds = int(voice.get("seconds", 0) or 0)
    vision_configured = "allowed" in vision
    vision_ok = bool(vision.get("allowed"))
    vision_reason = ("" if vision_ok else
                     explain_power_reason(str(vision.get("reason", ""))))
    vision_wait = ("" if vision_ok else format_wait(vision.get("retry_after_s")))

    dev_mode = str(power.get("mode", "")).strip().lower() == "off"
    if dev_mode:
        icon = "🧪"
        headline = t("power.headline.dev")
    elif allowed and voice_ok:
        icon = "☀️"
        headline = t("power.headline.full")
    elif allowed:
        icon = "⛅"
        headline = t("power.headline.ready")
    else:
        icon = "🌙"
        headline = t("power.headline.pause")

    return {
        "icon": icon,
        "headline": headline,
        "dev_mode": dev_mode,
        "simulated": power.get("source") == "simulated",
        "pv_w": pv_w,
        "load_w": load_w,
        "charge_w": charge_w,
        "soc": soc,
        "surplus_w": surplus_w,
        "allowed": allowed,
        "tier": tier,
        "voice_configured": "allowed" in voice,
        "voice_busy": voice_busy,
        "voice_image_busy": voice.get("image_busy") is True,
        "voice_ok": voice_ok,
        "voice_minutes": max(1, voice_seconds // 60) if voice_ok and voice_seconds else 0,
        "reason": explain_power_reason(str(decision.get("reason", ""))),
        "voice_reason": (t("power.reason.busy") if voice_busy else
                         explain_power_reason(str(voice.get("reason", "")))),
        "wait": format_wait(decision.get("retry_after_s")),
        "vision_configured": vision_configured,
        "vision_ok": vision_ok,
        "vision_code": str(vision.get("code") or "") if vision_configured else "",
        "vision_reason": vision_reason,
        "vision_wait": vision_wait,
        "budget_wh": energy.get("budget_wh"),
        "used_wh": energy.get("used_wh"),
    }
