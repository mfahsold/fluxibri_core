"""Local document extraction for the household tool ``document_read``.

A household member hands over a path - a PDF from the tax office, a CSV
account statement, a photograph of an invoice, a text file. The extraction
happens on this machine: ``pdftotext`` and ``tesseract`` if the operator
installed them, the standard library otherwise. Nothing is uploaded; there
is no endpoint that would accept an upload.

The tool hands the model *text*, never an interpretation. A picture that
should be understood is still a vision-tier request.

Standard library only, like ``fluxibri/tools.py``: the external converters
are optional helpers, detected at call time and never installed from here.

Limits come from ``harness/memory_depth.py``: the grant the gate gave the
turn decides how much of a document is read, exactly as it decides how
much memory recall may inject.
"""

from __future__ import annotations

import base64

import csv
import hashlib
import io
import json
import os
from pathlib import Path
import re
import shutil
import stat
import subprocess
import tempfile
import time
from typing import Dict, List, Mapping, Optional, Set, Tuple

from .config import ConfigError, load
from .search_core import bm25_scores, select_passages
from .ui_strings import model_text

# A document must be named by the user and resolve inside an allowed root.
# Operators can add shared folders in config.json, or through the older env setting.
ALLOWED_ROOTS = ("~", "/tmp", "/private/tmp", "/Volumes")
MAX_FILE_BYTES = 64 * 1024 * 1024
TEXT_SUFFIXES = frozenset({
    ".txt", ".text", ".md", ".markdown", ".rst", ".org",
    ".csv", ".tsv", ".json", ".jsonl", ".yaml", ".yml", ".toml", ".ini", ".cfg",
    ".log", ".html", ".htm", ".xml", ".eml", ".srt", ".vtt",
})
OCR_SUFFIXES = frozenset({".png", ".jpg", ".jpeg", ".tif", ".tiff", ".webp", ".bmp"})
VISION_MIME = {".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg",
               ".webp": "image/webp"}
# Base64 plus request metadata must fit in the gate's request body.
MAX_VISION_BYTES = 16 * 1024 * 1024
PDF_SUFFIXES = frozenset({".pdf"})
OFFICE_SUFFIXES = frozenset({".docx", ".xlsx", ".pptx"})
MAX_LOCATED_SEGMENTS = 128
MAX_CONVERTER_OUTPUT_BYTES = 16 * 1024 * 1024
_DOCUMENT_CITATION = re.compile(r"\[D([1-9][0-9]{0,2})\]")
_VERSION = re.compile(r"[a-f0-9]{64}")
OCR_LANGUAGE = "deu"
OCR_TIMEOUT_S = 180
PDF_TIMEOUT_S = 60
PDF_OCR_DPI = 150
PDF_OCR_MAX_PAGES = 8
PDF_OCR_MAX_IMAGE_BYTES = 16 * 1024 * 1024
_CONTROL = re.compile(r"[\x00-\x08\x0e-\x1f]")
_DOCUMENT_PATH = re.compile(
    r"""(?:^|[\s(])(?:«(?P<guillemet>(?:~/|/)[^»\r\n]+)»|"""
    r"""["'„“`](?P<quoted>(?:~/|/)[^"'“”»`\r\n]+)["'“”»`]|"""
    r"""(?P<bare>(?:~/|/)[^\s"'«»„“”`()\[\],;]+))""")
_DOCUMENT_REFERENCE = re.compile(
    r"\b(?:(?:(?:der|dem|das|die)selbe[nm]?|dies(?:er|em|es|e)|(?:der|dem|die|das) gleich(?:e|en))\s+"
    r"(?:datei|dokument|rechnung|beleg|pdf|tabelle|text|bild|foto|brief)|"
    r"(?:this|same)\s+(?:document|invoice|file|table|image|picture|photo))\b", re.IGNORECASE)
_VISUAL_REQUEST = re.compile(
    r"\b(?:beschreib\w*|describe|was siehst du|was (?:ist|sieht man|erkennst du) auf|"
    r"was zeigt\s+(?:das|dieses|mein)\s+(?:bild|foto)|"
    r"what (?:do you see|does (?:this|the) (?:image|photo|picture) show|is (?:in|on) (?:this|the) (?:image|photo|picture)))\b",
    re.IGNORECASE)


def refers_to_document(question: str) -> bool:
    return bool(_DOCUMENT_REFERENCE.search(question))


class DocumentError(Exception):
    """A refusal or failure, reported by the tool as ``werkzeug-fehler:``."""


def _named_path(match) -> str:
    return os.path.expanduser(match["guillemet"] or match["quoted"]
                              or match["bare"].rstrip(".,!?:"))


def document_path(text: str) -> str:
    """Return the first document path named in a request, preserving its case."""
    for match in _DOCUMENT_PATH.finditer(str(text or "")):
        path = _named_path(match)
        if Path(path).suffix.lower() in TEXT_SUFFIXES | OCR_SUFFIXES | PDF_SUFFIXES | OFFICE_SUFFIXES:
            return path
    return ""


def without_document_path(question: str, path: str) -> str:
    """Keep the request wording while omitting the selected local path."""
    for match in _DOCUMENT_PATH.finditer(question):
        if _named_path(match) == path:
            return (question[:match.start()] + " " + question[match.end():]).strip()
    return question


def visual_request(question: str, path: str) -> bool:
    return (Path(path).suffix.lower() in OCR_SUFFIXES
            and bool(_VISUAL_REQUEST.search(without_document_path(question, path))))


def vision_content(question: str, raw_path: str, *, version: str = "") -> Tuple[list, str]:
    """Package one explicitly selected local image for the vision gate."""
    try:
        path = resolve_path(raw_path)
        mime = VISION_MIME.get(path.suffix.lower())
        if mime is None:
            raise VisionInputError("ask.vision_format")
        data = _snapshot(path, MAX_VISION_BYTES)
    except PermissionError as error:
        raise VisionInputError("ask.vision_permission") from error
    except (OSError, DocumentError) as error:
        raise VisionInputError("ask.vision_unreadable") from error
    if len(data) > MAX_VISION_BYTES:
        raise VisionInputError("ask.vision_size")
    actual_version = hashlib.sha256(data).hexdigest()
    if version and version != actual_version:
        raise VisionInputError("ask.document_changed")
    valid = (data.startswith(b"\x89PNG\r\n\x1a\n") if mime == "image/png"
             else data.startswith(b"\xff\xd8\xff") if mime == "image/jpeg"
             else data.startswith(b"RIFF") and data[8:12] == b"WEBP")
    if not valid:
        raise VisionInputError("ask.vision_unreadable")
    encoded = base64.b64encode(data).decode("ascii")
    return [{"type": "text", "text": without_document_path(question, raw_path)},
            {"type": "image_url", "image_url": {"url": f"data:{mime};base64,{encoded}"}}], actual_version


class VisionInputError(Exception):
    """A display-string key for an image that cannot be sent."""


def allowed_roots(config: Optional[Mapping] = None) -> Tuple[str, ...]:
    """Use the effective household document folders for both clients and readers."""
    if config is None:
        try:
            config = load()
        except ConfigError as error:
            raise DocumentError(model_text("documents.tool_error.configuration")) from error
    roots = list(ALLOWED_ROOTS) + [tempfile.gettempdir()]
    if "documents" in config:
        roots.extend(config["documents"].get("roots", []))
    else:
        legacy = os.environ.get("FLUXIBRI_DOCUMENT_ROOTS", "").split(os.pathsep)
        roots.extend(root.strip() for root in legacy)
    expanded = (os.path.expanduser(root) for root in roots)
    resolved = {os.path.realpath(root) for root in expanded if os.path.isabs(root)}
    return tuple(sorted(resolved - {os.path.sep}))


def resolve_path(raw: str) -> Path:
    """Resolve a user-supplied path and refuse anything outside the house.

    Symlinks are resolved first, so a link inside the home directory
    cannot point the tool at ``/etc/shadow``. Absolute paths only: a
    relative one would depend on the service working directory, which the
    user cannot see.
    """
    text = str(raw or "").strip().strip(chr(34)).strip(chr(39))
    if not text:
        raise DocumentError(model_text("documents.tool_error.missing_path"))
    if not text.startswith(("/", "~")):
        raise DocumentError(model_text("documents.tool_error.relative_path"))
    path = Path(os.path.realpath(os.path.expanduser(text)))
    if not path.exists():
        raise DocumentError(model_text("documents.tool_error.not_found", name=path.name))
    if path.is_dir():
        raise DocumentError(model_text("documents.tool_error.is_dir"))
    if not path.is_file():
        raise DocumentError(model_text("documents.tool_error.unreadable"))
    roots = allowed_roots()
    if not any(path == Path(root) or Path(root) in path.parents for root in roots):
        raise DocumentError(model_text("documents.tool_error.outside"))
    size = path.stat().st_size
    if size > MAX_FILE_BYTES:
        raise DocumentError(model_text("documents.tool_error.too_large", size=size / 1024 / 1024,
                               limit=MAX_FILE_BYTES // (1024 * 1024)))
    return path


def _snapshot(path: Path, limit: int) -> bytes:
    with os.fdopen(os.open(path, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK), "rb") as handle:
        if not stat.S_ISREG(os.fstat(handle.fileno()).st_mode):
            raise OSError("document is not a regular file")
        return handle.read(limit + 1)


def converter(name: str) -> Optional[str]:
    """An optional local converter, or None. Never installed from here."""
    resolved = shutil.which(name)
    if resolved:
        return resolved
    for candidate in ("/opt/homebrew/bin/" , "/usr/local/bin/" , "/usr/bin/"):
        if os.access(candidate + name, os.X_OK):
            return candidate + name
    return None


def configured_converter() -> str:
    from .config import ConfigError, load

    if "FLUXIBRI_DOCUMENT_CONVERTER" in os.environ:
        return os.environ["FLUXIBRI_DOCUMENT_CONVERTER"].strip()
    try:
        return load()["runtime"].get("document_converter", "")
    except ConfigError:
        return ""


def _run(argv: List[str], timeout: int, payload: Optional[bytes] = None) -> Tuple[int, str, str]:
    done = subprocess.run(argv, input=payload, capture_output=True, timeout=timeout, check=False)
    return (done.returncode, done.stdout.decode("utf-8", "replace"),
            done.stderr.decode("utf-8", "replace"))


def _pdf_page_count(data: bytes) -> int:
    """The page count from the PDF tree: no external tool needed."""
    counts = [int(match.group(1)) for match in re.finditer(rb"/Count\s+(\d+)", data)]
    counts = [value for value in counts if 0 < value <= 20000]
    pages = max(counts, default=0)
    if not pages:
        pages = len(re.findall(rb"/Type\s*/Page\b(?!s)", data))
    return pages


def _pdfinfo_pages(payload: bytes) -> int:
    pdfinfo = converter("pdfinfo")
    if not pdfinfo:
        return 0
    try:
        code, out, _err = _run([pdfinfo, "-"], PDF_TIMEOUT_S, payload)
    except (OSError, subprocess.TimeoutExpired):
        return 0
    if code != 0:
        return 0
    match = re.search(r"^Pages:\s*(\d+)\s*$", out, re.MULTILINE)
    if not match:
        return 0
    pages = int(match.group(1))
    return pages if 0 < pages <= 20000 else 0


def pdf_pages(path: Path) -> int:
    payload = path.read_bytes()
    return _pdf_page_count(payload) or _pdfinfo_pages(payload)


def _pdf_text(payload: bytes, wanted: int) -> Tuple[str, str]:
    """Extracted PDF text and the engine that produced it."""
    pdftotext = converter("pdftotext")
    if not pdftotext:
        raise DocumentError(model_text("documents.tool_error.no_pdf"))
    argv = [pdftotext, "-enc", "UTF-8"]
    if wanted:
        argv += ["-l", str(wanted)]
    try:
        code, out, err = _run(argv + ["-", "-"], PDF_TIMEOUT_S, payload)
    except subprocess.TimeoutExpired as error:
        raise DocumentError(model_text("documents.tool_error.converter", engine="pdftotext",
                                       detail="timeout")) from error
    if code != 0:
        raise DocumentError(model_text("documents.tool_error.converter", engine="pdftotext",
                                       detail=(err.strip() or "ohne Meldung")[:200]))
    return out, "pdftotext"


def ocr_languages(tesseract: str) -> Set[str]:
    try:
        code, out, _err = _run([tesseract, "--list-langs"], 30)
    except (OSError, subprocess.TimeoutExpired):
        return set()
    if code != 0:
        return set()
    return {line.strip() for line in out.splitlines()
            if line.strip() and not line.lower().startswith("list of")}


def _ocr_language(tesseract: str) -> str:
    languages = ocr_languages(tesseract)
    return (OCR_LANGUAGE if OCR_LANGUAGE in languages
            else "eng" if "eng" in languages
            else sorted(languages)[0] if languages else OCR_LANGUAGE)


def _ocr(payload: bytes, *, tesseract: Optional[str] = None,
         language: Optional[str] = None, timeout: int = OCR_TIMEOUT_S) -> Tuple[str, str]:
    tesseract = tesseract or converter("tesseract")
    if not tesseract:
        raise DocumentError(model_text("documents.tool_error.no_ocr"))
    if language is None:
        language = _ocr_language(tesseract)
    try:
        code, out, err = _run([tesseract, "stdin", "stdout", "-l", language], timeout, payload)
    except subprocess.TimeoutExpired as error:
        raise DocumentError(model_text("documents.tool_error.converter", engine="tesseract",
                                       detail="timeout")) from error
    if code != 0:
        raise DocumentError(model_text("documents.tool_error.converter", engine="tesseract",
                                       detail=(err.strip() or "ohne Meldung")[:200]))
    return out, "tesseract %s" % language


def _pdf_ocr_pages(payload: bytes, pages: List[int]) -> Tuple[List[Tuple[str, str]], str, int]:
    """OCR selected pages of a PDF locally, bounded in pages and time."""
    pdftoppm = converter("pdftoppm")
    tesseract = converter("tesseract")
    if not pdftoppm or not tesseract:
        raise DocumentError(model_text("documents.tool_error.no_pdf_text"))
    language = _ocr_language(tesseract)
    engine = "pdftoppm+tesseract %s" % language
    deadline = time.monotonic() + OCR_TIMEOUT_S
    located: List[Tuple[str, str]] = []
    processed = 0
    with tempfile.TemporaryDirectory(prefix="fluxibri-pdf-ocr-") as temporary:
        folder = Path(temporary)
        source = folder / "input.pdf"
        source.write_bytes(payload)
        for page in pages[:PDF_OCR_MAX_PAGES]:
            remaining = deadline - time.monotonic()
            if remaining <= 0:
                break
            prefix = folder / ("page-%d" % page)
            try:
                code, _out, err = _run([
                    pdftoppm, "-png", "-r", str(PDF_OCR_DPI),
                    "-f", str(page), "-l", str(page), "-singlefile",
                    str(source), str(prefix),
                ], max(1, min(PDF_TIMEOUT_S, int(remaining))))
            except subprocess.TimeoutExpired as error:
                if located:
                    break
                raise DocumentError(model_text("documents.tool_error.converter",
                                               engine="pdftoppm", detail="timeout")) from error
            image = prefix.with_suffix(".png")
            if code != 0 or not image.is_file():
                if located:
                    break
                raise DocumentError(model_text("documents.tool_error.converter",
                                               engine="pdftoppm",
                                               detail=(err.strip() or "no page image")[:200]))
            if image.stat().st_size > PDF_OCR_MAX_IMAGE_BYTES:
                if located:
                    break
                raise DocumentError(model_text("documents.tool_error.converter",
                                               engine="pdftoppm", detail="page image too large"))
            processed += 1
            remaining = deadline - time.monotonic()
            if remaining <= 0:
                break
            try:
                text, _engine = _ocr(image.read_bytes(), tesseract=tesseract,
                                     language=language,
                                     timeout=max(1, min(OCR_TIMEOUT_S, int(remaining))))
            except DocumentError:
                if located:
                    break
                raise
            if text.strip():
                located.append(("PDF p. %d" % page, text))
    if not located:
        raise DocumentError(model_text("documents.tool_error.no_pdf_text"))
    return located, engine, processed


def _pdf_extract(payload: bytes, pages: int, pages_limit: int):
    """Return located PDF pages, engine name and an optional pages_read cap."""
    pdftotext = converter("pdftotext")
    if not pdftotext:
        raise DocumentError(model_text("documents.tool_error.no_pdf"))
    text, engine = _pdf_text(payload, pages_limit)
    page_texts = text.split("\f")
    limit = pages_limit or pages or len(page_texts)
    if pages and limit > pages:
        limit = pages
    located: List[Tuple[str, str]] = []
    missing: List[int] = []
    for index, part in enumerate(page_texts[:limit], 1):
        if part.strip():
            located.append(("PDF p. %d" % index, part))
        else:
            missing.append(index)
    if text.strip():
        # A hybrid PDF: OCR only empty pages within the requested read window.
        if missing:
            try:
                extra, _ocr_engine, _processed = _pdf_ocr_pages(payload, missing)
                located = sorted(located + extra,
                                 key=lambda item: int(item[0].rsplit(" ", 1)[1]))
            except DocumentError:
                pass
        return located, engine, None
    # No selectable text at all: use local page rendering plus OCR, bounded.
    if pages_limit:
        candidates = list(range(1, min(pages_limit, pages or pages_limit) + 1))
    elif pages:
        candidates = list(range(1, pages + 1))
    else:
        candidates = list(range(1, PDF_OCR_MAX_PAGES + 1))
    try:
        located, engine, processed = _pdf_ocr_pages(payload, candidates)
    except DocumentError as error:
        if str(error) != model_text("documents.tool_error.no_pdf_text"):
            raise
        raise DocumentError(model_text("documents.tool_error.no_pdf_text")) from error
    return located, engine, processed


def _decode_text(payload: bytes) -> str:
    for charset in ("utf-8", "utf-16", "iso-8859-15", "cp1252"):
        try:
            text = payload.decode(charset)
        except UnicodeDecodeError:
            continue
        if not _CONTROL.search(text):
            return text
    raise DocumentError(model_text("documents.tool_error.binary"))


def csv_delimiter(text: str) -> str:
    head = "\n".join(text.splitlines()[:3])
    try:
        return csv.Sniffer().sniff(head, delimiters=";,\t|").delimiter
    except csv.Error:
        return ";" if head.count(";") > head.count(",") else ","


def _csv_rows(text: str) -> List[str]:
    """A CSV row per line, cells separated by a visible bar for the model."""
    try:
        rows = list(csv.reader(io.StringIO(text), delimiter=csv_delimiter(text)))
    except csv.Error:
        return []
    width = max((len(row) for row in rows), default=0)
    if len(rows) < 2 or width < 2:
        return []
    return [" | ".join(cell.strip() for cell in row) for row in rows]


def _kind(suffix: str) -> str:
    if suffix in PDF_SUFFIXES:
        return "pdf"
    if suffix in OCR_SUFFIXES:
        return "bild"
    if suffix in (".csv", ".tsv"):
        return "tabelle"
    if suffix in OFFICE_SUFFIXES:
        return suffix[1:]
    return "text"


def _located_converter(executable: str, payload: bytes, file_type: str, pages_limit: int):
    with tempfile.TemporaryFile() as output:
        done = subprocess.run([executable, "-", "--json", "--type", file_type], input=payload,
                              stdout=output, stderr=subprocess.PIPE, timeout=PDF_TIMEOUT_S,
                              check=False)
        output.seek(0)
        encoded = output.read(MAX_CONVERTER_OUTPUT_BYTES + 1)
    if done.returncode or len(encoded) > MAX_CONVERTER_OUTPUT_BYTES:
        raise ValueError("oa-convert failed or exceeded its output budget")
    document = json.loads(encoded)
    segments = []
    for segment in document["segments"]:
        if segment.get("type") != "text" or not isinstance(segment.get("text"), str):
            continue
        locator = segment.get("locator") or {}
        if file_type == "pdf":
            page = locator.get("page")
            if type(page) is not int or page < 1 or (pages_limit and page > pages_limit):
                continue
            label = f"PDF p. {page}"
        elif file_type == "xlsx":
            sheet, cells = locator.get("sheet"), locator.get("cell_range")
            if not isinstance(sheet, str) or not re.fullmatch(r"[A-Z]+[0-9]+(?::[A-Z]+[0-9]+)?", str(cells)):
                continue
            label = f"{sheet}!{cells}"
        else:
            number = locator.get("slide" if file_type == "pptx" else "paragraph")
            if type(number) is not int or number < 1:
                continue
            label = f"{'Slide' if file_type == 'pptx' else 'Paragraph'} {number}"
        segments.append((label, segment["text"]))
    return segments


def previous_reference(turns) -> Tuple[str, str]:
    for turn in reversed(turns):
        if turn.get("document"):
            return turn["document"], clean_version(turn.get("document_version"))
    return "", ""


def clean_version(value) -> str:
    return value if isinstance(value, str) and _VERSION.fullmatch(value) else ""


class DocumentChanged(DocumentError):
    """The previously read document no longer has the same bytes."""


def _select_segments(located, char_limit, query):
    indexed = list(enumerate(located[:MAX_LOCATED_SEGMENTS], 1))
    if query and sum(len(value) + 1 for _, (_, value) in indexed) > char_limit:
        scores = bm25_scores(query, [value for _, (_, value) in indexed])
        if any(scores):
            indexed = sorted((entry for entry in indexed if scores[entry[0] - 1] > 0),
                             key=lambda entry: (-scores[entry[0] - 1], entry[0]))
    segments = []
    remaining = char_limit
    for index, (location, text) in indexed:
        if remaining <= 0:
            break
        if query and len(text) > remaining:
            if segments:
                continue
            text = select_passages(text, query, remaining)
        value = text[:remaining]
        if value:
            segments.append((index, {"id": f"D{index}", "location": location, "text": value}))
            remaining -= len(value) + 1
    return [segment for _, segment in sorted(segments)]


def extract(raw_path: str, pages_limit: int = 0, char_limit: int = 4000, *,
            version: str = "", query: str = "") -> Dict:
    """Read one local file and return its text plus a local receipt.

    ``pages_limit`` 0 means every page; ``char_limit`` bounds the text that
    is handed on. Follow-ups can rank the available passages without changing
    their identifiers or the source version.
    """
    path = resolve_path(raw_path)
    try:
        payload = _snapshot(path, MAX_FILE_BYTES)
    except OSError as error:
        raise DocumentError(model_text("documents.tool_error.unreadable")) from error
    if len(payload) > MAX_FILE_BYTES:
        raise DocumentError(model_text("documents.tool_error.too_large", size=len(payload) / 1024 / 1024,
                                       limit=MAX_FILE_BYTES // (1024 * 1024)))
    actual_version = hashlib.sha256(payload).hexdigest()
    if version and version != actual_version:
        raise DocumentChanged(model_text("documents.tool_error.changed"))
    suffix = path.suffix.lower()
    engine = "Textdatei"
    pages = ((_pdf_page_count(payload) or _pdfinfo_pages(payload))
             if suffix in PDF_SUFFIXES else 0)
    located = []
    pdf_read = None
    executable = configured_converter()
    if executable and suffix in OFFICE_SUFFIXES | PDF_SUFFIXES:
        try:
            located = _located_converter(executable, payload, suffix[1:], pages_limit)
        except (OSError, ValueError, KeyError, TypeError, AttributeError, subprocess.SubprocessError):
            if suffix in OFFICE_SUFFIXES:
                raise DocumentError(model_text("documents.tool_error.office_failed"))
        if located:
            engine = "oa-convert"
    if suffix in OFFICE_SUFFIXES:
        if not located:
            raise DocumentError(model_text("documents.tool_error.office_failed" if executable
                                           else "documents.tool_error.no_office"))
    elif suffix in PDF_SUFFIXES and not located:
        located, engine, pdf_read = _pdf_extract(payload, pages, pages_limit)
    elif suffix in OCR_SUFFIXES:
        text, engine = _ocr(payload)
        located = [("OCR image", text)]
    elif suffix not in PDF_SUFFIXES:
        text = _decode_text(payload)
        rows = _csv_rows(text) if suffix in (".csv", ".tsv") else []
        if rows:
            located = [(f"Row {index}", row) for index, row in enumerate(rows, 1)]
        else:
            lines = text.splitlines()
            located = [(f"Lines {index + 1}–{min(index + 12, len(lines))}",
                        "\n".join(lines[index:index + 12])) for index in range(0, len(lines), 12)]
    located = [(label, value) for label, content in located
               if (value := re.sub(r"\n{3,}", "\n\n", content.strip()))]
    if not located:
        raise DocumentError("werkzeug-fehler: Die Datei enthaelt keinen lesbaren Text.")
    segments = _select_segments(located, char_limit, query)
    excerpt = "\n".join(segment["text"] for segment in segments)
    chars = sum(len(value) + 1 for _, value in located) - 1
    if suffix in PDF_SUFFIXES:
        pages_read = (pdf_read if pdf_read is not None
                      else pages if not pages_limit else min(pages, pages_limit))
    else:
        pages_read = pages if not pages_limit else min(pages, pages_limit)
    return {
        "path": str(path),
        "name": path.name,
        "kind": _kind(suffix),
        "engine": engine,
        "pages": pages,
        "pages_read": pages_read,
        "chars": chars,
        "truncated": len(excerpt) < chars,
        "text": excerpt,
        "version": actual_version,
        "segments": segments,
    }


def receipt(result: Dict, depth_name: str = "") -> str:
    """What happened locally, in one line: the same honesty as a refusal."""
    if result["kind"] == "pdf":
        pages = ("%d Seiten" % result["pages"]) if result["pages"] else "Seitenzahl unbekannt"
        if result["pages"] and result["pages_read"] < result["pages"]:
            pages += ", davon %d gelesen" % result["pages_read"]
        what = "PDF gelesen mit %s in diesem Haus, %s" % (result["engine"], pages)
    elif result["kind"] == "bild":
        what = model_text("documents.receipt.image", engine=result["engine"])
    else:
        what = model_text("documents.receipt.other", kind=result["kind"].capitalize())
    line = model_text("documents.receipt", what=what)
    if depth_name:
        line += model_text("documents.receipt.depth", depth=depth_name)
    return line


def render(result: Dict, depth_name: str = "") -> str:
    """The tool answer: the local receipt, then the text itself."""
    excerpt = "\n".join("[{id}] {location}\n{text}".format(**segment)
                        for segment in result["segments"])
    body = "Datei: %s\n%s\n\n%s" % (result["name"], receipt(result, depth_name), excerpt)
    if result["truncated"]:
        body += ("\n\n[Auszug: %d von %d Zeichen. Ein groesseres Sonnenfenster liest mehr.]"
                 % (len(result["text"]), result["chars"]))
    return body


def citations(answer: str, result: Optional[Dict]) -> list:
    if not result:
        return []
    selected = set(_DOCUMENT_CITATION.findall(answer))
    return [{"id": segment["id"], "file": result["name"], "location": segment["location"]}
            for segment in result["segments"] if segment["id"][1:] in selected][:8]


def citation_text(answer: str, sources: list) -> str:
    if not sources:
        return answer
    lines = ["[{id}] {file} · {location}".format(**source) for source in sources]
    return "\n".join([answer, "", *lines])
