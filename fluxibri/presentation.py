"""Shared presentation helpers for Fluxibri household UIs.

Used by the TUI (``fluxibri/tui.py``), the CLI (``fluxibri status``), and the
text front door (``harness/ask.py``) so Powergate decisions, wait times, and
error codes are explained consistently everywhere.
"""

from __future__ import annotations

from pathlib import Path
from typing import Any, Dict, Mapping, Optional, Tuple

from .ui_strings import t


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


def answer_with_sources(answer: str, sources: Any, *, markdown: bool = False) -> str:
    references = format_answer_sources(sources, markdown=markdown)
    return f"{answer}\n\n{references}" if references else answer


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
        message = (payload.get("choices") or [{}])[0].get("message", {})
        return str(message.get("content") or "").strip() or t("http.empty_assistant")
    error = (payload or {}).get("error", {}) if isinstance(payload, dict) else {}
    kind = error.get("type", "")
    wait = format_wait(hdrs.get("Retry-After"))
    retry = t("http.retry_wait", wait=wait) if wait else ""
    if kind == "capacity":
        return t("http.capacity")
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
