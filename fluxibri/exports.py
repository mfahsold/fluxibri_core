"""Local document, spreadsheet, and diagram exports for ``document_export``.

Turns household Markdown notes (including pipe tables and Mermaid flowcharts)
or structured JSON specifications into Office documents (``.docx``, ``.odt``,
``.rtf``), standalone HTML5 (``.html``), OpenXML spreadsheets (``.xlsx``,
``.csv``), vector/editable diagrams (``.svg``, ``.drawio``), or PDFs (``.pdf``)
inside ``~/.fluxibri/exports/``.

Standard library first: spreadsheets, CSVs, HTML5, SVG, Draw.io, and fallback
PDF 1.4 documents are built directly in Python with zero external dependencies.
Rich document formats prefer local system converters (macOS ``/usr/bin/textutil``,
``pandoc``, ``typst``, or ``soffice`` with an isolated profile) when present,
fall back cleanly to stdlib PDF 1.4 for ``.pdf``, and never install packages or
invoke a shell.
"""

from __future__ import annotations

from collections import defaultdict, deque
import csv
import html
import io
import json
import math
import os
from pathlib import Path
import re
import stat
import subprocess
import tempfile
from typing import Any, Dict, List, Mapping, Optional, Sequence, Tuple
from xml.sax.saxutils import escape as xml_escape, quoteattr as xml_quoteattr
import zipfile
import zlib

from .documents import converter
from .ui_strings import model_text

EXPORT_FORMATS: Tuple[str, ...] = (
    "docx",
    "odt",
    "rtf",
    "html",
    "pdf",
    "xlsx",
    "csv",
    "svg",
    "drawio",
)
DEFAULT_EXPORTS_DIR = "~/.fluxibri/exports"
MAX_SPEC_BYTES = 512 * 1024
MAX_NOTE_BYTES = 2 * 1024 * 1024
CONVERTER_TIMEOUT_S = 60

_XML_ILLEGAL_RE = re.compile(r"[\x00-\x08\x0b\x0c\x0e-\x1f]")
_NUMBER_RE = re.compile(r"[+-]?(?:\d+(?:\.\d+)?|\.\d+)")
_FORMULA_DANGEROUS_PREFIXES = ("=", "+", "-", "@", "\t", "\r")
_SAFE_FORMULA_FUNCTIONS = frozenset({
    "SUM", "AVERAGE", "MIN", "MAX", "COUNT", "COUNTA", "MEDIAN", "PRODUCT",
    "ROUND", "ROUNDUP", "ROUNDDOWN", "ABS", "SQRT", "INT", "MOD", "POWER",
    "IF", "AND", "OR", "NOT",
})
_SAFE_CELL_REF_RE = re.compile(r"^\$?[A-Z]{1,3}\$?[1-9][0-9]{0,6}$")
_SAFE_FORMULA_TOKEN_RE = re.compile(
    r"\s*(?:(\$?[A-Za-z_][A-Za-z0-9_$]*)|(\d+(?:\.\d+)?)|([+\-*/^(),:<>=]))"
)
_MAX_FORMULA_LEN = 256
_MERMAID_BLOCK_RE = re.compile(
    r"```mermaid[ \t]*\r?\n(.*?)```",
    re.IGNORECASE | re.DOTALL,
)
_TABLE_SEP_CELL_RE = re.compile(r"^:?-{2,}:?$")


class ExportError(Exception):
    """Refusal or converter failure formatted as a localized tool error."""


def _clean_xml_text(value: Any) -> str:
    return _XML_ILLEGAL_RE.sub("", str(value if value is not None else ""))


def safe_export_name(name: str, fmt: str) -> str:
    """Confine export filenames to a single clean stem plus the verified format."""
    fmt_clean = str(fmt or "").strip().lower()
    if fmt_clean not in EXPORT_FORMATS:
        raise ExportError(
            model_text(
                "exports.tool_error.unsupported_format",
                format=str(fmt or "")[:32],
                supported=", ".join(EXPORT_FORMATS),
            )
        )
    raw = str(name or "").strip()
    raw = raw.replace("\\", "/").rsplit("/", 1)[-1]
    lower = raw.lower().replace(" ", "-")
    for ext in (*EXPORT_FORMATS, "md", "markdown", "json", "txt"):
        suffix = f".{ext}"
        if lower.endswith(suffix) and len(lower) > len(suffix):
            lower = lower[: -len(suffix)]
            break
    cleaned = "".join(ch for ch in lower if ch.isalnum() or ch in "-_.äöüß")
    cleaned = re.sub(r"-{2,}", "-", cleaned.replace("..", "-")).strip("._-")
    stem = (cleaned[:48].rstrip("._-")) or "export"
    return f"{stem}.{fmt_clean}"


def _read_confined_note(notes_dir: str, note_name: str) -> Tuple[str, str]:
    from .tools import safe_note_name

    filename = safe_note_name(note_name)
    root = Path(os.path.expanduser(notes_dir))
    if root.is_symlink():
        raise ExportError(model_text("exports.tool_error.unsafe_destination"))
    target = root / filename
    try:
        fd = os.open(target, os.O_RDONLY | os.O_NOFOLLOW)
    except FileNotFoundError as error:
        raise ExportError(
            model_text("exports.tool_error.note_not_found", name=filename)
        ) from error
    except OSError as error:
        raise ExportError(
            model_text("exports.tool_error.note_unreadable", name=filename)
        ) from error
    with os.fdopen(fd, "rb") as handle:
        st = os.fstat(handle.fileno())
        if not stat.S_ISREG(st.st_mode):
            raise ExportError(
                model_text("exports.tool_error.note_unreadable", name=filename)
            )
        data = handle.read(MAX_NOTE_BYTES + 1)
    if len(data) > MAX_NOTE_BYTES:
        raise ExportError(model_text("exports.tool_error.source_too_large"))
    return filename, data.decode("utf-8", "replace")


def _parse_spec(spec_json: str) -> Dict[str, Any]:
    raw = str(spec_json or "").strip()
    if not raw:
        return {}
    if len(raw.encode("utf-8")) > MAX_SPEC_BYTES:
        raise ExportError(model_text("exports.tool_error.source_too_large"))
    try:
        parsed = json.loads(raw)
    except ValueError as error:
        raise ExportError(model_text("exports.tool_error.invalid_spec")) from error
    if not isinstance(parsed, dict):
        raise ExportError(model_text("exports.tool_error.invalid_spec"))
    return parsed


def _publish_atomic_bytes(exports_dir: str, filename: str, payload: bytes) -> Path:
    root_raw = Path(os.path.expanduser(exports_dir))
    if root_raw.exists() and root_raw.is_symlink():
        raise ExportError(model_text("exports.tool_error.unsafe_destination"))
    root_raw.mkdir(parents=True, exist_ok=True, mode=0o700)
    if root_raw.is_symlink():
        raise ExportError(model_text("exports.tool_error.unsafe_destination"))
    dest = root_raw / filename
    try:
        existing = os.lstat(dest)
    except FileNotFoundError:
        existing = None
    if existing is not None and not stat.S_ISREG(existing.st_mode):
        raise ExportError(model_text("exports.tool_error.unsafe_destination"))

    fd, temp_path = tempfile.mkstemp(prefix=".export-", dir=str(root_raw))
    try:
        with os.fdopen(fd, "wb") as handle:
            handle.write(payload)
            handle.flush()
            os.fsync(handle.fileno())
        os.chmod(temp_path, 0o600)
        os.replace(temp_path, dest)
    except BaseException:
        try:
            os.unlink(temp_path)
        except OSError:
            pass
        raise
    return dest


# ---------------------------------------------------------------------------
# Markdown table & Mermaid flowchart parsers
# ---------------------------------------------------------------------------


def _split_pipe_row(line: str) -> List[str]:
    stripped = line.strip()
    if stripped.startswith("|"):
        stripped = stripped[1:]
    if stripped.endswith("|"):
        stripped = stripped[:-1]
    cells = [cell.strip() for cell in re.split(r"(?<!\\)\|", stripped)]
    return [cell.replace(r"\|", "|") for cell in cells]


def extract_markdown_tables(markdown: str) -> List[Dict[str, Any]]:
    """Extract Markdown pipe tables along with the nearest preceding heading."""
    lines = markdown.splitlines()
    tables: List[Dict[str, Any]] = []
    current_heading = ""
    idx = 0
    while idx < len(lines):
        line = lines[idx].strip()
        heading_match = re.match(r"^#{1,6}\s+(.+)$", line)
        if heading_match:
            current_heading = heading_match.group(1).strip()
            idx += 1
            continue
        if (
            "|" in line
            and idx + 1 < len(lines)
            and "|" in lines[idx + 1]
        ):
            headers = _split_pipe_row(line)
            sep_cells = _split_pipe_row(lines[idx + 1].strip())
            if (
                len(headers) >= 2
                and len(sep_cells) == len(headers)
                and all(_TABLE_SEP_CELL_RE.match(c.replace(" ", "")) for c in sep_cells)
            ):
                rows: List[List[str]] = []
                idx += 2
                while idx < len(lines):
                    row_line = lines[idx].strip()
                    if not row_line or "|" not in row_line:
                        break
                    row_cells = _split_pipe_row(row_line)
                    if len(row_cells) < len(headers):
                        row_cells.extend([""] * (len(headers) - len(row_cells)))
                    rows.append(row_cells[: len(headers)])
                    idx += 1
                if rows:
                    sheet_name = current_heading or f"Table {len(tables) + 1}"
                    tables.append(
                        {
                            "name": sheet_name,
                            "headers": headers,
                            "rows": rows,
                        }
                    )
                continue
        idx += 1
    return tables


_MERMAID_NODE_TOKEN_RE = re.compile(
    r'^([A-Za-z0-9_.-]+)\s*(?:\(\("?([^"]*?)"?\)\)|\(\["?([^"]*?)"?\]\)|\["?([^"]*?)"?\]|\("?([^"]*?)"?\)|\{"?([^"]*?)"?\})?$'
)
_MERMAID_ARROW_RE = re.compile(
    r"\s*(?:--\s*([^->|]+?)\s*-->|==\s*([^=>|]+?)\s*==>|\.\.-\s*([^->|]+?)\s*-\.->|-->\s*\|([^|]+)\|\s*|==>\s*\|([^|]+)\|\s*|-\.->\s*\|([^|]+)\|\s*|-->|==>|-\.->|---)\s*"
)


def _parse_node_token(token: str) -> Optional[Tuple[str, Optional[str], str]]:
    cleaned = token.strip().rstrip(";")
    if not cleaned:
        return None
    match = _MERMAID_NODE_TOKEN_RE.match(cleaned)
    if not match:
        return None
    node_id = match.group(1)
    groups = match.groups()[1:]
    label = next((g.strip() for g in groups if g is not None and g.strip()), None)
    kind = "decision" if match.group(6) is not None else "default"
    return node_id, label, kind


def parse_mermaid_flowchart(markdown: str) -> Optional[Dict[str, Any]]:
    """Parse the first Mermaid flowchart/graph block into nodes and edges."""
    block_match = _MERMAID_BLOCK_RE.search(markdown)
    source = block_match.group(1) if block_match else ""
    if not source and re.match(r"^\s*(?:flowchart|graph)\b", markdown, re.IGNORECASE):
        source = markdown
    if not source:
        return None

    direction = "TB"
    nodes: Dict[str, Dict[str, str]] = {}
    edges: List[Dict[str, str]] = []

    def upsert_node(node_id: str, label: Optional[str], kind: str) -> None:
        existing = nodes.get(node_id)
        if existing is None:
            nodes[node_id] = {
                "id": node_id,
                "label": label or node_id,
                "kind": kind,
            }
        else:
            if label and existing["label"] == node_id:
                existing["label"] = label
            if kind != "default":
                existing["kind"] = kind

    for raw_line in source.splitlines():
        line = raw_line.strip()
        if not line or line.startswith("%%"):
            continue
        header = re.match(r"^(?:flowchart|graph)\s+(LR|RL|TB|TD|BT)\b", line, re.IGNORECASE)
        if header:
            dir_tok = header.group(1).upper()
            direction = "LR" if dir_tok in ("LR", "RL") else "TB"
            continue
        if line.lower().startswith(("subgraph", "end", "style ", "classdef ", "class ", "click ")):
            continue

        parts: List[str] = []
        edge_labels: List[str] = []
        pos = 0
        for arrow in _MERMAID_ARROW_RE.finditer(line):
            parts.append(line[pos : arrow.start()])
            lbl = next((g.strip() for g in arrow.groups() if g), "")
            edge_labels.append(lbl)
            pos = arrow.end()
        parts.append(line[pos:])

        if len(parts) == 1:
            parsed_single = _parse_node_token(parts[0])
            if parsed_single:
                upsert_node(*parsed_single)
            continue

        parsed_chain: List[str] = []
        for token in parts:
            parsed = _parse_node_token(token)
            if not parsed:
                parsed_chain = []
                break
            upsert_node(*parsed)
            parsed_chain.append(parsed[0])

        for idx in range(len(parsed_chain) - 1):
            edges.append(
                {
                    "from": parsed_chain[idx],
                    "to": parsed_chain[idx + 1],
                    "label": edge_labels[idx] if idx < len(edge_labels) else "",
                }
            )

    if not nodes:
        return None
    return {
        "title": "",
        "direction": direction,
        "nodes": list(nodes.values()),
        "edges": edges,
    }


# ---------------------------------------------------------------------------
# Spreadsheet builders (.xlsx OpenXML & .csv)
# ---------------------------------------------------------------------------


def _col_letters(col_idx_zero: int) -> str:
    n = col_idx_zero + 1
    chars: List[str] = []
    while n > 0:
        n, rem = divmod(n - 1, 26)
        chars.append(chr(ord("A") + rem))
    return "".join(reversed(chars))


def _sanitize_sheet_name(name: str, index: int, used: set[str]) -> str:
    cleaned = re.sub(r"[:\\/?*\[\]]", " ", _clean_xml_text(name)).strip() or f"Sheet{index}"
    base = cleaned[:31]
    candidate = base
    suffix = 2
    while candidate.lower() in used:
        tag = f" {suffix}"
        candidate = base[: 31 - len(tag)] + tag
        suffix += 1
    used.add(candidate.lower())
    return candidate


def _extract_sheets(markdown: str, spec: Mapping[str, Any]) -> List[Dict[str, Any]]:
    raw_sheets: List[Dict[str, Any]] = []
    if isinstance(spec.get("sheets"), list):
        for entry in spec["sheets"]:
            if isinstance(entry, dict):
                raw_sheets.append(entry)
    elif isinstance(spec.get("rows"), list) or isinstance(spec.get("headers"), list):
        raw_sheets.append(
            {
                "name": str(spec.get("title") or "Sheet1"),
                "headers": spec.get("headers") or [],
                "rows": spec.get("rows") or [],
            }
        )
    if not raw_sheets and markdown:
        raw_sheets = extract_markdown_tables(markdown)

    sheets: List[Dict[str, Any]] = []
    used_names: set[str] = set()
    for idx, entry in enumerate(raw_sheets, 1):
        headers = entry.get("headers")
        rows = entry.get("rows")
        matrix: List[List[Any]] = []
        has_header = False
        if isinstance(headers, list) and headers:
            matrix.append(list(headers))
            has_header = True
        if isinstance(rows, list):
            for row in rows:
                if isinstance(row, (list, tuple)):
                    matrix.append(list(row))
                elif isinstance(row, dict) and isinstance(headers, list) and headers:
                    matrix.append([row.get(str(h), "") for h in headers])
        if matrix:
            sheets.append(
                {
                    "name": _sanitize_sheet_name(str(entry.get("name") or f"Sheet{idx}"), idx, used_names),
                    "rows": matrix,
                    "has_header": has_header,
                }
            )
    if not sheets:
        raise ExportError(model_text("exports.tool_error.no_table_data"))
    return sheets


def _is_numeric_text(text: str) -> bool:
    """True only for plain finite numeric strings without tabs/newlines."""
    if not text or text[0] in ("\t", "\r", "\n") or "\n" in text or "\r" in text or "\t" in text:
        return False
    return bool(_NUMBER_RE.fullmatch(text.strip(" ")))


def _normalize_numeric_text(text: str) -> str:
    stripped = text.strip(" ")
    if stripped.startswith("+"):
        return stripped[1:]
    return stripped


def _neutralize_spreadsheet_text(text: str) -> str:
    """Neutralize untrusted spreadsheet strings that could trigger formula evaluation."""
    if not text or _is_numeric_text(text):
        return text
    if (
        text.lstrip(" ").startswith(_FORMULA_DANGEROUS_PREFIXES)
        or text.lstrip().startswith(_FORMULA_DANGEROUS_PREFIXES)
    ):
        return "'" + text
    return text


def _validate_safe_formula(raw: str) -> Optional[str]:
    """Allow only explicit opt-in pure arithmetic/aggregation formulas (no DDE/URLs)."""
    cleaned = _clean_xml_text(raw).strip()
    if cleaned.startswith("="):
        cleaned = cleaned[1:].strip()
    if not cleaned or len(cleaned) > _MAX_FORMULA_LEN:
        return None
    pos = 0
    tokens: List[Tuple[str, str]] = []
    while pos < len(cleaned):
        if cleaned[pos:].isspace():
            break
        match = _SAFE_FORMULA_TOKEN_RE.match(cleaned, pos)
        if not match:
            return None
        pos = match.end()
        if match.group(1) is not None:
            tokens.append(("ident", match.group(1)))
        elif match.group(2) is not None:
            tokens.append(("num", match.group(2)))
        else:
            tokens.append(("op", match.group(3)))
    if not tokens:
        return None
    depth = 0
    for idx, (kind, val) in enumerate(tokens):
        if kind == "op":
            if val == "(":
                depth += 1
            elif val == ")":
                depth -= 1
                if depth < 0:
                    return None
        elif kind == "ident":
            upper = val.upper()
            next_is_call = idx + 1 < len(tokens) and tokens[idx + 1] == ("op", "(")
            if next_is_call:
                if upper not in _SAFE_FORMULA_FUNCTIONS:
                    return None
            elif upper not in ("TRUE", "FALSE") and not _SAFE_CELL_REF_RE.fullmatch(upper):
                return None
    if depth != 0:
        return None
    return cleaned


def _cell_display_text(value: Any) -> str:
    if isinstance(value, Mapping) and isinstance(value.get("formula"), str):
        if "display" in value and value["display"] is not None:
            return _clean_xml_text(value["display"])
        expr = _clean_xml_text(value["formula"]).strip().lstrip("=")
        return f"={expr}" if expr else ""
    return _clean_xml_text(value)


def _xlsx_cell_xml(ref: str, value: Any, *, is_header: bool = False) -> str:
    style_attr = ' s="1"' if is_header else ""
    if value is None or value == "":
        return f'<c r="{ref}"{style_attr}/>'
    if isinstance(value, bool):
        bval = "1" if value else "0"
        return f'<c r="{ref}" t="b"{style_attr}><v>{bval}</v></c>'
    if isinstance(value, (int, float)):
        if math.isfinite(value):
            return f'<c r="{ref}"{style_attr}><v>{value}</v></c>'
    if isinstance(value, Mapping) and set(value.keys()) <= {"formula", "display"} and isinstance(value.get("formula"), str):
        raw_formula = value["formula"]
        if not is_header:
            safe_expr = _validate_safe_formula(raw_formula)
            if safe_expr is not None:
                return f'<c r="{ref}"{style_attr}><f>{xml_escape(safe_expr)}</f></c>'
        text = _cell_display_text(value)
        safe_text = _neutralize_spreadsheet_text(text)
        return f'<c r="{ref}" t="inlineStr"{style_attr}><is><t xml:space="preserve">{xml_escape(safe_text)}</t></is></c>'

    text = _clean_xml_text(value)
    if not is_header and _is_numeric_text(text):
        return f'<c r="{ref}"{style_attr}><v>{_normalize_numeric_text(text)}</v></c>'
    safe_text = _neutralize_spreadsheet_text(text)
    escaped = xml_escape(safe_text)
    return f'<c r="{ref}" t="inlineStr"{style_attr}><is><t xml:space="preserve">{escaped}</t></is></c>'


def build_xlsx_bytes(sheets: Sequence[Mapping[str, Any]]) -> bytes:
    """Build a standards-compliant OpenXML .xlsx workbook in memory."""
    buf = io.BytesIO()
    with zipfile.ZipFile(buf, "w", compression=zipfile.ZIP_DEFLATED) as zf:
        overrides = "".join(
            f'<Override PartName="/xl/worksheets/sheet{i}.xml" '
            'ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>'
            for i in range(1, len(sheets) + 1)
        )
        zf.writestr(
            "[Content_Types].xml",
            '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>'
            '<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">'
            '<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>'
            '<Default Extension="xml" ContentType="application/xml"/>'
            '<Override PartName="/xl/workbook.xml" '
            'ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>'
            '<Override PartName="/xl/styles.xml" '
            'ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>'
            f"{overrides}</Types>",
        )
        zf.writestr(
            "_rels/.rels",
            '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>'
            '<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">'
            '<Relationship Id="rId1" '
            'Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" '
            'Target="xl/workbook.xml"/></Relationships>',
        )
        sheet_tags = "".join(
            f'<sheet name={xml_quoteattr(s["name"])} sheetId="{i}" r:id="rId{i}"/>'
            for i, s in enumerate(sheets, 1)
        )
        zf.writestr(
            "xl/workbook.xml",
            '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>'
            '<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" '
            'xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">'
            f"<sheets>{sheet_tags}</sheets></workbook>",
        )
        sheet_rels = "".join(
            f'<Relationship Id="rId{i}" '
            'Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" '
            f'Target="worksheets/sheet{i}.xml"/>'
            for i in range(1, len(sheets) + 1)
        )
        styles_rid = len(sheets) + 1
        zf.writestr(
            "xl/_rels/workbook.xml.rels",
            '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>'
            '<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">'
            f"{sheet_rels}"
            f'<Relationship Id="rId{styles_rid}" '
            'Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" '
            'Target="styles.xml"/></Relationships>',
        )
        zf.writestr(
            "xl/styles.xml",
            '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>'
            '<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">'
            '<fonts count="2">'
            '<font><sz val="11"/><name val="Calibri"/></font>'
            '<font><b/><sz val="11"/><color rgb="FF0F172A"/><name val="Calibri"/></font>'
            "</fonts>"
            '<fills count="3">'
            '<fill><patternFill patternType="none"/></fill>'
            '<fill><patternFill patternType="gray125"/></fill>'
            '<fill><patternFill patternType="solid"><fgColor rgb="FFE2E8F0"/></patternFill></fill>'
            "</fills>"
            '<borders count="2">'
            "<border><left/><right/><top/><bottom/><diagonal/></border>"
            '<border><bottom style="thin"><color rgb="FF94A3B8"/></bottom></border>'
            "</borders>"
            '<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>'
            '<cellXfs count="2">'
            '<xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/>'
            '<xf numFmtId="0" fontId="1" fillId="2" borderId="1" xfId="0" applyFont="1" applyFill="1" applyBorder="1"/>'
            "</cellXfs>"
            "</styleSheet>",
        )

        for idx, sheet in enumerate(sheets, 1):
            rows = sheet["rows"]
            has_header = bool(sheet.get("has_header"))
            width = max((len(r) for r in rows), default=1)
            col_defs: List[str] = []
            for c_idx in range(width):
                max_chars = max(
                    (len(_cell_display_text(r[c_idx])) for r in rows if c_idx < len(r)),
                    default=10,
                )
                col_w = min(52, max(12, max_chars + 4))
                col_defs.append(
                    f'<col min="{c_idx + 1}" max="{c_idx + 1}" width="{col_w}" customWidth="1"/>'
                )
            cols_xml = f"<cols>{''.join(col_defs)}</cols>" if col_defs else ""
            row_xml_parts: List[str] = []
            for r_idx, row in enumerate(rows, 1):
                is_hdr = has_header and r_idx == 1
                cells_xml = "".join(
                    _xlsx_cell_xml(f"{_col_letters(c_idx)}{r_idx}", val, is_header=is_hdr)
                    for c_idx, val in enumerate(row)
                )
                row_xml_parts.append(f'<row r="{r_idx}">{cells_xml}</row>')
            zf.writestr(
                f"xl/worksheets/sheet{idx}.xml",
                '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>'
                '<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">'
                f"{cols_xml}<sheetData>{''.join(row_xml_parts)}</sheetData></worksheet>",
            )
    return buf.getvalue()


def _safe_csv_cell(value: Any) -> str:
    if value is None:
        return ""
    if isinstance(value, (int, float)) and not isinstance(value, bool) and math.isfinite(value):
        return str(value)
    text = _cell_display_text(value)
    return _neutralize_spreadsheet_text(text)


def build_csv_bytes(sheets: Sequence[Mapping[str, Any]]) -> bytes:
    out = io.StringIO(newline="")
    # RFC 4180 CRLF ensures csv.writer quotes embedded CR (\r) as well as LF (\n),
    # preventing CR-split formula injection across rows.
    writer = csv.writer(out, lineterminator="\r\n")
    for row in sheets[0]["rows"]:
        writer.writerow([_safe_csv_cell(cell) for cell in row])
    return out.getvalue().encode("utf-8")


# ---------------------------------------------------------------------------
# Diagram builders (.svg & .drawio)
# ---------------------------------------------------------------------------


def _extract_diagram(markdown: str, spec: Mapping[str, Any], fallback_title: str = "") -> Dict[str, Any]:
    graph: Optional[Dict[str, Any]] = None
    if isinstance(spec.get("nodes"), list) and spec["nodes"]:
        direction_raw = str(spec.get("direction") or "TB").upper()
        direction = "LR" if direction_raw in ("LR", "RL", "HORIZONTAL") else "TB"
        nodes: List[Dict[str, str]] = []
        seen: set[str] = set()
        for idx, item in enumerate(spec["nodes"], 1):
            if isinstance(item, str):
                nid = f"n{idx}"
                nodes.append({"id": nid, "label": item, "kind": "default"})
                seen.add(nid)
            elif isinstance(item, dict):
                nid = str(item.get("id") or f"n{idx}").strip()
                label = str(item.get("label") or item.get("title") or nid).strip()
                kind = str(item.get("kind") or item.get("type") or "default").strip().lower()
                if nid and nid not in seen:
                    nodes.append({"id": nid, "label": label, "kind": kind})
                    seen.add(nid)
        edges: List[Dict[str, str]] = []
        for edge in spec.get("edges") if isinstance(spec.get("edges"), list) else ():
            if not isinstance(edge, dict):
                continue
            src = str(edge.get("from") or edge.get("source") or "").strip()
            dst = str(edge.get("to") or edge.get("target") or "").strip()
            if not src or not dst:
                continue
            for endpoint in (src, dst):
                if endpoint not in seen:
                    nodes.append({"id": endpoint, "label": endpoint, "kind": "default"})
                    seen.add(endpoint)
            edges.append(
                {
                    "from": src,
                    "to": dst,
                    "label": str(edge.get("label") or "").strip(),
                }
            )
        if nodes:
            graph = {
                "title": str(spec.get("title") or fallback_title).strip(),
                "direction": direction,
                "nodes": nodes,
                "edges": edges,
            }
    if graph is None and markdown:
        graph = parse_mermaid_flowchart(markdown)
        if graph is not None and not graph.get("title"):
            graph["title"] = str(spec.get("title") or fallback_title).strip()
    if not graph or not graph.get("nodes"):
        raise ExportError(model_text("exports.tool_error.no_diagram_data"))
    return graph


def _layout_graph(graph: Mapping[str, Any]) -> Tuple[int, int, Dict[str, Dict[str, Any]], List[Dict[str, Any]]]:
    nodes = list(graph["nodes"])
    edges = list(graph["edges"])
    direction = graph.get("direction", "TB")
    title = str(graph.get("title") or "").strip()

    ids = [n["id"] for n in nodes]
    indegree: Dict[str, int] = {nid: 0 for nid in ids}
    outgoing: Dict[str, List[str]] = defaultdict(list)
    for edge in edges:
        s, t = edge["from"], edge["to"]
        if s in indegree and t in indegree and s != t:
            outgoing[s].append(t)
            indegree[t] += 1

    rank: Dict[str, int] = {nid: 0 for nid in ids}
    queue = deque(nid for nid in ids if indegree[nid] == 0)
    visited: set[str] = set()
    if not queue and ids:
        queue.append(ids[0])
    while queue:
        cur = queue.popleft()
        if cur in visited:
            continue
        visited.add(cur)
        for nxt in outgoing[cur]:
            if rank[nxt] < rank[cur] + 1 and rank[cur] < len(ids):
                rank[nxt] = rank[cur] + 1
            indegree[nxt] -= 1
            if indegree[nxt] <= 0:
                queue.append(nxt)
    for nid in ids:
        if nid not in visited:
            rank[nid] = 0

    layers: Dict[int, List[Dict[str, str]]] = defaultdict(list)
    for node in nodes:
        layers[rank[node["id"]]].append(node)

    node_w, node_h = 200, 62
    gap_rank, gap_lane = (96, 36) if direction == "LR" else (76, 42)
    top_offset = 68 if title else 36
    pad = 36

    max_lane = max((len(group) for group in layers.values()), default=1)
    num_ranks = max(layers.keys(), default=0) + 1

    placed: Dict[str, Dict[str, Any]] = {}
    if direction == "LR":
        canvas_w = pad * 2 + num_ranks * node_w + max(0, num_ranks - 1) * gap_rank
        lane_span = max_lane * node_h + max(0, max_lane - 1) * gap_lane
        canvas_h = top_offset + pad + lane_span
        for r_idx in sorted(layers):
            group = layers[r_idx]
            group_h = len(group) * node_h + max(0, len(group) - 1) * gap_lane
            start_y = top_offset + (lane_span - group_h) // 2
            x = pad + r_idx * (node_w + gap_rank)
            for l_idx, node in enumerate(group):
                y = start_y + l_idx * (node_h + gap_lane)
                placed[node["id"]] = {**node, "x": x, "y": y, "w": node_w, "h": node_h}
    else:
        lane_span = max_lane * node_w + max(0, max_lane - 1) * gap_lane
        canvas_w = max(420, pad * 2 + lane_span)
        canvas_h = top_offset + pad + num_ranks * node_h + max(0, num_ranks - 1) * gap_rank
        for r_idx in sorted(layers):
            group = layers[r_idx]
            group_w = len(group) * node_w + max(0, len(group) - 1) * gap_lane
            start_x = (canvas_w - group_w) // 2
            y = top_offset + r_idx * (node_h + gap_rank)
            for l_idx, node in enumerate(group):
                x = start_x + l_idx * (node_w + gap_lane)
                placed[node["id"]] = {**node, "x": x, "y": y, "w": node_w, "h": node_h}

    return canvas_w, canvas_h, placed, edges


_KIND_PALETTE = {
    "primary": ("#0F172A", "#F59E0B", "#F8FAFC"),
    "gate": ("#1E293B", "#14B8A6", "#F8FAFC"),
    "accent": ("#FEF3C7", "#D97706", "#78350F"),
    "decision": ("#ECFEFF", "#0891B2", "#164E63"),
    "default": ("#FFFFFF", "#334155", "#0F172A"),
}


def _wrap_node_lines(label: str, limit: int = 24) -> List[str]:
    words = _clean_xml_text(label).split()
    if not words:
        return [""]
    lines: List[str] = []
    cur = words[0]
    for word in words[1:]:
        if len(cur) + 1 + len(word) <= limit:
            cur += " " + word
        else:
            lines.append(cur)
            cur = word
    lines.append(cur)
    if len(lines) > 2:
        lines = [lines[0], (lines[1][: max(1, limit - 1)] + "…")]
    return lines


def build_svg_string(graph: Mapping[str, Any]) -> str:
    width, height, placed, edges = _layout_graph(graph)
    direction = graph.get("direction", "TB")
    title = _clean_xml_text(graph.get("title") or "").strip()

    parts = [
        f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {width} {height}" '
        f'width="{width}" height="{height}" role="img" '
        f'aria-label={xml_quoteattr(title or "Fluxibri Diagram")}>',
        "<defs>",
        '<marker id="arrow" viewBox="0 0 10 10" refX="9" refY="5" '
        'markerWidth="7" markerHeight="7" orient="auto-start-reverse">'
        '<path d="M 0 1 L 10 5 L 0 9 z" fill="#475569"/></marker>',
        "</defs>",
        f'<rect width="{width}" height="{height}" rx="12" fill="#F8FAFC"/>',
    ]
    if title:
        parts.append(
            f'<text x="{width // 2}" y="38" text-anchor="middle" '
            'font-family="-apple-system,BlinkMacSystemFont,Segoe UI,Helvetica,Arial,sans-serif" '
            f'font-size="18" font-weight="700" fill="#0F172A">{xml_escape(title)}</text>'
        )

    for edge in edges:
        src = placed.get(edge["from"])
        dst = placed.get(edge["to"])
        if not src or not dst:
            continue
        if direction == "LR":
            x1 = src["x"] + src["w"] if src["x"] <= dst["x"] else src["x"]
            y1 = src["y"] + src["h"] // 2
            x2 = dst["x"] if src["x"] <= dst["x"] else dst["x"] + dst["w"]
            y2 = dst["y"] + dst["h"] // 2
            cx1, cy1 = (x1 + x2) // 2, y1
            cx2, cy2 = (x1 + x2) // 2, y2
        else:
            x1 = src["x"] + src["w"] // 2
            y1 = src["y"] + src["h"] if src["y"] <= dst["y"] else src["y"]
            x2 = dst["x"] + dst["w"] // 2
            y2 = dst["y"] if src["y"] <= dst["y"] else dst["y"] + dst["h"]
            cx1, cy1 = x1, (y1 + y2) // 2
            cx2, cy2 = x2, (y1 + y2) // 2
        parts.append(
            f'<path d="M {x1} {y1} C {cx1} {cy1}, {cx2} {cy2}, {x2} {y2}" '
            'fill="none" stroke="#475569" stroke-width="2" marker-end="url(#arrow)"/>'
        )
        lbl = _clean_xml_text(edge.get("label") or "").strip()
        if lbl:
            mx, my = (x1 + x2) // 2, (y1 + y2) // 2 - 6
            parts.append(
                f'<text x="{mx}" y="{my}" text-anchor="middle" '
                'font-family="-apple-system,BlinkMacSystemFont,Segoe UI,Helvetica,Arial,sans-serif" '
                f'font-size="11" font-weight="600" fill="#334155">{xml_escape(lbl[:40])}</text>'
            )

    for node in placed.values():
        fill, stroke, text_color = _KIND_PALETTE.get(node.get("kind", "default"), _KIND_PALETTE["default"])
        x, y, w, h = node["x"], node["y"], node["w"], node["h"]
        parts.append(
            f'<rect x="{x}" y="{y}" width="{w}" height="{h}" rx="10" '
            f'fill="{fill}" stroke="{stroke}" stroke-width="2"/>'
        )
        lines = _wrap_node_lines(node["label"])
        start_y = y + (h // 2 + 5 if len(lines) == 1 else h // 2 - 4)
        for idx, line in enumerate(lines):
            parts.append(
                f'<text x="{x + w // 2}" y="{start_y + idx * 17}" text-anchor="middle" '
                'font-family="-apple-system,BlinkMacSystemFont,Segoe UI,Helvetica,Arial,sans-serif" '
                f'font-size="13" font-weight="600" fill="{text_color}">{xml_escape(line)}</text>'
            )

    parts.append("</svg>")
    return "\n".join(parts) + "\n"


def build_drawio_bytes(graph: Mapping[str, Any]) -> bytes:
    width, height, placed, edges = _layout_graph(graph)
    title = _clean_xml_text(graph.get("title") or "Diagram").strip() or "Diagram"
    cells = ['<mxCell id="0"/>', '<mxCell id="1" parent="0"/>']
    id_map: Dict[str, str] = {}
    next_id = 2
    for node in placed.values():
        cid = str(next_id)
        next_id += 1
        id_map[node["id"]] = cid
        fill, stroke, text_color = _KIND_PALETTE.get(node.get("kind", "default"), _KIND_PALETTE["default"])
        style = (
            f"rounded=1;whiteSpace=wrap;html=1;fillColor={fill};"
            f"strokeColor={stroke};fontColor={text_color};fontStyle=1;strokeWidth=2;"
        )
        cells.append(
            f'<mxCell id="{cid}" value={xml_quoteattr(_clean_xml_text(node["label"]))} '
            f'style="{style}" vertex="1" parent="1">'
            f'<mxGeometry x="{node["x"]}" y="{node["y"]}" width="{node["w"]}" height="{node["h"]}" as="geometry"/>'
            "</mxCell>"
        )
    for edge in edges:
        src_id = id_map.get(edge["from"])
        dst_id = id_map.get(edge["to"])
        if not src_id or not dst_id:
            continue
        cid = str(next_id)
        next_id += 1
        lbl = _clean_xml_text(edge.get("label") or "")
        cells.append(
            f'<mxCell id="{cid}" value={xml_quoteattr(lbl)} '
            'style="edgeStyle=orthogonalEdgeStyle;rounded=1;orthogonalLoop=1;jettySize=auto;html=1;strokeColor=#475569;strokeWidth=2;" '
            f'edge="1" parent="1" source="{src_id}" target="{dst_id}">'
            '<mxGeometry relative="1" as="geometry"/></mxCell>'
        )
    xml_doc = (
        '<?xml version="1.0" encoding="UTF-8"?>\n'
        '<mxfile host="Fluxibri" version="1.0">\n'
        f'  <diagram id="fluxibri-1" name={xml_quoteattr(title[:64])}>\n'
        f'    <mxGraphModel dx="{width}" dy="{height}" grid="1" gridSize="10" guides="1" '
        f'tooltips="1" connect="1" arrows="1" fold="1" page="1" pageScale="1" '
        f'pageWidth="{max(827, width + 64)}" pageHeight="{max(585, height + 64)}">\n'
        f"      <root>{''.join(cells)}</root>\n"
        "    </mxGraphModel>\n"
        "  </diagram>\n"
        "</mxfile>\n"
    )
    return xml_doc.encode("utf-8")


# ---------------------------------------------------------------------------
# Markdown -> Semantic HTML5 & Local System Converters
# ---------------------------------------------------------------------------


def _inline_markdown(text: str) -> str:
    escaped = html.escape(text, quote=False)
    escaped = re.sub(r"`([^`]+)`", r"<code>\1</code>", escaped)
    escaped = re.sub(r"\*\*([^*]+)\*\*", r"<strong>\1</strong>", escaped)
    escaped = re.sub(r"(?<!\*)\*([^*]+)\*(?!\*)", r"<em>\1</em>", escaped)
    escaped = re.sub(
        r"\[([^\]]+)\]\((https?://[^\s)]+)\)",
        lambda m: f'<a href="{html.escape(m.group(2), quote=True)}">{m.group(1)}</a>',
        escaped,
    )
    escaped = re.sub(
        r"&lt;(https?://[^&\s]+)&gt;",
        lambda m: f'<a href="{html.escape(m.group(1), quote=True)}">{m.group(1)}</a>',
        escaped,
    )
    return escaped


def _compose_markdown(note_markdown: str, spec: Mapping[str, Any]) -> Tuple[str, str]:
    title = str(spec.get("title") or "").strip()
    parts: List[str] = []
    if note_markdown.strip():
        parts.append(note_markdown.strip())
    spec_md = str(spec.get("markdown") or "").strip()
    if spec_md:
        parts.append(spec_md)
    sections = spec.get("sections")
    if isinstance(sections, list):
        for sec in sections:
            if isinstance(sec, dict):
                heading = str(sec.get("heading") or sec.get("title") or "").strip()
                body = str(sec.get("body") or sec.get("text") or "").strip()
                if heading:
                    parts.append(f"## {heading}\n\n{body}" if body else f"## {heading}")
                elif body:
                    parts.append(body)
    if isinstance(spec.get("sheets"), list) or isinstance(spec.get("rows"), list):
        for sheet in _extract_sheets("", spec):
            rows = sheet["rows"]
            if not rows:
                continue
            hdr = [_cell_display_text(c) for c in rows[0]]
            sep = ["---"] * len(hdr)
            md_lines = [
                f"### {sheet['name']}",
                "| " + " | ".join(hdr) + " |",
                "| " + " | ".join(sep) + " |",
            ]
            for r in rows[1:]:
                padded = [_cell_display_text(c) for c in r] + [""] * max(0, len(hdr) - len(r))
                md_lines.append("| " + " | ".join(padded[: len(hdr)]) + " |")
            parts.append("\n".join(md_lines))

    combined = "\n\n".join(p for p in parts if p)
    if not combined:
        raise ExportError(model_text("exports.tool_error.missing_source"))
    if not title:
        first_h = re.search(r"^#{1,2}\s+(.+)$", combined, re.MULTILINE)
        title = first_h.group(1).strip() if first_h else "Fluxibri Export"
    elif not re.match(r"^#\s+", combined):
        combined = f"# {title}\n\n{combined}"
    return title, combined


def markdown_to_html(markdown: str, *, title: str = "Fluxibri Export", inline_svg: bool = True) -> str:
    """Render household Markdown (tables, lists, code, Mermaid blocks) to standalone HTML5."""
    lines = markdown.splitlines()
    body_parts: List[str] = []
    paragraph_buf: List[str] = []
    list_tag: Optional[str] = None

    def flush_paragraph() -> None:
        if paragraph_buf:
            joined = " ".join(s.strip() for s in paragraph_buf if s.strip())
            if joined:
                body_parts.append(f"<p>{_inline_markdown(joined)}</p>")
            paragraph_buf.clear()

    def close_list() -> None:
        nonlocal list_tag
        if list_tag:
            body_parts.append(f"</{list_tag}>")
            list_tag = None

    idx = 0
    while idx < len(lines):
        raw = lines[idx]
        stripped = raw.strip()

        if not stripped:
            flush_paragraph()
            close_list()
            idx += 1
            continue

        if stripped.startswith("```"):
            flush_paragraph()
            close_list()
            lang = stripped[3:].strip().lower()
            code_lines: List[str] = []
            idx += 1
            while idx < len(lines) and not lines[idx].strip().startswith("```"):
                code_lines.append(lines[idx])
                idx += 1
            if idx < len(lines):
                idx += 1
            code_body = "\n".join(code_lines)
            if lang == "mermaid" and inline_svg:
                parsed_graph = parse_mermaid_flowchart(f"```mermaid\n{code_body}\n```")
                if parsed_graph:
                    body_parts.append(f'<div class="diagram">{build_svg_string(parsed_graph)}</div>')
                    continue
            body_parts.append(f"<pre><code>{html.escape(code_body)}</code></pre>")
            continue

        if re.match(r"^-{3,}$|^\*{3,}$", stripped):
            flush_paragraph()
            close_list()
            body_parts.append("<hr/>")
            idx += 1
            continue

        h_match = re.match(r"^(#{1,6})\s+(.+)$", stripped)
        if h_match:
            flush_paragraph()
            close_list()
            level = len(h_match.group(1))
            body_parts.append(f"<h{level}>{_inline_markdown(h_match.group(2).strip())}</h{level}>")
            idx += 1
            continue

        if "|" in stripped and idx + 1 < len(lines) and "|" in lines[idx + 1]:
            headers = _split_pipe_row(stripped)
            sep_cells = _split_pipe_row(lines[idx + 1].strip())
            if (
                len(headers) >= 2
                and len(sep_cells) == len(headers)
                and all(_TABLE_SEP_CELL_RE.match(c.replace(" ", "")) for c in sep_cells)
            ):
                flush_paragraph()
                close_list()
                th_html = "".join(f"<th>{_inline_markdown(h)}</th>" for h in headers)
                tr_list = [f"<thead><tr>{th_html}</tr></thead><tbody>"]
                idx += 2
                while idx < len(lines):
                    r_line = lines[idx].strip()
                    if not r_line or "|" not in r_line:
                        break
                    cells = _split_pipe_row(r_line)
                    cells.extend([""] * max(0, len(headers) - len(cells)))
                    td_html = "".join(f"<td>{_inline_markdown(c)}</td>" for c in cells[: len(headers)])
                    tr_list.append(f"<tr>{td_html}</tr>")
                    idx += 1
                tr_list.append("</tbody>")
                body_parts.append(f"<table>{''.join(tr_list)}</table>")
                continue

        if stripped.startswith(">"):
            flush_paragraph()
            close_list()
            quote_text = stripped.lstrip(">").strip()
            body_parts.append(f"<blockquote>{_inline_markdown(quote_text)}</blockquote>")
            idx += 1
            continue

        ul_match = re.match(r"^[-*•]\s+(.+)$", stripped)
        if ul_match:
            flush_paragraph()
            if list_tag != "ul":
                close_list()
                body_parts.append("<ul>")
                list_tag = "ul"
            body_parts.append(f"<li>{_inline_markdown(ul_match.group(1))}</li>")
            idx += 1
            continue

        ol_match = re.match(r"^\d+[.)]\s+(.+)$", stripped)
        if ol_match:
            flush_paragraph()
            if list_tag != "ol":
                close_list()
                body_parts.append("<ol>")
                list_tag = "ol"
            body_parts.append(f"<li>{_inline_markdown(ol_match.group(1))}</li>")
            idx += 1
            continue

        close_list()
        paragraph_buf.append(stripped)
        idx += 1

    flush_paragraph()
    close_list()

    css = (
        "body{font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Helvetica,Arial,sans-serif;"
        "color:#0f172a;line-height:1.6;max-width:860px;margin:2rem auto;padding:0 1.25rem;}"
        "h1,h2,h3,h4{color:#0f172a;line-height:1.25;margin-top:1.6em;}"
        "h1{border-bottom:2px solid #e2e8f0;padding-bottom:0.35em;}"
        "table{border-collapse:collapse;width:100%;margin:1.25em 0;font-size:0.95em;}"
        "th,td{border:1px solid #cbd5e1;padding:0.55em 0.75em;text-align:left;vertical-align:top;}"
        "th{background:#f1f5f9;font-weight:600;}"
        "blockquote{border-left:4px solid #f59e0b;margin:1em 0;padding:0.4em 1em;background:#fffbeb;color:#451a03;}"
        "pre{background:#0f172a;color:#f8fafc;padding:0.9em 1.1em;border-radius:8px;overflow-x:auto;}"
        "code{font-family:ui-monospace,SFMono-Regular,Menlo,Consolas,monospace;font-size:0.9em;}"
        ".diagram{margin:1.25em 0;overflow-x:auto;}"
        "@media print{body{margin:0;max-width:none;}}"
    )
    body_joined = "\n".join(body_parts)
    return (
        "<!DOCTYPE html>\n"
        '<html lang="de">\n<head>\n<meta charset="utf-8"/>\n'
        f"<title>{html.escape(title)}</title>\n"
        f"<style>{css}</style>\n</head>\n<body>\n"
        f"{body_joined}\n</body>\n</html>\n"
    )


def _verify_magic(fmt: str, payload: bytes) -> bool:
    if fmt in ("docx", "odt", "xlsx"):
        return payload.startswith(b"PK\x03\x04")
    if fmt == "rtf":
        return payload.startswith(b"{\\rtf")
    if fmt == "pdf":
        return payload.startswith(b"%PDF-")
    return bool(payload)


# ---------------------------------------------------------------------------
# Pure-stdlib PDF 1.4 writer (zero external dependencies, cross-platform)
# ---------------------------------------------------------------------------

_PDF_PAGE_W = 595.28
_PDF_PAGE_H = 841.89
_PDF_MARGIN_L = 54.0
_PDF_MARGIN_R = 54.0
_PDF_MARGIN_T = 56.0
_PDF_MARGIN_B = 58.0
_PDF_CONTENT_W = _PDF_PAGE_W - _PDF_MARGIN_L - _PDF_MARGIN_R

_PDF_CHAR_FALLBACKS = str.maketrans({
    "\u2192": "->",
    "\u2190": "<-",
    "\u2194": "<->",
    "\u21d2": "=>",
    "\u2264": "<=",
    "\u2265": ">=",
    "\u2260": "!=",
    "\u2248": "~=",
    "\u00a0": " ",
    "\u202f": " ",
    "\u200b": "",
    "\ufeff": "",
    "\u2010": "-",
    "\u2011": "-",
    "\u2012": "-",
    "\u2212": "-",
    "\u2713": "[ok]",
    "\u2714": "[ok]",
    "\u2717": "[x]",
    "\u2718": "[x]",
})
_PDF_NARROW_CHARS = frozenset("ilIjtfr!|.,:;'`()[] ")
_PDF_WIDE_CHARS = frozenset("mwMW@%&")


def _pdf_encode_literal(text: str) -> bytes:
    """Encode Unicode text into a WinAnsi-safe PDF literal string."""
    cleaned = _clean_xml_text(text).translate(_PDF_CHAR_FALLBACKS)
    raw = cleaned.encode("cp1252", errors="replace")
    out = bytearray(b"(")
    for byte in raw:
        if byte == 0x5C:  # backslash
            out.extend(b"\\\\")
        elif byte == 0x28:  # (
            out.extend(b"\\(")
        elif byte == 0x29:  # )
            out.extend(b"\\)")
        elif 0x20 <= byte <= 0x7E:
            out.append(byte)
        else:
            out.extend(f"\\{byte:03o}".encode("ascii"))
    out.append(0x29)
    return bytes(out)


def _pdf_text_width(text: str, size: float, *, bold: bool = False, mono: bool = False) -> float:
    if not text:
        return 0.0
    if mono:
        return len(text) * size * 0.60
    units = 0.0
    for ch in text:
        if ch in _PDF_NARROW_CHARS:
            units += 0.29
        elif ch in _PDF_WIDE_CHARS:
            units += 0.84
        elif ch.isupper():
            units += 0.67
        else:
            units += 0.53
    return units * size * (1.06 if bold else 1.0)


def _pdf_wrap_line(
    text: str,
    max_width: float,
    size: float,
    *,
    bold: bool = False,
    mono: bool = False,
) -> List[str]:
    if not text:
        return [""]
    if max_width <= size:
        return [text]
    if mono:
        max_chars = max(8, int(max_width / (size * 0.60)))
        if len(text) <= max_chars:
            return [text]
        return [text[i : i + max_chars] for i in range(0, len(text), max_chars)]

    words = text.split()
    if not words:
        return [""]
    lines: List[str] = []
    current = ""
    for word in words:
        candidate = f"{current} {word}" if current else word
        if _pdf_text_width(candidate, size, bold=bold) <= max_width:
            current = candidate
            continue
        if current:
            lines.append(current)
            current = ""
        if _pdf_text_width(word, size, bold=bold) <= max_width:
            current = word
            continue
        # Break single oversized token (e.g. URL/hash) cleanly on character boundary.
        piece = ""
        for ch in word:
            if piece and _pdf_text_width(piece + ch, size, bold=bold) > max_width:
                lines.append(piece)
                piece = ch
            else:
                piece += ch
        current = piece
    if current:
        lines.append(current)
    return lines or [""]


def _strip_inline_markdown(text: str) -> str:
    value = re.sub(r"\[([^\]]+)\]\((https?://[^\s)]+)\)", r"\1 (\2)", text)
    value = re.sub(r"<(https?://[^>\s]+)>", r"\1", value)
    value = re.sub(r"`([^`]+)`", r"\1", value)
    value = re.sub(r"\*\*([^*]+)\*\*", r"\1", value)
    value = re.sub(r"(?<!\*)\*([^*]+)\*(?!\*)", r"\1", value)
    return value


class _PdfLayout:
    """Minimal multi-page A4 PDF 1.4 layout builder using Base-14 WinAnsi fonts."""

    def __init__(self, title: str) -> None:
        self.title = _clean_xml_text(title).strip() or "Fluxibri Export"
        self.pages: List[List[bytes]] = []
        self.y = _PDF_PAGE_H - _PDF_MARGIN_T
        self._new_page()

    def _new_page(self) -> None:
        self.pages.append([])
        self.y = _PDF_PAGE_H - _PDF_MARGIN_T

    def _ops(self) -> List[bytes]:
        return self.pages[-1]

    def _ensure_space(self, needed: float) -> None:
        if self.y - needed < _PDF_MARGIN_B and self.y < _PDF_PAGE_H - _PDF_MARGIN_T - 1.0:
            self._new_page()

    def _draw_text(
        self,
        x: float,
        y: float,
        text: str,
        *,
        font: str = "F1",
        size: float = 10.5,
        rgb: Tuple[float, float, float] = (0.06, 0.09, 0.16),
    ) -> None:
        if not text:
            return
        r, g, b = rgb
        encoded = _pdf_encode_literal(text)
        self._ops().append(
            f"BT /{font} {size:.2f} Tf {r:.3f} {g:.3f} {b:.3f} rg "
            f"1 0 0 1 {x:.2f} {y:.2f} Tm ".encode("ascii")
            + encoded
            + b" Tj ET"
        )

    def _draw_line(
        self,
        x1: float,
        y1: float,
        x2: float,
        y2: float,
        *,
        width: float = 0.75,
        rgb: Tuple[float, float, float] = (0.80, 0.84, 0.88),
    ) -> None:
        r, g, b = rgb
        self._ops().append(
            f"q {r:.3f} {g:.3f} {b:.3f} RG {width:.2f} w "
            f"{x1:.2f} {y1:.2f} m {x2:.2f} {y2:.2f} l S Q".encode("ascii")
        )

    def _draw_rect(
        self,
        x: float,
        y: float,
        w: float,
        h: float,
        *,
        fill_rgb: Optional[Tuple[float, float, float]] = None,
        stroke_rgb: Optional[Tuple[float, float, float]] = None,
        line_width: float = 0.6,
    ) -> None:
        parts: List[str] = ["q"]
        if fill_rgb is not None:
            parts.append(f"{fill_rgb[0]:.3f} {fill_rgb[1]:.3f} {fill_rgb[2]:.3f} rg")
        if stroke_rgb is not None:
            parts.append(
                f"{stroke_rgb[0]:.3f} {stroke_rgb[1]:.3f} {stroke_rgb[2]:.3f} RG {line_width:.2f} w"
            )
        op = "B" if (fill_rgb is not None and stroke_rgb is not None) else "f" if fill_rgb is not None else "S"
        parts.append(f"{x:.2f} {y:.2f} {w:.2f} {h:.2f} re {op} Q")
        self._ops().append(" ".join(parts).encode("ascii"))

    def add_heading(self, level: int, text: str) -> None:
        sizes = {1: 18.0, 2: 14.0, 3: 12.0, 4: 11.0, 5: 10.5, 6: 10.5}
        size = sizes.get(level, 11.0)
        leading = size * 1.32
        top_gap = 12.0 if level <= 2 else 9.0
        lines = _pdf_wrap_line(_strip_inline_markdown(text), _PDF_CONTENT_W, size, bold=True)
        block_h = len(lines) * leading + (8.0 if level == 1 else 4.0)
        # Keep heading attached to at least two lines of following content.
        self._ensure_space(top_gap + block_h + 28.0)
        if self.y < _PDF_PAGE_H - _PDF_MARGIN_T - 1.0:
            self.y -= top_gap
        for line in lines:
            self.y -= leading
            self._draw_text(_PDF_MARGIN_L, self.y + 3.0, line, font="F2", size=size)
        if level == 1:
            self.y -= 3.0
            self._draw_line(_PDF_MARGIN_L, self.y, _PDF_PAGE_W - _PDF_MARGIN_R, self.y, width=1.2)
            self.y -= 8.0
        else:
            self.y -= 4.0

    def add_paragraph(self, text: str) -> None:
        size = 10.5
        leading = 14.8
        lines = _pdf_wrap_line(_strip_inline_markdown(text), _PDF_CONTENT_W, size)
        for line in lines:
            self._ensure_space(leading)
            self.y -= leading
            self._draw_text(_PDF_MARGIN_L, self.y + 3.0, line, font="F1", size=size)
        self.y -= 6.0

    def add_list_item(self, marker: str, text: str) -> None:
        size = 10.5
        leading = 14.5
        indent = max(16.0, _pdf_text_width(marker, size, bold=True) + 8.0)
        lines = _pdf_wrap_line(_strip_inline_markdown(text), _PDF_CONTENT_W - indent, size)
        for idx, line in enumerate(lines):
            self._ensure_space(leading)
            self.y -= leading
            if idx == 0:
                self._draw_text(_PDF_MARGIN_L + 3.0, self.y + 3.0, marker, font="F2", size=size)
            self._draw_text(_PDF_MARGIN_L + indent, self.y + 3.0, line, font="F1", size=size)
        self.y -= 2.5

    def add_blockquote(self, text: str) -> None:
        size = 10.0
        leading = 14.2
        indent = 14.0
        lines = _pdf_wrap_line(_strip_inline_markdown(text), _PDF_CONTENT_W - indent, size)
        for line in lines:
            self._ensure_space(leading)
            top_y = self.y
            self.y -= leading
            self._draw_line(
                _PDF_MARGIN_L + 4.0,
                self.y + 1.0,
                _PDF_MARGIN_L + 4.0,
                top_y - 1.0,
                width=2.5,
                rgb=(0.90, 0.58, 0.05),
            )
            self._draw_text(
                _PDF_MARGIN_L + indent,
                self.y + 3.0,
                line,
                font="F3",
                size=size,
                rgb=(0.27, 0.16, 0.05),
            )
        self.y -= 6.0

    def add_code_block(self, code_lines: Sequence[str]) -> None:
        size = 8.5
        leading = 11.8
        pad_x = 8.0
        pad_y = 6.0
        wrapped: List[str] = []
        for raw_line in code_lines:
            wrapped.extend(_pdf_wrap_line(raw_line.replace("\t", "  "), _PDF_CONTENT_W - 2 * pad_x, size, mono=True))
        if not wrapped:
            return
        idx = 0
        while idx < len(wrapped):
            avail = self.y - _PDF_MARGIN_B - 2 * pad_y
            max_lines = int(avail // leading)
            if max_lines < 2:
                self._new_page()
                avail = self.y - _PDF_MARGIN_B - 2 * pad_y
                max_lines = max(2, int(avail // leading))
            chunk = wrapped[idx : idx + max_lines]
            box_h = len(chunk) * leading + 2 * pad_y
            box_bottom = self.y - box_h
            self._draw_rect(
                _PDF_MARGIN_L,
                box_bottom,
                _PDF_CONTENT_W,
                box_h,
                fill_rgb=(0.95, 0.96, 0.98),
                stroke_rgb=(0.82, 0.85, 0.90),
                line_width=0.6,
            )
            cursor = self.y - pad_y
            for line in chunk:
                cursor -= leading
                self._draw_text(_PDF_MARGIN_L + pad_x, cursor + 2.5, line, font="F4", size=size)
            self.y = box_bottom - 6.0
            idx += len(chunk)

    def add_hr(self) -> None:
        self._ensure_space(14.0)
        self.y -= 6.0
        self._draw_line(_PDF_MARGIN_L, self.y, _PDF_PAGE_W - _PDF_MARGIN_R, self.y, width=0.8)
        self.y -= 8.0

    def add_table(self, headers: Sequence[str], rows: Sequence[Sequence[str]]) -> None:
        ncols = len(headers)
        if ncols == 0:
            return
        size = 9.0
        leading = 12.2
        pad_x = 5.0
        pad_y = 4.0

        all_rows = [list(headers), *[list(r) for r in rows]]
        weights = [
            max(
                4,
                min(
                    36,
                    max(
                        (len(_strip_inline_markdown(r[c])) for r in all_rows if c < len(r)),
                        default=6,
                    ),
                ),
            )
            for c in range(ncols)
        ]
        total_w = float(sum(weights))
        min_col_w = min(48.0, _PDF_CONTENT_W / ncols)
        col_widths = [max(min_col_w, _PDF_CONTENT_W * (w / total_w)) for w in weights]
        scale = _PDF_CONTENT_W / sum(col_widths)
        col_widths = [w * scale for w in col_widths]

        def render_row(cells: Sequence[str], *, is_header: bool) -> None:
            wrapped_cells = [
                _pdf_wrap_line(
                    _strip_inline_markdown(cells[c] if c < len(cells) else ""),
                    max(14.0, col_widths[c] - 2 * pad_x),
                    size,
                    bold=is_header,
                )
                for c in range(ncols)
            ]
            max_lines = max((len(lines) for lines in wrapped_cells), default=1)
            row_h = max_lines * leading + 2 * pad_y
            if self.y - row_h < _PDF_MARGIN_B and self.y < _PDF_PAGE_H - _PDF_MARGIN_T - 1.0:
                self._new_page()
                if not is_header:
                    render_row(headers, is_header=True)
            row_bottom = self.y - row_h
            x = _PDF_MARGIN_L
            fill = (0.93, 0.95, 0.98) if is_header else None
            font = "F2" if is_header else "F1"
            for c in range(ncols):
                cw = col_widths[c]
                self._draw_rect(
                    x,
                    row_bottom,
                    cw,
                    row_h,
                    fill_rgb=fill,
                    stroke_rgb=(0.78, 0.82, 0.88),
                    line_width=0.6,
                )
                line_y = self.y - pad_y
                for line in wrapped_cells[c]:
                    line_y -= leading
                    self._draw_text(x + pad_x, line_y + 2.5, line, font=font, size=size)
                x += cw
            self.y = row_bottom

        self._ensure_space(48.0)
        render_row(headers, is_header=True)
        for row in rows:
            render_row(row, is_header=False)
        self.y -= 8.0

    def finalize_streams(self) -> List[bytes]:
        total = len(self.pages)
        short_title = self.title[:68] + ("…" if len(self.title) > 68 else "")
        streams: List[bytes] = []
        for idx, ops in enumerate(self.pages, 1):
            footer_ops = list(ops)
            r, g, b = (0.39, 0.45, 0.55)
            footer_ops.append(
                f"q 0.860 0.890 0.930 RG 0.60 w {_PDF_MARGIN_L:.2f} 42.00 m "
                f"{_PDF_PAGE_W - _PDF_MARGIN_R:.2f} 42.00 l S Q".encode("ascii")
            )
            footer_ops.append(
                f"BT /F1 8.50 Tf {r:.3f} {g:.3f} {b:.3f} rg 1 0 0 1 {_PDF_MARGIN_L:.2f} 28.00 Tm ".encode("ascii")
                + _pdf_encode_literal(short_title)
                + b" Tj ET"
            )
            page_label = f"{idx} / {total}"
            label_x = _PDF_PAGE_W - _PDF_MARGIN_R - _pdf_text_width(page_label, 8.5)
            footer_ops.append(
                f"BT /F1 8.50 Tf {r:.3f} {g:.3f} {b:.3f} rg 1 0 0 1 {label_x:.2f} 28.00 Tm ".encode("ascii")
                + _pdf_encode_literal(page_label)
                + b" Tj ET"
            )
            streams.append(b"\n".join(footer_ops) + b"\n")
        return streams


def _serialize_pdf_14(page_streams: Sequence[bytes], *, title: str) -> bytes:
    """Serialize page streams into a valid PDF 1.4 byte payload with exact xref offsets."""
    if not page_streams:
        page_streams = [b""]

    # Object IDs: 1=Catalog, 2=Pages, 3..6=Base-14 Fonts, 7=Info, then (content, page) pairs.
    objects: Dict[int, bytes] = {}
    font_specs = (
        (3, "Helvetica"),
        (4, "Helvetica-Bold"),
        (5, "Helvetica-Oblique"),
        (6, "Courier"),
    )
    for obj_id, base_font in font_specs:
        objects[obj_id] = (
            f"<< /Type /Font /Subtype /Type1 /BaseFont /{base_font} "
            f"/Encoding /WinAnsiEncoding >>"
        ).encode("ascii")

    objects[7] = (
        b"<< /Title "
        + _pdf_encode_literal(title)
        + b" /Producer (Fluxibri stdlib-pdf) >>"
    )

    page_ids: List[int] = []
    next_id = 8
    for raw_stream in page_streams:
        compressed = zlib.compress(raw_stream, level=6)
        content_id = next_id
        page_id = next_id + 1
        next_id += 2
        objects[content_id] = (
            f"<< /Filter /FlateDecode /Length {len(compressed)} >>\nstream\n".encode("ascii")
            + compressed
            + b"\nendstream"
        )
        objects[page_id] = (
            f"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 {_PDF_PAGE_W:.2f} {_PDF_PAGE_H:.2f}] "
            f"/Resources << /Font << /F1 3 0 R /F2 4 0 R /F3 5 0 R /F4 6 0 R >> >> "
            f"/Contents {content_id} 0 R >>"
        ).encode("ascii")
        page_ids.append(page_id)

    kids = " ".join(f"{pid} 0 R" for pid in page_ids)
    objects[2] = f"<< /Type /Pages /Kids [{kids}] /Count {len(page_ids)} >>".encode("ascii")
    objects[1] = b"<< /Type /Catalog /Pages 2 0 R >>"

    max_id = max(objects)
    out = bytearray(b"%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
    offsets: Dict[int, int] = {}
    for obj_id in range(1, max_id + 1):
        offsets[obj_id] = len(out)
        out.extend(f"{obj_id} 0 obj\n".encode("ascii"))
        out.extend(objects[obj_id])
        out.extend(b"\nendobj\n")

    xref_offset = len(out)
    out.extend(f"xref\n0 {max_id + 1}\n".encode("ascii"))
    out.extend(b"0000000000 65535 f \n")
    for obj_id in range(1, max_id + 1):
        out.extend(f"{offsets[obj_id]:010d} 00000 n \n".encode("ascii"))
    out.extend(
        f"trailer\n<< /Size {max_id + 1} /Root 1 0 R /Info 7 0 R >>\n"
        f"startxref\n{xref_offset}\n%%EOF\n".encode("ascii")
    )
    return bytes(out)


def build_pdf_bytes(markdown: str, *, title: str = "Fluxibri Export") -> bytes:
    """Render Markdown (headings, lists, code, tables) to a pure-stdlib PDF 1.4 document."""
    layout = _PdfLayout(title=title)
    lines = markdown.splitlines()
    paragraph_buf: List[str] = []

    def flush_paragraph() -> None:
        if paragraph_buf:
            joined = " ".join(s.strip() for s in paragraph_buf if s.strip())
            if joined:
                layout.add_paragraph(joined)
            paragraph_buf.clear()

    idx = 0
    while idx < len(lines):
        stripped = lines[idx].strip()
        if not stripped:
            flush_paragraph()
            idx += 1
            continue

        if stripped.startswith("```"):
            flush_paragraph()
            code_lines: List[str] = []
            idx += 1
            while idx < len(lines) and not lines[idx].strip().startswith("```"):
                code_lines.append(lines[idx])
                idx += 1
            if idx < len(lines):
                idx += 1
            layout.add_code_block(code_lines)
            continue

        if re.match(r"^-{3,}$|^\*{3,}$", stripped):
            flush_paragraph()
            layout.add_hr()
            idx += 1
            continue

        h_match = re.match(r"^(#{1,6})\s+(.+)$", stripped)
        if h_match:
            flush_paragraph()
            layout.add_heading(len(h_match.group(1)), h_match.group(2).strip())
            idx += 1
            continue

        if "|" in stripped and idx + 1 < len(lines) and "|" in lines[idx + 1]:
            headers = _split_pipe_row(stripped)
            sep_cells = _split_pipe_row(lines[idx + 1].strip())
            if (
                len(headers) >= 2
                and len(sep_cells) == len(headers)
                and all(_TABLE_SEP_CELL_RE.match(c.replace(" ", "")) for c in sep_cells)
            ):
                flush_paragraph()
                table_rows: List[List[str]] = []
                idx += 2
                while idx < len(lines):
                    r_line = lines[idx].strip()
                    if not r_line or "|" not in r_line:
                        break
                    cells = _split_pipe_row(r_line)
                    cells.extend([""] * max(0, len(headers) - len(cells)))
                    table_rows.append(cells[: len(headers)])
                    idx += 1
                layout.add_table(headers, table_rows)
                continue

        if stripped.startswith(">"):
            flush_paragraph()
            layout.add_blockquote(stripped.lstrip(">").strip())
            idx += 1
            continue

        ul_match = re.match(r"^[-*•]\s+(.+)$", stripped)
        if ul_match:
            flush_paragraph()
            layout.add_list_item("•", ul_match.group(1))
            idx += 1
            continue

        ol_match = re.match(r"^(\d+[.)])\s+(.+)$", stripped)
        if ol_match:
            flush_paragraph()
            layout.add_list_item(ol_match.group(1), ol_match.group(2))
            idx += 1
            continue

        paragraph_buf.append(stripped)
        idx += 1

    flush_paragraph()
    return _serialize_pdf_14(layout.finalize_streams(), title=title)


def _convert_rich_document(
    html_doc: str,
    markdown_doc: str,
    fmt: str,
    *,
    title: str = "Fluxibri Export",
) -> Tuple[bytes, str]:
    with tempfile.TemporaryDirectory(prefix="fluxibri-export-") as tmp:
        tmpdir = Path(tmp)
        staged_html = tmpdir / "input.html"
        staged_md = tmpdir / "input.md"
        staged_out = tmpdir / f"output.{fmt}"
        staged_html.write_text(html_doc, encoding="utf-8")
        staged_md.write_text(markdown_doc, encoding="utf-8")

        attempts: List[Tuple[str, List[str], Path]] = []
        if fmt in ("docx", "odt", "rtf"):
            textutil = converter("textutil")
            if textutil:
                attempts.append(
                    (
                        "textutil",
                        [
                            textutil,
                            "-convert",
                            fmt,
                            "-inputencoding",
                            "UTF-8",
                            "-output",
                            str(staged_out),
                            str(staged_html),
                        ],
                        staged_out,
                    )
                )
            pandoc = converter("pandoc")
            if pandoc:
                attempts.append(
                    (
                        "pandoc",
                        [pandoc, "-f", "html", "-t", fmt, "-o", str(staged_out), str(staged_html)],
                        staged_out,
                    )
                )
            soffice = converter("soffice") or converter("libreoffice")
            if soffice:
                lo_profile = (tmpdir / "lo-profile").as_uri()
                attempts.append(
                    (
                        "soffice",
                        [
                            soffice,
                            "--headless",
                            f"-env:UserInstallation={lo_profile}",
                            "--convert-to",
                            fmt,
                            "--outdir",
                            str(tmpdir),
                            str(staged_html),
                        ],
                        tmpdir / f"input.{fmt}",
                    )
                )
        elif fmt == "pdf":
            soffice = converter("soffice") or converter("libreoffice")
            if soffice:
                lo_profile = (tmpdir / "lo-profile").as_uri()
                attempts.append(
                    (
                        "soffice",
                        [
                            soffice,
                            "--headless",
                            f"-env:UserInstallation={lo_profile}",
                            "--convert-to",
                            "pdf",
                            "--outdir",
                            str(tmpdir),
                            str(staged_html),
                        ],
                        tmpdir / "input.pdf",
                    )
                )
            pandoc = converter("pandoc")
            if pandoc and (converter("typst") or converter("weasyprint") or converter("pdflatex")):
                pdf_engine = (
                    "typst"
                    if converter("typst")
                    else "weasyprint"
                    if converter("weasyprint")
                    else "pdflatex"
                )
                attempts.append(
                    (
                        f"pandoc+{pdf_engine}",
                        [
                            pandoc,
                            "-f",
                            "markdown-raw_tex-raw_html",
                            f"--pdf-engine={pdf_engine}",
                            "-o",
                            str(staged_out),
                            str(staged_md),
                        ],
                        staged_out,
                    )
                )

        if not attempts:
            if fmt == "pdf":
                return build_pdf_bytes(markdown_doc, title=title), "stdlib-pdf"
            raise ExportError(model_text("exports.tool_error.no_doc_converter", format=fmt))

        last_detail = "converter produced no output"
        for engine, argv, expected_path in attempts:
            try:
                done = subprocess.run(
                    argv,
                    capture_output=True,
                    timeout=CONVERTER_TIMEOUT_S,
                    check=False,
                )
            except (OSError, subprocess.TimeoutExpired) as error:
                last_detail = f"{engine}: {type(error).__name__}"
                continue
            if done.returncode == 0 and expected_path.is_file():
                payload = expected_path.read_bytes()
                if _verify_magic(fmt, payload):
                    return payload, engine
            err_msg = done.stderr.decode("utf-8", "replace").strip()
            last_detail = f"{engine}: {(err_msg or f'exit {done.returncode}')[:160]}"

        if fmt == "pdf":
            return build_pdf_bytes(markdown_doc, title=title), "stdlib-pdf"

        raise ExportError(
            model_text("exports.tool_error.converter_failed", format=fmt, detail=last_detail)
        )


# ---------------------------------------------------------------------------
# Public entry point
# ---------------------------------------------------------------------------


def export_document(
    *,
    fmt: str,
    output_name: str = "",
    source_note: str = "",
    spec_json: str = "",
    notes_dir: str = "~/.fluxibri/notes",
    exports_dir: str = DEFAULT_EXPORTS_DIR,
) -> Dict[str, Any]:
    """Export a household note or JSON specification to a confined local file."""
    fmt_clean = str(fmt or "").strip().lower()
    if fmt_clean not in EXPORT_FORMATS:
        raise ExportError(
            model_text(
                "exports.tool_error.unsupported_format",
                format=str(fmt or "")[:32],
                supported=", ".join(EXPORT_FORMATS),
            )
        )

    note_filename = ""
    note_markdown = ""
    if str(source_note or "").strip():
        note_filename, note_markdown = _read_confined_note(notes_dir, source_note)
    spec = _parse_spec(spec_json)
    if not note_markdown and not spec:
        raise ExportError(model_text("exports.tool_error.missing_source"))

    preferred_name = (
        str(output_name or "").strip()
        or str(spec.get("title") or "").strip()
        or note_filename.removesuffix(".md")
        or "export"
    )
    filename = safe_export_name(preferred_name, fmt_clean)

    if fmt_clean in ("xlsx", "csv"):
        sheets = _extract_sheets(note_markdown, spec)
        if fmt_clean == "xlsx":
            payload, engine = build_xlsx_bytes(sheets), "stdlib-openxml"
        else:
            payload, engine = build_csv_bytes(sheets), "stdlib-csv"
    elif fmt_clean in ("svg", "drawio"):
        graph = _extract_diagram(
            note_markdown,
            spec,
            fallback_title=note_filename.removesuffix(".md"),
        )
        if fmt_clean == "svg":
            payload, engine = build_svg_string(graph).encode("utf-8"), "stdlib-svg"
        else:
            payload, engine = build_drawio_bytes(graph), "stdlib-drawio"
    else:
        title, combined_md = _compose_markdown(note_markdown, spec)
        # textutil handles semantic HTML tables/headings cleanly; keep inline SVG for HTML/PDF.
        html_doc = markdown_to_html(
            combined_md,
            title=title,
            inline_svg=fmt_clean in ("html", "pdf"),
        )
        if fmt_clean == "html":
            payload, engine = html_doc.encode("utf-8"), "stdlib-html5"
        else:
            payload, engine = _convert_rich_document(
                html_doc,
                combined_md,
                fmt_clean,
                title=title,
            )

    dest = _publish_atomic_bytes(exports_dir, filename, payload)
    return {
        "path": str(dest),
        "name": dest.name,
        "format": fmt_clean,
        "bytes": len(payload),
        "engine": engine,
        "source_note": note_filename,
    }


def render_export_receipt(result: Mapping[str, Any]) -> str:
    return model_text(
        "exports.receipt",
        name=result["name"],
        format=str(result["format"]).upper(),
        engine=result["engine"],
        bytes=result["bytes"],
        path=result["path"],
    )
