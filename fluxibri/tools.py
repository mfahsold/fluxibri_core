"""Shared Fluxibri tool catalog, search/fetch helpers, and executor.

Single source of truth for the household tools exposed across both Fluxibri
Voice and text Q&A (``harness/ask.py``). Tool definitions live in
``fluxibri/tools.json``; the Python consumers (OpenAI schemas, the Pi tool
bridge allowlist) load it directly. The Pi TypeScript extension registers the
same names by hand, guarded by a name-drift test in
``harness/test_pi_adapter.py``.
"""

from __future__ import annotations

import datetime as _datetime
from html.parser import HTMLParser
import importlib.util
import json
import logging
import os
from pathlib import Path
import re
import ssl
import time
from typing import Any, Callable, Dict, List, Optional, Tuple
import urllib.parse
import urllib.request
import xml.etree.ElementTree as ET

from .presentation import summarize_power_state
from .prompts import voice_grounded_prompt

TOOLS_SPEC_PATH = Path(__file__).resolve().with_name("tools.json")
USER_AGENT = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) fluxibri-voice/1.0"
_CA_BUNDLE_CANDIDATES = (
    "/opt/homebrew/etc/ca-certificates/cert.pem",
    "/usr/local/etc/ca-certificates/cert.pem",
    "/etc/ssl/certs/ca-certificates.crt",
)

TEMPORAL_RE = re.compile(
    r"\b(?:aktuell\w*|news|neuigkeiten|nachrichten|heute|morgen|"
    r"wochenende|weihnachtsm[äa]rkte?|m[äa]rkte?|veranstaltungen?|"
    r"termine?|öffnungszeiten|oeffnungszeiten|preise?|"
    r"dieses?\s+jahr|kommende?\w*)\b", re.IGNORECASE)
WEATHER_RE = re.compile(
    r"\b(?:wetter\w*|temperatur\w*|regen\w*|vorhersage)\b", re.IGNORECASE)
YEAR_RE = re.compile(r"(?<!\d)(?:19|20)\d{2}(?!\d)")
EXACT_DATE_RE = re.compile(
    r"\b(?:\d{1,2}\.\d{1,2}\.(?:(?:19|20)\d{2})?|(?:19|20)\d{2}-\d{1,2}-\d{1,2})\b")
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
    "journalistische wissenschaftliche".split())

# A fetched source is expensive and lands in the prompt. Measured
# 2026-12-09: a relevant query covered 1.0 of its anchors, the AfD research
# queries 0.0-0.25 (Bing RSS returned the AfD homepage or Google's own page).
ANCHOR_MIN_COVERAGE = 0.5

_DEFAULT_LOGGER = logging.getLogger("fluxibri.tools")


def _emit(logger_obj: Optional[logging.Logger], level: int, event: str,
          message: str, **fields: Any) -> None:
    target = logger_obj or _DEFAULT_LOGGER
    target.log(level, message, extra={"event": event, "fields": fields})


def load_tool_specs(path: Path = TOOLS_SPEC_PATH) -> List[Dict[str, Any]]:
    raw = json.loads(Path(path).read_text(encoding="utf-8"))
    if not isinstance(raw, list) or not raw:
        raise ValueError("tools specification must be a non-empty JSON list")
    specs: List[Dict[str, Any]] = []
    for entry in raw:
        if not isinstance(entry, dict) or not entry.get("name"):
            raise ValueError("each tool spec must be an object with a name")
        specs.append(entry)
    return specs


TOOL_SPECS: Tuple[Dict[str, Any], ...] = tuple(load_tool_specs())
FLUXIBRI_TOOL_NAMES: Tuple[str, ...] = tuple(str(spec["name"]) for spec in TOOL_SPECS)
ALLOWED_TOOLS = frozenset(FLUXIBRI_TOOL_NAMES)

# Repeating a tool call must be harmless: a resumed session can replay the
# last call and the bridge carries no idempotency key.  Every catalog tool is
# therefore read-only or repeat-safe, and the split is explicit so a new tool
# has to choose a side.
#   note_write  overwrites by name - exactly-once by construction.
#   memory_save fact mode is idempotent (an identical live fact is refused);
#               episode mode is at-least-once: a duplicated episode is recall
#               noise, never a duplicated action.
READ_ONLY_TOOLS = frozenset({
    "web_search", "web_fetch", "current_time", "power_status",
    "memory_search", "note_list", "note_read",
})
REPEAT_SAFE_TOOLS = frozenset({"memory_save", "note_write"})


def openai_tool_schemas(specs: Optional[List[Dict[str, Any]]] = None) -> List[Dict[str, Any]]:
    items = list(TOOL_SPECS) if specs is None else specs
    return [
        {
            "type": "function",
            "function": {
                "name": str(spec["name"]),
                "description": str(spec.get("description", "")),
                "parameters": spec.get("parameters") or {"type": "object", "properties": {}},
            },
        }
        for spec in items
    ]


TOOL_SCHEMAS = openai_tool_schemas()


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
        return json.loads(response.read() or b"{}")


def search_query(query: str) -> str:
    """Normalize whitespace without rewriting the user's search semantics."""
    return " ".join(str(query or "").split())


def _fold_search_text(text: str) -> str:
    folded = str(text or "").casefold()
    for src, dst in (("ä", "ae"), ("ö", "oe"), ("ü", "ue"), ("ß", "ss")):
        folded = folded.replace(src, dst)
    return folded


def _search_anchors(query: str) -> List[str]:
    cleaned = YEAR_RE.sub(" ", EXACT_DATE_RE.sub(" ", str(query or "")))
    anchors: List[str] = []
    seen = set()
    for token in re.findall(r"[A-Za-zÄÖÜäöüß]{4,}", cleaned):
        low = token.casefold()
        if low in SEARCH_NOISE_WORDS:
            continue
        folded = _fold_search_text(low)
        if folded not in seen:
            seen.add(folded)
            anchors.append(folded)
    return anchors


def _result_anchor_coverage(result: str, anchors: List[str]) -> float:
    if not anchors:
        return 1.0
    if not result or result in ("keine treffer", "suche: unlesbare antwort", "kein suchbegriff"):
        return 0.0
    haystack = _fold_search_text(result)
    return sum(1 for anchor in anchors if anchor in haystack) / len(anchors)


def _relaxed_search_queries(query: str) -> List[str]:
    base = search_query(query)
    if not base:
        return []
    candidates: List[str] = []

    def add(candidate: str) -> None:
        norm = search_query(candidate)
        if norm and norm != base and norm not in candidates:
            candidates.append(norm)

    year_match = YEAR_RE.search(base)
    year = year_match.group(0) if year_match else ""
    no_exact_date = search_query(EXACT_DATE_RE.sub(" ", base))
    no_exact_with_year = (
        f"{no_exact_date} {year}".strip()
        if year and not YEAR_RE.search(no_exact_date) else no_exact_date
    )
    tokens = no_exact_with_year.split()
    without_noise = " ".join(
        t for t in tokens if t.casefold().strip(",.;:!?") not in SEARCH_NOISE_WORDS)
    add(without_noise)
    cap_tokens = [
        t for t in tokens
        if (t[:1].isupper() and t.casefold().strip(",.;:!?") not in SEARCH_NOISE_WORDS)
        or YEAR_RE.fullmatch(t)
    ]
    if len(cap_tokens) >= 2:
        add(" ".join(cap_tokens))
    add(no_exact_with_year)
    without_year = search_query(YEAR_RE.sub(" ", no_exact_date))
    add(without_year)
    without_noise_or_year = search_query(YEAR_RE.sub(" ", without_noise))
    add(without_noise_or_year)
    return candidates


def grounded_search_query(query: str, heard: str, today=None, *,
                          logger_obj: Optional[logging.Logger] = None) -> str:
    """Resolve relative time before a query leaves the house."""
    today = today or _datetime.date.today()
    text = " ".join(str(query or "").split())
    user_text = " ".join(str(heard or "").split())
    if not EXACT_DATE_RE.search(user_text) and EXACT_DATE_RE.search(text):
        stripped = search_query(EXACT_DATE_RE.sub(" ", text))
        if stripped:
            _emit(logger_obj, logging.INFO, "tool.query_date_stripped",
                  "model-invented exact calendar date stripped",
                  original=text, stripped=stripped)
            text = stripped
    if YEAR_RE.search(user_text):
        return text
    if WEATHER_RE.search(user_text + " " + text):
        return search_query(YEAR_RE.sub(" ", text)) if YEAR_RE.search(text) else text
    if not TEMPORAL_RE.search(user_text + " " + text):
        return text
    if YEAR_RE.search(text):
        replaced = YEAR_RE.sub(str(today.year), text)
        if replaced != text:
            _emit(logger_obj, logging.INFO, "tool.query_year_corrected",
                  "stale model year corrected",
                  original=text, grounded=replaced, current_year=today.year)
        return replaced
    grounded = (text + " " + str(today.year)).strip()
    _emit(logger_obj, logging.INFO, "tool.query_year_added",
          "current year added to search",
          original=text, grounded=grounded, current_year=today.year)
    return grounded


def web_search(query: str, max_results: int = 5) -> str:
    """Read Bing's public RSS feed (`format=rss`) — XML, no key, no scraping."""
    query = search_query(query)
    if not query:
        return "kein suchbegriff"
    url = ("https://www.bing.com/search?q=" + urllib.parse.quote_plus(query)
           + "&format=rss&mkt=de-DE&setlang=de&cc=DE&count=10")
    request = urllib.request.Request(url, headers={"User-Agent": USER_AGENT})
    with urllib.request.urlopen(request, timeout=15.0, context=ssl_context()) as response:
        raw = response.read()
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
            return ("Hinweis: die Web-Suche lieferte keine passenden Treffer; "
                    "hier ist der enzyklopädische Hintergrund:\n" + background)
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
            data = json.loads(response.read().decode("utf-8"))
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


def web_fetch(url: str, max_chars: int = 1500) -> str:
    if not url.startswith(("http://", "https://")):
        return "Fehler: nur http(s)"
    request = urllib.request.Request(url, headers={"User-Agent": USER_AGENT})
    with urllib.request.urlopen(request, timeout=15.0, context=ssl_context()) as response:
        raw = response.read(400_000).decode("utf-8", "replace")

    class _TextExtractor(HTMLParser):
        def __init__(self):
            super().__init__(convert_charrefs=True)
            self.parts: List[str] = []
            self._skip = 0

        def handle_starttag(self, tag, attrs):
            if tag in ("script", "style", "nav", "footer"):
                self._skip += 1

        def handle_endtag(self, tag):
            if tag in ("script", "style", "nav", "footer") and self._skip:
                self._skip -= 1

        def handle_data(self, data):
            if not self._skip and data.strip():
                self.parts.append(data.strip())

    parser = _TextExtractor()
    parser.feed(raw)
    return " ".join(parser.parts)[:max_chars]


def search_with_source(
    query: str,
    max_results: int = 5,
    *,
    search_fn: Optional[Callable[[str, int], str]] = None,
    fetch_fn: Optional[Callable[[str, int], str]] = None,
    logger_obj: Optional[logging.Logger] = None,
) -> str:
    """Search, verify topic relevance, and read the best reachable hit."""
    do_search = search_fn or web_search
    do_fetch = fetch_fn or web_fetch
    result = do_search(query, max_results)
    anchors = _search_anchors(query)
    best_score = _result_anchor_coverage(result, anchors)
    if best_score < 1.0:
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
    if anchors and best_score < ANCHOR_MIN_COVERAGE:
        # Fail closed: saying "nothing matching" is honest; fetching noise
        # makes the model answer from the wrong material.
        _emit(logger_obj, logging.WARNING, "tool.search_unmatched",
              "no result covers the query",
              query=query, coverage=round(best_score, 2), anchors=len(anchors))
        return "keine passenden treffer zu: %s" % query
    urls = result_urls(result)[:3]
    if not urls:
        return result
    for url in urls:
        try:
            source = do_fetch(url, 3500).strip()
        except Exception as error:
            _emit(logger_obj, logging.WARNING, "tool.source_fetch_failed",
                  "search result source could not be read",
                  url=url, error=repr(error))
            continue
        if not source:
            continue
        _emit(logger_obj, logging.INFO, "tool.source_fetched",
              "top search result read", url=url, chars=len(source))
        return result + "\n\nQuelle: " + url + "\n" + source
    return result


def safe_note_name(name: str) -> str:
    """The edit sandbox is a name game: no paths, no parents, always .md."""
    name = str(name).strip().lower().replace(" ", "-")
    name = "".join(ch for ch in name if ch.isalnum() or ch in "-_.äöüß")
    name = name.strip("._") or "notiz"
    return (name[:40] + ".md").replace("..", "-")


def default_memory_store(memory_dir: Optional[str] = None):
    """Load the shared household Memory store (harness/memory.py)."""
    core = os.environ.get("FLUXIBRI_CORE") or str(Path(__file__).resolve().parents[1])
    spec = importlib.util.spec_from_file_location(
        "fluxibri_memory", os.path.join(core, "harness", "memory.py"))
    if spec is None or spec.loader is None:
        raise RuntimeError("harness/memory.py could not be loaded")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    root = (memory_dir or os.environ.get("FLUXIBRI_MEMORY")
            or os.path.join(core, "tasks", "memory"))
    return module.Memory(os.path.expanduser(root))


def format_current_time(now: Optional[_datetime.datetime] = None) -> str:
    now = now or _datetime.datetime.now()
    weekdays = ("Montag", "Dienstag", "Mittwoch", "Donnerstag",
                "Freitag", "Samstag", "Sonntag")
    hour = now.hour
    if 5 <= hour < 11:
        phase = "Morgen"
    elif 11 <= hour < 14:
        phase = "Mittag"
    elif 14 <= hour < 18:
        phase = "Nachmittag"
    elif 18 <= hour < 22:
        phase = "Abend"
    else:
        phase = "Nacht"
    return (f"{weekdays[now.weekday()]}, {now.strftime('%d.%m.%Y')}, "
            f"{now.strftime('%H:%M')} Uhr ({phase})")


def format_power_status(power: Dict[str, Any], *, grant_seconds: int = 0) -> str:
    summary = summarize_power_state(power)
    sig = power.get("signals") or {}
    dec = power.get("decision") or {}
    voice = power.get("voice") or {}
    soc = summary.get("soc")
    soc_part = (" | Akku: %.0f %%" % float(soc)) if soc is not None else ""
    parts = [
        "PV: %s W | Last: %s W | UEBERSCHUSS: %s W (Watt, nicht kWh)%s"
        % (sig.get("pv_w"), sig.get("load_w"), dec.get("surplus_w"), soc_part),
        "Testmodus: %s" % (
            "AKTIV (simulierte Sonne, Solargrenze übersprungen)"
            if summary["dev_mode"] else "AUS (normaler Solarbetrieb)"),
        "interaktiv erlaubt: %s | tier: %s | modell: %s | grund: %s"
        % (dec.get("allowed"), dec.get("tier"), dec.get("model"),
           dec.get("reason")),
    ]
    if voice:
        parts.append("voice: erlaubt=%s minuten=%s busy=%s"
                     % (voice.get("allowed"),
                        (grant_seconds or voice.get("seconds", 0)) // 60,
                        voice.get("busy")))
    energy = power.get("energy") or {}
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
        memory: Any = None,
        memory_dir: Optional[str] = None,
        memory_factory: Optional[Callable[[], Any]] = None,
        model: str = "",
        source_label: str = "ask",
        grant_seconds_fn: Optional[Callable[[], int]] = None,
        search_with_source_fn: Optional[Callable[[str, int], str]] = None,
        web_fetch_fn: Optional[Callable[[str], str]] = None,
        get_json_fn: Optional[Callable[[str, float], dict]] = None,
        logger_obj: Optional[logging.Logger] = None,
        grounded_web: bool = False,
    ):
        self.gate_url = str(gate_url or "").rstrip("/")
        self.notes_dir = os.path.expanduser(
            notes_dir or os.environ.get("NOTES_DIR", "~/.fluxibri/notes"))
        self._memory = memory
        self._memory_dir = memory_dir
        self._memory_factory = memory_factory
        self.model = str(model or "")
        self.source_label = source_label
        self._grant_seconds_fn = grant_seconds_fn
        self._search_with_source_fn = search_with_source_fn
        self._web_fetch_fn = web_fetch_fn
        self._get_json_fn = get_json_fn
        self._logger = logger_obj
        self.grounded_web = grounded_web

    def _ensure_memory(self):
        if self._memory is None:
            if self._memory_factory is not None:
                self._memory = self._memory_factory()
            else:
                self._memory = default_memory_store(self._memory_dir)
        return self._memory

    def run_tool(self, name: str, args: dict, *, heard: str = "",
                 grounded_web: Optional[bool] = None) -> str:
        started = time.monotonic()
        if name == "web_search":
            original = str(args.get("query", ""))
            grounded = grounded_search_query(original, heard, logger_obj=self._logger)
            if grounded != original:
                args = dict(args)
                args["query"] = grounded
                _emit(self._logger, logging.INFO, "tool.arguments_grounded",
                      "tool arguments grounded", tool=name,
                      original_query=original, grounded_query=grounded)
        _emit(self._logger, logging.INFO, "tool.start", "tool call started",
              tool=name, arguments=args,
              query=args.get("query") if name == "web_search" else None)
        try:
            result = self._execute(name, args)
        except Exception as error:
            _emit(self._logger, logging.ERROR, "tool.failed", "tool call failed",
                  tool=name, error=repr(error),
                  duration_ms=round((time.monotonic() - started) * 1000))
            raise
        failed = result.startswith("werkzeug-fehler:")
        _emit(self._logger, logging.WARNING if failed else logging.INFO,
              "tool.failed" if failed else "tool.complete",
              "tool call failed" if failed else "tool call finished",
              tool=name, duration_ms=round((time.monotonic() - started) * 1000),
              query=args.get("query") if name == "web_search" else None,
              result_chars=len(result), error=result if failed else None)
        _emit(self._logger, logging.DEBUG, "tool.result", "tool result",
              tool=name, result=result[:2000])
        attach_grounding = self.grounded_web if grounded_web is None else grounded_web
        if attach_grounding and name in ("web_search", "web_fetch") and not failed:
            return result + "\n\n[Antwortregel]\n" + voice_grounded_prompt()
        return result

    def _execute(self, name: str, args: dict) -> str:
        try:
            if name == "web_search":
                query = str(args.get("query", ""))
                max_results = int(args.get("max_results", 5))
                if self._search_with_source_fn is not None:
                    return self._search_with_source_fn(query, max_results)
                return search_with_source(query, max_results, logger_obj=self._logger)
            if name == "web_fetch":
                url = str(args.get("url", ""))
                if self._web_fetch_fn is not None:
                    return self._web_fetch_fn(url)
                return web_fetch(url)
            if name == "current_time":
                return format_current_time()
            if name == "power_status":
                if not self.gate_url:
                    return "kein Gate konfiguriert (GATE_URL leer)"
                fetch_json = self._get_json_fn or get_json
                power = fetch_json(self.gate_url + "/power", 8.0)
                grant_s = self._grant_seconds_fn() if self._grant_seconds_fn else 0
                return format_power_status(power, grant_seconds=grant_s)
            if name == "memory_save":
                memory = self._ensure_memory()
                text = str(args.get("text", "")).strip()
                if not text:
                    return "leerer Text"
                if args.get("kind", "fact") == "episode":
                    memory.append({
                        "task": self.source_label,
                        "prompt": "(gesprochen)" if self.source_label == "voice" else "(ask)",
                        "answer": text,
                        "model": self.model,
                    })
                else:
                    memory.add_fact(text, source=self.source_label)
                return "gemerkt"
            if name == "memory_search":
                memory = self._ensure_memory()
                hits = memory.recall(str(args.get("query", "")), k=4, max_tokens=400)
                return "\n".join(h["text"] if isinstance(h, dict) else str(h)
                                 for h in hits) or "nichts gefunden"
            if name in ("note_list", "note_read", "note_write"):
                os.makedirs(self.notes_dir, exist_ok=True)
                if name == "note_list":
                    files = sorted(f for f in os.listdir(self.notes_dir) if f.endswith(".md"))
                    return "\n".join(files) or "keine notizen"
                path = os.path.join(self.notes_dir, safe_note_name(args.get("name", "")))
                if name == "note_read":
                    try:
                        with open(path, "r", encoding="utf-8") as handle:
                            return handle.read(4000)
                    except FileNotFoundError:
                        return "notiz existiert nicht"
                text = str(args.get("text", ""))[:20000]
                with open(path, "w", encoding="utf-8") as handle:
                    handle.write(text)
                return "geschrieben: " + os.path.basename(path)
            return "unbekanntes werkzeug: " + name
        except Exception as error:
            return "werkzeug-fehler: %r" % (error,)
