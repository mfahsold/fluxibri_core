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
from decimal import Decimal, InvalidOperation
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

# Generic navigation, accessibility, consent, copyright, and empty-banner lines.
_ACCESSIBILITY_SKIP_PHRASE = re.compile(
    r"(?:"
    r"(?:direkt\s+)?(?:zum|zur)\s+(?:haupt)?(?:inhalt|navigation|fu[sß]zeile|suche|men[uü]|seitenanfang)"
    r"(?:\s+springen)?"
    r"|hinweise?\s+zur\s+barrierefreiheit"
    r"|erkl[aä]rung\s+zur\s+barrierefreiheit"
    r"|barrierefreiheit(?:\s+(?:melden|pr[uü]fen))?"
    r"|leichte\s+sprache|geb[aä]rdensprache"
    r"|(?:skip|jump)\s+to\s+(?:main\s+)?(?:content|navigation|footer|search|menu|top)"
    r"|accessibility\s+(?:statement|help|info|notice|settings)"
    r")",
    re.IGNORECASE,
)
_CHROME_COPYRIGHT_LINE = re.compile(
    r"^(?:©|\(c\)|copyright\b|alle\s+rechte\s+vorbehalten\b|all\s+rights\s+reserved\b)",
    re.IGNORECASE,
)
_CHROME_CONSENT_OR_JS_LINE = re.compile(
    r"(?:"
    r"\bcookie[- ]?(?:einstellungen|hinweis|richtlinie|policy|preferences|banner|consent)\b"
    r"|\balle\s+cookies\s+(?:akzeptieren|ablehnen)\b"
    r"|\b(?:accept|reject|manage)\s+(?:all\s+)?cookies\b"
    r"|\bmanage\s+consent\b|\beinwilligung\w*\s+(?:verwalten|widerrufen|erteilen)\b"
    r"|\bwir\s+verwenden\s+cookies\b|\bwe\s+use\s+cookies\b"
    r"|\b(?:bitte\s+aktivieren\s+sie|please\s+enable)\s+javascript\b"
    r"|\bjavascript\s+(?:ist\s+deaktiviert|is\s+disabled|required)\b"
    r"|\b(?:datenschutzerkl[aä]rung|privacy\s+policy|nutzungsbedingungen|terms\s+of\s+(?:service|use))\b"
    r")",
    re.IGNORECASE,
)
_CHROME_EMPTY_FEED_LINE = re.compile(
    r"^(?:"
    r"(?:aktuell|derzeit|momentan)\s+(?:liegen\s+)?keine\s+(?:neuen?\s+|aktuellen?\s+)?"
    r"(?:meldungen|nachrichten|eintr[aä]ge|neuigkeiten|informationen)\s+(?:vorhanden|vor)\.?$"
    r"|no\s+(?:current|new|recent)\s+(?:announcements|messages|updates|notices|news)\.?$"
    r")",
    re.IGNORECASE,
)
_CHROME_UI_CONTROL_LINE = re.compile(
    r"^(?:"
    r"impressum|datenschutz|kontakt|agb|hilfe|faq|login|anmelden|abmelden|"
    r"registrieren|sign\s+in|sign\s+up|log\s+in|log\s+out|"
    r"men[uü](?:\s+(?:[oö]ffnen|schlie[sß]en|anzeigen))?|"
    r"navigation(?:\s+(?:[oö]ffnen|schlie[sß]en|umschalten))?|"
    r"suche(?:\s+(?:[oö]ffnen|starten))?|search|menu|"
    r"nach\s+oben|back\s+to\s+top|drucken|print|teilen|share|"
    r"newsletter(?:\s+abonnieren)?|startseite|home|sitemap|karriere|presse|"
    r"[uü]ber\s+uns|about\s+us|cookies?|rechtliches|legal"
    r")[\s.:!/-]*$",
    re.IGNORECASE,
)
_NAV_BAR_WORDS = frozenset({
    "home", "startseite", "impressum", "datenschutz", "kontakt", "login",
    "anmelden", "abmelden", "registrieren", "menue", "menu", "navigation",
    "suche", "search", "agb", "hilfe", "faq", "abo", "cookies", "cookie",
    "newsletter", "konto", "kategorien", "sitemap", "presse", "karriere",
    "rechtliches", "legal", "privacy", "terms", "about", "barrierefreiheit",
    "teilen", "drucken", "service",
})
_BARE_MENU_FORBIDDEN_CHARS = frozenset(".!?:;|°%€$£")
_SEPARATOR_ONLY_RE = re.compile(r"^[\s|·•/\\\-–—,:;*]+$")
_TABLE_RULE_RE = re.compile(r"^\s*\|?(?:\s*:?-{2,}:?\s*\|)+\s*:?-{2,}:?\s*\|?\s*$")

_QUERY_STOPWORDS = SEARCH_NOISE_WORDS | frozenset(
    "aber alle alles als also am an auch auf aus bei beim bin bist bis "
    "da dabei dadurch dafuer dagegen daher damit danach dann daran darauf "
    "daraus darin darueber darum darunter das dass davon davor dazu dein "
    "deine deinem deinen deiner dem den deren der des dessen dich die "
    "dies diese diesem diesen dieser dieses dir doch dort du durch eben "
    "eigentlich ein eine einem einen einer eines er es etwa etwas euch "
    "euer eure fuer gar gegen genau gern gerne hat hatte hatten hier hin "
    "ich ihm ihn ihnen ihr ihre ihrem ihren ihrer im in ins ist ja jede "
    "jedem jeden jeder jedes kein keine keinem keinen keiner koennen "
    "koennte koennten man mein meine meinem meinen meiner mich mir mit "
    "nach nicht nichts noch nun nur ob oder ohne sagt sagte schon sehr "
    "sein seine seinem seinen seiner sich sie sind so soll sollen sollte "
    "sondern sonst ueber um und uns unser unsere unserem unseren unserer "
    "unter vom von vor war waren warum was weil weiss weit weiter wen "
    "wenn wer werde werden wie wieder will wir wird wirst wo woher wohin "
    "wollen wurde wurden zu zum zur zwar "
    "about above after again all am an and any are as at be because been "
    "before being below between both but by can could did do does doing "
    "down during each few for from further had has have having he her "
    "here hers herself him himself his how i if in into is it its itself "
    "just me more most my myself no nor not now of off on once only or "
    "other our ours ourselves out over own same she should so some such "
    "than that the their theirs them themselves then there these they "
    "this those through to too under until up very was we were what when "
    "where which while who whom why will with would you your yours".split()
)
_LOCATION_PREP_RE = re.compile(
    r"\b(?:in|auf|an|am|bei|beim|rund\s+um|near|around|at)\s+"
    r"(?:(?:der|dem|den|die|das|the)\s+)?([a-zäöüß][a-zäöüß0-9-]{2,})\b",
    re.IGNORECASE,
)
_RELATIVE_DATE_CUE_RE = re.compile(
    r"\b(?:heute|heutig\w*|morgen|morgig\w*|uebermorgen|gestern|vorgestern|"
    r"aktuell\w*|derzeit\w*|momentan|jetzt|wochenende|naechst\w*\s+(?:woche|tage?)|"
    r"today|tomorrow|yesterday|tonight|currently|this\s+weekend|next\s+week)\b",
    re.IGNORECASE,
)
_PARTIAL_DM_DATE_RE = re.compile(r"(?<!\d)(?:0?[1-9]|[12]\d|3[01])\.(?:0?[1-9]|1[0-2])\.(?!\d)")
_WEEKDAY_WORD_RE = re.compile(
    r"\b(?:montag|dienstag|mittwoch|donnerstag|freitag|samstag|sonnabend|sonntag|"
    r"mo|di|mi|do|fr|sa|so|monday|tuesday|wednesday|thursday|friday|saturday|sunday|"
    r"mon|tue|wed|thu|fri|sat|sun)\b",
    re.IGNORECASE,
)
_SHELL_LABEL_WORDS = frozenset({
    "detail", "details", "trend", "tage", "tag", "uebersicht", "tagesuebersicht",
    "wochenuebersicht", "vorschau", "ansicht", "detailansicht",
    "overview", "outlook", "summary", "schedule", "calendar",
    "kalender", "zeitraum", "datum", "date", "fuer", "for", "von", "bis",
    "in", "auf", "am", "im", "der", "die", "das", "ost", "west", "nord", "sued",
})
_OFFTOPIC_NOTICE_RE = re.compile(
    r"\b(?:"
    r"online[- ]?verkauf|gutschein\w*|warenkorb|bestell\w*\s+(?:derzeit|aktuell)\s+nicht|"
    r"wartungsarbeit\w*|voruebergehend\s+nicht\s+(?:erreichbar|moeglich|verfuegbar)|"
    r"derzeit\s+nicht\s+(?:moeglich|verfuegbar|erreichbar)|"
    r"cookie\w*|einwillig\w*|barrierefreiheit|"
    r"currently\s+unavailable|temporarily\s+unavailable|under\s+maintenance|voucher\w*"
    r")\b",
    re.IGNORECASE,
)
_EVERGREEN_OVERVIEW_RE = re.compile(
    r"\b(?:"
    r"beste\s+reisezeit|jahresdurchschnitt\w*|monatsdurchschnitt\w*|"
    r"durchschnittswert\w*|durchschnittlich\w*|langjaehrig\w*|"
    r"allgemein\w*\s+(?:ueberblick|beschreibung|informationen)|"
    r"jahresuebersicht\w*|saisonuebersicht\w*|enzyklopaed\w*|hintergrundartikel|"
    r"uebersichtsseite|statistisch\w*\s+mittelwert\w*|historisch\w*\s+durchschnitt\w*|"
    r"annual\s+average\w*|monthly\s+average\w*|historical\s+average\w*|"
    r"best\s+time\s+to\s+visit|general\s+overview|seasonal\s+overview|wikipedia"
    r")\b",
    re.IGNORECASE,
)
_MULTI_MONTH_WORD_RE = re.compile(
    r"\b(?:januar|februar|maerz|april|mai|juni|juli|august|september|oktober|november|dezember|"
    r"january|february|march|may|june|july|october|december)\b",
    re.IGNORECASE,
)
_CITATION_BRACKET_RE = re.compile(r"\[\d{1,2}(?:\s*,\s*\d{1,2})*\]")
_YEAR_ONLY_RE = re.compile(r"(?<!\d)(?:19|20)\d{2}(?!\d)")

# Measurement extraction patterns (100% domain-agnostic).
_NUM_PATTERN = r"(?:\d{1,3}(?:[.,]\d{3})+|\d+)(?:[.,]\d+)?"
_SIGNED_NUM_PATTERN = r"(?:[-−]\s*)?" + _NUM_PATTERN
_SUFFIX_UNIT_PATTERN = (
    r"(?:"
    r"°\s*[CFcf](?![A-Za-zÄÖÜäöüß0-9])"
    r"|°(?![A-Za-zÄÖÜäöüß0-9])"
    r"|Grad(?:\s+(?:Celsius|Fahrenheit))?(?![A-Za-zÄÖÜäöüß0-9])"
    r"|%|Prozent(?![A-Za-zÄÖÜäöüß0-9])"
    r"|€|£|\$"
    r"|(?:ct|€|EUR|Cent)\s*/\s*(?:kWh|MWh)(?![A-Za-zÄÖÜäöüß0-9])"
    r"|(?:EUR|USD|CHF)(?![A-Za-zÄÖÜäöüß0-9])"
    r"|(?:km/h|m/s|hPa|mbar|mm|cm|km)(?![A-Za-zÄÖÜäöüß0-9/])"
    r"|(?:kWh|MWh|Wh|kW|MW|GW|Watt)(?![A-Za-zÄÖÜäöüß0-9/])"
    r"|W(?![A-Za-zÄÖÜäöüß0-9/])"
    r"|(?:TB|GB|MB|KB|ms)(?![A-Za-zÄÖÜäöüß0-9/])"
    r"|Uhr(?![A-Za-zÄÖÜäöüß0-9])"
    r")"
)
_PREFIX_CURRENCY_RE = re.compile(
    rf"(?<![A-Za-zÄÖÜäöüß0-9])(€|£|\$|EUR|USD|CHF)\s*({_NUM_PATTERN})(?![A-Za-zÄÖÜäöüß0-9.,])"
)
_TIME_COLON_RE = re.compile(
    r"(?<![\d.:])([01]?\d|2[0-3]):([0-5]\d)(?!:\d|\d)(?:\s*(Uhr))?(?![A-Za-zÄÖÜäöüß0-9])",
    re.IGNORECASE,
)
_TIME_UHR_RANGE_RE = re.compile(
    r"(?<![\d.:])([01]?\d|2[0-3])(?:[.:]([0-5]\d))?\s*(?:bis|und|to|[-–—/])\s*"
    r"([01]?\d|2[0-3])(?:[.:]([0-5]\d))?\s*Uhr(?![A-Za-zÄÖÜäöüß0-9])",
    re.IGNORECASE,
)
_TIME_COLON_RANGE_RE = re.compile(
    r"(?<![\d.:])([01]?\d|2[0-3]):([0-5]\d)\s*(?:bis|und|to|[-–—])\s*"
    r"([01]?\d|2[0-3]):([0-5]\d)(?:\s*Uhr)?(?![A-Za-zÄÖÜäöüß0-9])",
    re.IGNORECASE,
)
_TIME_UHR_RE = re.compile(
    r"(?<![\d.:])([01]?\d|2[0-3])(?:[.:]([0-5]\d))?\s*Uhr(?![A-Za-zÄÖÜäöüß0-9])",
    re.IGNORECASE,
)
_RANGE_MEASUREMENT_RE = re.compile(
    rf"(?<![A-Za-zÄÖÜäöüß0-9.,])({_SIGNED_NUM_PATTERN})\s*(?:bis|und|to|[-–—/])\s*"
    rf"({_SIGNED_NUM_PATTERN})\s*({_SUFFIX_UNIT_PATTERN})",
    re.IGNORECASE,
)
_SINGLE_MEASUREMENT_RE = re.compile(
    rf"(?<![A-Za-zÄÖÜäöüß0-9.,])({_SIGNED_NUM_PATTERN})\s*({_SUFFIX_UNIT_PATTERN})",
    re.IGNORECASE,
)
_UNIT_LABEL_RE = re.compile(
    r"(?:°\s*[CFcf]|%|€|EUR|USD|CHF|km/h|m/s|hPa|mbar|mm|cm|km|kWh|MWh|Wh|kW|MW|GW|GB|MB|TB|ms)",
    re.IGNORECASE,
)
_BARE_TABLE_NUM_RE = re.compile(rf"^\s*({_SIGNED_NUM_PATTERN})\s*$")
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


def _is_bare_menu_item(line: str) -> bool:
    """True for a short bare navigation/menu label with no numbers or punctuation."""
    stripped = line.strip()
    if not stripped or len(stripped) > 40:
        return False
    if any(ch in stripped for ch in _BARE_MENU_FORBIDDEN_CHARS):
        return False
    if any(ch.isdigit() for ch in stripped):
        return False
    words = stripped.split()
    return 1 <= len(words) <= 4


def _is_chrome_line(line: str) -> bool:
    """True for generic navigation, accessibility, cookie, copyright, or footer lines."""
    stripped = line.strip()
    if not stripped:
        return False
    if _CHROME_COPYRIGHT_LINE.match(stripped):
        return True
    if _CHROME_EMPTY_FEED_LINE.match(stripped):
        return True
    if _CHROME_UI_CONTROL_LINE.match(stripped):
        return True
    if _ACCESSIBILITY_SKIP_PHRASE.search(stripped):
        remainder = _ACCESSIBILITY_SKIP_PHRASE.sub(" ", stripped).strip()
        if not remainder or _SEPARATOR_ONLY_RE.match(remainder) or _CHROME_UI_CONTROL_LINE.match(remainder):
            return True
        if len(remainder) <= 24 and not any(ch.isdigit() for ch in remainder):
            return True
    if _CHROME_CONSENT_OR_JS_LINE.search(stripped) and len(stripped) <= 260:
        return True
    # Pipe/bullet/space-separated nav bars like "Home | Impressum | Datenschutz | Kontakt".
    if not any(ch.isdigit() for ch in stripped) and not any(ch in stripped for ch in ".!?"):
        tokens = re.findall(r"[a-z]{3,}", fold_text(stripped))
        if len(tokens) >= 3:
            nav_hits = sum(1 for tok in tokens if tok in _NAV_BAR_WORDS)
            if nav_hits >= 3 and (nav_hits / len(tokens)) >= 0.5:
                return True
    return False


def _chrome_line_mask(lines: Sequence[str]) -> List[bool]:
    """Mark chrome lines and consecutive runs of >=4 bare short menu items."""
    count = len(lines)
    masked = [_is_chrome_line(line) for line in lines]
    index = 0
    while index < count:
        if masked[index] or not lines[index].strip() or not _is_bare_menu_item(lines[index]):
            index += 1
            continue
        end = index + 1
        while end < count and not masked[end] and lines[end].strip() and _is_bare_menu_item(lines[end]):
            end += 1
        if end - index >= 4:
            for pos in range(index, end):
                masked[pos] = True
        index = end
    return masked


def strip_page_chrome(text: str) -> str:
    """Strip generic navigation, accessibility, consent, copyright, and menu-run chrome.

    Pure, deterministic, idempotent, and total over ``str`` inputs. Preserves
    real sentences, data tables, headings, and numeric lines.
    """
    raw = str(text or "")
    if not raw.strip():
        return ""
    raw_lines = raw.replace("\r\n", "\n").replace("\r", "\n").split("\n")
    masked = _chrome_line_mask(raw_lines)
    kept: List[str] = []
    pending_blank = False
    for line, is_chrome in zip(raw_lines, masked):
        if is_chrome:
            continue
        stripped = line.strip()
        if not stripped:
            if kept:
                pending_blank = True
            continue
        if pending_blank:
            kept.append("")
            pending_blank = False
        kept.append(stripped)
    return "\n".join(kept).strip()


def _strip_dates_urls_citations(text: str) -> str:
    """Remove URLs, calendar dates, and citation brackets without touching measurements."""
    cleaned = PAGE_URL.sub(" ", str(text or ""))
    cleaned = _CITATION_BRACKET_RE.sub(" ", cleaned)
    spans = [span for _, span in calendar_mentions(cleaned)]
    for start, end in reversed(spans):
        cleaned = cleaned[:start] + " " + cleaned[end:]
    cleaned = _PARTIAL_DM_DATE_RE.sub(" ", cleaned)
    return cleaned


def _normalize_number_variants(raw_num: str, unit_key: str) -> Tuple[str, ...]:
    """Normalize numeric text (German/English commas, decimals, thousands, Unicode minus)."""
    cleaned = str(raw_num or "").strip().replace("\u2212", "-").replace(" ", "")
    if not cleaned:
        return ()
    negative = cleaned.startswith("-")
    unsigned = cleaned[1:] if negative else cleaned
    if not unsigned:
        return ()

    candidates: List[str] = []

    def _add(val_str: str) -> None:
        try:
            dec = Decimal(("-" if negative else "") + val_str).normalize()
        except InvalidOperation:
            return
        if dec == 0:
            norm = "0"
        else:
            norm = format(dec, "f")
            if "." in norm:
                norm = norm.rstrip("0").rstrip(".")
        if norm not in candidates:
            candidates.append(norm)

    has_dot = "." in unsigned
    has_comma = "," in unsigned
    if has_dot and has_comma:
        if unsigned.rfind(",") > unsigned.rfind("."):
            _add(unsigned.replace(".", "").replace(",", "."))
        else:
            _add(unsigned.replace(",", ""))
    elif has_comma:
        if re.fullmatch(r"\d{1,3}(?:,\d{3})+", unsigned):
            _add(unsigned.replace(",", ""))
            if unsigned.count(",") == 1:
                _add(unsigned.replace(",", "."))
        else:
            _add(unsigned.replace(",", "."))
    elif has_dot:
        if re.fullmatch(r"\d{1,3}(?:\.\d{3})+", unsigned):
            _add(unsigned.replace(".", ""))
            if unsigned.count(".") == 1:
                _add(unsigned)
        else:
            _add(unsigned)
    else:
        _add(unsigned)
    # Primary normalized form first (for display/matching).
    if unit_key in ("°c", "°f", "%", "mm", "cm", "m/s", "km/h") and len(candidates) == 2:
        # For small-scale physical units, prefer decimal over thousands unless > 1 group.
        if re.fullmatch(r"\d{1,3}[.,]\d{3}", unsigned):
            candidates.reverse()
    return tuple(candidates)


def _normalize_unit(raw_unit: str) -> str:
    compact = " ".join(str(raw_unit or "").strip().split()).casefold()
    if compact in ("°c", "° c", "grad celsius", "grad c", "grad"):
        return "°c"
    if compact == "°":
        return "°"
    if compact in ("°f", "° f", "grad fahrenheit"):
        return "°f"
    if compact in ("%", "prozent"):
        return "%"
    if compact in ("€", "eur", "euro"):
        return "eur"
    if compact in ("$", "usd", "dollar"):
        return "usd"
    if compact in ("£", "gbp"):
        return "gbp"
    if compact == "chf":
        return "chf"
    if compact in ("w", "watt"):
        return "w"
    if compact == "mbar":
        return "hpa"
    if compact.replace(" ", "") in ("ct/kwh", "cent/kwh"):
        return "ct/kwh"
    if compact.replace(" ", "") in ("€/kwh", "eur/kwh"):
        return "eur/kwh"
    if compact.replace(" ", "") in ("€/mwh", "eur/mwh"):
        return "eur/mwh"
    if compact == "uhr":
        return "time"
    return compact.replace(" ", "")


def _format_time_key(hour: str, minute: Optional[str]) -> str:
    return f"{int(hour):02d}:{int(minute or 0):02d}"


def _extract_measurements(text: str) -> List[Tuple[str, Tuple[str, ...], str]]:
    """Extract ``(surface, normalized_number_variants, normalized_unit)`` tuples."""
    cleaned = _strip_dates_urls_citations(text)
    if not cleaned.strip():
        return []
    found: List[Tuple[int, str, Tuple[str, ...], str]] = []
    occupied: List[Tuple[int, int]] = []

    def _overlaps(start: int, end: int) -> bool:
        return any(not (end <= s or start >= e) for s, e in occupied)

    def _claim(start: int, end: int) -> None:
        occupied.append((start, end))

    # 1. Time ranges with Uhr or HH:MM.
    for match in _TIME_COLON_RANGE_RE.finditer(cleaned):
        if _overlaps(*match.span()):
            continue
        _claim(*match.span())
        h1, m1, h2, m2 = match.groups()
        found.append((match.start(), f"{h1}:{m1}", (_format_time_key(h1, m1),), "time"))
        found.append((match.start() + 1, f"{h2}:{m2}", (_format_time_key(h2, m2),), "time"))

    for match in _TIME_UHR_RANGE_RE.finditer(cleaned):
        if _overlaps(*match.span()):
            continue
        _claim(*match.span())
        h1, m1, h2, m2 = match.groups()
        s1 = f"{h1}:{m1} Uhr" if m1 else f"{h1} Uhr"
        s2 = f"{h2}:{m2} Uhr" if m2 else f"{h2} Uhr"
        found.append((match.start(), s1, (_format_time_key(h1, m1),), "time"))
        found.append((match.start() + 1, s2, (_format_time_key(h2, m2),), "time"))

    for match in _TIME_COLON_RE.finditer(cleaned):
        if _overlaps(*match.span()):
            continue
        _claim(*match.span())
        h, m, uhr = match.groups()
        surface = f"{h}:{m} Uhr" if uhr else f"{h}:{m}"
        found.append((match.start(), surface, (_format_time_key(h, m),), "time"))

    for match in _TIME_UHR_RE.finditer(cleaned):
        if _overlaps(*match.span()):
            continue
        _claim(*match.span())
        h, m = match.groups()
        surface = " ".join(match.group(0).split())
        found.append((match.start(), surface, (_format_time_key(h, m),), "time"))

    # 2. Numeric ranges with a shared trailing unit (e.g. "20 bis 25 °C", "6/2 °C").
    for match in _RANGE_MEASUREMENT_RE.finditer(cleaned):
        if _overlaps(*match.span()):
            continue
        num1, num2, raw_unit = match.groups()
        unit_key = _normalize_unit(raw_unit)
        if unit_key == "time":
            continue
        # Reject single-letter lowercase 'w' (e.g. "500w" srcset) unless exact 'W'/'Watt'.
        if raw_unit == "w":
            continue
        _claim(*match.span())
        unit_disp = " ".join(raw_unit.split())
        sep = "" if match.start(3) == match.end(2) else " "
        v1 = _normalize_number_variants(num1, unit_key)
        v2 = _normalize_number_variants(num2, unit_key)
        if v1:
            found.append((match.start(), f"{num1.strip()}{sep}{unit_disp}", v1, unit_key))
        if v2:
            found.append((match.start(2), f"{num2.strip()}{sep}{unit_disp}", v2, unit_key))

    # 3. Prefix currency forms (e.g. "€ 49", "$19.99", "EUR 25,00").
    for match in _PREFIX_CURRENCY_RE.finditer(cleaned):
        if _overlaps(*match.span()):
            continue
        _claim(*match.span())
        raw_unit, num = match.groups()
        unit_key = _normalize_unit(raw_unit)
        variants = _normalize_number_variants(num, unit_key)
        if variants:
            found.append((match.start(), " ".join(match.group(0).split()), variants, unit_key))

    # 4. Single measurements with trailing units.
    for match in _SINGLE_MEASUREMENT_RE.finditer(cleaned):
        if _overlaps(*match.span()):
            continue
        num, raw_unit = match.groups()
        unit_key = _normalize_unit(raw_unit)
        if unit_key == "time":
            continue
        if raw_unit == "w":
            continue
        _claim(*match.span())
        variants = _normalize_number_variants(num, unit_key)
        if variants:
            found.append((match.start(), " ".join(match.group(0).split()), variants, unit_key))

    found.sort(key=lambda item: item[0])
    return [(surface, variants, unit_key) for _, surface, variants, unit_key in found]


def _unit_compatible(unit_a: str, unit_b: str) -> bool:
    if unit_a == unit_b:
        return True
    return {unit_a, unit_b} == {"°", "°c"}


def _extract_bare_table_numbers(text: str) -> Tuple[frozenset, frozenset]:
    """Return bare numeric values in pipe-table cells and unit labels present in text."""
    cleaned = _strip_dates_urls_citations(text)
    unit_labels = frozenset(_normalize_unit(m.group(0)) for m in _UNIT_LABEL_RE.finditer(cleaned))
    if not unit_labels or "|" not in cleaned:
        return frozenset(), unit_labels
    bare_nums: set[str] = set()
    for line in cleaned.splitlines():
        if "|" not in line or _TABLE_RULE_RE.match(line):
            continue
        for cell in line.split("|"):
            match = _BARE_TABLE_NUM_RE.match(cell)
            if match and not _YEAR_ONLY_RE.fullmatch(match.group(1).strip()):
                bare_nums.update(_normalize_number_variants(match.group(1), ""))
    return frozenset(bare_nums), unit_labels


def find_ungrounded_measurements(
    answer: str, evidence: str, context: str = ""
) -> Tuple[str, ...]:
    """Return concrete unit-bearing measurements in ``answer`` absent from ``evidence`` + ``context``.

    Pure, deterministic, domain-agnostic. Handles spacing/comma/decimal variants,
    ranges (e.g. ``20 bis 25 °C``), temperature ``°``/``°C`` compatibility, and
    ``HH:MM``/``Uhr`` equivalences while ignoring calendar dates and ``[1]`` citations.
    """
    claimed = _extract_measurements(answer)
    if not claimed:
        return ()
    haystack = f"{evidence or ''}\n{context or ''}"
    backed_items = _extract_measurements(haystack)
    backed_pairs: set[Tuple[str, str]] = set()
    for _, variants, unit_key in backed_items:
        for num in variants:
            backed_pairs.add((num, unit_key))
            if unit_key == "°":
                backed_pairs.add((num, "°c"))
            elif unit_key == "°c":
                backed_pairs.add((num, "°"))
    bare_table_nums, table_units = _extract_bare_table_numbers(haystack)

    ungrounded: List[str] = []
    seen_keys: set[Tuple[str, str]] = set()
    for surface, variants, unit_key in claimed:
        canonical_unit = "°c" if unit_key == "°" else unit_key
        dedup_key = (variants[0], canonical_unit)
        if dedup_key in seen_keys:
            continue
        if any((num, unit_key) in backed_pairs for num in variants):
            continue
        if (unit_key != "time"
                and any(_unit_compatible(unit_key, u) for u in table_units)
                and any(num in bare_table_nums for num in variants)):
            continue
        seen_keys.add(dedup_key)
        ungrounded.append(surface)
    return tuple(ungrounded)


def _has_concrete_values_in_text(text: str) -> bool:
    """True when text contains concrete non-date numeric measurements or data cells."""
    if _extract_measurements(text):
        return True
    cleaned = _strip_dates_urls_citations(text)
    if "|" in cleaned:
        for line in cleaned.splitlines():
            if "|" not in line or _TABLE_RULE_RE.match(line):
                continue
            for cell in line.split("|"):
                match = _BARE_TABLE_NUM_RE.match(cell)
                if match and not _YEAR_ONLY_RE.fullmatch(match.group(1).strip()):
                    return True
    return False


def _query_terms_split(query: str) -> Tuple[Tuple[str, ...], frozenset]:
    """Return meaningful non-date query terms and any terms preceded by a place preposition."""
    raw = str(query or "")
    cleaned = _strip_dates_urls_citations(raw)
    location_terms: set[str] = set()
    for match in _LOCATION_PREP_RE.finditer(cleaned):
        folded = fold_text(match.group(1))
        if len(folded) >= 3 and folded not in _QUERY_STOPWORDS:
            location_terms.add(folded)
    terms: List[str] = []
    seen: set[str] = set()
    for token in re.findall(r"[A-Za-zÄÖÜäöüß0-9][A-Za-zÄÖÜäöüß0-9-]{2,}", cleaned):
        folded = fold_text(token)
        if folded.isdigit() or folded in _QUERY_STOPWORDS or folded in seen:
            continue
        seen.add(folded)
        terms.append(folded)
    return tuple(terms), frozenset(location_terms)


def _term_in_folded(term: str, folded_haystack: str) -> bool:
    if not term or not folded_haystack:
        return False
    prefix = term[:6] if len(term) >= 6 else term
    return prefix in folded_haystack


def _line_is_date_or_shell_label(line: str) -> bool:
    """True when a line contains only dates, weekdays, pipes, or bare section labels."""
    stripped = line.strip()
    if not stripped or _TABLE_RULE_RE.match(stripped):
        return True
    if _has_concrete_values_in_text(stripped):
        return False
    residual = _strip_dates_urls_citations(stripped)
    residual = _WEEKDAY_WORD_RE.sub(" ", residual)
    residual = re.sub(r"[\s|·•/\\\-–—,:;*()\[\]\"'„“«»]+", " ", residual).strip()
    if not residual:
        return True
    words = [fold_text(w) for w in re.findall(r"[A-Za-zÄÖÜäöüß0-9]+", residual)]
    if not words:
        return True
    if any(ch in stripped for ch in ".!?") and len(words) >= 5:
        return False
    non_label = [w for w in words if w not in _SHELL_LABEL_WORDS and not w.isdigit()]
    return len(non_label) <= 2 and len(words) <= 4 and not any(ch in stripped for ch in ".!?")


def _line_has_date_mention(line: str) -> bool:
    return bool(next(calendar_mentions(line), None) or _PARTIAL_DM_DATE_RE.search(line))


def _line_matches_target_dates(line: str, target_dm: frozenset) -> bool:
    if not target_dm:
        return _line_has_date_mention(line) or bool(_RELATIVE_DATE_CUE_RE.search(fold_text(line)))
    for day, _ in calendar_mentions(line):
        if f"{day.day}.{day.month}" in target_dm:
            return True
    for match in _PARTIAL_DM_DATE_RE.finditer(line):
        parts = match.group(0).rstrip(".").split(".")
        if len(parts) == 2 and f"{int(parts[0])}.{int(parts[1])}" in target_dm:
            return True
    return False


def _is_substantive_clause(text: str) -> bool:
    """True for a factual prose clause (not a bare date/navigation/label line)."""
    residual = _strip_dates_urls_citations(text)
    residual = _WEEKDAY_WORD_RE.sub(" ", residual)
    words = re.findall(r"[A-Za-zÄÖÜäöüß]{2,}", residual)
    if len(words) < 5:
        return False
    non_label = [w for w in words if fold_text(w) not in _SHELL_LABEL_WORDS]
    return len(non_label) >= 4 and (any(ch in text for ch in ".!?:") or len(non_label) >= 7)


@dataclass(frozen=True)
class SourceEvidence:
    """Deterministic assessment of whether a fetched page carries usable evidence."""

    substantive: bool
    reason: str
    cleaned_text: str
    content_chars: int
    query_term_hits: int
    has_concrete_values: bool
    evergreen_overview: bool


def assess_source_evidence(text: str, query: str) -> SourceEvidence:
    """Classify a fetched page's substance and evidence quality deterministically.

    Domain-agnostic: distinguishes chrome/off-topic boilerplate, empty dynamic
    date-header widget shells, and evergreen overview pages from pages with
    substantive factual evidence for ``query``.
    """
    cleaned = strip_page_chrome(text)
    content_chars = len(cleaned.strip())
    folded_cleaned = fold_text(cleaned)
    query_terms, location_terms = _query_terms_split(query)
    matched_terms = [term for term in query_terms if _term_in_folded(term, folded_cleaned)]
    query_term_hits = len(matched_terms)
    has_concrete_values = _has_concrete_values_in_text(cleaned)

    if not content_chars:
        return SourceEvidence(
            substantive=False,
            reason="boilerplate_or_offtopic",
            cleaned_text="",
            content_chars=0,
            query_term_hits=0,
            has_concrete_values=False,
            evergreen_overview=False,
        )

    raw_query = str(query or "")
    query_dates = frozenset(f"{day.day}.{day.month}" for day, _ in calendar_mentions(raw_query))
    for match in _PARTIAL_DM_DATE_RE.finditer(raw_query):
        parts = match.group(0).rstrip(".").split(".")
        if len(parts) == 2:
            query_dates = query_dates | {f"{int(parts[0])}.{int(parts[1])}"}
    query_is_dated = bool(query_dates) or bool(_RELATIVE_DATE_CUE_RE.search(fold_text(raw_query)))

    non_empty_lines = [line.strip() for line in cleaned.splitlines() if line.strip()]
    date_lines = [idx for idx, line in enumerate(non_empty_lines) if _line_has_date_mention(line)]

    # Check whether any date-referenced line carries concrete values or a factual clause
    # on that same line, or in the immediately following data/prose row (never borrowing
    # unrelated prose from a preceding overview paragraph or off-topic site notices).
    has_dated_facts = False
    for idx, line in enumerate(non_empty_lines):
        if not _line_matches_target_dates(line, query_dates):
            continue
        folded_line = fold_text(line)
        if _OFFTOPIC_NOTICE_RE.search(folded_line) and not _has_concrete_values_in_text(line):
            continue
        if _has_concrete_values_in_text(line):
            has_dated_facts = True
            break
        if _is_substantive_clause(line):
            # A bare relative word like "derzeit"/"aktuell" in an off-topic sentence
            # must match at least one query term to count as a dated fact.
            if query_dates or _line_has_date_mention(line) or not query_terms or any(
                _term_in_folded(term, folded_line) for term in query_terms
            ):
                has_dated_facts = True
                break
        if "|" in line:
            # For a pipe-table date header row, check the next non-rule table row(s).
            for next_idx in range(idx + 1, min(len(non_empty_lines), idx + 3)):
                nxt = non_empty_lines[next_idx]
                if _TABLE_RULE_RE.match(nxt):
                    continue
                if "|" in nxt and _has_concrete_values_in_text(nxt):
                    has_dated_facts = True
                break
            if has_dated_facts:
                break
            continue
        if idx + 1 < len(non_empty_lines):
            nxt = non_empty_lines[idx + 1]
            folded_nxt = fold_text(nxt)
            if (not _line_has_date_mention(nxt)
                    and not (_OFFTOPIC_NOTICE_RE.search(folded_nxt) and not _has_concrete_values_in_text(nxt))
                    and (_has_concrete_values_in_text(nxt)
                         or (not _line_is_date_or_shell_label(nxt) and _is_substantive_clause(nxt)))):
                has_dated_facts = True
                break

    # 1. Empty / JS-widget date shell detection (e.g. date headers + headings, zero values/prose).
    shell_lines = sum(1 for line in non_empty_lines if _line_is_date_or_shell_label(line))
    if date_lines and not has_dated_facts and not has_concrete_values:
        non_shell_lines = [line for line in non_empty_lines if not _line_is_date_or_shell_label(line)]
        non_shell_chars = sum(len(line) for line in non_shell_lines)
        if not non_shell_lines or (
            shell_lines / max(1, len(non_empty_lines)) >= 0.5 and non_shell_chars < 120
        ):
            return SourceEvidence(
                substantive=False,
                reason="empty_dynamic_shell",
                cleaned_text=cleaned,
                content_chars=content_chars,
                query_term_hits=query_term_hits,
                has_concrete_values=False,
                evergreen_overview=False,
            )

    # 2. Chrome-only / off-topic boilerplate detection.
    if content_chars < 20 and not has_concrete_values:
        return SourceEvidence(
            substantive=False,
            reason="boilerplate_or_offtopic",
            cleaned_text=cleaned,
            content_chars=content_chars,
            query_term_hits=query_term_hits,
            has_concrete_values=has_concrete_values,
            evergreen_overview=False,
        )

    non_location_terms = tuple(t for t in query_terms if t not in location_terms)
    non_location_hits = sum(1 for t in non_location_terms if _term_in_folded(t, folded_cleaned))

    if query_terms:
        if query_term_hits == 0 and not has_dated_facts:
            return SourceEvidence(
                substantive=False,
                reason="boilerplate_or_offtopic",
                cleaned_text=cleaned,
                content_chars=content_chars,
                query_term_hits=0,
                has_concrete_values=has_concrete_values,
                evergreen_overview=False,
            )
        if (location_terms and non_location_terms and non_location_hits == 0
                and not has_concrete_values and not has_dated_facts):
            return SourceEvidence(
                substantive=False,
                reason="boilerplate_or_offtopic",
                cleaned_text=cleaned,
                content_chars=content_chars,
                query_term_hits=query_term_hits,
                has_concrete_values=False,
                evergreen_overview=False,
            )
        if len(query_terms) >= 2 and query_term_hits == 1 and not has_concrete_values and not has_dated_facts:
            substantive_lines = [line for line in non_empty_lines if _is_substantive_clause(line)]
            body_hits = sum(
                1 for line in substantive_lines
                if any(_term_in_folded(term, fold_text(line)) for term in query_terms)
            )
            if (not substantive_lines or body_hits == 0
                    or (_OFFTOPIC_NOTICE_RE.search(folded_cleaned) and content_chars < 400)):
                return SourceEvidence(
                    substantive=False,
                    reason="boilerplate_or_offtopic",
                    cleaned_text=cleaned,
                    content_chars=content_chars,
                    query_term_hits=query_term_hits,
                    has_concrete_values=False,
                    evergreen_overview=False,
                )
        if (len(query_terms) >= 3 and (query_term_hits / len(query_terms)) < 0.5
                and not has_concrete_values and not has_dated_facts):
            return SourceEvidence(
                substantive=False,
                reason="boilerplate_or_offtopic",
                cleaned_text=cleaned,
                content_chars=content_chars,
                query_term_hits=query_term_hits,
                has_concrete_values=False,
                evergreen_overview=False,
            )

    # 3. Evergreen / overview-only page for a date-specific query (either explicit
    # evergreen/statistical cues or a multi-month seasonal table with >=4 distinct months
    # and no dated facts for the requested date).
    distinct_months = len(set(_MULTI_MONTH_WORD_RE.findall(folded_cleaned)))
    evergreen_overview = bool(
        query_is_dated
        and not has_dated_facts
        and (_EVERGREEN_OVERVIEW_RE.search(folded_cleaned) or distinct_months >= 4)
    )
    if evergreen_overview:
        return SourceEvidence(
            substantive=True,
            reason="evergreen_overview",
            cleaned_text=cleaned,
            content_chars=content_chars,
            query_term_hits=query_term_hits,
            has_concrete_values=has_concrete_values,
            evergreen_overview=True,
        )

    return SourceEvidence(
        substantive=True,
        reason="ok",
        cleaned_text=cleaned,
        content_chars=content_chars,
        query_term_hits=query_term_hits,
        has_concrete_values=has_concrete_values,
        evergreen_overview=False,
    )


def annotate_evergreen_excerpt(text: str) -> str:
    """Annotate an evergreen overview excerpt so the model does not present it as dated data."""
    body = str(text or "").strip()
    prefix = "[Hinweis: Allgemeine Übersichtsseite ohne belegte Angaben zum gefragten Datum.]"
    if not body or body.startswith(prefix):
        return body
    return f"{prefix}\n{body}"


def source_quality_note(assessments: Sequence[Tuple[str, SourceEvidence]]) -> str:
    """Build a concise German quality hint when fetched web sources lack dated/concrete data."""
    notes: List[str] = []
    for label, ev in assessments:
        if not ev.substantive and ev.reason == "empty_dynamic_shell":
            notes.append(
                f"{label} enthält nur Datumsüberschriften oder leere Tabellen ohne konkrete Werte "
                "(vermutlich dynamisch geladen)."
            )
        elif not ev.substantive:
            notes.append(f"{label} enthält nur allgemeine Seitenhinweise/Navigation ohne Sachinhalt.")
        elif ev.evergreen_overview:
            notes.append(
                f"{label} ist eine allgemeine Übersichtsseite ohne belegte Angaben zum gefragten Datum."
            )
    if not notes:
        return ""
    return (
        "[Quellenprüfung]\n"
        + "\n".join(f"- {line}" for line in notes)
        + "\nÜbernimm keine fehlenden Werte und stelle allgemeine Übersichtsangaben nicht als "
        "belegte Daten für ein bestimmtes Datum dar."
    )


def grounded_repair_prompt(
    question: str,
    ungrounded: Sequence[str],
    *,
    evidence: str = "",
    source_count: int = 0,
) -> str:
    """Build one bounded German repair prompt for ungrounded numeric claims."""
    missing = ", ".join(str(item) for item in ungrounded if str(item).strip())
    if source_count > 0:
        allowed = ", ".join(f"[{i}]" for i in range(1, int(source_count) + 1))
        cite_rule = f"Erlaubte Belegnummern sind ausschließlich {allowed}; nutze keine anderen Nummern."
    else:
        cite_rule = "Es liegen keine verifizierten Belege vor; verwende keine Belegnummern wie [1] oder [2]."
    excerpt = str(evidence or "").strip()[:6000]
    parts = [
        "Korrekturrunde zur Quellentreue:",
        f"Die folgenden konkreten Zahlenwerte aus deinem vorherigen Entwurf kommen in keiner "
        f"gelesenen Quelle vor und dürfen NICHT genannt werden: {missing}.",
        "Antworte neu und stütze dich ausschließlich auf tatsächlich gelesene, eindeutig belegte Angaben. "
        "Wenn die gelesenen Seiten keine konkreten Werte enthalten (z. B. nur allgemeine Übersichtsseiten "
        "oder leere dynamische Tabellen ohne Messwerte), sage das kurz und ehrlich ohne Zahlen zu schätzen.",
        cite_rule,
        f"Ursprüngliche Anfrage:\n{question}",
    ]
    if excerpt:
        parts.append(f"Tatsächlich gelesene Quellentexte:\n{excerpt}")
    else:
        parts.append("Tatsächlich gelesene Quellentexte:\n(keine verwertbaren Quellentexte)")
    return "\n\n".join(parts)


def ungrounded_fallback_answer(
    ungrounded: Sequence[str], *, has_sources: bool = False
) -> str:
    """Honest German refusal when a grounded repair still fails to back concrete figures."""
    del ungrounded
    if has_sources:
        return (
            "Konkrete Zahlen oder Messwerte konnte ich aus den gelesenen Seiten leider nicht "
            "belastbar belegen. Die abgerufenen Seiten lieferten nur allgemeine Übersichten oder "
            "unvollständige dynamische Ansichten ohne konkrete Angaben."
        )
    return (
        "Konkrete Angaben oder Werte konnte ich so leider nicht belastbar belegen, da keine "
        "verwertbaren Quellentexte mit konkreten Daten vorlagen."
    )


def _filter_chrome_passages(text: str) -> Tuple[str, ...]:
    """Split ``text`` into passages with chrome lines and menu runs removed verbatim."""
    raw = str(text or "").strip()
    if not raw:
        return ()
    passages = split_passages(raw)
    cleaned_passages: List[str] = []
    for passage in passages:
        lines = passage.split("\n")
        masked = _chrome_line_mask(lines)
        if not any(masked):
            cleaned_passages.append(passage)
            continue
        group: List[str] = []
        for line, is_chrome in zip(lines, masked):
            if is_chrome:
                if group:
                    piece = "\n".join(group).strip()
                    if piece:
                        cleaned_passages.append(piece)
                    group = []
            else:
                group.append(line)
        if group:
            piece = "\n".join(group).strip()
            if piece:
                cleaned_passages.append(piece)
    return tuple(cleaned_passages)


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
    if not text:
        return ""
    passages = _filter_chrome_passages(text)
    if not passages:
        return ""
    joined_all = "\n\n".join(passages)
    if len(joined_all) <= budget:
        return joined_all
    if len(passages) <= 1:
        return passages[0][:budget]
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
        return joined_all[:budget]
    return "\n\n".join(passages[index] for index in sorted(chosen))[:budget]
