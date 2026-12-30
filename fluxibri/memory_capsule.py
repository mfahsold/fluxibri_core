"""Pure deterministic sealed Context Capsule builder & integrity verifier.

Produces a model-agnostic Carrier / Residual split:
- ``carrier_text`` is strictly slow-changing with ZERO wall-clock timestamps,
  ages, or retrieval scores so prompt prefix caches stay invariant across turns.
- ``residual`` contains only query-specific hybrid hits excluding
  ``carrier_fact_ids`` (zero duplication).
- All stored fact text is escaped against prompt-injection control markers.
"""

from __future__ import annotations

import hashlib
import json
from typing import Any, Dict, List, Mapping, Optional, Sequence, Tuple, Union
import unicodedata

from .memory_store import (
    CHARS_PER_TOKEN,
    DEFAULT_SCOPE,
    DEFAULT_USER_ID,
    MemoryStore,
    canonical_json,
    resolve_allowed_scopes,
    sha256_text,
    validate_scope,
    validate_user_id,
)

CAPSULE_SCHEMA = 1
CAPSULE_VERSION = "fluxibri-capsule-v1"
DEFAULT_CARRIER_BUDGET_TOKENS = 450
DEFAULT_RESIDUAL_BUDGET_TOKENS = 450

CATEGORY_RANK: Dict[str, int] = {
    "profile": 0,
    "preference": 1,
    "correction": 2,
    "fact": 3,
}

_PROFILE_HEADING = "[Profile & Preferences]"
_FACTS_HEADING = "[Verified Long-Term Facts]"
_RESIDUAL_HEADING = "[Dynamic Recall Residual]"
_CARRIER_TRUSTED_TRUST = frozenset({"user", "operator", "reviewed", "legacy"})
_CARRIER_TRUSTED_SOURCE_KINDS = frozenset({"user_explicit", "user_correction"})


def est_tokens_utf8(text: str) -> int:
    """Estimate token count from UTF-8 bytes using shared ``CHARS_PER_TOKEN``."""
    if not text:
        return 0
    return max(1, (len(text.encode("utf-8")) + CHARS_PER_TOKEN - 1) // CHARS_PER_TOKEN)


def escape_capsule_text(text: object) -> str:
    """Escape stored memory text into a single-line JSON string inert to prompt injection.

    Neutralizes newlines, control/format characters, square brackets (capsule &
    tag delimiters), and angle brackets (chat-template / XML role delimiters).
    """
    raw = unicodedata.normalize("NFC", str(text or ""))
    cleaned_chars = [
        " " if (ch in "\r\n\t" or unicodedata.category(ch) in ("Cc", "Cf", "Cs")) else ch
        for ch in raw
    ]
    single_line = " ".join("".join(cleaned_chars).split())
    dumped = json.dumps(single_line, ensure_ascii=False)
    return (
        dumped
        .replace("[", "\\u005b")
        .replace("]", "\\u005d")
        .replace("<", "\\u003c")
        .replace(">", "\\u003e")
    )


def _canonical_fact_entry(fact: Mapping[str, Any]) -> Dict[str, Any]:
    """Extract strictly deterministic, non-volatile fields for hashing & capsule payload."""
    return {
        "fact_id": str(fact["fact_id"]),
        "scope": str(fact["scope"]),
        "category": str(fact["category"]),
        "text": str(fact["text"]),
        "source_kind": str(fact["source_kind"]),
        "trust": str(fact["trust"]),
        "confidence": float(fact["confidence"]),
        "source_ref": str(fact.get("source_ref") or ""),
        "source_sha256": str(fact["source_sha256"]),
        "pinned_carrier": bool(fact.get("pinned_carrier", False)),
    }


def _carrier_sort_key(entry: Mapping[str, Any]) -> Tuple[int, str, str]:
    return (
        CATEGORY_RANK.get(str(entry.get("category", "fact")), 99),
        str(entry.get("scope", "")),
        str(entry.get("fact_id", "")),
    )


def _is_carrier_eligible(fact: Mapping[str, Any]) -> bool:
    if bool(fact.get("pinned_carrier", False)):
        return True
    if fact.get("source_kind") in _CARRIER_TRUSTED_SOURCE_KINDS:
        return True
    return fact.get("trust") in _CARRIER_TRUSTED_TRUST


def merkle_root_sha256(entries: Sequence[Mapping[str, Any]]) -> str:
    """Compute a deterministic SHA-256 binary Merkle root over canonical fact entries."""
    if not entries:
        return hashlib.sha256(b"empty").hexdigest()
    level = [
        hashlib.sha256(b"leaf:" + canonical_json(entry).encode("utf-8")).digest()
        for entry in entries
    ]
    while len(level) > 1:
        if len(level) % 2 == 1:
            level.append(level[-1])
        next_level: List[bytes] = []
        for idx in range(0, len(level), 2):
            next_level.append(hashlib.sha256(b"node:" + level[idx] + level[idx + 1]).digest())
        level = next_level
    return level[0].hex()


def render_carrier_line(entry: Mapping[str, Any]) -> str:
    """Render one non-volatile Carrier bullet line (zero timestamps/ages/scores)."""
    return f"- [{entry['fact_id']} kind={entry['source_kind']}] {escape_capsule_text(entry['text'])}"


def render_carrier_text(
    capsule_rev: str,
    scope: str,
    profile: Sequence[Mapping[str, Any]],
    facts: Sequence[Mapping[str, Any]],
) -> str:
    """Render the complete sealed Carrier block."""
    lines: List[str] = [f"[FLUXIBRI_CAPSULE v1 rev={capsule_rev[:12]} scope={scope}]"]
    if profile:
        lines.append(_PROFILE_HEADING)
        lines.extend(render_carrier_line(item) for item in profile)
    if facts:
        lines.append(_FACTS_HEADING)
        lines.extend(render_carrier_line(item) for item in facts)
    return "\n".join(lines)


def _select_carrier_entries(
    candidates: Sequence[Dict[str, Any]],
    *,
    scope: str,
    carrier_budget_tokens: int,
) -> Tuple[List[Dict[str, Any]], List[Dict[str, Any]]]:
    """Pack eligible carrier facts within byte budget; pinned first, final output stably sorted."""
    budget_bytes = max(0, int(carrier_budget_tokens)) * CHARS_PER_TOKEN
    header_placeholder = f"[FLUXIBRI_CAPSULE v1 rev={'0' * 12} scope={scope}]"
    header_bytes = len(header_placeholder.encode("utf-8"))
    if budget_bytes <= header_bytes:
        return [], []

    pinned = sorted([c for c in candidates if c["pinned_carrier"]], key=_carrier_sort_key)
    unpinned = sorted([c for c in candidates if not c["pinned_carrier"]], key=_carrier_sort_key)

    chosen_profile: List[Dict[str, Any]] = []
    chosen_facts: List[Dict[str, Any]] = []

    def _current_bytes(extra_profile: Optional[Dict[str, Any]] = None,
                       extra_fact: Optional[Dict[str, Any]] = None) -> int:
        prof = list(chosen_profile) + ([extra_profile] if extra_profile is not None else [])
        fcts = list(chosen_facts) + ([extra_fact] if extra_fact is not None else [])
        rendered = render_carrier_text("0" * 64, scope, prof, fcts)
        return len(rendered.encode("utf-8"))

    for entry in pinned + unpinned:
        is_profile = entry["category"] in ("profile", "preference")
        candidate_bytes = (
            _current_bytes(extra_profile=entry) if is_profile else _current_bytes(extra_fact=entry)
        )
        if candidate_bytes <= budget_bytes:
            if is_profile:
                chosen_profile.append(entry)
            else:
                chosen_facts.append(entry)

    chosen_profile.sort(key=_carrier_sort_key)
    chosen_facts.sort(key=_carrier_sort_key)
    return chosen_profile, chosen_facts


def _load_carrier_candidates(
    store: MemoryStore,
    *,
    user_id: str,
    included_scopes: Sequence[str],
    as_of: Optional[Union[float, int, str]] = None,
    now: Optional[float] = None,
) -> List[Dict[str, Any]]:
    if not included_scopes:
        return []
    raw_facts = store.fetch_facts_for_scopes(
        user_id=user_id,
        scopes=included_scopes,
        as_of=as_of,
        now=now,
    )
    entries = [
        _canonical_fact_entry(fact)
        for fact in raw_facts
        if _is_carrier_eligible(fact)
    ]
    entries.sort(key=_carrier_sort_key)
    return entries


def _canonical_carrier_body(
    *,
    user_id: str,
    scope: str,
    included_scopes: Sequence[str],
    profile: Sequence[Mapping[str, Any]],
    facts: Sequence[Mapping[str, Any]],
    facts_merkle_sha256: str,
) -> Dict[str, Any]:
    carrier_fact_ids = [str(item["fact_id"]) for item in profile] + [str(item["fact_id"]) for item in facts]
    return {
        "schema": CAPSULE_SCHEMA,
        "capsule_version": CAPSULE_VERSION,
        "user_id": user_id,
        "scope": scope,
        "included_scopes": list(included_scopes),
        "carrier_fact_ids": carrier_fact_ids,
        "profile": list(profile),
        "facts": list(facts),
        "facts_merkle_sha256": facts_merkle_sha256,
    }


def compute_capsule_rev(
    store: MemoryStore,
    *,
    user_id: str = DEFAULT_USER_ID,
    scope: str = DEFAULT_SCOPE,
    include_private: bool = False,
    project_id: str = "",
    carrier_budget_tokens: int = DEFAULT_CARRIER_BUDGET_TOKENS,
    as_of: Optional[Union[float, int, str]] = None,
    now: Optional[float] = None,
    allowed_scopes: Optional[Sequence[str]] = None,
) -> str:
    """Compute the deterministic ``capsule_rev`` (SHA-256 of canonical carrier body)."""
    uid = validate_user_id(user_id)
    sc = validate_scope(scope)
    included = resolve_allowed_scopes(
        scope=sc,
        include_private=include_private,
        project_id=project_id,
        allowed_scopes=allowed_scopes,
    )
    candidates = _load_carrier_candidates(
        store, user_id=uid, included_scopes=included, as_of=as_of, now=now,
    )
    profile, facts = _select_carrier_entries(
        candidates, scope=sc, carrier_budget_tokens=carrier_budget_tokens,
    )
    ordered_all = sorted(profile + facts, key=_carrier_sort_key)
    merkle = merkle_root_sha256(ordered_all)
    body = _canonical_carrier_body(
        user_id=uid,
        scope=sc,
        included_scopes=included,
        profile=profile,
        facts=facts,
        facts_merkle_sha256=merkle,
    )
    return sha256_text(canonical_json(body))


def _render_residual(hits: Sequence[Mapping[str, Any]], budget_tokens: int) -> Tuple[List[Dict[str, Any]], str]:
    """Pack and render residual hits within byte budget with prompt-injection escaping."""
    budget_bytes = max(0, int(budget_tokens)) * CHARS_PER_TOKEN
    if not hits or budget_bytes <= 0:
        return [], ""
    heading_bytes = len(_RESIDUAL_HEADING.encode("utf-8"))
    if budget_bytes <= heading_bytes:
        return [], ""

    kept_hits: List[Dict[str, Any]] = []
    lines: List[str] = [_RESIDUAL_HEADING]
    used = heading_bytes
    for hit in hits:
        item_id = hit.get("fact_id") or hit.get("episode_id") or "unknown"
        kind = hit.get("source_kind") or hit.get("item_kind") or "observed"
        line = f"- [{item_id} kind={kind}] {escape_capsule_text(hit.get('text', ''))}"
        extra = 1 + len(line.encode("utf-8"))
        if used + extra <= budget_bytes:
            lines.append(line)
            kept_hits.append(dict(hit))
            used += extra
    if not kept_hits:
        return [], ""
    return kept_hits, "\n".join(lines)


def build_capsule(
    store: MemoryStore,
    user_id: str = DEFAULT_USER_ID,
    scope: str = DEFAULT_SCOPE,
    include_private: bool = False,
    project_id: str = "",
    query: str = "",
    carrier_budget_tokens: int = DEFAULT_CARRIER_BUDGET_TOKENS,
    residual_budget_tokens: int = DEFAULT_RESIDUAL_BUDGET_TOKENS,
    as_of: Optional[Union[float, int, str]] = None,
    *,
    now: Optional[float] = None,
    include_episodes: bool = False,
    residual_k: int = 6,
    allowed_scopes: Optional[Sequence[str]] = None,
) -> Dict[str, Any]:
    """Build a deterministic sealed Context Capsule with Carrier/Residual separation."""
    uid = validate_user_id(user_id)
    sc = validate_scope(scope)
    included = resolve_allowed_scopes(
        scope=sc,
        include_private=include_private,
        project_id=project_id,
        allowed_scopes=allowed_scopes,
    )
    candidates = _load_carrier_candidates(
        store, user_id=uid, included_scopes=included, as_of=as_of, now=now,
    )
    profile, facts = _select_carrier_entries(
        candidates, scope=sc, carrier_budget_tokens=carrier_budget_tokens,
    )
    ordered_all = sorted(profile + facts, key=_carrier_sort_key)
    facts_merkle = merkle_root_sha256(ordered_all)
    body = _canonical_carrier_body(
        user_id=uid,
        scope=sc,
        included_scopes=included,
        profile=profile,
        facts=facts,
        facts_merkle_sha256=facts_merkle,
    )
    body_sha256 = sha256_text(canonical_json(body))
    capsule_rev = body_sha256
    carrier_fact_ids = list(body["carrier_fact_ids"])
    carrier_text = render_carrier_text(capsule_rev, sc, profile, facts)
    carrier_sha256 = sha256_text(carrier_text)

    clean_query = str(query or "")
    if clean_query.strip() and residual_budget_tokens > 0 and included:
        search_res = store.search(
            clean_query,
            user_id=uid,
            scope=sc,
            include_private=include_private,
            project_id=project_id,
            allowed_scopes=included,
            k=residual_k,
            max_tokens=None,
            as_of=as_of,
            now=now,
            include_episodes=include_episodes,
            exclude_fact_ids=carrier_fact_ids,
        )
        kept_hits, residual_text = _render_residual(search_res["hits"], residual_budget_tokens)
        degraded_mode = search_res["degraded_mode"]
    else:
        kept_hits = []
        residual_text = ""
        degraded_mode = store.degraded_mode()

    return {
        "schema": CAPSULE_SCHEMA,
        "capsule_version": CAPSULE_VERSION,
        "user_id": uid,
        "scope": sc,
        "included_scopes": included,
        "capsule_rev": capsule_rev,
        "carrier_sha256": carrier_sha256,
        "carrier_tokens_est": est_tokens_utf8(carrier_text),
        "carrier_fact_ids": carrier_fact_ids,
        "carrier_text": carrier_text,
        "profile": profile,
        "facts": facts,
        "residual": {
            "query": clean_query,
            "hits": kept_hits,
            "residual_text": residual_text,
            "residual_tokens_est": est_tokens_utf8(residual_text),
            "degraded_mode": degraded_mode,
        },
        "integrity": {
            "algorithm": "sha256",
            "body_sha256": body_sha256,
            "facts_merkle_sha256": facts_merkle,
        },
    }


def check_capsule_integrity(capsule: Mapping[str, Any]) -> Tuple[bool, List[str]]:
    """Verify all hashes, Merkle root, sorting, scope bounds, and non-duplication."""
    errors: List[str] = []
    if not isinstance(capsule, Mapping):
        return False, ["capsule must be a mapping"]
    if capsule.get("schema") != CAPSULE_SCHEMA:
        errors.append("unsupported capsule schema")
    if capsule.get("capsule_version") != CAPSULE_VERSION:
        errors.append("unsupported capsule_version")

    integrity = capsule.get("integrity")
    if not isinstance(integrity, Mapping):
        return False, errors + ["missing integrity block"]
    if integrity.get("algorithm") != "sha256":
        errors.append("unsupported integrity algorithm")

    profile = capsule.get("profile")
    facts = capsule.get("facts")
    included_scopes = capsule.get("included_scopes")
    if not isinstance(profile, list) or not isinstance(facts, list) or not isinstance(included_scopes, list):
        return False, errors + ["malformed profile, facts, or included_scopes"]

    scope_set = set(included_scopes)
    try:
        canonical_profile = [_canonical_fact_entry(item) for item in profile]
        canonical_facts = [_canonical_fact_entry(item) for item in facts]
    except (KeyError, TypeError, ValueError):
        return False, errors + ["malformed fact entry"]

    if canonical_profile != sorted(canonical_profile, key=_carrier_sort_key):
        errors.append("profile is not stably sorted")
    if canonical_facts != sorted(canonical_facts, key=_carrier_sort_key):
        errors.append("facts is not stably sorted")

    for item in canonical_profile + canonical_facts:
        if item["scope"] not in scope_set:
            errors.append(f"fact {item['fact_id']} scope {item['scope']!r} outside included_scopes")

    expected_ids = [item["fact_id"] for item in canonical_profile] + [item["fact_id"] for item in canonical_facts]
    if capsule.get("carrier_fact_ids") != expected_ids:
        errors.append("carrier_fact_ids mismatch")

    ordered_all = sorted(canonical_profile + canonical_facts, key=_carrier_sort_key)
    expected_merkle = merkle_root_sha256(ordered_all)
    if integrity.get("facts_merkle_sha256") != expected_merkle:
        errors.append("facts_merkle_sha256 mismatch")

    body = _canonical_carrier_body(
        user_id=str(capsule.get("user_id", "")),
        scope=str(capsule.get("scope", "")),
        included_scopes=included_scopes,
        profile=canonical_profile,
        facts=canonical_facts,
        facts_merkle_sha256=expected_merkle,
    )
    expected_body_sha = sha256_text(canonical_json(body))
    if integrity.get("body_sha256") != expected_body_sha:
        errors.append("body_sha256 mismatch")
    if capsule.get("capsule_rev") != expected_body_sha:
        errors.append("capsule_rev mismatch")

    expected_text = render_carrier_text(
        expected_body_sha, str(capsule.get("scope", "")), canonical_profile, canonical_facts
    )
    if capsule.get("carrier_text") != expected_text:
        errors.append("carrier_text mismatch")
    expected_carrier_sha = sha256_text(expected_text)
    if capsule.get("carrier_sha256") != expected_carrier_sha:
        errors.append("carrier_sha256 mismatch")

    residual = capsule.get("residual")
    if isinstance(residual, Mapping) and isinstance(residual.get("hits"), list):
        carrier_id_set = set(expected_ids)
        for hit in residual["hits"]:
            if isinstance(hit, Mapping) and hit.get("fact_id") in carrier_id_set:
                errors.append(f"residual duplicates carrier fact {hit.get('fact_id')}")
            if isinstance(hit, Mapping) and hit.get("scope") not in scope_set:
                errors.append(f"residual hit scope {hit.get('scope')!r} outside included_scopes")

    return len(errors) == 0, errors


def verify_capsule_integrity(capsule: Mapping[str, Any]) -> bool:
    """Return True iff the capsule passes full cryptographic and structural verification."""
    ok, _ = check_capsule_integrity(capsule)
    return ok
