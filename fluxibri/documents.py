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
import io
import os
from pathlib import Path
import re
import shutil
import subprocess
import tempfile
from typing import Dict, List, Optional, Set, Tuple

from .ui_strings import model_text

# A document must be named by the user and resolve inside an allowed root.
# Operators can add shared folders through FLUXIBRI_DOCUMENT_ROOTS.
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
OCR_LANGUAGE = "deu"
OCR_TIMEOUT_S = 180
PDF_TIMEOUT_S = 60
_CONTROL = re.compile(r"[\x00-\x08\x0e-\x1f]")
_DOCUMENT_PATH = re.compile(
    r"""(?:^|[\s(])(?:«(?P<guillemet>(?:~/|/)[^»\r\n]+)»|"""
    r"""["'„“`](?P<quoted>(?:~/|/)[^"'“”»`\r\n]+)["'“”»`]|"""
    r"""(?P<bare>(?:~/|/)[^\s"'«»„“”`()\[\],;]+))""")
_DOCUMENT_REFERENCE = re.compile(
    r"\b(?:(?:derselben|demselben|dieser|diesem|(?:der|dem|die|das) gleich(?:e|en))\s+"
    r"(?:datei|dokument|rechnung|beleg|pdf|tabelle|text|bild|foto|brief)|"
    r"(?:this|same)\s+(?:image|picture|photo))\b", re.IGNORECASE)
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
        if Path(path).suffix.lower() in TEXT_SUFFIXES | OCR_SUFFIXES | PDF_SUFFIXES:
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


def vision_content(question: str, raw_path: str) -> list:
    """Package one explicitly selected local image for the vision gate."""
    try:
        path = resolve_path(raw_path)
        mime = VISION_MIME.get(path.suffix.lower())
        if mime is None:
            raise VisionInputError("ask.vision_format")
        with path.open("rb") as handle:
            data = handle.read(MAX_VISION_BYTES + 1)
    except PermissionError as error:
        raise VisionInputError("ask.vision_permission") from error
    except (OSError, DocumentError) as error:
        raise VisionInputError("ask.vision_unreadable") from error
    if len(data) > MAX_VISION_BYTES:
        raise VisionInputError("ask.vision_size")
    valid = (data.startswith(b"\x89PNG\r\n\x1a\n") if mime == "image/png"
             else data.startswith(b"\xff\xd8\xff") if mime == "image/jpeg"
             else data.startswith(b"RIFF") and data[8:12] == b"WEBP")
    if not valid:
        raise VisionInputError("ask.vision_unreadable")
    encoded = base64.b64encode(data).decode("ascii")
    return [{"type": "text", "text": without_document_path(question, raw_path)},
            {"type": "image_url", "image_url": {"url": f"data:{mime};base64,{encoded}"}}]


class VisionInputError(Exception):
    """A display-string key for an image that cannot be sent."""


def allowed_roots() -> Tuple[str, ...]:
    extra = os.environ.get("FLUXIBRI_DOCUMENT_ROOTS", "").strip()
    roots = list(ALLOWED_ROOTS) + [tempfile.gettempdir()]
    roots += [part.strip() for part in extra.split(":") if part.strip()]
    resolved = {os.path.realpath(os.path.expanduser(root)) for root in roots}
    return tuple(sorted(resolved))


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


def converter(name: str) -> Optional[str]:
    """An optional local converter, or None. Never installed from here."""
    resolved = shutil.which(name)
    if resolved:
        return resolved
    for candidate in ("/opt/homebrew/bin/" , "/usr/local/bin/" , "/usr/bin/"):
        if os.access(candidate + name, os.X_OK):
            return candidate + name
    return None


def _run(argv: List[str], timeout: int) -> Tuple[int, str, str]:
    done = subprocess.run(argv, capture_output=True, timeout=timeout, check=False)
    return (done.returncode, done.stdout.decode("utf-8", "replace"),
            done.stderr.decode("utf-8", "replace"))


def pdf_pages(path: Path) -> int:
    """The page count from the PDF tree: no external tool needed."""
    data = path.read_bytes()
    counts = [int(match.group(1)) for match in re.finditer(rb"/Count\s+(\d+)", data)]
    counts = [value for value in counts if 0 < value <= 20000]
    pages = max(counts, default=0)
    if not pages:
        pages = len(re.findall(rb"/Type\s*/Page\b(?!s)", data))
    return pages


def _pdf_text(path: Path, wanted: int) -> Tuple[str, str]:
    """Extracted PDF text and the engine that produced it."""
    pdftotext = converter("pdftotext")
    if not pdftotext:
        raise DocumentError(model_text("documents.tool_error.no_pdf"))
    argv = [pdftotext, "-enc", "UTF-8"]
    if wanted:
        argv += ["-l", str(wanted)]
    code, out, err = _run(argv + [str(path), "-"], PDF_TIMEOUT_S)
    if code != 0:
        raise DocumentError(model_text("documents.tool_error.converter", engine="pdftotext",
                                       detail=(err.strip() or "ohne Meldung")[:200]))
    if not out.strip():
        raise DocumentError(model_text("documents.tool_error.no_pdf_text"))
    return out, "pdftotext"


def ocr_languages(tesseract: str) -> Set[str]:
    code, out, _err = _run([tesseract, "--list-langs"], 30)
    if code != 0:
        return set()
    return {line.strip() for line in out.splitlines()
            if line.strip() and not line.lower().startswith("list of")}


def _ocr(path: Path) -> Tuple[str, str]:
    tesseract = converter("tesseract")
    if not tesseract:
        raise DocumentError(model_text("documents.tool_error.no_ocr"))
    languages = ocr_languages(tesseract)
    language = (OCR_LANGUAGE if OCR_LANGUAGE in languages
                else "eng" if "eng" in languages
                else sorted(languages)[0] if languages else OCR_LANGUAGE)
    code, out, err = _run([tesseract, str(path), "stdout", "-l", language], OCR_TIMEOUT_S)
    if code != 0:
        raise DocumentError(model_text("documents.tool_error.converter", engine="tesseract",
                                       detail=(err.strip() or "ohne Meldung")[:200]))
    return out, "tesseract %s" % language


def _decode_text(path: Path) -> str:
    payload = path.read_bytes()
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


def _csv_as_table(text: str) -> str:
    """A CSV row per line, cells separated by a visible bar for the model."""
    try:
        rows = list(csv.reader(io.StringIO(text), delimiter=csv_delimiter(text)))
    except csv.Error:
        return text
    width = max((len(row) for row in rows), default=0)
    if len(rows) < 2 or width < 2:
        return text
    return "\n".join(" | ".join(cell.strip() for cell in row) for row in rows)


def _kind(suffix: str) -> str:
    if suffix in PDF_SUFFIXES:
        return "pdf"
    if suffix in OCR_SUFFIXES:
        return "bild"
    if suffix in (".csv", ".tsv"):
        return "tabelle"
    return "text"


def _keep_pages(text: str, wanted: int) -> str:
    """pdftotext separates pages with form feeds; keep the first ones."""
    if not wanted:
        return text
    return "\f".join(text.split("\f")[:wanted])


def extract(raw_path: str, pages_limit: int = 0, char_limit: int = 4000) -> Dict:
    """Read one local file and return its text plus a local receipt.

    ``pages_limit`` 0 means every page; ``char_limit`` bounds the text that
    is handed on.
    """
    path = resolve_path(raw_path)
    suffix = path.suffix.lower()
    engine = "Textdatei"
    pages = 0
    if suffix in PDF_SUFFIXES:
        pages = pdf_pages(path)
        text, engine = _pdf_text(path, pages if not pages_limit else min(pages or pages_limit,
                                                                        pages_limit))
        text = _keep_pages(text, pages if not pages_limit else min(pages, pages_limit))
    elif suffix in OCR_SUFFIXES:
        text, engine = _ocr(path)
    else:
        text = _decode_text(path)
        if suffix in (".csv", ".tsv"):
            text = _csv_as_table(text)
    text = re.sub(r"\n{3,}", "\n\n", text.strip())
    if not text:
        raise DocumentError("werkzeug-fehler: Die Datei enthaelt keinen lesbaren Text.")
    chars = len(text)
    pages_read = pages if not pages_limit else min(pages, pages_limit)
    return {
        "path": str(path),
        "name": path.name,
        "kind": _kind(suffix),
        "engine": engine,
        "pages": pages,
        "pages_read": pages_read,
        "chars": chars,
        "truncated": chars > char_limit,
        "text": text[:char_limit],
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
    body = "Datei: %s\n%s\n\n%s" % (result["name"], receipt(result, depth_name),
                                       result["text"])
    if result["truncated"]:
        body += ("\n\n[Auszug: %d von %d Zeichen. Ein groesseres Sonnenfenster liest mehr; "
                 "den Text ins Gedaechtnis legen, dann erinnert der naechste Turn ihn.]"
                 % (len(result["text"]), result["chars"]))
    return body
