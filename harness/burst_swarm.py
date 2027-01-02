"""Solar-burst multi-model swarm for complex research & planning turns.

Three stages, all strictly ``on_demand`` (no permanently warm models) and
without altering Powergate's Lean-4-matched ``FleetDispatch.score()``:

1. Parallel fan-out: up to 3 focused ``web_search`` calls (filling the shared
   thread-safe ``SourceCollector``) alongside a structural draft on a fast
   large worker selected via declarative ``/channels`` metadata.
2. Cross-family verifier: a worker from a *different* declared model family
   audits geography, names, figures, and unsupported claims strictly against
   the retrieved web excerpts.
3. Synthesis: a high-context or fast large worker merges the verified evidence,
   verifier corrections, and draft into one grounded answer with ``[1]..[n]``
   citations.
"""

from __future__ import annotations

from concurrent.futures import ThreadPoolExecutor, as_completed
from dataclasses import dataclass, field
import os
import re
import time
from typing import Any, Callable, Dict, List, Optional, Sequence, Tuple
import urllib.error
from urllib.parse import urlsplit

from fluxibri.answer_sources import SourceCollector, source_url
from fluxibri.config import qualify_model
from fluxibri.gate_http import extract_choice_text, fetch_gate_json, normalize_gate_url
from fluxibri.search_core import calendar_mentions, canonical_url, read_source_blocks, select_passages
from fluxibri.task_profile import fold_text

DEFAULT_MIN_SURPLUS_W = 500.0
DEFAULT_MAX_QUERIES = 3
DEFAULT_STAGE_TIMEOUT_S = 120.0
DEFAULT_VERIFIER_TIMEOUT_S = 90.0
DEFAULT_VERIFIER_EVIDENCE_CHARS = 8000

_BURST_FEATURES = frozenset(("analysis", "long_prompt"))
_VALID_ACCELERATORS = frozenset(("gpu", "npu", "cpu", "apple"))
_VALID_SIZE_CLASSES = frozenset(("small", "medium", "large"))
_SIZE_CLASS_SCORE = {"small": 1, "medium": 2, "large": 3}
_ACCELERATOR_RANK = {"gpu": 0, "apple": 1, "cpu": 2, "npu": 3}
# Purely structural fallbacks used only when an older gate omits declarative
# /channels metadata (family, accelerator, size_class, host_group).
_PARAM_BILLIONS_RE = re.compile(r"(?:^|[-_/:])(\d+(?:\.\d+)?)b(?:$|[-_/:])", re.IGNORECASE)
_SIZE_TAG_RE = re.compile(r"^(?:\d+(?:\.\d+)?[bm]|q\d+[\w-]*|fp\d+|bf\d+|latest)$", re.IGNORECASE)
_LEADING_FAMILY_TOKEN_RE = re.compile(r"^[a-z]+")
_NOISE_WORDS = frozenset(
    "wir ich du ihr sie es ein eine einer einem einen der die das den dem des "
    "und oder aber mit ohne fuer von vom aus bei nach zur zum ueber unter "
    "gerne bitte mal noch schon ganz nicht sehr viele viel wenig einige "
    "ein paar gute guten guter gutes erzeuge erzeug erstelle plane planen "
    "wollen moechten moechte haette haetten koenntest kannst suche such intensiver "
    "aktuellen aktuelle aktuell bilder foto fotos webseite website webseitenbilder "
    "quellen karte karten kartenausschnitten recherche websuche anreichern "
    "zusammenfassen zusammengefasst muesstest dafuer tools haben "
    "unser unserem unserer unsere mein meinem meiner meine dein deinem deiner deine "
    "tagen tage wochen woche monat jahr kilometer km dann dort hier".split()
)
_PARTIAL_DATE_RE = re.compile(r"(?<!\d)\d{1,2}\.\d{1,2}\.(?!\d)")
_YEAR_RE = re.compile(r"(?<!\d)(?:19|20)\d{2}(?!\d)")
_WORD_RE = re.compile(r"[A-Za-zÄÖÜäöüß0-9][A-Za-zÄÖÜäöüß0-9-]{1,}")
_QUOTED_NAME_RE = re.compile(r'["„“«»]\s*[^"„“«»]{1,24}\s*["„“«»]')


@dataclass(frozen=True)
class BurstWorker:
    channel: str
    model: str
    family: str
    draw_w: float
    context_window: int
    max_inflight: int
    warm: bool
    accelerator: str = ""
    size_class: str = ""
    host_group: str = ""
    latency_ms: float = 0.0

    @property
    def qualified_model(self) -> str:
        return qualify_model(self.channel, self.model)

    @property
    def is_npu(self) -> bool:
        if self.accelerator:
            return self.accelerator == "npu"
        return "npu" in self.channel.lower()

    @property
    def is_fast_gpu(self) -> bool:
        if self.accelerator:
            return self.accelerator == "gpu"
        return (not self.is_npu) and self.draw_w >= 100.0

    @property
    def accelerator_rank(self) -> int:
        if self.accelerator in _ACCELERATOR_RANK:
            return _ACCELERATOR_RANK[self.accelerator]
        if self.is_fast_gpu:
            return 0
        return 3 if self.is_npu else 2

    @property
    def size_score(self) -> int:
        if self.size_class in _SIZE_CLASS_SCORE:
            return _SIZE_CLASS_SCORE[self.size_class]
        params_b = _inferred_param_billions(self.model)
        if params_b is None:
            return 1
        if params_b >= 12.0:
            return 3
        if params_b >= 7.0:
            return 2
        return 1


@dataclass(frozen=True)
class BurstPlan:
    surplus_w: float
    draft: BurstWorker
    verifier: Optional[BurstWorker]
    synth: BurstWorker
    candidates: Tuple[BurstWorker, ...] = ()

    @property
    def worker_summary(self) -> str:
        parts = [f"draft={_qualify_model(self.draft.channel, self.draft.model)}"]
        if self.verifier:
            parts.append(f"verify={_qualify_model(self.verifier.channel, self.verifier.model)}")
        parts.append(f"synth={_qualify_model(self.synth.channel, self.synth.model)}")
        return ", ".join(parts)


@dataclass
class BurstResult:
    answer: str
    model: str
    channel: str
    workers_used: List[Dict[str, Any]] = field(default_factory=list)
    queries: List[str] = field(default_factory=list)
    evidence_count: int = 0
    verified_by: str = ""
    verifier_skipped: bool = False
    surplus_w: float = 0.0
    elapsed_ms: int = 0


def _inferred_param_billions(model: str) -> Optional[float]:
    """Extract the largest structural ``<N>b`` parameter count from a model ID."""
    matches = _PARAM_BILLIONS_RE.findall(str(model or ""))
    if not matches:
        return None
    return max(float(value) for value in matches)


def model_family(model: str) -> str:
    """Derive a structural family token when ``/channels`` omits ``family``."""
    raw = str(model or "").strip()
    if not raw:
        return "unknown"
    segment = raw.rsplit("/", 1)[-1]
    if ":" in segment:
        left, right = segment.split(":", 1)
        segment = right if (right and not _SIZE_TAG_RE.match(right)) else left
    head = re.split(r"[-_.:/\s]+", segment.lower(), maxsplit=1)[0]
    match = _LEADING_FAMILY_TOKEN_RE.match(head)
    if match and len(match.group(0)) >= 2:
        return match.group(0)
    for token in re.findall(r"[a-z]+", segment.lower()):
        if len(token) >= 2:
            return token
    return head or "unknown"


def _parse_workers(channels_payload: Dict[str, Any]) -> List[BurstWorker]:
    workers: List[BurstWorker] = []
    for item in channels_payload.get("channels") or ():
        if not isinstance(item, dict):
            continue
        if item.get("capability") != "text" or item.get("circuit_open"):
            continue
        channel = str(item.get("name") or "").strip()
        models = [str(m).strip() for m in (item.get("models") or ()) if str(m).strip()]
        if not channel or not models:
            continue
        model = models[0]
        raw_size = item.get("size_class")
        size_class = str(raw_size).strip().lower() if isinstance(raw_size, str) else ""
        if size_class not in _VALID_SIZE_CLASSES:
            size_class = ""
        if size_class:
            if size_class == "small":
                continue
        else:
            params_b = _inferred_param_billions(model)
            if params_b is not None and params_b <= 4.0:
                continue
        raw_family = item.get("family")
        family = (
            str(raw_family).strip().lower()
            if isinstance(raw_family, str) and raw_family.strip()
            else model_family(model)
        )
        raw_accel = item.get("accelerator")
        accelerator = str(raw_accel).strip().lower() if isinstance(raw_accel, str) else ""
        if accelerator not in _VALID_ACCELERATORS:
            accelerator = ""
        workers.append(
            BurstWorker(
                channel=channel,
                model=model,
                family=family,
                draw_w=float(item.get("draw_w") or 0.0),
                context_window=int(item.get("context_window") or 0),
                max_inflight=int(item.get("max_inflight") or 1),
                warm=bool(item.get("backend_running")),
                accelerator=accelerator,
                size_class=size_class,
                host_group=str(item.get("host_group") or ""),
                latency_ms=float(item.get("latency_ms") or 0.0),
            )
        )
    return workers


def select_burst_plan(
    power_payload: Dict[str, Any],
    channels_payload: Dict[str, Any],
    *,
    min_surplus_w: Optional[float] = None,
    prefer_fast_verifier: Optional[bool] = None,
) -> Optional[BurstPlan]:
    """Choose heterogeneous draft, cross-family verifier, and synthesis workers."""
    decision = power_payload.get("decision") or {}
    surplus_w = float(decision.get("surplus_w") or 0.0)
    bypass_mode = power_payload.get("mode") == "off"
    if "burst" in power_payload:
        burst = power_payload.get("burst")
        if not isinstance(burst, dict) or burst.get("allowed") is not True:
            return None
        if not bypass_mode and not decision.get("allowed"):
            return None
        if min_surplus_w is not None and not bypass_mode and surplus_w < min_surplus_w:
            return None
    else:
        # Legacy fallback for older gates that omit /power["burst"].
        if not decision.get("allowed"):
            return None
        effective_min = DEFAULT_MIN_SURPLUS_W if min_surplus_w is None else min_surplus_w
        if surplus_w < effective_min:
            return None
    candidates = _parse_workers(channels_payload)
    if len(candidates) < 2:
        return None

    # Stage 1 draft: prefer declarative GPU -> Apple -> CPU -> NPU tiers
    # (falling back to draw/name only when /channels omits accelerator).
    draft_order = sorted(
        candidates,
        key=lambda w: (
            w.accelerator_rank,
            0 if w.warm else 1,
            w.latency_ms if w.latency_ms > 0.0 else 1_000_000.0,
            -w.size_score,
            -w.max_inflight,
            -w.context_window,
            w.channel,
        ),
    )
    draft = draft_order[0]

    fast_verify = (
        os.environ.get("FLUXIBRI_BURST_FAST_VERIFIER", "0").strip() == "1"
        if prefer_fast_verifier is None
        else bool(prefer_fast_verifier)
    )
    # Stage 2 verifier: default prefers a *different* model family to break
    # blind spots. When ``FLUXIBRI_BURST_FAST_VERIFIER=1`` is set, a fast GPU
    # worker may verify directly instead of waiting on a slower peer host.
    if fast_verify and draft.is_fast_gpu and not draft.is_npu:
        verifier = draft
    else:
        other_workers = [w for w in candidates if w.channel != draft.channel]
        verifier_order = sorted(
            other_workers,
            key=lambda w: (
                0 if w.family != draft.family else 1,
                w.accelerator_rank,
                w.latency_ms if w.latency_ms > 0.0 else 1_000_000.0,
                -w.size_score,
                -w.context_window,
                w.channel,
            ),
        )
        verifier = verifier_order[0] if verifier_order else None

    # Stage 3 synthesis: avoid the verifier's host_group when it sits on a
    # separate host from the draft worker (prevents sibling Metal/GPU eviction)
    # and prefer fast non-NPU workers with wide context windows.
    verifier_group = (
        verifier.host_group
        if verifier and verifier.host_group != draft.host_group
        else ""
    )
    synth_order = sorted(
        candidates,
        key=lambda w: (
            0 if not w.is_npu else 1,
            0 if not verifier_group or w.host_group != verifier_group else 1,
            w.accelerator_rank,
            0 if w.warm else 1,
            w.latency_ms if w.latency_ms > 0.0 else 1_000_000.0,
            -w.context_window,
            -w.size_score,
            w.channel,
        ),
    )
    synth = synth_order[0]
    return BurstPlan(
        surplus_w=surplus_w,
        draft=draft,
        verifier=verifier,
        synth=synth,
        candidates=tuple(candidates),
    )


def should_use_burst_swarm(
    *,
    plan_floor: str,
    features: Sequence[str],
    tools: Sequence[str],
    denied_tools: Sequence[str],
    operator_model: str = "",
    memory_only: bool = False,
    has_work: bool = False,
    resuming: bool = False,
    visual_document: str = "",
    previous_document: str = "",
    allowed_browser_url: str = "",
    context_private: bool = False,
    has_writes: bool = False,
) -> bool:
    """True when a complex public request should fan out across the burst swarm."""
    if os.environ.get("FLUXIBRI_BURST_SWARM", "1").strip() == "0":
        return False
    if (operator_model or memory_only or has_work or resuming or visual_document
            or previous_document or allowed_browser_url or context_private or has_writes):
        return False
    if plan_floor != "large":
        return False
    if "web_search" in denied_tools or "web_search" not in tools:
        return False
    return bool(_BURST_FEATURES.intersection(features))


def _extract_date_tokens(text: str) -> Tuple[str, List[str]]:
    """Extract intact calendar dates, partial dates (DD.MM.), and 4-digit years."""
    residual = str(text or "")
    dates: List[str] = []
    seen = set()

    def _add(raw: str) -> None:
        item = " ".join(raw.split()).strip()
        key = fold_text(item.lower())
        if item and key not in seen:
            seen.add(key)
            dates.append(item)

    spans = [span for _, span in calendar_mentions(residual)]
    for start, end in spans:
        _add(residual[start:end])
    for start, end in reversed(spans):
        residual = residual[:start] + " " + residual[end:]

    for match in _PARTIAL_DATE_RE.finditer(residual):
        _add(match.group(0))
    residual = _PARTIAL_DATE_RE.sub(" ", residual)

    for match in _YEAR_RE.finditer(residual):
        _add(match.group(0))
    residual = _YEAR_RE.sub(" ", residual)

    return residual, dates


def _core_keywords(text: str, *, limit: int = 12) -> List[str]:
    cleaned = _QUOTED_NAME_RE.sub(" ", str(text or ""))
    residual, date_tokens = _extract_date_tokens(cleaned)
    tokens: List[str] = []
    seen = {fold_text(item.lower()) for item in date_tokens}
    topic_budget = max(1, limit - len(date_tokens)) if date_tokens else limit
    for match in _WORD_RE.findall(residual):
        folded = fold_text(match.lower())
        if len(folded) < 3 or folded in _NOISE_WORDS or folded in seen:
            continue
        if folded.isdigit():
            continue
        seen.add(folded)
        tokens.append(match)
        if len(tokens) >= topic_budget:
            break
    return [*tokens, *date_tokens][:limit]


def decompose_search_queries(question: str, *, max_queries: int = DEFAULT_MAX_QUERIES) -> List[str]:
    """Deterministically split a complex prompt into domain-agnostic search queries."""
    cleaned = _QUOTED_NAME_RE.sub(" ", str(question or ""))
    _, date_tokens = _extract_date_tokens(cleaned)
    keywords = _core_keywords(question, limit=12)
    if not keywords:
        return []
    date_keys = {fold_text(item.lower()) for item in date_tokens}
    topic_keywords = [kw for kw in keywords if fold_text(kw.lower()) not in date_keys]
    queries: List[str] = []

    def _add(parts: Sequence[str]) -> None:
        query = " ".join(p for p in parts if p).strip()
        key = fold_text(query.lower())
        if query and key not in {fold_text(q.lower()) for q in queries}:
            queries.append(query)

    base_primary = 5 if len(topic_keywords) >= 6 else 6
    primary_limit = max(1, base_primary - len(date_tokens)) if date_tokens else base_primary
    primary_topics = topic_keywords[:primary_limit]
    _add([*primary_topics, *date_tokens] if date_tokens else primary_topics)

    # Pair leading anchor terms with remaining facets so multi-part requests
    # fan out cleanly without embedding any single-domain keywords.
    anchors = (primary_topics or keywords)[:2]
    remainder = topic_keywords[primary_limit:]
    offset = 0
    while remainder[offset:] and len(queries) < max_queries:
        chunk = remainder[offset : offset + 3]
        _add([*anchors, *chunk, *date_tokens[:1]])
        offset += 3
    return queries[:max_queries]


_extract_choice_text = extract_choice_text


def _fetch_json(url: str, *, timeout: float = 2.5) -> Dict[str, Any]:
    parsed = urlsplit(str(url or "").strip())
    if not parsed.scheme or not parsed.netloc:
        raise ValueError("invalid gate URL")
    origin = f"{parsed.scheme}://{parsed.netloc}"
    return fetch_gate_json(origin, parsed.path or "/", timeout=timeout)


def _block_dedup_key(snippet: str) -> str:
    first_line = snippet.partition("\n")[0].strip()
    match = re.search(r"https?://\S+", first_line)
    if match:
        canon = canonical_url(match.group(0).rstrip(".,);"))
        if canon:
            return "url:" + canon
    return "txt:" + " ".join(snippet.lower().split())[:220]


def _format_evidence(excerpts: Sequence[Tuple[str, str]], *, max_chars: int = 9000) -> str:
    blocks: List[str] = []
    seen_blocks: set[str] = set()
    total = 0
    for query, text in excerpts:
        snippet = text.strip()
        if not snippet:
            continue
        # Preserve individual source blocks when multiple pages were joined.
        parts = read_source_blocks(snippet) or [snippet]
        for part in parts:
            dedup_key = _block_dedup_key(part)
            if dedup_key in seen_blocks:
                continue
            seen_blocks.add(dedup_key)
            block = f"### Suchanfrage: {query}\n{part}"
            if total + len(block) > max_chars:
                remaining = max(0, max_chars - total)
                if remaining < 200:
                    return "\n\n".join(blocks)
                block = block[:remaining].rstrip()
            blocks.append(block)
            total += len(block)
    return "\n\n".join(blocks)


def _draft_prompt(question: str) -> str:
    return (
        "Erstelle einen klaren, strukturierten ersten Entwurf für die folgende Anfrage "
        "(antworte in derselben Sprache wie die Anfrage). "
        "Schreibe KEINE URLs und keine Liste von Webseiten — halte den Entwurf kurz (max. 300 Wörter) und kennzeichne unsichere Orts-/Preisangaben als zu prüfen.\n\n"
        f"Anfrage:\n{question}"
    )


def _verifier_prompt(question: str, draft: str, evidence: str) -> str:
    return (
        "Du bist ein knapper, strenger Fakten- und Konsistenz-Prüfer (Cross-Check). "
        "Prüfe den folgenden ENTWURF ausschließlich anhand der echten WEB-BELEGE. "
        "Liste kurz und präzise:\n"
        "1. Sach-, Orts-, Zahlen- oder Logikfehler im Entwurf\n"
        "2. Behauptungen, Namen, Zahlen oder Fakten, die in den Web-Belegen NICHT bestätigt werden\n"
        "3. Konkrete bestätigte Fakten aus den Web-Belegen mit ihrer [Nummer]\n\n"
        f"ANFRAGE:\n{question}\n\n"
        f"ENTWURF:\n{draft[:4000]}\n\n"
        f"WEB-BELEGE:\n{evidence}"
    )


_qualify_model = qualify_model


def _synth_prompt(
    question: str,
    draft: str,
    critique: str,
    evidence: str,
    *,
    has_sources: bool,
    source_count: int = 0,
) -> str:
    if has_sources:
        upper = max(1, int(source_count or 1))
        allowed = ", ".join(f"[{i}]" for i in range(1, upper + 1))
        citation_rule = (
            f"STRIKTE QUELLENREGEL: Erlaubte Quellen-Nummern sind ausschließlich {allowed}. "
            f"Nutze NIEMALS höhere Nummern (z. B. [{upper + 1}]). "
            "Nenne KEINE konkreten Namen, Orte, Zahlen, Termine oder Preise, "
            "die nicht durch die Web-Belege oder den Prüfer bestätigt wurden — lasse Unbelegtes weg "
            "oder kennzeichne es ausdrücklich als ungeprüft. "
            "Schreibe KEINE URLs (kein http:// oder https://) in den Antworttext — "
            "nutze nur [1]..[N]; die echten Quellen-Links werden automatisch unter der Antwort angehängt."
        )
    else:
        citation_rule = (
            "Es liegen keine verifizierten Web-Seiten vor. Erfinde KEINE URLs, keine Nummern [1] "
            "und kennzeichne unsichere Detailangaben offen."
        )
    parts = [
        "Erstelle die finale, gut lesbare und faktentreue Antwort in derselben Sprache wie die Anfrage.",
        citation_rule,
        "Korrigiere sämtliche vom Prüfer gefundenen Fehler (insbesondere Sach-, Orts- und Zahlenfehler sowie unbelegte Behauptungen).",
        f"ANFRAGE:\n{question}",
    ]
    if evidence:
        parts.append(f"VERIFIZIERTE WEB-BELEGE:\n{evidence}")
    if draft:
        parts.append(f"ERSTER ENTWURF:\n{draft[:3500]}")
    if critique:
        parts.append(f"PRÜFER-BEFUNDE (Cross-Family-Check):\n{critique[:2500]}")
    return "\n\n---\n\n".join(parts)


def run_burst_swarm(
    base_url: str,
    question: str,
    *,
    sources: SourceCollector,
    post_chat_fn: Callable[..., Tuple[int, Dict[str, Any], Dict[str, Any]]],
    search_fn: Optional[Callable[[str, SourceCollector], str]] = None,
    fetch_json_fn: Callable[[str], Dict[str, Any]] = _fetch_json,
    emit_live: Optional[Callable[..., None]] = None,
    search_question: str = "",
    system_prompt: str = "",
    turn_instructions: str = "",
    timeout_s: float = DEFAULT_STAGE_TIMEOUT_S,
    min_surplus_w: Optional[float] = None,
) -> Optional[BurstResult]:
    """Run the 3-stage burst swarm if solar surplus and >=2 large workers allow."""
    started = time.monotonic()
    emit = emit_live or (lambda **_kw: None)
    env_min = os.environ.get("FLUXIBRI_BURST_MIN_SURPLUS_W", "").strip()
    threshold: Optional[float] = (
        float(env_min) if min_surplus_w is None and env_min else min_surplus_w
    )
    base = normalize_gate_url(base_url)
    try:
        power_payload = fetch_json_fn(base + "/power")
        channels_payload = fetch_json_fn(base + "/channels")
    except (OSError, ValueError, urllib.error.URLError):
        return None
    plan = select_burst_plan(power_payload, channels_payload, min_surplus_w=threshold)
    if plan is None:
        return None

    queries = decompose_search_queries(search_question or question, max_queries=DEFAULT_MAX_QUERIES)
    if not queries:
        return None

    def _default_search(query: str, collector: SourceCollector) -> str:
        from fluxibri.tools import result_urls, search_with_source, web_fetch
        raw = search_with_source(query, max_results=4, sources=collector)
        blocks = read_source_blocks(raw, max_chars=5200)
        if blocks:
            return "\n\n".join(blocks)
        # Fallback: if search_with_source only returned snippets without
        # reading pages, fetch up to 2 unique public URLs concurrently so
        # Stages 2/3 ground in real article text instead of short snippets.
        candidates: List[str] = []
        seen: set[str] = set()
        for url in result_urls(raw):
            clean = source_url(url)
            if not clean:
                continue
            key = canonical_url(clean)
            if key in seen:
                continue
            seen.add(key)
            candidates.append(clean)
            if len(candidates) >= 2:
                break
        if not candidates:
            return ""
        fetched_blocks: List[str] = []

        def _read_one(url: str) -> str:
            try:
                page = web_fetch(url, max_chars=6000)
            except Exception:
                return ""
            excerpt = select_passages(str(page or ""), query, 2200).strip()
            if not excerpt:
                return ""
            final_url = source_url(getattr(page, "url", "") or url) or url
            number = collector.add(final_url, excerpt, response=page)
            if number is not None:
                return f"Quelle: {final_url}\nBeleg [{number}]\n{excerpt}"
            return f"Quelle: {final_url}\n{excerpt}"

        with ThreadPoolExecutor(max_workers=len(candidates)) as fetch_pool:
            for block in fetch_pool.map(_read_one, candidates):
                if block:
                    fetched_blocks.append(block)
        return "\n\n".join(fetched_blocks)

    run_search = search_fn or _default_search
    workers_used: List[Dict[str, Any]] = []
    family_by_channel = {w.channel: w.family for w in plan.candidates}

    emit(
        kind="stage",
        stage="swarm_burst",
        label=f"Swarm burst: {len(queries)} parallel searches + {_qualify_model(plan.draft.channel, plan.draft.model)}",
        requested_tier="large",
        channel=plan.draft.channel,
        model=plan.draft.model,
        surplus_w=plan.surplus_w,
    )

    base_system = str(system_prompt or "").strip()
    extra_instructions = str(turn_instructions or "").strip()
    if base_system and extra_instructions:
        effective_system = base_system + "\n\n" + extra_instructions
    else:
        effective_system = base_system or extra_instructions

    def _call_worker(worker: BurstWorker, prompt: str, call_timeout: float, *,
                     max_tokens: Optional[int] = None) -> Tuple[int, str, str, str]:
        status, payload, headers = post_chat_fn(
            base,
            prompt,
            timeout=call_timeout,
            model=worker.qualified_model,
            required_tier="large",
            system_prompt=effective_system or None,
            max_tokens=max_tokens,
            thinking=False,
            stream=False,
        )
        text = _extract_choice_text(payload) if status == 200 else ""
        served_channel = str((headers or {}).get("X-Fluxibri-Channel") or worker.channel)
        served_model = str((headers or {}).get("X-Power-Model") or worker.model)
        return status, text, served_channel, served_model

    # Stage 1: Parallel web searches + draft generation
    excerpts: List[Tuple[str, str]] = []
    draft_text = ""
    draft_started = time.monotonic()
    with ThreadPoolExecutor(max_workers=len(queries) + 1) as pool:
        search_futures = {pool.submit(run_search, q, sources): q for q in queries}
        draft_future = pool.submit(_call_worker, plan.draft, _draft_prompt(question), timeout_s, max_tokens=700)
        for fut in as_completed(search_futures):
            q = search_futures[fut]
            try:
                block = str(fut.result() or "").strip()
            except Exception:
                block = ""
            if block:
                excerpts.append((q, block))
        try:
            d_status, d_text, d_chan, d_model = draft_future.result()
            if d_status == 200 and d_text:
                draft_text = d_text
                workers_used.append({
                    "stage": "draft",
                    "channel": d_chan,
                    "model": d_model,
                    "family": family_by_channel.get(d_chan) or model_family(d_model),
                    "duration_ms": round((time.monotonic() - draft_started) * 1000),
                })
        except Exception:
            draft_text = ""

    evidence = _format_evidence(excerpts)
    evidence_count = len(sources.cards)
    if not evidence and not draft_text:
        return None

    # Stage 2: Cross-family verification (when we have both a draft and evidence)
    critique = ""
    verified_by = ""
    verifier_skipped = False
    if plan.verifier is not None and draft_text and evidence:
        emit(
            kind="stage",
            stage="swarm_verify",
            label=f"{'Fast check' if plan.verifier.channel == plan.draft.channel else 'Cross-check'} ({plan.verifier.family}): {qualify_model(plan.verifier.channel, plan.verifier.model)}",
            requested_tier="large",
            channel=plan.verifier.channel,
            model=plan.verifier.model,
            surplus_w=plan.surplus_w,
        )
        v_started = time.monotonic()
        try:
            v_status, v_text, v_chan, v_model = _call_worker(
                plan.verifier,
                _verifier_prompt(question, draft_text[:2200], evidence[:DEFAULT_VERIFIER_EVIDENCE_CHARS]),
                min(timeout_s, DEFAULT_VERIFIER_TIMEOUT_S),
                max_tokens=384,
            )
            if v_status == 200 and v_text:
                critique = v_text
                verified_by = qualify_model(v_chan, v_model)
                workers_used.append({
                    "stage": "verify",
                    "channel": v_chan,
                    "model": v_model,
                    "family": family_by_channel.get(v_chan) or model_family(v_model),
                    "duration_ms": round((time.monotonic() - v_started) * 1000),
                })
            else:
                verifier_skipped = True
        except Exception:
            verifier_skipped = True
    else:
        verifier_skipped = True

    # Stage 3: Synthesis into final grounded answer
    emit(
        kind="stage",
        stage="swarm_synth",
        label=f"Synthesis: {_qualify_model(plan.synth.channel, plan.synth.model)}",
        requested_tier="large",
        channel=plan.synth.channel,
        model=plan.synth.model,
        surplus_w=plan.surplus_w,
    )
    s_started = time.monotonic()
    final_answer = ""
    final_channel = plan.synth.channel
    final_model = plan.synth.model
    try:
        s_status, s_text, s_chan, s_model = _call_worker(
            plan.synth,
            _synth_prompt(
                question,
                draft_text,
                critique,
                evidence,
                has_sources=bool(evidence_count),
                source_count=evidence_count,
            ),
            timeout_s,
            max_tokens=1200,
        )
        if s_status == 200 and s_text:
            final_answer = s_text
            final_channel = s_chan
            final_model = s_model
            workers_used.append({
                "stage": "synth",
                "channel": s_chan,
                "model": s_model,
                "family": family_by_channel.get(s_chan) or model_family(s_model),
                "duration_ms": round((time.monotonic() - s_started) * 1000),
            })
    except Exception:
        final_answer = ""

    if not final_answer:
        if draft_text:
            final_answer = draft_text
            final_channel = plan.draft.channel
            final_model = plan.draft.model
        else:
            return None

    return BurstResult(
        answer=final_answer,
        model=final_model,
        channel=final_channel,
        workers_used=workers_used,
        queries=queries,
        evidence_count=evidence_count,
        verified_by=verified_by,
        verifier_skipped=verifier_skipped,
        surplus_w=plan.surplus_w,
        elapsed_ms=round((time.monotonic() - started) * 1000),
    )


def _note_title(question: str, *, limit: int = 80) -> str:
    text = " ".join(str(question or "").split()).strip()
    if not text:
        return "Fluxibri Workspace Note"
    first = re.split(r"(?<=[.!?])\s+", text, maxsplit=1)[0].strip()
    return first[:limit].rstrip(" ,;:-") or text[:limit]


def format_workspace_note(
    question: str,
    result: BurstResult,
    cards: Sequence[Dict[str, Any]] = (),
) -> str:
    """Render a concise, collaborative Markdown note for EdgeEver."""
    lines = [
        result.answer.strip(),
        "",
        "---",
        "",
        "## Geprüfte Quellen",
    ]
    if cards:
        for card in cards:
            number = card.get("number")
            title = str(card.get("title") or card.get("url") or "Quelle").strip()
            url = str(card.get("url") or "").strip()
            excerpt = " ".join(str(card.get("excerpt") or "").split())[:220]
            lines.append(f"- **[{number}] [{title}]({url})** — {excerpt}" if excerpt else f"- **[{number}] [{title}]({url})**")
    else:
        lines.append("- Keine externen Webseiten verifiziert.")
    worker_labels = [f"`{w.get('stage')}`: {_qualify_model(str(w.get('channel') or ''), str(w.get('model') or ''))} ({w.get('duration_ms', 0)} ms)"
                     for w in result.workers_used]
    verifier_line = (
        f"Cross-Family-Check durch `{result.verified_by}`"
        if result.verified_by
        else "Cross-Family-Check übersprungen"
    )
    lines.extend([
        "",
        "## Fluxibri Swarm-Protokoll",
        f"- **Frage:** {str(question or '').strip()[:300]}",
        f"- **Solarüberschuss:** {result.surplus_w:.0f} W · **Gesamtdauer:** {result.elapsed_ms / 1000:.1f} s",
        f"- **Prüfung:** {verifier_line}",
        f"- **Worker:** {' · '.join(worker_labels)}" if worker_labels else "- **Worker:** –",
        "",
        "## Kommentare & nächste Schritte",
        "Schreibe offene Änderungswünsche als Checkbox mit `@fluxibri:`, damit sie revisionssicher abgearbeitet werden können:",
        "- [x] Initialen Entwurf mit Fluxibri-Burst-Swarm erstellt",
    ])
    return "\n".join(lines) + "\n"


def export_to_edgeever(
    question: str,
    result: BurstResult,
    cards: Sequence[Dict[str, Any]] = (),
    *,
    client: Any = None,
) -> Optional[Dict[str, Any]]:
    """Persist a burst-swarm answer into the optional EdgeEver notebook (fail-safe)."""
    from fluxibri.edgeever_bridge import (
        EdgeEverClient,
        EdgeEverError,
        _classify_error,
        emit_edgeever_event,
    )

    active_client = client if client is not None else EdgeEverClient.from_env()
    if active_client is None:
        return None
    t0 = time.monotonic()
    try:
        notebook_id = active_client.find_notebook_id()
        title = _note_title(question)
        content = format_workspace_note(question, result, cards)
        memo = active_client.create_memo(
            title,
            content,
            notebook_id=notebook_id,
            tags=("fluxibri", "burst-swarm"),
        )
        memo_id = str(memo.get("id") or "")
        emit_edgeever_event(
            "edgeever.export",
            ok=True,
            duration_ms=(time.monotonic() - t0) * 1000.0,
            source="burst_swarm",
        )
        return {
            "id": memo_id,
            "memo_id": memo_id,
            "title": str(memo.get("title") or title),
            "url": active_client.note_url(memo_id),
            "notebook": active_client.config.notebook,
            "revision": int(memo.get("revision") or 1),
        }
    except (EdgeEverError, OSError, ValueError) as error:
        emit_edgeever_event(
            "edgeever.export",
            ok=False,
            duration_ms=(time.monotonic() - t0) * 1000.0,
            error_type=_classify_error(error),
            source="burst_swarm",
        )
        return None
