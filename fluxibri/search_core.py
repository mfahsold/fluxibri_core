"""Pure retrieval decisions: normalize, split, score, select.

Every function here is total over ``str`` inputs, deterministic, and free of
network, clock, filesystem or model access.  The effectful adapters
(SearXNG, Bing, Wikipedia, page fetch, config) stay in
:mod:`fluxibri.tools`; this module is the part an exhaustive test - or a
proof - can quantify over.

The German noise list is policy data, not algorithm: the scoring and
selection below are language-neutral bag-of-words operations.
"""

from __future__ import annotations

from dataclasses import dataclass
from datetime import date
import math
import re
from typing import Iterable, List, Optional, Sequence, Tuple
import unicodedata
from urllib.parse import urlsplit, urlunsplit

SEARCH_NOISE_WORDS = frozenset(
    "heute heutige heutigen morgen morgige morgigen übermorgen uebermorgen "
    "gestern aktuell aktuelle aktuellen kommende kommenden nächste nächsten "
    "naechste naechsten offen offene offenen offener geöffnet geöffnete "
    "geöffneten geoeffnet geoeffnete gerade jetzt bitte mal noch denn schon "
    "welche welcher welches wann gibt haben sind findet statt "
    # spoken request words: they name the task, not the topic (measured
    # 2026-12-09 on "schaue dir journalistische und wissenschaftliche
    # Quellen an und stelle mir deine Ergebnisse strukturiert vor")
    "schaue stelle mach schlau diskutiere strukturiert ergebnisse "
    "journalistische wissenschaftliche "
    # ranking adjectives: they say which answer is wanted, not what it is
    # about. Measured 2026-12-10: they made one fusion query flip between
    # 0.40 and 0.60 anchor coverage on identical door results.
    "wichtigste wichtigsten neueste neuesten neusten".split())

_TOKEN = re.compile(
    r"\d{4}-\d{1,2}-\d{1,2}"
    r"|\d{1,2}\.\d{1,2}\.(?:\d{2,4})?"
    r"|-?\d+(?:[.,]\d+)?\s*(?:°\s*c\b|°|%)"
    r"|\b(?:km/h|m/s|hpa|mm|cm)\b"
    r"|[a-z0-9äöüß]{3,}"
)
_ISO_DATE_TOKEN = re.compile(r"^(\d{4})-(\d{1,2})-(\d{1,2})$")
_DM_DATE_TOKEN = re.compile(r"^(\d{1,2})\.(\d{1,2})\.(?:(\d{2,4}))?$")
_COMPACT_UNIT_TOKEN = re.compile(r"^(-?\d+(?:[.,]\d+)?)\s*(°\s*c|°|%)$")
_ZERO_SCORE_BOILERPLATE = re.compile(
    r"\b(?:cookie\w*|impressum|datenschutz|einwillig\w*|consent|privacy\s+policy|"
    r"werbung|partnerangebot\w*|nutzungsbedingung\w*)\b",
    re.IGNORECASE,
)
PAGE_URL = re.compile(r'https?://[^\s<>"“”„«»`]+', re.IGNORECASE)
SEARCH_PREVIEWS_SEPARATOR = "\n\nSuchtreffer (nicht verifiziert):\n"
SOURCE_INSTRUCTIONS_SEPARATOR = "\n\n[Antwortregel]\n"
NO_READ_SOURCE = "werkzeug-fehler: Für die Anfrage liegt kein gelesener Quellentext vor."


def tool_evidence_text(output: str) -> str:
    """Return tool data without the answer instructions appended for a model."""
    return output.split(SOURCE_INSTRUCTIONS_SEPARATOR, 1)[0]


def no_read_source(*, locale: Optional[str] = None) -> str:
    from .ui_strings import model_text
    return model_text("search.tool_error.no_read_source", locale=locale)


def read_source_block(output: str, *, max_chars: Optional[int] = None) -> str:
    """Keep the text of a successfully read page and its source address."""
    from .i18n import SOURCE_HEADER_PREFIXES, is_source_error

    source = tool_evidence_text(output).split(SEARCH_PREVIEWS_SEPARATOR, 1)[0]
    header, _, body = source.strip()[:max_chars].partition("\n")
    matched_prefix = next((p for p in SOURCE_HEADER_PREFIXES if header.startswith(p)), "")
    if not matched_prefix:
        return ""
    address = header[len(matched_prefix):]
    if any(char.isspace() for char in address):
        return ""
    try:
        url = urlsplit(address)
        if (url.scheme not in ("http", "https") or not url.hostname
                or url.username is not None or url.password is not None):
            return ""
    except ValueError:
        return ""
    body = body.strip()
    if not body or is_source_error(body):
        return ""
    return header + "\n" + body


def read_source_blocks(output: str, *, max_chars: Optional[int] = None) -> List[str]:
    """Return every successfully read ``Quelle:``/``Source:`` block intact.

    Unlike :func:`read_source_block`, which stops at a single header prefix and
    may truncate subsequent pages mid-sentence, this splits on blank lines
    before each source header and retains each valid block inside ``max_chars``.
    """
    from .i18n import SOURCE_HEADER_PREFIXES, is_source_error

    source = tool_evidence_text(output).split(SEARCH_PREVIEWS_SEPARATOR, 1)[0].strip()
    if not source:
        return []
    blocks: List[str] = []
    current: List[str] = []
    for chunk in re.split(r"\n\s*\n", source):
        stripped = chunk.strip()
        if not stripped:
            continue
        first = stripped.partition("\n")[0]
        if any(first.startswith(prefix) for prefix in SOURCE_HEADER_PREFIXES):
            if current:
                blocks.append("\n\n".join(current))
            current = [stripped]
        elif current:
            current.append(stripped)
    if current:
        blocks.append("\n\n".join(current))
    kept: List[str] = []
    total = 0
    for block in blocks:
        header, _, body = block.partition("\n")
        matched_prefix = next((p for p in SOURCE_HEADER_PREFIXES if header.startswith(p)), "")
        if not matched_prefix:
            continue
        address = header[len(matched_prefix):]
        if any(char.isspace() for char in address):
            continue
        try:
            url = urlsplit(address)
            if (url.scheme not in ("http", "https") or not url.hostname
                    or url.username is not None or url.password is not None):
                continue
        except ValueError:
            continue
        body = body.strip()
        if not body or is_source_error(body):
            continue
        entry = header + "\n" + body
        if max_chars is not None:
            remaining = max(0, int(max_chars) - total)
            if remaining < 120:
                break
            if len(entry) > remaining:
                entry = entry[:remaining].rstrip()
        kept.append(entry)
        total += len(entry) + 2
    return kept


def page_urls(text: str) -> tuple:
    """Extract literal HTTP(S) URLs without surrounding prose punctuation."""
    urls = []
    for candidate in PAGE_URL.findall(text):
        url = candidate.rstrip(".,!;")
        while url.endswith(")") and url.count(")") > url.count("("):
            url = url[:-1]
        urls.append(url)
    return tuple(urls)


def single_page_url(text: str) -> str:
    """Return one literal HTTP(S) URL, leaving permission checks to the caller."""
    urls = page_urls(text)
    return urls[0] if len(urls) == 1 else ""


_MONTHS = dict(zip(
    "januar februar märz april mai juni juli august september oktober november dezember".split(),
    range(1, 13)))
_CALENDAR_DATE = re.compile(
    r"(?<!\d)(?:(\d{4})-(\d{1,2})-(\d{1,2})|"
    r"(\d{1,2})\.\s*(\d{1,2})\.\s*(\d{4})|"
    r"(\d{1,2})\.\s*(" + "|".join(_MONTHS) + r")\s+(\d{4}))(?!\d)", re.IGNORECASE)
_OPENING_RULE = re.compile(
    r"\b(?:oeffnungszeit\w*|geoeffnet|offen|oeffnet|geschlossen|schliesst|"
    r"schliesstag\w*|feiertagsregelung\w*)\b")
_DATE_METADATA_BEFORE = re.compile(
    r"\b(?:stand(?: der [^.!?:\n]{1,30})?|aktualisiert|veroeffentlicht|letzte aenderung|erstellt)"
    r"(?:\s+am|:)?\s*$")
_DATE_METADATA_AFTER = re.compile(
    r"^\s+(?:aktualisiert|veroeffentlicht|bearbeitet|erstellt)\b")


def calendar_mentions(text: str):
    """Full dates and their source spans in ISO, German numeric or German prose."""
    for match in _CALENDAR_DATE.finditer(text):
        y, m, d, d2, m2, y2, d3, name, y3 = match.groups()
        try:
            found = date(int(y or y2 or y3), int(m or m2 or _MONTHS[name.casefold()]),
                         int(d or d2 or d3))
        except ValueError:
            continue
        yield found, match.span()


def bind_search_dates(query: str, request: str) -> str:
    """Use explicit request dates and leave other time choices to the planner."""
    text = normalize_query(query)
    request = normalize_query(request)
    required = {day: request[start:end] for day, (start, end) in calendar_mentions(request)}
    if not required or not text:
        return text
    found = list(calendar_mentions(text))
    if {day for day, _ in found} == required.keys():
        return text
    for _, (start, end) in reversed(found):
        text = text[:start] + " " + text[end:]
    return normalize_query(" ".join([text, *required.values()]))


def dated_opening_request(text: str) -> frozenset:
    if not _OPENING_RULE.search(fold_text(text)):
        return frozenset()
    return frozenset(day for day, _ in calendar_mentions(text))


def calendar_passages(text: str, dates: frozenset) -> str:
    """Find dated opening passages while excluding publication and update dates."""
    passages = {}
    for day, (start, end) in calendar_mentions(text):
        if day not in dates or day in passages:
            continue
        before, after = text[max(0, start - 170):start], text[end:end + 170]
        if (_DATE_METADATA_BEFORE.search(fold_text(before))
                or _DATE_METADATA_AFTER.search(fold_text(after))):
            continue
        passage = before + text[start:end] + after
        if _OPENING_RULE.search(fold_text(passage)):
            passages[day] = passage.strip()
    return "\n\n".join(passages.values()) if dates.issubset(passages) else ""


def normalize_query(query: str) -> str:
    """NFC and collapsed whitespace; never rewrites the user's semantics."""
    return " ".join(unicodedata.normalize("NFC", str(query or "")).split())


def fold_text(text: str) -> str:
    """Casefold plus German umlaut folding, for matching only."""
    folded = unicodedata.normalize("NFC", str(text or "")).casefold()
    for source, target in (("ä", "ae"), ("ö", "oe"), ("ü", "ue"), ("ß", "ss")):
        folded = folded.replace(source, target)
    return folded


@dataclass(frozen=True, order=True)
class SearchHit:
    """One web result, independent of the provider that produced it."""

    url: str
    title: str = ""
    snippet: str = ""
    engine: str = ""


def canonical_url(url: str) -> str:
    """A stable identity for de-duplication (scheme/host case, port, slash)."""
    raw = str(url or "").strip()
    try:
        parsed = urlsplit(raw)
    except ValueError:
        return raw
    scheme = parsed.scheme.lower()
    host = (parsed.hostname or "").lower()
    try:
        port = parsed.port
    except ValueError:
        port = None
    netloc = host
    # The default port belongs to the scheme: 80 is only "no port" for http.
    if port and port != {"http": 80, "https": 443}.get(scheme):
        netloc += ":%d" % port
    path = parsed.path.rstrip("/")
    # The query is part of a page's identity (Wikipedia's old ?title= URLs,
    # CMS parameters); only the fragment is client-side noise.
    return urlunsplit((scheme, netloc, path, parsed.query, ""))


def dedupe_hits(hits: Iterable[SearchHit]) -> Tuple[SearchHit, ...]:
    """Keep the first hit per canonical URL, preserving the provider's order."""
    seen = set()
    kept: List[SearchHit] = []
    for hit in hits:
        key = canonical_url(hit.url)
        if key in seen:
            continue
        seen.add(key)
        kept.append(hit)
    return tuple(kept)


def split_passages(text: str) -> Tuple[str, ...]:
    """Paragraphs if the page has them, else three-sentence blocks."""
    text = str(text or "")
    parts = [part.strip() for part in re.split(r"\n\s*\n", text) if part.strip()]
    if len(parts) <= 1:
        # Trafilatura puts one paragraph per line, without blank lines.
        lines = [line.strip() for line in text.splitlines() if line.strip()]
        if len(lines) > 1:
            parts = lines
    if len(parts) > 1:
        return tuple(parts)
    sentences = [s.strip() for s in re.split(r"(?<=[.!?])\s+", text.strip())
                 if s.strip()]
    return tuple(" ".join(sentences[i:i + 3])
                 for i in range(0, len(sentences), 3)) or (text,)


def _tokenize_bm25(text: str) -> List[str]:
    """Tokenize folded text while preserving dates, temperatures, percentages, and units."""
    raw = str(text or "")
    folded = fold_text(raw)
    tokens: List[str] = []
    seen_dates: set[str] = set()
    for token in _TOKEN.findall(folded):
        iso = _ISO_DATE_TOKEN.match(token)
        if iso:
            year, month, day = iso.groups()
            dm = f"{int(day)}.{int(month)}"
            tokens.extend((token, dm, year))
            seen_dates.add(dm)
            continue
        dm_match = _DM_DATE_TOKEN.match(token)
        if dm_match:
            day, month, year = dm_match.groups()
            dm = f"{int(day)}.{int(month)}"
            tokens.append(dm)
            seen_dates.add(dm)
            if year:
                full = f"{dm}.{year}"
                tokens.extend((full, year))
            continue
        unit_match = _COMPACT_UNIT_TOKEN.match(token)
        if unit_match:
            num, suffix = unit_match.groups()
            compact_suffix = "".join(suffix.split())
            compact = num + compact_suffix
            tokens.append(compact)
            if compact_suffix == "°c":
                tokens.append(num + "°")
            continue
        tokens.append(token)
    for found, _ in calendar_mentions(raw):
        dm = f"{found.day}.{found.month}"
        if dm not in seen_dates:
            tokens.append(dm)
            seen_dates.add(dm)
    return tokens


def bm25_scores(query: str, documents: Sequence[str]) -> Tuple[float, ...]:
    """Language-neutral bag-of-words relevance; no German stemmer needed."""
    documents = tuple(documents)
    terms = [term for term in _tokenize_bm25(query)
             if term not in SEARCH_NOISE_WORDS]
    if not terms or not documents:
        return (0.0,) * len(documents)
    tokenized = [_tokenize_bm25(doc) for doc in documents]
    count = len(tokenized)
    average = sum(len(doc) for doc in tokenized) / max(1, count) or 1.0
    document_frequency = {
        term: sum(1 for doc in tokenized if term in doc) for term in set(terms)}
    scores = []
    for doc in tokenized:
        length = len(doc) or 1
        score = 0.0
        for term in terms:
            frequency = doc.count(term)
            if not frequency:
                continue
            inverse = math.log(
                1 + (count - document_frequency[term] + 0.5)
                / (document_frequency[term] + 0.5))
            score += inverse * frequency * 2.5 / (
                frequency + 1.5 * (0.25 + 0.75 * length / average))
        scores.append(score)
    return tuple(scores)


def select_passages(text: str, query: str, max_chars: int = 3500) -> str:
    """Return the passages that answer the query, not the page's first bytes.

    Invariants: the result is at most ``max_chars`` long, every returned
    piece is a substring of ``text``, and the same inputs always produce the
    same output (ties break on the original index).
    """
    try:
        budget = max(0, int(max_chars))
    except (TypeError, ValueError):
        budget = 0
    if budget <= 0:
        return ""
    text = str(text or "").strip()
    if len(text) <= budget:
        return text
    passages = split_passages(text)
    if len(passages) <= 1:
        return text[:budget]
    scores = bm25_scores(query, passages)
    order = sorted(range(len(passages)),
                   key=lambda index: (-scores[index], index))
    if scores[order[0]] > 0 and len(passages[order[0]]) >= budget:
        return passages[order[0]][:budget]
    chosen: List[int] = []
    chosen_set: set[int] = set()
    used = 0
    for index in order:
        if chosen and scores[index] <= 0:
            break
        sep = 2 if chosen else 0
        room = budget - used - sep
        if room <= 0:
            break
        passage = passages[index]
        if chosen and len(passage) > room:
            if index < max(chosen):
                continue
            piece = passage[:room]
        else:
            piece = passage[:room]
        if not piece:
            continue
        chosen.append(index)
        chosen_set.add(index)
        used += len(piece) + sep
    # Do not strand the excerpt on a tiny title/caption match when the rest of
    # the page has body/forecast rows whose words didn't literally match BM25.
    min_useful = min(budget // 2, 350)
    if chosen and used < min_useful:
        anchor = order[0]
        # Prefer passages directly following the highest-scored passage (e.g.
        # forecast rows right below a heading), then preceding context.
        neighbors = [
            *range(anchor + 1, len(passages)),
            *range(anchor - 1, -1, -1),
        ]
        target_fill = min(budget, max(700, (budget * 3) // 4))
        for skip_boilerplate in (True, False):
            if used >= min_useful and skip_boilerplate is False:
                break
            for index in neighbors:
                if used >= target_fill:
                    break
                if index in chosen_set:
                    continue
                passage = passages[index]
                if skip_boilerplate and _ZERO_SCORE_BOILERPLATE.search(passage):
                    continue
                sep = 2 if chosen else 0
                room = budget - used - sep
                if room <= 0:
                    break
                if len(passage) <= room:
                    chosen.append(index)
                    chosen_set.add(index)
                    used += len(passage) + sep
                elif used < min(200, budget // 2) and index > max(chosen):
                    chosen.append(index)
                    chosen_set.add(index)
                    used += room + sep
                    break
    if not chosen:
        return text[:budget]
    return "\n\n".join(passages[index] for index in sorted(chosen))[:budget]
