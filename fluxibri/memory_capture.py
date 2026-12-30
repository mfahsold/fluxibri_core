"""Pure 0 W deterministic Stage-1 bilingual (DE/EN) explicit user memory capture.

Runs strictly on explicit ``role="user"`` turns (never assistant/tool/web text),
detecting ``user_explicit`` remembers, ``user_correction`` updates/negations,
and ``preference`` / ``profile`` directives (``pinned_carrier=True``), while
rejecting questions, hypotheticals, negations, and credentials fail-closed.
"""

from __future__ import annotations

from dataclasses import dataclass
import re
from typing import Any, Dict, List, Optional
import unicodedata

from .memory_store import (
    CredentialRejectedError,
    DEFAULT_SCOPE,
    DEFAULT_USER_ID,
    MemoryStore,
    contains_credentials,
    sha256_bytes,
    sha256_text,
    validate_scope,
)

MAX_CAPTURE_CHARS = 400
MIN_CAPTURE_CHARS = 4

# Negated memory directives: user explicitly asks NOT to store.
_NEGATE_SAVE_RE = re.compile(
    r"(?i)\b(?:"
    r"don'?t\s+(?:remember|save|store|keep)|do\s+not\s+(?:remember|save|store|keep)"
    r"|never\s+(?:remember|save|store)"
    r"|nicht\s+(?:merken|speichern|abspeichern|behalten)"
    r"|(?:merke|merk|speichere|notiere)\s+(?:dir\s+)?(?:das\s+|dies\s+|es\s+)?nicht\b"
    r"|vergiss\s+(?:das|dies|es)\b"
    r")"
)

# Interrogative / question openers (fail-closed rejection).
_QUESTION_OPENER_RE = re.compile(
    r"(?i)^\s*(?:"
    r"what|who|where|when|why|which|how|whose|whom"
    r"|do\s+you|did\s+you|does|is\s+it|is\s+there|are\s+you|are\s+there"
    r"|have\s+you|has\s+it|should\s+i|could\s+you\s+tell|can\s+you\s+tell|will\s+you"
    r"|was|wer|wie|wo|woher|wohin|wann|warum|weshalb|wieso|welche[rsmn]?|ob"
    r"|hast\s+du|wei[sß]t\s+du|kennst\s+du|kannst\s+du\s+mir\s+sagen|merkst\s+du\s+dir"
    r")\b"
)

# Hypothetical / conditional / speculative cues (fail-closed rejection).
_HYPOTHETICAL_RE = re.compile(
    r"(?i)\b(?:"
    r"what\s+if|if\s+i\b|if\s+we\b|suppose|assuming|imagine|hypothetically"
    r"|maybe|perhaps|might\s+be|could\s+be|pretend|in\s+case\s+i\b"
    r"|falls\b|angenommen\b|stell\s+dir\s+vor\b|vielleicht\b|eventuell\b"
    r"|m[oö]glicherweise\b|hypothetisch\b|w[aä]re\b|w[uü]rde\b|k[oö]nnte\b|h[aä]tte\b"
    r"|wenn\s+ich\b|wenn\s+wir\b"
    r")"
)

# Explicit private-scope prefix inside an utterance.
_PRIVATE_MARKER_RE = re.compile(
    r"(?i)\b(?:privat(?:e(?:ly)?)?|vertraulich|confidential)\b"
)

# Stage-1A: Explicit user corrections (DE & EN).
_CORRECTION_RE = re.compile(
    r"(?i)^(?P<prefix>"
    r"(?:bitte\s+)?(?:korrektur|berichtigung|richtigstellung|aktualisiere|update|correction)\s*[:,-]\s*"
    r"|(?:nein|falsch|stimmt\s+nicht|das\s+stimmt\s+nicht|no|actually|that'?s\s+wrong|to\s+correct\s+that|instead)\s*[:,-]\s*"
    r"|(?:eigentlich|tats[aä]chlich|actually)\s+(?=(?:ist|sind|bin|habe|hab|haben|wohne|wohnen|arbeite|arbeiten|hei[sß]e|hei[sß]t|nutze|nutzen|verwende|verwenden|kostet|kosten|wird|werden|liegt|liegen|ich|wir|mein|meine|unser|unsere|der|die|das|es|my|i|we|our|the|it)\b)"
    r"|(?:das\s+hat\s+sich\s+ge[aä]ndert|that\s+changed)\s*[:,-]\s*"
    r")(?P<body>.+)$",
    re.DOTALL,
)

# Stage-1B: Explicit remember directives (DE & EN).
_REMEMBER_RE = re.compile(
    r"(?i)^(?P<prefix>"
    r"(?:bitte\s+)?"
    r"(?:merk(?:e)?\s+dir(?:\s+privat)?|vergiss\s+nicht|nicht\s+vergessen"
    r"|speichere(?:\s+dir)?(?:\s+privat)?(?:\s+als\s+(?:fakt|erinnerung|pr[aä]ferenz|profil))?"
    r"|notiere\s+dir|halt(?:e)?\s+fest)"
    r"|(?:please\s+)?"
    r"(?:remember(?:\s+this|\s+privately)?|don'?t\s+forget|do\s+not\s+forget"
    r"|save(?:\s+this)?(?:\s+privately)?(?:\s+to\s+memory)?|keep\s+in\s+mind|note\s+that)"
    r")\s*[:,]?\s*(?:(?:dass|that)\s+)?(?P<body>.+)$",
    re.DOTALL,
)

# Stage-1C: Standalone explicit preference rules (DE & EN) -> pinned_carrier=True.
_PREFERENCE_RE = re.compile(
    r"(?i)^(?:"
    r"(?:bitte\s+)?(?:antworte|schreibe|formuliere|sprich|erkl[aä]re|halte\s+(?:dich|antworten))"
    r"\s+(?:mir\s+)?(?:bitte\s+)?(?:immer|stets|k[uü]nftig|ab\s+sofort|grunds[aä]tzlich|kurz|knapp|ausf[uü]hrlich|auf\s+(?:deutsch|englisch))\b.+"
    r"|(?:ab\s+sofort|k[uü]nftig)\s*,?\s*(?:bitte\s+)?(?:immer|stets|nie|niemals|keine?|antworte|schreibe|nutze|verwende)\b.+"
    r"|(?:ich\s+)?(?:bevorzuge|pr[aä]feriere)\b.+"
    r"|meine\s+pr[aä]ferenz\s+ist\b.+"
    r"|(?:bitte\s+)?(?:duz(?:e)?|siez(?:e)?)\s+mich\b.*"
    r"|(?:please\s+)?(?:always|never)\s+(?:answer|reply|respond|write|format|use|keep|give|speak|explain|include|omit)\b.+"
    r"|(?:from\s+now\s+on|going\s+forward)\s*,?\s*(?:please\s+)?(?:always|never|use|answer|reply|respond|write|keep)\b.+"
    r"|(?:i\s+prefer|my\s+preference\s+is)\b.+"
    r"|keep\s+(?:your\s+)?(?:answers?|replies|responses?)\s+(?:short|concise|brief|detailed|in\s+\w+)\b.*"
    r")$",
    re.DOTALL,
)

# Semantic classifiers for body text extracted from remember/correction cues.
_BODY_IS_PREFERENCE_RE = re.compile(
    r"(?i)\b(?:"
    r"prefer|preference|always\s+(?:answer|reply|respond|use|write|keep|speak)"
    r"|never\s+(?:use|include|answer|write)"
    r"|bevorzuge|pr[aä]feriere|pr[aä]ferenz|duz(?:e)?\s+mich|siez(?:e)?\s+mich"
    r"|(?:immer|stets|k[uü]nftig|ab\s+sofort)\s+(?:kurz|knapp|auf\s+(?:deutsch|englisch)|antworten|schreiben|nutzen|verwenden)"
    r"|kurze\s+antworten|knappe\s+antworten|concise\s+answers?|short\s+answers?"
    r")\b"
)

_BODY_IS_PROFILE_RE = re.compile(
    r"(?i)\b(?:"
    r"ich\s+hei[sß]e|mein\s+name\s+ist|ich\s+wohne\s+in|ich\s+arbeite\s+als"
    r"|ich\s+bin\s+(?:gegen\s+\S+\s+)?allergisch|gegen\s+\S+\s+allergisch\s+bin|allergisch\s+(?:gegen|bin)|meine\s+allergie"
    r"|my\s+name\s+is|i\s+live\s+in|i\s+work\s+as|i\s+am\s+allergic|my\s+allergy"
    r")\b"
)

_STRIP_QUOTES = ' "\'\u201e\u201c\u201a\u2018\u2019\u00ab\u00bb'


@dataclass(frozen=True)
class CaptureCandidate:
    """One deterministic Stage-1 explicit user capture with SHA-256 provenance."""

    text: str
    category: str
    source_kind: str
    pinned_carrier: bool
    confidence: float
    quote: str
    char_start: int
    char_end: int
    quote_sha256: str
    source_sha256: str
    scope: str = DEFAULT_SCOPE

    def evidence_span(self, *, source_ref: str = "") -> Dict[str, Any]:
        return {
            "kind": "turn",
            "ref": source_ref,
            "quote": self.quote,
            "char_start": self.char_start,
            "char_end": self.char_end,
            "quote_sha256": self.quote_sha256,
        }


def _clean_captured_text(raw: str) -> str:
    text = unicodedata.normalize("NFC", raw).strip()
    text = text.strip(_STRIP_QUOTES).strip()
    text = " ".join(text.split())
    return text


def _is_rejected_utterance(text: str) -> bool:
    stripped = text.strip()
    if not stripped:
        return True
    if stripped.endswith("?") or "?" in stripped:
        return True
    if _NEGATE_SAVE_RE.search(stripped):
        return True
    if _QUESTION_OPENER_RE.match(stripped):
        return True
    if _HYPOTHETICAL_RE.search(stripped):
        return True
    return False


def _infer_scope(prefix: str, default_scope: str) -> str:
    if _PRIVATE_MARKER_RE.search(prefix):
        return "private"
    return default_scope


def extract_user_captures(
    user_text: str,
    *,
    role: str = "user",
    default_scope: str = DEFAULT_SCOPE,
    source_ref: str = "",
    raise_on_credential: bool = False,
) -> List[CaptureCandidate]:
    """Deterministically detect explicit user facts, corrections, and preferences.

    Strictly gated to ``role="user"`` turns; rejects questions, hypotheticals,
    negated directives, and credentials fail-closed.
    """
    _ = source_ref  # reserved for callers passing turn metadata symmetrically
    if role != "user":
        return []
    if not isinstance(user_text, str) or not user_text.strip() or "\x00" in user_text:
        return []
    validated_scope = validate_scope(default_scope)
    if contains_credentials(user_text):
        if raise_on_credential:
            raise CredentialRejectedError("User turn contains a credential marker")
        return []

    raw_bytes = user_text.encode("utf-8")
    source_sha = sha256_bytes(raw_bytes)
    stripped = user_text.strip()
    start_offset = user_text.find(stripped)
    end_offset = start_offset + len(stripped)

    if _is_rejected_utterance(stripped):
        return []

    candidate_text = ""
    category = "fact"
    source_kind = "user_explicit"
    pinned_carrier = False
    target_scope = validated_scope

    corr = _CORRECTION_RE.match(stripped)
    if corr:
        prefix = corr.group("prefix") or ""
        body = _clean_captured_text(corr.group("body"))
        if _is_rejected_utterance(body):
            return []
        candidate_text = body
        source_kind = "user_correction"
        target_scope = _infer_scope(prefix, validated_scope)
        if _BODY_IS_PREFERENCE_RE.search(body):
            category = "preference"
            pinned_carrier = True
        elif _BODY_IS_PROFILE_RE.search(body):
            category = "profile"
            pinned_carrier = True
        else:
            category = "correction"
            pinned_carrier = False
    else:
        rem = _REMEMBER_RE.match(stripped)
        if rem:
            prefix = rem.group("prefix") or ""
            body = _clean_captured_text(rem.group("body"))
            if _is_rejected_utterance(body):
                return []
            candidate_text = body
            source_kind = "user_explicit"
            target_scope = _infer_scope(prefix, validated_scope)
            if _BODY_IS_PREFERENCE_RE.search(body):
                category = "preference"
                pinned_carrier = True
            elif _BODY_IS_PROFILE_RE.search(body):
                category = "profile"
                pinned_carrier = True
            else:
                category = "fact"
                pinned_carrier = False
        elif _PREFERENCE_RE.match(stripped):
            candidate_text = _clean_captured_text(stripped)
            source_kind = "user_explicit"
            category = "preference"
            pinned_carrier = True
            target_scope = validated_scope
        else:
            return []

    if (not candidate_text or len(candidate_text) < MIN_CAPTURE_CHARS
            or len(candidate_text) > MAX_CAPTURE_CHARS
            or contains_credentials(candidate_text)):
        return []

    quote = user_text[start_offset:end_offset]
    return [
        CaptureCandidate(
            text=candidate_text,
            category=category,
            source_kind=source_kind,
            pinned_carrier=pinned_carrier,
            confidence=1.0,
            quote=quote,
            char_start=start_offset,
            char_end=end_offset,
            quote_sha256=sha256_text(quote),
            source_sha256=source_sha,
            scope=target_scope,
        )
    ]


def capture_user_turn(
    store: MemoryStore,
    user_text: str,
    *,
    role: str = "user",
    user_id: str = DEFAULT_USER_ID,
    scope: str = DEFAULT_SCOPE,
    source_ref: str = "",
    actor: str = "user",
    now: Optional[float] = None,
) -> List[Dict[str, Any]]:
    """Extract and persist Stage-1 captures from one explicit user turn."""
    candidates = extract_user_captures(
        user_text,
        role=role,
        default_scope=scope,
        source_ref=source_ref,
    )
    results: List[Dict[str, Any]] = []
    for cand in candidates:
        res = store.add_fact(
            cand.text,
            user_id=user_id,
            scope=cand.scope,
            category=cand.category,
            source_kind=cand.source_kind,
            confidence=cand.confidence,
            source_ref=source_ref,
            source_sha256=cand.source_sha256,
            evidence_span=cand.evidence_span(source_ref=source_ref),
            pinned_carrier=cand.pinned_carrier,
            valid_from=now,
            actor=actor,
        )
        results.append(res)
    return results
