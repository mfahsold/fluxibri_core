"""Bounded presentation metadata for pages read by the web tools."""

from __future__ import annotations

import base64
from html.parser import HTMLParser
import http.client
import ipaddress
import re
import socket
import struct
import threading
import time
import unicodedata
from urllib.parse import urljoin, urlsplit

from .search_core import canonical_url

MAX_SOURCES = 3
MAX_CANDIDATES = 6
MAX_PREVIEWS = 2
MAX_IMAGE_BYTES = 96 * 1024
MAX_IMAGE_DIMENSION = 2048
PREVIEW_TIMEOUT = 2.0
_IMAGE_TYPES = frozenset(("image/jpeg", "image/png", "image/webp"))
_IMAGE_TAGS = ("og:image:secure_url", "og:image", "og:image:url", "twitter:image")
_VIDEO_TAGS = ("og:video:secure_url", "og:video:url", "og:video", "twitter:player")
_PAGE_REGIONS = frozenset(("main", "article"))
_CHROME = frozenset(("nav", "header", "footer", "aside"))
_POSTAL_PLACE = re.compile(r"[\w][\w .,'’()\-/–]{1,78},\s*\d{5}\s+[^\W\d_][\w .’()\-/–]{0,40}")
_RELATIVE_ADDRESS = re.compile(r"^(?:vor|gegenüber|neben|hinter)\s", re.IGNORECASE)
_PLACE_IN_TITLE = re.compile(r"\b[\w-]+(?:markt|platz|straße|strasse|weg|stieg|ufer|brücke|park|kai|allee)\b",
                             re.IGNORECASE)
_PLACE_TITLE_CITY = re.compile(r"\b[iI]n\s+([A-ZÄÖÜ][\w-]{2,39})(?:\s+\d{4})?\s*(?=[:!?]|$)")
_PLACE_LABEL = re.compile(r"[A-ZÄÖÜ][\w -]{2,59}")
_PLACE_CITY = re.compile(r"[A-ZÄÖÜ][\w-]{2,39}")
_GENERIC_PLACES = frozenset(("weihnachtsmarkt", "wochenmarkt", "flohmarkt", "markt"))
_SOURCE_NUMBERS = re.compile(r"\[(\d{1,2}(?:\s*,\s*\d{1,2})*)\]")
_PICTURE_DECORATION = re.compile(r"\b(?:placeholder|logo|avatar|favicon|og-default|default-og|karte|map)\b",
                                 re.IGNORECASE)
_MEDIA_FIELDS = ("image_data", "image_url", "video_url")
_MAX_INDEXED_PLACES = 48
_REFUSAL_RE = re.compile(
    r"\b(?:"
    r"nicht\s+(?:belastbar\s+|sicher\s+|eindeutig\s+|so\s+|leider\s+){0,3}"
    r"(?:beleg\w*|bestaetig\w*|bestätig\w*|ermittel\w*|ueberpruef\w*|überprüf\w*|nachweis\w*)"
    r"|keine\s+(?:konkret\w*|verlaesslich\w*|verlässlich\w*|belastbar\w*|aktuell\w*|passend\w*|brauchbar\w*)"
    r"\s+(?:wetter\w*|vorhersag\w*|angab\w*|wert\w*|dat\w*|treffer\w*|beleg\w*|quelle\w*|info\w*)"
    r"|liefert\s+nur\s+(?:uebersichtsseit\w*|übersichtsseit\w*|allgemein\w*|magazin\w*)"
    r"|ohne\s+konkrete\s+(?:vorhersag\w*|wetter\w*|angab\w*|wert\w*)"
    r"|(?:sag|nenne)\s+mir\s+(?:gern(?:e)?\s+|bitte\s+)?(?:deinen|einen|den)\s+(?:ort|standort|stadt)"
    r"|f(?:ue|ü)r\s+welchen\s+(?:ort|standort)"
    r"|(?:ort|standort)\s+(?:fehlt|unbekannt|nicht\s+bekannt)"
    r"|(?:could|can)\s+not\s+(?:verify|confirm|find\s+concrete)"
    r"|no\s+(?:concrete|reliable)\s+(?:weather|forecast|data|evidence)"
    r"|(?:tell|give)\s+me\s+(?:your|the)\s+(?:city|location|place)"
    r")\b",
    re.IGNORECASE,
)


def _label(value, limit):
    if not isinstance(value, str):
        return ""
    text = " ".join(value.split())
    return "".join(char for char in text if unicodedata.category(char)[0] != "C")[:limit]


_NON_PUBLIC_V4 = (ipaddress.ip_network("192.0.0.0/24"),
                  ipaddress.ip_network("192.88.99.0/24"))
_NON_PUBLIC_V6 = (ipaddress.ip_network("2001::/23"),
                  ipaddress.ip_network("100::/64"),
                  ipaddress.ip_network("64:ff9b::/96"))


def is_public_address(address):
    """True only for globally routable unicast addresses (no DNS lookup).

    Python 3.9's ``is_global`` alone accepts multicast and several special
    destinations; spell them out so the display URL policy stays aligned with
    the native client's ``browser_url`` through the shared parity fixture.
    """
    if not isinstance(address, (ipaddress.IPv4Address, ipaddress.IPv6Address)):
        return False
    if address.version == 6 and address.ipv4_mapped is not None:
        address = address.ipv4_mapped
    if (not address.is_global or address.is_private or address.is_loopback
            or address.is_link_local or address.is_multicast or address.is_unspecified
            or address.is_reserved):
        return False
    networks = _NON_PUBLIC_V4 if address.version == 4 else _NON_PUBLIC_V6
    return not any(address in network for network in networks)


def source_url(value):
    """Validate display links without contacting a publisher or resolving DNS."""
    if (not isinstance(value, str) or not 0 < len(value) <= 2048
            or any(char.isspace() or char in '\\<>"\'' or unicodedata.category(char)[0] == "C"
                   for char in value)):
        return ""
    try:
        parsed = urlsplit(value)
        host = (parsed.hostname or "").rstrip(".").lower()
        port = parsed.port
    except ValueError:
        return ""
    if (parsed.scheme not in ("http", "https") or not host or port == 0
            or parsed.username is not None or parsed.password is not None):
        return ""
    try:
        address = ipaddress.ip_address(host)
    except ValueError:
        parts = host.split(".")
        if (len(parts) < 2 or host.endswith((".localhost", ".local", ".internal", ".lan", ".home.arpa"))
                or re.fullmatch(r"(?:[0-9]+|0x[0-9a-f]*)", parts[-1])
                or any(not part or not part.replace("-", "").isalnum() for part in parts)):
            return ""
    else:
        if not is_public_address(address):
            return ""
    if (host in ("youtube.com", "www.youtube.com", "m.youtube.com")
            and parsed.path == "/watch" and not parsed.query.removeprefix("v=").split("&")[0]):
        return ""
    return value


def clean_sources(value, *, limit=MAX_SOURCES):
    """Keep the stable source numbers and drop transient preview bytes."""
    if not isinstance(value, (tuple, list)):
        return []
    cap = max(1, min(int(limit or MAX_SOURCES), MAX_CANDIDATES))
    cards = []
    seen = set()
    used = set()
    for item in value:
        if len(cards) >= cap:
            break
        if not isinstance(item, dict):
            continue
        url = source_url(item.get("url"))
        if not url or canonical_url(url) in seen:
            continue
        number = item.get("number")
        if type(number) is not int or not 1 <= number <= MAX_CANDIDATES or number in used:
            number = next(index for index in range(1, MAX_CANDIDATES + 1) if index not in used)
        seen.add(canonical_url(url))
        used.add(number)
        card = {
            "number": number,
            "url": url,
            "title": _label(item.get("title"), 120) or urlsplit(url).hostname,
            "excerpt": _label(item.get("excerpt"), 260),
        }
        for field in ("image_url", "video_url"):
            link = source_url(item.get(field))
            if link:
                card[field] = link
        place = _label(item.get("place"), 120)
        if _POSTAL_PLACE.fullmatch(place):
            card["place"] = place
        nearby = []
        candidates = item.get("places")
        if isinstance(candidates, list):
            for candidate in candidates[:_MAX_INDEXED_PLACES]:
                name, _, city = _label(candidate, 120).partition(", ")
                if (_PLACE_LABEL.fullmatch(name) and _PLACE_IN_TITLE.search(name)
                        and _PLACE_CITY.fullmatch(city)):
                    nearby.append(f"{name}, {city}")
        if nearby:
            card["places"] = list(dict.fromkeys(nearby))
        cards.append(card)
    return cards


def _citations(answer):
    start = 0
    for match in _SOURCE_NUMBERS.finditer(answer):
        yield {int(number) for number in match[1].split(",")}, answer[start:match.start()]
        start = match.end()


def _named_places(card, text):
    candidates = [*card.get("places", ())]
    if "place" in card:
        candidates.insert(0, card["place"])
    return [candidate for candidate in candidates if re.search(
        r"(?<!\w)" + re.escape(candidate.partition(",")[0]) + r"(?!\w)", text, re.IGNORECASE)]


def _is_ungrounded_refusal(answer):
    return bool(_REFUSAL_RE.search(str(answer or "")))


def answer_cards(cards, answer):
    """Keep up to MAX_SOURCES reading links and suppress uncited refusal cards."""
    items = list(cards or ())
    if not items:
        return []
    cited = {number for numbers, _ in _citations(answer) for number in numbers}
    supported = {
        card["number"] for card in items
        if card.get("number") in cited or _named_places(card, answer)
    }
    if not supported and _is_ungrounded_refusal(answer):
        return []
    if len(items) > MAX_SOURCES:
        primary = [card for card in items if card.get("number") in supported]
        secondary = [card for card in items if card.get("number") not in supported]
        items = (primary + secondary)[:MAX_SOURCES]
    return [dict(card) if card.get("number") in supported else
            {key: value for key, value in card.items() if key not in _MEDIA_FIELDS}
            for card in items]


def map_places(cards, answer):
    from .maps import MAX_PLACES

    spans = list(_citations(answer))
    sources = clean_sources(cards, limit=MAX_CANDIDATES)
    places = []
    for card in sources:
        cited_text = [span for numbers, span in spans if card["number"] in numbers]
        if not cited_text:
            continue
        if "place" in card:
            places.append(card["place"])
        for span in cited_text:
            places.extend(_named_places(card, span))
    if not places:
        # A roundup may have backed a recommendation even when the answer
        # cited a different read page. Only use its explicitly named places.
        for card in sources:
            places.extend(_named_places(card, answer))
    unique = {}
    for place in places:
        name, _, locality = place.partition(",")
        key = (name.casefold(), re.sub(r"\b\d{5}\s+", "", locality).strip().casefold())
        if key not in unique or _POSTAL_PLACE.fullmatch(place):
            unique[key] = place
    return list(unique.values())[:MAX_PLACES]


class FetchedText(str):
    """A web tool's usual text with metadata kept out of the model payload."""

    def __new__(cls, text, url, markup):
        value = super().__new__(cls, text)
        value.url = url
        value.markup = markup
        return value


class _PageMetadata(HTMLParser):
    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.meta = {}
        self.title = ""
        self.image = ""
        self._title = False
        self._regions = 0
        self._chrome = 0
        self._in_picture = False
        self._picture = ""
        self.place = ""
        self._place_tag = ""
        self._place_text = ""
        self.places = []
        self._place_label = False
        self._place_line = None
        self._place_heading = ""
        self._heading_tag = ""

    def _add_place(self, name):
        if (_PLACE_LABEL.fullmatch(name) and _PLACE_IN_TITLE.search(name)
                and name.casefold() not in _GENERIC_PLACES and name not in self.places
                and len(self.places) < _MAX_INDEXED_PLACES):
            self.places.append(name)

    def _finish_place_line(self):
        if self._place_line is not None:
            self._add_place(_label(self._place_line, 61))
            self._place_line = None

    def handle_starttag(self, tag, attrs):
        if tag in _PAGE_REGIONS:
            self._regions += 1
        if tag in _CHROME:
            self._chrome += 1
        if tag == "title":
            self._title = True
        if tag == "meta":
            fields = dict(attrs)
            key = (fields.get("property") or fields.get("name") or "").casefold()
            if key in (*_IMAGE_TAGS, *_VIDEO_TAGS, "og:title", "og:type") and fields.get("content"):
                self.meta.setdefault(key, fields["content"])
        if not self._regions or self._chrome:
            return
        if tag in ("p", "br", "li", "strong", "b"):
            self._finish_place_line()
        if tag in ("strong", "b"):
            self._place_label = True
        if tag in ("h2", "h3") and not self._heading_tag:
            self._heading_tag = tag
            self._place_heading = ""
        if not self.place and not self._place_tag:
            classes = (dict(attrs).get("class") or "").split()
            if tag == "address" or (tag == "a" and any(name.endswith("map-link") for name in classes)):
                self._place_tag = tag
                self._place_text = ""
        if self.image:
            return
        if tag == "picture":
            self._in_picture = True
            self._picture = ""
        elif tag == "source" and self._in_picture and not self._picture:
            fields = dict(attrs)
            # Use the first rendition of an editorial picture, typically the
            # mobile size. It is eligible only when its <img> names the motif.
            candidates = (entry.split() for entry in (fields.get("srcset") or "").split(","))
            self._picture = next((parts[0] for parts in candidates if parts
                                  and not parts[0].lower().startswith("data:")
                                  and not _PICTURE_DECORATION.search(parts[0])), "")
        elif tag == "img":
            fields = dict(attrs)
            alt = _label(fields.get("alt"), 120).casefold()
            original = self._picture or fields.get("src", "")
            if (len(alt) >= 8 and not _PICTURE_DECORATION.search(alt)
                    and original and not _PICTURE_DECORATION.search(original)):
                self.image = original

    def handle_endtag(self, tag):
        if tag == self._heading_tag:
            for name in _PLACE_IN_TITLE.findall(self._place_heading):
                self._add_place(name)
            self._heading_tag = ""
        if tag in ("strong", "b"):
            self._place_label = False
        if tag in ("p", "li", "br", *_PAGE_REGIONS):
            self._finish_place_line()
        if tag == self._place_tag:
            label = _label(self._place_text, 120)
            if _POSTAL_PLACE.fullmatch(label):
                self.place = label
            self._place_tag = ""
        if tag in _PAGE_REGIONS:
            self._regions = max(0, self._regions - 1)
        if tag in _CHROME:
            self._chrome = max(0, self._chrome - 1)
        if tag == "picture":
            self._in_picture = False
            self._picture = ""
        elif tag == "title":
            self._title = False

    def handle_data(self, data):
        if self._title and len(self.title) < 120:
            self.title += data[:120 - len(self.title)]
        if self._place_tag and len(self._place_text) < 121:
            self._place_text += data[:121 - len(self._place_text)]
        if self._heading_tag and len(self._place_heading) < 160:
            self._place_heading += data[:160 - len(self._place_heading)]
        if self._place_label and data.strip().casefold() in ("wo:", "ort:", "location:"):
            self._place_line = ""
        elif self._place_line is not None and not self._place_label:
            self._place_line += data[:61 - len(self._place_line)]


def _media_url(page, value):
    if not value:
        return ""
    try:
        return source_url(urljoin(page, value.strip()))
    except ValueError:
        return ""


def _article_metadata(page, markup):
    parser = _PageMetadata()
    try:
        parser.feed(markup)
    except (ValueError, AssertionError):
        pass
    title = _label(parser.meta.get("og:title"), 120) or _label(parser.title, 120)
    image = next((url for value in (parser.image, *(parser.meta.get(tag) for tag in _IMAGE_TAGS))
                  if (url := _media_url(page, value)) and not _PICTURE_DECORATION.search(url)), "")
    video = next((url for tag in _VIDEO_TAGS
                  if (url := _media_url(page, parser.meta.get(tag)))), "")
    if not video and parser.meta.get("og:type", "").casefold().startswith("video."):
        video = page
    place = parser.place
    if _RELATIVE_ADDRESS.match(place):
        # A description such as “in front of the town hall” is not a street.
        # Preserve its postcode but only use a unique proper name on the page.
        names = {name for name in _PLACE_IN_TITLE.findall(title)
                 if name.casefold() not in _GENERIC_PLACES}
        place = f"{names.pop()}, {place.rsplit(',', 1)[1].strip()}" if len(names) == 1 else ""
    city = _PLACE_TITLE_CITY.search(title)
    nearby = [f"{name}, {city[1]}" for name in parser.places] if city else []
    return title, image, video, place, nearby


def _jpeg_size(data):
    offset = 2
    while 0 <= offset < len(data) - 8:
        if data[offset] != 255:
            break
        marker = data[offset + 1]
        offset += 2
        if marker == 255:
            offset -= 1
            continue
        if marker in (0xDA, 0xD9):
            break
        size = int.from_bytes(data[offset:offset + 2], "big")
        if size < 2 or offset + size > len(data):
            break
        if 0xC0 <= marker <= 0xCF and marker not in (0xC4, 0xC8, 0xCC) and size >= 8:
            height, width = struct.unpack_from(">HH", data, offset + 3)
            return width, height
        offset += size
    return 0, 0


def _image_size(data, media_type):
    if media_type == "image/png" and len(data) >= 24 and data.startswith(b"\x89PNG\r\n\x1a\n\0\0\0\rIHDR"):
        return struct.unpack_from(">II", data, 16)
    if media_type == "image/jpeg" and data.startswith(b"\xff\xd8"):
        return _jpeg_size(data)
    if media_type == "image/webp" and len(data) >= 30 and data[:4] == b"RIFF" and data[8:12] == b"WEBP":
        kind = data[12:16]
        if kind == b"VP8 " and data[23:26] == b"\x9d\x01\x2a":
            width, height = struct.unpack_from("<HH", data, 26)
            return width & 0x3FFF, height & 0x3FFF
        if kind == b"VP8L" and data[20] == 0x2F:
            size = int.from_bytes(data[21:25], "little")
            return (size & 0x3FFF) + 1, ((size >> 14) & 0x3FFF) + 1
        if kind == b"VP8X" and not data[20] & 0x02:
            return (int.from_bytes(data[24:27], "little") + 1,
                    int.from_bytes(data[27:30], "little") + 1)
    return 0, 0


def _bounded_image(response):
    media_type = str(response.headers.get("Content-Type") or "").partition(";")[0].strip().lower()
    if response.status != 200 or media_type not in _IMAGE_TYPES:
        return ""
    content_length = response.headers.get("Content-Length")
    if content_length and (not content_length.isdecimal() or int(content_length) > MAX_IMAGE_BYTES):
        return ""
    image = response.read(MAX_IMAGE_BYTES + 1)
    if (not image or len(image) > MAX_IMAGE_BYTES
            or content_length and len(image) != int(content_length)):
        return ""
    width, height = _image_size(image, media_type)
    if not (16 <= width <= MAX_IMAGE_DIMENSION and 16 <= height <= MAX_IMAGE_DIMENSION):
        return ""
    return base64.b64encode(image).decode("ascii")


def _interrupt(sock):
    try:
        sock.shutdown(socket.SHUT_RDWR)
    except OSError:
        pass


def image_preview(page, image, tls_context, *, user_agent):
    """Fetch a publisher's HTTPS preview without redirects or DNS rebinding."""
    try:
        origin, target = urlsplit(page), urlsplit(image)
        publisher = (origin.hostname or "").removeprefix("www.")
        related = (target.hostname == origin.hostname or
                   (origin.hostname == "www." + publisher and target.hostname
                    and target.hostname.endswith("." + publisher)))
        if (origin.scheme != "https" or target.scheme != "https" or not target.hostname
                or not related or origin.port not in (None, 443)
                or target.port not in (None, 443) or not source_url(image)):
            return ""
        deadline = time.monotonic() + PREVIEW_TIMEOUT
        addresses = tuple(dict.fromkeys(row[4][0] for row in socket.getaddrinfo(
            target.hostname, 443, type=socket.SOCK_STREAM)))
        if not addresses or any(not is_public_address(ipaddress.ip_address(ip))
                                for ip in addresses):
            return ""
        path = target.path or "/"
        if target.query:
            path += "?" + target.query
        # Connect to the checked numeric address, then verify TLS against the
        # original host. The request keeps the HTTP Host and TLS SNI intact.
        # A broken address yields a link-only card. Do not retry other CDN
        # addresses during an interactive answer.
        address = next((ip for ip in addresses if ":" not in ip), addresses[0])
        context = tls_context()
        timeout = deadline - time.monotonic()
        if timeout <= 0:
            return ""
        connection = http.client.HTTPSConnection(target.hostname, timeout=timeout, context=context)
        try:
            with socket.create_connection((address, 443), timeout=timeout) as raw:
                raw.settimeout(max(0.001, deadline - time.monotonic()))
                with context.wrap_socket(raw, server_hostname=target.hostname) as tls:
                    timeout = deadline - time.monotonic()
                    if timeout <= 0:
                        return ""
                    tls.settimeout(timeout)
                    # A trickling HTTP peer must not extend the socket's
                    # per-operation timeout across the whole download.
                    cutoff = threading.Timer(timeout, _interrupt, args=(tls,))
                    cutoff.daemon = True
                    cutoff.start()
                    connection.sock = tls
                    try:
                        connection.request("GET", path, headers={
                            "Accept": ", ".join(sorted(_IMAGE_TYPES)), "User-Agent": user_agent,
                        })
                        with connection.getresponse() as response:
                            return _bounded_image(response)
                    finally:
                        cutoff.cancel()
        finally:
            connection.close()
    except (OSError, ValueError, http.client.HTTPException):
        return ""


class SourceCollector:
    """Reference cards from successfully read pages, local to one answer."""

    def __init__(self, *, rich=False, previews=True):
        self.rich = rich
        self._previews = previews
        self._lock = threading.Lock()
        self._cards = {}
        self._preview_requests = {}

    @property
    def cards(self):
        with self._lock:
            return [dict(card) for card in self._cards.values()]

    def for_answer(self, answer):
        cards = answer_cards(self.cards, answer)
        eligible = [card for card in cards if card.get("image_url")
                    and card["number"] in self._preview_requests]
        for card in eligible[:MAX_PREVIEWS]:
            download = self._preview_requests[card["number"]]
            if preview := download(card["url"], card["image_url"]):
                card["image_data"] = preview
        return cards

    def add(self, url, excerpt, response=None, *, get_preview=None, title=""):
        page = source_url(getattr(response, "url", "") or url)
        if not page or not excerpt:
            return None
        key = canonical_url(page)
        with self._lock:
            if key in self._cards:
                return self._cards[key]["number"]
            if len(self._cards) >= MAX_CANDIDATES:
                return None
        meta_title, image, video, place, nearby = _article_metadata(
            page, getattr(response, "markup", ""))
        chosen_title = _label(title, 120) or meta_title
        with self._lock:
            if key in self._cards:
                return self._cards[key]["number"]
            if len(self._cards) >= MAX_CANDIDATES:
                return None
            fields = {"url": page, "number": len(self._cards) + 1, "title": chosen_title,
                      "excerpt": excerpt, "place": place, "places": nearby}
            if self.rich:
                fields.update(image_url=image, video_url=video)
            card = clean_sources([fields], limit=MAX_CANDIDATES)[0]
            if image and self.rich and self._previews and get_preview:
                self._preview_requests[card["number"]] = get_preview
            self._cards[key] = card
            return card["number"]


_ANSWER_URL_RE = re.compile(r"https?://[^\s)>\]\"',;]+", re.IGNORECASE)


def find_unverified_urls(answer: str, *, verified_sources=(), allowed_text: str = ""):
    """Return unique HTTP(S) URLs present in ``answer`` that lack tool backing."""
    def _keys(raw: str):
        cleaned = str(raw or "").strip().rstrip(".,:;!?)]}>*_").lower()
        if not cleaned:
            return ()
        keys = [cleaned, cleaned.rstrip("/")]
        canon = canonical_url(cleaned)
        if canon:
            keys.append(canon)
        return tuple(dict.fromkeys(keys))

    verified = set()
    for item in verified_sources or ():
        url = item.get("url") if isinstance(item, dict) else item
        verified.update(_keys(url))
    for match in _ANSWER_URL_RE.findall(str(allowed_text or "")):
        verified.update(_keys(match))
    unverified = []
    seen = set()
    for match in _ANSWER_URL_RE.findall(str(answer or "")):
        cleaned = match.rstrip(".,:;!?)]}>*_")
        keys = _keys(cleaned)
        if not keys or keys[0] in seen:
            continue
        if any(key in verified for key in keys):
            continue
        seen.update(keys)
        unverified.append(cleaned)
    return unverified


def find_out_of_range_citations(answer: str, max_source: int) -> list[int]:
    """Return sorted citation numbers like ``[4]`` that exceed ``max_source``."""
    ceiling = max(0, int(max_source or 0))
    bad: set[int] = set()
    for match in _SOURCE_NUMBERS.finditer(str(answer or "")):
        for raw_num in match.group(1).split(","):
            raw_num = raw_num.strip()
            if not raw_num.isdigit():
                continue
            num = int(raw_num)
            if num < 1 or num > ceiling:
                bad.add(num)
    return sorted(bad)


_CLAIM_SENTENCE = re.compile(r"(?<=[.!?])\s+|\n+")
_CLAIM_NEGATION = re.compile(
    r"\b(?:nicht|kein\w*|nichts|never|not|no)\b", re.IGNORECASE)
_CLAIM_MODAL = re.compile(
    r"\b(?:kann|kannst|können|könnte|könntest|würde|würdest|werden|wird|"
    r"will|can|could|would|should|soll|sollte|möchte|might|may)\b",
    re.IGNORECASE)
_NOTE_CLAIM = re.compile(
    r"(?:\b(?:notiz|note|notizen|notes)\b[^.!?\n]{0,80}"
    r"\b(?:erstellt|geschrieben|gespeichert|angelegt|created|saved|written|stored)\b"
    r"|\b(?:erstellt|geschrieben|gespeichert|angelegt|created|saved|written|stored)\b"
    r"[^.!?\n]{0,40}\b(?:notiz|note|notizen|notes)\b)",
    re.IGNORECASE)
_WORKSPACE_CLAIM = re.compile(
    r"(?=.*\b(?:edgeever|workspace)\b)"
    r"(?=.*\b(?:notiz|note|notizen|notes)\b)"
    r"(?=.*\b(?:erstellt|geschrieben|gespeichert|angelegt|aktualisiert|"
    r"created|saved|written|stored|updated)\b).+",
    re.IGNORECASE | re.DOTALL)
_DOCUMENT_EXPORT_CLAIM = re.compile(
    r"(?:\b(?:datei|dokument|file|document|export|dateien|dokumente|files|documents|exports)\b"
    r"[^.!?\n]{0,80}\b(?:exportiert|gespeichert|erstellt|exported|saved|created)\b"
    r"|\b(?:exportiert|exported)\b[^.!?\n]{0,60}"
    r"\b(?:docx|odt|rtf|html|pdf|xlsx|csv|svg|drawio|datei|file|dokument|document)\b)",
    re.IGNORECASE)


def find_unbacked_work_claims(answer: str, successful_tools=()) -> list[str]:
    """Return write actions the answer claims without a successful tool call.

    This is the prompt-free honesty guard shared by Ask, Voice and the offline
    skill evaluator. Modal sentences ("I can save a note") and negated
    sentences ("the note was not saved") are intentionally ignored.
    """
    tools = {str(name) for name in (successful_tools or ()) if name}
    missing: list[str] = []

    def add(action: str) -> None:
        if action not in missing:
            missing.append(action)

    for sentence in _CLAIM_SENTENCE.split(str(answer or "")):
        if (not sentence.strip() or _CLAIM_NEGATION.search(sentence)
                or _CLAIM_MODAL.search(sentence)):
            continue
        if _WORKSPACE_CLAIM.search(sentence):
            if "workspace_write" not in tools:
                add("workspace_write")
            continue
        if _NOTE_CLAIM.search(sentence) and not ({"note_write", "workspace_write"} & tools):
            add("note_write")
        if _DOCUMENT_EXPORT_CLAIM.search(sentence) and "document_export" not in tools:
            add("document_export")
    return missing
