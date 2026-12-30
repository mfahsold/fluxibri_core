"""Shared Fluxibri tool catalog, search/fetch helpers, and executor.

Single source of truth for the household tools exposed across both Fluxibri
Voice and text Q&A (``harness/ask.py``). Tool definitions live in
``fluxibri/tools.json``; the OpenAI schemas, Pi bridge and Pi extension
load it directly.
"""

from __future__ import annotations

import datetime as _datetime
import fcntl
from html.parser import HTMLParser
import importlib.util
import ipaddress
import inspect
import json
from concurrent.futures import ThreadPoolExecutor
import logging
import math
import os
from pathlib import Path
import re
import socket
import ssl
import stat
import tempfile
import time
import unicodedata
from typing import Any, Callable, Dict, List, Mapping, Optional, Tuple
import urllib.error
import urllib.parse
import urllib.request
import xml.etree.ElementTree as ET

try:  # optional: the stdlib extractor still reads pages without it
    import trafilatura
except ImportError:  # pragma: no cover - exercised by the fallback tests via patching
    trafilatura = None
except (OSError, SyntaxError) as error:  # incompatible optional dependency
    logging.getLogger("fluxibri.tools").warning(
        "Optional article extractor unavailable (%s)", type(error).__name__)
    trafilatura = None

from .answer_sources import FetchedText, SourceCollector, image_preview, is_public_address, source_url
from .config import default_memory_dir, default_socket, repo_root
from .documents import document_path
from .memory_capture import extract_user_captures
from .memory_store import (
    CredentialRejectedError,
    DEFAULT_SCOPE,
    DEFAULT_USER_ID,
    contains_credentials,
)
from .power import capability_verdicts, power_source
from .prompts import source_answer_prompt
from .search_core import (
    NO_READ_SOURCE,
    annotate_evergreen_excerpt, assess_source_evidence,
    no_read_source, SEARCH_NOISE_WORDS, SEARCH_PREVIEWS_SEPARATOR,
    SOURCE_INSTRUCTIONS_SEPARATOR, SearchHit, bind_search_dates, calendar_mentions, calendar_passages,
    dated_opening_request, dedupe_hits, fold_text, normalize_query, read_source_block,
    select_passages, tool_evidence_text)
from .tool_catalog import (
    ALLOWED_TOOLS, BROWSER_TOOL, FLUXIBRI_TOOL_NAMES, READ_ONLY_TOOLS,
    REPEAT_SAFE_TOOLS, TOOL_SCHEMAS, TOOL_SPECS, TOOLS_SPEC_PATH, VOICE_TOOL_NAMES,
    WEB_READ_TOOLS, load_tool_specs, openai_tool_schemas,
)
from .i18n import is_source_error, is_tool_error, wrap_tool_error
from .ui_strings import model_text

USER_AGENT = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) fluxibri-voice/1.0"
MAX_SEARCH_RESPONSE_BYTES = 2 * 1024 * 1024


def _read_bounded(response, max_bytes: int = MAX_SEARCH_RESPONSE_BYTES) -> bytes:
    raw = response.read(max_bytes + 1)
    if len(raw) > max_bytes:
        raise ValueError(f"HTTP response exceeds {max_bytes} bytes")
    return raw
# A self-hosted SearXNG is the household search door. Empty keeps the legacy
# Bing-RSS path: Bing retired its Search APIs on 2025-08-11, so that path is a
# fallback, not the plan.


def searxng_url() -> str:
    """The configured SearXNG base URL, or empty for the legacy Bing path.

    Environment first (tests, one-off runs, and the managed voice runtime,
    which passes its session snapshot), then the user runtime config
    (``~/.fluxibri/config.json`` ``runtime.searxng_url``). An explicitly set
    but empty environment value means "no door", so a session cannot pick up a
    URL that was added after it started. A broken config must not break every
    search, so it reads as "not configured".
    """
    if "FLUXIBRI_SEARXNG_URL" in os.environ:
        return os.environ["FLUXIBRI_SEARXNG_URL"].strip().rstrip("/")
    try:
        from .config import load
        runtime = load().get("runtime") or {}
    except (OSError, ValueError):
        return ""
    url = str(runtime.get("searxng_url") or "").strip().rstrip("/")
    if not url:
        return ""
    from .network import applied_settings
    from .network_profile import endpoint

    profile = applied_settings(runtime["gate_url"])
    return endpoint(url, profile) if profile else url


_CA_BUNDLE_CANDIDATES = (
    "/opt/homebrew/etc/ca-certificates/cert.pem",
    "/usr/local/etc/ca-certificates/cert.pem",
    "/etc/ssl/certs/ca-certificates.crt",
)

YEAR_RE = re.compile(r"(?<!\d)(?:19|20)\d{2}(?!\d)")
PARTIAL_DATE_RE = re.compile(r"(?<!\d)\d{1,2}\.\d{1,2}\.(?!\d)")
# A fetched source is expensive and lands in the prompt. Measured
# 2026-12-09: a relevant query covered 1.0 of its anchors, the AfD research
# queries 0.0-0.25 (Bing RSS returned the AfD homepage or Google's own page).
ANCHOR_MIN_COVERAGE = 0.5
# German compounds and inflection change the ending, not the topic:
# "modernstes" vs "modernste", "Fusionskraftwerk" vs "Fusionskraftwerke".
# Six characters keep those together without matching unrelated short words.
ANCHOR_PREFIX_CHARS = 6
WIKIPEDIA_BACKGROUND_PREFIX = (
    "Hinweis: die Web-Suche lieferte keine passenden Treffer; "
    "hier ist der enzyklopädische Hintergrund:")
_NO_DATED_EVIDENCE = "werkzeug-fehler: Keine gelesene Seite belegt das gewünschte Datum."
_UNSUPPORTED_WEB_FORMAT = "Fehler: Dateiformat für den Webseitenabruf nicht unterstützt"
_TEXT_MEDIA_TYPES = frozenset({"application/xhtml+xml", "application/xml", "application/json"})
_BINARY_TEXT_CONTROL = re.compile(r"[\x00-\x08\x0e-\x1f]")
_OPENING_QUERY_NOISE = frozenset(
    "oeffnungszeiten schliesstage weihnachten heiligabend silvester neujahr feiertag "
    "feiertage februar januar maerz april juni juli august september oktober november dezember "
    "montag dienstag mittwoch donnerstag freitag samstag sonntag offizielle offiziell website "
    "sonderoeffnungszeiten geschlossen".split())

_DEFAULT_LOGGER = logging.getLogger("fluxibri.tools")


def _emit(logger_obj: Optional[logging.Logger], level: int, event: str,
          message: str, **fields: Any) -> None:
    target = logger_obj or _DEFAULT_LOGGER
    target.log(level, message, extra={"event": event, "fields": fields})


def with_source_instructions(output: str) -> str:
    """Keep the tool data and attach one set of trusted answer instructions."""
    if is_tool_error(output):
        return output
    instructions = (SOURCE_INSTRUCTIONS_SEPARATOR + source_answer_prompt()
                    + "\n" + model_text("tools.source_guardrail"))
    return output if output.endswith(instructions) else output + instructions


def ssl_context() -> ssl.SSLContext:
    """Return a verifying TLS context backed by an up-to-date CA bundle.

    macOS's legacy /private/etc/ssl/cert.pem lacks newer root CAs (e.g. Sectigo
    E46, Certum) that curl/Keychain and Homebrew's ca-certificates trust, which
    broke web_fetch on public German municipal sites. Verification is never
    disabled.
    """
    env_ca = os.environ.get("SSL_CERT_FILE", "").strip()
    if env_ca and os.path.isfile(env_ca):
        return ssl.create_default_context(cafile=env_ca)
    try:
        import certifi  # type: ignore[import-not-found]
        ca = certifi.where()
        if ca and os.path.isfile(ca):
            return ssl.create_default_context(cafile=ca)
    except Exception:
        pass
    for candidate in _CA_BUNDLE_CANDIDATES:
        if os.path.isfile(candidate):
            return ssl.create_default_context(cafile=candidate)
    return ssl.create_default_context()


def get_json(url: str, timeout: float = 15.0) -> dict:
    request = urllib.request.Request(url, headers={"User-Agent": USER_AGENT})
    with urllib.request.urlopen(request, timeout=timeout) as response:
        return json.loads(_read_bounded(response) or b"{}")


def search_query(query: str) -> str:
    """Normalize whitespace without rewriting the user's search semantics."""
    return normalize_query(query)


def _result_limit(value: Any, default: int = 5, maximum: int = 8) -> int:
    """A model-supplied limit, clamped to what the tool schema promises."""
    try:
        number = int(value)
    except (TypeError, ValueError):
        return default
    return max(1, min(maximum, number))


def _query_topic_and_dates(query: str) -> Tuple[str, List[str]]:
    """Keep date expressions intact even when broadening the topic words."""
    text = normalize_query(query)
    spans = [span for _, span in calendar_mentions(text)]
    topic = text
    dates = [text[start:end] for start, end in spans]
    for start, end in reversed(spans):
        topic = topic[:start] + " " + topic[end:]
    dates.extend(PARTIAL_DATE_RE.findall(topic))
    topic = PARTIAL_DATE_RE.sub(" ", topic)
    dates.extend(YEAR_RE.findall(topic))
    return normalize_query(YEAR_RE.sub(" ", topic)), list(dict.fromkeys(dates))


def _search_anchors(query: str) -> List[str]:
    cleaned, _ = _query_topic_and_dates(query)
    anchors: List[str] = []
    seen = set()
    for token in re.findall(r"[A-Za-zÄÖÜäöüß]{4,}", cleaned):
        low = token.casefold()
        if low in SEARCH_NOISE_WORDS:
            continue
        folded = fold_text(low)
        if folded not in seen:
            seen.add(folded)
            anchors.append(folded)
    return anchors


def _result_anchor_coverage(result: str, anchors: List[str]) -> float:
    if not anchors:
        return 1.0
    if not result or result in ("keine treffer", "suche: unlesbare antwort", "kein suchbegriff"):
        return 0.0
    haystack = fold_text(result)
    return sum(1 for anchor in anchors
               if anchor[:ANCHOR_PREFIX_CHARS] in haystack) / len(anchors)


def _relaxed_search_queries(query: str) -> List[str]:
    base = search_query(query)
    if not base:
        return []
    candidates: List[str] = []
    topic, dates = _query_topic_and_dates(base)

    def add(candidate: str) -> None:
        norm = search_query(" ".join([candidate, *dates]))
        if candidate and norm != base and norm not in candidates:
            candidates.append(norm)

    tokens = topic.split()
    without_noise = " ".join(
        t for t in tokens if t.casefold().strip(",.;:!?") not in SEARCH_NOISE_WORDS)
    add(without_noise)
    cap_tokens = [
        t for t in tokens
        if t[:1].isupper() and t.casefold().strip(",.;:!?") not in SEARCH_NOISE_WORDS
    ]
    if len(cap_tokens) >= 2:
        add(" ".join(cap_tokens))
    add(topic)
    return candidates


def searxng_search(query: str, max_results: int = 5, base_url: str = "") -> str:
    """Ask a self-hosted SearXNG for JSON results.

    SearXNG aggregates the engines; this function only turns its result list
    into the same numbered text the model already knows. The JSON format has
    to be enabled in the instance's settings.
    """
    base = (base_url or searxng_url()).rstrip("/")
    if not base:
        return "keine treffer"
    max_results = _result_limit(max_results)
    params = urllib.parse.urlencode({
        "q": search_query(query), "format": "json", "language": "de"})
    request = urllib.request.Request(base + "/search?" + params,
                                     headers={"User-Agent": USER_AGENT})
    from .network_profile import open_endpoint

    with open_endpoint(request, timeout=15.0, context=ssl_context()) as response:
        data = json.loads(_read_bounded(response).decode("utf-8", "replace"))
    answer_hits: List[SearchHit] = []
    for item in (data.get("answers") if isinstance(data, dict) else []) or []:
        if isinstance(item, dict):
            answer_text = " ".join(str(item.get("answer") or item.get("content") or "").split())
            link = str(item.get("url") or "").strip()
            if not link and answer_text:
                match = re.search(r"https?://[^\s<>\"]+", answer_text)
                link = match.group(0).rstrip(".,);") if match else ""
            if answer_text and link:
                title = str(item.get("title") or "Direktantwort").strip()
                answer_hits.append(SearchHit(
                    url=link, title=title, snippet=answer_text,
                    engine=str(item.get("engine") or "answer").strip()))
        elif isinstance(item, str):
            answer_text = " ".join(item.split())
            match = re.search(r"https?://[^\s<>\"]+", answer_text)
            if answer_text and match:
                answer_hits.append(SearchHit(
                    url=match.group(0).rstrip(".,);"),
                    title="Direktantwort", snippet=answer_text, engine="answer"))

    result_hits: List[SearchHit] = []
    for item in (data.get("results") if isinstance(data, dict) else []) or []:
        if not isinstance(item, dict):
            continue
        title = str(item.get("title") or "").strip()
        link = str(item.get("url") or "").strip()
        if not title or not link:
            continue
        result_hits.append(SearchHit(
            url=link, title=title,
            snippet=" ".join(str(item.get("content") or "").split()),
            engine=str(item.get("engine") or "").strip()))

    infobox_hits: List[SearchHit] = []
    for item in (data.get("infoboxes") if isinstance(data, dict) else []) or []:
        if not isinstance(item, dict):
            continue
        title = str(item.get("infobox") or item.get("title") or "").strip()
        link = str(item.get("url") or "").strip()
        if not link:
            for ref in item.get("urls") or []:
                if isinstance(ref, dict):
                    candidate = str(ref.get("url") or "").strip()
                    if candidate.startswith(("http://", "https://")):
                        link = candidate
                        break
        if not title or not link:
            continue
        snippet_parts = []
        content = " ".join(str(item.get("content") or "").split())
        if content:
            snippet_parts.append(content)
        for attr in (item.get("attributes") or [])[:4]:
            if isinstance(attr, dict):
                label = " ".join(str(attr.get("label") or "").split())
                value = " ".join(str(attr.get("value") or "").split())
                if label and value:
                    snippet_parts.append(f"{label}: {value}")
        infobox_hits.append(SearchHit(
            url=link, title=title,
            snippet="; ".join(snippet_parts),
            engine=str(item.get("engine") or "infobox").strip()))

    hits = [*answer_hits, *result_hits, *infobox_hits]
    lines = []
    for index, hit in enumerate(dedupe_hits(hits)[:max_results], 1):
        suffix = " [%s]" % hit.engine if hit.engine else ""
        lines.append("%d. %s%s — %s — %s"
                     % (index, hit.title, suffix, hit.snippet[:200], hit.url))
    return "\n".join(lines) if lines else "keine treffer"


def web_search(query: str, max_results: int = 5) -> str:
    """Search the configured door: SearXNG if set, else Bing's public RSS feed."""
    query = search_query(query)
    if not query:
        return "kein suchbegriff"
    try:
        door = searxng_url()
    except ValueError as error:
        _DEFAULT_LOGGER.warning("Search network settings unavailable: %s", error)
        return model_text("tools.error.search_network_inactive")
    if door:
        try:
            result = searxng_search(query, max_results, base_url=door)
        except Exception as error:
            _DEFAULT_LOGGER.warning("searxng search failed: %r", error)
            result = ""
        if (result and result != "keine treffer"
                and _result_anchor_coverage(
                    result, _search_anchors(query)) >= ANCHOR_MIN_COVERAGE):
            return result
        background = wikipedia_search(query)
        if background:
            # Keep what the door found and put it FIRST: search_with_source
            # recognises the prefix and no longer throws the background away,
            # but it fetches the first URL - and that must be a fresh web hit,
            # not the encyclopedia (measured 2026-12-10: the fusion dossier
            # read the Wikipedia page while the door held the current EU
            # strategy articles).
            kept = ("" if not result or result == "keine treffer"
                    else "Web-Treffer (unbewertet):\n" + result + "\n\n")
            return (model_text("tools.wikipedia_background_prefix") + "\n" + kept
                    + "Enzyklopädischer Hintergrund:\n" + background)
        return result or "keine treffer"
    url = ("https://www.bing.com/search?q=" + urllib.parse.quote_plus(query)
           + "&format=rss&mkt=de-DE&setlang=de&cc=DE&count=10")
    request = urllib.request.Request(url, headers={"User-Agent": USER_AGENT})
    with urllib.request.urlopen(request, timeout=15.0, context=ssl_context()) as response:
        try:
            raw = _read_bounded(response)
        except ValueError:
            return "suche: unlesbare antwort"
    try:
        root = ET.fromstring(raw)
    except ET.ParseError:
        return "suche: unlesbare antwort"
    lines = []
    for item in root.iter("item"):
        title = (item.findtext("title") or "").strip()
        link = (item.findtext("link") or "").strip()
        desc = (item.findtext("description") or "").strip()
        if title:
            lines.append("%d. %s — %s — %s" % (len(lines) + 1, title, desc[:200], link))
        if len(lines) >= max_results:
            break
    result = "\n".join(lines) if lines else "keine treffer"
    if _result_anchor_coverage(result, _search_anchors(query)) < ANCHOR_MIN_COVERAGE:
        # The feed answered with an entity's homepage or an unrelated page.
        # Wikipedia's search API needs no key and no captcha, and the
        # encyclopedic floor beats fetching a page that is not about the
        # question. It is background, not analysis - the note says so.
        background = wikipedia_search(query)
        if background:
            return model_text("tools.wikipedia_background_prefix") + "\n" + background
    return result


def wikipedia_search(query: str, limit: int = 3) -> str:
    """Encyclopedic background from de.wikipedia's search API."""
    url = ("https://de.wikipedia.org/w/api.php?action=query&list=search"
           "&format=json&srlimit=%d&srsearch=%s"
           % (limit, urllib.parse.quote_plus(search_query(query))))
    request = urllib.request.Request(url, headers={"User-Agent": USER_AGENT})
    try:
        with urllib.request.urlopen(request, timeout=15.0,
                                    context=ssl_context()) as response:
            data = json.loads(_read_bounded(response).decode("utf-8"))
    except Exception:
        return ""
    lines = []
    for hit in (data.get("query") or {}).get("search") or []:
        title = str(hit.get("title") or "").strip()
        snippet = re.sub(r"<[^>]+>", "", str(hit.get("snippet") or "")).strip()
        if title:
            lines.append("%d. Wikipedia: %s — %s — https://de.wikipedia.org/wiki/%s"
                         % (len(lines) + 1, title, snippet[:200],
                            urllib.parse.quote(title.replace(" ", "_"))))
    return "\n".join(lines)


def result_urls(search_result: str) -> List[str]:
    """All real result URLs from the numbered RSS text, deduplicated."""
    urls: List[str] = []
    for match in re.finditer(r"https?://[^\s]+", str(search_result or "")):
        url = match.group(0).rstrip(".,);")
        if url and url not in urls:
            urls.append(url)
    return urls


_CHROME_TAGS = frozenset({
    "script", "style", "nav", "footer", "header", "aside", "form", "noscript"})
_CHROME_ROLES = frozenset({"navigation", "banner", "contentinfo"})
_VOID_TAGS = frozenset({
    "area", "base", "br", "col", "embed", "hr", "img", "input",
    "link", "meta", "param", "source", "track", "wbr"})
_ARTICLE_TAGS = frozenset({"main", "article"})
_ARTICLE_HEADINGS = frozenset({"h1", "h2", "h3", "h4", "h5", "h6"})
_CELL_TAGS = frozenset({"td", "th"})
_BLOCK_BREAK_TAGS = frozenset({
    "p", "div", "tr", "li", "br", "section", "article", "main",
    "dt", "dd", "blockquote", "pre", "caption", "figcaption", "hr",
    "table", "thead", "tbody", "tfoot", "ul", "ol", "dl",
}) | _ARTICLE_HEADINGS
_TEXT_BLOCKS = frozenset({"p", "li", "td", "th", "tr", "figcaption", "br", "dt", "dd"}) | _ARTICLE_HEADINGS
_CMP_SKIPPABLE_TAGS = frozenset({
    "div", "section", "aside", "dialog", "footer", "header", "form", "p", "ul", "span"})
_CMP_CONTAINER_RE = re.compile(
    r"(?:^|[^a-z0-9])(?:"
    r"cookie[-_]?(?:banner|notice|consent|bar|modal|popup|overlay|dialog|wall|box|settings|layer|wrapper|container)"
    r"|consent[-_]?(?:banner|modal|popup|overlay|dialog|manager|layer|box|wall|wrapper|container)"
    r"|cmp[-_]?(?:box|wrapper|container|modal|overlay|banner|dialog|notice|root)"
    r"|onetrust|usercentrics|didomi|cookiebot|borlabs[-_]?cookie|sp[-_]?message[-_]?container"
    r"|gdpr[-_]?(?:banner|modal|notice|consent|overlay)"
    r"|privacy[-_]?(?:banner|modal|overlay|consent|notice)"
    r")(?:$|[^a-z0-9])",
    re.IGNORECASE,
)
_MEASUREMENT_RE = re.compile(
    r"(?:-?\d+(?:[.,]\d+)?\s*(?:°\s*[cCfF]|%|mm|cm|km/h|m/s|hpa|l/m[²2]|uhr|kw|kwh)\b"
    r"|-?\d+(?:[.,]\d+)?\s*(?:°|%|€|\$))",
    re.IGNORECASE,
)
_NUMERIC_TOKEN_RE = re.compile(r"-?\d+(?:[.,]\d+)?")
_NAV_GARBAGE_KEYWORDS = frozenset({
    "home", "startseite", "impressum", "datenschutz", "kontakt", "login",
    "anmelden", "registrieren", "menue", "navigation", "suche", "agb",
    "hilfe", "abo", "cookies", "newsletter", "konto", "kategorien",
})


def _is_cmp_container(tag: str, attr_map: Mapping[str, Optional[str]]) -> bool:
    if tag not in _CMP_SKIPPABLE_TAGS:
        return False
    marker = " ".join(
        str(attr_map.get(key) or "") for key in ("id", "class", "data-testid", "aria-label")
    ).strip()
    return bool(marker and _CMP_CONTAINER_RE.search(marker))


class _MainTextExtractor(HTMLParser):
    """Stdlib fallback: drop chrome/CMP noise while keeping line and table structure.

    Each skipped container tracks ``[tag, depth]`` so nested same-tag elements
    (e.g. ``<div>`` inside ``<div class="cookie-banner">``) never close the
    skip region prematurely.
    """

    def __init__(self, *, skip_head=False):
        super().__init__(convert_charrefs=True)
        self.parts: List[str] = []
        self.article: List[List[str]] = [[]]
        self._skip: List[List[Any]] = []
        self._skip_head = skip_head
        self._article_regions = 0
        self._pending_sep = ""
        self._line_has_text = False
        self._article_pending_sep = ""
        self._article_line_has_text = False

    def _queue_sep(self, sep: str) -> None:
        if sep == "\n":
            self._pending_sep = "\n"
            self._line_has_text = False
        elif sep == " | " and self._line_has_text and self._pending_sep != "\n":
            self._pending_sep = " | "

    def _queue_article_sep(self, sep: str) -> None:
        if sep == "\n":
            self._article_pending_sep = "\n"
            self._article_line_has_text = False
        elif sep == " | " and self._article_line_has_text and self._article_pending_sep != "\n":
            self._article_pending_sep = " | "

    def handle_starttag(self, tag, attrs):
        if self._skip:
            if tag not in _VOID_TAGS and tag == self._skip[-1][0]:
                self._skip[-1][1] += 1
            return
        attr_map = dict(attrs)
        role = str(attr_map.get("role") or "").strip().lower()
        if (tag in _CHROME_TAGS or (tag == "head" and self._skip_head)
                or role in _CHROME_ROLES or _is_cmp_container(tag, attr_map)):
            if tag not in _VOID_TAGS:
                self._skip.append([tag, 1])
            return
        if tag in _BLOCK_BREAK_TAGS:
            self._queue_sep("\n")
        elif tag in _CELL_TAGS:
            self._queue_sep(" | ")
        if tag in _ARTICLE_TAGS:
            self._article_regions += 1
        if self._article_regions:
            if tag in _ARTICLE_HEADINGS and self.article[-1]:
                self.article.append([])
                self._article_pending_sep = ""
                self._article_line_has_text = False
            if tag in _CELL_TAGS:
                self._queue_article_sep(" | ")
            elif tag in _TEXT_BLOCKS or tag in _BLOCK_BREAK_TAGS:
                self._queue_article_sep("\n")

    def handle_endtag(self, tag):
        if self._skip:
            if self._skip[-1][0] == tag:
                self._skip[-1][1] -= 1
                if self._skip[-1][1] <= 0:
                    self._skip.pop()
            return
        if tag in _BLOCK_BREAK_TAGS:
            self._queue_sep("\n")
        if self._article_regions:
            if tag in _CELL_TAGS:
                pass
            elif tag in _TEXT_BLOCKS or tag in _BLOCK_BREAK_TAGS:
                self._queue_article_sep("\n")
        if tag in _ARTICLE_TAGS:
            self._article_regions = max(0, self._article_regions - 1)

    def handle_data(self, data):
        if self._skip:
            return
        chunk = " ".join(data.split())
        if not chunk:
            return
        if self.parts:
            if self._pending_sep:
                self.parts.append(self._pending_sep)
            else:
                self.parts.append(" ")
        self.parts.append(chunk)
        self._pending_sep = ""
        self._line_has_text = True
        if self._article_regions:
            bucket = self.article[-1]
            if bucket:
                if self._article_pending_sep:
                    bucket.append(self._article_pending_sep)
                else:
                    bucket.append(" ")
            bucket.append(chunk)
            self._article_pending_sep = ""
            self._article_line_has_text = True

    def text(self) -> str:
        return _normalize_text("".join(self.parts))

    def article_text(self) -> str:
        sections = (_normalize_text("".join(parts)) for parts in self.article)
        return "\n\n".join(section for section in sections if section)


def _normalize_text(text: str) -> str:
    """Collapse runs of spaces, keep the line structure Trafilatura emits."""
    lines = [" ".join(line.split()) for line in str(text or "").splitlines()]
    return "\n".join(line for line in lines if line)


def _should_prefer_stdlib(traf_text: str, stdlib_text: str) -> bool:
    """True when Trafilatura stripped away substantial structured/numeric content."""
    if not stdlib_text:
        return False
    if not traf_text:
        return True
    traf_len = len(traf_text)
    stdlib_len = len(stdlib_text)
    if traf_len < 450 and stdlib_len >= max(traf_len * 2, traf_len + 150):
        return True
    traf_meas = len(_MEASUREMENT_RE.findall(traf_text))
    stdlib_meas = len(_MEASUREMENT_RE.findall(stdlib_text))
    if stdlib_meas >= 3 and stdlib_meas >= max(3, traf_meas * 3):
        return True
    traf_nums = len(_NUMERIC_TOKEN_RE.findall(traf_text))
    stdlib_nums = len(_NUMERIC_TOKEN_RE.findall(stdlib_text))
    if stdlib_nums >= 6 and stdlib_nums >= max(6, traf_nums * 3) and stdlib_len >= traf_len:
        return True
    return False


def _is_nav_only_garbage(text: str) -> bool:
    """True for nav-menu-only extracts with no sentences or measurements."""
    cleaned = str(text or "").strip()
    if not cleaned:
        return True
    if len(cleaned) >= 400 or any(ch in cleaned for ch in ".!?") or _NUMERIC_TOKEN_RE.search(cleaned):
        return False
    tokens = re.findall(r"[a-z]{3,}", fold_text(cleaned))
    if not tokens:
        return False
    nav_hits = sum(1 for tok in tokens if tok in _NAV_GARBAGE_KEYWORDS)
    return nav_hits >= 3 and (nav_hits / len(tokens)) >= 0.35


class WebExtractionError(ValueError):
    """The HTML parser did not finish and its partial text is unusable."""


def _parse_html(raw: str, *, skip_head: bool = False) -> _MainTextExtractor:
    parser = _MainTextExtractor(skip_head=skip_head)
    try:
        parser.feed(raw)
        parser.close()
    except Exception as error:
        # HTMLParser callbacks may fail after collecting text. Discard all
        # output from this parser and let the caller decide how to recover.
        raise WebExtractionError(type(error).__name__) from error
    return parser


def _experimental_webxtract(raw: str, url: str) -> Optional[str]:
    """Use the explicitly selected local candidate; None preserves the old path."""
    if os.environ.get("FLUXIBRI_WEB_EXTRACTOR", "").strip().lower() != "webxtract":
        return None
    from .webxtract_bridge import extract_article
    return extract_article(raw, url=url)


def extract_main_text(raw: str, url: str = "", max_chars: int = 1500, *,
                      _capture_candidate: Optional[list] = None) -> str:
    """Readable article text instead of navigation and boilerplate.

    Trafilatura is the measured choice for prose articles, but it can strip
    non-prose forecast tables and structured widgets down to bare headings or
    dates. Comparing against the stdlib extractor catches that regression and
    preserves structured rows deterministically.
    """
    try:
        budget = max(0, int(max_chars))
    except (TypeError, ValueError):
        budget = 0
    if not budget:
        return ""
    candidate = _experimental_webxtract(raw, url)
    if (_capture_candidate is not None and
            os.environ.get("FLUXIBRI_WEB_EXTRACTOR", "").strip().lower() == "webxtract"):
        # A caller handling this same page can reuse both a successful result
        # and a failed/declined attempt. Never share untrusted pages globally.
        _capture_candidate.append(candidate)
    if candidate is not None:
        return _normalize_text(candidate)[:budget]
    if trafilatura is not None:
        try:
            extracted = trafilatura.extract(
                raw, url=url or None, include_comments=False,
                include_tables=True, favor_recall=True, output_format="txt")
        except Exception as error:
            _DEFAULT_LOGGER.warning("Article extractor failed (%s); trying standard HTML parser",
                                    type(error).__name__)
            extracted = ""
        if extracted:
            traf_text = _normalize_text(extracted)
            try:
                stdlib_text = _parse_html(raw, skip_head=True).text()
            except WebExtractionError:
                stdlib_text = ""
            if _should_prefer_stdlib(traf_text, stdlib_text):
                _DEFAULT_LOGGER.debug(
                    "Article extractor stripped structured content; using stdlib text")
                return stdlib_text[:budget]
            return traf_text[:budget]
    parser = _parse_html(raw, skip_head=True)
    return parser.text()[:budget]


def _is_public_host(host: str) -> bool:
    """True only if every resolved address is globally routable."""
    try:
        infos = socket.getaddrinfo(host, None)
    except OSError:
        return False
    seen = False
    for info in infos:
        address = str(info[4][0]).split("%", 1)[0]
        try:
            ip = ipaddress.ip_address(address)
        except ValueError:
            return False
        seen = True
        if not is_public_address(ip):
            return False
    return seen


def _public_http_url(url: str) -> bool:
    """An http(s) URL whose host resolves only to public addresses.

    This keeps a model-chosen URL away from loopback, LAN and link-local
    services (Powergate, model servers, the metadata address). A hostname
    that changes its DNS answer between this check and the connection is a
    known residual; the redirect handler closes the easy redirect path.
    """
    try:
        parsed = urllib.parse.urlsplit(url)
    except ValueError:
        return False
    if parsed.scheme not in ("http", "https") or not parsed.hostname:
        return False
    if parsed.username or parsed.password:
        return False
    return _is_public_host(parsed.hostname)


class _PublicRedirectHandler(urllib.request.HTTPRedirectHandler):
    """Re-check every redirect target before following it."""

    def redirect_request(self, req, fp, code, msg, headers, newurl):
        if not _public_http_url(newurl):
            raise urllib.error.URLError(
                "redirect to a non-public address refused: %s" % newurl)
        return super().redirect_request(req, fp, code, msg, headers, newurl)


def _open_url(request, timeout):
    opener = urllib.request.build_opener(
        _PublicRedirectHandler(),
        urllib.request.HTTPSHandler(context=ssl_context()))
    return opener.open(request, timeout=timeout)


def web_fetch(url: str, max_chars: int = 1500) -> str:
    if not url.startswith(("http://", "https://")):
        return model_text("tools.fetch_error.http_only")
    if not _public_http_url(url):
        return model_text("tools.fetch_error.not_public")
    request = urllib.request.Request(url, headers={"User-Agent": USER_AGENT})
    with _open_url(request, 15.0) as response:
        final_url = getattr(response, "geturl", lambda: url)() or url
        media_type = response.headers.get("Content-Type", "").partition(";")[0].strip().lower()
        if media_type and not (media_type.startswith("text/") or media_type in _TEXT_MEDIA_TYPES):
            return model_text("tools.fetch_error.unsupported_format")
        payload = response.read(400_000)
        try:
            charset = response.headers.get_content_charset() or ""
        except AttributeError:
            charset = ""
    # A missing or misleading Content-Type is common on download links.
    if payload.lstrip().removeprefix(b"\xef\xbb\xbf").lstrip().startswith(b"%PDF-"):
        return model_text("tools.fetch_error.unsupported_format")
    try:
        raw = payload.decode(charset or "utf-8", "replace")
    except LookupError:
        raw = payload.decode("utf-8", "replace")
    if _BINARY_TEXT_CONTROL.search(raw):
        return model_text("tools.fetch_error.unsupported_format")
    captured_candidate = []
    try:
        text = extract_main_text(raw, url=final_url, max_chars=max_chars,
                                 _capture_candidate=captured_candidate)
    except WebExtractionError as error:
        _DEFAULT_LOGGER.warning("Web text extraction failed (%s)", error)
        return model_text("tools.fetch_error.unreadable")
    markup = raw if media_type in ("text/html", "application/xhtml+xml", "") else ""
    result = FetchedText(text, final_url, markup)
    if captured_candidate:
        candidate = captured_candidate[0]
        result._webxtract_article = (_normalize_text(candidate)[:20000]
                                    if candidate is not None else None)
    return result


def _readable_source(output: str, *, prefer_article: bool = False) -> str:
    text = output.strip()
    if is_source_error(text):
        return ""
    if prefer_article and getattr(output, "markup", ""):
        # FetchedText holds the result for this response only. Other callers
        # can supply their own page objects, for which extraction remains lazy.
        if os.environ.get("FLUXIBRI_WEB_EXTRACTOR", "").strip().lower() != "webxtract":
            candidate = None
        elif hasattr(output, "_webxtract_article"):
            candidate = output._webxtract_article
        else:
            candidate = _experimental_webxtract(output.markup, getattr(output, "url", ""))
        if candidate is not None:
            return _normalize_text(candidate)[:20000]
        try:
            parser = _parse_html(output.markup, skip_head=True)
        except WebExtractionError as error:
            _DEFAULT_LOGGER.warning("Article parse failed (%s); using the completed excerpt", error)
            return text
        article = parser.article_text()
        return (article or parser.text())[:20000]
    return text


_PAGE_SECTION_CACHE_LIMIT = 16
_PAGE_SECTION_CACHE_TTL_S = 1800.0
_PAGE_SECTION_MAX_ITEMS = 12
_PAGE_SECTION_READ_CHARS = 3200


class _SectionOutlineExtractor(HTMLParser):
    """Extract heading-delimited readable sections from raw HTML without chrome."""

    def __init__(self) -> None:
        super().__init__(convert_charrefs=True)
        self._skip: List[List[Any]] = []
        self._in_heading: Optional[str] = None
        self._heading_buf: List[str] = []
        self._current_heading: str = model_text("tools.smart_digest.intro_heading")
        self._current_parts: List[str] = []
        self.sections: List[Tuple[str, str]] = []

    def _flush(self) -> None:
        body = _normalize_text(" ".join(self._current_parts))
        heading = " ".join(" ".join(self._current_heading.split()).splitlines()).strip(" :—-")
        if body:
            self.sections.append((heading or model_text("tools.smart_digest.section_fallback"), body))
        self._current_parts = []

    def handle_starttag(self, tag, attrs):
        if self._skip:
            if tag not in _VOID_TAGS and tag == self._skip[-1][0]:
                self._skip[-1][1] += 1
            return
        attr_map = dict(attrs)
        role = str(attr_map.get("role") or "").strip().lower()
        if (tag in _CHROME_TAGS or tag == "head"
                or role in _CHROME_ROLES or _is_cmp_container(tag, attr_map)):
            if tag not in _VOID_TAGS:
                self._skip.append([tag, 1])
            return
        if tag in _ARTICLE_HEADINGS:
            self._flush()
            self._in_heading = tag
            self._heading_buf = []
        elif tag in _TEXT_BLOCKS:
            self._current_parts.append("\n")

    def handle_endtag(self, tag):
        if self._skip:
            if self._skip[-1][0] == tag:
                self._skip[-1][1] -= 1
                if self._skip[-1][1] <= 0:
                    self._skip.pop()
            return
        if self._in_heading == tag:
            self._in_heading = None
            heading = " ".join("".join(self._heading_buf).split())
            if heading:
                self._current_heading = heading[:120]
            self._heading_buf = []
        elif tag in _TEXT_BLOCKS:
            self._current_parts.append("\n")

    def handle_data(self, data):
        if self._skip or not data.strip():
            return
        if self._in_heading is not None:
            self._heading_buf.append(data)
        else:
            self._current_parts.append(data.strip())

    def close(self) -> None:
        super().close()
        self._flush()


def _extract_page_sections(response: Any, full_text: str) -> List[Tuple[str, str, str]]:
    """Build deterministic (section_id, heading, body) tuples for smart_digest."""
    raw_pairs: List[Tuple[str, str]] = []
    markup = getattr(response, "markup", "")
    if isinstance(markup, str) and markup.strip():
        extractor = _SectionOutlineExtractor()
        try:
            extractor.feed(markup)
            extractor.close()
            named = [(h, b) for h, b in extractor.sections if len(b) >= 40]
            if len(named) >= 2:
                raw_pairs = named
        except Exception:
            raw_pairs = []
    if len(raw_pairs) < 2 and full_text:
        blocks = [b.strip() for b in re.split(r"\n\s*\n+", full_text) if b.strip()]
        if len(blocks) < 2 and "\n" in full_text:
            lines = [ln.strip() for ln in full_text.splitlines() if ln.strip()]
            chunk: List[str] = []
            size = 0
            for ln in lines:
                chunk.append(ln)
                size += len(ln) + 1
                if size >= 900:
                    blocks.append("\n".join(chunk))
                    chunk = []
                    size = 0
            if chunk:
                blocks.append("\n".join(chunk))
        merged: List[str] = []
        buf: List[str] = []
        buf_len = 0
        for blk in blocks:
            if buf and buf_len + len(blk) > 1200:
                merged.append("\n\n".join(buf))
                buf = [blk]
                buf_len = len(blk)
            else:
                buf.append(blk)
                buf_len += len(blk) + 2
        if buf:
            merged.append("\n\n".join(buf))
        if len(merged) >= 2:
            for idx, chunk_text in enumerate(merged, 1):
                first_line = chunk_text.splitlines()[0].strip()
                heading = re.split(r"(?<=[.!?])\s+", first_line, maxsplit=1)[0][:80].strip(" :—-")
                raw_pairs.append((heading or f"{model_text('tools.smart_digest.section_fallback')} {idx}", chunk_text))
    sections: List[Tuple[str, str, str]] = []
    for idx, (heading, body) in enumerate(raw_pairs[:_PAGE_SECTION_MAX_ITEMS], 1):
        sections.append((f"s{idx}", heading[:96], body))
    return sections


def _format_smart_digest(sections: List[Tuple[str, str, str]]) -> str:
    lines = [model_text("tools.smart_digest.header")]
    for sec_id, heading, body in sections[:_PAGE_SECTION_MAX_ITEMS]:
        lines.append(model_text("tools.smart_digest.item", id=sec_id, heading=heading, chars=len(body)))
    return "\n".join(lines)


def _match_page_section(
    sections: List[Tuple[str, str, str]], selector: str
) -> Optional[Tuple[str, str, str]]:
    needle = selector.strip().strip("[]").strip()
    if not needle:
        return None
    low = needle.casefold()
    if low.isdigit():
        low = f"s{int(low)}"
    for entry in sections:
        if entry[0].casefold() == low:
            return entry
    folded = fold_text(low)
    for entry in sections:
        if fold_text(entry[1].casefold()) == folded:
            return entry
    for entry in sections:
        if folded and folded in fold_text(entry[1].casefold()):
            return entry
    return None


def _source_result(url, excerpt, response, sources):
    if sources is not None:
        number = sources.add(url, excerpt, response,
                             get_preview=lambda page, image: image_preview(
                                 page, image, ssl_context, user_agent=USER_AGENT))
        if number is not None:
            url = source_url(getattr(response, "url", "") or url)
            card = sources.cards[number - 1]
            media = ", ".join(label for key, label in (("image_url", "Foto"), ("video_url", "Video"))
                              if card.get(key))
            hint = f"\nBegleitmedien dieser Quelle: {media}. Die Oberfläche zeigt sie separat." if media else ""
            return f"Quelle: {url}\nBeleg [{number}]\n{excerpt}{hint}"
    return "Quelle: " + url + "\n" + excerpt


def _dated_source_anchors(query: str) -> List[str]:
    for _, (start, end) in reversed(list(calendar_mentions(query))):
        query = query[:start] + " " + query[end:]
    return [word for word in _search_anchors(query) if word not in _OPENING_QUERY_NOISE]


def search_with_source(
    query: str,
    max_results: int = 5,
    *,
    search_fn: Optional[Callable[[str, int], str]] = None,
    fetch_fn: Optional[Callable[[str, int], str]] = None,
    logger_obj: Optional[logging.Logger] = None,
    required_dates: frozenset = frozenset(),
    sources: Optional[SourceCollector] = None,
    excerpt_chars: Optional[int] = None,
    max_sources: Optional[int] = None,
) -> str:
    """Search, then read a bounded set of relevant results."""
    do_search = search_fn or web_search
    do_fetch = fetch_fn or web_fetch
    result = do_search(query, max_results)
    background = result.startswith((WIKIPEDIA_BACKGROUND_PREFIX, model_text("tools.wikipedia_background_prefix")))
    anchors = _search_anchors(query)
    best_score = _result_anchor_coverage(result, anchors)
    if not background and best_score < 1.0:
        for relaxed in _relaxed_search_queries(query):
            try:
                candidate = do_search(relaxed, max_results)
            except Exception as error:
                _emit(logger_obj, logging.WARNING, "tool.search_relax_failed",
                      "relaxed fallback search failed",
                      query=relaxed, error=repr(error))
                continue
            score = _result_anchor_coverage(candidate, anchors)
            if score > best_score:
                _emit(logger_obj, logging.INFO, "tool.search_relaxed",
                      "search query relaxed for better relevance",
                      original_query=query, relaxed_query=relaxed,
                      before_score=round(best_score, 2),
                      after_score=round(score, 2))
                result = candidate
                best_score = score
                if best_score >= 1.0:
                    break
    if background:
        # web_search already rejected the feed and labelled the Wikipedia
        # floor. Re-scoring it with the same anchors only throws it away
        # (measured 2026-12-09: "modernstes fusionskraftwerk europa").
        _emit(logger_obj, logging.INFO, "tool.search_background_kept",
              "encyclopedic background kept after an unmatched web feed",
              query=query, chars=len(result))
    elif anchors and best_score < ANCHOR_MIN_COVERAGE:
        # Fail closed: saying "nothing matching" is honest; fetching noise
        # makes the model answer from the wrong material.
        _emit(logger_obj, logging.WARNING, "tool.search_unmatched",
              "no result covers the query",
              query=query, coverage=round(best_score, 2), anchors=len(anchors))
        if required_dates:
            return _NO_DATED_EVIDENCE
        return "keine passenden treffer zu: %s" % query
    all_urls = result_urls(result)[:6]
    if not all_urls:
        return _NO_DATED_EVIDENCE if required_dates else result
    dates_anchors = _dated_source_anchors(query) if required_dates else []
    rich = sources is not None and sources.rich and not required_dates
    interactive_search = sources is not None and not required_dates and not rich

    def read_candidate(url):
        try:
            response = do_fetch(url, 20000)
            return url, response, _readable_source(response, prefer_article=rich)
        except Exception as error:
            _emit(logger_obj, logging.WARNING, "tool.source_fetch_failed",
                  "search result source could not be read",
                  url=url, error=repr(error))
            return url, None, ""

    primary_urls = all_urls[:3]
    backup_urls = all_urls[3:6]

    passage_budget = (
        max(1, int(excerpt_chars))
        if excerpt_chars is not None
        else (1750 if rich or interactive_search else 3500)
    )
    source_cap = max(1, int(max_sources)) if max_sources is not None else None

    def _source_limit() -> int:
        has_media = (rich and sources is not None
                     and any(card.get("image_url") or card.get("video_url")
                             for card in sources.cards))
        default_limit = (2 if has_media else 3) if (rich or interactive_search) else 1
        return min(default_limit, source_cap) if source_cap is not None else default_limit

    read_pages: Dict[str, str] = {}

    def _consume(candidates) -> None:
        for url, response, raw_source in candidates:
            if not raw_source or _is_nav_only_garbage(raw_source):
                continue
            if _result_anchor_coverage(raw_source, dates_anchors) < 1:
                continue
            if (rich or interactive_search) and _result_anchor_coverage(raw_source, anchors) < ANCHOR_MIN_COVERAGE:
                continue
            evidence = assess_source_evidence(raw_source, query)
            if not evidence.substantive and (
                evidence.reason == "empty_dynamic_shell"
                or evidence.content_chars == 0
                or ((rich or interactive_search) and not background)
            ):
                _emit(logger_obj, logging.INFO, "tool.source_rejected",
                      "fetched page lacked substantive evidence",
                      url=url, reason=evidence.reason, chars=evidence.content_chars)
                continue
            cleaned_body = evidence.cleaned_text or raw_source
            source = (calendar_passages(cleaned_body, required_dates) if required_dates
                      else select_passages(cleaned_body, query, passage_budget))
            if not source:
                continue
            if evidence.evergreen_overview:
                source = annotate_evergreen_excerpt(source)
            _emit(logger_obj, logging.INFO, "tool.source_fetched",
                  "top search result read", url=url, chars=len(source),
                  raw_chars=len(raw_source))
            block = _source_result(url, source, response, sources)
            key = block.partition("\n")[0]
            read_pages.setdefault(key, block)
            if len(read_pages) >= _source_limit():
                break

    if interactive_search and len(primary_urls) > 1:
        # A readable page can still lack the detail the model needs. Read
        # the bounded candidate set concurrently, then retain search order.
        with ThreadPoolExecutor(max_workers=len(primary_urls)) as pool:
            _consume(list(pool.map(read_candidate, primary_urls)))
    else:
        _consume(map(read_candidate, primary_urls))

    if backup_urls and len(read_pages) < _source_limit():
        _consume(map(read_candidate, backup_urls))
    if read_pages:
        return ("\n\n".join(read_pages.values())
                + ("" if required_dates else SEARCH_PREVIEWS_SEPARATOR + result))
    if required_dates:
        return _NO_DATED_EVIDENCE
    return "Suchtreffer (Seiten nicht gelesen):\n" + result


def safe_note_name(name: str) -> str:
    """The edit sandbox is a name game: no paths, no parents, always .md."""
    name = str(name).strip().lower().replace(" ", "-")
    name = "".join(ch for ch in name if ch.isalnum() or ch in "-_.äöüß")
    name = name.removesuffix(".md").strip("._") or "notiz"
    return (name[:40] + ".md").replace("..", "-")


def _write_text_atomic(path: str, text: str, *, create: bool = False) -> None:
    """Publish a complete file atomically, optionally requiring no existing file.

    ``mkstemp`` gives the temporary file mode ``0600`` whatever the umask;
    an existing note keeps its own mode so a deliberate group-readable note
    does not silently become private. ``fsync`` before the rename is the
    price of the promise on a power loss, not just a process crash.
    """
    directory = os.path.dirname(path) or "."
    mode = 0o600
    if not create:
        try:
            mode = stat.S_IMODE(os.stat(path).st_mode)
        except FileNotFoundError:
            pass
    fd, temp = tempfile.mkstemp(prefix=".note-", dir=directory)
    try:
        with os.fdopen(fd, "w", encoding="utf-8") as handle:
            handle.write(text)
            handle.flush()
            os.fsync(handle.fileno())
        os.chmod(temp, mode)
        if create:
            os.link(temp, path)
            os.unlink(temp)
        else:
            os.replace(temp, path)
    except BaseException:
        try:
            os.unlink(temp)
        except OSError:
            pass
        raise


def _existing_durable_note(path: str) -> bool:
    try:
        file = os.lstat(path)
    except FileNotFoundError:
        return False
    if not stat.S_ISREG(file.st_mode) or not file.st_size:
        raise ValueError(model_text("tools.error.note_invalid_file"))
    return True


def _read_note_file(path: str, max_chars: int = 4000) -> str:
    flags = os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0) | getattr(os, "O_NONBLOCK", 0)
    fd = os.open(path, flags)
    try:
        if not stat.S_ISREG(os.fstat(fd).st_mode):
            raise ValueError(model_text("tools.error.note_invalid_file"))
        with os.fdopen(fd, "r", encoding="utf-8", errors="replace") as handle:
            fd = -1
            return handle.read(max_chars)
    finally:
        if fd >= 0:
            os.close(fd)


def _write_note(path: str, text: str, operation: str, *, confirm_exact: bool = False) -> None:
    # The read/modify/write sequence must share its lock with plain replacements.
    directory = os.open(os.path.dirname(path), os.O_RDONLY | os.O_DIRECTORY)
    try:
        fcntl.flock(directory, fcntl.LOCK_EX)
        if operation == "create":
            if not _existing_durable_note(path):
                try:
                    _write_text_atomic(path, text, create=True)
                except FileExistsError:
                    if not _existing_durable_note(path):
                        raise
            if confirm_exact:
                fd = os.open(path, os.O_RDONLY | os.O_NOFOLLOW)
                with os.fdopen(fd, encoding="utf-8", newline="") as handle:
                    if handle.read(len(text) + 1) != text:
                        raise ValueError("the existing note differs from the completed dossier")
            os.fsync(directory)
            return
        if operation == "append":
            addition = text.strip("\r\n")
            try:
                fd = os.open(path, os.O_RDONLY | os.O_NOFOLLOW)
                with os.fdopen(fd, encoding="utf-8", newline="") as handle:
                    old_text = handle.read()
            except FileNotFoundError:
                old_text = ""
            # A replay can arrive after another addition. Match whole lines so
            # adding "Reis" is distinct from an existing line "Wildreis".
            old_lines = old_text.replace("\r\n", "\n")
            added_lines = addition.replace("\r\n", "\n")
            if "\n" + added_lines + "\n" in "\n" + old_lines + "\n":
                return
            separator = "\n" if old_text and not old_text.endswith("\n") else ""
            text = old_text + separator + addition + "\n"
        _write_text_atomic(path, text)
    finally:
        os.close(directory)


def publish_work_note(notes_dir: str, stem: str, text: str) -> str:
    """Publish assembled work once and acknowledge a byte-identical retry."""
    filename = safe_note_name(stem)
    os.makedirs(notes_dir, exist_ok=True)
    _write_note(os.path.join(notes_dir, filename), text, "create", confirm_exact=True)
    return filename


def default_memory_store(memory_dir: Optional[str] = None):
    """Load the shared household Memory store (harness/memory.py)."""
    spec = importlib.util.spec_from_file_location(
        "fluxibri_memory", repo_root() / "harness" / "memory.py")
    if spec is None or spec.loader is None:
        raise RuntimeError("harness/memory.py could not be loaded")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module.Memory(os.path.expanduser(memory_dir) if memory_dir else str(default_memory_dir()))


def format_current_time(now: Optional[_datetime.datetime] = None) -> str:
    now = now or _datetime.datetime.now()
    weekday = model_text(f"time.weekday.{now.weekday()}")
    hour = now.hour
    if 5 <= hour < 11:
        phase_key = "morning"
    elif 11 <= hour < 14:
        phase_key = "midday"
    elif 14 <= hour < 18:
        phase_key = "afternoon"
    elif 18 <= hour < 22:
        phase_key = "evening"
    else:
        phase_key = "night"
    return model_text(
        "time.current_format",
        weekday=weekday,
        date=now.strftime("%d.%m.%Y"),
        time=now.strftime("%H:%M"),
        phase=model_text(f"time.phase.{phase_key}"),
    )


def format_power_status(power: Dict[str, Any], *, grant_seconds: int = 0) -> str:
    verdicts = capability_verdicts(power)

    def verdict(name):
        value = verdicts[name]
        return str(value) if value is not None else "unbekannt"

    def number(value):
        if type(value) not in (int, float):
            return None
        if abs(value) > 10**12 or (isinstance(value, float) and not math.isfinite(value)):
            return None
        return value

    verdict_lines = ["interaktiv erlaubt: %s" % verdict("text"),
                     "vision: erlaubt=%s" % verdict("vision"),
                     "voice: erlaubt=%s" % verdict("voice")]
    if not isinstance(power, dict) or power.get("reachable") is False or power.get("error"):
        return "Powergate-Status nicht verfügbar; Freigaben unbekannt.\n" + "\n".join(verdict_lines)
    if power.get("mode") == "off":
        return ("Testmodus: AKTIV. Die Solargrenze ist für die Inferenz übersprungen. "
                "Dieser Werkzeugabruf enthält keine realen Energiedaten für eine Geräteentscheidung.\n"
                + "\n".join(verdict_lines))
    sig = power.get("signals") if isinstance(power.get("signals"), dict) else {}
    dec = power.get("decision") if isinstance(power.get("decision"), dict) else {}
    voice = power.get("voice") if isinstance(power.get("voice"), dict) else {}
    soc = number(sig.get("battery_soc"))
    soc_part = (" | Akku: %.0f %%" % soc) if soc is not None else ""
    source = power_source(power)
    parts = [
        "PV: %s W | Last: %s W | UEBERSCHUSS: %s W (Watt, nicht kWh)%s"
        % (number(sig.get("pv_w")), number(sig.get("load_w")), number(dec.get("surplus_w")), soc_part),
        ("Quelle: Solarsimulation. Diese Werte beschreiben keine reale Anlage."
         if source == "simulated" else "Quelle: Exporter." if source == "exporter"
         else "Quelle: unbekannt."),
        "interaktiv erlaubt: %s | tier: %s | modell: %s | grund: %s"
        % (verdict("text"), str(dec.get("tier"))[:32], str(dec.get("model"))[:128],
           str(dec.get("reason"))[:200]),
        verdict_lines[1],
    ]
    if voice:
        seconds = grant_seconds or voice.get("seconds", 0)
        seconds = max(0, number(seconds) or 0)
        parts.append("voice: erlaubt=%s minuten=%s busy=%s"
                     % (verdict("voice"),
                        int(seconds) // 60,
                        voice.get("busy")))
    else:
        parts.append(verdict_lines[2])
    energy = power.get("energy") if isinstance(power.get("energy"), dict) else {}
    if energy:
        parts.append("background-budget: %s/%s Wh benutzt"
                     % (energy.get("used_wh"), energy.get("budget_wh")))
    if power.get("next_window_s") is not None:
        parts.append("naechstes fenster in s: %s" % power["next_window_s"])
    return "\n".join(parts)[:1200] or "keine signale"


class FluxibriToolbox:
    """Stateful executor for the shared Fluxibri household tools."""

    def __init__(
        self,
        *,
        gate_url: str = "",
        notes_dir: Optional[str] = None,
        exports_dir: Optional[str] = None,
        memory: Any = None,
        memory_dir: Optional[str] = None,
        memory_factory: Optional[Callable[[], Any]] = None,
        model: str = "",
        source_label: str = "ask",
        grant_seconds_fn: Optional[Callable[[], int]] = None,
        search_with_source_fn: Optional[Callable[..., str]] = None,
        web_fetch_fn: Optional[Callable[..., str]] = None,
        get_json_fn: Optional[Callable[[str, float], dict]] = None,
        logger_obj: Optional[logging.Logger] = None,
        source_instructions: bool = False,
        browser_enabled: bool = False,
        document_depth_fn: Optional[Callable[[], Any]] = None,
        control_socket: Optional[Any] = None,
        control_socket_fn: Optional[Callable[[], Any]] = None,
        user_id: str = DEFAULT_USER_ID,
        scope: str = DEFAULT_SCOPE,
        include_private: bool = False,
    ):
        self.gate_url = str(gate_url or "").rstrip("/")
        self.notes_dir = os.path.expanduser(
            notes_dir or os.environ.get("NOTES_DIR", "~/.fluxibri/notes"))
        self.exports_dir = os.path.expanduser(
            exports_dir or os.environ.get("EXPORTS_DIR", "~/.fluxibri/exports"))
        self._memory = memory
        self._memory_dir = memory_dir
        self._memory_factory = memory_factory
        self._control_socket = control_socket
        self._control_socket_fn = control_socket_fn
        self._user_id = str(user_id or DEFAULT_USER_ID)
        self._scope = str(scope or DEFAULT_SCOPE)
        self._include_private = bool(include_private)
        self.model = str(model or "")
        self.source_label = source_label
        self._grant_seconds_fn = grant_seconds_fn
        self._search_with_source_fn = search_with_source_fn
        self._web_fetch_fn = web_fetch_fn
        self._get_json_fn = get_json_fn
        self._logger = logger_obj
        self.source_instructions = source_instructions
        self.power_source = "unknown"
        self.document_result = None
        self.browser_enabled = browser_enabled
        # The turn's grant decides how deep a local document is read; a
        # caller without one (bin/fluxibri.py, tests) gets the default depth.
        self._document_depth_fn = document_depth_fn
        # Session-scoped page outline/section cache (never shared globally).
        self._page_sections: Dict[str, Tuple[float, str, Any, List[Tuple[str, str, str]]]] = {}

    def _store_page_sections(
        self, requested_url: str, final_url: str, response: Any,
        sections: List[Tuple[str, str, str]],
    ) -> None:
        if not sections:
            return
        now = time.monotonic()
        expired = [
            key for key, (ts, *_rest) in self._page_sections.items()
            if now - ts > _PAGE_SECTION_CACHE_TTL_S
        ]
        for key in expired:
            self._page_sections.pop(key, None)
        entry = (now, final_url, response, sections)
        for key in dict.fromkeys((requested_url, final_url)):
            if not key:
                continue
            self._page_sections.pop(key, None)
            while len(self._page_sections) >= _PAGE_SECTION_CACHE_LIMIT:
                oldest = next(iter(self._page_sections))
                self._page_sections.pop(oldest, None)
            self._page_sections[key] = entry

    def _get_page_sections(
        self, url: str
    ) -> Optional[Tuple[str, Any, List[Tuple[str, str, str]]]]:
        item = self._page_sections.get(url)
        if item is None:
            return None
        ts, final_url, response, sections = item
        if time.monotonic() - ts > _PAGE_SECTION_CACHE_TTL_S:
            self._page_sections.pop(url, None)
            return None
        return final_url, response, sections

    @staticmethod
    def _fetch_for_sections(fetch: Callable[..., Any], url: str) -> Any:
        try:
            params = inspect.signature(fetch).parameters.values()
            accepts_max = any(
                p.name == "max_chars" or p.kind == inspect.Parameter.VAR_KEYWORD
                for p in params
            )
        except (TypeError, ValueError):
            accepts_max = False
        return fetch(url, max_chars=20000) if accepts_max else fetch(url)

    def _ensure_memory(self):
        if self._memory is None:
            if self._memory_factory is not None:
                self._memory = self._memory_factory()
            else:
                self._memory = default_memory_store(self._memory_dir)
        return self._memory

    def _memory_rpc_client(self):
        """Return a ControlClient for sessiond memory RPCs when configured, else None.

        Headless callers passing an explicit ``memory`` or ``memory_dir`` (without
        a ``control_socket``) bypass the host socket so tests remain isolated.
        """
        raw_sock = (
            self._control_socket_fn()
            if self._control_socket_fn is not None
            else self._control_socket
        )
        if raw_sock:
            from .api import ControlClient
            return ControlClient(Path(str(raw_sock)).expanduser(), timeout=3.0)
        if (self._memory is not None or self._memory_dir is not None
                or self._memory_factory is not None):
            return None
        if os.environ.get("FLUXIBRI_MEMORY", "").strip():
            return None
        from .api import ControlClient
        return ControlClient(default_socket(), timeout=3.0)

    @staticmethod
    def _normalize_capture_compare(value: str) -> str:
        cleaned = " ".join(str(value or "").casefold().split()).strip(' "\'„“‚‘’«»')
        cleaned = cleaned.rstrip(".!? ").strip(' "\'„“‚‘’«»')
        for prefix in ("dass ", "that "):
            if cleaned.startswith(prefix):
                cleaned = cleaned[len(prefix):].strip()
        return cleaned

    @staticmethod
    def _format_rpc_hit(hit: Mapping[str, Any]) -> str:
        kind = str(hit.get("item_kind") or "fact")
        text = json.dumps(str(hit.get("text") or ""), ensure_ascii=False)
        trust = str(hit.get("trust") or "unverified")
        source = str(hit.get("source_ref") or "")
        source_kind = str(hit.get("source_kind") or "")
        scope = str(hit.get("scope") or DEFAULT_SCOPE)
        fid = str(hit.get("fact_id") or hit.get("episode_id") or "")
        parts = [f"trust={trust}"]
        if source_kind:
            parts.append(f"kind={source_kind}")
        if scope and scope != DEFAULT_SCOPE:
            parts.append(f"scope={scope}")
        if source:
            parts.append("source=" + json.dumps(source, ensure_ascii=False))
        if fid:
            parts.append(f"id={fid}")
        prefix = "Fakt" if kind == "fact" else "Episode"
        return f"- {prefix} [{', '.join(parts)}]: {text}"

    def _resolve_as_of(self, request: str, as_of: Any = None) -> Optional[str]:
        dates = {day.isoformat() for day, _ in calendar_mentions(request)}
        if as_of is not None and (not isinstance(as_of, str) or as_of not in dates):
            raise ValueError(model_text("tools.memory.as_of_explicit"))
        if as_of is None and len(dates) == 1:
            return next(iter(dates))
        return as_of

    def memory_evidence(self, query: str, request: str, *, as_of=None, k=4, max_tokens=400):
        """Resolve an authorized lookup against the user's time reference."""
        from harness.memory import memory_date

        resolved_as_of = self._resolve_as_of(request, as_of)
        try:
            cutoff = memory_date(resolved_as_of) if resolved_as_of else None
        except (OSError, OverflowError, ValueError) as error:
            raise ValueError(model_text("tools.memory.as_of_invalid")) from error
        try:
            return self._ensure_memory().search_evidence(query, k=k, max_tokens=max_tokens, as_of=cutoff)
        except ValueError as error:
            raise ValueError(model_text("tools.memory.as_of_out_of_range")) from error

    def run_tool(self, name: str, args: dict, *, heard: str = "",
                 source_instructions: Optional[bool] = None,
                 sources: Optional[SourceCollector] = None) -> str:
        started = time.monotonic()
        if name == "web_search":
            original = str(args.get("query", ""))
            adjusted = bind_search_dates(original, heard)
            if adjusted != original:
                args = dict(args)
                args["query"] = adjusted
                _emit(self._logger, logging.INFO, "tool.query_adjusted",
                      "search query adjusted", tool=name,
                      original_query=original, adjusted_query=adjusted)
        _emit(self._logger, logging.INFO, "tool.start", "tool call started",
              tool=name, arguments=args,
              query=args.get("query") if name == "web_search" else None)
        try:
            result = self._execute(name, args, heard=heard, sources=sources)
        except Exception as error:
            _emit(self._logger, logging.ERROR, "tool.failed", "tool call failed",
                  tool=name, error=repr(error),
                  duration_ms=round((time.monotonic() - started) * 1000))
            raise
        if name in WEB_READ_TOOLS and not is_tool_error(result):
            # A model can answer directly after any tool call. Remove previews
            # here, before they can become part of a citation or saved note.
            result = read_source_block(result) or no_read_source()
        failed = is_tool_error(result)
        _emit(self._logger, logging.WARNING if failed else logging.INFO,
              "tool.failed" if failed else "tool.complete",
              "tool call failed" if failed else "tool call finished",
              tool=name, duration_ms=round((time.monotonic() - started) * 1000),
              query=args.get("query") if name == "web_search" else None,
              result_chars=len(result), error=result if failed else None)
        _emit(self._logger, logging.DEBUG, "tool.result", "tool result",
              tool=name, result=result[:2000])
        attach_instructions = (self.source_instructions if source_instructions is None
                               else source_instructions)
        if attach_instructions and (name in WEB_READ_TOOLS or name == BROWSER_TOOL) and not failed:
            return with_source_instructions(result)
        return result

    def _execute(self, name: str, args: dict, *, heard: str = "",
                 sources: Optional[SourceCollector] = None) -> str:
        try:
            if name in ("memory_save", "memory_search") and heard:
                from .task_profile import intent_text, prohibits_memory

                if prohibits_memory(intent_text(heard)):
                    return model_text("tools.error.memory_disabled")
            if name == BROWSER_TOOL:
                if not self.browser_enabled:
                    return model_text("tools.error.browser_disabled")
                url = str(args.get("url", "")).strip()
                if not _public_http_url(url):
                    return model_text("tools.error.browser_public_url")
                from bridges.browser import open_tab
                page = open_tab(url)
                title = " ".join(page["title"].split())
                title = "".join(ch for ch in title if unicodedata.category(ch)[0] != "C")[:240]
                page_text = "".join(ch for ch in page["text"]
                                    if ch == "\n" or unicodedata.category(ch)[0] != "C")
                dates = dated_opening_request(heard)
                excerpt = (calendar_passages(page_text, dates)
                           if dates else select_passages(page_text, heard, 1500))
                if not excerpt:
                    excerpt = model_text("tools.browser.no_dated_text")
                return model_text("tools.browser.opened", url=page["url"], title=title, excerpt=excerpt)
            if name == "web_search":
                query = str(args.get("query", ""))
                max_results = _result_limit(args.get("max_results", 5))
                dates = dated_opening_request(heard)
                if self._search_with_source_fn is not None:
                    search = self._search_with_source_fn
                    options = {"required_dates": dates} if dates else {}
                    accepts_sources = False
                    if sources is not None:
                        try:
                            accepts_sources = any(
                                (parameter.name == "sources" and parameter.kind != inspect.Parameter.POSITIONAL_ONLY)
                                or parameter.kind == inspect.Parameter.VAR_KEYWORD
                                for parameter in inspect.signature(search).parameters.values())
                        except (TypeError, ValueError):
                            pass
                    if accepts_sources:
                        options["sources"] = sources
                    result = search(query, max_results, **options)
                    if sources is not None and not accepts_sources:
                        header, _, text = read_source_block(result).partition("\n")
                        if text:
                            return _source_result(header.removeprefix("Quelle: "), text, None, sources)
                    return result
                return search_with_source(query, max_results, logger_obj=self._logger,
                                          required_dates=dates, sources=sources)
            if name == "web_fetch":
                url = str(args.get("url", ""))
                section_selector = str(args.get("section") or "").strip()
                dates = dated_opening_request(heard)
                fetch = self._web_fetch_fn or web_fetch
                if section_selector:
                    cached = self._get_page_sections(url)
                    if cached is None:
                        response = self._fetch_for_sections(fetch, url)
                        full_text = _readable_source(response, prefer_article=True)
                        if not full_text:
                            return model_text("tools.error.page_unreadable")
                        final_url = str(getattr(response, "url", "") or url)
                        sections = _extract_page_sections(response, full_text)
                        if not sections:
                            sections = [("s1", model_text("tools.smart_digest.main_heading"), full_text)]
                        self._store_page_sections(url, final_url, response, sections)
                    else:
                        final_url, response, sections = cached
                    matched = _match_page_section(sections, section_selector)
                    if matched is None:
                        available = ", ".join(f"[{sid}] {h}" for sid, h, _ in sections)
                        return model_text("tools.error.section_missing", section=section_selector, available=available)
                    sec_id, heading, body = matched
                    excerpt = model_text(
                        "tools.smart_digest.excerpt",
                        id=sec_id,
                        heading=heading,
                        body=body[:_PAGE_SECTION_READ_CHARS],
                    )
                    return _source_result(final_url, excerpt, response, sources)
                response = fetch(url, max_chars=20000) if dates else fetch(url)
                text = _readable_source(response, prefer_article=sources is not None and sources.rich)
                if not text:
                    return model_text("tools.error.page_unreadable")
                full_text = _readable_source(response, prefer_article=True)
                sections = _extract_page_sections(response, full_text)
                final_url = str(getattr(response, "url", "") or url)
                self._store_page_sections(url, final_url, response, sections)
                if dates:
                    passage = calendar_passages(text, dates)
                    if not passage:
                        return model_text("tools.error.no_dated_evidence")
                    text = passage
                elif sources is not None and sources.rich:
                    text = select_passages(text, heard, 1750)
                if not dates and len(sections) >= 2 and len(full_text) > len(text) + 120:
                    text = text + "\n\n" + _format_smart_digest(sections)
                return _source_result(url, text, response, sources)
            if name == "current_time":
                return format_current_time()
            if name == "power_status":
                self.power_source = "unknown"
                if not self.gate_url:
                    return "kein Gate konfiguriert (GATE_URL leer)"
                fetch_json = self._get_json_fn or get_json
                power = fetch_json(self.gate_url + "/power", 8.0)
                self.power_source = power_source(power)
                grant_s = self._grant_seconds_fn() if self._grant_seconds_fn else 0
                return format_power_status(power, grant_seconds=grant_s)
            if name == "system_status":
                from .system_status import build_system_status, format_system_status_text

                self.power_source = "unknown"
                if not self.gate_url:
                    return model_text("system_tool.no_gate")
                fetch_json = self._get_json_fn or get_json
                try:
                    raw_power = fetch_json(self.gate_url + "/power", 8.0)
                except Exception:
                    raw_power = None
                power = raw_power if isinstance(raw_power, Mapping) else None
                if power is not None:
                    self.power_source = power_source(dict(power))
                inventory_error = ""
                channels = None
                try:
                    raw_channels = fetch_json(self.gate_url + "/channels", 8.0)
                except Exception:
                    inventory_error = "unreachable"
                else:
                    if isinstance(raw_channels, Mapping):
                        channels = raw_channels
                    else:
                        inventory_error = "invalid"
                snapshot = build_system_status(power, channels,
                                               inventory_error=inventory_error)
                return format_system_status_text(snapshot)
            if name == "document_read":
                from . import documents
                self.document_result = None
                named = document_path(heard)
                requested = str(args.get("path") or "").strip().strip("\"'")
                if not named or Path(os.path.expanduser(requested)) != Path(named):
                    return model_text("documents.tool_error.unnamed")
                depth = self._document_depth_fn() if self._document_depth_fn else None
                pages = int(getattr(depth, "document_pages", 2) or 0)
                chars = int(getattr(depth, "document_chars", 4000) or 4000)
                try:
                    result = documents.extract(named, pages_limit=pages, char_limit=chars,
                                               query=documents.without_document_path(heard, named))
                except documents.DocumentError as refusal:
                    return str(refusal)
                self.document_result = result
                name_of_depth = str(getattr(depth, "name", "") or "")
                return documents.render(result, name_of_depth)
            if name == "memory_save":
                text = args.get("text", "")
                if not isinstance(text, str) or not text.strip():
                    return model_text("tools.error.memory_empty")
                text = text.strip()
                if contains_credentials(text):
                    return wrap_tool_error("credential_rejected")
                captured = None
                if heard:
                    try:
                        candidates = extract_user_captures(
                            heard,
                            role="user",
                            default_scope=self._scope,
                            source_ref=self.source_label,
                            raise_on_credential=True,
                        )
                    except CredentialRejectedError:
                        return wrap_tool_error("credential_rejected")
                    norm_text = self._normalize_capture_compare(text)
                    for cand in candidates:
                        if self._normalize_capture_compare(cand.text) == norm_text:
                            captured = cand
                            break
                    if captured is None:
                        from .task_profile import intent_text, write_intents

                        has_request = any(
                            tool == "memory_save" for _, tool in write_intents(intent_text(heard))
                        )
                        legacy_match = re.match(
                            r"^\s*(?:bitte\s+)?(?:merk(?:e)?\s+dir|vergiss\s+nicht|"
                            r"nicht\s+vergessen|(?:kannst|könntest)\s+du\s+(?:bitte\s+)?dir\s+merken)"
                            r"\s*[:,]?\s*(.*)$",
                            heard,
                            flags=re.IGNORECASE | re.DOTALL,
                        )
                        if (not has_request or not legacy_match
                                or norm_text != self._normalize_capture_compare(legacy_match.group(1))):
                            return model_text("memory.save_unconfirmed")
                if args.get("kind", "fact") == "episode":
                    memory = self._ensure_memory()
                    memory.append({
                        "task": self.source_label,
                        "prompt": "(gesprochen)" if self.source_label == "voice" else "(ask)",
                        "answer": text,
                        "model": self.model,
                    })
                    return "gemerkt"
                rpc_client = self._memory_rpc_client()
                if rpc_client is not None:
                    from .api import ApiError

                    rpc_params: Dict[str, Any] = {
                        "text": text,
                        "user_id": self._user_id,
                        "scope": captured.scope if captured is not None else self._scope,
                        "category": captured.category if captured is not None else "fact",
                        "source_kind": (
                            captured.source_kind
                            if captured is not None
                            else ("user_explicit" if heard else "observed")
                        ),
                        "trust": "user" if heard else "unverified",
                        "confidence": captured.confidence if captured is not None else (1.0 if heard else 0.75),
                        "source_ref": self.source_label,
                        "actor": "user" if heard else self.source_label,
                    }
                    if captured is not None:
                        rpc_params["source_sha256"] = captured.source_sha256
                        rpc_params["evidence_span"] = captured.evidence_span(source_ref=self.source_label)
                        rpc_params["pinned_carrier"] = captured.pinned_carrier
                    try:
                        rpc_client.call("memory.facts.add", **rpc_params)
                        if not heard:
                            return model_text("memory.observation_saved")
                        return "gemerkt"
                    except ApiError as error:
                        if error.code != "method_not_found":
                            return wrap_tool_error(f"{error.code}: {error.message}")
                    except (OSError, ConnectionError):
                        pass
                memory = self._ensure_memory()
                memory.add_fact(text, source=self.source_label,
                                trust="user" if heard else "unverified")
                if not heard:
                    return model_text("memory.observation_saved")
                return "gemerkt"
            if name == "memory_search":
                query = str(args.get("query", ""))
                try:
                    resolved_as_of = self._resolve_as_of(heard, args.get("as_of"))
                except ValueError as error:
                    return wrap_tool_error(error)
                rpc_client = self._memory_rpc_client()
                if rpc_client is not None:
                    from .api import ApiError

                    try:
                        res = rpc_client.call(
                            "memory.facts.search",
                            query=query,
                            user_id=self._user_id,
                            scope=self._scope,
                            include_private=self._include_private,
                            k=4,
                            max_tokens=400,
                            as_of=resolved_as_of,
                            include_episodes=True,
                        )
                        hits = res.get("hits") if isinstance(res, dict) else []
                        return "\n".join(self._format_rpc_hit(h) for h in hits) or "nichts gefunden"
                    except ApiError as error:
                        if error.code == "invalid_as_of":
                            return wrap_tool_error(model_text("tools.memory.as_of_out_of_range"))
                        if error.code != "method_not_found":
                            return wrap_tool_error(error.message)
                    except (OSError, ConnectionError):
                        pass
                try:
                    hits = self.memory_evidence(query, heard, as_of=args.get("as_of"))
                except ValueError as error:
                    return wrap_tool_error(error)
                return "\n".join(hit.render() for hit in hits) or "nichts gefunden"
            if name in ("note_list", "note_read", "note_write"):
                os.makedirs(self.notes_dir, exist_ok=True)
                if name == "note_list":
                    files = sorted(f for f in os.listdir(self.notes_dir) if f.endswith(".md"))
                    return "\n".join(files) or "keine notizen"
                path = os.path.join(self.notes_dir, safe_note_name(args.get("name", "")))
                if name == "note_read":
                    try:
                        return _read_note_file(path, 4000)
                    except FileNotFoundError:
                        return json.dumps({"status": "not_found", "name": os.path.basename(path)},
                                          ensure_ascii=False)
                    except (OSError, ValueError):
                        return wrap_tool_error(model_text("tools.error.note_invalid_file"))
                operation = args.get("operation", "replace")
                if operation not in ("replace", "append", "create"):
                    return model_text("tools.error.note_unknown_mode")
                text = args.get("text", "")
                if operation == "append":
                    if not isinstance(text, str) or not text.strip():
                        return model_text("tools.error.note_append_empty")
                    if len(text) > 20000:
                        return model_text("tools.error.note_append_too_long")
                if operation == "create" and (
                        not isinstance(text, str) or not text.strip() or len(text) > 20000):
                    return model_text("tools.error.note_text_invalid")
                _write_note(path, str(text)[:20000], operation)
                return "geschrieben: " + os.path.basename(path)
            if name == "document_export":
                from . import exports
                try:
                    result = exports.export_document(
                        fmt=str(args.get("format") or ""),
                        output_name=str(args.get("output_name") or ""),
                        source_note=str(args.get("source_note") or ""),
                        spec_json=str(args.get("spec_json") or ""),
                        notes_dir=self.notes_dir,
                        exports_dir=self.exports_dir,
                    )
                except exports.ExportError as refusal:
                    return str(refusal)
                return exports.render_export_receipt(result)
            if name == "dossier_settings":
                from .config import (ConfigError, DEFAULT_DOSSIER_CONFIG,
                                     default_socket, dossier_config, save_dossier_config)

                updates = {}
                if args.get("reset") is True:
                    updates = dict(DEFAULT_DOSSIER_CONFIG)
                else:
                    for key in DEFAULT_DOSSIER_CONFIG:
                        if key in args and args[key] is not None:
                            updates[key] = args[key]
                try:
                    if updates:
                        cfg = save_dossier_config(updates)
                        try:
                            from .api import ControlClient
                            ControlClient(default_socket(), timeout=2.0).call("config.reload")
                        except Exception:
                            pass
                        prefix = "Dossier-Einstellungen gespeichert:"
                    else:
                        cfg = dossier_config()
                        prefix = "Aktuelle Dossier-Einstellungen:"
                except ConfigError as error:
                    return wrap_tool_error(error)
                from .power import live_swarm_status
                from .config import load as load_config

                gate_url = str(load_config()["runtime"].get("gate_url", ""))
                fleet = live_swarm_status(gate_url, timeout=1.0)
                section_label = "auto" if cfg["section_words"] == 0 else f"{cfg['section_words']} Wörter"
                pages = cfg["max_words"] // max(1, cfg["words_per_page"])
                if cfg["parallel_workers"] == 0:
                    workers_label = (
                        f"auto (live: {fleet['auto_workers']} Worker auf {fleet['online_nodes']}/{fleet['nodes']} Nodes)"
                        if fleet["reachable"] else "auto (dynamisch nach Live-Flotte)"
                    )
                else:
                    workers_label = str(cfg["parallel_workers"])
                fleet_note = (
                    f"\n- Live-Flotte: {fleet['online_nodes']}/{fleet['nodes']} Text-Nodes, "
                    f"{fleet['resident_slots']} resident / {fleet['total_slots']} gesamt freie Slots "
                    f"(Routen: {', '.join(fleet['routes'])})"
                    if fleet["reachable"] else ""
                )
                return (
                    f"{prefix}\n"
                    f"- Modus: {cfg['mode']} (parallele Worker: {workers_label}, Route: {cfg['swarm_model']})\n"
                    f"- Maximale Länge: {cfg['max_words']} Wörter (~{pages} Seiten) / {cfg['max_chars']} Zeichen\n"
                    f"- Abschnitte: max. {cfg['max_sections']} (Abschnittsziel: {section_label}, {cfg['words_per_page']} Wörter/Seite)"
                    f"{fleet_note}"
                )
            if name in ("workspace_list", "workspace_read", "workspace_write"):
                from .edgeever_bridge import (
                    EdgeEverClient,
                    EdgeEverError,
                    _classify_error,
                    emit_edgeever_event,
                    format_workspace_receipt,
                    memo_content,
                    parse_fluxibri_comments,
                )

                client = EdgeEverClient.from_env()
                if client is None:
                    return wrap_tool_error("EdgeEver-Workspace ist nicht konfiguriert.")
                t0 = time.monotonic()
                try:
                    if name == "workspace_list":
                        query = str(args.get("query") or "").strip()
                        raw_limit = args.get("limit", 15)
                        if raw_limit is None:
                            raw_limit = 15
                        if type(raw_limit) is bool:
                            return wrap_tool_error("limit muss eine Ganzzahl sein.")
                        limit = max(1, min(int(raw_limit), 30))
                        notebook_id = client.find_notebook_id()
                        memos = client.list_memos(query=query, notebook_id=notebook_id, limit=limit)
                        emit_edgeever_event(
                            "edgeever.list", ok=True,
                            duration_ms=(time.monotonic() - t0) * 1000.0, source="ask_tool",
                        )
                        if not memos:
                            return f"Keine Notizen im EdgeEver-Notizbuch '{client.config.notebook}' gefunden."
                        lines = [f"EdgeEver-Notizbuch '{client.config.notebook}' ({len(memos)} Treffer):"]
                        for m in memos:
                            mid = str(m.get("id") or "")
                            title = str(m.get("title") or "(ohne Titel)").replace("\n", " ").strip()[:100]
                            rev = m.get("revision")
                            rev_txt = f" · Rev {rev}" if rev is not None else ""
                            lines.append(f"- {mid}: {title}{rev_txt}")
                        return "\n".join(lines)
                    if name == "workspace_read":
                        memo_id = str(args.get("memo_id") or "").strip()
                        if not memo_id:
                            return wrap_tool_error("memo_id fehlt.")
                        memo = client.get_memo(memo_id)
                        content = memo_content(memo)
                        rev = int(memo.get("revision") or 0)
                        title = str(memo.get("title") or "(ohne Titel)")
                        comments = parse_fluxibri_comments(content)
                        emit_edgeever_event(
                            "edgeever.read", ok=True,
                            duration_ms=(time.monotonic() - t0) * 1000.0, source="ask_tool",
                        )
                        comment_hint = (
                            f"\nOffene @fluxibri-Kommentare: {len(comments)}"
                            if comments else "\nOffene @fluxibri-Kommentare: 0"
                        )
                        return (
                            f"Notiz {memo_id}: {title} (Rev {rev}){comment_hint}\n"
                            f"URL: {client.note_url(memo_id)}\n\n{content[:6000]}"
                        )
                    # workspace_write
                    memo_id = str(args.get("memo_id") or "").strip()
                    content = str(args.get("content") or "")
                    title = str(args.get("title") or "").strip()
                    if not content.strip():
                        return wrap_tool_error("content fehlt.")
                    from .answer_sources import find_unverified_urls
                    url_warning = ""
                    if memo_id:
                        expected_rev = args.get("expected_revision")
                        current_content = ""
                        if expected_rev is None:
                            current = client.get_memo(memo_id)
                            current_content = memo_content(current)
                            expected_rev = int(current.get("revision") or 0)
                        elif type(expected_rev) is bool or not isinstance(expected_rev, int) or expected_rev < 0:
                            return wrap_tool_error("expected_revision muss eine nicht-negative Ganzzahl sein.")
                        flagged = find_unverified_urls(
                            content, allowed_text="\n".join([heard or "", current_content]),
                        )
                        if flagged:
                            url_warning = f"\nHinweis: {len(flagged)} ungeprüfte URL(s) prüfen: {', '.join(flagged[:3])}"
                        saved = client.update_memo(
                            memo_id, content,
                            expected_revision=expected_rev,
                            title=title or None,
                        )
                        saved_id = str(saved.get("id") or memo_id)
                        rev = int(saved.get("revision") or expected_rev + 1)
                        emit_edgeever_event(
                            "edgeever.export", ok=True,
                            duration_ms=(time.monotonic() - t0) * 1000.0, source="ask_tool_update",
                        )
                        return format_workspace_receipt("updated", saved_id, rev, client.note_url(saved_id)) + url_warning
                    flagged = find_unverified_urls(content, allowed_text=heard or "")
                    if flagged:
                        url_warning = f"\nHinweis: {len(flagged)} ungeprüfte URL(s) prüfen: {', '.join(flagged[:3])}"
                    notebook_id = client.find_notebook_id()
                    raw_tags = args.get("tags")
                    tags = [str(t).strip() for t in raw_tags if str(t).strip()][:8] if isinstance(raw_tags, list) else ["fluxibri"]
                    saved = client.create_memo(
                        title or "Fluxibri Notiz",
                        content,
                        notebook_id=notebook_id,
                        tags=tags,
                    )
                    saved_id = str(saved.get("id") or "")
                    rev = int(saved.get("revision") or 1)
                    emit_edgeever_event(
                        "edgeever.export", ok=True,
                        duration_ms=(time.monotonic() - t0) * 1000.0, source="ask_tool_create",
                    )
                    return format_workspace_receipt("created", saved_id, rev, client.note_url(saved_id)) + url_warning
                except (EdgeEverError, OSError, ValueError) as error:
                    ev_map = {"workspace_list": "edgeever.list", "workspace_read": "edgeever.read", "workspace_write": "edgeever.export"}
                    emit_edgeever_event(
                        ev_map[name], ok=False,
                        duration_ms=(time.monotonic() - t0) * 1000.0,
                        error_type=_classify_error(error), source="ask_tool",
                    )
                    return wrap_tool_error(f"EdgeEver-Fehler: {error}")
            return model_text("tools.error.unknown_tool", name=name)
        except Exception as error:
            return wrap_tool_error(repr(error))
