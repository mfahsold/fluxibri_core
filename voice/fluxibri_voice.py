"""The split voice chain: the model-free server behind the same client.

``python -m voice.fluxibri_voice`` listens on the socket the Swift client already
knows and answers it with *workers* instead of an end-to-end speech model:

    utterance  ->  ASR worker   (Pi 5, :8086, vosk de-0.21)
    text       ->  brain         (gate :8091 -> jetson:gemma4-e2b, metered)
    answer     ->  TTS worker    (Pi 5, :8085, tiny-voca-de)  -> frames

Decision record: fluxibri_core/docs/decisions.md, "the voice chain splits"
(2026-12-01). Measured round trip of the parts: ear 0.78 s, brain 1.60 s,
mouth 0.11 s — 2.5 s end to end, every hop its own failure domain.

The client keeps everything it earned: the turn machine, the noise floors,
the word gate, the walkie-talkie endpointing. What it hears back is paced
frames at 48 kHz, which is all ``Message.frame`` ever promised.

Environment (defaults are the household as installed 2026-12-01):

    CHAIN_SOCKET         path of the unix socket   ($TMPDIR/voice.sock;
                         legacy name: HARU_SOCKET)
    GATE_URL             powergate base URL        (empty = standalone)
    GATE_MODEL           voice alias in the gate   (voice:chain; legacy:
                         HARU_GATE_MODEL)
    CHAIN_ASR            local | pi                (local: Parakeet on this
                         Mac's GPU, the Pi Vosk stays the per-turn fallback)
    ASR_URL              remote ASR worker         (http://pi.local:8086/asr)
    TTS_URL              TTS worker                (http://pi.local:8085/tts)
    CHAT_URL             chat endpoint             (http://127.0.0.1:8091/v1/chat/completions)
    CHAIN_MODEL          model routed by the gate  (jetson:gemma4-e2b)
    CHAIN_VOICE          DE-F | DE-M               (DE-F)
    CHAIN_PERSONA        system prompt override    (Günther, short)
    FLUXIBRI_CORE        fluxibri checkout          (this repository; override
                                                   only for a split development setup)
    FLUXIBRI_MEMORY      shared memory dir         (<core>/tasks/memory)
    NOTES_DIR            note sandbox for edits    (~/.fluxibri/notes)
"""

from __future__ import annotations

import array
import datetime as _datetime
import io
import json
import logging
import os
import re
import socket
import ssl
import struct
import subprocess
import sys
import threading
import time
import urllib.error
import urllib.parse
import urllib.request
import wave
from pathlib import Path

from .gate import Grant
from . import observability as obs
from fluxibri.prompts import (
    compose_voice_system_prompt,
    resolve_persona as _resolve_persona_prompt,
    voice_capability_only_prompt,
    voice_grounded_prompt,
    voice_tools_prompt,
)

logger = logging.getLogger("fluxibri_voice")

FRAME_SAMPLES = 4800            # 100 ms at 48 kHz, what the client's clock wants
STEP_MS = 100.0
SEND_PACE = 0.025               # frames leave at 4x realtime: buffer-friendly
FINAL_MAX_TOKENS = 220          # one or two spoken sentences, no essay
TOOL_CALL_MAX_TOKENS = 96       # a tool call is JSON, not a preamble
IN_RATE = 48000                 # the client speaks 48 kHz float32
ASR_RATE = 16000                # what Vosk wants to hear

AUDIO, START, PREPARE, UTTERANCE = 0x01, 0x02, 0x03, 0x04
HELLO, FRAME, TEXT, ASSETS, ERROR, READY, TRANSCRIPT, GRANT_MSG = 0x10, 0x11, 0x12, 0x13, 0x14, 0x15, 0x16, 0x17

CURRENT_DATE = _datetime.date.today()

# Loaded from prompts/ (with ~/.fluxibri/prompts/ override support); kept as
# module attributes for backwards compatibility while sessions resolve fresh
# prompts at runtime so date placeholders and file edits apply without restart.
DEFAULT_PERSONA = _resolve_persona_prompt(None, today=CURRENT_DATE)


def resolve_persona(value: str | None) -> str:
    """Resolve the configured persona ID via prompts/, preserving inline overrides."""
    return _resolve_persona_prompt(value)


PERSONA = resolve_persona(os.environ.get("CHAIN_PERSONA"))
GROUNDED_ANSWER_INSTRUCTION = voice_grounded_prompt()
PERSONA_TOOLS = voice_tools_prompt()

TOOL_SCHEMAS = [
    {"type": "function", "function": {
        "name": "web_search",
        "description": "Das Web absuchen. Formuliere eine konkrete Suchanfrage aus dem Gesprächskontext; bewahre vom Nutzer genannte Zeiträume und Jahre.",
        "parameters": {"type": "object", "properties": {
            "query": {"type": "string"},
            "max_results": {"type": "integer", "minimum": 1, "maximum": 8}},
            "required": ["query"]}}},
    {"type": "function", "function": {
        "name": "web_fetch",
        "description": "Eine Webseite als Text holen.",
        "parameters": {"type": "object", "properties": {
            "url": {"type": "string"}}, "required": ["url"]}}},
    {"type": "function", "function": {
        "name": "current_time",
        "description": "Aktuelle lokale Uhrzeit, Datum, Wochentag und Tageszeit.",
        "parameters": {"type": "object", "properties": {}}}},
    {"type": "function", "function": {
        "name": "power_status",
        "description": "Echte Energiedaten des Hauses vom Tor: PV, surplus, Tier, Freigaben, Modus.",
        "parameters": {"type": "object", "properties": {}}}},
    {"type": "function", "function": {
        "name": "memory_save",
        "description": "Dem Haus etwas merken (Dauer-Fakt) oder ein Ereignis ins Tagebuch.",
        "parameters": {"type": "object", "properties": {
            "text": {"type": "string"},
            "kind": {"type": "string", "enum": ["fact", "episode"]}},
            "required": ["text"]}}},
    {"type": "function", "function": {
        "name": "memory_search",
        "description": "Im Gedächtnis des Hauses nachschlagen.",
        "parameters": {"type": "object", "properties": {
            "query": {"type": "string"}}, "required": ["query"]}}},
    {"type": "function", "function": {
        "name": "note_list",
        "description": "Notizen auflisten.",
        "parameters": {"type": "object", "properties": {}}}},
    {"type": "function", "function": {
        "name": "note_read",
        "description": "Eine Notiz lesen.",
        "parameters": {"type": "object", "properties": {
            "name": {"type": "string"}}, "required": ["name"]}}},
    {"type": "function", "function": {
        "name": "note_write",
        "description": "Eine Notiz anlegen oder überschreiben (Text, kein Anhängen).",
        "parameters": {"type": "object", "properties": {
            "name": {"type": "string"},
            "text": {"type": "string"}}, "required": ["name", "text"]}}},
]

USER_AGENT = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) fluxibri-voice/1.0"
_CA_BUNDLE_CANDIDATES = (
    "/opt/homebrew/etc/ca-certificates/cert.pem",
    "/usr/local/etc/ca-certificates/cert.pem",
    "/etc/ssl/certs/ca-certificates.crt",
)


def _ssl_context() -> ssl.SSLContext:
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


TEMPORAL_RE = re.compile(
    r"\b(?:aktuell\w*|news|neuigkeiten|nachrichten|heute|morgen|"
    r"wochenende|weihnachtsm[äa]rkte?|m[äa]rkte?|veranstaltungen?|"
    r"termine?|öffnungszeiten|oeffnungszeiten|preise?|"
    r"dieses?\s+jahr|kommende?\w*)\b", re.IGNORECASE)
WEATHER_RE = re.compile(r"\b(?:wetter\w*|temperatur\w*|regen\w*|vorhersage)\b", re.IGNORECASE)
YEAR_RE = re.compile(r"(?<!\d)(?:19|20)\d{2}(?!\d)")
EXACT_DATE_RE = re.compile(
    r"\b(?:\d{1,2}\.\d{1,2}\.(?:(?:19|20)\d{2})?|(?:19|20)\d{2}-\d{1,2}-\d{1,2})\b")
SEARCH_NOISE_WORDS = frozenset(
    "heute heutige heutigen morgen morgige morgigen übermorgen uebermorgen "
    "gestern aktuell aktuelle aktuellen kommende kommenden nächste nächsten "
    "naechste naechsten offen offene offenen offener geöffnet geöffnete "
    "geöffneten geoeffnet geoeffnete gerade jetzt bitte mal noch denn schon "
    "welche welcher welches wann gibt haben sind findet statt".split())


def _fold_search_text(text: str) -> str:
    folded = str(text or "").casefold()
    for src, dst in (("ä", "ae"), ("ö", "oe"), ("ü", "ue"), ("ß", "ss")):
        folded = folded.replace(src, dst)
    return folded


def _search_anchors(query: str) -> list[str]:
    cleaned = YEAR_RE.sub(" ", EXACT_DATE_RE.sub(" ", str(query or "")))
    anchors: list[str] = []
    seen: set[str] = set()
    for token in re.findall(r"[A-Za-zÄÖÜäöüß]{4,}", cleaned):
        low = token.casefold()
        if low in SEARCH_NOISE_WORDS:
            continue
        folded = _fold_search_text(low)
        if folded not in seen:
            seen.add(folded)
            anchors.append(folded)
    return anchors


def _result_anchor_coverage(result: str, anchors: list[str]) -> float:
    if not anchors:
        return 1.0
    if not result or result in ("keine treffer", "suche: unlesbare antwort", "kein suchbegriff"):
        return 0.0
    haystack = _fold_search_text(result)
    return sum(1 for anchor in anchors if anchor in haystack) / len(anchors)


def _relaxed_search_queries(query: str) -> list[str]:
    base = search_query(query)
    if not base:
        return []
    candidates: list[str] = []

    def add(candidate: str) -> None:
        norm = search_query(candidate)
        if norm and norm != base and norm not in candidates:
            candidates.append(norm)

    year_match = YEAR_RE.search(base)
    year = year_match.group(0) if year_match else ""
    no_exact_date = search_query(EXACT_DATE_RE.sub(" ", base))
    # Preserve the year if it only lived inside an exact date like 09.12.2026.
    no_exact_with_year = (
        f"{no_exact_date} {year}".strip()
        if year and not YEAR_RE.search(no_exact_date) else no_exact_date
    )
    tokens = no_exact_with_year.split()
    without_noise = " ".join(
        t for t in tokens if t.casefold().strip(",.;:!?") not in SEARCH_NOISE_WORDS)
    add(without_noise)
    # German nouns/place names are capitalized: if adjectives/verbs still
    # poison Bing RSS, fall back to capitalized content words (+ year).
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


def grounded_search_query(query: str, heard: str, today=None) -> str:
    """Resolve relative time before a query leaves the house.

    Small models keep answering "current" questions with a year from their
    training data.  If the user asked for current information and did not
    name a year, we do not let the model silently choose one: an explicit
    stale year is replaced, and an absent year is added only for genuinely
    time-sensitive topics.  A user-supplied year is never touched.  Model-
    invented exact calendar dates (like "09.12.2026" when the user only said
    "morgen") are stripped because they break Bing RSS geo relevance.
    """
    today = today or _datetime.date.today()
    text = " ".join(str(query or "").split())
    user_text = " ".join(str(heard or "").split())
    if not EXACT_DATE_RE.search(user_text) and EXACT_DATE_RE.search(text):
        stripped = search_query(EXACT_DATE_RE.sub(" ", text))
        if stripped:
            obs.info(logger, "tool.query_date_stripped",
                     "model-invented exact calendar date stripped",
                     original=text, stripped=stripped)
            text = stripped
    if YEAR_RE.search(user_text):
        return text
    if WEATHER_RE.search(user_text + " " + text):
        # Weather forecasts perform worse on Bing RSS when a year is appended.
        return search_query(YEAR_RE.sub(" ", text)) if YEAR_RE.search(text) else text
    if not TEMPORAL_RE.search(user_text + " " + text):
        return text
    if YEAR_RE.search(text):
        replaced = YEAR_RE.sub(str(today.year), text)
        if replaced != text:
            obs.info(logger, "tool.query_year_corrected", "stale model year corrected",
                     original=text, grounded=replaced, current_year=today.year)
        return replaced
    grounded = (text + " " + str(today.year)).strip()
    obs.info(logger, "tool.query_year_added", "current year added to search",
             original=text, grounded=grounded, current_year=today.year)
    return grounded


def web_search(query: str, max_results: int = 5) -> str:
    """Bing's RSS output (`format=rss`) — real XML, no HTML scraping, no API
    key. DuckDuckGo turned to a 202-challenge page for non-JS clients
    (measured 2026-12-01); rule 7 forbids API *providers* for compute, but
    reading a public search feed with a GET is neither cloud nor fallback.
    The results are the web's words, not the model's, which is the point."""
    import xml.etree.ElementTree as ET
    query = search_query(query)
    if not query:
        return "kein suchbegriff"
    url = ("https://www.bing.com/search?q=" + urllib.parse.quote_plus(query)
           + "&format=rss&mkt=de-DE&setlang=de&cc=DE&count=10")
    request = urllib.request.Request(url, headers={"User-Agent": USER_AGENT})
    with urllib.request.urlopen(request, timeout=15.0, context=_ssl_context()) as response:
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
    return "\n".join(lines) if lines else "keine treffer"


def result_urls(search_result: str) -> list[str]:
    """All real result URLs from the numbered RSS text, deduplicated."""
    urls: list[str] = []
    for match in re.finditer(r"https?://[^\s]+", str(search_result or "")):
        url = match.group(0).rstrip(".,);")
        if url and url not in urls:
            urls.append(url)
    return urls


def top_result_url(search_result: str) -> str:
    """First real result URL from the numbered RSS text, nothing invented."""
    urls = result_urls(search_result)
    return urls[0] if urls else ""


def search_with_source(query: str, max_results: int = 5) -> str:
    """Search, verify topic relevance, and read the best reachable hit.

    Bing RSS falls back to unrelated geo results when over-specific temporal
    tokens ("morgen", "09.12.2026") yield no literal match.  If key query
    anchors are missing from the results, retry once with a relaxed query
    before fetching.  Try up to 3 result URLs so a single bot wall or TLS
    quirk does not throw away a working search.
    """
    result = web_search(query, max_results)
    anchors = _search_anchors(query)
    best_score = _result_anchor_coverage(result, anchors)
    if best_score < 1.0:
        for relaxed in _relaxed_search_queries(query):
            try:
                candidate = web_search(relaxed, max_results)
            except Exception as error:
                obs.warning(logger, "tool.search_relax_failed",
                            "relaxed fallback search failed",
                            query=relaxed, error=repr(error))
                continue
            score = _result_anchor_coverage(candidate, anchors)
            if score > best_score:
                obs.info(logger, "tool.search_relaxed",
                         "search query relaxed for better relevance",
                         original_query=query, relaxed_query=relaxed,
                         before_score=round(best_score, 2),
                         after_score=round(score, 2))
                result = candidate
                best_score = score
                if best_score >= 1.0:
                    break
    urls = result_urls(result)[:3]
    if not urls:
        return result
    for url in urls:
        try:
            source = web_fetch(url, 3500).strip()
        except Exception as error:
            obs.warning(logger, "tool.source_fetch_failed",
                        "search result source could not be read", url=url,
                        error=repr(error))
            continue
        if not source:
            continue
        obs.info(logger, "tool.source_fetched", "top search result read",
                 url=url, chars=len(source))
        return result + "\n\nQuelle: " + url + "\n" + source
    return result


def web_fetch(url: str, max_chars: int = 1500) -> str:
    if not url.startswith(("http://", "https://")):
        return "Fehler: nur http(s)"
    request = urllib.request.Request(url, headers={"User-Agent": USER_AGENT})
    with urllib.request.urlopen(request, timeout=15.0, context=_ssl_context()) as response:
        raw = response.read(400_000).decode("utf-8", "replace")
    from html.parser import HTMLParser

    class Text(HTMLParser):
        def __init__(self):
            super().__init__(convert_charrefs=True)
            self.parts, self._skip = [], 0

        def handle_starttag(self, tag, attrs):
            if tag in ("script", "style", "nav", "footer"):
                self._skip += 1

        def handle_endtag(self, tag):
            if tag in ("script", "style", "nav", "footer") and self._skip:
                self._skip -= 1

        def handle_data(self, data):
            if not self._skip and data.strip():
                self.parts.append(data.strip())

    parser = Text()
    parser.feed(raw)
    return " ".join(parser.parts)[:max_chars]


def safe_note_name(name: str) -> str:
    """The edit sandbox is a name game: no paths, no parents, always .md."""
    name = str(name).strip().lower().replace(" ", "-")
    name = "".join(ch for ch in name if ch.isalnum() or ch in "-_.äöüß")
    name = name.strip("._") or "notiz"
    return (name[:40] + ".md").replace("..", "-")


class WorkerError(Exception):
    pass


class ClientGone(Exception):
    """The listener left mid-sentence; the session ends, the turn dies,
    the process and the grant cleanup continue as if asked politely."""


class VoiceFailure(Exception):
    """A stage failed in a way the household can act on.

    ``code`` is stable for logs/automation, ``message`` is safe to show and
    speak.  The technical detail stays in the log.
    """

    def __init__(self, code: str, message: str, *, stage: str,
                 detail: str = "", retryable: bool = False,
                 hint: str = ""):
        super().__init__(detail or message)
        self.code = code
        self.message = message
        self.stage = stage
        self.detail = detail or message
        self.retryable = retryable
        self.hint = hint

    def payload(self) -> dict:
        body = {"reason": self.stage, "stage": self.stage, "code": self.code,
                "message": self.message, "detail": self.detail,
                "retryable": self.retryable}
        if self.hint:
            body["hint"] = self.hint
        body.update(obs.context())
        return body


def post_bytes(url: str, body: bytes, ctype: str, timeout: float) -> bytes:
    request = urllib.request.Request(url, data=body, headers={"content-type": ctype})
    with urllib.request.urlopen(request, timeout=timeout) as response:
        return response.read()


def post_json(url: str, payload: dict, timeout: float) -> dict:
    body = json.dumps(payload).encode("utf-8")
    raw = post_bytes(url, body, "application/json", timeout)
    return json.loads(raw or b"{}")


def pcm16_from_float32(raw: bytes) -> bytes:
    """Client audio (float32 mono) to the int16 both workers understand."""
    samples = array.array("f")
    samples.frombytes(raw[: len(raw) - len(raw) % 4])
    out = array.array("h")
    for value in samples:
        if value > 1.0:
            value = 1.0
        elif value < -1.0:
            value = -1.0
        out.append(int(value * 32767.0))
    return out.tobytes()


def wav_bytes(pcm: bytes, rate: int) -> bytes:
    buffer = io.BytesIO()
    with wave.open(buffer, "wb") as handle:
        handle.setnchannels(1)
        handle.setsampwidth(2)
        handle.setframerate(rate)
        handle.writeframes(pcm)
    return buffer.getvalue()


def wav_pcm16(raw: bytes) -> tuple[bytes, int]:
    with wave.open(io.BytesIO(raw), "rb") as handle:
        if handle.getnchannels() != 1 or handle.getsampwidth() != 2:
            raise WorkerError("TTS returned %dch/%d-bit, expected mono 16-bit"
                              % (handle.getnchannels(), handle.getsampwidth() * 8))
        return handle.readframes(handle.getnframes()), handle.getframerate()


def downsample_int16(pcm: bytes, src_rate: int, dst_rate: int) -> bytes:
    """Boxcar decimation, integer ratio exact (48k -> 16k = average of 3).

    Vosk answers an honest 48k feed with silence (measured 2026-12-01:
    same clip, 24k -> text, 48k -> ""); its native 16 kHz works best, so
    the client's audio is brought down to what the ear was trained on.
    """
    if src_rate % dst_rate:
        raise WorkerError("boxcar needs an integer ratio, got %d -> %d" % (src_rate, dst_rate))
    step = src_rate // dst_rate
    src = array.array("h")
    src.frombytes(pcm)
    out = array.array("h")
    for start in range(0, len(src) - step + 1, step):
        total = 0
        for offset in range(step):
            total += src[start + offset]
        out.append(total // step)
    return out.tobytes()


def resample_to_48k(pcm: bytes, rate: int) -> bytes:
    """Linear interpolation, good enough for speech and free of dependencies.

    TTS runs at 24 kHz. The common 2:1 case is special-cased to one pass
    without a float position or two min() calls per sample; all other rates
    keep the original path. Both are measured against the generic form by
    ``ResampleTests``.
    """
    if rate == IN_RATE:
        return pcm
    src = array.array("h")
    src.frombytes(pcm)
    if not src:
        return b""
    if rate * 2 == IN_RATE:
        dst = array.array("f")
        last = len(src) - 1
        for index, left in enumerate(src):
            right = src[index + 1] if index < last else left
            dst.append(left / 32767.0)
            dst.append(((left + right) * 0.5) / 32767.0)
        return dst.tobytes()
    # position walks the SOURCE (seconds x src rate), never the destination:
    # an inverted factor once made every second half of an answer pure DC
    count = int(len(src) * IN_RATE / rate)
    dst = array.array("f")
    for index in range(count):
        position = index * rate / IN_RATE
        left = min(int(position), len(src) - 1)
        right = min(left + 1, len(src) - 1)
        weight = position - left
        dst.append((src[left] * (1.0 - weight) + src[right] * weight) / 32767.0)
    return dst.tobytes()


class LocalEar:
    """Parakeet on this machine's GPU, in the worker process the upstream server uses.

    The protocol is the worker's own: u32 LE byte length, then that many
    float32 mono samples at 48 kHz, and one JSON line back. The deadline is
    the 2026-12-01 lesson (ASR deadline, not nurse): a starving worker is
    killed, the turn falls back to the Pi, the conversation lives.
    """

    LOAD_SECONDS = 60.0         # model load + warm-up before {"ok": true}

    # A failed local start must not spend the same load timeout on every
    # turn. The Pi is the working ear; retry the local one only after a
    # cooldown so one bad boot does not tax the whole conversation.
    RETRY_SECONDS = 60.0

    def __init__(self, timeout: float = 10.0):
        self.timeout = timeout
        self.proc = None
        self.dead = False
        self.retry_at = 0.0

    def _line(self, seconds: float) -> dict | None:
        answer = {}

        def read():
            try:
                line = self.proc.stdout.readline()
                answer["obj"] = json.loads(line) if line else None
            except (ValueError, OSError):
                answer["obj"] = None

        reader = threading.Thread(target=read, daemon=True)
        reader.start()
        reader.join(seconds)
        if reader.is_alive():
            return None          # caller kills: the read thread dies with the pipe
        return answer.get("obj")

    def _ensure(self) -> bool:
        if self.dead:
            return False
        if self.proc is not None and self.proc.poll() is None:
            return True
        if time.monotonic() < self.retry_at:
            return False
        try:
            self.proc = subprocess.Popen(
                [sys.executable, "-m", "voice.asr_worker_process"],
                stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                # Ctrl+C in talk.sh's foreground must not traceback through
                # the worker's pipes; the parent's exit closes them anyway
                # (field log 2026-12-02: KeyboardInterrupt dump in the session log)
                start_new_session=True)
        except OSError as error:
            obs.warning(logger, "asr.local_start_failed",
                        "local ASR cannot start; using Pi",
                        error=repr(error), retry_in_s=self.RETRY_SECONDS)
            self.retry_at = time.monotonic() + self.RETRY_SECONDS
            return False
        started = time.monotonic()
        if self._line(self.LOAD_SECONDS) is None:
            obs.warning(logger, "asr.local_load_timeout",
                        "local ASR did not load; using Pi",
                        timeout_s=self.LOAD_SECONDS,
                        duration_ms=round((time.monotonic() - started) * 1000),
                        retry_in_s=self.RETRY_SECONDS)
            self._kill()
            self.retry_at = time.monotonic() + self.RETRY_SECONDS
            return False
        obs.info(logger, "asr.local_ready", "local ASR worker ready",
                 duration_ms=round((time.monotonic() - started) * 1000),
                 pid=getattr(self.proc, "pid", None))
        self.retry_at = 0.0
        return True

    def _kill(self) -> None:
        if self.proc is not None:
            try:
                self.proc.kill()
            except OSError:
                pass
            self.proc = None

    def transcribe(self, float_bytes: bytes) -> str | None:
        """None means: no words from this ear this turn — caller decides."""
        if not self._ensure():
            return None
        try:
            self.proc.stdin.write(struct.pack("<I", len(float_bytes)) + float_bytes)
            self.proc.stdin.flush()
        except OSError:
            self._kill()
            return self.transcribe(float_bytes) if not self.dead else None
        obj = self._line(self.timeout)
        if obj is None:
            obs.warning(logger, "asr.local_timeout",
                        "local ASR exceeded deadline; turn goes to Pi",
                        timeout_s=self.timeout,
                        retry_in_s=self.RETRY_SECONDS)
            self._kill()
            self.retry_at = time.monotonic() + self.RETRY_SECONDS
            return None
        if obj.get("error"):
            obs.warning(logger, "asr.local_worker_error",
                        "local ASR worker returned an error",
                        error=obj.get("error"))
        return (obj.get("text") or "").strip()


def _memory_store():
    """The SAME store ask.py and agent_loop write to — one journal, no fork.

    Since Günther lives in this checkout, resolve its root from __file__;
    an installed package may still point FLUXIBRI_CORE at another checkout.
    """
    import importlib.util
    core = os.environ.get("FLUXIBRI_CORE") or str(Path(__file__).resolve().parents[1])
    spec = importlib.util.spec_from_file_location("fluxibri_memory",
                                                  os.path.join(core, "harness", "memory.py"))
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    root = os.environ.get("FLUXIBRI_MEMORY") or os.path.join(core, "tasks", "memory")
    return module.Memory(root)


class ChainServer:
    """One client at a time, like the model server was.

    A session-service started runtime receives the already acquired lease via
    ``CHAIN_EXTERNAL_GRANT_ID``.  Standalone development keeps the historical
    ``GATE_URL`` behaviour.  In both cases the grant object is only the lease
    handle: policy remains in Powergate.
    """

    def __init__(self, path: str):
        self.path = path
        self.active_grant = None
        self.external_grant = bool(os.environ.get("CHAIN_EXTERNAL_GRANT_ID"))
        self.external_session_id = os.environ.get("FLUXIBRI_SESSION_ID", "")
        self.legacy_grant = self.external_session_id == ""
        self.control_socket = os.environ.get("FLUXIBRI_CONTROL_SOCKET", "")
        self.session_service_grant_id = os.environ.get("CHAIN_EXTERNAL_GRANT_ID", "")
        self.session_id = ""
        self.current_turn_id = ""
        self._client_started = False
        self.turn_count = 0
        # placement follows measurement, not wish (docs/decisions.md, 2026-12-01):
        # the Mac's GPU wins the ear when it is actually free; while it is
        # swap-bound the Pi ear is equal or better, and the fallback covers
        # both worlds without a config change mid-conversation.
        self.asr_mode = os.environ.get("CHAIN_ASR", "local").strip().lower()
        if self.asr_mode == "auto":
            self.asr_mode = "local"
        self.ear = LocalEar()
        self.asr_url = os.environ.get("ASR_URL", "http://pi.local:8086/asr")
        self.tts_url = os.environ.get("TTS_URL", "http://pi.local:8085/tts")
        self.chat_url = os.environ.get("CHAT_URL", "http://127.0.0.1:8091/v1/chat/completions")
        self.model = os.environ.get("CHAIN_MODEL", "jetson:gemma4-e2b")
        self.voice = os.environ.get("CHAIN_VOICE", "DE-F")
        self.lock = __import__("threading").Lock()
        self.gate_url = os.environ.get("GATE_URL", "").rstrip("/")
        self.notes_dir = os.environ.get(
            "NOTES_DIR", os.path.expanduser("~/.fluxibri/notes"))
        self.grant_seconds = 0
        self._memory = None
        self.history = []          # (user, assistant) pairs of THIS session
        self.harness = os.environ.get("CHAIN_HARNESS", "pi").strip().lower()
        if self.harness not in ("pi", "chat"):
            raise ValueError("CHAIN_HARNESS must be 'pi' or 'chat'")
        self.pi_session = None
        self.pi_tool_bridge = None
        self.active_grant = None   # what a SIGTERM still owes the gate
        self._last_answered = None  # (transcript, monotonic) for the echo window

    # -- framing ----------------------------------------------------------
    def send(self, conn: socket.socket, kind: int, payload: bytes) -> None:
        header = struct.pack("<BI", kind, len(payload))
        with self.lock:
            try:
                conn.sendall(header + payload)
            except OSError:
                raise           # writer's caller decides; never spin into the void

    def send_json(self, conn, kind, obj) -> None:
        self.send(conn, kind, json.dumps(obj).encode("utf-8"))

    def send_failure(self, conn, failure: VoiceFailure,
                     event_name: str = "client.error", **fields) -> None:
        """Tell the client what broke, with a stable code and a next step."""
        obs.error(logger, event_name, failure.message,
                  code=failure.code, stage=failure.stage,
                  detail=failure.detail, retryable=failure.retryable, **fields)
        self.send_json(conn, ERROR, failure.payload())

    @staticmethod
    def _recv_exact(conn: socket.socket, count: int) -> bytes:
        chunks = []
        while count:
            data = conn.recv(count)
            if not data:
                raise ConnectionError("client closed")
            chunks.append(data)
            count -= len(data)
        return b"".join(chunks)

    def read_message(self, conn) -> tuple[int, bytes] | None:
        try:
            header = self._recv_exact(conn, 5)
            kind, length = struct.unpack("<BI", header)
            return kind, self._recv_exact(conn, length)
        except (ConnectionError, OSError):
            # A reset/refused socket is a disconnect, not a server failure.
            # The session loop must reach its grant cleanup for this.
            return None

    def renew_session_service(self, activity: str) -> dict:
        """Ask the session owner to renew the grant; fail closed on all errors."""
        if not self.external_grant:
            return {"power": "standalone"}
        if not self.control_socket:
            return {"power": "unavailable", "reason": "missing control socket"}
        try:
            from fluxibri.api import ControlClient
            client = ControlClient(Path(self.control_socket), timeout=8.0)
            if activity == "turn_started":
                return client.call("session.renew",
                                   session_id=self.external_session_id)
            client.call("session.activity", session_id=self.external_session_id,
                        activity=activity)
            return client.call("session.get",
                               session_id=self.external_session_id)
        except Exception as error:
            obs.error(logger, "session_owner.unreachable",
                      "session owner did not renew the voice lease",
                      error=repr(error), activity=activity)
            return {"lifecycle": "failed", "power": "revoked",
                    "failure": {"code": "session_owner_unreachable",
                                "detail": repr(error)}}

    # -- session ----------------------------------------------------------
    def serve_client(self, conn: socket.socket) -> None:
        session_id = self.external_session_id or obs.new_id("s")
        self.session_id = session_id
        with obs.bind(session_id=session_id, turn_id=None):
            started = time.monotonic()
            obs.info(logger, "session.open", "client connected",
                     socket=self.path)
            try:
                self._serve_session(conn, started)
            except (ConnectionError, OSError) as error:
                fields = {"error": repr(error),
                          "duration_ms": round(
                              (time.monotonic() - started) * 1000),
                          "turns": getattr(self, "turn_count", 0)}
                if not getattr(self, "turn_count", 0) and not getattr(
                        self, "_client_started", False):
                    obs.debug(logger, "session.probe", "readiness probe",
                              **fields)
                else:
                    obs.warning(logger, "session.disconnected",
                                "client connection lost", **fields)
            finally:
                self._stop_pi()
                grant = getattr(self, "active_grant", None)
                if grant is not None:
                    try:
                        grant.end()
                    except Exception as error:
                        obs.error(logger, "grant.release_failed",
                                  "power grant could not be released",
                                  error=repr(error))
                self.active_grant = None
                obs.info(logger, "session.end", "session ended",
                         duration_ms=round((time.monotonic() - started) * 1000),
                         turns=getattr(self, "turn_count", 0))

    def _serve_session(self, conn, started: float) -> None:
        try:
            self.send_json(conn, ASSETS, {})
        except OSError:
            obs.debug(logger, "session.probe", "readiness probe, no start")
            return
        message = self.read_message(conn)
        if message is None:
            obs.debug(logger, "session.probe", "readiness probe, no start")
            return
        kind, payload = message
        if kind != START:
            obs.warning(logger, "protocol.expected_start",
                        "first client message was not START",
                        kind=kind, expected=START)
            self.send_failure(conn, VoiceFailure(
                "protocol_expected_start",
                "Der Sprachclient hat die Sitzung falsch begonnen.",
                stage="protocol", detail="kind=0x%02x" % kind,
                hint="Starte fluxibri voice neu."))
            return
        self._client_started = True
        obs.info(logger, "session.start", "client sent START",
                 payload_bytes=len(payload))

        external_grant_id = os.environ.get("CHAIN_EXTERNAL_GRANT_ID", "")
        if external_grant_id:
            grant = Grant(os.environ.get("GATE_URL", ""),
                          os.environ.get("GATE_MODEL", "voice:chain"))
            grant.grant_id = external_grant_id
            grant.seconds_left = int(os.environ.get("CHAIN_EXTERNAL_GRANT_SECONDS", "0"))
        else:
            grant = Grant.from_env()
        # Only a standalone runtime owns a grant.  A session-service runtime
        # receives a renewal handle and must never release the lease itself.
        self.active_grant = grant if self.legacy_grant else None
        if external_grant_id:
            # Session service is the lease owner; announce its decision, then
            # continue through the shared handshake and turn loop.
            self.send_json(conn, GRANT_MSG, {
                "state": "granted", "seconds_left": grant.seconds_left,
                "grant_id": grant.grant_id})
            obs.info(logger, "grant.external", "using session-service grant",
                     grant_id=grant.grant_id,
                     seconds_left=grant.seconds_left)
        if grant is not None and self.legacy_grant:
            grant_started = time.monotonic()
            ok, reason = grant.start()
            obs.info(logger, "grant.start",
                     "power grant accepted" if ok else "power grant refused",
                     granted=ok, reason=reason,
                     grant_id=getattr(grant, "grant_id", ""),
                     duration_ms=round((time.monotonic() - grant_started) * 1000))
            if not ok:
                self.send_json(conn, GRANT_MSG, {"state": "refused",
                                                 "reason": reason})
                reason_lower = str(reason).lower()
                if "one voice" in reason_lower or "busy" in reason_lower:
                    failure = VoiceFailure(
                        "power_busy",
                        "Es spricht schon jemand mit dem Haus.",
                        stage="power", detail=reason, retryable=True,
                        hint="Warte, bis die andere Sitzung endet.")
                else:
                    failure = VoiceFailure(
                        "power_insufficient",
                        "Die Sonne reicht gerade nicht.",
                        stage="power", detail=reason, retryable=True,
                        hint="Versuche es bei mehr Überschuss noch einmal.")
                self.send_failure(conn, failure)
                return
            self.send_json(conn, GRANT_MSG, {
                "state": "granted",
                "seconds_left": grant.seconds_left})
        self.history = []           # one conversation, one memory
        self.turn_count = 0
        if self.harness == "pi":
            try:
                self._start_pi()
            except Exception as error:
                self.send_failure(conn, VoiceFailure(
                    "pi_unavailable",
                    "Der gemeinsame lokale Assistent ist gerade nicht verfügbar.",
                    stage="brain", detail=repr(error), retryable=True,
                    hint="Prüfe Pi, das interactive-Profil und Powergate."),
                    event_name="pi.start_failed")
                return
        self.send_json(conn, HELLO, {"frame_samples": FRAME_SAMPLES,
                                     "step_ms": STEP_MS,
                                     "session_id": self.session_id})
        obs.info(logger, "session.ready", "client may speak",
                 frame_samples=FRAME_SAMPLES, step_ms=STEP_MS)

        while True:
            message = self.read_message(conn)
            if message is None:
                obs.info(logger, "session.client_closed",
                         "client closed the socket")
                break
            kind, payload = message
            if kind == UTTERANCE:
                if not self.handle_utterance(conn, payload, grant):
                    break
            elif kind == AUDIO:
                pass                # the client's turn machine owns VAD
            elif kind == ERROR:
                obs.warning(logger, "client.error_message",
                            "client reported an error",
                            payload=payload[:300].decode("utf-8", "replace"))
                break

    def handle_utterance(self, conn, raw: bytes, grant) -> bool:
        """Ear -> brain -> mouth, one turn. False ends the session.

        A turn has its own correlation id.  Every stage records its outcome
        before the next begins, so an empty transcript and a dead ASR no
        longer look like the same silent second in the log.
        """
        self.turn_count = getattr(self, "turn_count", 0) + 1
        turn_id = obs.new_id("t")
        self.current_turn_id = turn_id
        with obs.bind(turn_id=turn_id):
            started = time.monotonic()
            obs.info(logger, "turn.start", "user utterance received",
                     turn=self.turn_count, audio_bytes=len(raw),
                     audio_seconds=round(len(raw) / 4 / IN_RATE, 3))
            if self.external_grant and not self.legacy_grant:
                owner = self.renew_session_service("turn_started")
                if owner.get("power") == "revoked" or owner.get("lifecycle") == "failed":
                    reason = (owner.get("failure") or {}).get("detail", "session owner unavailable")
                    self.send_json(conn, GRANT_MSG,
                                   {"state": "revoked", "reason": reason})
                    self.send_failure(conn, VoiceFailure(
                        "power_revoked" if owner.get("power") == "revoked"
                        else "session_owner_unreachable",
                        "Die Energiefreigabe ist nicht verfügbar. Wir beenden das Gespräch.",
                        stage="power", detail=reason, retryable=True))
                    return False
                self.send_json(conn, GRANT_MSG, {
                    "state": "granted", "seconds_left": owner.get("seconds_left", 0)})
                self.grant_seconds = int(owner.get("seconds_left", 0))
            elif grant is not None and self.legacy_grant:
                ok, reason = grant.renew()
                obs.info(logger, "grant.renew", "power grant renewed"
                         if ok else "power grant revoked",
                         renewed=ok, reason=reason,
                         seconds_left=grant.seconds_left)
                if not ok:
                    self.send_json(conn, GRANT_MSG,
                                   {"state": "revoked", "reason": reason})
                    self.send_failure(conn, VoiceFailure(
                        "power_revoked",
                        "Die Sonne reicht nicht mehr. Wir sprechen bald weiter.",
                        stage="power", detail=reason, retryable=True))
                    return False
                self.send_json(conn, GRANT_MSG, {
                    "state": "granted",
                    "seconds_left": grant.seconds_left})
                self.grant_seconds = grant.seconds_left

            asr_started = time.monotonic()
            try:
                heard = self.hear(raw)
            except VoiceFailure as failure:
                self.send_failure(
                    conn, failure, event_name="asr.failed",
                    duration_ms=round((time.monotonic() - asr_started) * 1000))
                return True
            except (OSError, ValueError, WorkerError) as error:
                failure = VoiceFailure(
                    "asr_failed",
                    "Die Spracherkennung ist gerade nicht erreichbar.",
                    stage="asr", detail=repr(error), retryable=True,
                    hint="Prüfe den lokalen ASR-Prozess und den Pi unter :8086.")
                self.send_failure(
                    conn, failure, event_name="asr.failed",
                    duration_ms=round((time.monotonic() - asr_started) * 1000))
                return True
            asr_ms = round((time.monotonic() - asr_started) * 1000)
            if not heard:
                # Not a critical failure, but an explicit outcome.  This is
                # the branch that used to look exactly like a dead model.
                obs.warning(logger, "asr.empty", "ASR heard no words",
                            duration_ms=asr_ms, audio_bytes=len(raw))
                self.send_json(conn, ERROR, {
                    "reason": "asr", "code": "asr_no_speech",
                    "message": "Ich habe keine Sprache erkannt.",
                    "detail": "ASR returned an empty transcript",
                    "retryable": True,
                    "session_id": getattr(self, "session_id", ""),
                    "turn_id": turn_id,
                })
                return True
            if self._should_drop_duplicate(heard, time.monotonic()):
                obs.info(logger, "turn.dropped_echo",
                         "same sentence was already answered",
                         transcript=heard)
                return True
            self.send(conn, TRANSCRIPT, heard.encode("utf-8"))
            if self.external_grant and not self.legacy_grant:
                try:
                    from fluxibri.api import ControlClient
                    ControlClient(Path(self.control_socket), timeout=5.0).call(
                        "session.activity", session_id=self.external_session_id,
                        activity="thinking")
                    ControlClient(Path(self.control_socket), timeout=5.0).call(
                        "session.transcript", session_id=self.external_session_id,
                        transcript=heard, turn=turn_id)
                except Exception as error:
                    obs.warning(logger, "session_owner.event_failed",
                                "transcript could not be published to session owner",
                                error=repr(error), turn_id=turn_id)
            obs.info(logger, "asr.done", "speech transcribed",
                     duration_ms=asr_ms, chars=len(heard),
                     transcript=heard)

            brain_started = time.monotonic()
            if self.external_grant and not self.legacy_grant:
                owner = self.renew_session_service("thinking")
                if owner.get("power") == "revoked" or owner.get("lifecycle") == "failed":
                    reason = (owner.get("failure") or {}).get(
                        "detail", "session owner unavailable")
                    self.send_json(conn, GRANT_MSG,
                                   {"state": "revoked", "reason": reason})
                    self.send_failure(conn, VoiceFailure(
                        "power_revoked" if owner.get("power") == "revoked"
                        else "session_owner_unreachable",
                        "Die Energiefreigabe ist nicht verfügbar. Wir beenden das Gespräch.",
                        stage="power", detail=reason, retryable=True))
                    return False
            try:
                answer, first_audio = self.think_speak(conn, heard,
                                                       brain_started)
            except ClientGone:
                obs.info(logger, "turn.client_gone",
                         "client left while the answer was being produced")
                return False
            except VoiceFailure as failure:
                self.send_failure(
                    conn, failure, event_name=failure.stage + ".failed",
                    duration_ms=round((time.monotonic() - brain_started) * 1000))
                return True
            except (OSError, ValueError, WorkerError) as error:
                failure = VoiceFailure(
                    "brain_failed",
                    "Der Kopf ist gerade nicht zu erreichen.",
                    stage="brain", detail=repr(error), retryable=True,
                    hint="Prüfe das Tor auf :8091 und den Jetson-Kanal.")
                self.send_failure(
                    conn, failure, event_name="brain.failed",
                    duration_ms=round((time.monotonic() - brain_started) * 1000))
                return True
            brain_ms = round((time.monotonic() - brain_started) * 1000)
            if answer:
                if self.external_grant and not self.legacy_grant:
                    try:
                        from fluxibri.api import ControlClient
                        ControlClient(Path(self.control_socket), timeout=5.0).call(
                            "session.activity", session_id=self.external_session_id,
                            activity="speaking")
                        ControlClient(Path(self.control_socket), timeout=5.0).call(
                            "session.answer", session_id=self.external_session_id,
                            answer=answer, turn=turn_id)
                    except Exception as error:
                        obs.warning(logger, "session_owner.event_failed",
                                    "answer could not be published to session owner",
                                    error=repr(error), turn_id=turn_id)
                self._last_answered = (heard, time.monotonic())
                self.history.append(("user", heard))
                self.history.append(("assistant", answer))
            total_ms = round((time.monotonic() - started) * 1000)
            obs.info(logger, "turn.complete", "turn finished",
                     asr_ms=asr_ms, brain_ms=brain_ms,
                     first_audio_ms=(round(first_audio * 1000)
                                     if first_audio is not None else None),
                     total_ms=total_ms, transcript=heard, answer=answer)
            return True

    # -- tools --------------------------------------------------------------
    def run_tool(self, name: str, args: dict) -> str:
        """One tool call, one audit record, one measured duration."""
        started = time.monotonic()
        if name == "web_search":
            original = str(args.get("query", ""))
            grounded = grounded_search_query(
                original, getattr(self, "_current_heard", ""))
            if grounded != original:
                args = dict(args)
                args["query"] = grounded
                obs.info(logger, "tool.arguments_grounded", "tool arguments grounded",
                         tool=name, original_query=original,
                         grounded_query=grounded)
        obs.info(logger, "tool.start", "tool call started", tool=name,
                 arguments=args, query=args.get("query") if name == "web_search" else None)
        try:
            result = self._run_tool(name, args)
        except Exception as error:
            obs.error(logger, "tool.failed", "tool call failed", tool=name,
                      error=repr(error),
                      duration_ms=round((time.monotonic() - started) * 1000))
            raise
        failed = result.startswith("werkzeug-fehler:")
        obs.log_event(logger, logging.WARNING if failed else logging.INFO,
                      "tool.failed" if failed else "tool.complete",
                      "tool call failed" if failed else "tool call finished",
                      tool=name, duration_ms=round((time.monotonic() - started) * 1000),
                      query=args.get("query") if name == "web_search" else None,
                      result_chars=len(result), error=result if failed else None)
        obs.debug(logger, "tool.result", "tool result", tool=name,
                  result=result[:2000])
        return result

    def _run_tool(self, name: str, args: dict) -> str:
        try:
            if name == "web_search":
                query = args.get("query", "")
                return search_with_source(
                    query, int(args.get("max_results", 5)))
            if name == "web_fetch":
                return web_fetch(args.get("url", ""))
            if name == "current_time":
                now = _datetime.datetime.now()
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
            if name == "power_status":
                if not self.gate_url:
                    return "kein Gate konfiguriert (GATE_URL leer)"
                power = get_json(self.gate_url + "/power", 8.0)
                # structure lesson of 2026-12-01: the gate nests its signals
                # (signals/decision/voice) and a top-level guess silently read
                # as "no data" — the model then invented 119 W. Units spelled.
                from fluxibri.presentation import summarize_power_state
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
                                    (self.grant_seconds or voice.get("seconds", 0)) // 60,
                                    voice.get("busy")))
                energy = power.get("energy") or {}
                if energy:
                    parts.append("background-budget: %s/%s Wh benutzt"
                                 % (energy.get("used_wh"), energy.get("budget_wh")))
                if power.get("next_window_s") is not None:
                    parts.append("naechstes fenster in s: %s" % power["next_window_s"])
                return "\n".join(parts)[:1200] or "keine signale"
            if name == "memory_save":
                if self._memory is None:
                    self._memory = _memory_store()
                text = args.get("text", "").strip()
                if not text:
                    return "leerer Text"
                if args.get("kind", "fact") == "episode":
                    self._memory.append({"task": "voice", "prompt": "(gesprochen)",
                                         "answer": text, "model": self.model})
                else:
                    self._memory.add_fact(text, source="voice")
                return "gemerkt"
            if name == "memory_search":
                if self._memory is None:
                    self._memory = _memory_store()
                hits = self._memory.recall(args.get("query", ""), k=4, max_tokens=400)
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
        except Exception as error:                 # a tool fails into text, never into the loop
            return "werkzeug-fehler: %r" % (error,)

    # -- workers ----------------------------------------------------------
    def hear(self, raw: bytes) -> str:
        if self.asr_mode == "local":
            started = time.monotonic()
            text = self.ear.transcribe(raw)   # the worker eats 48k float directly
            if text is not None:
                obs.info(logger, "asr.local_done", "local ASR finished",
                         duration_ms=round((time.monotonic() - started) * 1000),
                         chars=len(text))
                return text
            # None: starved or absent — the Pi ear still answers this turn.
            # The local duration is logged because it is part of the turn's
            # latency even when the fallback is the one that hears it.
            obs.warning(logger, "asr.local_unavailable",
                        "local ASR unavailable; falling back to Pi",
                        duration_ms=round((time.monotonic() - started) * 1000),
                        local_ear_retry_at=self.ear.retry_at)
        started = time.monotonic()
        try:
            pcm = downsample_int16(pcm16_from_float32(raw), IN_RATE, ASR_RATE)
            body = post_bytes(self.asr_url, wav_bytes(pcm, ASR_RATE),
                              "audio/wav", 20.0)
        except urllib.error.HTTPError as error:
            detail = ""
            try:
                detail = error.read(500).decode("utf-8", "replace")
            except Exception:
                pass
            raise VoiceFailure(
                "asr_http_error", "Die Spracherkennung hat die Aufnahme abgelehnt.",
                stage="asr", detail="HTTP %s: %s" % (error.code, detail),
                retryable=True, hint="Prüfe den Pi-ASR-Dienst auf :8086.")
        except (urllib.error.URLError, OSError) as error:
            raise VoiceFailure(
                "asr_unreachable", "Die Spracherkennung ist nicht erreichbar.",
                stage="asr", detail=repr(error), retryable=True,
                hint="Prüfe den Pi unter :8086 oder den lokalen Parakeet-Prozess.")
        try:
            text = json.loads(body or b"{}").get("text", "").strip()
        except ValueError as error:
            raise VoiceFailure(
                "asr_bad_response", "Die Spracherkennung hat ungültig geantwortet.",
                stage="asr", detail=repr(error), retryable=True,
                hint="Prüfe das ASR-Modell auf dem Pi.")
        obs.info(logger, "asr.pi_done", "Pi ASR finished",
                 duration_ms=round((time.monotonic() - started) * 1000),
                 chars=len(text), url=self.asr_url)
        return text

    # A 9b that "decides" to use memory often just claims it did (measured
    # 2026-12-01: "Ich habe mir gemerkt…" — nothing on disk). The chain does
    # the deciding: intent verbs name the exact tool, and llama.cpp honours
    # a named tool_choice as a hard demand. Models lie; routing does not.
    # (verb fragments, matched lowercased and umlaut-insensitive)
    # Compiled with word boundaries so English/German substrings (like "such a
    # good idea", "versuchen", or "im Netz suchen") never force the wrong tool.
    INTENT_TOOLS = (
        ((r"\bnotiz\w*\b", r"\bschreib\s+in\b", r"\bschreib\s+mir\b", r"\bnotier\w*\b"), "note_write"),
        ((r"\bmerk(?:e)?\s+dir\b", r"\bvergiss\s+nicht\b", r"\bged(?:aechtnis|ächtnis)\b"), "memory_save"),
        ((r"\bwie\s+viel\s+uhr\b", r"\buhrzeit\b", r"\bwie\s+sp(?:ä|ae)t\b",
          r"\bwelche[rnsm]?\s+(?:datum|tag|wochentag)\b",
          r"\bheute\s+f(?:ü|ue)r\s+ein\s+tag\b"), "current_time"),
        # power before web: "wie viel Überschuss" is a meter question,
        # even though "wie viel" also occurs in web questions.
        ((r"\b(?:ü|u)berschuss\b", r"\bsonne(?:nstrom|nenergie)?\b", r"\bwatt\b",
          r"\bkwh\b", r"\bakku\b", r"\benergie\b", r"\bfreigabe\w*\b",
          r"\bwie\s+lange\b", r"\bpv\b", r"\bnetzstrom\b", r"\bstromnetz\b"), "power_status"),
        ((r"\bsuch(?:e|en|st|t)\b", r"\bsuch\s+(?:mal|bitte|nach|im)\b",
          r"\brecherch\w*\b", r"\bgoogl\w*\b", r"\bnachschau\w*\b"), "web_search"),
    )

    CAPABILITY_QUESTION = re.compile(
        r"\b(kannst du|koennen sie|können sie|was kannst|welche aufgaben|"
        r"welche werkzeuge|bist du in der lage)\b")
    WEB_REQUEST_MODAL = re.compile(
        r"\b(kannst du|kannste|koenntest du|könntest du|wuerdest du|würdest du|"
        r"koennen sie|können sie)\b")
    WEB_PLACE = re.compile(r"\b(internet|web|netz)\b")
    WEB_SEARCH_VERB = re.compile(
        r"\b(recherchier\w*|googl\w*|herausfind\w*|rausfind\w*|"
        r"nachschau\w*|such\w*)\b", flags=re.IGNORECASE)
    WEB_REQUEST_FILLER = frozenset(
        "aber auch bitte das dem den denn der die doch eben eigentlich ein eine "
        "einen gar guenter guenther günter günther halt hier im in internet "
        "jetzt mal mir netz nicht noch oder schon selbst selber ueber über "
        "ueberhaupt überhaupt und vom von web wirklich zu zum zur".split())
    # "etwas/was", a named topic after "nach", or explicit information.
    # "kannst du im Internet recherchieren?" has none: it asks about a
    # capability. "kannst du etwas im Internet?" is an elliptical ORDER,
    # even though the verb fell off the end (field case, 2026-12-02).
    WEB_REQUEST_OBJECT = re.compile(
        r"\b(etwas|was|infos?|informationen|das|dies|jenes|"
        r"nach\s+\S+|herausfinden|rausfinden)\b")

    # Two tiers, learned the field way (2026-12-02): Germans phrase orders
    # as questions — "Kannst du dir merken, dass…" is an ORDER, while
    # "Kannst du im Internet recherchieren?" is small talk about abilities.
    # Tier 1 wins over the modal guard; a concrete web request is tier 1 too.
    STRONG_INTENTS = (
        (("merk dir", "dir merken", "merke dir", "vergiss nicht", "behalt",
          "ins gedächtnis", "ins gedaechtnis"), "memory_save"),
        (("notiz", "notier", "schreib mir", "schreib in"), "note_write"),
    )

    @classmethod
    def _is_capability_question(cls, lowered: str) -> bool:
        return bool(cls.CAPABILITY_QUESTION.search(lowered))

    @classmethod
    def _is_web_request(cls, lowered: str) -> bool:
        """A polite question is an order once it names the work or topic.

        "Kannst du im Internet recherchieren?" asks about an ability and stays
        free. "Kannst du etwas im Internet?" and "Kannst du recherchieren,
        was es ... gibt?" are real searches: the second one never even needs
        the word "Internet" (field log 2026-12-02), and without this branch
        it fell through to the capability guard and was answered as talk.
        """
        # Evaluate only the clause containing the modal so a second sentence
        # ("Kannst du nicht im Internet recherchieren? Ich dachte, du hast
        # solche Tools.") does not masquerade as a search topic.
        clause = lowered
        for segment in re.split(r"[.!?]+", lowered):
            if cls.WEB_REQUEST_MODAL.search(segment):
                clause = segment
                break
        modal = cls.WEB_REQUEST_MODAL.search(clause)
        if not modal or re.match(r"^\s*was\s+kannst\b", clause):
            return False
        place = cls.WEB_PLACE.search(clause)
        obj = cls.WEB_REQUEST_OBJECT.search(clause)
        if place and obj:
            return True
        verb = cls.WEB_SEARCH_VERB.search(clause)
        if not verb:
            return False
        # A bare "kannst du suchen?" is still a capability question. Any
        # content word outside the modal, verb and grammatical filler is a
        # topic the user wants researched.
        outside = clause[modal.end():verb.start()] + " " + clause[verb.end():]
        words = re.findall(r"[a-zäöüß]+", outside)
        return any(len(word) >= 3 and word not in cls.WEB_REQUEST_FILLER
                   for word in words)

    def _strip_assistant_echo(self, heard: str) -> str:
        """Remove a spoken assistant question echoed into the next ASR turn.

        Half-duplex recording can start before playback has fully drained.
        Match the assistant's final sentence against the transcript prefix;
        never let that sentence become a user query or search term.
        """
        if not self.history or self.history[-1][0] != "assistant":
            return heard
        previous = self.history[-1][1]
        sentences = re.findall(r"[^.!?]*[.!?]+|[^.!?]+$", previous)
        for sentence in reversed(sentences):
            tokens = re.findall(r"[\wÄÖÜäöüß]+", sentence.lower())
            if len(tokens) < 4:
                continue
            pattern = r"^\s*" + r"[\W_]+".join(re.escape(token) for token in tokens) + r"[\W_]*"
            match = re.match(pattern, heard, flags=re.IGNORECASE)
            if match:
                return heard[match.end():].lstrip(" \t,.;:!?—-")
        return heard

    def _tool_for_turn(self, lowered: str) -> str:
        forced = next((tool for verbs, tool in self.STRONG_INTENTS
                       if any(v in lowered for v in verbs)), "")
        if forced:
            return forced
        if self._is_web_request(lowered):
            return "web_search"
        if self._is_capability_question(lowered):
            # "Kannst du im Internet recherchieren?" asks about abilities.
            # No forced search, and the answer must not claim one is running.
            return ""
        return self._forced_tool(lowered)

    def _should_drop_duplicate(self, heard, now):
        """Reverb and queue backlogs hand the same sentence in several pieces
        (live: one question, four turns, 45 s each). A same-text repeat
        inside 10 s of having ANSWERED that text is an echo, not a re-ask.
        """
        last = getattr(self, "_last_answered", None)
        return bool(last) and heard == last[0] and (now - last[1]) < 10.0

    def _forced_tool(self, lowered: str) -> str:
        for patterns, tool in self.INTENT_TOOLS:
            if any(re.search(pattern, lowered) for pattern in patterns):
                return tool
        return ""

    def _start_pi(self) -> None:
        """Start one isolated Pi RPC process after the voice grant is accepted."""
        import tempfile
        from harness.pi_adapter import PiRpcSession
        from harness.pi_tool_bridge import PiToolBridge, VOICE_TOOL_NAMES

        runtime_root = Path(os.path.expanduser(
            os.environ.get("FLUXIBRI_PI_RUNTIME_DIR", "~/.fluxibri/runtime")))
        runtime_root.mkdir(parents=True, exist_ok=True, mode=0o700)
        os.chmod(runtime_root, 0o700)
        bridge_dir = Path(tempfile.mkdtemp(prefix="pi-", dir=str(runtime_root)))
        os.chmod(bridge_dir, 0o700)
        socket_path = bridge_dir / "tools.sock"
        bridge = PiToolBridge(socket_path, self._pi_tool_call)
        try:
            bridge.start()
            tool_names = VOICE_TOOL_NAMES
            prompt = compose_voice_system_prompt(
                os.environ.get("CHAIN_PERSONA"), include_pi_guard=True)
            session = PiRpcSession(
                gate_url=self.chat_url, job_class="interactive", model=self.model,
                tools=tool_names, system_prompt=prompt,
                binary=os.environ.get("FLUXIBRI_PI_BIN", "pi"),
                timeout=float(os.environ.get("CHAIN_PI_TIMEOUT", "180")),
                runtime_dir=runtime_root, tool_socket=socket_path)
        except Exception:
            bridge.close()
            try:
                bridge_dir.rmdir()
            except OSError:
                pass
            raise
        self.pi_tool_bridge = bridge
        self.pi_bridge_dir = bridge_dir
        self.pi_session = session
        obs.info(logger, "pi.session_started", "interactive Pi session started",
                 provider="fluxibri", model=self.model,
                 tool_count=len(tool_names))

    def _pi_tool_call(self, name: str, args: dict, heard: str) -> str:
        self._current_heard = heard
        with obs.bind(session_id=self.session_id or None,
                      turn_id=self.current_turn_id or None):
            result = self.run_tool(name, args)
        if name in ("web_search", "web_fetch") and not result.startswith("werkzeug-fehler:"):
            return result + "\n\n[Antwortregel]\n" + voice_grounded_prompt()
        return result

    def _stop_pi(self) -> None:
        session, self.pi_session = self.pi_session, None
        bridge, self.pi_tool_bridge = self.pi_tool_bridge, None
        if session is not None:
            session.close()
        if bridge is not None:
            bridge.close()
        directory = getattr(self, "pi_bridge_dir", None)
        self.pi_bridge_dir = None
        if directory is not None:
            try:
                directory.rmdir()
            except OSError:
                pass
        if session is not None:
            obs.info(logger, "pi.session_stopped", "interactive Pi session stopped")

    def _think_speak_pi(self, conn, heard: str, t_start: float):
        """Use Pi for dialogue/tool orchestration, then speak its final answer."""
        from harness.pi_adapter import PiError, PiRpcSession

        heard = self._strip_assistant_echo(heard)
        self._current_heard = heard
        forced = self._tool_for_turn(heard.lower())
        capability_only = self._is_capability_question(heard.lower()) and not forced
        obs.info(logger, "brain.route", "tool route selected",
                 forced_tool=forced or None, capability_only=capability_only,
                 history_turns=len(self.history) // 2,
                 transcript=heard, harness="pi")
        prompt = heard
        if capability_only:
            prompt += "\n\n" + voice_capability_only_prompt()
        rounds = {"buf": "", "text": "", "said": False, "first_audio": None}
        counter = [0]
        announced = set()
        safe_to_stream = [capability_only]
        streamed_text = [""]
        model_started = time.monotonic()

        def on_event(event):
            if event.get("type") == "tool_execution_start":
                tool = event.get("toolName", "")
                if tool in ("web_search", "web_fetch") and tool not in announced:
                    self.say(conn, "Ich schaue kurz im Netz.", rounds, counter,
                             t_start, record=False)
                    announced.add(tool)
            elif event.get("type") == "tool_execution_end":
                # The adapter removes tools from the next provider request,
                # so its final answer is safe to stream without speaking a
                # tool-call preamble first.
                safe_to_stream[0] = True
                streamed_text[0] = ""
            elif event.get("type") == "message_update":
                update = event.get("assistantMessageEvent") or {}
                if safe_to_stream[0] and update.get("type") == "text_delta":
                    fragment = str(update.get("delta", ""))
                    if fragment:
                        streamed_text[0] += fragment
                        rounds["buf"] += fragment
                        self.pump_sentences(conn, rounds, counter, t_start,
                                            final=False)
            elif event.get("type") == "message_end":
                message = event.get("message") or {}
                if message.get("role") != "assistant":
                    return
                if message.get("stopReason") == "toolUse":
                    # Text emitted before a tool call is an untrusted
                    # preamble; never put it in the spoken answer.
                    safe_to_stream[0] = False
                    streamed_text[0] = ""
                    return
                if message.get("stopReason") == "stop":
                    text = PiRpcSession._assistant_text(message).strip()
                    if text:
                        if safe_to_stream[0] and streamed_text[0]:
                            tail = (text[len(streamed_text[0]):]
                                    if text.startswith(streamed_text[0]) else "")
                            rounds["buf"] += tail
                        else:
                            rounds["buf"] += text
                        self.pump_sentences(conn, rounds, counter, t_start,
                                            final=True)
                    safe_to_stream[0] = capability_only
                    streamed_text[0] = ""

        try:
            result = self.pi_session.prompt(
                prompt, on_event=on_event, required_tool=forced,
                disable_tools=capability_only)
        except PiError as error:
            raise VoiceFailure(
                "brain_power_refused" if error.status == 503 else "brain_failed",
                "Die Sonne reicht für eine neue Modellanfrage gerade nicht."
                if error.status == 503 else "Der gemeinsame Assistent hat nicht geantwortet.",
                stage="brain", detail="%s%s" % (
                    error, ("; Retry-After=" + error.retry_after)
                    if error.retry_after else ""),
                retryable=error.status in (0, 502, 503, 504),
                hint="Prüfe Powergate und beachte Retry-After, bevor du erneut fragst.")
        answer = result["text"].strip()
        if answer and not rounds["text"]:
            self.pump_sentences(conn, rounds, counter, t_start, final=False)
            rounds["buf"] += answer
            self.pump_sentences(conn, rounds, counter, t_start, final=True)
        obs.info(logger, "brain.pi_done", "Pi turn finished",
                 duration_ms=round((time.monotonic() - model_started) * 1000),
                 tool=forced or None, answer_chars=len(rounds["text"]))
        return rounds["text"].strip(), rounds["first_audio"]

    def think_speak(self, conn, heard: str, t_start: float):
        """Dispatch the dialogue turn to the configured shared harness."""
        if self.harness == "pi":
            return self._think_speak_pi(conn, heard, t_start)
        # Legacy OpenAI chat adapter remains available with CHAIN_HARNESS=chat.
        """Think out loud: tool rounds are request/response, the FINAL round
        streams SSE through the gate and every finished sentence goes
        straight to the mouth while the engine still has words coming.
        Measured effect (2026-12-01): first audio at ~2.2 s into the turn
        instead of ~5 s behind the whole answer. Returns (text, first_audio).
        """
        heard = self._strip_assistant_echo(heard)
        messages = [{"role": "system", "content": compose_voice_system_prompt(os.environ.get("CHAIN_PERSONA"))}]
        for speaker, words in self.history[-8:]:
            messages.append({"role": speaker, "content": words})
        messages.append({"role": "user", "content": heard})
        self._current_heard = heard
        lowered = heard.lower()
        forced = self._tool_for_turn(lowered)
        capability_only = self._is_capability_question(lowered) and not forced
        obs.info(logger, "brain.route", "tool route selected",
                 forced_tool=forced or None, capability_only=capability_only,
                 history_turns=len(self.history) // 2,
                 transcript=heard)
        if capability_only:
            # "Kannst du im Internet recherchieren?" asks about abilities,
            # not for a search. A forced tool there costs 45 s and lies.
            # Some chat templates reject a second system turn, especially
            # after the user turn. Put the instruction into the one system
            # prompt that is already at the front.
            messages[0]["content"] += "\n\n" + voice_capability_only_prompt()
            body = {"model": self.model, "messages": messages,
                    "max_tokens": int(os.environ.get("CHAIN_MAX_TOKENS", "320")),
                    "temperature": float(os.environ.get("CHAIN_TEMPERATURE", "0.0")),
                    "stream": True}
        else:
            body = {"model": self.model, "messages": messages,
                    "max_tokens": int(os.environ.get("CHAIN_MAX_TOKENS", "320")),
                    "temperature": float(os.environ.get("CHAIN_TEMPERATURE", "0.0")),
                    "stream": True,
                    "tools": TOOL_SCHEMAS,
                    "tool_choice": ({"type": "function", "function": {"name": forced}}
                                    if forced else "auto")}
        rounds = {"buf": "", "text": "", "said": False, "first_audio": None}
        counter = [0]
        if forced:
            # The model sees the full conversation and proposes the query;
            # transcript-to-query rules cannot resolve references or reliably
            # distinguish an ASR correction from the requested topic.
            body["max_tokens"] = min(int(body["max_tokens"]), TOOL_CALL_MAX_TOKENS)
        for _round in range(4):
            announced = []

            def announce_tool(call, announced=announced):
                name = (call.get("function") or {}).get("name", "")
                if name in ("web_search", "web_fetch") and not announced:
                    # Spoken once, after the model has committed to the real
                    # call. It is stage direction and stays out of the answer.
                    self.say(conn, "Ich schaue kurz im Netz.", rounds, counter, t_start,
                             record=False)
                    announced.append(name)

            round_started = time.monotonic()
            obs.info(logger, "brain.round_start", "calling answer model",
                     round=_round + 1, model=self.model,
                     tools_enabled=bool(body.get("tools")),
                     forced_tool=forced or None)
            content, calls = self._stream_round(
                conn, body, rounds, counter, t_start, on_tool=announce_tool)
            obs.info(logger, "brain.round_done", "answer model round finished",
                     round=_round + 1,
                     duration_ms=round((time.monotonic() - round_started) * 1000),
                     tool_calls=len(calls), answer_chars=len(rounds["text"]))
            if not calls:
                return rounds["text"].strip(), rounds["first_audio"]
            messages.append({"role": "assistant", "content": content or None,
                             "tool_calls": calls})
            names = []
            web_was_used = False
            for call in calls:
                function = call.get("function") or {}
                try:
                    args = json.loads(function.get("arguments") or "{}")
                except ValueError as error:
                    obs.warning(logger, "tool.bad_arguments",
                                "model emitted invalid tool JSON",
                                tool=function.get("name", ""),
                                arguments=function.get("arguments", "")[:500],
                                error=repr(error))
                    args = {}
                name = function.get("name", "")
                names.append(name or "?")
                web_was_used = web_was_used or name in ("web_search", "web_fetch")
                messages.append({"role": "tool", "tool_call_id": call.get("id", ""),
                                 "content": self.run_tool(name, args)})
            if web_was_used:
                messages[0]["content"] += "\n\n" + voice_grounded_prompt()
            obs.info(logger, "brain.tools_done", "tool round finished",
                     round=_round + 1, tools=names)
            # the tool menu CLOSES after its round: field-tested, a 9b left
            # in "auto" went note_list→note_write→note_write through an
            # internet question — 45 s of tool shopping on a voice channel.
            body.pop("tools", None)
            body.pop("tool_choice", None)
            body["max_tokens"] = min(
                int(os.environ.get("CHAIN_MAX_TOKENS", "320")), FINAL_MAX_TOKENS)
        return rounds["text"].strip(), rounds["first_audio"]

    def _stream_round(self, conn, body: dict, rounds: dict, counter: list, t_start,
                      on_tool=None):
        """One SSE round. A non-event reply (older engine behind the gate)
        degrades to the old one-shot path instead of breaking the voice.

        ``on_tool`` is called for each assembled call before execution. The
        network filler waits for that moment: in the field the model's tool
        round itself took ~9 s, so speaking "Ich schaue ..." before the call
        left the user listening to silence all over again.
        """
        request = urllib.request.Request(
            self.chat_url, data=json.dumps(body).encode("utf-8"),
            headers={"Content-Type": "application/json"})
        model_started = time.monotonic()
        try:
            response_context = urllib.request.urlopen(request, timeout=90.0)
        except urllib.error.HTTPError as error:
            detail = ""
            try:
                detail = error.read(500).decode("utf-8", "replace")
            except Exception:
                pass
            raise VoiceFailure(
                "brain_http_error",
                "Das Sprachmodell hat die Anfrage abgelehnt.",
                stage="brain", detail="HTTP %s: %s" % (error.code, detail),
                retryable=error.code >= 500,
                hint="Prüfe den Kanal und das Modell im Tor.")
        except (urllib.error.URLError, OSError) as error:
            raise VoiceFailure(
                "brain_unreachable",
                "Das Tor oder das Sprachmodell ist nicht erreichbar.",
                stage="brain", detail=repr(error), retryable=True,
                hint="Prüfe fluxibri status und die Jetson-Verbindung.")
        with response_context as response:
            obs.info(logger, "brain.http_connected", "answer model connected",
                     duration_ms=round((time.monotonic() - model_started) * 1000),
                     http_status=getattr(response, "status", None),
                     content_type=response.headers.get("Content-Type", ""))
            ctype = response.headers.get("Content-Type", "")
            if "text/event-stream" not in ctype:
                try:
                    obj = json.loads(response.read() or b"{}")
                except ValueError as error:
                    raise VoiceFailure(
                        "brain_bad_response",
                        "Das Sprachmodell hat ungültig geantwortet.",
                        stage="brain", detail=repr(error), retryable=True,
                        hint="Prüfe das Modell und den Kanal im Tor.")
                if not isinstance(obj, dict) or not isinstance(obj.get("choices"), list):
                    raise VoiceFailure(
                        "brain_bad_response",
                        "Das Sprachmodell hat ungültig geantwortet.",
                        stage="brain", detail=repr(obj)[:1000], retryable=True,
                        hint="Prüfe das Modell und den Kanal im Tor.")
                message = (obj.get("choices") or [{}])[0].get("message") or {}
                text = (message.get("content") or "")
                calls = message.get("tool_calls") or []
                # a tool-choice round may carry "Gerne, ich suche …" beside
                # the real call. Speaking it before the filler produces two
                # competing announcements; only the tool round is silent.
                if text and not calls:
                    self.say(conn, text, rounds, counter, t_start)
                for call in calls:
                    if on_tool:
                        on_tool(call)
                obs.info(logger, "brain.stream_done", "answer response consumed",
                         duration_ms=round((time.monotonic() - model_started) * 1000),
                         content_chars=len(text), tool_calls=len(calls),
                         streaming=False)
                return text, calls
            parts = []
            by_index = {}
            # A forced tool can be followed by a natural sentence in the
            # same response. Hold that text back until we know whether this
            # round actually called a tool; otherwise the mouth would promise
            # a search before the tool has even run.
            hold_text = "tool_choice" in body or bool(body.get("tools"))
            for raw in response:
                line = raw.decode("utf-8", "replace").strip()
                if not line.startswith("data:"):
                    continue
                data = line[5:].strip()
                if data == "[DONE]":
                    break
                try:
                    obj = json.loads(data)
                except ValueError:
                    obs.warning(logger, "brain.bad_stream_event",
                                "answer model sent invalid SSE JSON",
                                data=data[:500])
                    continue
                if isinstance(obj, dict) and obj.get("error"):
                    error = obj.get("error")
                    message = (error.get("message") if isinstance(error, dict)
                               else str(error))
                    raise VoiceFailure(
                        "brain_stream_error",
                        "Das Sprachmodell hat die Antwort abgebrochen.",
                        stage="brain", detail=str(message)[:1000],
                        retryable=True,
                        hint="Prüfe den Kanal und das Modell im Tor.")
                delta = ((obj.get("choices") or [{}])[0].get("delta")) or {}
                frag = delta.get("content")
                if frag:
                    parts.append(frag)
                    if not hold_text:
                        rounds["buf"] += frag
                        self.pump_sentences(conn, rounds, counter, t_start, final=False)
                for call in delta.get("tool_calls") or []:
                    slot = by_index.setdefault(call.get("index", 0),
                                               {"id": "", "type": "function",
                                                "function": {"name": "", "arguments": ""}})
                    if call.get("id"):
                        slot["id"] = call["id"]
                    fn = call.get("function") or {}
                    if fn.get("name"):
                        slot["function"]["name"] += fn["name"]
                    if fn.get("arguments"):
                        slot["function"]["arguments"] += fn["arguments"]
            calls = [by_index[k] for k in sorted(by_index)]
            if calls:
                # The tool wins. Any prose streamed beside its call was a
                # preamble/announcement and must stay out of the mouth;
                # on_tool supplies the one honest stage direction instead.
                for call in calls:
                    if on_tool:
                        on_tool(call)
            else:
                if hold_text:
                    rounds["buf"] += "".join(parts)
                self.pump_sentences(conn, rounds, counter, t_start, final=True)
        obs.info(logger, "brain.stream_done", "answer stream consumed",
                 duration_ms=round((time.monotonic() - model_started) * 1000),
                 content_chars=sum(len(part) for part in parts),
                 tool_calls=len(calls), streaming=True)
        return "".join(parts), calls

    SENTENCE_END = re.compile(r"(?<=[.!?…])[\"\"')\]]*\s+")

    def pump_sentences(self, conn, rounds, counter, t_start, final):
        """Speak every sentence the buffer has closed; keep the open tail.
        (A full stop inside '3.5 Zimmer' can still cut early — speech
        forgives that, a wedged mouth does not.)"""
        pieces = self.SENTENCE_END.split(rounds["buf"])
        rest = pieces.pop()
        if final and rest.strip():
            pieces.append(rest)
            rest = ""
        for piece in pieces:
            self.say(conn, piece, rounds, counter, t_start)
        rounds["buf"] = rest

    @staticmethod
    def spoken_text(text: str) -> str:
        """What a mouth can say: no markdown, no emoji. (A reply of
        "🍅📝" once wedged the whole turn behind a TTS timeout.)"""
        text = re.sub(r"[*_#`>|]", " ", text)
        text = "".join(ch for ch in text if ord(ch) < 0x2500 or ch == "€")
        return re.sub(r"\s+", " ", text).strip()

    def say(self, conn, sentence: str, rounds: dict, counter: list, t_start,
            record: bool = True) -> None:
        text = self.spoken_text(sentence)
        if not text or not re.search(r"[0-9A-Za-zÄÖÜäöüß]", text):
            return                                  # nothing a mouth can say
        prefix = b" " if rounds["said"] else b""
        # The mouth delivered it; the ANSWER must learn it too. rounds["text"]
        # feeds history, the echo window and the turn log. Stage directions
        # ("Ich schaue kurz im Netz.") must not become part of that answer:
        # otherwise Günther remembers announcing a search as his reply.
        if record:
            rounds["text"] = (rounds["text"] + " " + text) if rounds["said"] else text
        rounds["said"] = True
        self.send(conn, TEXT, prefix + text.encode("utf-8"))
        tts_started = time.monotonic()
        try:
            raw = post_bytes(
                self.tts_url,
                json.dumps({"text": text, "voice": self.voice}).encode("utf-8"),
                "application/json", 30.0)
        except urllib.error.HTTPError as error:
            detail = ""
            try:
                detail = error.read(500).decode("utf-8", "replace")
            except Exception:
                pass
            raise VoiceFailure(
                "tts_http_error", "Die Stimme hat die Anfrage abgelehnt.",
                stage="tts", detail="HTTP %s: %s" % (error.code, detail),
                retryable=True, hint="Prüfe den Pi-TTS-Dienst auf :8085.")
        except (urllib.error.URLError, OSError) as error:
            raise VoiceFailure(
                "tts_unreachable", "Die Stimme ist gerade nicht erreichbar.",
                stage="tts", detail=repr(error), retryable=True,
                hint="Prüfe den Pi unter :8085 und die Netzwerkverbindung.")
        obs.debug(logger, "tts.response", "TTS audio received",
                  duration_ms=round((time.monotonic() - tts_started) * 1000),
                  chars=len(text), wav_bytes=len(raw))
        try:
            pcm, rate = wav_pcm16(raw)
        except (WorkerError, EOFError, wave.Error) as error:
            raise VoiceFailure(
                "tts_bad_audio", "Die Stimme hat kein lesbares Audio geliefert.",
                stage="tts", detail=repr(error), retryable=True,
                hint="Prüfe das TTS-Modell und seine Ausgabe auf dem Pi.")
        if rate <= 0:
            raise VoiceFailure(
                "tts_bad_audio", "Die Stimme hat kein lesbares Audio geliefert.",
                stage="tts", detail="invalid sample rate %r" % rate,
                retryable=True,
                hint="Prüfe das TTS-Modell und seine Ausgabe auf dem Pi.")
        float_bytes = resample_to_48k(pcm, rate)
        if not float_bytes:
            raise VoiceFailure(
                "tts_empty_audio", "Die Stimme hat leeres Audio geliefert.",
                stage="tts", detail="0 samples", retryable=True,
                hint="Prüfe das TTS-Modell und den gesprochenen Text.")
        stride = FRAME_SAMPLES * 4
        for offset in range(0, len(float_bytes), stride):
            chunk = float_bytes[offset:offset + stride]
            try:
                self.send(conn, FRAME, struct.pack("<If", counter[0], STEP_MS) + chunk)
            except OSError:
                raise ClientGone()                   # the room emptied; stop talking
            counter[0] += 1
            if rounds["first_audio"] is None:
                rounds["first_audio"] = time.monotonic() - t_start
                obs.info(logger, "tts.first_audio", "first audio frame sent",
                         frame=counter[0] - 1, chars=len(text),
                         first_audio_ms=round(rounds["first_audio"] * 1000))
            time.sleep(SEND_PACE)
        obs.debug(logger, "tts.sentence_done", "sentence sent to client",
                  chars=len(text), frames=counter[0], sample_rate=rate)


def _release_grant_on_signal(server, signum, frame):
    """A killed chain must not steal the household's one voice slot for the
    grant's whole life — its first deployment proved the need twice: the
    function had been lost in a refactor and the NameError leaked a grant."""
    try:
        if server.active_grant is not None:
            server.active_grant.end()
            obs.info(logger, "grant.released_on_signal",
                     "grant released during signal shutdown", signal=signum)
    finally:
        raise SystemExit(0)


def serve_forever(path: str) -> None:
    try:
        os.unlink(path)
    except FileNotFoundError:
        pass
    import atexit
    # whoever ends us (signal, exception, the friendlier SystemExit), the
    # socket file must not outlive the listener — a corpse in the path is
    # how a readiness check starts a war with pkill (2026-12-02)
    atexit.register(lambda: os.path.exists(path) and os.unlink(path))
    listener = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
    listener.bind(path)
    os.chmod(path, 0o600)
    listener.listen(1)
    server = ChainServer(path)
    import signal as _signal
    import threading as _threading
    if _threading.current_thread() is _threading.main_thread():
        # a library caller running the server on a worker thread gets the
        # socket without the signal rights (ValueError guard, probe runs)
        for _sig in (_signal.SIGTERM, _signal.SIGINT):
            _signal.signal(_sig, lambda num, frame: _release_grant_on_signal(server, num, frame))
    obs.info(logger, "server.config", "voice chain configuration",
             socket=path, brain_url=server.chat_url, model=server.model,
             asr_mode=server.asr_mode, asr_url=server.asr_url,
             tts_url=server.tts_url, voice=server.voice,
             gate_url=server.gate_url or None,
             log_level=os.environ.get("FLUXIBRI_LOG_LEVEL", "INFO"),
             log_json=os.environ.get("FLUXIBRI_LOG_JSON") or None)
    obs.info(logger, "server.listening", "voice chain listening",
             socket=path, brain_model=server.model,
             chat_url=server.chat_url, asr_mode=server.asr_mode)

    def probe_dependency(name, url):
        """Report reachability without making startup depend on a worker."""
        started_probe = time.monotonic()
        try:
            parsed = urllib.parse.urlsplit(url)
            port = parsed.port or (443 if parsed.scheme == "https" else 80)
            with socket.create_connection((parsed.hostname, port), timeout=2.0):
                pass
            obs.info(logger, "dependency.reachable", "worker reachable",
                     dependency=name, url=url, host=parsed.hostname, port=port,
                     duration_ms=round((time.monotonic() - started_probe) * 1000))
        except (OSError, ValueError) as error:
            obs.warning(logger, "dependency.unreachable",
                        "worker not reachable at startup",
                        dependency=name, url=url, error=repr(error),
                        duration_ms=round((time.monotonic() - started_probe) * 1000))

    for dependency, url in (("brain", server.chat_url),
                            ("asr", server.asr_url),
                            ("tts", server.tts_url),
                            ("powergate", (server.gate_url + "/power")
                             if server.gate_url else "")):
        if url:
            threading.Thread(target=probe_dependency,
                             args=(dependency, url), daemon=True).start()
    if server.asr_mode == "local":
        # pay the cold-start (model load + warm-up) at boot, not inside the
        # user's first turn — measured 2.56 s vs 0.5 s when it was pre-paid
        threading.Thread(target=server.ear._ensure, daemon=True).start()
    while True:
        conn, _ = listener.accept()
        with conn:
            try:
                server.serve_client(conn)
            except (ConnectionError, OSError) as error:
                obs.warning(logger, "server.client_dropped",
                            "client connection failed",
                            error=repr(error))
            except Exception as error:
                obs.error(logger, "server.internal_error",
                          "unhandled voice server error", error=repr(error))
                logger.exception("unhandled voice server error")
        if os.environ.get("FLUXIBRI_SINGLE_SESSION") == "1":
            return


def main() -> None:
    obs.configure_logging("fluxibri_voice")
    path = os.environ.get("CHAIN_SOCKET") or os.environ.get("HARU_SOCKET") or \
        os.path.join(os.environ.get("TMPDIR", "/tmp"), "voice.sock")
    serve_forever(path)


if __name__ == "__main__":
    main()
