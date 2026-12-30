"""Central prompt and persona loader for Fluxibri.

System prompts and voice personas live as plain text files in ``prompts/``
(with optional user-local overrides in ``~/.fluxibri/prompts/`` or
``$FLUXIBRI_PROMPTS_DIR``), so tone, persona, and guardrails are never
hardcoded across individual front doors or runtimes.
"""

from __future__ import annotations

import datetime as _datetime
import hashlib
import os
from pathlib import Path
import re
from typing import Any, List, Mapping, Optional, Sequence, Tuple

from .config import configured_location, default_prompts_dir, repo_root
from .ui_strings import model_text

REPO_PROMPTS_DIR = repo_root() / "prompts"
DEFAULT_PERSONA_ID = "default"

_PERSONA_ALIASES = {
    "default": "default",
    "assistant": "default",
    "fluxibri": "default",
    "fluxibri-voice": "default",
    "voice": "default",
}

_PERSONA_DISPLAY_NAMES = {
    "default": "Fluxibri Voice",
    "assistant": "Fluxibri Voice",
    "fluxibri": "Fluxibri Voice",
    "fluxibri-voice": "Fluxibri Voice",
    "voice": "Fluxibri Voice",
}

_SAFE_NAME_RE = re.compile(r"^[A-Za-z0-9._/-]+$")
_SAFE_PERSONA_ID_RE = re.compile(r"^[A-Za-z0-9_-]{1,40}$")
_PLACEHOLDER_RE = re.compile(r"\{([a-zA-Z_][a-zA-Z0-9_]*)\}")


def prompt_dirs() -> List[Path]:
    """Search path in precedence order: env override, user dir, repo defaults."""
    dirs: List[Path] = []
    env_override = os.environ.get("FLUXIBRI_PROMPTS_DIR", "").strip()
    if env_override:
        dirs.append(Path(env_override).expanduser())
    user_dir = default_prompts_dir()
    if user_dir not in dirs:
        dirs.append(user_dir)
    if REPO_PROMPTS_DIR not in dirs:
        dirs.append(REPO_PROMPTS_DIR)
    return dirs


def _normalize_rel_path(name: str) -> Path:
    cleaned = name.strip().lstrip("/")
    if not cleaned or ".." in Path(cleaned).parts or not _SAFE_NAME_RE.match(cleaned):
        raise ValueError(f"invalid prompt name: {name!r}")
    if not cleaned.endswith(".txt"):
        cleaned += ".txt"
    return Path(cleaned)


def resolve_prompt_path(name: str) -> Optional[Path]:
    """Return the highest-precedence existing file for ``name``, or ``None``."""
    rel = _normalize_rel_path(name)
    for base in prompt_dirs():
        candidate = base / rel
        if candidate.is_file():
            return candidate
    return None


_UNSET: Any = object()


def _location_context(location: Any = _UNSET) -> Tuple[str, str]:
    loc = configured_location() if location is _UNSET else location
    if not isinstance(loc, Mapping):
        return "", ""
    city = " ".join(str(loc.get("city") or "").split()).strip()
    if city:
        return city, f"Konfigurierter Installationsstandort: {city}"
    lat, lon = loc.get("lat"), loc.get("lon")
    if (not isinstance(lat, bool) and isinstance(lat, (int, float))
            and not isinstance(lon, bool) and isinstance(lon, (int, float))):
        coords = f"{float(lat):.2f}, {float(lon):.2f}"
        return coords, f"Konfigurierter Installationsstandort: {coords}"
    return "", ""


def _render_template(template: str,
                     variables: Optional[Mapping[str, Any]] = None,
                     today: Optional[_datetime.date] = None,
                     now: Optional[_datetime.datetime] = None,
                     location: Any = _UNSET,
                     include_clock: bool = True) -> str:
    context: dict[str, str] = {}
    if include_clock:
        stamp = now or _datetime.datetime.now()
        day = today or stamp.date()
        tomorrow = day + _datetime.timedelta(days=1)
        location_label, location_line = _location_context(location)
        context.update({
            "date": day.strftime("%d.%m.%Y"),
            "year": str(day.year),
            "time": stamp.strftime("%H:%M"),
            "weekday": model_text(f"time.weekday.{day.weekday()}"),
            "tomorrow_date": tomorrow.strftime("%d.%m.%Y"),
            "tomorrow_weekday": model_text(f"time.weekday.{tomorrow.weekday()}"),
            "location": location_label,
            "location_line": location_line,
        })
    if variables:
        for key, value in variables.items():
            context[str(key)] = str(value)

    def _replace(match: re.Match[str]) -> str:
        key = match.group(1)
        return context.get(key, match.group(0))

    return _PLACEHOLDER_RE.sub(_replace, template).strip()


def load_prompt(name: str, *,
                variables: Optional[Mapping[str, Any]] = None,
                today: Optional[_datetime.date] = None,
                now: Optional[_datetime.datetime] = None,
                location: Any = _UNSET,
                include_clock: bool = True) -> str:
    """Load and render a named prompt file (e.g. ``ask`` or ``personas/default``)."""
    path = resolve_prompt_path(name)
    if path is None:
        searched = ", ".join(str(d) for d in prompt_dirs())
        raise FileNotFoundError(f"prompt {name!r} not found in: {searched}")
    raw = path.read_text(encoding="utf-8")
    return _render_template(raw, variables=variables, today=today, now=now,
                            location=location, include_clock=include_clock)


def resolve_persona(value: Optional[str] = None, *,
                    today: Optional[_datetime.date] = None,
                    include_clock: bool = True) -> str:
    """Resolve a persona ID to its prompt file, or preserve an inline prompt override.

    - Empty / ``default`` / ``assistant`` / ``fluxibri`` / ``voice`` -> ``personas/default.txt``
    - Any ID matching ``personas/<id>.txt`` in user or repo prompt dirs -> that file
    - Any other string -> rendered as an explicit inline prompt override
    """
    requested = str(value or "").strip()
    if not requested:
        return load_prompt(f"personas/{DEFAULT_PERSONA_ID}", today=today, include_clock=include_clock)
    alias = _PERSONA_ALIASES.get(requested.casefold())
    if alias:
        return load_prompt(f"personas/{alias}", today=today, include_clock=include_clock)
    if _SAFE_PERSONA_ID_RE.match(requested):
        path = resolve_prompt_path(f"personas/{requested.casefold()}")
        if path is not None:
            return _render_template(path.read_text(encoding="utf-8"), today=today, include_clock=include_clock)
    return _render_template(requested, today=today, include_clock=include_clock)


def persona_display_name(value: Optional[str] = None) -> str:
    """Human-friendly display name for the active persona in UI surfaces."""
    requested = str(value or "").strip()
    if not requested:
        return _PERSONA_DISPLAY_NAMES[DEFAULT_PERSONA_ID]
    mapped = _PERSONA_DISPLAY_NAMES.get(requested.casefold())
    if mapped:
        return mapped
    if _SAFE_PERSONA_ID_RE.match(requested):
        return requested.replace("_", " ").replace("-", " ").title()
    return "Fluxibri"


def ask_system_prompt(*, today: Optional[_datetime.date] = None) -> str:
    """Load the static Ask system prompt (clock-free by default).

    When a caller explicitly passes ``today`` against the built-in template,
    preserves the legacy date sentence for backward compatibility with older
    template callers; production Carrier assembly uses ``compose_carrier_prompt``.
    """
    include_clock = today is not None
    rendered = load_prompt(
        "ask",
        variables={"answer_guidance": load_prompt("answer", today=today, include_clock=include_clock)},
        today=today,
        include_clock=include_clock,
    )
    if today is not None and resolve_prompt_path("ask") == REPO_PROMPTS_DIR / "ask.txt":
        weekday = model_text(f"time.weekday.{today.weekday()}")
        legacy_date = f"Heute ist {weekday}, der {today.strftime('%d.%m.%Y')}."
        anchor = "Du bist Fluxibri, ein lokaler deutschsprachiger Assistent."
        if anchor in rendered and legacy_date not in rendered:
            rendered = rendered.replace(anchor, f"{anchor} {legacy_date}", 1)
    return rendered


def voice_tools_prompt(*, today: Optional[_datetime.date] = None,
                       include_clock: bool = False) -> str:
    return load_prompt("voice_tools", today=today, include_clock=include_clock or today is not None)


def source_answer_prompt(*, today: Optional[_datetime.date] = None) -> str:
    return load_prompt("answer_from_sources", today=today, include_clock=today is not None)


def voice_pi_guard_prompt(*, today: Optional[_datetime.date] = None,
                          include_clock: bool = False) -> str:
    return load_prompt("voice_pi_guard", today=today, include_clock=include_clock or today is not None)


def carrier_sha256(carrier_prompt: str) -> str:
    """Deterministic SHA-256 hex digest of a Carrier system prompt."""
    return hashlib.sha256(str(carrier_prompt or "").encode("utf-8")).hexdigest()


def compose_carrier_prompt(
    *,
    mode: str = "ask",
    persona_value: Optional[str] = None,
    include_pi_guard: bool = False,
    workspace_note: str = "",
    capsule_carrier: str = "",
    include_memory_grounding: bool = True,
    include_conversation_grounding: bool = True,
    extra_static_sections: Sequence[str] = (),
) -> str:
    """Compose the strictly clock-free, prefix-cache-invariant Carrier prompt.

    Contains ZERO ``{date}``/``{time}``/``{weekday}``/``{tomorrow_*}`` tokens,
    ZERO query-dependent recall hits, and ZERO per-turn skills or ASR hints.
    """
    parts: List[str] = []

    def _add(text: str) -> None:
        cleaned = str(text or "").strip()
        if cleaned and cleaned not in parts:
            parts.append(cleaned)

    if mode == "voice":
        _add(resolve_persona(persona_value, include_clock=False))
        _add(voice_tools_prompt(include_clock=False))
        if include_memory_grounding:
            _add(model_text("memory.grounding"))
        if include_pi_guard:
            _add(voice_pi_guard_prompt(include_clock=False))
        _add(load_prompt("answer", include_clock=False))
        _add(load_prompt("voice_answer", include_clock=False))
        if include_conversation_grounding:
            _add(model_text("conversation.grounding"))
    else:
        _add(load_prompt(
            "ask",
            variables={"answer_guidance": load_prompt("answer", include_clock=False)},
            include_clock=False,
        ))
        if include_memory_grounding:
            _add(model_text("memory.grounding"))
        if include_conversation_grounding:
            _add(model_text("conversation.grounding"))

    _add(workspace_note)
    for section in extra_static_sections:
        _add(section)
    _add(capsule_carrier)
    return "\n\n".join(parts)


def compose_residual_turn_block(
    now: Optional[_datetime.datetime] = None,
    *,
    location: Any = _UNSET,
    writing_note: bool = False,
    append_note: bool = False,
    skills: str = "",
    asr_hint: str = "",
    document_grounding: bool = False,
    residual_recall: str = "",
    extra_guidance: str = "",
) -> str:
    """Compose the volatile per-turn Residual block (attached to the trailing user message).

    Carries the live clock/date/location, per-turn workflow guidance/skills/ASR
    hints, and query-specific residual recall (excluding ``carrier_fact_ids``).
    Never mutates ``messages[0]``.
    """
    parts = [load_prompt("turn_context", now=now, location=location, include_clock=True)]
    if writing_note:
        parts.append(load_prompt("note_write", include_clock=False))
    if append_note:
        parts.append(model_text("voice.note_append"))
    if document_grounding:
        parts.append(model_text("ask.document_grounding"))
    if asr_hint and asr_hint.strip():
        parts.append(asr_hint.strip())
    if skills and skills.strip():
        parts.append(skills.strip())
    if extra_guidance and extra_guidance.strip():
        parts.append(extra_guidance.strip())
    if residual_recall and residual_recall.strip():
        parts.append(residual_recall.strip())
    return "\n\n".join(part for part in parts if part)


def turn_instructions(*, writing_note: bool = False, append_note: bool = False,
                      skills: str = "", asr_hint: str = "",
                      location: Any = _UNSET,
                      now: Optional[_datetime.datetime] = None,
                      document_grounding: bool = False,
                      residual_recall: str = "",
                      extra_guidance: str = "") -> str:
    """Compose fresh context, guidance for the workflow, and selected skills."""
    return compose_residual_turn_block(
        now,
        location=location,
        writing_note=writing_note,
        append_note=append_note,
        skills=skills,
        asr_hint=asr_hint,
        document_grounding=document_grounding,
        residual_recall=residual_recall,
        extra_guidance=extra_guidance,
    )


def voice_depth_limited_prompt(*, today: Optional[_datetime.date] = None) -> str:
    return load_prompt("voice_depth_limited", today=today, include_clock=today is not None)


def compose_voice_system_prompt(persona_value: Optional[str] = None, *,
                                include_pi_guard: bool = False,
                                today: Optional[_datetime.date] = None,
                                capsule_carrier: str = "") -> str:
    """Compose the full voice Carrier prompt (clock-free unless ``today`` is explicitly supplied)."""
    include_clock = today is not None
    parts = [
        resolve_persona(persona_value, today=today, include_clock=include_clock),
        voice_tools_prompt(today=today, include_clock=include_clock),
        model_text("memory.grounding"),
    ]
    if include_pi_guard:
        parts.append(voice_pi_guard_prompt(today=today, include_clock=include_clock))
    parts.append(load_prompt("answer", today=today, include_clock=include_clock))
    parts.append(load_prompt("voice_answer", today=today, include_clock=include_clock))
    if capsule_carrier and capsule_carrier.strip():
        parts.append(capsule_carrier.strip())
    return "\n\n".join(part for part in parts if part)
