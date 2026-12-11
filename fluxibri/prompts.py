"""Central prompt and persona loader for Fluxibri.

System prompts and voice personas live as plain text files in ``prompts/``
(with optional user-local overrides in ``~/.fluxibri/prompts/`` or
``$FLUXIBRI_PROMPTS_DIR``), so tone, persona, and guardrails are never
hardcoded across individual front doors or runtimes.
"""

from __future__ import annotations

import datetime as _datetime
import os
from pathlib import Path
import re
from typing import Any, List, Mapping, Optional

from .config import default_prompts_dir, repo_root
from .search_core import dated_opening_request, fold_text
from .task_profile import long_output_requested

REPO_PROMPTS_DIR = repo_root() / "prompts"
DEFAULT_PERSONA_ID = "guenther"

_PERSONA_ALIASES = {
    "guenther": "guenther",
    "günther": "guenther",
    "default": "guenther",
}

_PERSONA_DISPLAY_NAMES = {
    "guenther": "Günther",
    "günther": "Günther",
    "default": "Günther",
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


_WEEKDAYS_DE = (
    "Montag", "Dienstag", "Mittwoch", "Donnerstag",
    "Freitag", "Samstag", "Sonntag",
)


def _render_template(template: str,
                     variables: Optional[Mapping[str, Any]] = None,
                     today: Optional[_datetime.date] = None) -> str:
    now = _datetime.datetime.now()
    day = today or now.date()
    context = {
        "date": day.strftime("%d.%m.%Y"),
        "year": str(day.year),
        "time": now.strftime("%H:%M"),
        "weekday": _WEEKDAYS_DE[day.weekday()],
    }
    if variables:
        for key, value in variables.items():
            context[str(key)] = str(value)

    def _replace(match: re.Match[str]) -> str:
        key = match.group(1)
        return context.get(key, match.group(0))

    return _PLACEHOLDER_RE.sub(_replace, template).strip()


def load_prompt(name: str, *,
                variables: Optional[Mapping[str, Any]] = None,
                today: Optional[_datetime.date] = None) -> str:
    """Load and render a named prompt file (e.g. ``ask`` or ``personas/guenther``)."""
    path = resolve_prompt_path(name)
    if path is None:
        searched = ", ".join(str(d) for d in prompt_dirs())
        raise FileNotFoundError(f"prompt {name!r} not found in: {searched}")
    raw = path.read_text(encoding="utf-8")
    return _render_template(raw, variables=variables, today=today)


def resolve_persona(value: Optional[str] = None, *,
                    today: Optional[_datetime.date] = None) -> str:
    """Resolve a persona ID to its prompt file, or preserve an inline prompt override.

    - Empty / ``guenther`` / ``günther`` / ``default`` -> ``personas/guenther.txt``
    - Any ID matching ``personas/<id>.txt`` in user or repo prompt dirs -> that file
    - Any other string -> rendered as an explicit inline prompt override
    """
    requested = str(value or "").strip()
    if not requested:
        return load_prompt(f"personas/{DEFAULT_PERSONA_ID}", today=today)
    alias = _PERSONA_ALIASES.get(requested.casefold())
    if alias:
        return load_prompt(f"personas/{alias}", today=today)
    if _SAFE_PERSONA_ID_RE.match(requested):
        path = resolve_prompt_path(f"personas/{requested.casefold()}")
        if path is not None:
            return _render_template(path.read_text(encoding="utf-8"), today=today)
    return _render_template(requested, today=today)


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
    return load_prompt("ask", today=today)


def voice_tools_prompt(*, today: Optional[_datetime.date] = None) -> str:
    return load_prompt("voice_tools", today=today)


def source_answer_prompt(*, today: Optional[_datetime.date] = None) -> str:
    return load_prompt("answer_from_sources", today=today)


def note_instructions(request: str) -> str:
    if dated_opening_request(request):
        return ("Schreibe eine kurze Notiz aus Ort und Besuchsdatum, Ergebnis, Beleg und URL. "
                "Das Datum in der Notiz ist das gefragte Besuchsdatum. "
                "Ergänze kein Abrufdatum und keine Aussagen zum Werkzeugzugriff.")
    if long_output_requested(request):
        return ("Erstelle jetzt eine belegte Kurzfassung mit höchstens 120 Wörtern und Quelllinks. "
                "Der gewünschte Langtext passt nicht in diesen einzelnen Schreibschritt. "
                "Nenne knapp die offenen Punkte. Rufe note_write genau einmal mit der Kurzfassung auf.")
    folded = fold_text(request)
    if (re.search(r"\b(?:klein\w*|kurz\w*|knapp\w*)\s+(?:dossier|bericht)\b", folded)
            and not re.search(r"\b\d+\s*(?:woerter|worten|zeichen)\b", folded)):
        return ("Für das ausdrücklich kurze Dossier genügen drei knappe, belegte Punkte. "
                "Schreibe höchstens 120 Wörter in die Notiz, dazu die Quelllinks. "
                "Erstelle die ganze kurze Notiz in einem vollständigen note_write-Aufruf.")
    return ""


def voice_pi_guard_prompt(*, today: Optional[_datetime.date] = None) -> str:
    return load_prompt("voice_pi_guard", today=today)


def capability_prompt(tool_names, *, today: Optional[_datetime.date] = None) -> str:
    from .tool_catalog import TOOL_SPECS

    enabled = frozenset(tool_names)
    capabilities = "\n".join(f"- {spec['description']}" for spec in TOOL_SPECS
                             if spec["name"] in enabled)
    return (load_prompt("voice_capability_only", today=today)
            + "\n\nKonfigurierte Werkzeuge dieses Modus:\n"
            + (capabilities or "Für diesen Modus sind keine Werkzeuge konfiguriert."))


def voice_depth_limited_prompt(*, today: Optional[_datetime.date] = None) -> str:
    return load_prompt("voice_depth_limited", today=today)


def compose_voice_system_prompt(persona_value: Optional[str] = None, *,
                                include_pi_guard: bool = False,
                                today: Optional[_datetime.date] = None) -> str:
    """Compose the full voice system prompt fresh for a session or turn."""
    parts = [
        resolve_persona(persona_value, today=today),
        voice_tools_prompt(today=today),
    ]
    if include_pi_guard:
        parts.append(voice_pi_guard_prompt(today=today))
    return "\n\n".join(part for part in parts if part)
