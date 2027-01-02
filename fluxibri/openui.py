"""Native OpenUI-Lang Subset v1 parser, terminal renderer, and speech stripper.

Pure stdlib Python, deterministic, zero I/O, fail-closed.

Models may emit optional fenced ```` ```openui ```` blocks alongside plain
Markdown prose. This module parses OpenUI-Lang Subset v1 into typed frozen
dataclasses, renders them cleanly for terminal widths down to narrow mobile
viewports (with optional ANSI 256-color accents derived from Fluxibri's
Studio Glossy palette), and strips DSL syntax safely for spoken TTS output.

Safety bounds (fail-closed):
- Maximum block size: 16 KiB UTF-8
- Maximum AST / resolved UI nodes: 64
- Maximum nesting depth: 6 (with cycle-safe identifier resolution)
- Unknown components, syntax errors, or limit violations return ``None`` so
  callers fall back seamlessly to the original Markdown/text.
"""

from __future__ import annotations

from dataclasses import dataclass
import math
import re
from typing import Any, Dict, FrozenSet, List, Optional, Sequence, Tuple, Union
from unicodedata import category, east_asian_width

# ---------------------------------------------------------------------------
# Contract constants & Studio Glossy ANSI 256-color palette
# ---------------------------------------------------------------------------

VALID_TONES: FrozenSet[str] = frozenset(
    {"default", "accent", "ok", "warn", "error", "info"}
)

MAX_BLOCK_BYTES: int = 16 * 1024
MAX_AST_NODES: int = 64
MAX_DEPTH: int = 6

KNOWN_COMPONENTS: FrozenSet[str] = frozenset(
    {
        "Stack",
        "Card",
        "MetricRow",
        "Metric",
        "Table",
        "BarChart",
        "Bar",
        "Callout",
        "Badge",
        "BadgeRow",
        "List",
    }
)

# Derived from design/tokens.json Studio Glossy palette:
#   violet #7b6cd8 -> 98, lime #24a676 -> 36, orange/yellow #d96c36/#d49a2a -> 172,
#   pink #d8487f -> 168, cyan #1e9bc2 -> 38.
_TONE_ANSI_256: Dict[str, str] = {
    "default": "",
    "accent": "38;5;98",
    "ok": "38;5;36",
    "warn": "38;5;172",
    "error": "38;5;168",
    "info": "38;5;38",
}

_ANSI_ESCAPE_RE = re.compile(r"\033\[[0-9;]*m")
_CONTROL_CHARS_RE = re.compile(r"[\x00-\x08\x0b-\x1f\x7f-\x9f]")
_NUMERIC_CELL_RE = re.compile(
    r"^[+\-−]?\d[\d.,\s]*(?:%|°[CF]?|W|kW|Wh|kWh|ms|s|m|h|MB|GB|TB|tok/s|km/h|€|\$|£)?$"
)
_FENCE_OPEN_RE = re.compile(r"^[ ]{0,3}(`{3,}|~{3,})([^\r\n]*)(\r?\n)?$")


# ---------------------------------------------------------------------------
# Public AST & segment dataclasses
# ---------------------------------------------------------------------------


@dataclass(frozen=True)
class Segment:
    """One contiguous slice of an answer: either Markdown prose or an OpenUI block."""

    kind: str  # "markdown" or "openui"
    text: str  # prose for "markdown", inner DSL source for "openui"
    closed: bool = True  # False when trailing ```openui fence is still open
    raw: str = ""  # exact original slice for lossless fallback


@dataclass(frozen=True)
class Metric:
    label: str
    value: str
    delta: Optional[str] = None
    tone: str = "default"


@dataclass(frozen=True)
class MetricRow:
    items: Tuple[Metric, ...]


@dataclass(frozen=True)
class Bar:
    label: str
    value: float
    max_value: Optional[float] = None
    unit: Optional[str] = None
    tone: str = "default"


@dataclass(frozen=True)
class BarChart:
    title: str
    items: Tuple[Bar, ...]


@dataclass(frozen=True)
class Table:
    columns: Tuple[str, ...]
    rows: Tuple[Tuple[str, ...], ...]


@dataclass(frozen=True)
class Callout:
    title: str
    text: str
    tone: str = "default"


@dataclass(frozen=True)
class Badge:
    text: str
    tone: str = "default"


@dataclass(frozen=True)
class BadgeRow:
    items: Tuple[Badge, ...]


@dataclass(frozen=True)
class ListNode:
    items: Tuple[str, ...]


@dataclass(frozen=True)
class Card:
    title: str
    children: Tuple["OpenUINode", ...]
    subtitle: Optional[str] = None


@dataclass(frozen=True)
class Stack:
    children: Tuple["OpenUINode", ...]


OpenUINode = Union[
    Stack,
    Card,
    MetricRow,
    Metric,
    Table,
    BarChart,
    Bar,
    Callout,
    Badge,
    BadgeRow,
    ListNode,
]


@dataclass(frozen=True)
class OpenUIDocument:
    root: OpenUINode
    node_count: int
    partial: bool = False


# ---------------------------------------------------------------------------
# Fence splitter
# ---------------------------------------------------------------------------


def _is_closing_fence(line: str, fence_char: str, fence_len: int) -> bool:
    stripped = line.rstrip("\r\n")
    idx = 0
    while idx < len(stripped) and idx < 3 and stripped[idx] == " ":
        idx += 1
    run = 0
    while idx + run < len(stripped) and stripped[idx + run] == fence_char:
        run += 1
    if run < fence_len:
        return False
    return stripped[idx + run :].strip(" \t") == ""


def split_openui_segments(text: str) -> List[Segment]:
    """Split mixed Markdown and fenced ```` ```openui ```` blocks in order.

    Handles unclosed trailing streaming fences cleanly (``closed=False``) and
    ignores ```` ```openui ```` lines nested inside unrelated Markdown code
    fences (for example ```` ```markdown ```` or ```` ```python ````).
    """
    if not text:
        return []

    segments: List[Segment] = []
    md_lines: List[str] = []
    mode = "markdown"  # "markdown" | "other_fence" | "openui_fence"
    fence_char = ""
    fence_len = 0
    openui_raw_lines: List[str] = []
    openui_body_lines: List[str] = []

    def flush_markdown() -> None:
        if md_lines:
            chunk = "".join(md_lines)
            segments.append(Segment(kind="markdown", text=chunk, closed=True, raw=chunk))
            md_lines.clear()

    for line in text.splitlines(keepends=True):
        if mode == "markdown":
            match = _FENCE_OPEN_RE.match(line)
            if match:
                marker = match.group(1)
                info = match.group(2).strip()
                char = marker[0]
                # Backtick info strings cannot contain backticks per CommonMark.
                if char == "`" and "`" in info:
                    md_lines.append(line)
                    continue
                info_token = info.split(None, 1)[0].lower() if info else ""
                if char == "`" and info_token in ("openui", "openui-lang"):
                    flush_markdown()
                    mode = "openui_fence"
                    fence_char = char
                    fence_len = len(marker)
                    openui_raw_lines = [line]
                    openui_body_lines = []
                    continue
                mode = "other_fence"
                fence_char = char
                fence_len = len(marker)
                md_lines.append(line)
                continue
            md_lines.append(line)
        elif mode == "other_fence":
            md_lines.append(line)
            if _is_closing_fence(line, fence_char, fence_len):
                mode = "markdown"
        else:  # openui_fence
            openui_raw_lines.append(line)
            if _is_closing_fence(line, fence_char, fence_len):
                body = "".join(openui_body_lines)
                if body.endswith("\r\n"):
                    body = body[:-2]
                elif body.endswith("\n"):
                    body = body[:-1]
                raw = "".join(openui_raw_lines)
                segments.append(Segment(kind="openui", text=body, closed=True, raw=raw))
                openui_raw_lines = []
                openui_body_lines = []
                mode = "markdown"
            else:
                openui_body_lines.append(line)

    if mode == "openui_fence":
        body = "".join(openui_body_lines)
        raw = "".join(openui_raw_lines)
        segments.append(Segment(kind="openui", text=body, closed=False, raw=raw))
    else:
        flush_markdown()

    return segments


# ---------------------------------------------------------------------------
# Lexer & recursive-descent parser (pure stdlib)
# ---------------------------------------------------------------------------


class _ParseSyntaxError(Exception):
    """Hard syntax or semantic error: fail closed immediately."""


class _IncompleteEOF(Exception):
    """Unexpected end of input while parsing a trailing statement."""


@dataclass(frozen=True)
class _Token:
    kind: str  # IDENT, STRING, NUMBER, LPAREN, RPAREN, LBRACKET, RBRACKET, COMMA, EQUALS, NEWLINE, EOF
    value: Any


@dataclass(frozen=True)
class _CallExpr:
    name: str
    pos_args: Tuple[Any, ...]
    kw_args: Tuple[Tuple[str, Any], ...]


@dataclass(frozen=True)
class _RefExpr:
    name: str


@dataclass(frozen=True)
class _NullExpr:
    pass


class _Lexer:
    """Streaming-aware tokenizer for OpenUI-Lang Subset v1."""

    def __init__(self, source: str) -> None:
        self.src = source
        self.n = len(source)
        self.pos = 0

    def next_token(self) -> _Token:
        src = self.src
        n = self.n
        while self.pos < n:
            ch = src[self.pos]
            if ch in (" ", "\t", "\r"):
                self.pos += 1
                continue
            if ch in ("\n", ";"):
                self.pos += 1
                return _Token("NEWLINE", ch)
            if ch == "#":
                self._skip_comment()
                continue
            if ch == "/":
                if self.pos + 1 < n and src[self.pos + 1] == "/":
                    self._skip_comment()
                    continue
                if self.pos + 1 == n:
                    raise _IncompleteEOF("trailing slash")
                raise _ParseSyntaxError("unexpected '/'")
            if ch == "(":
                self.pos += 1
                return _Token("LPAREN", "(")
            if ch == ")":
                self.pos += 1
                return _Token("RPAREN", ")")
            if ch == "[":
                self.pos += 1
                return _Token("LBRACKET", "[")
            if ch == "]":
                self.pos += 1
                return _Token("RBRACKET", "]")
            if ch == ",":
                self.pos += 1
                return _Token("COMMA", ",")
            if ch == "=":
                self.pos += 1
                return _Token("EQUALS", "=")
            if ch in ('"', "'"):
                return self._read_string(ch)
            if ch == "-" or ("0" <= ch <= "9"):
                return self._read_number()
            if ch == "_" or ("A" <= ch <= "Z") or ("a" <= ch <= "z"):
                return self._read_ident()
            raise _ParseSyntaxError(f"unexpected character {ch!r}")
        return _Token("EOF", None)

    def _skip_comment(self) -> None:
        while self.pos < self.n and self.src[self.pos] != "\n":
            self.pos += 1

    def _read_string(self, quote: str = '"') -> _Token:
        src = self.src
        n = self.n
        self.pos += 1  # consume opening quote
        chars: List[str] = []
        while self.pos < n:
            ch = src[self.pos]
            if ch == quote:
                self.pos += 1
                return _Token("STRING", "".join(chars))
            if ch == "\n" or ch == "\r":
                raise _ParseSyntaxError("unterminated string on line")
            if ch == "\\":
                self.pos += 1
                if self.pos >= n:
                    raise _IncompleteEOF("unterminated escape")
                esc = src[self.pos]
                self.pos += 1
                if esc == '"':
                    chars.append('"')
                elif esc == "'":
                    chars.append("'")
                elif esc == "\\":
                    chars.append("\\")
                elif esc == "/":
                    chars.append("/")
                elif esc == "n":
                    chars.append("\n")
                elif esc == "r":
                    chars.append("\r")
                elif esc == "t":
                    chars.append("\t")
                elif esc == "b":
                    chars.append("\b")
                elif esc == "f":
                    chars.append("\f")
                elif esc == "u":
                    if self.pos + 4 > n:
                        raise _IncompleteEOF("incomplete unicode escape")
                    hex_part = src[self.pos : self.pos + 4]
                    if not all(c in "0123456789abcdefABCDEF" for c in hex_part):
                        raise _ParseSyntaxError("invalid unicode escape")
                    code = int(hex_part, 16)
                    if 0xD800 <= code <= 0xDFFF:
                        raise _ParseSyntaxError("lone surrogate escape")
                    chars.append(chr(code))
                    self.pos += 4
                else:
                    raise _ParseSyntaxError(f"invalid escape \\{esc}")
            else:
                chars.append(ch)
                self.pos += 1
        raise _IncompleteEOF("unterminated string")

    def _read_number(self) -> _Token:
        src = self.src
        n = self.n
        start = self.pos
        if src[self.pos] == "-":
            self.pos += 1
            if self.pos >= n:
                raise _IncompleteEOF("incomplete negative number")
            if not ("0" <= src[self.pos] <= "9"):
                raise _ParseSyntaxError("expected digit after '-'")
        while self.pos < n and "0" <= src[self.pos] <= "9":
            self.pos += 1
        is_float = False
        if self.pos < n and src[self.pos] == ".":
            is_float = True
            self.pos += 1
            if self.pos >= n:
                raise _IncompleteEOF("incomplete decimal number")
            if not ("0" <= src[self.pos] <= "9"):
                raise _ParseSyntaxError("expected digit after '.'")
            while self.pos < n and "0" <= src[self.pos] <= "9":
                self.pos += 1
        if self.pos < n and src[self.pos] in ("e", "E"):
            is_float = True
            self.pos += 1
            if self.pos < n and src[self.pos] in ("+", "-"):
                self.pos += 1
            if self.pos >= n:
                raise _IncompleteEOF("incomplete exponent")
            if not ("0" <= src[self.pos] <= "9"):
                raise _ParseSyntaxError("expected digit in exponent")
            while self.pos < n and "0" <= src[self.pos] <= "9":
                self.pos += 1
        if self.pos < n and (
            src[self.pos] == "_"
            or ("A" <= src[self.pos] <= "Z")
            or ("a" <= src[self.pos] <= "z")
        ):
            raise _ParseSyntaxError("unexpected identifier suffix on number")
        lexeme = src[start : self.pos]
        try:
            value: Union[int, float] = float(lexeme) if is_float else int(lexeme)
        except ValueError as error:
            raise _ParseSyntaxError("invalid number") from error
        if not math.isfinite(float(value)):
            raise _ParseSyntaxError("non-finite number")
        return _Token("NUMBER", value)

    def _read_ident(self) -> _Token:
        src = self.src
        n = self.n
        start = self.pos
        self.pos += 1
        while self.pos < n:
            ch = src[self.pos]
            if (
                ch == "_"
                or ("A" <= ch <= "Z")
                or ("a" <= ch <= "z")
                or ("0" <= ch <= "9")
            ):
                self.pos += 1
            else:
                break
        return _Token("IDENT", src[start : self.pos])


class _Parser:
    """Statement-by-statement recursive-descent parser for OpenUI-Lang Subset v1."""

    def __init__(self, source: str) -> None:
        self._lexer = _Lexer(source)
        self._buf: List[_Token] = []
        self.call_count = 0

    def _peek(self, offset: int = 0) -> _Token:
        while len(self._buf) <= offset:
            self._buf.append(self._lexer.next_token())
        return self._buf[offset]

    def _advance(self) -> _Token:
        tok = self._peek(0)
        self._buf.pop(0)
        return tok

    def _skip_newlines(self) -> None:
        while self._peek().kind == "NEWLINE":
            self._advance()

    def parse_statements(
        self, *, streaming: bool
    ) -> Tuple[Dict[str, Any], List[Tuple[Optional[str], Any]], bool]:
        bindings: Dict[str, Any] = {}
        ordered: List[Tuple[Optional[str], Any]] = []
        partial = False

        while True:
            try:
                self._skip_newlines()
                tok = self._peek()
                if tok.kind == "EOF":
                    break
                name, expr = self._parse_statement()
            except _IncompleteEOF:
                if streaming:
                    partial = True
                    break
                raise
            if name is not None:
                bindings[name] = expr
            ordered.append((name, expr))

        return bindings, ordered, partial

    def _parse_statement(self) -> Tuple[Optional[str], Any]:
        tok = self._peek()
        if tok.kind != "IDENT":
            raise _ParseSyntaxError(f"expected identifier at statement start, got {tok.kind}")
        nxt = self._peek(1)
        if nxt.kind == "EOF":
            raise _IncompleteEOF("incomplete statement after identifier")
        if nxt.kind == "EQUALS":
            name = self._advance().value
            self._advance()  # '='
            self._skip_newlines()
            if self._peek().kind == "EOF":
                raise _IncompleteEOF("missing expression after '='")
            expr = self._parse_expr(depth=0)
            end = self._peek()
            if end.kind not in ("NEWLINE", "EOF"):
                raise _ParseSyntaxError(f"unexpected trailing token {end.kind}")
            if end.kind == "NEWLINE":
                self._advance()
            return name, expr
        if nxt.kind == "LPAREN":
            expr = self._parse_call(depth=0)
            end = self._peek()
            if end.kind not in ("NEWLINE", "EOF"):
                raise _ParseSyntaxError(f"unexpected trailing token {end.kind}")
            if end.kind == "NEWLINE":
                self._advance()
            return None, expr
        raise _ParseSyntaxError(f"expected '=' or '(' after {tok.value!r}")

    def _parse_expr(self, *, depth: int) -> Any:
        if depth > 32:
            raise _ParseSyntaxError("expression nesting limit exceeded")
        tok = self._peek()
        if tok.kind == "EOF":
            raise _IncompleteEOF("unexpected EOF in expression")
        if tok.kind == "STRING":
            self._advance()
            return tok.value
        if tok.kind == "NUMBER":
            self._advance()
            return tok.value
        if tok.kind == "LBRACKET":
            return self._parse_list(depth=depth + 1)
        if tok.kind == "IDENT":
            nxt = self._peek(1)
            if nxt.kind == "LPAREN":
                return self._parse_call(depth=depth + 1)
            ident = self._advance().value
            if ident in ("null", "None"):
                return _NullExpr()
            if ident in ("true", "True"):
                return "true"
            if ident in ("false", "False"):
                return "false"
            return _RefExpr(ident)
        raise _ParseSyntaxError(f"unexpected token {tok.kind} in expression")

    def _parse_list(self, *, depth: int) -> List[Any]:
        self._advance()  # '['
        items: List[Any] = []
        self._skip_newlines()
        if self._peek().kind == "EOF":
            raise _IncompleteEOF("unclosed '['")
        if self._peek().kind == "RBRACKET":
            self._advance()
            return items
        while True:
            self._skip_newlines()
            if self._peek().kind == "EOF":
                raise _IncompleteEOF("unclosed '['")
            items.append(self._parse_expr(depth=depth))
            self._skip_newlines()
            sep = self._peek()
            if sep.kind == "EOF":
                raise _IncompleteEOF("unclosed '['")
            if sep.kind == "COMMA":
                self._advance()
                self._skip_newlines()
                if self._peek().kind == "EOF":
                    raise _IncompleteEOF("unclosed '[' after comma")
                if self._peek().kind == "RBRACKET":
                    self._advance()
                    return items
                continue
            if sep.kind == "RBRACKET":
                self._advance()
                return items
            raise _ParseSyntaxError(f"expected ',' or ']' in list, got {sep.kind}")

    def _parse_call(self, *, depth: int) -> _CallExpr:
        name_tok = self._advance()
        name = name_tok.value
        if name not in KNOWN_COMPONENTS:
            raise _ParseSyntaxError(f"unknown component {name!r}")
        self.call_count += 1
        if self.call_count > MAX_AST_NODES:
            raise _ParseSyntaxError("AST node limit exceeded")
        self._advance()  # '('
        pos_args: List[Any] = []
        kw_args: List[Tuple[str, Any]] = []
        seen_kw: set[str] = set()
        self._skip_newlines()
        if self._peek().kind == "EOF":
            raise _IncompleteEOF("unclosed '('")
        if self._peek().kind == "RPAREN":
            self._advance()
            return _CallExpr(name=name, pos_args=(), kw_args=())
        while True:
            self._skip_newlines()
            tok = self._peek()
            if tok.kind == "EOF":
                raise _IncompleteEOF("unclosed '('")
            if tok.kind == "IDENT" and self._peek(1).kind == "EQUALS":
                key = self._advance().value
                self._advance()  # '='
                if key in seen_kw:
                    raise _ParseSyntaxError(f"duplicate keyword argument {key!r}")
                seen_kw.add(key)
                self._skip_newlines()
                val = self._parse_expr(depth=depth + 1)
                kw_args.append((key, val))
            else:
                if kw_args:
                    raise _ParseSyntaxError("positional argument after keyword argument")
                pos_args.append(self._parse_expr(depth=depth + 1))
            self._skip_newlines()
            sep = self._peek()
            if sep.kind == "EOF":
                raise _IncompleteEOF("unclosed '('")
            if sep.kind == "COMMA":
                self._advance()
                self._skip_newlines()
                if self._peek().kind == "EOF":
                    raise _IncompleteEOF("unclosed '(' after comma")
                if self._peek().kind == "RPAREN":
                    self._advance()
                    return _CallExpr(
                        name=name,
                        pos_args=tuple(pos_args),
                        kw_args=tuple(kw_args),
                    )
                continue
            if sep.kind == "RPAREN":
                self._advance()
                return _CallExpr(
                    name=name,
                    pos_args=tuple(pos_args),
                    kw_args=tuple(kw_args),
                )
            raise _ParseSyntaxError(f"expected ',' or ')' in call, got {sep.kind}")


# ---------------------------------------------------------------------------
# Typed AST resolver (cycle-safe, depth-bounded, node-bounded)
# ---------------------------------------------------------------------------


def _format_number(value: Union[int, float]) -> str:
    if isinstance(value, bool):
        raise _ParseSyntaxError("boolean is not a valid number")
    if isinstance(value, int):
        return str(value)
    if not math.isfinite(value):
        raise _ParseSyntaxError("non-finite number")
    if value == 0.0:
        return "0"
    if abs(value - round(value)) < 1e-9 and abs(value) < 1e15:
        return str(int(round(value)))
    return f"{value:.4f}".rstrip("0").rstrip(".")


def _as_text(value: Any, *, allow_number: bool = False) -> str:
    if isinstance(value, str):
        return value
    if allow_number and isinstance(value, (int, float)) and not isinstance(value, bool):
        return _format_number(value)
    raise _ParseSyntaxError("expected string")


def _as_optional_text(value: Any, *, allow_number: bool = False) -> Optional[str]:
    if value is None or isinstance(value, _NullExpr):
        return None
    return _as_text(value, allow_number=allow_number)


def _as_number(value: Any) -> float:
    if isinstance(value, (int, float)) and not isinstance(value, bool):
        num = float(value)
        if math.isfinite(num):
            return num
    if isinstance(value, str):
        raw = value.strip()
        if raw:
            try:
                num = float(raw)
            except ValueError:
                pass
            else:
                if math.isfinite(num):
                    return num
    raise _ParseSyntaxError("expected finite number")


_TONE_ALIASES: Dict[str, str] = {
    "err": "error",
    "danger": "error",
    "fail": "error",
    "warning": "warn",
    "caution": "warn",
    "success": "ok",
    "good": "ok",
    "neutral": "default",
}


def _as_tone(value: Any) -> str:
    if value is None or isinstance(value, _NullExpr):
        return "default"
    if not isinstance(value, str):
        raise _ParseSyntaxError("tone must be a string")
    normalized = value.strip().lower()
    normalized = _TONE_ALIASES.get(normalized, normalized)
    return normalized if normalized in VALID_TONES else "default"


def _bind_args(
    call: _CallExpr,
    spec: Sequence[Tuple[str, bool]],
    *,
    aliases: Optional[Dict[str, str]] = None,
) -> Dict[str, Any]:
    if len(call.pos_args) > len(spec):
        raise _ParseSyntaxError(f"{call.name} received too many positional arguments")
    bound: Dict[str, Any] = {}
    valid_names = {param for param, _ in spec}
    for index, raw_val in enumerate(call.pos_args):
        bound[spec[index][0]] = raw_val
    for raw_key, raw_val in call.kw_args:
        key = (aliases or {}).get(raw_key, raw_key)
        if key not in valid_names:
            raise _ParseSyntaxError(f"{call.name} got unexpected keyword {raw_key!r}")
        if key in bound:
            raise _ParseSyntaxError(f"{call.name} got duplicate argument {key!r}")
        bound[key] = raw_val
    for param, required in spec:
        if required and param not in bound:
            raise _ParseSyntaxError(f"{call.name} missing required argument {param!r}")
    return bound


class _Resolver:
    def __init__(self, bindings: Dict[str, Any], *, streaming: bool) -> None:
        self.bindings = bindings
        self.streaming = streaming
        self.node_count = 0
        self.skipped_forward = False

    def _bump_nodes(self) -> None:
        self.node_count += 1
        if self.node_count > MAX_AST_NODES:
            raise _ParseSyntaxError("resolved node limit exceeded")

    def resolve_value(self, expr: Any, visiting: FrozenSet[str], depth: int) -> Any:
        if isinstance(expr, _RefExpr):
            if expr.name in visiting:
                raise _ParseSyntaxError(f"cycle detected at {expr.name!r}")
            if expr.name not in self.bindings:
                raise _ParseSyntaxError(f"unresolved identifier {expr.name!r}")
            return self.resolve_value(
                self.bindings[expr.name], visiting | {expr.name}, depth
            )
        if isinstance(expr, _NullExpr):
            return None
        if isinstance(expr, _CallExpr):
            return self.resolve_node(expr, visiting, depth)
        if isinstance(expr, list):
            return [self.resolve_value(item, visiting, depth) for item in expr]
        return expr

    def _resolve_raw_list(
        self, expr: Any, visiting: FrozenSet[str], depth: int
    ) -> Tuple[List[Any], FrozenSet[str]]:
        """Unwrap a list expression or reference to a list expression."""
        cur = expr
        cur_visiting = visiting
        while isinstance(cur, _RefExpr):
            if cur.name in cur_visiting:
                raise _ParseSyntaxError(f"cycle detected at {cur.name!r}")
            if cur.name not in self.bindings:
                raise _ParseSyntaxError(f"unresolved identifier {cur.name!r}")
            cur_visiting = cur_visiting | {cur.name}
            cur = self.bindings[cur.name]
        if not isinstance(cur, list):
            raise _ParseSyntaxError("expected list")
        return cur, cur_visiting

    def _resolve_child_nodes(
        self,
        expr: Any,
        visiting: FrozenSet[str],
        depth: int,
        *,
        expected_type: Optional[type] = None,
        coerce_badge_str: bool = False,
    ) -> Tuple[Any, ...]:
        raw_items, list_visiting = self._resolve_raw_list(expr, visiting, depth)
        resolved: List[Any] = []
        for item in raw_items:
            if (
                isinstance(item, _RefExpr)
                and item.name not in self.bindings
                and self.streaming
            ):
                # Forward reference not yet streamed from model.
                self.skipped_forward = True
                continue
            if coerce_badge_str and isinstance(item, str):
                self._bump_nodes()
                if depth > MAX_DEPTH:
                    raise _ParseSyntaxError("max depth exceeded")
                resolved.append(Badge(text=item, tone="default"))
                continue
            child = self.resolve_node(item, list_visiting, depth)
            if expected_type is not None and not isinstance(child, expected_type):
                raise _ParseSyntaxError(
                    f"expected {expected_type.__name__}, got {type(child).__name__}"
                )
            resolved.append(child)
        return tuple(resolved)

    def resolve_node(
        self, expr: Any, visiting: FrozenSet[str], depth: int
    ) -> OpenUINode:
        if isinstance(expr, _RefExpr):
            if expr.name in visiting:
                raise _ParseSyntaxError(f"cycle detected at {expr.name!r}")
            if expr.name not in self.bindings:
                raise _ParseSyntaxError(f"unresolved identifier {expr.name!r}")
            return self.resolve_node(
                self.bindings[expr.name], visiting | {expr.name}, depth
            )
        if not isinstance(expr, _CallExpr):
            raise _ParseSyntaxError("expected component expression")
        if depth > MAX_DEPTH:
            raise _ParseSyntaxError("max nesting depth exceeded")
        self._bump_nodes()
        name = expr.name

        if name == "Stack":
            if len(expr.pos_args) > 1 and not expr.kw_args:
                raw_children: Any = list(expr.pos_args)
            else:
                args = _bind_args(expr, (("children", True),), aliases={"items": "children"})
                raw_children = args["children"]
            children = self._resolve_child_nodes(raw_children, visiting, depth + 1)
            if not children:
                raise _ParseSyntaxError("Stack requires at least one child")
            return Stack(children=children)

        if name == "Card":
            args = _bind_args(
                expr,
                (("title", True), ("children", True), ("subtitle", False)),
                aliases={"items": "children"},
            )
            title = _as_text(self.resolve_value(args["title"], visiting, depth + 1))
            subtitle = _as_optional_text(
                self.resolve_value(args.get("subtitle"), visiting, depth + 1)
                if "subtitle" in args
                else None
            )
            children = self._resolve_child_nodes(args["children"], visiting, depth + 1)
            if not children:
                raise _ParseSyntaxError("Card requires at least one child")
            return Card(title=title, children=children, subtitle=subtitle)

        if name == "MetricRow":
            if len(expr.pos_args) > 1 and not expr.kw_args:
                raw_items: Any = list(expr.pos_args)
            else:
                args = _bind_args(expr, (("items", True),), aliases={"children": "items"})
                raw_items = args["items"]
            items = self._resolve_child_nodes(
                raw_items, visiting, depth + 1, expected_type=Metric
            )
            if not items:
                raise _ParseSyntaxError("MetricRow requires at least one Metric")
            return MetricRow(items=items)

        if name == "Metric":
            args = _bind_args(
                expr,
                (
                    ("label", True),
                    ("value", True),
                    ("delta", False),
                    ("tone", False),
                ),
            )
            label = _as_text(self.resolve_value(args["label"], visiting, depth + 1))
            value = _as_text(
                self.resolve_value(args["value"], visiting, depth + 1),
                allow_number=True,
            )
            delta = (
                _as_optional_text(
                    self.resolve_value(args["delta"], visiting, depth + 1),
                    allow_number=True,
                )
                if "delta" in args
                else None
            )
            tone = (
                _as_tone(self.resolve_value(args["tone"], visiting, depth + 1))
                if "tone" in args
                else "default"
            )
            return Metric(label=label, value=value, delta=delta, tone=tone)

        if name == "Table":
            args = _bind_args(
                expr,
                (("columns", True), ("rows", True)),
                aliases={"headers": "columns"},
            )
            raw_cols = self.resolve_value(args["columns"], visiting, depth + 1)
            if not isinstance(raw_cols, list) or not raw_cols:
                raise _ParseSyntaxError("Table columns must be a non-empty list")
            columns = tuple(_as_text(col, allow_number=True) for col in raw_cols)
            raw_rows = self.resolve_value(args["rows"], visiting, depth + 1)
            if not isinstance(raw_rows, list):
                raise _ParseSyntaxError("Table rows must be a list")
            rows: List[Tuple[str, ...]] = []
            col_count = len(columns)
            for raw_row in raw_rows:
                if not isinstance(raw_row, list):
                    raise _ParseSyntaxError("Table row must be a list")
                cells = [_as_text(cell, allow_number=True) for cell in raw_row[:col_count]]
                while len(cells) < col_count:
                    cells.append("")
                rows.append(tuple(cells))
            return Table(columns=columns, rows=tuple(rows))

        if name == "BarChart":
            args = _bind_args(
                expr,
                (("title", True), ("items", True)),
                aliases={"bars": "items", "children": "items"},
            )
            title = _as_text(self.resolve_value(args["title"], visiting, depth + 1))
            items = self._resolve_child_nodes(
                args["items"], visiting, depth + 1, expected_type=Bar
            )
            if not items:
                raise _ParseSyntaxError("BarChart requires at least one Bar")
            return BarChart(title=title, items=items)

        if name == "Bar":
            args = _bind_args(
                expr,
                (
                    ("label", True),
                    ("value", True),
                    ("max", False),
                    ("unit", False),
                    ("tone", False),
                ),
                aliases={"max_value": "max"},
            )
            label = _as_text(self.resolve_value(args["label"], visiting, depth + 1))
            value = _as_number(self.resolve_value(args["value"], visiting, depth + 1))
            max_value: Optional[float] = None
            if "max" in args:
                raw_max = self.resolve_value(args["max"], visiting, depth + 1)
                if raw_max is not None:
                    max_num = _as_number(raw_max)
                    if max_num <= 0:
                        raise _ParseSyntaxError("Bar max must be > 0")
                    max_value = max_num
            unit = (
                _as_optional_text(
                    self.resolve_value(args["unit"], visiting, depth + 1)
                )
                if "unit" in args
                else None
            )
            tone = (
                _as_tone(self.resolve_value(args["tone"], visiting, depth + 1))
                if "tone" in args
                else "default"
            )
            return Bar(
                label=label, value=value, max_value=max_value, unit=unit, tone=tone
            )

        if name == "Callout":
            args = _bind_args(
                expr,
                (("title", True), ("text", True), ("tone", False)),
                aliases={"body": "text", "message": "text"},
            )
            title = _as_text(self.resolve_value(args["title"], visiting, depth + 1))
            text = _as_text(self.resolve_value(args["text"], visiting, depth + 1))
            tone = (
                _as_tone(self.resolve_value(args["tone"], visiting, depth + 1))
                if "tone" in args
                else "default"
            )
            return Callout(title=title, text=text, tone=tone)

        if name == "Badge":
            args = _bind_args(
                expr,
                (("text", True), ("tone", False)),
                aliases={"label": "text"},
            )
            text = _as_text(
                self.resolve_value(args["text"], visiting, depth + 1),
                allow_number=True,
            )
            tone = (
                _as_tone(self.resolve_value(args["tone"], visiting, depth + 1))
                if "tone" in args
                else "default"
            )
            return Badge(text=text, tone=tone)

        if name == "BadgeRow":
            if len(expr.pos_args) > 1 and not expr.kw_args:
                raw_badges: Any = list(expr.pos_args)
            else:
                args = _bind_args(expr, (("items", True),), aliases={"children": "items"})
                raw_badges = args["items"]
            items = self._resolve_child_nodes(
                raw_badges,
                visiting,
                depth + 1,
                expected_type=Badge,
                coerce_badge_str=True,
            )
            if not items:
                raise _ParseSyntaxError("BadgeRow requires at least one Badge")
            return BadgeRow(items=items)

        if name == "List":
            args = _bind_args(expr, (("items", True),), aliases={"children": "items"})
            raw_items = self.resolve_value(args["items"], visiting, depth + 1)
            if not isinstance(raw_items, list) or not raw_items:
                raise _ParseSyntaxError("List items must be a non-empty list")
            items = tuple(_as_text(item, allow_number=True) for item in raw_items)
            return ListNode(items=items)

        raise _ParseSyntaxError(f"unknown component {name!r}")


def parse_openui_block(
    block: str, *, streaming: bool = False
) -> Optional[OpenUIDocument]:
    """Parse an OpenUI-Lang Subset v1 block into an ``OpenUIDocument``.

    Returns ``None`` on any syntax error, unknown component, unresolved
    identifier (when ``streaming=False``), cyclic reference, or safety bound
    violation (>16 KiB, >64 AST nodes, depth >6).

    When ``streaming=True``, tolerates a trailing incomplete statement and
    not-yet-emitted forward references inside container lists so partial
    blocks render progressively without flickering or leaking errors.
    """
    if not isinstance(block, str):
        return None
    if not block.strip():
        return None
    if len(block.encode("utf-8")) > MAX_BLOCK_BYTES:
        return None

    try:
        parser = _Parser(block)
        bindings, ordered, partial = parser.parse_statements(streaming=streaming)
        if streaming and ordered and not block.endswith(("\n", "\r")):
            last_name, last_expr = ordered[-1]
            if isinstance(last_expr, _RefExpr) and last_expr.name not in bindings:
                ordered.pop()
                if last_name is not None:
                    bindings.pop(last_name, None)
                    for prev_name, prev_expr in ordered:
                        if prev_name == last_name:
                            bindings[prev_name] = prev_expr
                partial = True
        if not ordered:
            return None

        root_expr: Any = None
        root_visiting: FrozenSet[str] = frozenset()
        if "root" in bindings:
            root_expr = bindings["root"]
            root_visiting = frozenset({"root"})
        else:
            # Fallback root: last top-level component binding or bare call.
            for stmt_name, stmt_expr in reversed(ordered):
                if isinstance(stmt_expr, (_CallExpr, _RefExpr)):
                    root_expr = stmt_expr
                    root_visiting = (
                        frozenset({stmt_name}) if stmt_name is not None else frozenset()
                    )
                    break
        if root_expr is None:
            return None

        resolver = _Resolver(bindings, streaming=streaming)
        root_node = resolver.resolve_node(root_expr, root_visiting, depth=1)
        return OpenUIDocument(
            root=root_node,
            node_count=resolver.node_count,
            partial=partial or resolver.skipped_forward,
        )
    except (_ParseSyntaxError, _IncompleteEOF, RecursionError):
        return None


# ---------------------------------------------------------------------------
# Terminal width, sanitization, ANSI styling & wrapping helpers
# ---------------------------------------------------------------------------


def _clean_inline(text: str) -> str:
    """Strip terminal control characters and collapse whitespace to one line."""
    sanitized = _CONTROL_CHARS_RE.sub("", str(text))
    return " ".join(sanitized.replace("\r", " ").replace("\n", " ").replace("\t", " ").split())


def _clean_multiline(text: str) -> str:
    """Strip terminal control characters while preserving intentional newlines."""
    sanitized = _CONTROL_CHARS_RE.sub("", str(text))
    return sanitized.replace("\r\n", "\n").replace("\r", "\n").replace("\t", "  ")


def _strip_ansi(text: str) -> str:
    return _ANSI_ESCAPE_RE.sub("", text)


def _char_cells(ch: str) -> int:
    if category(ch) in {"Cf", "Mn", "Me"}:
        return 0
    return 2 if east_asian_width(ch) in {"F", "W"} else 1


def _display_width(text: str) -> int:
    plain = _strip_ansi(text)
    return sum(_char_cells(ch) for ch in plain)


def _take_cells(text: str, max_cells: int) -> str:
    if max_cells <= 0:
        return ""
    used = 0
    end = 0
    for ch in text:
        w = _char_cells(ch)
        if used + w > max_cells:
            break
        used += w
        end += 1
    return text[:end]


def _clip_cells(text: str, width: int) -> str:
    if width <= 0:
        return ""
    if _display_width(text) <= width:
        return text
    if width == 1:
        return "…"
    return _take_cells(text, width - 1).rstrip() + "…"


def _pad_right(styled_text: str, width: int) -> str:
    pad = max(0, width - _display_width(styled_text))
    return styled_text + (" " * pad)


def _pad_left(styled_text: str, width: int) -> str:
    pad = max(0, width - _display_width(styled_text))
    return (" " * pad) + styled_text


def _wrap_text(text: str, width: int) -> List[str]:
    """Word-wrap plain text so every line fits within ``width`` terminal cells."""
    limit = max(1, width)
    out: List[str] = []
    paragraphs = _clean_multiline(text).split("\n")
    for para in paragraphs:
        words = para.strip().split()
        if not words:
            out.append("")
            continue
        current = ""
        current_w = 0
        for word in words:
            word_w = _display_width(word)
            if current and current_w + 1 + word_w <= limit:
                current = f"{current} {word}"
                current_w += 1 + word_w
                continue
            if current:
                out.append(current)
                current = ""
                current_w = 0
            while _display_width(word) > limit:
                chunk = _take_cells(word, limit)
                if not chunk:
                    chunk = word[:1]
                out.append(chunk)
                word = word[len(chunk) :]
            current = word
            current_w = _display_width(word)
        if current:
            out.append(current)
    return out or [""]


def _ansi(text: str, *codes: str, color: bool) -> str:
    if not color or not text:
        return text
    active = [code for code in codes if code]
    if not active:
        return text
    return f"\033[{';'.join(active)}m{text}\033[0m"


def _tone_code(tone: str) -> str:
    return _TONE_ANSI_256.get(tone, "")


def _is_numeric_cell(text: str) -> bool:
    stripped = text.strip()
    return bool(stripped and _NUMERIC_CELL_RE.match(stripped))


# ---------------------------------------------------------------------------
# Terminal widget renderer
# ---------------------------------------------------------------------------


def _render_badge_token(badge: Badge, max_width: int, *, color: bool) -> Tuple[str, int]:
    if max_width < 6:
        raw = _clip_cells(_clean_inline(badge.text), max(1, max_width))
    else:
        inner_limit = max(1, max_width - 4)
        label = _clip_cells(_clean_inline(badge.text), inner_limit)
        raw = f"[ {label} ]"
    visible_w = _display_width(raw)
    tone_fg = _tone_code(badge.tone) or _TONE_ANSI_256["info"]
    styled = _ansi(raw, "1", tone_fg, color=color)
    return styled, visible_w


def _render_badge_row(badges: Sequence[Badge], width: int, *, color: bool) -> List[str]:
    lines: List[str] = []
    current_parts: List[str] = []
    current_w = 0
    gap = "  "
    gap_w = 2
    for badge in badges:
        styled, token_w = _render_badge_token(badge, width, color=color)
        if current_parts and current_w + gap_w + token_w > width:
            lines.append(gap.join(current_parts))
            current_parts = [styled]
            current_w = token_w
        else:
            if current_parts:
                current_w += gap_w
            current_parts.append(styled)
            current_w += token_w
    if current_parts:
        lines.append(gap.join(current_parts))
    return lines or [""]


def _render_metric_tile(
    metric: Metric,
    tile_w: int,
    *,
    show_delta_row: bool,
    color: bool,
) -> List[str]:
    if tile_w < 8:
        compact = _clip_cells(
            f"{_clean_inline(metric.label)}: {_clean_inline(metric.value)}",
            max(1, tile_w),
        )
        return [_ansi(compact, "1", _tone_code(metric.tone), color=color)]
    inner_w = tile_w - 4
    tone_fg = _tone_code(metric.tone)
    border_codes = (tone_fg,) if tone_fg else ("2",)
    top = _ansi("╭" + ("─" * (tile_w - 2)) + "╮", *border_codes, color=color)
    bot = _ansi("╰" + ("─" * (tile_w - 2)) + "╯", *border_codes, color=color)
    left = _ansi("│", *border_codes, color=color) + " "
    right = " " + _ansi("│", *border_codes, color=color)

    label_text = _clip_cells(_clean_inline(metric.label), inner_w)
    value_text = _clip_cells(_clean_inline(metric.value), inner_w)
    label_styled = _ansi(label_text, "2", color=color)
    value_styled = _ansi(value_text, "1", tone_fg, color=color)

    rows = [
        top,
        left + _pad_right(label_styled, inner_w) + right,
        left + _pad_right(value_styled, inner_w) + right,
    ]
    if show_delta_row:
        delta_raw = _clean_inline(metric.delta) if metric.delta else ""
        delta_text = _clip_cells(delta_raw, inner_w)
        delta_styled = (
            _ansi(delta_text, tone_fg or "2", color=color) if delta_text else ""
        )
        rows.append(left + _pad_right(delta_styled, inner_w) + right)
    rows.append(bot)
    return rows


def _render_metric_row(
    items: Sequence[Metric], width: int, *, color: bool
) -> List[str]:
    if not items:
        return []
    min_tile_w = 18
    gap = 1
    max_cols = max(1, (width + gap) // (min_tile_w + gap))
    cols = min(len(items), max_cols)
    out: List[str] = []

    for row_start in range(0, len(items), cols):
        row_items = items[row_start : row_start + cols]
        count = len(row_items)
        # Distribute tile widths cleanly so every row fits within width.
        usable = width - gap * (count - 1)
        base_w = usable // count
        extra = usable % count
        show_delta = any(bool(item.delta) for item in row_items)
        rendered_tiles: List[List[str]] = []
        for idx, item in enumerate(row_items):
            tw = base_w + (1 if idx < extra else 0)
            rendered_tiles.append(
                _render_metric_tile(
                    item, tw, show_delta_row=show_delta, color=color
                )
            )
        if out:
            out.append("")
        tile_h = len(rendered_tiles[0])
        for line_idx in range(tile_h):
            out.append((" " * gap).join(tile[line_idx] for tile in rendered_tiles))
    return out


def _allocate_table_widths(
    columns: Sequence[str], rows: Sequence[Sequence[str]], width: int
) -> Optional[List[int]]:
    col_count = len(columns)
    chrome = 3 * col_count + 1
    avail = width - chrome
    if avail < col_count * 4:
        return None
    natural = [max(4, _display_width(col)) for col in columns]
    for row in rows:
        for idx, cell in enumerate(row):
            natural[idx] = max(natural[idx], _display_width(cell))
    if sum(natural) <= avail:
        return natural

    # Keep columns legible; if too many wide columns would crush cells to <6
    # chars, fall back to the stacked key-value layout instead of mid-word chopping.
    min_floor = 6 if col_count >= 4 else 4
    floors = [min(nat, min_floor) for nat in natural]
    if sum(floors) > avail:
        return None

    widths = list(natural)
    while sum(widths) > avail:
        candidates = [i for i in range(col_count) if widths[i] > floors[i]]
        if not candidates:
            return None
        widest_idx = max(candidates, key=lambda i: widths[i])
        widths[widest_idx] -= 1
    return widths if sum(widths) <= avail else None


def _render_table_stacked(
    columns: Sequence[str], rows: Sequence[Sequence[str]], width: int, *, color: bool
) -> List[str]:
    """Fallback vertical key-value layout when a table has too many columns for narrow width."""
    border = _ansi("─" * width, "2", color=color)
    out: List[str] = []
    if not rows:
        header = _clip_cells(" · ".join(columns), width)
        return [_ansi(header, "1", color=color)]
    for row_idx, row in enumerate(rows):
        if row_idx > 0:
            out.append(border)
        for col, cell in zip(columns, row):
            prefix = f"{col}: "
            prefix_w = _display_width(prefix)
            if prefix_w >= width - 4:
                out.append(_ansi(_clip_cells(col, width), "1", color=color))
                for wrapped in _wrap_text(cell, max(4, width - 2)):
                    out.append("  " + wrapped)
            else:
                wrapped = _wrap_text(cell, width - prefix_w)
                out.append(_ansi(prefix, "2", color=color) + wrapped[0])
                indent = " " * prefix_w
                for cont in wrapped[1:]:
                    out.append(indent + cont)
    return out


def _render_table(node: Table, width: int, *, color: bool) -> List[str]:
    clean_cols = [_clean_inline(col) for col in node.columns]
    clean_rows = [[_clean_inline(cell) for cell in row] for row in node.rows]
    col_widths = _allocate_table_widths(clean_cols, clean_rows, width)
    if col_widths is None:
        return _render_table_stacked(clean_cols, clean_rows, width, color=color)

    numeric_cols = [
        bool(clean_rows) and all(_is_numeric_cell(row[idx]) for row in clean_rows if row[idx])
        for idx in range(len(clean_cols))
    ]
    border_code = "2"

    def hline(left: str, mid: str, right: str) -> str:
        segs = ["─" * (w + 2) for w in col_widths]
        return _ansi(left + mid.join(segs) + right, border_code, color=color)

    def render_row(cells: Sequence[str], *, is_header: bool) -> List[str]:
        wrapped_cols = [_wrap_text(cell, w) for cell, w in zip(cells, col_widths)]
        row_h = max(len(lines) for lines in wrapped_cols)
        bar = _ansi("│", border_code, color=color)
        rendered: List[str] = []
        for line_idx in range(row_h):
            parts: List[str] = []
            for col_idx, w in enumerate(col_widths):
                col_lines = wrapped_cols[col_idx]
                raw = col_lines[line_idx] if line_idx < len(col_lines) else ""
                if is_header:
                    styled = _ansi(raw, "1", _TONE_ANSI_256["info"], color=color)
                    padded = _pad_right(styled, w)
                elif numeric_cols[col_idx]:
                    padded = _pad_left(raw, w)
                else:
                    padded = _pad_right(raw, w)
                parts.append(f" {padded} ")
            rendered.append(bar + bar.join(parts) + bar)
        return rendered

    out: List[str] = [hline("╭", "┬", "╮")]
    out.extend(render_row(clean_cols, is_header=True))
    if clean_rows:
        out.append(hline("├", "┼", "┤"))
        for row in clean_rows:
            out.extend(render_row(row, is_header=False))
    out.append(hline("╰", "┴", "╯"))
    return out


def _render_bar_chart(node: BarChart, width: int, *, color: bool) -> List[str]:
    out: List[str] = []
    title = _clean_inline(node.title)
    if title:
        for line in _wrap_text(title, width):
            out.append(_ansi(line, "1", color=color))

    labels = [_clean_inline(item.label) for item in node.items]
    val_strs = [
        (
            f"{_format_number(item.value)} {_clean_inline(item.unit)}".strip()
            if item.unit
            else _format_number(item.value)
        )
        for item in node.items
    ]
    positive_vals = [item.value for item in node.items if item.value > 0]
    auto_max = max(positive_vals) if positive_vals else 1.0

    val_w = max(_display_width(v) for v in val_strs)
    natural_label_w = max(_display_width(lbl) for lbl in labels)
    # Single-line layout needs: label + 2 + bar(>=10) + 2 + value <= width
    max_label_w = min(natural_label_w, max(8, (width - val_w - 14) // 2))
    avail_bar_w = width - max_label_w - val_w - 4
    single_line = avail_bar_w >= 10 and max_label_w >= 4

    for item, label, val_str in zip(node.items, labels, val_strs):
        denom = (
            item.max_value
            if (item.max_value is not None and item.max_value > 0)
            else auto_max
        )
        ratio = max(0.0, min(1.0, item.value / denom)) if denom > 0 else 0.0
        tone_fg = _tone_code(item.tone) or _TONE_ANSI_256["info"]

        if single_line:
            bar_w = min(32, avail_bar_w)
            filled_n = int(round(ratio * bar_w))
            if item.value > 0 and ratio > 0 and filled_n == 0:
                filled_n = 1
            empty_n = max(0, bar_w - filled_n)
            filled_str = _ansi("█" * filled_n, tone_fg, color=color)
            empty_str = _ansi("░" * empty_n, "2", color=color)
            clipped_lbl = _clip_cells(label, max_label_w)
            lbl_padded = _pad_right(clipped_lbl, max_label_w)
            val_styled = _ansi(_pad_left(val_str, val_w), "1", color=color)
            out.append(f"{lbl_padded}  {filled_str}{empty_str}  {val_styled}")
        else:
            # Narrow two-line fallback: label + right-aligned value, then full bar.
            clipped_val = _clip_cells(val_str, max(4, width // 2))
            val_disp_w = _display_width(clipped_val)
            lbl_budget = max(1, width - val_disp_w - 1)
            clipped_lbl = _clip_cells(label, lbl_budget)
            spacer = max(1, width - _display_width(clipped_lbl) - val_disp_w)
            out.append(
                clipped_lbl
                + (" " * spacer)
                + _ansi(clipped_val, "1", color=color)
            )
            bar_w = max(4, width)
            filled_n = int(round(ratio * bar_w))
            if item.value > 0 and ratio > 0 and filled_n == 0:
                filled_n = 1
            empty_n = max(0, bar_w - filled_n)
            out.append(
                _ansi("█" * filled_n, tone_fg, color=color)
                + _ansi("░" * empty_n, "2", color=color)
            )
    return out


def _render_callout(node: Callout, width: int, *, color: bool) -> List[str]:
    tone_fg = _tone_code(node.tone) or _TONE_ANSI_256["info"]
    bar = _ansi("┃", "1", tone_fg, color=color) + " "
    inner_w = max(4, width - 2)
    out: List[str] = []
    title = _clean_inline(node.title)
    if title:
        for line in _wrap_text(title, inner_w):
            out.append(bar + _ansi(line, "1", tone_fg, color=color))
    for line in _wrap_text(node.text, inner_w):
        out.append(bar + line)
    return out


def _render_list(node: ListNode, width: int, *, color: bool) -> List[str]:
    bullet = _ansi("•", _TONE_ANSI_256["info"], color=color) + " "
    inner_w = max(4, width - 2)
    out: List[str] = []
    for item in node.items:
        wrapped = _wrap_text(item, inner_w)
        out.append(bullet + wrapped[0])
        for cont in wrapped[1:]:
            out.append("  " + cont)
    return out


def _render_card(node: Card, width: int, *, color: bool) -> List[str]:
    inner_w = width - 4
    if inner_w < 8:
        # Deeply nested narrow fallback: avoid overflowing outer borders.
        out_narrow: List[str] = []
        title = _clean_inline(node.title)
        if title:
            for line in _wrap_text(title, max(1, width)):
                out_narrow.append(_ansi(line, "1", _TONE_ANSI_256["accent"], color=color))
        if node.subtitle:
            subtitle = _clean_inline(node.subtitle)
            if subtitle:
                for line in _wrap_text(subtitle, max(1, width)):
                    out_narrow.append(_ansi(line, "2", color=color))
        out_narrow.extend(_render_children(node.children, max(1, width), color=color))
        return out_narrow
    border_code = "2"
    top = _ansi("╭" + ("─" * (width - 2)) + "╮", border_code, color=color)
    sep = _ansi("├" + ("─" * (width - 2)) + "┤", border_code, color=color)
    bot = _ansi("╰" + ("─" * (width - 2)) + "╯", border_code, color=color)
    left = _ansi("│", border_code, color=color) + " "
    right = " " + _ansi("│", border_code, color=color)

    out: List[str] = [top]
    title = _clean_inline(node.title)
    if title:
        for line in _wrap_text(title, inner_w):
            styled = _ansi(line, "1", _TONE_ANSI_256["accent"], color=color)
            out.append(left + _pad_right(styled, inner_w) + right)
    if node.subtitle:
        subtitle = _clean_inline(node.subtitle)
        if subtitle:
            for line in _wrap_text(subtitle, inner_w):
                styled = _ansi(line, "2", color=color)
                out.append(left + _pad_right(styled, inner_w) + right)
    if title or node.subtitle:
        out.append(sep)

    body_lines = _render_children(node.children, inner_w, color=color)
    for line in body_lines:
        out.append(left + _pad_right(line, inner_w) + right)
    out.append(bot)
    return out


def _render_children(
    children: Sequence[OpenUINode], width: int, *, color: bool
) -> List[str]:
    out: List[str] = []
    for idx, child in enumerate(children):
        if idx > 0:
            out.append("")
        out.extend(_render_node(child, width, color=color))
    return out


def _render_node(node: OpenUINode, width: int, *, color: bool) -> List[str]:
    if isinstance(node, Stack):
        return _render_children(node.children, width, color=color)
    if isinstance(node, Card):
        return _render_card(node, width, color=color)
    if isinstance(node, MetricRow):
        return _render_metric_row(node.items, width, color=color)
    if isinstance(node, Metric):
        return _render_metric_row((node,), width, color=color)
    if isinstance(node, Table):
        return _render_table(node, width, color=color)
    if isinstance(node, BarChart):
        return _render_bar_chart(node, width, color=color)
    if isinstance(node, Bar):
        return _render_bar_chart(BarChart(title="", items=(node,)), width, color=color)
    if isinstance(node, Callout):
        return _render_callout(node, width, color=color)
    if isinstance(node, Badge):
        return _render_badge_row((node,), width, color=color)
    if isinstance(node, BadgeRow):
        return _render_badge_row(node.items, width, color=color)
    if isinstance(node, ListNode):
        return _render_list(node, width, color=color)
    return []


def render_openui_terminal(
    doc: OpenUIDocument, *, width: int = 78, color: bool = True
) -> str:
    """Render an ``OpenUIDocument`` to crisp Unicode terminal art.

    Respects ``width`` (clamped to >= 28 cols; tested down to narrow 44-48 col
    terminals) and emits Studio Glossy ANSI 256-color accents when
    ``color=True``, or clean plain Unicode when ``color=False``.
    """
    effective_width = max(28, int(width))
    lines = _render_node(doc.root, effective_width, color=color)
    return "\n".join(lines)


def render_answer_terminal(
    text: str, *, width: int = 78, color: bool = True
) -> str:
    """Render valid ```` ```openui ```` blocks in an answer while preserving Markdown prose.

    Invalid or over-limit blocks fall back losslessly to their raw fenced text.
    Answers without ```` ```openui ```` blocks are returned unchanged.
    """
    if not text or "```" not in text:
        return text
    segments = split_openui_segments(text)
    if not any(seg.kind == "openui" for seg in segments):
        return text

    parts: List[str] = []
    for seg in segments:
        if seg.kind != "openui":
            parts.append(seg.text)
            continue
        doc = parse_openui_block(seg.text, streaming=not seg.closed)
        if doc is None:
            parts.append(seg.raw)
            continue
        rendered = render_openui_terminal(doc, width=width, color=color)
        if seg.raw.endswith("\r\n"):
            rendered += "\r\n"
        elif seg.raw.endswith("\n"):
            rendered += "\n"
        parts.append(rendered)
    return "".join(parts)


# ---------------------------------------------------------------------------
# Voice / TTS speech stripper
# ---------------------------------------------------------------------------


def _ensure_sentence(text: str) -> str:
    cleaned = _clean_inline(text)
    if not cleaned:
        return ""
    if cleaned[-1] in ".!?":
        return cleaned
    return cleaned + "."


def _distill_node_for_speech(node: OpenUINode) -> List[str]:
    if isinstance(node, Stack):
        parts: List[str] = []
        for child in node.children:
            parts.extend(_distill_node_for_speech(child))
        return parts

    if isinstance(node, Card):
        parts = []
        title = _clean_inline(node.title)
        subtitle = _clean_inline(node.subtitle) if node.subtitle else ""
        if title and subtitle:
            parts.append(_ensure_sentence(f"{title} ({subtitle})"))
        elif title:
            parts.append(_ensure_sentence(title))
        for child in node.children:
            parts.extend(_distill_node_for_speech(child))
        return parts

    if isinstance(node, MetricRow):
        parts = []
        for item in node.items:
            parts.extend(_distill_node_for_speech(item))
        return parts

    if isinstance(node, Metric):
        label = _clean_inline(node.label)
        value = _clean_inline(node.value)
        delta = _clean_inline(node.delta) if node.delta else ""
        if delta:
            return [_ensure_sentence(f"{label}: {value} ({delta})")]
        return [_ensure_sentence(f"{label}: {value}")]

    if isinstance(node, BarChart):
        title = _clean_inline(node.title)
        entries: List[str] = []
        for bar in node.items:
            lbl = _clean_inline(bar.label)
            val = _format_number(bar.value)
            unit = _clean_inline(bar.unit) if bar.unit else ""
            entry = f"{lbl} {val} {unit}".strip()
            entries.append(entry)
        summary = ", ".join(entries)
        if title and summary:
            return [_ensure_sentence(f"{title}: {summary}")]
        return [_ensure_sentence(summary)] if summary else []

    if isinstance(node, Bar):
        lbl = _clean_inline(node.label)
        val = _format_number(node.value)
        unit = _clean_inline(node.unit) if node.unit else ""
        return [_ensure_sentence(f"{lbl}: {val} {unit}".strip())]

    if isinstance(node, Table):
        cols = [_clean_inline(c) for c in node.columns]
        sentences: List[str] = []
        for row in node.rows[:5]:
            cells = [_clean_inline(c) for c in row]
            if not any(cells):
                continue
            if len(cols) >= 2 and cells[0]:
                details = [
                    f"{col} {cell}"
                    for col, cell in zip(cols[1:], cells[1:])
                    if cell
                ]
                if details:
                    sentences.append(_ensure_sentence(f"{cells[0]}: {', '.join(details)}"))
                else:
                    sentences.append(_ensure_sentence(cells[0]))
            else:
                pairs = [f"{col} {cell}" for col, cell in zip(cols, cells) if cell]
                if pairs:
                    sentences.append(_ensure_sentence(", ".join(pairs)))
        return sentences

    if isinstance(node, Callout):
        title = _clean_inline(node.title)
        body = _clean_inline(node.text)
        if title and body:
            return [_ensure_sentence(f"{title}: {body}")]
        return [_ensure_sentence(body or title)]

    if isinstance(node, Badge):
        text = _clean_inline(node.text)
        return [_ensure_sentence(text)] if text else []

    if isinstance(node, BadgeRow):
        texts = [_clean_inline(b.text) for b in node.items if _clean_inline(b.text)]
        return [_ensure_sentence(", ".join(texts))] if texts else []

    if isinstance(node, ListNode):
        return [_ensure_sentence(item) for item in node.items if _clean_inline(item)]

    return []


def _prose_is_substantive(prose: str) -> bool:
    cleaned = " ".join(prose.split()).strip()
    if not cleaned:
        return False
    # A trailing colon introduces the visual widget, so keep facts after it.
    if cleaned.endswith(":"):
        return False
    words = [w for w in re.split(r"\s+", cleaned) if w]
    return len(cleaned) >= 25 and len(words) >= 4


def strip_openui_for_speech(text: str) -> str:
    """Remove raw OpenUI DSL syntax for spoken TTS output.

    If substantive prose already surrounds the block, keeps that prose cleanly
    without reading widget markup aloud. Otherwise distills parsed ``Metric``,
    ``Table``, ``BarChart``, ``Callout``, ``Badge``, and ``List`` facts into
    concise plain sentences. Never leaks raw OpenUI DSL tokens such as
    ``Stack([`` or ``Metric(``.
    """
    if not text or "```" not in text:
        return text
    segments = split_openui_segments(text)
    if not any(seg.kind == "openui" for seg in segments):
        return text

    prose_chunks = [
        seg.text.strip()
        for seg in segments
        if seg.kind == "markdown" and seg.text.strip()
    ]
    prose = "\n\n".join(prose_chunks).strip()
    if _prose_is_substantive(prose):
        return prose

    distilled: List[str] = []
    for seg in segments:
        if seg.kind != "openui":
            continue
        doc = parse_openui_block(seg.text, streaming=not seg.closed)
        if doc is None:
            continue
        distilled.extend(_distill_node_for_speech(doc.root))

    summary = " ".join(part for part in distilled if part).strip()
    if prose and summary:
        return f"{prose} {summary}".strip()
    return prose or summary
