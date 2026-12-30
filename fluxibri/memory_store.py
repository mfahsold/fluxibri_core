"""Single-authority SQLite WAL + Hybrid FTS5 memory store with SHA-256 provenance.

Owned by ``fluxibri-sessiond`` (and usable standalone for offline tests/CLI).
Zero external dependencies: Python stdlib ``sqlite3`` (WAL + FTS5 ``unicode61``
and ``trigram``), ``hashlib``, ``json``, and ``struct`` only.
"""

from __future__ import annotations

import datetime
import hashlib
import json
import math
import os
from pathlib import Path
import re
import sqlite3
import struct
import tempfile
import threading
import time
from typing import Any, Callable, Dict, Iterable, List, Mapping, Optional, Sequence, Set, Tuple, Union
import unicodedata

from fluxibri.config import default_state_dir

DEFAULT_USER_ID = "default"
DEFAULT_SCOPE = "household"
DEFAULT_DB_FILENAME = "memory.db"
FORGOTTEN_MARKER = "__forgotten__"
UNDONE_MARKER = "__undone__"

SOURCE_KIND_ORDER: Dict[str, int] = {
    "inferred": 1,
    "observed": 2,
    "user_explicit": 3,
    "user_correction": 4,
}
SOURCE_KINDS: Tuple[str, ...] = tuple(SOURCE_KIND_ORDER)

TRUST_ORDER: Dict[str, int] = {
    "unverified": 0,
    "legacy": 1,
    "reviewed": 2,
    "user": 3,
    "operator": 3,
}
TRUST_LEVELS: Tuple[str, ...] = tuple(TRUST_ORDER)

CATEGORIES: Tuple[str, ...] = ("profile", "preference", "fact", "correction")

RRF_K = 60
RRF_WEIGHT_WORD = 1.0
RRF_WEIGHT_TRIGRAM = 0.85
RRF_WEIGHT_VEC = 0.90
DEFAULT_MIN_SCORE_FLOOR = 0.010
DEFAULT_MIN_COSINE = 0.35
MAX_SNAPSHOTS = 10
DEFAULT_EMBEDDING_DIM = 256
CHARS_PER_TOKEN = 4
_MAX_TIMESTAMP = 253402300800  # exclusive, beginning of year 10000 (UTC)
_SCHEMA_VERSION = 1

_USER_ID_RE = re.compile(r"^[A-Za-z0-9._-]{1,64}$")
_PROJECT_ID_RE = re.compile(r"^[A-Za-z0-9._-]{1,64}$")
_SHA256_RE = re.compile(r"^[0-9a-f]{64}$")
_SNAPSHOT_ID_RE = re.compile(r"^snap_[0-9]+_[0-9a-f]{12}$")
_ISO_DATE_RE = re.compile(r"^[0-9]{4}-[0-9]{2}-[0-9]{2}$")
_WORD_RE = re.compile(r"[a-z0-9äöüß]+")
_RAW_TOKEN_RE = re.compile(r"[^\s,;!?()\[\]{}\"\'<>]+")

# Credential guard matching harness/memory_compiler.py plus common secret tokens.
_CREDENTIAL_RE = re.compile(
    r"\b(?:gh[pousr]_[A-Za-z0-9]{16,}|github_pat_[A-Za-z0-9_]{20,}"
    r"|hf_[A-Za-z0-9]{16,}|sk-[A-Za-z0-9_-]{16,}|xox[baprs]-[A-Za-z0-9-]{15,}"
    r"|AKIA[A-Z0-9]{16}|glpat-[A-Za-z0-9_-]{16,}|AIza[0-9A-Za-z_-]{35})\b"
    r"|-----BEGIN [A-Z ]*PRIVATE KEY-----"
)

_STOP_WORDS = frozenset({
    "a", "about", "am", "an", "and", "answer", "are", "as", "at", "be", "been", "being", "but",
    "by", "can", "could", "did", "do", "does", "for", "from", "had", "has", "have", "how", "i",
    "if", "in", "is", "it", "its", "me", "my", "of", "on", "or", "our", "please", "request",
    "that", "the", "their", "them", "then", "there", "these", "they", "this", "to", "was", "we",
    "were", "what", "when", "where", "which", "who", "will", "with", "would", "you", "your",
    "aber", "alles", "als", "anfrage", "antwort", "auch", "auf", "aus", "bei", "bin", "bis",
    "bitte", "da", "damit", "danke", "darueber", "darüber", "das", "dass", "davon", "dazu",
    "dein", "deine", "dem", "den", "der", "des", "dich", "die", "dies", "diese", "diesem",
    "diesen", "dieser", "dieses", "dir", "doch", "du", "ein", "eine", "einem", "einen", "einer",
    "einfach", "er", "es", "etwas", "fuer", "für", "gern", "gerne", "hallo", "hat", "hatte",
    "habe", "haben", "hey", "hi", "ich", "ihr", "im", "ist", "ja", "jetzt", "kann", "kannst",
    "koenntest", "könntest", "kurz", "mal", "mehr", "mein", "meine", "mir", "mit", "moin", "nach",
    "nein", "noch", "nun", "ob", "oder", "ohne", "ok", "okay", "sich", "sie", "sind", "so", "um",
    "und", "uns", "unser", "von", "vor", "war", "was", "welche", "welchem", "welchen", "welcher",
    "wann", "werde", "wer", "wie", "wir", "wo", "wuerdest", "würdest", "wurde", "zu", "zum",
    "zur", "über", "ueber",
})

# Generic attribute/modifier nouns: when a multi-term query has specific topic
# terms alongside these, matching ONLY a generic word abstains (negative recall).
_GENERIC_ATTR_WORDS = frozenset({
    "name", "nummer", "number", "datum", "date", "zeit", "time", "farbe", "color", "colour",
    "adresse", "address", "lieblings", "favorite", "favourite", "aktuell", "current", "wert",
    "value", "preis", "price", "kosten", "cost", "status", "code", "pin", "groesse", "größe",
    "size", "stand", "typ", "type", "art", "kind", "modell", "model", "liste", "list", "plan",
    "info", "detail", "details", "regel", "rule", "einstellung", "setting", "settings", "system",
    "daten", "data", "projekt", "project", "haus", "haushalt", "household", "user", "nutzer",
    "person", "mensch", "ding", "thing", "sache", "gibt", "haben", "zahlen",
})

_GERMAN_INFLECTION_SUFFIXES = ("innen", "ungen", "ern", "ten", "nen", "en", "er", "es", "em", "te", "st", "e", "n", "s")
_FUGEN_SUFFIXES = ("es", "en", "er", "s", "n", "e")

_REVERSIBLE_ACTIONS = frozenset({"add", "correct", "supersede", "forget", "pin", "dream_commit"})


class MemoryStoreError(ValueError):
    """Structured fail-closed error from ``MemoryStore``."""

    def __init__(self, message: str, *, code: str = "memory_error") -> None:
        super().__init__(message)
        self.code = code


class CredentialRejectedError(MemoryStoreError):
    """Raised fail-closed when a fact or source contains credential material."""

    def __init__(self, message: str = "Fact or source contains a credential marker") -> None:
        super().__init__(message, code="credential_rejected")


def contains_credentials(text: object) -> bool:
    """Return True if ``text`` contains a known API token or private key marker."""
    if not isinstance(text, str) or not text:
        return False
    return bool(_CREDENTIAL_RE.search(text))


def canonical_json(value: Any) -> str:
    """Deterministic UTF-8 JSON representation for hashing and provenance."""
    return json.dumps(value, ensure_ascii=False, sort_keys=True, separators=(",", ":"))


def sha256_bytes(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def sha256_text(text: str) -> str:
    return hashlib.sha256(unicodedata.normalize("NFC", text).encode("utf-8")).hexdigest()


def normalize_fact_key(text: object) -> str:
    """Exact-duplicate key: casefold, collapsed space, stripped trailing punctuation.

    Preserves word order so reversed facts remain distinct.
    """
    return " ".join(str(text or "").casefold().split()).rstrip(" .!?;:")


def _words(text: object) -> List[str]:
    return _WORD_RE.findall(str(text or "").lower())


def _fold_de(text: str) -> str:
    folded = unicodedata.normalize("NFC", text).casefold()
    for src, dst in (("ä", "ae"), ("ö", "oe"), ("ü", "ue"), ("ß", "ss")):
        folded = folded.replace(src, dst)
    return folded


def _strip_diacritics(text: str) -> str:
    decomposed = unicodedata.normalize("NFD", text).casefold().replace("ß", "ss")
    return "".join(ch for ch in decomposed if unicodedata.category(ch) != "Mn")


def validate_user_id(user_id: object) -> str:
    if not isinstance(user_id, str) or not _USER_ID_RE.fullmatch(user_id):
        raise MemoryStoreError("Invalid user_id", code="invalid_user_id")
    return user_id


def validate_scope(scope: object) -> str:
    if not isinstance(scope, str) or not scope:
        raise MemoryStoreError("Invalid scope", code="invalid_scope")
    if scope in ("private", "household"):
        return scope
    if scope.startswith("project:"):
        project_id = scope[len("project:"):]
        if _PROJECT_ID_RE.fullmatch(project_id):
            return scope
    raise MemoryStoreError(f"Invalid scope: {scope!r}", code="invalid_scope")


def validate_project_id(project_id: object) -> str:
    if project_id in (None, ""):
        return ""
    if not isinstance(project_id, str) or not _PROJECT_ID_RE.fullmatch(project_id):
        raise MemoryStoreError("Invalid project_id", code="invalid_scope")
    return project_id


def resolve_allowed_scopes(
    scope: str = DEFAULT_SCOPE,
    *,
    include_private: bool = False,
    project_id: str = "",
    allowed_scopes: Optional[Sequence[str]] = None,
) -> List[str]:
    """Resolve fail-closed list of scopes permitted for a read/capsule query.

    ``private`` is NEVER included unless ``include_private=True``.
    ``project:alpha`` never leaks into ``project:beta``.
    """
    if allowed_scopes is not None:
        resolved: List[str] = []
        for item in allowed_scopes:
            validated = validate_scope(item)
            if validated == "private" and not include_private:
                continue
            if validated not in resolved:
                resolved.append(validated)
        return resolved

    validated_scope = validate_scope(scope)
    validated_project = validate_project_id(project_id)
    if validated_scope.startswith("project:") and validated_project:
        if validated_scope != f"project:{validated_project}":
            raise MemoryStoreError("Conflicting project scope and project_id", code="invalid_scope")

    scopes: List[str] = []
    if validated_scope == "private":
        if include_private:
            scopes.append("private")
        return scopes

    if validated_scope == "household":
        scopes.append("household")
        if validated_project:
            scopes.append(f"project:{validated_project}")
    elif validated_scope.startswith("project:"):
        scopes.append("household")
        scopes.append(validated_scope)

    if include_private and "private" not in scopes:
        scopes.append("private")
    return scopes


def compute_fact_id(
    user_id: str,
    scope: str,
    text: str,
    source_sha256: str,
    valid_from: float,
) -> str:
    """Deterministic fact ID: ``f_`` + sha256(canonical([user_id, scope, text, source_sha256, valid_from]))[:16]."""
    payload = canonical_json([user_id, scope, text, source_sha256, float(valid_from)])
    return "f_" + hashlib.sha256(payload.encode("utf-8")).hexdigest()[:16]


def compute_episode_id(
    user_id: str,
    scope: str,
    ts: float,
    kind: str,
    prompt: str,
    summary: str,
    source_sha256: str,
) -> str:
    """Deterministic episode ID."""
    payload = canonical_json([user_id, scope, float(ts), kind, prompt, summary, source_sha256])
    return "e_" + hashlib.sha256(payload.encode("utf-8")).hexdigest()[:16]


def _valid_timestamp(value: object) -> Optional[float]:
    if type(value) in (int, float) and math.isfinite(value) and 0 <= value < _MAX_TIMESTAMP:
        return float(value)
    return None


def parse_as_of(as_of: object, *, now: Optional[float] = None) -> Tuple[float, bool]:
    """Resolve ``(cutoff, historical)`` fail-closed for temporal queries."""
    observed = time.time() if now is None else now
    observed_ts = _valid_timestamp(observed)
    if observed_ts is None:
        raise MemoryStoreError("Invalid observation timestamp", code="invalid_as_of")
    if as_of is None:
        return observed_ts, False
    if isinstance(as_of, str):
        if not _ISO_DATE_RE.fullmatch(as_of):
            raise MemoryStoreError("as_of date must be YYYY-MM-DD", code="invalid_as_of")
        try:
            day = datetime.date.fromisoformat(as_of)
        except ValueError as error:
            raise MemoryStoreError("Invalid as_of calendar date", code="invalid_as_of") from error
        if day == datetime.date.today():
            requested_ts = observed_ts
        else:
            requested_ts = datetime.datetime.combine(day, datetime.time.max).timestamp()
    else:
        requested_ts = _valid_timestamp(as_of)
        if requested_ts is None:
            raise MemoryStoreError("Invalid as_of timestamp", code="invalid_as_of")
    if requested_ts < 0 or requested_ts >= _MAX_TIMESTAMP or requested_ts > observed_ts:
        raise MemoryStoreError("Memory lookup must use a valid point in the past or present", code="invalid_as_of")
    return float(requested_ts), True


def fact_is_active_at(
    valid_from: Optional[float],
    valid_to: Optional[float],
    now: float,
    *,
    historical: bool = False,
) -> bool:
    """Bi-temporal validity predicate matching ``verification/Memory.lean`` ``activeAt``."""
    cutoff = _valid_timestamp(now)
    if cutoff is None:
        return False
    if valid_to is not None:
        end = _valid_timestamp(valid_to)
        if end is None or cutoff >= end:
            return False
    if valid_from is None:
        return not historical
    start = _valid_timestamp(valid_from)
    return start is not None and start <= cutoff


def select_budgeted_items(items: Sequence[Any], max_items: int, max_tokens: int,
                          cost_fn: Callable[[Any], int]) -> List[Any]:
    """Whole-record packing matching ``verification/Memory.lean`` ``select``."""
    selected: List[Any] = []
    if max_items <= 0 or max_tokens <= 0:
        return selected
    remaining = int(max_tokens)
    for item in items:
        cost = int(cost_fn(item))
        if 0 < cost <= remaining:
            selected.append(item)
            remaining -= cost
            if len(selected) == max_items or remaining == 0:
                break
    return selected


def quantize_i8(vector: Sequence[float]) -> Tuple[bytes, float]:
    """Scalar-quantize a float vector into signed int8 bytes + scale."""
    vals = [float(x) for x in vector]
    if not vals:
        raise MemoryStoreError("Embedding vector must not be empty", code="invalid_embedding")
    if any(not math.isfinite(x) for x in vals):
        raise MemoryStoreError("Embedding vector must contain finite floats", code="invalid_embedding")
    max_abs = max(abs(x) for x in vals)
    if max_abs == 0.0:
        return bytes(len(vals)), 0.0
    scale = max_abs / 127.0
    quantized = [max(-127, min(127, int(round(x / scale)))) for x in vals]
    return struct.pack(f"{len(quantized)}b", *quantized), scale


def dequantize_i8(blob: bytes, scale: float) -> Tuple[float, ...]:
    """Reconstruct float vector from signed int8 bytes + scale."""
    if not blob:
        return ()
    if scale == 0.0:
        return (0.0,) * len(blob)
    ints = struct.unpack(f"{len(blob)}b", blob)
    return tuple(val * scale for val in ints)


def cosine_similarity_i8(query_vec: Sequence[float], blob: bytes, scale: float) -> float:
    """Cosine similarity between a float query vector and a quantized int8 vector."""
    if not blob or scale <= 0.0 or len(query_vec) != len(blob):
        return 0.0
    q_norm_sq = 0.0
    v_norm_sq = 0.0
    dot = 0.0
    ints = struct.unpack(f"{len(blob)}b", blob)
    for q_val, i_val in zip(query_vec, ints):
        qf = float(q_val)
        vf = float(i_val)
        q_norm_sq += qf * qf
        v_norm_sq += vf * vf
        dot += qf * vf
    if q_norm_sq <= 0.0 or v_norm_sq <= 0.0:
        return 0.0
    return dot / math.sqrt(q_norm_sq * v_norm_sq)


def default_memory_db_path() -> Path:
    """Default SQLite memory database path under ``default_state_dir()``."""
    return default_state_dir() / DEFAULT_DB_FILENAME


def _ordered_topic(text: str) -> List[str]:
    seen: Set[str] = set()
    ordered: List[str] = []
    for token in _words(text):
        if len(token) >= 4 and not token.isdigit() and token not in seen:
            seen.add(token)
            ordered.append(token)
    return ordered


def _numbers(text: str) -> Set[str]:
    return {token for token in _words(text) if token.isdigit()}


def _heuristic_supersedes(old_text: str, new_text: str, *, allow_correction_pattern: bool = False) -> bool:
    """Return True when ``new_text`` legitimately supersedes ``old_text``."""
    new_key = normalize_fact_key(new_text)
    if new_key and normalize_fact_key(old_text) == new_key:
        return True
    old_topic_order = _ordered_topic(old_text)
    old_topic = set(old_topic_order)
    if not old_topic:
        return False
    new_topic_order = _ordered_topic(new_text)
    new_topic = set(new_topic_order)
    old_nums = _numbers(old_text)
    new_nums = _numbers(new_text)

    if (old_nums and new_nums and new_nums != old_nums
            and old_topic.issubset(new_topic)
            and (len(old_topic) >= 2 or old_topic == new_topic)):
        return True

    if (old_nums == new_nums and len(old_topic) >= 2 and len(new_topic) >= 2
            and (old_topic.issubset(new_topic) or new_topic.issubset(old_topic))):
        old_words = set(_words(old_text))
        new_words = set(_words(new_text))
        union = old_words | new_words
        if union and (len(old_words & new_words) / len(union)) >= 0.75:
            shared_topic = old_topic & new_topic
            old_seq = [token for token in old_topic_order if token in shared_topic]
            new_seq = [token for token in new_topic_order if token in shared_topic]
            if old_seq == new_seq:
                return True

    if allow_correction_pattern:
        return _correction_supersedes(old_text, new_text)
    return False


def _correction_supersedes(old_text: str, new_text: str) -> bool:
    """Bounded non-numeric supersession matcher strictly for ``user_correction``."""
    old_seq = _words(old_text)
    new_seq = _words(new_text)
    if len(old_seq) < 2 or len(new_seq) < 2:
        return False
    old_content = {w for w in old_seq if w not in _STOP_WORDS and len(w) >= 4}
    new_content = {w for w in new_seq if w not in _STOP_WORDS and len(w) >= 4}
    shared_content = old_content & new_content
    if not shared_content:
        return False
    content_union = old_content | new_content
    content_jaccard = len(shared_content) / len(content_union) if content_union else 0.0

    # Shared prefix of at least 2 words (e.g. "i live in ...", "my editor is ...", "die papiertonne wird ...").
    prefix_len = 0
    for a, b in zip(old_seq, new_seq):
        if a == b:
            prefix_len += 1
        else:
            break
    if prefix_len >= 2 and content_jaccard >= 0.30:
        return True

    # Shared sentence frame with high overall word overlap and preserved order.
    word_union = set(old_seq) | set(new_seq)
    word_jaccard = len(set(old_seq) & set(new_seq)) / len(word_union) if word_union else 0.0
    if word_jaccard >= 0.50 and content_jaccard >= 0.40:
        old_shared = [w for w in old_seq if w in shared_content]
        new_shared = [w for w in new_seq if w in shared_content]
        if old_shared == new_shared:
            return True
    return False


def _fts_quote(term: str) -> str:
    return '"' + term.replace('"', '""') + '"'


def _fts_index_text(text: str) -> str:
    """Build FTS-indexed text preserving symbols, clean punctuation, and German foldings.

    The original ``facts.text`` / ``episodes`` text stored in SQLite is never modified.
    """
    extras: List[str] = []
    seen: Set[str] = set()

    def _add(token: str) -> None:
        tok = token.strip()
        if tok and tok not in seen:
            seen.add(tok)
            extras.append(tok)

    for raw in _RAW_TOKEN_RE.findall(text):
        cleaned = raw.rstrip(".,;:!?")
        if cleaned and cleaned != raw:
            _add(cleaned)
        base = cleaned or raw
        if base.startswith("~/") and len(base) > 2:
            _add(base[2:])
            _add(base[1:])
        if base.startswith(":") and len(base) > 1 and base[1:].isdigit():
            _add(base[1:])
        if "/" in base:
            for seg in base.split("/"):
                seg_clean = seg.strip(".,;:")
                if len(seg_clean) >= 3:
                    _add(seg_clean)
        folded_de = _fold_de(base)
        stripped = _strip_diacritics(base)
        if folded_de != base.casefold():
            _add(folded_de)
        if stripped != base.casefold():
            _add(stripped)

    if not extras:
        return text
    return text + " " + " ".join(extras)


def _stem_variants(token: str) -> List[str]:
    """Generate German/English inflection stem candidates for a folded word."""
    variants: List[str] = []
    if not token.isalpha() or len(token) < 4:
        return variants
    for suffix in _GERMAN_INFLECTION_SUFFIXES:
        if token.endswith(suffix) and len(token) - len(suffix) >= 3:
            stem = token[:-len(suffix)]
            if stem not in variants:
                variants.append(stem)
    return variants


def _compound_parts(token: str) -> List[str]:
    """Generate plausible compound subwords (len >= 4) for long German compounds."""
    if not token.isalpha() or len(token) < 8:
        return []
    parts: List[str] = []
    seen: Set[str] = set()
    length = len(token)
    for split in range(4, length - 3):
        left = token[:split]
        right = token[split:]
        for cand in (left, right):
            if len(cand) >= 4 and cand not in _STOP_WORDS and cand not in seen:
                seen.add(cand)
                parts.append(cand)
        for fuge in _FUGEN_SUFFIXES:
            if left.endswith(fuge) and len(left) - len(fuge) >= 4:
                trimmed = left[:-len(fuge)]
                if trimmed not in _STOP_WORDS and trimmed not in seen:
                    seen.add(trimmed)
                    parts.append(trimmed)
    return parts


def _extract_query_units(query: str) -> List[Dict[str, Any]]:
    """Parse a user query into normalized search units with symbol/umlaut/compound info."""
    units: List[Dict[str, Any]] = []
    seen: Set[str] = set()
    for raw in _RAW_TOKEN_RE.findall(str(query or "")):
        cleaned = raw.rstrip(".,;:!?")
        if not cleaned:
            continue
        is_symbol = any(ch in cleaned for ch in "._-:/") or cleaned.isdigit()
        if cleaned.startswith("~/") and len(cleaned) > 2:
            cleaned = cleaned[2:]
            is_symbol = True
        elif cleaned.startswith(":") and len(cleaned) > 1 and cleaned[1:].isdigit():
            cleaned = cleaned[1:]
            is_symbol = True

        lower = cleaned.casefold()
        folded_de = _fold_de(cleaned)
        stripped = _strip_diacritics(cleaned)

        if not is_symbol and (lower in _STOP_WORDS or folded_de in _STOP_WORDS or stripped in _STOP_WORDS):
            continue
        if not is_symbol and len(lower) < 2:
            continue

        key = folded_de or lower
        if key in seen:
            continue
        seen.add(key)

        forms = [lower]
        for alt in (folded_de, stripped):
            if alt and alt not in forms:
                forms.append(alt)

        stems: List[str] = []
        if not is_symbol:
            for form in list(forms):
                for stem in _stem_variants(form):
                    if stem not in forms and stem not in stems and stem not in _STOP_WORDS:
                        stems.append(stem)

        compounds: List[str] = []
        if not is_symbol:
            for form in list(forms):
                for part in _compound_parts(form):
                    if part not in forms and part not in stems and part not in compounds:
                        compounds.append(part)

        generic = (
            not is_symbol
            and (lower in _GENERIC_ATTR_WORDS or folded_de in _GENERIC_ATTR_WORDS or stripped in _GENERIC_ATTR_WORDS)
        )
        units.append({
            "raw": cleaned,
            "forms": forms,
            "stems": stems,
            "compounds": compounds,
            "is_symbol": is_symbol,
            "generic": generic,
        })
    return units


def _safe_chmod(path: Path, mode: int) -> None:
    try:
        if path.exists() and not path.is_symlink():
            os.chmod(path, mode)
    except OSError:
        pass


def _legacy_fact_trust(row: Mapping[str, Any]) -> str:
    value = row.get("trust")
    if isinstance(value, str) and value in TRUST_ORDER:
        return value
    source = row.get("source")
    if isinstance(source, str) and source.startswith(("swarm:", "harness-adjust:")):
        return "unverified"
    return "legacy"


def _legacy_source_kind_and_confidence(trust: str) -> Tuple[str, float]:
    if trust in ("user", "operator"):
        return "user_explicit", 1.0
    if trust == "reviewed":
        return "observed", 0.9
    if trust == "legacy":
        return "observed", 0.8
    return "inferred", 0.5


def _default_trust_for_source_kind(source_kind: str) -> str:
    if source_kind in ("user_correction", "user_explicit"):
        return "user"
    return "unverified"


def _default_confidence_for_source_kind(source_kind: str) -> float:
    return {
        "user_correction": 1.0,
        "user_explicit": 1.0,
        "observed": 0.75,
        "inferred": 0.5,
    }[source_kind]


def _normalize_evidence_span(
    evidence_span: Optional[Mapping[str, Any]],
    *,
    text: str,
    source_ref: str,
    strict_quote_hash: bool = True,
) -> Dict[str, Any]:
    if evidence_span is None:
        return {
            "kind": "turn" if source_ref else "direct",
            "ref": source_ref,
            "quote": text,
            "char_start": 0,
            "char_end": len(text),
            "quote_sha256": sha256_text(text),
        }
    if not isinstance(evidence_span, Mapping):
        raise MemoryStoreError("evidence_span must be a mapping", code="invalid_evidence")
    span = dict(evidence_span)
    quote = span.get("quote")
    ref = span.get("ref")
    if contains_credentials(quote) or contains_credentials(ref):
        raise CredentialRejectedError("Evidence span contains a credential marker")
    if isinstance(quote, str) and quote:
        expected_hash = sha256_text(quote)
        supplied = span.get("quote_sha256")
        if supplied is not None:
            if not isinstance(supplied, str) or not _SHA256_RE.fullmatch(supplied):
                raise MemoryStoreError("Invalid evidence quote_sha256", code="invalid_evidence")
            if strict_quote_hash and supplied != expected_hash:
                raise MemoryStoreError("Evidence quote_sha256 mismatch", code="invalid_evidence")
        else:
            span["quote_sha256"] = expected_hash
    span.setdefault("kind", "turn" if source_ref else "direct")
    span.setdefault("ref", source_ref)
    if "char_start" not in span and isinstance(quote, str):
        span["char_start"] = 0
    if "char_end" not in span and isinstance(quote, str):
        span["char_end"] = len(quote)
    return span


def _row_to_fact(row: sqlite3.Row) -> Dict[str, Any]:
    try:
        span = json.loads(row["evidence_span"]) if row["evidence_span"] else {}
    except ValueError:
        span = {}
    return {
        "fact_id": row["fact_id"],
        "user_id": row["user_id"],
        "scope": row["scope"],
        "category": row["category"],
        "text": row["text"],
        "norm_key": row["norm_key"],
        "source_kind": row["source_kind"],
        "trust": row["trust"],
        "confidence": float(row["confidence"]),
        "source_ref": row["source_ref"],
        "source_sha256": row["source_sha256"],
        "evidence_span": span if isinstance(span, dict) else {},
        "valid_from": float(row["valid_from"]),
        "valid_to": None if row["valid_to"] is None else float(row["valid_to"]),
        "superseded_by": row["superseded_by"],
        "pinned_carrier": bool(row["pinned_carrier"]),
        "created_at": float(row["created_at"]),
    }


def _row_to_episode(row: sqlite3.Row) -> Dict[str, Any]:
    return {
        "episode_id": row["episode_id"],
        "user_id": row["user_id"],
        "scope": row["scope"],
        "ts": float(row["ts"]),
        "kind": row["kind"],
        "session_id": row["session_id"],
        "turn_id": row["turn_id"],
        "prompt": row["prompt"],
        "summary": row["summary"],
        "source_sha256": row["source_sha256"],
        "trust": row["trust"],
        "archived": bool(row["archived"]),
    }


def _row_to_event(row: sqlite3.Row) -> Dict[str, Any]:
    try:
        detail = json.loads(row["detail_json"]) if row["detail_json"] else {}
    except ValueError:
        detail = {}
    return {
        "event_id": int(row["event_id"]),
        "ts": float(row["ts"]),
        "actor": row["actor"],
        "action": row["action"],
        "fact_id": row["fact_id"],
        "prev_fact_id": row["prev_fact_id"],
        "snapshot_id": row["snapshot_id"],
        "detail": detail if isinstance(detail, dict) else {},
    }


def _episode_searchable_text(prompt: str, summary: str) -> str:
    p = prompt.strip()
    s = summary.strip()
    if p and p not in ("(gesprochen)", "(ask)") and s and p != s:
        return f"{p} | {s}"
    return s or p


def _hit_token_cost(hit: Mapping[str, Any]) -> int:
    rendered = f"- [{hit.get('fact_id') or hit.get('episode_id')}] {hit.get('text', '')}\n"
    return max(1, (len(rendered.encode("utf-8")) + CHARS_PER_TOKEN - 1) // CHARS_PER_TOKEN)


class MemoryStore:
    """Single WAL SQLite memory store with Hybrid FTS5 + RRF and snapshot safety."""

    def __init__(
        self,
        db_path: Union[str, os.PathLike[str]],
        *,
        legacy_dir: Optional[Union[str, os.PathLike[str]]] = None,
        snapshot_dir: Optional[Union[str, os.PathLike[str]]] = None,
        embedder: Optional[Callable[[str], Sequence[float]]] = None,
        embedding_model_id: str = "",
        auto_migrate: bool = True,
    ) -> None:
        self.db_path = Path(db_path).expanduser()
        self.legacy_dir = Path(legacy_dir).expanduser() if legacy_dir is not None else None
        self.snapshot_dir = (
            Path(snapshot_dir).expanduser()
            if snapshot_dir is not None
            else self.db_path.parent / "memory-snapshots"
        )
        self.embedder = embedder
        self.embedding_model_id = str(embedding_model_id or ("local-embed" if embedder is not None else ""))
        self._lock = threading.RLock()
        self._conn: Optional[sqlite3.Connection] = None

        self.db_path.parent.mkdir(parents=True, exist_ok=True, mode=0o700)
        self._connect()
        self._init_schema()
        self._enforce_permissions()

        if auto_migrate and self.legacy_dir is not None and self.legacy_dir.exists():
            self.migrate_jsonl(self.legacy_dir)

    def _connect(self) -> sqlite3.Connection:
        if self._conn is None:
            conn = sqlite3.connect(
                str(self.db_path),
                timeout=5.0,
                isolation_level=None,
                check_same_thread=False,
            )
            conn.row_factory = sqlite3.Row
            conn.execute("PRAGMA journal_mode = WAL")
            conn.execute("PRAGMA synchronous = FULL")
            conn.execute("PRAGMA foreign_keys = ON")
            conn.execute("PRAGMA busy_timeout = 5000")
            self._conn = conn
        return self._conn

    def _enforce_permissions(self) -> None:
        _safe_chmod(self.db_path, 0o600)
        _safe_chmod(Path(str(self.db_path) + "-wal"), 0o600)
        _safe_chmod(Path(str(self.db_path) + "-shm"), 0o600)

    def _init_schema(self) -> None:
        with self._lock:
            conn = self._connect()
            conn.executescript(
                """
                CREATE TABLE IF NOT EXISTS facts (
                  fact_id        TEXT PRIMARY KEY,
                  user_id        TEXT NOT NULL DEFAULT 'default',
                  scope          TEXT NOT NULL DEFAULT 'household',
                  category       TEXT NOT NULL DEFAULT 'fact',
                  text           TEXT NOT NULL,
                  norm_key       TEXT NOT NULL,
                  source_kind    TEXT NOT NULL CHECK (source_kind IN ('user_explicit','user_correction','observed','inferred')),
                  trust          TEXT NOT NULL CHECK (trust IN ('unverified','legacy','reviewed','user','operator')),
                  confidence     REAL NOT NULL CHECK (confidence >= 0.0 AND confidence <= 1.0),
                  source_ref     TEXT NOT NULL DEFAULT '',
                  source_sha256  TEXT NOT NULL,
                  evidence_span  TEXT NOT NULL DEFAULT '{}',
                  valid_from     REAL NOT NULL,
                  valid_to       REAL,
                  superseded_by  TEXT,
                  pinned_carrier INTEGER NOT NULL DEFAULT 0,
                  created_at     REAL NOT NULL
                );
                CREATE INDEX IF NOT EXISTS idx_facts_live
                  ON facts(user_id, scope, valid_to) WHERE valid_to IS NULL;
                CREATE INDEX IF NOT EXISTS idx_facts_norm
                  ON facts(user_id, scope, norm_key) WHERE valid_to IS NULL;

                CREATE TABLE IF NOT EXISTS episodes (
                  episode_id     TEXT PRIMARY KEY,
                  user_id        TEXT NOT NULL DEFAULT 'default',
                  scope          TEXT NOT NULL DEFAULT 'household',
                  ts             REAL NOT NULL,
                  kind           TEXT NOT NULL,
                  session_id     TEXT NOT NULL DEFAULT '',
                  turn_id        TEXT NOT NULL DEFAULT '',
                  prompt         TEXT NOT NULL DEFAULT '',
                  summary        TEXT NOT NULL DEFAULT '',
                  source_sha256  TEXT NOT NULL,
                  trust          TEXT NOT NULL DEFAULT 'unverified',
                  archived       INTEGER NOT NULL DEFAULT 0
                );
                CREATE INDEX IF NOT EXISTS idx_episodes_scope_ts
                  ON episodes(user_id, scope, ts);

                CREATE VIRTUAL TABLE IF NOT EXISTS facts_fts_word USING fts5(
                  fact_id UNINDEXED, text,
                  tokenize="unicode61 remove_diacritics 2 tokenchars '._-:/'"
                );
                CREATE VIRTUAL TABLE IF NOT EXISTS facts_fts_trigram USING fts5(
                  fact_id UNINDEXED, text,
                  tokenize="trigram case_sensitive 0"
                );
                CREATE VIRTUAL TABLE IF NOT EXISTS episodes_fts_word USING fts5(
                  episode_id UNINDEXED, text,
                  tokenize="unicode61 remove_diacritics 2 tokenchars '._-:/'"
                );
                CREATE VIRTUAL TABLE IF NOT EXISTS episodes_fts_trigram USING fts5(
                  episode_id UNINDEXED, text,
                  tokenize="trigram case_sensitive 0"
                );

                CREATE TABLE IF NOT EXISTS embeddings (
                  item_id      TEXT NOT NULL,
                  item_kind    TEXT NOT NULL CHECK (item_kind IN ('fact','episode')),
                  model_id     TEXT NOT NULL,
                  dim          INTEGER NOT NULL DEFAULT 256,
                  vec_i8       BLOB NOT NULL,
                  scale        REAL NOT NULL,
                  text_sha256  TEXT NOT NULL,
                  PRIMARY KEY (item_id, model_id)
                );

                CREATE TABLE IF NOT EXISTS memory_events (
                  event_id     INTEGER PRIMARY KEY AUTOINCREMENT,
                  ts           REAL NOT NULL,
                  actor        TEXT NOT NULL,
                  action       TEXT NOT NULL,
                  fact_id      TEXT NOT NULL DEFAULT '',
                  prev_fact_id TEXT NOT NULL DEFAULT '',
                  snapshot_id  TEXT NOT NULL DEFAULT '',
                  detail_json  TEXT NOT NULL DEFAULT '{}'
                );

                CREATE TABLE IF NOT EXISTS memory_meta (
                  key   TEXT PRIMARY KEY,
                  value TEXT NOT NULL
                );
                """
            )
            conn.execute(
                "INSERT OR IGNORE INTO memory_meta(key, value) VALUES('schema_version', ?)",
                (str(_SCHEMA_VERSION),),
            )

    def close(self) -> None:
        with self._lock:
            if self._conn is not None:
                self._conn.close()
                self._conn = None

    def __enter__(self) -> "MemoryStore":
        return self

    def __exit__(self, exc_type: Any, exc: Any, tb: Any) -> None:
        self.close()

    def _begin(self) -> sqlite3.Connection:
        conn = self._connect()
        conn.execute("BEGIN IMMEDIATE")
        return conn

    def degraded_mode(self) -> str:
        """Report ``hybrid_fts5_vec`` when a local embedder + embeddings are active, else ``fts5_only``."""
        if self.embedder is None or not self.embedding_model_id:
            return "fts5_only"
        with self._lock:
            row = self._connect().execute(
                "SELECT 1 FROM embeddings WHERE model_id = ? LIMIT 1",
                (self.embedding_model_id,),
            ).fetchone()
        return "hybrid_fts5_vec" if row is not None else "fts5_only"

    def capsule_rev(
        self,
        *,
        user_id: str = DEFAULT_USER_ID,
        scope: str = DEFAULT_SCOPE,
        include_private: bool = False,
        project_id: str = "",
        carrier_budget_tokens: int = 450,
    ) -> str:
        """Return the canonical deterministic capsule revision hash for the given view."""
        from .memory_capsule import compute_capsule_rev

        return compute_capsule_rev(
            self,
            user_id=user_id,
            scope=scope,
            include_private=include_private,
            project_id=project_id,
            carrier_budget_tokens=carrier_budget_tokens,
        )

    # ------------------------------------------------------------- migration

    def migrate_jsonl(
        self,
        legacy_dir: Union[str, os.PathLike[str]],
        *,
        user_id: str = DEFAULT_USER_ID,
        scope: str = DEFAULT_SCOPE,
    ) -> Dict[str, int]:
        """Lossless, idempotent import of legacy JSONL files (never deletes sources)."""
        uid = validate_user_id(user_id)
        sc = validate_scope(scope)
        root = Path(legacy_dir).expanduser()
        report = {
            "facts_imported": 0,
            "facts_skipped": 0,
            "episodes_imported": 0,
            "episodes_skipped": 0,
            "skipped_credentials": 0,
        }
        if not root.exists():
            return report

        facts_path = root / "facts.jsonl"
        archive_path = root / "journal-archive.jsonl"
        journal_path = root / "journal.jsonl"

        parsed_facts: List[Tuple[str, Dict[str, Any]]] = []
        if facts_path.is_file():
            with open(facts_path, encoding="utf-8") as handle:
                for raw_line in handle:
                    stripped = raw_line.strip()
                    if not stripped:
                        continue
                    try:
                        obj = json.loads(stripped)
                    except ValueError:
                        report["facts_skipped"] += 1
                        continue
                    if not isinstance(obj, dict) or not isinstance(obj.get("text"), str) or not obj["text"].strip():
                        report["facts_skipped"] += 1
                        continue
                    parsed_facts.append((stripped, obj))

        # Precompute deterministic IDs and map valid_from -> replacing fact_id for legacy supersessions.
        prepared_facts: List[Dict[str, Any]] = []
        ts_to_ids: Dict[float, List[str]] = {}
        for raw_line, obj in parsed_facts:
            text = obj["text"].strip()
            source_ref = obj.get("source") if isinstance(obj.get("source"), str) else ""
            raw_evidence = obj.get("evidence") if isinstance(obj.get("evidence"), dict) else None
            if (contains_credentials(text) or contains_credentials(source_ref)
                    or (raw_evidence is not None and (
                        contains_credentials(raw_evidence.get("quote"))
                        or contains_credentials(raw_evidence.get("ref"))
                    ))):
                report["skipped_credentials"] += 1
                continue
            source_sha = sha256_bytes(raw_line.encode("utf-8"))
            raw_vf = obj.get("valid_from")
            missing_vf = raw_vf is None or _valid_timestamp(raw_vf) is None
            valid_from = 0.0 if missing_vf else float(raw_vf)
            raw_vt = obj.get("valid_to")
            valid_to = _valid_timestamp(raw_vt) if raw_vt is not None else None
            trust = _legacy_fact_trust(obj)
            source_kind, confidence = _legacy_source_kind_and_confidence(trust)
            fid = compute_fact_id(uid, sc, text, source_sha, valid_from)
            span = _normalize_evidence_span(
                raw_evidence,
                text=text,
                source_ref=source_ref,
                strict_quote_hash=False,
            )
            if missing_vf:
                span["legacy_missing_valid_from"] = True
            if not missing_vf:
                ts_to_ids.setdefault(valid_from, []).append(fid)
            prepared_facts.append({
                "fact_id": fid,
                "user_id": uid,
                "scope": sc,
                "category": "fact",
                "text": text,
                "norm_key": normalize_fact_key(text),
                "source_kind": source_kind,
                "trust": trust,
                "confidence": confidence,
                "source_ref": source_ref,
                "source_sha256": source_sha,
                "evidence_span": span,
                "valid_from": valid_from,
                "valid_to": valid_to,
                "raw_superseded_by": obj.get("superseded_by"),
                "pinned_carrier": 0,
                "created_at": valid_from,
            })

        # Resolve legacy float superseded_by timestamps to target fact_id.
        for item in prepared_facts:
            raw_sup = item["raw_superseded_by"]
            sup_id: Optional[str] = None
            if isinstance(raw_sup, str) and raw_sup:
                sup_id = raw_sup
            elif type(raw_sup) in (int, float) and math.isfinite(raw_sup):
                candidates = ts_to_ids.get(float(raw_sup), [])
                others = [cid for cid in candidates if cid != item["fact_id"]]
                if others:
                    sup_id = others[-1]
                else:
                    sup_id = f"legacy_ts:{float(raw_sup)}"
            item["superseded_by"] = sup_id

        episode_sources: List[Tuple[Path, int]] = [
            (archive_path, 1),
            (journal_path, 0),
        ]
        prepared_episodes: List[Dict[str, Any]] = []
        for path, archived_flag in episode_sources:
            if not path.is_file():
                continue
            with open(path, encoding="utf-8") as handle:
                for raw_line in handle:
                    stripped = raw_line.strip()
                    if not stripped:
                        continue
                    try:
                        row = json.loads(stripped)
                    except (ValueError, RecursionError):
                        report["episodes_skipped"] += 1
                        continue
                    if not isinstance(row, dict):
                        report["episodes_skipped"] += 1
                        continue
                    ts = _valid_timestamp(row.get("ts"))
                    if ts is None:
                        ts = 0.0
                    prompt = str(row.get("prompt") or "")
                    summary = str(row.get("summary") or row.get("answer") or "")
                    if contains_credentials(prompt) or contains_credentials(summary):
                        report["skipped_credentials"] += 1
                        continue
                    kind = str(row.get("kind") or ("digest" if row.get("digest") else "episode"))
                    source_sha = sha256_bytes(stripped.encode("utf-8"))
                    eid = compute_episode_id(uid, sc, ts, kind, prompt, summary, source_sha)
                    prepared_episodes.append({
                        "episode_id": eid,
                        "user_id": uid,
                        "scope": sc,
                        "ts": ts,
                        "kind": kind,
                        "session_id": str(row.get("session_id") or ""),
                        "turn_id": str(row.get("turn_id") or ""),
                        "prompt": prompt,
                        "summary": summary,
                        "source_sha256": source_sha,
                        "trust": "unverified",
                        "archived": archived_flag,
                    })

        with self._lock:
            conn = self._begin()
            try:
                for item in prepared_facts:
                    cur = conn.execute(
                        """
                        INSERT OR IGNORE INTO facts (
                          fact_id, user_id, scope, category, text, norm_key,
                          source_kind, trust, confidence, source_ref, source_sha256,
                          evidence_span, valid_from, valid_to, superseded_by,
                          pinned_carrier, created_at
                        ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
                        """,
                        (
                            item["fact_id"], item["user_id"], item["scope"], item["category"],
                            item["text"], item["norm_key"], item["source_kind"], item["trust"],
                            item["confidence"], item["source_ref"], item["source_sha256"],
                            canonical_json(item["evidence_span"]), item["valid_from"],
                            item["valid_to"], item["superseded_by"], item["pinned_carrier"],
                            item["created_at"],
                        ),
                    )
                    if cur.rowcount == 1:
                        fts_text = _fts_index_text(item["text"])
                        conn.execute(
                            "INSERT INTO facts_fts_word (fact_id, text) VALUES (?, ?)",
                            (item["fact_id"], fts_text),
                        )
                        conn.execute(
                            "INSERT INTO facts_fts_trigram (fact_id, text) VALUES (?, ?)",
                            (item["fact_id"], fts_text),
                        )
                        report["facts_imported"] += 1
                    else:
                        report["facts_skipped"] += 1

                for ep in prepared_episodes:
                    cur = conn.execute(
                        """
                        INSERT OR IGNORE INTO episodes (
                          episode_id, user_id, scope, ts, kind, session_id, turn_id,
                          prompt, summary, source_sha256, trust, archived
                        ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
                        """,
                        (
                            ep["episode_id"], ep["user_id"], ep["scope"], ep["ts"], ep["kind"],
                            ep["session_id"], ep["turn_id"], ep["prompt"], ep["summary"],
                            ep["source_sha256"], ep["trust"], ep["archived"],
                        ),
                    )
                    if cur.rowcount == 1:
                        searchable = _episode_searchable_text(ep["prompt"], ep["summary"])
                        fts_text = _fts_index_text(searchable) if searchable else ""
                        conn.execute(
                            "INSERT INTO episodes_fts_word (episode_id, text) VALUES (?, ?)",
                            (ep["episode_id"], fts_text),
                        )
                        conn.execute(
                            "INSERT INTO episodes_fts_trigram (episode_id, text) VALUES (?, ?)",
                            (ep["episode_id"], fts_text),
                        )
                        report["episodes_imported"] += 1
                    else:
                        report["episodes_skipped"] += 1

                conn.execute("COMMIT")
            except BaseException:
                conn.execute("ROLLBACK")
                raise
            self._enforce_permissions()

        return report

    # ------------------------------------------------------------ embeddings

    def upsert_embedding(
        self,
        item_id: str,
        item_kind: str,
        text: str,
        *,
        model_id: Optional[str] = None,
        vector: Optional[Sequence[float]] = None,
    ) -> bool:
        """Store or update a 256-d (or model-dim) int8 embedding for a fact or episode."""
        if item_kind not in ("fact", "episode"):
            raise MemoryStoreError("item_kind must be 'fact' or 'episode'", code="invalid_embedding")
        mid = str(model_id or self.embedding_model_id).strip()
        if not mid:
            return False
        vec = vector
        if vec is None:
            if self.embedder is None:
                return False
            vec = self.embedder(text)
        blob, scale = quantize_i8(vec)
        text_sha = sha256_text(text)
        with self._lock:
            conn = self._begin()
            try:
                conn.execute(
                    """
                    INSERT OR REPLACE INTO embeddings (
                      item_id, item_kind, model_id, dim, vec_i8, scale, text_sha256
                    ) VALUES (?, ?, ?, ?, ?, ?, ?)
                    """,
                    (item_id, item_kind, mid, len(blob), sqlite3.Binary(blob), float(scale), text_sha),
                )
                conn.execute("COMMIT")
            except BaseException:
                conn.execute("ROLLBACK")
                raise
        return True

    def _maybe_embed_locked(self, conn: sqlite3.Connection, item_id: str, item_kind: str, text: str) -> None:
        if self.embedder is None or not self.embedding_model_id:
            return
        try:
            vec = self.embedder(text)
            blob, scale = quantize_i8(vec)
            conn.execute(
                """
                INSERT OR REPLACE INTO embeddings (
                  item_id, item_kind, model_id, dim, vec_i8, scale, text_sha256
                ) VALUES (?, ?, ?, ?, ?, ?, ?)
                """,
                (item_id, item_kind, self.embedding_model_id, len(blob),
                 sqlite3.Binary(blob), float(scale), sha256_text(text)),
            )
        except Exception:
            # Optional Lane 3 degrades cleanly to FTS5-only without aborting writes.
            return

    # ----------------------------------------------------------------- facts

    def add_fact(
        self,
        text: str,
        *,
        user_id: str = DEFAULT_USER_ID,
        scope: str = DEFAULT_SCOPE,
        category: str = "fact",
        source_kind: str = "user_explicit",
        trust: Optional[str] = None,
        confidence: Optional[float] = None,
        source_ref: str = "",
        source_bytes: Optional[bytes] = None,
        source_sha256: Optional[str] = None,
        evidence_span: Optional[Mapping[str, Any]] = None,
        pinned_carrier: Optional[bool] = None,
        valid_from: Optional[float] = None,
        created_at: Optional[float] = None,
        actor: str = "user",
        supersede_fact_ids: Optional[Sequence[str]] = None,
        allow_heuristic_supersede: bool = True,
    ) -> Dict[str, Any]:
        """Add a provenanced fact with credential guard and authority-protected supersession."""
        if not isinstance(text, str) or not text.strip() or "\x00" in text:
            raise MemoryStoreError("Fact text must be a non-empty string", code="invalid_text")
        clean_text = text.strip()
        if not isinstance(source_ref, str) or "\x00" in source_ref:
            raise MemoryStoreError("Invalid source_ref", code="invalid_source_ref")
        if contains_credentials(clean_text) or contains_credentials(source_ref):
            raise CredentialRejectedError("Fact text or source_ref contains a credential marker")

        uid = validate_user_id(user_id)
        sc = validate_scope(scope)
        if category not in CATEGORIES:
            raise MemoryStoreError(f"Invalid category: {category!r}", code="invalid_category")
        if source_kind not in SOURCE_KIND_ORDER:
            raise MemoryStoreError(f"Invalid source_kind: {source_kind!r}", code="invalid_source_kind")

        resolved_trust = _default_trust_for_source_kind(source_kind) if trust is None else trust
        if resolved_trust not in TRUST_ORDER:
            raise MemoryStoreError(f"Invalid trust: {resolved_trust!r}", code="invalid_trust")

        resolved_conf = _default_confidence_for_source_kind(source_kind) if confidence is None else confidence
        if (isinstance(resolved_conf, bool) or not isinstance(resolved_conf, (int, float))
                or not math.isfinite(resolved_conf) or not 0.0 <= float(resolved_conf) <= 1.0):
            raise MemoryStoreError("confidence must be a float in [0.0, 1.0]", code="invalid_confidence")
        resolved_conf = float(resolved_conf)

        span = _normalize_evidence_span(evidence_span, text=clean_text, source_ref=source_ref)

        if source_sha256 is not None:
            if not isinstance(source_sha256, str) or not _SHA256_RE.fullmatch(source_sha256):
                raise MemoryStoreError("source_sha256 must be a 64-char lowercase hex digest", code="invalid_sha256")
            resolved_sha = source_sha256
        elif source_bytes is not None:
            resolved_sha = sha256_bytes(bytes(source_bytes))
        elif isinstance(span.get("quote"), str) and span["quote"]:
            resolved_sha = sha256_text(span["quote"])
        else:
            resolved_sha = sha256_text(clean_text)

        vf = _valid_timestamp(time.time() if valid_from is None else valid_from)
        if vf is None:
            raise MemoryStoreError("Invalid valid_from timestamp", code="invalid_timestamp")
        ca = _valid_timestamp(vf if created_at is None else created_at)
        if ca is None:
            raise MemoryStoreError("Invalid created_at timestamp", code="invalid_timestamp")

        if pinned_carrier is None:
            pinned = 1 if (category in ("profile", "preference")
                           and source_kind in ("user_explicit", "user_correction")) else 0
        else:
            pinned = 1 if pinned_carrier else 0

        norm_key = normalize_fact_key(clean_text)
        fact_id = compute_fact_id(uid, sc, clean_text, resolved_sha, vf)

        with self._lock:
            conn = self._begin()
            try:
                live_rows = conn.execute(
                    "SELECT * FROM facts WHERE user_id = ? AND scope = ? AND valid_to IS NULL",
                    (uid, sc),
                ).fetchall()

                # Check idempotent duplicate: exact live fact at >= authority/trust/pin/category.
                if not supersede_fact_ids:
                    for row in live_rows:
                        if row["norm_key"] != norm_key:
                            continue
                        if (SOURCE_KIND_ORDER[row["source_kind"]] >= SOURCE_KIND_ORDER[source_kind]
                                and TRUST_ORDER[row["trust"]] >= TRUST_ORDER[resolved_trust]
                                and int(row["pinned_carrier"]) >= pinned
                                and row["category"] == category):
                            existing = _row_to_fact(row)
                            conn.execute("COMMIT")
                            return {
                                "added": False,
                                "superseded": False,
                                "superseded_ids": [],
                                "fact": existing,
                                "event_id": None,
                                "capsule_rev": self.capsule_rev(
                                    user_id=uid, scope=sc, include_private=(sc == "private"),
                                ),
                            }

                # Determine facts to supersede while strictly enforcing source_kind & trust authority.
                to_retire: List[sqlite3.Row] = []
                live_by_id = {row["fact_id"]: row for row in live_rows}
                if supersede_fact_ids is not None:
                    for target_id in supersede_fact_ids:
                        target = live_by_id.get(target_id)
                        if target is None:
                            raise MemoryStoreError(f"Target fact not live: {target_id}", code="not_found")
                        if (SOURCE_KIND_ORDER[source_kind] < SOURCE_KIND_ORDER[target["source_kind"]]
                                or TRUST_ORDER[resolved_trust] < TRUST_ORDER[target["trust"]]):
                            raise MemoryStoreError(
                                "Lower authority source_kind cannot supersede higher authority fact",
                                code="authority_denied",
                            )
                        to_retire.append(target)
                elif allow_heuristic_supersede and resolved_trust != "unverified":
                    allow_corr = source_kind == "user_correction"
                    for row in live_rows:
                        if SOURCE_KIND_ORDER[source_kind] < SOURCE_KIND_ORDER[row["source_kind"]]:
                            continue
                        if TRUST_ORDER[resolved_trust] < TRUST_ORDER[row["trust"]]:
                            continue
                        if _heuristic_supersedes(row["text"], clean_text, allow_correction_pattern=allow_corr):
                            to_retire.append(row)

                # If an identical fact_id somehow exists (same timestamp + text + sha), nudge valid_from slightly
                # only when we are actively promoting/replacing an older row.
                existing_same_id = conn.execute(
                    "SELECT fact_id FROM facts WHERE fact_id = ?", (fact_id,)
                ).fetchone()
                if existing_same_id is not None:
                    vf = vf + 1e-6
                    fact_id = compute_fact_id(uid, sc, clean_text, resolved_sha, vf)

                superseded_records: List[Dict[str, Any]] = []
                for row in to_retire:
                    if row["fact_id"] == fact_id:
                        continue
                    conn.execute(
                        "UPDATE facts SET valid_to = ?, superseded_by = ? WHERE fact_id = ?",
                        (vf, fact_id, row["fact_id"]),
                    )
                    superseded_records.append({
                        "fact_id": row["fact_id"],
                        "prev_valid_to": row["valid_to"],
                        "prev_superseded_by": row["superseded_by"],
                    })

                conn.execute(
                    """
                    INSERT INTO facts (
                      fact_id, user_id, scope, category, text, norm_key,
                      source_kind, trust, confidence, source_ref, source_sha256,
                      evidence_span, valid_from, valid_to, superseded_by,
                      pinned_carrier, created_at
                    ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULL, NULL, ?, ?)
                    """,
                    (
                        fact_id, uid, sc, category, clean_text, norm_key,
                        source_kind, resolved_trust, resolved_conf, source_ref, resolved_sha,
                        canonical_json(span), vf, pinned, ca,
                    ),
                )
                fts_text = _fts_index_text(clean_text)
                conn.execute(
                    "INSERT INTO facts_fts_word (fact_id, text) VALUES (?, ?)",
                    (fact_id, fts_text),
                )
                conn.execute(
                    "INSERT INTO facts_fts_trigram (fact_id, text) VALUES (?, ?)",
                    (fact_id, fts_text),
                )
                self._maybe_embed_locked(conn, fact_id, "fact", clean_text)

                if superseded_records:
                    action = "correct" if source_kind == "user_correction" else "supersede"
                    prev_id = superseded_records[0]["fact_id"]
                else:
                    action = "add"
                    prev_id = ""
                detail = {
                    "user_id": uid,
                    "scope": sc,
                    "category": category,
                    "source_kind": source_kind,
                    "superseded": superseded_records,
                }
                ev_cur = conn.execute(
                    """
                    INSERT INTO memory_events (ts, actor, action, fact_id, prev_fact_id, snapshot_id, detail_json)
                    VALUES (?, ?, ?, ?, ?, '', ?)
                    """,
                    (ca, str(actor or "user"), action, fact_id, prev_id, canonical_json(detail)),
                )
                event_id = int(ev_cur.lastrowid)
                saved = _row_to_fact(
                    conn.execute("SELECT * FROM facts WHERE fact_id = ?", (fact_id,)).fetchone()
                )
                conn.execute("COMMIT")
            except BaseException:
                conn.execute("ROLLBACK")
                raise
            self._enforce_permissions()

        return {
            "added": True,
            "superseded": bool(superseded_records),
            "superseded_ids": [item["fact_id"] for item in superseded_records],
            "fact": saved,
            "event_id": event_id,
            "capsule_rev": self.capsule_rev(
                user_id=uid, scope=sc, include_private=(sc == "private"),
            ),
        }

    def add_episode(
        self,
        *,
        prompt: str = "",
        summary: str = "",
        kind: str = "episode",
        user_id: str = DEFAULT_USER_ID,
        scope: str = DEFAULT_SCOPE,
        session_id: str = "",
        turn_id: str = "",
        ts: Optional[float] = None,
        source_bytes: Optional[bytes] = None,
        archived: bool = False,
    ) -> Dict[str, Any]:
        """Record an unverified episodic interaction in SQLite + FTS5."""
        uid = validate_user_id(user_id)
        sc = validate_scope(scope)
        clean_prompt = str(prompt or "")
        clean_summary = str(summary or "")
        if contains_credentials(clean_prompt) or contains_credentials(clean_summary):
            raise CredentialRejectedError("Episode text contains a credential marker")
        stamp = _valid_timestamp(time.time() if ts is None else ts)
        if stamp is None:
            raise MemoryStoreError("Invalid episode timestamp", code="invalid_timestamp")
        clean_kind = str(kind or "episode")
        source_sha = (
            sha256_bytes(bytes(source_bytes))
            if source_bytes is not None
            else sha256_text(canonical_json([clean_kind, clean_prompt, clean_summary, stamp]))
        )
        episode_id = compute_episode_id(uid, sc, stamp, clean_kind, clean_prompt, clean_summary, source_sha)

        with self._lock:
            conn = self._begin()
            try:
                cur = conn.execute(
                    """
                    INSERT OR IGNORE INTO episodes (
                      episode_id, user_id, scope, ts, kind, session_id, turn_id,
                      prompt, summary, source_sha256, trust, archived
                    ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'unverified', ?)
                    """,
                    (
                        episode_id, uid, sc, stamp, clean_kind, str(session_id or ""),
                        str(turn_id or ""), clean_prompt, clean_summary, source_sha,
                        1 if archived else 0,
                    ),
                )
                added = cur.rowcount == 1
                if added:
                    searchable = _episode_searchable_text(clean_prompt, clean_summary)
                    fts_text = _fts_index_text(searchable) if searchable else ""
                    conn.execute(
                        "INSERT INTO episodes_fts_word (episode_id, text) VALUES (?, ?)",
                        (episode_id, fts_text),
                    )
                    conn.execute(
                        "INSERT INTO episodes_fts_trigram (episode_id, text) VALUES (?, ?)",
                        (episode_id, fts_text),
                    )
                    if searchable:
                        self._maybe_embed_locked(conn, episode_id, "episode", searchable)
                saved = _row_to_episode(
                    conn.execute("SELECT * FROM episodes WHERE episode_id = ?", (episode_id,)).fetchone()
                )
                conn.execute("COMMIT")
            except BaseException:
                conn.execute("ROLLBACK")
                raise
            self._enforce_permissions()
        return {"added": added, "episode": saved}

    def get_fact(self, fact_id: str) -> Optional[Dict[str, Any]]:
        if not isinstance(fact_id, str) or not fact_id:
            return None
        with self._lock:
            row = self._connect().execute(
                "SELECT * FROM facts WHERE fact_id = ?", (fact_id,)
            ).fetchone()
        return None if row is None else _row_to_fact(row)

    def fetch_facts_for_scopes(
        self,
        *,
        user_id: str = DEFAULT_USER_ID,
        scopes: Sequence[str],
        as_of: Optional[Union[float, int, str]] = None,
        now: Optional[float] = None,
    ) -> List[Dict[str, Any]]:
        """Read active facts for pre-validated ``scopes`` without recomputing ``capsule_rev``."""
        uid = validate_user_id(user_id)
        if not scopes:
            return []
        cutoff: Optional[float] = None
        historical = False
        if as_of is not None:
            cutoff, historical = parse_as_of(as_of, now=now)
        placeholders = ",".join("?" for _ in scopes)
        extra_clause = "" if cutoff is not None else " AND valid_to IS NULL"
        with self._lock:
            rows = self._connect().execute(
                f"SELECT * FROM facts WHERE user_id = ? AND scope IN ({placeholders}){extra_clause} "
                f"ORDER BY pinned_carrier DESC, valid_from DESC, fact_id ASC",
                [uid, *scopes],
            ).fetchall()
        facts = [_row_to_fact(row) for row in rows]
        if cutoff is not None:
            facts = [
                fact for fact in facts
                if fact_is_active_at(
                    None if fact["evidence_span"].get("legacy_missing_valid_from") else fact["valid_from"],
                    fact["valid_to"],
                    cutoff,
                    historical=historical,
                )
            ]
        return facts

    def list_facts(
        self,
        *,
        user_id: str = DEFAULT_USER_ID,
        scope: Optional[str] = None,
        include_retired: bool = False,
        include_private: Optional[bool] = None,
        category: Optional[str] = None,
        limit: int = 100,
        offset: int = 0,
        as_of: Optional[Union[float, int, str]] = None,
        now: Optional[float] = None,
    ) -> Dict[str, Any]:
        """List facts for a user/scope with pagination and deterministic ordering."""
        uid = validate_user_id(user_id)
        if category is not None and category not in CATEGORIES:
            raise MemoryStoreError(f"Invalid category: {category!r}", code="invalid_category")
        if limit < 0 or offset < 0:
            raise MemoryStoreError("limit and offset must be non-negative", code="invalid_pagination")

        clauses = ["user_id = ?"]
        params: List[Any] = [uid]
        rev_scope = DEFAULT_SCOPE
        rev_private = False

        if scope not in (None, "", "all", "*"):
            validated_scope = validate_scope(scope)
            if validated_scope == "private" and include_private is False:
                return {
                    "facts": [],
                    "total": 0,
                    "capsule_rev": self.capsule_rev(user_id=uid, scope=DEFAULT_SCOPE, include_private=False),
                }
            clauses.append("scope = ?")
            params.append(validated_scope)
            rev_scope = validated_scope
            rev_private = validated_scope == "private"
        else:
            if not include_private:
                clauses.append("scope != 'private'")
            else:
                rev_private = True

        if category is not None:
            clauses.append("category = ?")
            params.append(category)

        cutoff: Optional[float] = None
        historical = False
        if as_of is not None:
            cutoff, historical = parse_as_of(as_of, now=now)
        elif not include_retired:
            clauses.append("valid_to IS NULL")

        where_sql = " AND ".join(clauses)
        with self._lock:
            rows = self._connect().execute(
                f"SELECT * FROM facts WHERE {where_sql} ORDER BY pinned_carrier DESC, valid_from DESC, fact_id ASC",
                params,
            ).fetchall()

        facts = [_row_to_fact(row) for row in rows]
        if cutoff is not None:
            facts = [
                fact for fact in facts
                if fact_is_active_at(
                    None if fact["evidence_span"].get("legacy_missing_valid_from") else fact["valid_from"],
                    fact["valid_to"],
                    cutoff,
                    historical=historical,
                )
            ]

        total = len(facts)
        sliced = facts[offset:offset + limit] if limit > 0 else []
        return {
            "facts": sliced,
            "total": total,
            "capsule_rev": self.capsule_rev(
                user_id=uid, scope=rev_scope, include_private=rev_private,
            ),
        }

    def pin_fact(
        self,
        fact_id: str,
        pinned: bool = True,
        *,
        actor: str = "user",
        now: Optional[float] = None,
    ) -> Dict[str, Any]:
        """Pin or unpin a live fact in the sealed Carrier capsule."""
        stamp = _valid_timestamp(time.time() if now is None else now)
        if stamp is None:
            raise MemoryStoreError("Invalid timestamp", code="invalid_timestamp")
        new_pin = 1 if pinned else 0
        with self._lock:
            conn = self._begin()
            try:
                row = conn.execute("SELECT * FROM facts WHERE fact_id = ?", (fact_id,)).fetchone()
                if row is None:
                    raise MemoryStoreError(f"Fact not found: {fact_id}", code="not_found")
                if row["valid_to"] is not None:
                    raise MemoryStoreError(f"Cannot pin retired fact: {fact_id}", code="fact_retired")
                prev_pin = int(row["pinned_carrier"])
                conn.execute("UPDATE facts SET pinned_carrier = ? WHERE fact_id = ?", (new_pin, fact_id))
                detail = {
                    "prev_pinned": bool(prev_pin),
                    "new_pinned": bool(new_pin),
                    "user_id": row["user_id"],
                    "scope": row["scope"],
                }
                ev_cur = conn.execute(
                    """
                    INSERT INTO memory_events (ts, actor, action, fact_id, prev_fact_id, snapshot_id, detail_json)
                    VALUES (?, ?, 'pin', ?, '', '', ?)
                    """,
                    (stamp, str(actor or "user"), fact_id, canonical_json(detail)),
                )
                event_id = int(ev_cur.lastrowid)
                uid, sc = row["user_id"], row["scope"]
                conn.execute("COMMIT")
            except BaseException:
                conn.execute("ROLLBACK")
                raise
        return {
            "fact_id": fact_id,
            "pinned_carrier": bool(new_pin),
            "event_id": event_id,
            "capsule_rev": self.capsule_rev(
                user_id=uid, scope=sc, include_private=(sc == "private"),
            ),
        }

    def forget_fact(
        self,
        fact_id: str,
        *,
        reason: str = "",
        hard_delete: bool = False,
        actor: str = "user",
        now: Optional[float] = None,
    ) -> Dict[str, Any]:
        """Soft-tombstone (undoable) or hard-purge (irreversible) one fact."""
        stamp = _valid_timestamp(time.time() if now is None else now)
        if stamp is None:
            raise MemoryStoreError("Invalid timestamp", code="invalid_timestamp")
        clean_reason = str(reason or "")[:300]
        if contains_credentials(clean_reason):
            raise CredentialRejectedError("Reason contains a credential marker")

        with self._lock:
            conn = self._begin()
            try:
                row = conn.execute("SELECT * FROM facts WHERE fact_id = ?", (fact_id,)).fetchone()
                if row is None:
                    raise MemoryStoreError(f"Fact not found: {fact_id}", code="not_found")
                uid, sc = row["user_id"], row["scope"]
                if hard_delete:
                    conn.execute("DELETE FROM facts WHERE fact_id = ?", (fact_id,))
                    conn.execute("DELETE FROM facts_fts_word WHERE fact_id = ?", (fact_id,))
                    conn.execute("DELETE FROM facts_fts_trigram WHERE fact_id = ?", (fact_id,))
                    conn.execute(
                        "DELETE FROM embeddings WHERE item_id = ? AND item_kind = 'fact'",
                        (fact_id,),
                    )
                    ev_cur = conn.execute(
                        """
                        INSERT INTO memory_events (ts, actor, action, fact_id, prev_fact_id, snapshot_id, detail_json)
                        VALUES (?, ?, 'hard_delete', ?, '', '', ?)
                        """,
                        (
                            stamp,
                            str(actor or "user"),
                            fact_id,
                            canonical_json({"reason": clean_reason, "reversible": False, "user_id": uid, "scope": sc}),
                        ),
                    )
                else:
                    if row["valid_to"] is not None:
                        raise MemoryStoreError(f"Fact is already retired: {fact_id}", code="already_retired")
                    conn.execute(
                        "UPDATE facts SET valid_to = ?, superseded_by = ? WHERE fact_id = ?",
                        (stamp, FORGOTTEN_MARKER, fact_id),
                    )
                    ev_cur = conn.execute(
                        """
                        INSERT INTO memory_events (ts, actor, action, fact_id, prev_fact_id, snapshot_id, detail_json)
                        VALUES (?, ?, 'forget', ?, '', '', ?)
                        """,
                        (
                            stamp,
                            str(actor or "user"),
                            fact_id,
                            canonical_json({
                                "reason": clean_reason,
                                "prev_valid_to": row["valid_to"],
                                "prev_superseded_by": row["superseded_by"],
                                "user_id": uid,
                                "scope": sc,
                            }),
                        ),
                    )
                event_id = int(ev_cur.lastrowid)
                conn.execute("COMMIT")
            except BaseException:
                conn.execute("ROLLBACK")
                raise
            self._enforce_permissions()

        return {
            "forgotten": True,
            "hard_delete": bool(hard_delete),
            "fact_id": fact_id,
            "event_id": event_id,
            "capsule_rev": self.capsule_rev(
                user_id=uid, scope=sc, include_private=(sc == "private"),
            ),
        }

    def undo(
        self,
        event_id: Optional[int] = None,
        *,
        actor: str = "user",
        now: Optional[float] = None,
    ) -> Dict[str, Any]:
        """Atomically reverse the latest or named reversible ``memory_events`` entry."""
        stamp = _valid_timestamp(time.time() if now is None else now)
        if stamp is None:
            raise MemoryStoreError("Invalid timestamp", code="invalid_timestamp")

        with self._lock:
            conn = self._begin()
            try:
                undone_ids: Set[int] = set()
                for ev in conn.execute("SELECT detail_json FROM memory_events WHERE action = 'undo'").fetchall():
                    try:
                        parsed = json.loads(ev["detail_json"])
                        if isinstance(parsed, dict) and isinstance(parsed.get("undone_event_id"), int):
                            undone_ids.add(parsed["undone_event_id"])
                    except ValueError:
                        continue

                if event_id is None:
                    target_row = None
                    for candidate in conn.execute(
                        "SELECT * FROM memory_events ORDER BY event_id DESC"
                    ).fetchall():
                        cid = int(candidate["event_id"])
                        if cid in undone_ids:
                            continue
                        if candidate["action"] in _REVERSIBLE_ACTIONS:
                            target_row = candidate
                            break
                    if target_row is None:
                        raise MemoryStoreError("No reversible memory event to undo", code="not_reversible")
                else:
                    target_row = conn.execute(
                        "SELECT * FROM memory_events WHERE event_id = ?", (int(event_id),)
                    ).fetchone()
                    if target_row is None:
                        raise MemoryStoreError(f"Event not found: {event_id}", code="not_found")
                    if int(target_row["event_id"]) in undone_ids:
                        raise MemoryStoreError(f"Event already undone: {event_id}", code="not_reversible")
                    if target_row["action"] not in _REVERSIBLE_ACTIONS:
                        raise MemoryStoreError(
                            f"Event action {target_row['action']!r} is not reversible",
                            code="not_reversible",
                        )

                target_id = int(target_row["event_id"])
                action = target_row["action"]
                fact_id = target_row["fact_id"]
                detail = json.loads(target_row["detail_json"]) if target_row["detail_json"] else {}
                uid = str(detail.get("user_id") or DEFAULT_USER_ID)
                sc = str(detail.get("scope") or DEFAULT_SCOPE)
                restored_ids: List[str] = []

                if action == "dream_commit":
                    snap_id = target_row["snapshot_id"]
                    conn.execute("ROLLBACK")
                    if not snap_id:
                        raise MemoryStoreError("dream_commit event has no snapshot_id", code="not_reversible")
                    rb = self.rollback_snapshot(snap_id, actor=actor, reason=f"undo event {target_id}", now=stamp)
                    return {
                        "undone": True,
                        "undone_event_id": target_id,
                        "undone_action": action,
                        "fact_id": "",
                        "restored_fact_ids": [],
                        "event_id": rb["event_id"],
                        "capsule_rev": rb["capsule_rev"],
                    }

                if action == "forget":
                    fact_row = conn.execute("SELECT * FROM facts WHERE fact_id = ?", (fact_id,)).fetchone()
                    if fact_row is None:
                        raise MemoryStoreError(f"Fact was hard-deleted and cannot be restored: {fact_id}", code="not_reversible")
                    uid, sc = fact_row["user_id"], fact_row["scope"]
                    conn.execute(
                        "UPDATE facts SET valid_to = ?, superseded_by = ? WHERE fact_id = ?",
                        (detail.get("prev_valid_to"), detail.get("prev_superseded_by"), fact_id),
                    )
                    restored_ids.append(fact_id)
                elif action in ("add", "correct", "supersede"):
                    fact_row = conn.execute("SELECT * FROM facts WHERE fact_id = ?", (fact_id,)).fetchone()
                    if fact_row is not None:
                        uid, sc = fact_row["user_id"], fact_row["scope"]
                        # Zero-width [valid_from, valid_from) interval guarantees activeAt == false for all timestamps.
                        conn.execute(
                            "UPDATE facts SET valid_to = valid_from, superseded_by = ? WHERE fact_id = ?",
                            (UNDONE_MARKER, fact_id),
                        )
                    for item in detail.get("superseded") or []:
                        old_id = item.get("fact_id")
                        if not old_id:
                            continue
                        old_row = conn.execute("SELECT fact_id FROM facts WHERE fact_id = ?", (old_id,)).fetchone()
                        if old_row is not None:
                            conn.execute(
                                "UPDATE facts SET valid_to = ?, superseded_by = ? WHERE fact_id = ?",
                                (item.get("prev_valid_to"), item.get("prev_superseded_by"), old_id),
                            )
                            restored_ids.append(old_id)
                elif action == "pin":
                    fact_row = conn.execute("SELECT * FROM facts WHERE fact_id = ?", (fact_id,)).fetchone()
                    if fact_row is None:
                        raise MemoryStoreError(f"Fact not found: {fact_id}", code="not_found")
                    uid, sc = fact_row["user_id"], fact_row["scope"]
                    conn.execute(
                        "UPDATE facts SET pinned_carrier = ? WHERE fact_id = ?",
                        (1 if detail.get("prev_pinned") else 0, fact_id),
                    )
                    restored_ids.append(fact_id)

                ev_cur = conn.execute(
                    """
                    INSERT INTO memory_events (ts, actor, action, fact_id, prev_fact_id, snapshot_id, detail_json)
                    VALUES (?, ?, 'undo', ?, '', '', ?)
                    """,
                    (
                        stamp,
                        str(actor or "user"),
                        fact_id,
                        canonical_json({
                            "undone_event_id": target_id,
                            "undone_action": action,
                            "restored_fact_ids": restored_ids,
                            "user_id": uid,
                            "scope": sc,
                        }),
                    ),
                )
                new_event_id = int(ev_cur.lastrowid)
                conn.execute("COMMIT")
            except BaseException:
                if conn.in_transaction:
                    conn.execute("ROLLBACK")
                raise

        return {
            "undone": True,
            "undone_event_id": target_id,
            "undone_action": action,
            "fact_id": fact_id,
            "restored_fact_ids": restored_ids,
            "event_id": new_event_id,
            "capsule_rev": self.capsule_rev(
                user_id=uid, scope=sc, include_private=(sc == "private"),
            ),
        }

    # -------------------------------------------------------- hybrid search

    def _lane_word_facts(
        self,
        conn: sqlite3.Connection,
        units: Sequence[Dict[str, Any]],
        allowed_ids: Set[str],
    ) -> Tuple[List[str], Dict[str, Set[int]]]:
        """Lane 1: High-precision word/symbol/prefix/compound FTS5 BM25 ranking."""
        if not units or not allowed_ids:
            return [], {}
        doc_scores: Dict[str, float] = {}
        doc_matched_units: Dict[str, Set[int]] = {}

        def _query_expr(expr: str, unit_idx: int, multiplier: float) -> None:
            try:
                rows = conn.execute(
                    "SELECT fact_id, bm25(facts_fts_word) AS score FROM facts_fts_word "
                    "WHERE facts_fts_word MATCH ? ORDER BY score ASC LIMIT 200",
                    (expr,),
                ).fetchall()
            except sqlite3.OperationalError:
                return
            for row in rows:
                fid = row["fact_id"]
                if fid not in allowed_ids:
                    continue
                # bm25() in SQLite FTS5 is negative (more negative = better).
                gain = (-float(row["score"]) + 1.0) * multiplier
                doc_scores[fid] = doc_scores.get(fid, 0.0) + gain
                doc_matched_units.setdefault(fid, set()).add(unit_idx)

        for idx, unit in enumerate(units):
            # Exact token / folded forms (weight 1.0)
            exact_clauses = [_fts_quote(form) for form in unit["forms"] if form]
            if exact_clauses:
                _query_expr(" OR ".join(exact_clauses), idx, 1.0)

            # Prefix match for inflection & prefix compounds (len >= 4, non-symbol)
            if not unit["is_symbol"]:
                prefix_clauses = [
                    _fts_quote(form) + "*"
                    for form in unit["forms"]
                    if len(form) >= 4 and form.isalpha()
                ]
                for stem in unit["stems"]:
                    if len(stem) >= 3:
                        prefix_clauses.append(_fts_quote(stem))
                        if len(stem) >= 4:
                            prefix_clauses.append(_fts_quote(stem) + "*")
                if prefix_clauses:
                    _query_expr(" OR ".join(dict.fromkeys(prefix_clauses)), idx, 0.85)

                # Vocabulary-guided compound subword matching (len >= 4 exact word match)
                if unit["compounds"]:
                    comp_clauses = [_fts_quote(part) for part in unit["compounds"]]
                    _query_expr(" OR ".join(comp_clauses), idx, 0.70)

        ranked = sorted(doc_scores.items(), key=lambda pair: (-pair[1], pair[0]))
        return [fid for fid, _ in ranked], doc_matched_units

    def _lane_trigram_facts(
        self,
        conn: sqlite3.Connection,
        units: Sequence[Dict[str, Any]],
        allowed_ids: Set[str],
    ) -> Tuple[List[str], Dict[str, Set[int]]]:
        """Lane 2: Subword trigram FTS5 BM25 for German compounds, umlauts, and exact IDs."""
        if not units or not allowed_ids:
            return [], {}
        doc_scores: Dict[str, float] = {}
        doc_matched_units: Dict[str, Set[int]] = {}

        def _query_trigram(term: str, unit_idx: int, multiplier: float) -> None:
            if len(term) < 3:
                return
            try:
                rows = conn.execute(
                    "SELECT fact_id, bm25(facts_fts_trigram) AS score FROM facts_fts_trigram "
                    "WHERE facts_fts_trigram MATCH ? ORDER BY score ASC LIMIT 200",
                    (_fts_quote(term),),
                ).fetchall()
            except sqlite3.OperationalError:
                return
            for row in rows:
                fid = row["fact_id"]
                if fid not in allowed_ids:
                    continue
                gain = (-float(row["score"]) + 1.0) * multiplier
                doc_scores[fid] = doc_scores.get(fid, 0.0) + gain
                doc_matched_units.setdefault(fid, set()).add(unit_idx)

        for idx, unit in enumerate(units):
            seen_terms: Set[str] = set()
            for form in unit["forms"]:
                if len(form) >= 3 and form not in seen_terms:
                    seen_terms.add(form)
                    _query_trigram(form, idx, 1.0)
            for stem in unit["stems"]:
                if len(stem) >= 4 and stem not in seen_terms:
                    seen_terms.add(stem)
                    _query_trigram(stem, idx, 0.85)

        ranked = sorted(doc_scores.items(), key=lambda pair: (-pair[1], pair[0]))
        return [fid for fid, _ in ranked], doc_matched_units

    def _lane_vec_items(
        self,
        conn: sqlite3.Connection,
        query: str,
        item_kind: str,
        allowed_text_sha: Mapping[str, str],
        *,
        min_cosine: float = DEFAULT_MIN_COSINE,
    ) -> Tuple[List[str], bool]:
        """Lane 3 (Optional): Local int8 cosine similarity; returns (ranked_ids, used_vec)."""
        if self.embedder is None or not self.embedding_model_id or not allowed_text_sha:
            return [], False
        rows = conn.execute(
            "SELECT item_id, vec_i8, scale, text_sha256 FROM embeddings "
            "WHERE item_kind = ? AND model_id = ?",
            (item_kind, self.embedding_model_id),
        ).fetchall()
        eligible = [
            row for row in rows
            if row["item_id"] in allowed_text_sha
            and row["text_sha256"] == allowed_text_sha[row["item_id"]]
        ]
        if not eligible:
            return [], False
        try:
            q_vec = [float(x) for x in self.embedder(query)]
        except Exception:
            return [], False
        scored: List[Tuple[float, str]] = []
        for row in eligible:
            cos = cosine_similarity_i8(q_vec, bytes(row["vec_i8"]), float(row["scale"]))
            if cos >= min_cosine:
                scored.append((cos, row["item_id"]))
        scored.sort(key=lambda pair: (-pair[0], pair[1]))
        return [item_id for _, item_id in scored], True

    def _search_episodes_locked(
        self,
        conn: sqlite3.Connection,
        query: str,
        units: Sequence[Dict[str, Any]],
        uid: str,
        scopes: Sequence[str],
        cutoff: float,
        min_score: float,
        min_cosine: float,
    ) -> Tuple[List[Dict[str, Any]], bool]:
        if not scopes or not units:
            return [], False
        placeholders = ",".join("?" for _ in scopes)
        rows = conn.execute(
            f"SELECT * FROM episodes WHERE user_id = ? AND scope IN ({placeholders}) "
            f"AND kind != 'reflect' AND ts <= ?",
            [uid, *scopes, cutoff],
        ).fetchall()
        if not rows:
            return [], False
        ep_by_id = {row["episode_id"]: _row_to_episode(row) for row in rows}
        allowed_ids = set(ep_by_id)

        word_scores: Dict[str, float] = {}
        tri_scores: Dict[str, float] = {}
        matched_units: Dict[str, Set[int]] = {}

        for idx, unit in enumerate(units):
            clauses = [_fts_quote(form) for form in unit["forms"] if form]
            if not unit["is_symbol"]:
                for stem in unit["stems"]:
                    if len(stem) >= 3:
                        clauses.append(_fts_quote(stem))
                for part in unit["compounds"]:
                    clauses.append(_fts_quote(part))
            if clauses:
                try:
                    found = conn.execute(
                        "SELECT episode_id, bm25(episodes_fts_word) AS score FROM episodes_fts_word "
                        "WHERE episodes_fts_word MATCH ? ORDER BY score ASC LIMIT 200",
                        (" OR ".join(dict.fromkeys(clauses)),),
                    ).fetchall()
                except sqlite3.OperationalError:
                    found = []
                for row in found:
                    eid = row["episode_id"]
                    if eid in allowed_ids:
                        word_scores[eid] = word_scores.get(eid, 0.0) + (-float(row["score"]) + 1.0)
                        matched_units.setdefault(eid, set()).add(idx)

            for form in unit["forms"]:
                if len(form) < 3:
                    continue
                try:
                    found = conn.execute(
                        "SELECT episode_id, bm25(episodes_fts_trigram) AS score FROM episodes_fts_trigram "
                        "WHERE episodes_fts_trigram MATCH ? ORDER BY score ASC LIMIT 200",
                        (_fts_quote(form),),
                    ).fetchall()
                except sqlite3.OperationalError:
                    found = []
                for row in found:
                    eid = row["episode_id"]
                    if eid in allowed_ids:
                        tri_scores[eid] = tri_scores.get(eid, 0.0) + (-float(row["score"]) + 1.0)
                        matched_units.setdefault(eid, set()).add(idx)

        word_ranked = [eid for eid, _ in sorted(word_scores.items(), key=lambda p: (-p[1], p[0]))]
        tri_ranked = [eid for eid, _ in sorted(tri_scores.items(), key=lambda p: (-p[1], p[0]))]
        allowed_sha = {
            eid: sha256_text(_episode_searchable_text(ep["prompt"], ep["summary"]))
            for eid, ep in ep_by_id.items()
        }
        vec_ranked, used_vec = self._lane_vec_items(
            conn, query, "episode", allowed_sha, min_cosine=min_cosine
        )

        word_rank = {eid: rank for rank, eid in enumerate(word_ranked, 1)}
        tri_rank = {eid: rank for rank, eid in enumerate(tri_ranked, 1)}
        vec_rank = {eid: rank for rank, eid in enumerate(vec_ranked, 1)}
        has_specific = len(units) >= 2 and any(not u["generic"] for u in units)

        hits: List[Dict[str, Any]] = []
        for eid in set(word_rank) | set(tri_rank) | set(vec_rank):
            in_vec = eid in vec_rank
            if has_specific and not in_vec:
                m_idx = matched_units.get(eid, set())
                if not any(not units[i]["generic"] for i in m_idx):
                    continue
            score = (
                (RRF_WEIGHT_WORD / (RRF_K + word_rank[eid]) if eid in word_rank else 0.0)
                + (RRF_WEIGHT_TRIGRAM / (RRF_K + tri_rank[eid]) if eid in tri_rank else 0.0)
                + (RRF_WEIGHT_VEC / (RRF_K + vec_rank[eid]) if in_vec else 0.0)
            )
            if score < min_score:
                continue
            ep = ep_by_id[eid]
            lanes = []
            if eid in word_rank:
                lanes.append("word")
            if eid in tri_rank:
                lanes.append("trigram")
            if in_vec:
                lanes.append("vec")
            hits.append({
                "item_kind": "episode",
                "episode_id": eid,
                "fact_id": None,
                "text": _episode_searchable_text(ep["prompt"], ep["summary"]),
                "scope": ep["scope"],
                "category": "episode",
                "source_kind": "observed",
                "trust": ep["trust"],
                "confidence": 0.5,
                "score": round(score, 6),
                "lanes": lanes,
                "ts": ep["ts"],
                "valid_from": ep["ts"],
                "source_ref": ep["kind"],
                "evidence_span": {},
                "pinned_carrier": False,
            })
        hits.sort(key=lambda h: (-h["score"], -(h["ts"] or 0.0), h["episode_id"]))
        return hits, used_vec

    def search(
        self,
        query: str,
        *,
        user_id: str = DEFAULT_USER_ID,
        scope: str = DEFAULT_SCOPE,
        include_private: bool = False,
        project_id: str = "",
        allowed_scopes: Optional[Sequence[str]] = None,
        k: int = 6,
        max_tokens: Optional[int] = None,
        as_of: Optional[Union[float, int, str]] = None,
        now: Optional[float] = None,
        include_episodes: bool = False,
        exclude_fact_ids: Iterable[str] = (),
        min_score: float = DEFAULT_MIN_SCORE_FLOOR,
        min_cosine: float = DEFAULT_MIN_COSINE,
    ) -> Dict[str, Any]:
        """Hybrid RRF (k=60) search with scope isolation, bi-temporal filter, and abstention floor."""
        uid = validate_user_id(user_id)
        scopes = resolve_allowed_scopes(
            scope=scope,
            include_private=include_private,
            project_id=project_id,
            allowed_scopes=allowed_scopes,
        )
        cutoff, historical = parse_as_of(as_of, now=now)
        excluded = set(exclude_fact_ids)
        rev = self.capsule_rev(
            user_id=uid,
            scope=scope,
            include_private=include_private,
            project_id=project_id,
        )

        if not isinstance(query, str) or not query.strip() or k <= 0 or not scopes:
            return {
                "query": str(query or ""),
                "hits": [],
                "degraded_mode": self.degraded_mode(),
                "included_scopes": scopes,
                "capsule_rev": rev,
            }
        if max_tokens is not None and max_tokens <= 0:
            return {
                "query": query,
                "hits": [],
                "degraded_mode": self.degraded_mode(),
                "included_scopes": scopes,
                "capsule_rev": rev,
            }

        units = _extract_query_units(query)
        if not units:
            return {
                "query": query,
                "hits": [],
                "degraded_mode": self.degraded_mode(),
                "included_scopes": scopes,
                "capsule_rev": rev,
            }

        with self._lock:
            conn = self._connect()
            placeholders = ",".join("?" for _ in scopes)
            rows = conn.execute(
                f"SELECT * FROM facts WHERE user_id = ? AND scope IN ({placeholders})",
                [uid, *scopes],
            ).fetchall()

            active_facts: Dict[str, Dict[str, Any]] = {}
            for row in rows:
                fact = _row_to_fact(row)
                if fact["fact_id"] in excluded:
                    continue
                vf = None if fact["evidence_span"].get("legacy_missing_valid_from") else fact["valid_from"]
                if fact_is_active_at(vf, fact["valid_to"], cutoff, historical=historical):
                    active_facts[fact["fact_id"]] = fact

            allowed_ids = set(active_facts)
            word_ranked, word_units = self._lane_word_facts(conn, units, allowed_ids)
            tri_ranked, tri_units = self._lane_trigram_facts(conn, units, allowed_ids)
            allowed_sha = {fid: sha256_text(fact["text"]) for fid, fact in active_facts.items()}
            vec_ranked, used_vec_facts = self._lane_vec_items(
                conn, query, "fact", allowed_sha, min_cosine=min_cosine
            )

            word_rank = {fid: rank for rank, fid in enumerate(word_ranked, 1)}
            tri_rank = {fid: rank for rank, fid in enumerate(tri_ranked, 1)}
            vec_rank = {fid: rank for rank, fid in enumerate(vec_ranked, 1)}
            has_specific = len(units) >= 2 and any(not u["generic"] for u in units)

            fact_hits: List[Dict[str, Any]] = []
            for fid in set(word_rank) | set(tri_rank) | set(vec_rank):
                in_vec = fid in vec_rank
                if has_specific and not in_vec:
                    matched = word_units.get(fid, set()) | tri_units.get(fid, set())
                    if not any(not units[i]["generic"] for i in matched):
                        continue
                score = (
                    (RRF_WEIGHT_WORD / (RRF_K + word_rank[fid]) if fid in word_rank else 0.0)
                    + (RRF_WEIGHT_TRIGRAM / (RRF_K + tri_rank[fid]) if fid in tri_rank else 0.0)
                    + (RRF_WEIGHT_VEC / (RRF_K + vec_rank[fid]) if in_vec else 0.0)
                )
                if score < min_score:
                    continue
                fact = active_facts[fid]
                lanes = []
                if fid in word_rank:
                    lanes.append("word")
                if fid in tri_rank:
                    lanes.append("trigram")
                if in_vec:
                    lanes.append("vec")
                fact_hits.append({
                    "item_kind": "fact",
                    "fact_id": fid,
                    "episode_id": None,
                    "text": fact["text"],
                    "scope": fact["scope"],
                    "category": fact["category"],
                    "source_kind": fact["source_kind"],
                    "trust": fact["trust"],
                    "confidence": fact["confidence"],
                    "score": round(score, 6),
                    "lanes": lanes,
                    "valid_from": fact["valid_from"],
                    "source_ref": fact["source_ref"],
                    "source_sha256": fact["source_sha256"],
                    "evidence_span": fact["evidence_span"],
                    "pinned_carrier": fact["pinned_carrier"],
                })

            fact_hits.sort(
                key=lambda h: (
                    -h["score"],
                    -SOURCE_KIND_ORDER.get(h["source_kind"], 0),
                    -TRUST_ORDER.get(h["trust"], 0),
                    -(h["valid_from"] or 0.0),
                    h["fact_id"],
                )
            )

            episode_hits: List[Dict[str, Any]] = []
            used_vec_eps = False
            if include_episodes:
                episode_hits, used_vec_eps = self._search_episodes_locked(
                    conn, query, units, uid, scopes, cutoff, min_score, min_cosine
                )

        combined = fact_hits + episode_hits
        if max_tokens is not None:
            selected = select_budgeted_items(combined, k, max_tokens, _hit_token_cost)
        else:
            selected = combined[:k]

        mode = "hybrid_fts5_vec" if (used_vec_facts or used_vec_eps) else "fts5_only"
        return {
            "query": query,
            "hits": selected,
            "degraded_mode": mode,
            "included_scopes": scopes,
            "capsule_rev": rev,
        }

    # -------------------------------------------------------------- inspect

    def inspect(
        self,
        fact_id: Optional[str] = None,
        *,
        user_id: str = DEFAULT_USER_ID,
        scope: str = DEFAULT_SCOPE,
        include_private: bool = False,
        capsule_rev: Optional[str] = None,
        event_limit: int = 50,
    ) -> Dict[str, Any]:
        """Return supersession lineage, live quote_sha256 verification, audit trail, and index health."""
        uid = validate_user_id(user_id)
        sc = validate_scope(scope)
        with self._lock:
            conn = self._connect()
            facts_total = int(conn.execute("SELECT COUNT(*) FROM facts").fetchone()[0])
            facts_live = int(conn.execute("SELECT COUNT(*) FROM facts WHERE valid_to IS NULL").fetchone()[0])
            facts_pinned = int(
                conn.execute("SELECT COUNT(*) FROM facts WHERE valid_to IS NULL AND pinned_carrier = 1").fetchone()[0]
            )
            episodes_total = int(conn.execute("SELECT COUNT(*) FROM episodes").fetchone()[0])
            embeddings_total = int(conn.execute("SELECT COUNT(*) FROM embeddings").fetchone()[0])
            events_total = int(conn.execute("SELECT COUNT(*) FROM memory_events").fetchone()[0])
            fts_word_rows = int(conn.execute("SELECT COUNT(*) FROM facts_fts_word").fetchone()[0])
            fts_trigram_rows = int(conn.execute("SELECT COUNT(*) FROM facts_fts_trigram").fetchone()[0])

            index_health = {
                "db_path": str(self.db_path),
                "schema_version": _SCHEMA_VERSION,
                "facts_total": facts_total,
                "facts_live": facts_live,
                "facts_retired": facts_total - facts_live,
                "facts_pinned": facts_pinned,
                "episodes_total": episodes_total,
                "embeddings_total": embeddings_total,
                "events_total": events_total,
                "snapshots_count": len(self.list_snapshots()),
                "degraded_mode": self.degraded_mode(),
                "fts_word_rows": fts_word_rows,
                "fts_trigram_rows": fts_trigram_rows,
                "fts_consistent": fts_word_rows == facts_total and fts_trigram_rows == facts_total,
            }

            current_rev = self.capsule_rev(user_id=uid, scope=sc, include_private=include_private)
            result: Dict[str, Any] = {
                "capsule_rev": current_rev,
                "index_health": index_health,
            }
            if capsule_rev is not None:
                result["capsule_rev_matches"] = (capsule_rev == current_rev)

            if fact_id is None:
                ev_rows = conn.execute(
                    "SELECT * FROM memory_events ORDER BY event_id DESC LIMIT ?",
                    (max(0, int(event_limit)),),
                ).fetchall()
                result["events"] = [_row_to_event(r) for r in ev_rows]
                return result

            row = conn.execute("SELECT * FROM facts WHERE fact_id = ?", (fact_id,)).fetchone()
            if row is None:
                raise MemoryStoreError(f"Fact not found: {fact_id}", code="not_found")
            fact = _row_to_fact(row)

            # Build full supersession lineage (ancestors + self + descendants), cycle-safe.
            visited: Set[str] = {fact_id}
            ancestors: List[Dict[str, Any]] = []
            frontier = [fact_id]
            while frontier:
                cur_id = frontier.pop(0)
                prev_rows = conn.execute(
                    "SELECT * FROM facts WHERE superseded_by = ? ORDER BY valid_from ASC, fact_id ASC",
                    (cur_id,),
                ).fetchall()
                for prev in prev_rows:
                    pid = prev["fact_id"]
                    if pid not in visited:
                        visited.add(pid)
                        ancestors.append(_row_to_fact(prev))
                        frontier.append(pid)

            descendants: List[Dict[str, Any]] = []
            next_id = fact["superseded_by"]
            while isinstance(next_id, str) and next_id.startswith("f_") and next_id not in visited:
                next_row = conn.execute("SELECT * FROM facts WHERE fact_id = ?", (next_id,)).fetchone()
                if next_row is None:
                    break
                visited.add(next_id)
                desc = _row_to_fact(next_row)
                descendants.append(desc)
                next_id = desc["superseded_by"]

            ancestors.sort(key=lambda item: (item["valid_from"], item["fact_id"]))
            lineage = ancestors + [fact] + descendants

            span = fact["evidence_span"]
            quote = span.get("quote")
            expected_qsha = span.get("quote_sha256")
            quote_sha256_valid = bool(
                isinstance(quote, str) and quote
                and isinstance(expected_qsha, str)
                and sha256_text(quote) == expected_qsha
            )
            recomputed_id = compute_fact_id(
                fact["user_id"], fact["scope"], fact["text"], fact["source_sha256"], fact["valid_from"]
            )
            ev_rows = conn.execute(
                "SELECT * FROM memory_events WHERE fact_id = ? OR prev_fact_id = ? "
                "ORDER BY event_id DESC LIMIT ?",
                (fact_id, fact_id, max(0, int(event_limit))),
            ).fetchall()

            result.update({
                "fact": fact,
                "lineage": lineage,
                "evidence_span": span,
                "quote_sha256_valid": quote_sha256_valid,
                "fact_id_valid": recomputed_id == fact["fact_id"],
                "events": [_row_to_event(r) for r in ev_rows],
            })
            return result

    # ---------------------------------------------------- snapshots & dream

    def _snapshot_paths(self, snapshot_id: str) -> Tuple[Path, Path]:
        if not isinstance(snapshot_id, str) or not _SNAPSHOT_ID_RE.fullmatch(snapshot_id):
            raise MemoryStoreError(f"Invalid snapshot_id: {snapshot_id!r}", code="invalid_snapshot")
        return (
            self.snapshot_dir / f"{snapshot_id}.db",
            self.snapshot_dir / f"{snapshot_id}.json",
        )

    def list_snapshots(self) -> List[Dict[str, Any]]:
        if not self.snapshot_dir.is_dir():
            return []
        snapshots: List[Dict[str, Any]] = []
        for manifest_path in sorted(self.snapshot_dir.glob("snap_*.json")):
            stem = manifest_path.stem
            if not _SNAPSHOT_ID_RE.fullmatch(stem):
                continue
            try:
                data = json.loads(manifest_path.read_text(encoding="utf-8"))
            except (OSError, ValueError):
                continue
            if not isinstance(data, dict) or data.get("snapshot_id") != stem:
                continue
            db_file = self.snapshot_dir / f"{stem}.db"
            if not db_file.is_file() or db_file.is_symlink():
                continue
            data["path"] = str(db_file)
            data["manifest_path"] = str(manifest_path)
            snapshots.append(data)
        snapshots.sort(key=lambda item: (float(item.get("created_at", 0.0)), item["snapshot_id"]))
        return snapshots

    def create_snapshot(
        self,
        label: str = "dream",
        *,
        actor: str = "dream",
        now: Optional[float] = None,
        max_snapshots: int = MAX_SNAPSHOTS,
    ) -> Dict[str, Any]:
        """Create an atomic SQLite online backup snapshot (0600) in a bounded ring."""
        stamp = _valid_timestamp(time.time() if now is None else now)
        if stamp is None:
            raise MemoryStoreError("Invalid timestamp", code="invalid_timestamp")
        self.snapshot_dir.mkdir(parents=True, exist_ok=True, mode=0o700)
        _safe_chmod(self.snapshot_dir, 0o700)

        with self._lock:
            conn = self._connect()
            pre_rev = self.capsule_rev()
            facts_live = int(conn.execute("SELECT COUNT(*) FROM facts WHERE valid_to IS NULL").fetchone()[0])
            facts_total = int(conn.execute("SELECT COUNT(*) FROM facts").fetchone()[0])

            fd, tmp_db_str = tempfile.mkstemp(prefix=".snap-", suffix=".db.tmp", dir=str(self.snapshot_dir))
            os.close(fd)
            tmp_db = Path(tmp_db_str)
            try:
                _safe_chmod(tmp_db, 0o600)
                dest_conn = sqlite3.connect(str(tmp_db), timeout=5.0)
                try:
                    conn.backup(dest_conn)
                    dest_conn.commit()
                finally:
                    dest_conn.close()
                raw_bytes = tmp_db.read_bytes()
                digest = sha256_bytes(raw_bytes)
                ts_ms = int(round(stamp * 1000))
                snapshot_id = f"snap_{ts_ms}_{digest[:12]}"
                final_db, final_manifest = self._snapshot_paths(snapshot_id)
                _safe_chmod(tmp_db, 0o600)
                os.replace(tmp_db, final_db)
                _safe_chmod(final_db, 0o600)
            except BaseException:
                tmp_db.unlink(missing_ok=True)
                raise

            manifest = {
                "snapshot_id": snapshot_id,
                "label": str(label or "dream")[:64],
                "actor": str(actor or "dream")[:64],
                "created_at": stamp,
                "sha256": digest,
                "pre_capsule_rev": pre_rev,
                "facts_live": facts_live,
                "facts_total": facts_total,
                "db_bytes": len(raw_bytes),
            }
            m_fd, m_tmp_str = tempfile.mkstemp(prefix=".snap-", suffix=".json.tmp", dir=str(self.snapshot_dir))
            m_tmp = Path(m_tmp_str)
            try:
                with os.fdopen(m_fd, "w", encoding="utf-8") as handle:
                    os.fchmod(handle.fileno(), 0o600)
                    handle.write(canonical_json(manifest) + "\n")
                os.replace(m_tmp, final_manifest)
                _safe_chmod(final_manifest, 0o600)
            except BaseException:
                m_tmp.unlink(missing_ok=True)
                raise

            # Enforce bounded ring (default 10 snapshots).
            cap = max(1, int(max_snapshots))
            existing = self.list_snapshots()
            if len(existing) > cap:
                for old in existing[:len(existing) - cap]:
                    old_db, old_manifest = self._snapshot_paths(old["snapshot_id"])
                    old_db.unlink(missing_ok=True)
                    old_manifest.unlink(missing_ok=True)

        return {
            **manifest,
            "path": str(final_db),
            "manifest_path": str(final_manifest),
        }

    def rollback_snapshot(
        self,
        snapshot_id: Optional[str] = None,
        *,
        actor: str = "dream",
        reason: str = "",
        now: Optional[float] = None,
    ) -> Dict[str, Any]:
        """Verify SHA-256 and atomically restore ``memory.db`` from a snapshot."""
        stamp = _valid_timestamp(time.time() if now is None else now)
        if stamp is None:
            raise MemoryStoreError("Invalid timestamp", code="invalid_timestamp")

        with self._lock:
            if snapshot_id is None:
                snaps = self.list_snapshots()
                if not snaps:
                    raise MemoryStoreError("No snapshots available for rollback", code="not_found")
                chosen_id = snaps[-1]["snapshot_id"]
            else:
                chosen_id = snapshot_id
            snap_db, snap_manifest = self._snapshot_paths(chosen_id)
            if not snap_db.is_file() or snap_db.is_symlink() or not snap_manifest.is_file() or snap_manifest.is_symlink():
                raise MemoryStoreError(f"Snapshot not found: {chosen_id}", code="not_found")
            try:
                manifest = json.loads(snap_manifest.read_text(encoding="utf-8"))
            except (OSError, ValueError) as error:
                raise MemoryStoreError(f"Unreadable snapshot manifest: {chosen_id}", code="corrupt_snapshot") from error
            expected_sha = manifest.get("sha256")
            if not isinstance(expected_sha, str) or not _SHA256_RE.fullmatch(expected_sha):
                raise MemoryStoreError("Invalid snapshot manifest digest", code="corrupt_snapshot")
            actual_sha = sha256_bytes(snap_db.read_bytes())
            if actual_sha != expected_sha:
                raise MemoryStoreError("Snapshot SHA-256 verification failed", code="corrupt_snapshot")

            live_conn = self._connect()
            src_conn = sqlite3.connect(str(snap_db), timeout=5.0)
            try:
                src_conn.backup(live_conn)
                live_conn.commit()
            finally:
                src_conn.close()

            live_conn.execute("PRAGMA journal_mode = WAL")
            live_conn.execute("PRAGMA synchronous = FULL")
            self._enforce_permissions()

            live_conn.execute("BEGIN IMMEDIATE")
            try:
                ev_cur = live_conn.execute(
                    """
                    INSERT INTO memory_events (ts, actor, action, fact_id, prev_fact_id, snapshot_id, detail_json)
                    VALUES (?, ?, 'dream_rollback', '', '', ?, ?)
                    """,
                    (
                        stamp,
                        str(actor or "dream"),
                        chosen_id,
                        canonical_json({"reason": str(reason or "")[:300], "restored_sha256": actual_sha}),
                    ),
                )
                event_id = int(ev_cur.lastrowid)
                live_conn.execute("COMMIT")
            except BaseException:
                live_conn.execute("ROLLBACK")
                raise

            restored_rev = self.capsule_rev()

        return {
            "rolled_back": True,
            "snapshot_id": chosen_id,
            "pre_capsule_rev": str(manifest.get("pre_capsule_rev") or ""),
            "capsule_rev": restored_rev,
            "event_id": event_id,
        }

    def merge_duplicates(
        self,
        now: Optional[float] = None,
        *,
        user_id: Optional[str] = None,
        scope: Optional[str] = None,
        actor: str = "dream",
    ) -> int:
        """Retire exact live duplicates per (user_id, scope, norm_key), keeping highest authority then oldest."""
        stamp = _valid_timestamp(time.time() if now is None else now)
        if stamp is None:
            raise MemoryStoreError("Invalid timestamp", code="invalid_timestamp")
        clauses = ["valid_to IS NULL"]
        params: List[Any] = []
        if user_id is not None:
            clauses.append("user_id = ?")
            params.append(validate_user_id(user_id))
        if scope is not None:
            clauses.append("scope = ?")
            params.append(validate_scope(scope))

        with self._lock:
            conn = self._begin()
            try:
                rows = conn.execute(
                    f"SELECT * FROM facts WHERE {' AND '.join(clauses)} "
                    f"ORDER BY valid_from ASC, fact_id ASC",
                    params,
                ).fetchall()
                groups: Dict[Tuple[str, str, str], List[sqlite3.Row]] = {}
                for row in rows:
                    key = (row["user_id"], row["scope"], row["norm_key"])
                    if key[2]:
                        groups.setdefault(key, []).append(row)
                changed = 0
                for items in groups.values():
                    if len(items) <= 1:
                        continue
                    keeper = max(
                        items,
                        key=lambda r: (
                            SOURCE_KIND_ORDER.get(r["source_kind"], 0),
                            TRUST_ORDER.get(r["trust"], 0),
                            int(r["pinned_carrier"]),
                            -float(r["valid_from"]),
                        ),
                    )
                    for item in items:
                        if item["fact_id"] == keeper["fact_id"]:
                            continue
                        conn.execute(
                            "UPDATE facts SET valid_to = ?, superseded_by = ? WHERE fact_id = ?",
                            (stamp, keeper["fact_id"], item["fact_id"]),
                        )
                        changed += 1
                conn.execute("COMMIT")
            except BaseException:
                conn.execute("ROLLBACK")
                raise
        return changed

    def archive_old_episodes(self, now: Optional[float] = None, *, keep_days: int = 30) -> int:
        """Mark hot episodes older than ``keep_days`` as archived (idempotent, never deletes)."""
        stamp = _valid_timestamp(time.time() if now is None else now)
        if stamp is None:
            raise MemoryStoreError("Invalid timestamp", code="invalid_timestamp")
        cutoff = stamp - max(0, int(keep_days)) * 86400.0
        with self._lock:
            conn = self._begin()
            try:
                cur = conn.execute(
                    "UPDATE episodes SET archived = 1 WHERE archived = 0 AND kind != 'digest' AND ts < ?",
                    (cutoff,),
                )
                count = int(cur.rowcount)
                conn.execute("COMMIT")
            except BaseException:
                conn.execute("ROLLBACK")
                raise
        return count

    def optimize_fts(self) -> None:
        """Run SQLite FTS5 optimize pass across all four virtual tables."""
        with self._lock:
            conn = self._begin()
            try:
                for table in ("facts_fts_word", "facts_fts_trigram", "episodes_fts_word", "episodes_fts_trigram"):
                    conn.execute(f"INSERT INTO {table}({table}) VALUES('optimize')")
                conn.execute("COMMIT")
            except BaseException:
                conn.execute("ROLLBACK")
                raise

    def rebuild_fts(self) -> None:
        """Rebuild all four FTS5 tables from authoritative ``facts`` and ``episodes`` rows."""
        with self._lock:
            conn = self._begin()
            try:
                for table in ("facts_fts_word", "facts_fts_trigram", "episodes_fts_word", "episodes_fts_trigram"):
                    conn.execute(f"DELETE FROM {table}")
                for row in conn.execute("SELECT fact_id, text FROM facts").fetchall():
                    fts_text = _fts_index_text(row["text"])
                    conn.execute("INSERT INTO facts_fts_word (fact_id, text) VALUES (?, ?)", (row["fact_id"], fts_text))
                    conn.execute("INSERT INTO facts_fts_trigram (fact_id, text) VALUES (?, ?)", (row["fact_id"], fts_text))
                for row in conn.execute("SELECT episode_id, prompt, summary FROM episodes").fetchall():
                    searchable = _episode_searchable_text(row["prompt"], row["summary"])
                    fts_text = _fts_index_text(searchable) if searchable else ""
                    conn.execute(
                        "INSERT INTO episodes_fts_word (episode_id, text) VALUES (?, ?)",
                        (row["episode_id"], fts_text),
                    )
                    conn.execute(
                        "INSERT INTO episodes_fts_trigram (episode_id, text) VALUES (?, ?)",
                        (row["episode_id"], fts_text),
                    )
                conn.execute("COMMIT")
            except BaseException:
                conn.execute("ROLLBACK")
                raise

    def record_event(
        self,
        action: str,
        *,
        actor: str = "system",
        fact_id: str = "",
        prev_fact_id: str = "",
        snapshot_id: str = "",
        detail: Optional[Mapping[str, Any]] = None,
        now: Optional[float] = None,
    ) -> int:
        """Append one audit event to ``memory_events`` and return its ``event_id``."""
        stamp = _valid_timestamp(time.time() if now is None else now)
        if stamp is None:
            raise MemoryStoreError("Invalid timestamp", code="invalid_timestamp")
        with self._lock:
            conn = self._begin()
            try:
                cur = conn.execute(
                    """
                    INSERT INTO memory_events (ts, actor, action, fact_id, prev_fact_id, snapshot_id, detail_json)
                    VALUES (?, ?, ?, ?, ?, ?, ?)
                    """,
                    (
                        stamp,
                        str(actor or "system"),
                        str(action),
                        str(fact_id or ""),
                        str(prev_fact_id or ""),
                        str(snapshot_id or ""),
                        canonical_json(dict(detail or {})),
                    ),
                )
                event_id = int(cur.lastrowid)
                conn.execute("COMMIT")
            except BaseException:
                conn.execute("ROLLBACK")
                raise
        return event_id
