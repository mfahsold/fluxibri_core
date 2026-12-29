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
import math
import os
from pathlib import Path
import posixpath
import re
import shutil
import stat
import subprocess
import tempfile
import time
from typing import Dict, List, Mapping, Optional, Set, Tuple
import xml.etree.ElementTree as ET
import zipfile
import zlib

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
# Formats read natively with Python stdlib (zipfile + ElementTree, zero deps).
STDLIB_OFFICE_SUFFIXES = frozenset({".docx", ".xlsx", ".odt"})
# Office formats that still require an external converter (e.g. oa-convert).
OFFICE_SUFFIXES = frozenset({".pptx"})
ALL_OFFICE_SUFFIXES = STDLIB_OFFICE_SUFFIXES | OFFICE_SUFFIXES
OFFICE_MAX_MEMBERS = 512
OFFICE_MAX_MEMBER_BYTES = 8 * 1024 * 1024
OFFICE_MAX_TOTAL_BYTES = 24 * 1024 * 1024
OFFICE_MAX_SHEETS = 32
OFFICE_MAX_ROWS_PER_SHEET = 5000
OFFICE_MAX_COLS_PER_ROW = 128
_XML_FORBIDDEN_RE = re.compile(rb"<!\s*(?:DOCTYPE|ENTITY)\b", re.IGNORECASE)
_HEADING_STYLE_RE = re.compile(r"^(?:heading|überschrift)\s*([1-6])$", re.IGNORECASE)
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
        if Path(path).suffix.lower() in TEXT_SUFFIXES | OCR_SUFFIXES | PDF_SUFFIXES | ALL_OFFICE_SUFFIXES:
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
    if suffix in ALL_OFFICE_SUFFIXES:
        return suffix[1:]
    return "text"


def _local_tag(tag: str) -> str:
    if "}" in tag:
        return tag.rsplit("}", 1)[1]
    return tag


def _clean_office_text(text: str) -> str:
    return _CONTROL.sub("", text).replace("\r\n", "\n").replace("\r", "\n")


def _parse_safe_xml(raw: bytes) -> ET.Element:
    """Reject DTD/XXE declarations before parsing XML with ElementTree."""
    if raw.startswith((b"\xff\xfe", b"\xfe\xff")):
        try:
            check_bytes = raw.decode("utf-16").encode("utf-8")
        except UnicodeError as error:
            raise ValueError("invalid UTF-16 XML payload") from error
    elif b"\x00" in raw[:256]:
        raise ValueError("unexpected NUL byte in XML payload")
    else:
        check_bytes = raw
    if _XML_FORBIDDEN_RE.search(check_bytes):
        raise ValueError("XML DOCTYPE/ENTITY declarations are forbidden")
    return ET.fromstring(check_bytes)


def _open_safe_zip(payload: bytes) -> Tuple[zipfile.ZipFile, List[int]]:
    """Open a ZIP archive with member-count, encryption, and zip-bomb checks."""
    zf = zipfile.ZipFile(io.BytesIO(payload), "r")
    try:
        infos = zf.infolist()
        if not infos or len(infos) > OFFICE_MAX_MEMBERS:
            raise ValueError("archive empty or exceeds member count limit")
        declared_total = 0
        for info in infos:
            if info.flag_bits & 0x1:
                raise ValueError("encrypted archive entries are refused")
            if info.file_size < 0 or info.file_size > OFFICE_MAX_MEMBER_BYTES:
                raise ValueError("archive entry exceeds size limit")
            declared_total += info.file_size
            if declared_total > OFFICE_MAX_TOTAL_BYTES:
                raise ValueError("archive total size exceeds limit")
    except Exception:
        zf.close()
        raise
    return zf, [OFFICE_MAX_TOTAL_BYTES]


def _read_zip_member(
    zf: zipfile.ZipFile,
    name: str,
    budget: List[int],
    *,
    max_member_bytes: int = OFFICE_MAX_MEMBER_BYTES,
) -> bytes:
    """Decompress one ZIP member under strict per-member and total byte budgets."""
    info = zf.getinfo(name)
    if info.flag_bits & 0x1:
        raise ValueError("encrypted archive entry")
    cap = min(max_member_bytes, budget[0])
    if info.file_size < 0 or info.file_size > cap:
        raise ValueError("archive entry exceeds budget")
    chunks: List[bytes] = []
    read_bytes = 0
    with zf.open(info, "r") as stream:
        while True:
            to_read = min(65536, cap - read_bytes + 1)
            chunk = stream.read(to_read)
            if not chunk:
                break
            read_bytes += len(chunk)
            if read_bytes > cap:
                raise ValueError("decompressed entry exceeds budget")
            chunks.append(chunk)
    budget[0] -= read_bytes
    return b"".join(chunks)


def _format_markdown_table(rows: List[List[str]]) -> str:
    cleaned_rows: List[List[str]] = []
    for row in rows:
        cells = [
            re.sub(r"\s+", " ", _clean_office_text(cell)).strip().replace("|", r"\|")
            for cell in row
        ]
        while cells and not cells[-1]:
            cells.pop()
        if any(cells):
            cleaned_rows.append(cells)
    if not cleaned_rows:
        return ""
    width = max(len(row) for row in cleaned_rows)
    padded = [row + [""] * (width - len(row)) for row in cleaned_rows]
    lines = ["| " + " | ".join(padded[0]) + " |"]
    if len(padded) >= 2:
        lines.append("| " + " | ".join("---" for _ in range(width)) + " |")
        for row in padded[1:]:
            lines.append("| " + " | ".join(row) + " |")
    return "\n".join(lines)


def _group_segments(located: List[Tuple[str, str]]) -> List[Tuple[str, str]]:
    """Keep all extracted content within MAX_LOCATED_SEGMENTS by merging neighbors."""
    if len(located) <= MAX_LOCATED_SEGMENTS:
        return located
    step = math.ceil(len(located) / MAX_LOCATED_SEGMENTS)
    grouped: List[Tuple[str, str]] = []
    for start in range(0, len(located), step):
        batch = located[start : start + step]
        if len(batch) == 1:
            grouped.append(batch[0])
        else:
            label = f"{batch[0][0]}–{batch[-1][0]}"
            grouped.append((label, "\n\n".join(text for _, text in batch)))
    return grouped


_DOCX_SKIP_TAGS = frozenset({
    "pPr", "rPr", "del", "delText", "moveFrom", "instrText",
    "bookmarkStart", "bookmarkEnd", "proofErr", "tblPr", "tblGrid",
})


def _docx_collect_text(node: ET.Element, parts: List[str]) -> None:
    tag = _local_tag(node.tag)
    if tag in _DOCX_SKIP_TAGS:
        return
    if tag == "t":
        if node.text:
            parts.append(node.text)
        return
    if tag == "tab":
        parts.append(" ")
        return
    if tag in ("br", "cr"):
        parts.append("\n")
        return
    if tag == "noBreakHyphen":
        parts.append("-")
        return
    for child in node:
        _docx_collect_text(child, parts)


def _docx_paragraph_text(p_elem: ET.Element) -> str:
    heading_level = 0
    for child in p_elem:
        if _local_tag(child.tag) == "pPr":
            for prop in child:
                if _local_tag(prop.tag) == "pStyle":
                    style_val = next(
                        (v for k, v in prop.attrib.items() if _local_tag(k) == "val"),
                        "",
                    ).strip()
                    if style_val.lower() == "title":
                        heading_level = 1
                    else:
                        match = _HEADING_STYLE_RE.match(style_val)
                        if match:
                            heading_level = int(match.group(1))
            break
    parts: List[str] = []
    _docx_collect_text(p_elem, parts)
    raw = _clean_office_text("".join(parts))
    lines = [re.sub(r"[ \t]+", " ", line).strip() for line in raw.splitlines()]
    text = "\n".join(line for line in lines if line)
    if not text:
        return ""
    if heading_level:
        return f"{'#' * heading_level} {text}"
    return text


def _docx_table_text(tbl_elem: ET.Element) -> str:
    rows: List[List[str]] = []
    for child in tbl_elem:
        if _local_tag(child.tag) != "tr":
            continue
        row: List[str] = []
        for cell in child:
            if _local_tag(cell.tag) != "tc":
                continue
            cell_parts: List[str] = []
            for item in cell:
                item_tag = _local_tag(item.tag)
                if item_tag == "p":
                    p_text = _docx_paragraph_text(item)
                    if p_text:
                        cell_parts.append(p_text)
                elif item_tag == "tbl":
                    nested = _docx_table_text(item)
                    if nested:
                        cell_parts.append(nested)
            row.append(" ".join(cell_parts))
        if row:
            rows.append(row)
    return _format_markdown_table(rows)


def _docx_walk_blocks(
    container: ET.Element,
    located: List[Tuple[str, str]],
    counters: List[int],
) -> None:
    for child in container:
        tag = _local_tag(child.tag)
        if tag == "p":
            text = _docx_paragraph_text(child)
            if text:
                counters[0] += 1
                located.append((f"Paragraph {counters[0]}", text))
        elif tag == "tbl":
            table_text = _docx_table_text(child)
            if table_text:
                counters[1] += 1
                located.append((f"Table {counters[1]}", table_text))
        elif tag == "sdt":
            for sub in child:
                if _local_tag(sub.tag) == "sdtContent":
                    _docx_walk_blocks(sub, located, counters)


def _extract_docx_stdlib(zf: zipfile.ZipFile, budget: List[int]) -> List[Tuple[str, str]]:
    if "word/document.xml" not in zf.namelist():
        raise ValueError("missing word/document.xml")
    root = _parse_safe_xml(_read_zip_member(zf, "word/document.xml", budget))
    body = next((el for el in root if _local_tag(el.tag) == "body"), None)
    if body is None:
        raise ValueError("missing document body")
    located: List[Tuple[str, str]] = []
    _docx_walk_blocks(body, located, [0, 0])
    return _group_segments(located)


def _xlsx_col_index(cell_ref: str) -> Optional[int]:
    idx = 0
    seen = False
    for ch in cell_ref:
        if "A" <= ch <= "Z":
            idx = idx * 26 + (ord(ch) - ord("A") + 1)
            seen = True
        elif "a" <= ch <= "z":
            idx = idx * 26 + (ord(ch) - ord("a") + 1)
            seen = True
        else:
            break
    return (idx - 1) if seen else None


def _xlsx_col_letters(col_idx_zero: int) -> str:
    n = col_idx_zero + 1
    chars: List[str] = []
    while n > 0:
        n, rem = divmod(n - 1, 26)
        chars.append(chr(ord("A") + rem))
    return "".join(reversed(chars))


def _xlsx_collect_text(node: ET.Element, parts: List[str]) -> None:
    tag = _local_tag(node.tag)
    if tag == "rPh":
        return
    if tag == "t":
        if node.text:
            parts.append(node.text)
        return
    for child in node:
        _xlsx_collect_text(child, parts)


def _xlsx_shared_strings(zf: zipfile.ZipFile, budget: List[int]) -> List[str]:
    if "xl/sharedStrings.xml" not in zf.namelist():
        return []
    root = _parse_safe_xml(_read_zip_member(zf, "xl/sharedStrings.xml", budget))
    strings: List[str] = []
    for child in root:
        if _local_tag(child.tag) == "si":
            parts: List[str] = []
            _xlsx_collect_text(child, parts)
            strings.append(_clean_office_text("".join(parts)))
    return strings


def _xlsx_sheet_entries(zf: zipfile.ZipFile, budget: List[int]) -> List[Tuple[str, str]]:
    names = set(zf.namelist())
    rel_map: Dict[str, str] = {}
    if "xl/_rels/workbook.xml.rels" in names:
        rels_root = _parse_safe_xml(_read_zip_member(zf, "xl/_rels/workbook.xml.rels", budget))
        for rel in rels_root:
            if _local_tag(rel.tag) != "Relationship":
                continue
            if rel.attrib.get("TargetMode", "").lower() == "external":
                continue
            rid = rel.attrib.get("Id", "")
            target = rel.attrib.get("Target", "").strip()
            if not rid or not target:
                continue
            if target.startswith("/"):
                resolved = posixpath.normpath(target.lstrip("/"))
            else:
                resolved = posixpath.normpath(posixpath.join("xl", target))
            if resolved.startswith("xl/") and resolved in names:
                rel_map[rid] = resolved

    entries: List[Tuple[str, str]] = []
    if "xl/workbook.xml" in names:
        wb_root = _parse_safe_xml(_read_zip_member(zf, "xl/workbook.xml", budget))
        for elem in wb_root.iter():
            if _local_tag(elem.tag) != "sheet":
                continue
            sheet_name = _clean_office_text(elem.attrib.get("name", "")).strip() or f"Sheet{len(entries) + 1}"
            rid = next((v for k, v in elem.attrib.items() if _local_tag(k) == "id"), "")
            member = rel_map.get(rid, "")
            if not member:
                fallback = f"xl/worksheets/sheet{len(entries) + 1}.xml"
                if fallback in names:
                    member = fallback
            if member and member in names:
                entries.append((sheet_name, member))

    if not entries:
        sheet_paths = sorted(
            (n for n in names if re.fullmatch(r"xl/worksheets/sheet\d+\.xml", n)),
            key=lambda p: int(re.search(r"(\d+)\.xml$", p).group(1)),
        )
        entries = [(f"Sheet{i}", path) for i, path in enumerate(sheet_paths, 1)]
    return entries[:OFFICE_MAX_SHEETS]


def _extract_xlsx_stdlib(zf: zipfile.ZipFile, budget: List[int]) -> List[Tuple[str, str]]:
    entries = _xlsx_sheet_entries(zf, budget)
    if not entries:
        raise ValueError("no worksheets found in xlsx archive")
    shared = _xlsx_shared_strings(zf, budget)
    located: List[Tuple[str, str]] = []
    rows_per_segment = 25
    for sheet_name, member in entries:
        root = _parse_safe_xml(_read_zip_member(zf, member, budget))
        sheet_data = next((el for el in root if _local_tag(el.tag) == "sheetData"), None)
        if sheet_data is None:
            continue
        parsed_rows: List[Tuple[int, List[str]]] = []
        row_counter = 0
        for row_elem in sheet_data:
            if _local_tag(row_elem.tag) != "row":
                continue
            row_counter += 1
            if row_counter > OFFICE_MAX_ROWS_PER_SHEET:
                break
            row_num_raw = row_elem.attrib.get("r", "")
            row_num = int(row_num_raw) if row_num_raw.isdigit() else row_counter
            cells_by_col: Dict[int, str] = {}
            next_col = 0
            for cell_elem in row_elem:
                if _local_tag(cell_elem.tag) != "c":
                    continue
                ref = cell_elem.attrib.get("r", "")
                col_idx = _xlsx_col_index(ref)
                if col_idx is None:
                    col_idx = next_col
                next_col = col_idx + 1
                if col_idx >= OFFICE_MAX_COLS_PER_ROW:
                    continue
                ctype = cell_elem.attrib.get("t", "")
                val_text = ""
                if ctype == "inlineStr":
                    is_elem = next((ch for ch in cell_elem if _local_tag(ch.tag) == "is"), None)
                    if is_elem is not None:
                        parts: List[str] = []
                        _xlsx_collect_text(is_elem, parts)
                        val_text = "".join(parts)
                else:
                    v_elem = next((ch for ch in cell_elem if _local_tag(ch.tag) == "v"), None)
                    v_raw = (v_elem.text or "") if v_elem is not None else ""
                    if ctype == "s":
                        if v_raw.strip().isdigit():
                            s_idx = int(v_raw.strip())
                            if 0 <= s_idx < len(shared):
                                val_text = shared[s_idx]
                    elif ctype == "b":
                        val_text = "TRUE" if v_raw.strip() == "1" else "FALSE" if v_raw.strip() == "0" else v_raw
                    elif v_raw:
                        val_text = v_raw
                    else:
                        f_elem = next((ch for ch in cell_elem if _local_tag(ch.tag) == "f"), None)
                        if f_elem is not None and (f_elem.text or "").strip():
                            val_text = "=" + f_elem.text.strip()
                cleaned = re.sub(r"\s+", " ", _clean_office_text(val_text)).strip()
                if cleaned:
                    cells_by_col[col_idx] = cleaned
            if cells_by_col:
                max_col = max(cells_by_col)
                dense = [cells_by_col.get(i, "") for i in range(max_col + 1)]
                parsed_rows.append((row_num, dense))

        for start in range(0, len(parsed_rows), rows_per_segment):
            chunk = parsed_rows[start : start + rows_per_segment]
            rows_only = [cells for _, cells in chunk]
            table_md = _format_markdown_table(rows_only)
            if not table_md:
                continue
            first_r = chunk[0][0]
            last_r = chunk[-1][0]
            max_w = max(len(r) for r in rows_only)
            end_col = _xlsx_col_letters(max(0, max_w - 1))
            located.append((f"{sheet_name}!A{first_r}:{end_col}{last_r}", table_md))
    return _group_segments(located)


def _odt_collect_text(node: ET.Element, parts: List[str]) -> None:
    if node.text:
        parts.append(node.text)
    for child in node:
        tag = _local_tag(child.tag)
        if tag == "s":
            count_raw = next((v for k, v in child.attrib.items() if _local_tag(k) == "c"), "1")
            count = min(16, int(count_raw)) if count_raw.isdigit() else 1
            parts.append(" " * max(1, count))
        elif tag == "tab":
            parts.append(" ")
        elif tag == "line-break":
            parts.append("\n")
        else:
            _odt_collect_text(child, parts)
        if child.tail:
            parts.append(child.tail)


def _odt_element_text(node: ET.Element) -> str:
    parts: List[str] = []
    _odt_collect_text(node, parts)
    raw = _clean_office_text("".join(parts))
    lines = [re.sub(r"[ \t]+", " ", line).strip() for line in raw.splitlines()]
    return "\n".join(line for line in lines if line)


def _odt_table_text(tbl_elem: ET.Element) -> str:
    rows: List[List[str]] = []
    for child in tbl_elem:
        if _local_tag(child.tag) != "table-row":
            continue
        row: List[str] = []
        for cell in child:
            if _local_tag(cell.tag) != "table-cell":
                continue
            cell_parts = [
                text
                for item in cell
                if _local_tag(item.tag) in ("p", "h")
                and (text := _odt_element_text(item))
            ]
            value = " ".join(cell_parts)
            rep_raw = next(
                (v for k, v in cell.attrib.items() if _local_tag(k) == "number-columns-repeated"),
                "1",
            )
            repeat = int(rep_raw) if rep_raw.isdigit() else 1
            if value:
                row.extend([value] * min(repeat, 16))
            elif repeat <= 16 and len(row) < OFFICE_MAX_COLS_PER_ROW:
                row.extend([""] * repeat)
            if len(row) >= OFFICE_MAX_COLS_PER_ROW:
                row = row[:OFFICE_MAX_COLS_PER_ROW]
                break
        if any(row):
            rows.append(row)
    return _format_markdown_table(rows)


def _extract_odt_stdlib(zf: zipfile.ZipFile, budget: List[int]) -> List[Tuple[str, str]]:
    if "content.xml" not in zf.namelist():
        raise ValueError("missing content.xml")
    root = _parse_safe_xml(_read_zip_member(zf, "content.xml", budget))
    body = next((el for el in root if _local_tag(el.tag) == "body"), None)
    text_root = next((el for el in body if _local_tag(el.tag) == "text"), None) if body is not None else None
    if text_root is None:
        raise ValueError("missing office:text body")
    located: List[Tuple[str, str]] = []
    para_idx = 0
    table_idx = 0
    for child in text_root:
        tag = _local_tag(child.tag)
        if tag == "h":
            text = _odt_element_text(child)
            if text:
                lvl_raw = next((v for k, v in child.attrib.items() if _local_tag(k) == "outline-level"), "1")
                lvl = max(1, min(6, int(lvl_raw))) if lvl_raw.isdigit() else 1
                para_idx += 1
                located.append((f"Paragraph {para_idx}", f"{'#' * lvl} {text}"))
        elif tag == "p":
            text = _odt_element_text(child)
            if text:
                para_idx += 1
                located.append((f"Paragraph {para_idx}", text))
        elif tag == "list":
            items: List[str] = []
            for li in child:
                if _local_tag(li.tag) != "list-item":
                    continue
                li_parts = [
                    txt for sub in li if _local_tag(sub.tag) in ("p", "h") and (txt := _odt_element_text(sub))
                ]
                if li_parts:
                    items.append("- " + " ".join(li_parts))
            if items:
                para_idx += 1
                located.append((f"Paragraph {para_idx}", "\n".join(items)))
        elif tag == "table":
            table_md = _odt_table_text(child)
            if table_md:
                table_idx += 1
                located.append((f"Table {table_idx}", table_md))
    return _group_segments(located)


def _stdlib_office_extract(payload: bytes, suffix: str) -> Tuple[List[Tuple[str, str]], str]:
    """Safely extract text from .docx, .xlsx, or .odt using Python stdlib only."""
    try:
        zf, budget = _open_safe_zip(payload)
    except (zipfile.BadZipFile, zlib.error, OSError, EOFError, RuntimeError, ValueError) as error:
        raise DocumentError(model_text("documents.tool_error.office_failed")) from error
    try:
        if suffix == ".docx":
            located = _extract_docx_stdlib(zf, budget)
        elif suffix == ".xlsx":
            located = _extract_xlsx_stdlib(zf, budget)
        elif suffix == ".odt":
            located = _extract_odt_stdlib(zf, budget)
        else:
            raise ValueError(f"unsupported stdlib office suffix: {suffix}")
    except (zipfile.BadZipFile, zlib.error, ET.ParseError, KeyError, OSError, EOFError, RuntimeError, ValueError) as error:
        raise DocumentError(model_text("documents.tool_error.office_failed")) from error
    finally:
        zf.close()
    return located, f"stdlib-{suffix[1:]}"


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
    if executable and suffix in (".docx", ".xlsx", ".pptx", ".pdf"):
        try:
            located = _located_converter(executable, payload, suffix[1:], pages_limit)
        except (OSError, ValueError, KeyError, TypeError, AttributeError, subprocess.SubprocessError):
            if suffix in OFFICE_SUFFIXES:
                raise DocumentError(model_text("documents.tool_error.office_failed"))
        if located:
            engine = "oa-convert"
    if suffix in STDLIB_OFFICE_SUFFIXES:
        if not located:
            located, engine = _stdlib_office_extract(payload, suffix)
    elif suffix in OFFICE_SUFFIXES:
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
        raise DocumentError(model_text("documents.tool_error.empty_text"))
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
