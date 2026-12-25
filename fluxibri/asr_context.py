"""Validated ASR metadata, hotword normalization, and safe prompt hints.

Speech recognizers return ``{"text": "..."}`` and may attach optional
paralinguistic or quality fields (``lang``, ``confidence``, ``duration_s``,
``speaker``, ``tone``, ``events``).  Nothing raw from an ASR payload is ever
interpolated into a system or turn prompt: only strictly whitelisted enum
values produce compact instruction strings via ``model_text``.
"""

from __future__ import annotations

import math
import os
from pathlib import Path
import re
from typing import Any, Dict, Iterable, List, Mapping, Optional, Tuple

from .config import default_prompts_dir
from .ui_strings import model_text

ALLOWED_LANGS: Dict[str, str] = {
    "de": "German",
    "en": "English",
    "fr": "French",
    "es": "Spanish",
    "it": "Italian",
    "nl": "Dutch",
    "tr": "Turkish",
    "pl": "Polish",
    "ru": "Russian",
    "zh": "Chinese",
    "ja": "Japanese",
    "ko": "Korean",
}
ALLOWED_TONES = frozenset({
    "neutral", "happy", "sad", "angry", "frustrated",
    "hurried", "calm", "whisper",
})
ALLOWED_EVENTS = frozenset({
    "noise", "music", "laughter", "cough", "applause",
    "sigh", "crying", "overlapping_speech",
})
_SPEAKER_RE = re.compile(r"^[a-z0-9_-]{1,24}$")
_CONCISE_TONES = frozenset({"angry", "frustrated", "hurried", "whisper"})
_UNCERTAIN_EVENTS = frozenset({"noise", "overlapping_speech"})
LOW_CONFIDENCE_THRESHOLD = 0.55

DEFAULT_HOTWORDS: Tuple[str, ...] = (
    "Fluxibri",
    "Powergate",
    "PxlTshirt",
    "DeskDive",
    "Tailscale",
    "ThinkPad",
    "Jetson",
    "Raspberry Pi",
    "ROCm",
)


def _finite_float(value: Any) -> Optional[float]:
    if type(value) not in (int, float):
        return None
    number = float(value)
    if not math.isfinite(number):
        return None
    return number


def _normalize_lang(value: Any) -> Optional[str]:
    if not isinstance(value, str):
        return None
    code = value.strip().lower().replace("_", "-").split("-", 1)[0]
    return code if code in ALLOWED_LANGS else None


def parse_asr_payload(payload: Any) -> Tuple[str, Dict[str, Any]]:
    """Return ``(text, safe_metadata)`` from an ASR JSON dict or legacy string."""
    if isinstance(payload, str):
        return payload.strip(), {}
    if not isinstance(payload, Mapping):
        return "", {}
    raw_text = payload.get("text")
    text = raw_text.strip() if isinstance(raw_text, str) else ""
    meta: Dict[str, Any] = {}

    lang = _normalize_lang(payload.get("lang") or payload.get("language"))
    if lang:
        meta["lang"] = lang

    confidence = _finite_float(payload.get("confidence"))
    if confidence is not None:
        meta["confidence"] = round(min(1.0, max(0.0, confidence)), 3)

    duration = _finite_float(payload.get("duration_s"))
    if duration is not None and 0.0 <= duration <= 600.0:
        meta["duration_s"] = round(duration, 3)

    raw_speaker = payload.get("speaker")
    if isinstance(raw_speaker, str):
        speaker = raw_speaker.strip().lower()
        if speaker and speaker != "unknown" and _SPEAKER_RE.match(speaker):
            meta["speaker"] = speaker

    raw_tone = payload.get("tone") or payload.get("emotion")
    if isinstance(raw_tone, str):
        tone = raw_tone.strip().lower()
        if tone in ALLOWED_TONES:
            meta["tone"] = tone

    raw_events = payload.get("events")
    if isinstance(raw_events, (list, tuple)):
        events = []
        seen = set()
        for item in raw_events:
            if not isinstance(item, str):
                continue
            event = item.strip().lower()
            if event in ALLOWED_EVENTS and event not in seen:
                seen.add(event)
                events.append(event)
        if events:
            meta["events"] = tuple(events)

    return text, meta


def load_hotwords() -> Tuple[str, ...]:
    """Load default canonical household terms plus optional user overrides."""
    words: List[str] = list(DEFAULT_HOTWORDS)
    seen = {word.casefold() for word in words}
    env_raw = os.environ.get("FLUXIBRI_ASR_HOTWORDS", "")
    candidates: List[str] = [part.strip() for part in env_raw.split(",") if part.strip()]
    path = default_prompts_dir().parent / "hotwords.txt"
    if path.is_file():
        try:
            for line in path.read_text(encoding="utf-8").splitlines():
                cleaned = line.strip()
                if cleaned and not cleaned.startswith("#"):
                    candidates.append(cleaned)
        except OSError:
            pass
    for word in candidates:
        if len(word) <= 64 and word.casefold() not in seen:
            seen.add(word.casefold())
            words.append(word)
    return tuple(words)


def apply_hotwords(text: str, hotwords: Optional[Iterable[str]] = None) -> str:
    """Restore canonical casing for known household and product terms."""
    if not text:
        return ""
    terms = tuple(hotwords) if hotwords is not None else DEFAULT_HOTWORDS
    result = text
    for term in sorted((t.strip() for t in terms if t and t.strip()), key=len, reverse=True):
        pattern = re.compile(r"(?<!\w)" + re.escape(term) + r"(?!\w)", flags=re.IGNORECASE)
        result = pattern.sub(lambda _match, canonical=term: canonical, result)
    return result


def asr_prompt_hint(meta: Optional[Mapping[str, Any]], *,
                    default_lang: str = "de") -> str:
    """Build one compact, whitelisted turn hint from validated ASR metadata.

    Returns an empty string for clean default-language speech so normal turns
    pay zero extra tokens.
    """
    if not isinstance(meta, Mapping) or not meta:
        return ""
    hints: List[str] = []
    default_code = _normalize_lang(default_lang) or "de"
    lang = _normalize_lang(meta.get("lang"))
    if lang and lang != default_code:
        hints.append(model_text("voice.asr_hint.lang", language=ALLOWED_LANGS[lang]))

    confidence = _finite_float(meta.get("confidence"))
    events = meta.get("events") or ()
    event_set = {e for e in events if isinstance(e, str) and e in ALLOWED_EVENTS}
    if ((confidence is not None and 0.0 <= confidence < LOW_CONFIDENCE_THRESHOLD)
            or bool(event_set & _UNCERTAIN_EVENTS)):
        hints.append(model_text("voice.asr_hint.uncertain"))

    raw_tone = meta.get("tone")
    if isinstance(raw_tone, str) and raw_tone in _CONCISE_TONES:
        hints.append(model_text("voice.asr_hint.concise"))

    return " ".join(part for part in hints if part).strip()


def asr_log_fields(meta: Optional[Mapping[str, Any]]) -> Dict[str, Any]:
    """Return safe structured observability fields for ``obs.info``."""
    if not isinstance(meta, Mapping):
        return {}
    fields: Dict[str, Any] = {}
    if meta.get("lang"):
        fields["asr_lang"] = meta["lang"]
    if meta.get("confidence") is not None:
        fields["asr_confidence"] = meta["confidence"]
    if meta.get("duration_s") is not None:
        fields["asr_duration_s"] = meta["duration_s"]
    if meta.get("tone"):
        fields["asr_tone"] = meta["tone"]
    if meta.get("events"):
        fields["asr_events"] = ",".join(meta["events"])
    return fields
