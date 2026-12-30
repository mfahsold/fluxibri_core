#!/usr/bin/env python3
"""Fluxibri-owned OpenAI-compatible worker contract (stdlib only).

This module owns request validation, message/tool/logit_bias normalization,
HTTP/SSE framing, structured errors and the on-demand worker surface. It
contains no Unsloth, MLX, PIL or other third-party imports: vendor adapters
implement ``supports_vision``, ``describe``, ``count_tokens``, ``generate``,
``stream`` and ``parse_tool_calls`` behind a duck-typed engine object.
"""

from __future__ import annotations

from dataclasses import dataclass
import json
import math
import re
import sys
import time
import uuid
from http.server import BaseHTTPRequestHandler, HTTPServer
from typing import Any, Dict, Iterable, List, Mapping, Optional, Sequence, Tuple
from urllib.parse import urlsplit

DEFAULT_HOST = "127.0.0.1"
DEFAULT_PORT = 8099
DEFAULT_MODEL = "mlx-community/gemma-4-12B-it-4bit"
DEFAULT_MODEL_NAME = "unsloth-mlx"
DEFAULT_MAX_REQUEST_BYTES = 8 * 1024 * 1024
DEFAULT_MAX_OUTPUT_TOKENS = 8192
DEFAULT_MAX_SEQ_LENGTH = 8192
DEFAULT_MAX_KV_SIZE = 8192
DEFAULT_PREFILL_STEP_SIZE = 512

MODEL_CAPABILITIES = {
    "text": True,
    "streaming": True,
    "tools": True,
    "vision": False,
    "audio": False,
    "embeddings": False,
}


class RequestError(ValueError):
    """A client-visible request problem with an HTTP status and code."""

    def __init__(self, message: str, *, status: int = 400, code: str = "invalid_request",
                 error_type: str = "invalid_request"):
        super().__init__(message)
        self.message = message
        self.status = status
        self.code = code
        self.error_type = error_type


class UnsupportedContent(RequestError):
    def __init__(self, message: str):
        super().__init__(message, status=400, code="unsupported_content",
                         error_type="invalid_request")


class ContextLengthError(RequestError):
    def __init__(self, tokens: int, limit: int):
        super().__init__(
            "prompt uses %d tokens, exceeding this worker's %d-token context" % (tokens, limit),
            status=400, code="context_length_exceeded", error_type="invalid_request",
        )


@dataclass(frozen=True)
class Completion:
    text: str
    finish_reason: str
    prompt_tokens: int
    completion_tokens: int
    cached_tokens: int = 0


def _usage_payload(completion: Completion) -> Dict[str, Any]:
    prompt_tokens = max(0, int(completion.prompt_tokens))
    completion_tokens = max(0, int(completion.completion_tokens))
    cached_tokens = max(0, int(getattr(completion, "cached_tokens", 0) or 0))
    return {
        "prompt_tokens": prompt_tokens,
        "completion_tokens": completion_tokens,
        "total_tokens": prompt_tokens + completion_tokens,
        "prompt_tokens_details": {
            "cached_tokens": cached_tokens,
        },
    }


@dataclass(frozen=True)
class StreamUpdate:
    delta: str = ""
    result: Optional[Completion] = None


def normalize_stop(value: Any) -> Tuple[str, ...]:
    if value is None:
        return ()
    if isinstance(value, str):
        return (value,) if value else ()
    if isinstance(value, (list, tuple)) and all(isinstance(item, str) for item in value):
        return tuple(item for item in value if item)
    raise RequestError("stop must be a string or list of strings")


def normalize_stream_options(value: Any) -> bool:
    """Return whether the caller requested a final SSE usage chunk."""
    if value is None:
        return False
    if not isinstance(value, Mapping):
        raise RequestError("stream_options must be an object")
    include_usage = value.get("include_usage")
    if include_usage is None:
        return False
    if not isinstance(include_usage, bool):
        raise RequestError("stream_options.include_usage must be a boolean")
    return include_usage


def _chain(first: StreamUpdate, rest: Iterable[StreamUpdate]) -> Iterable[StreamUpdate]:
    yield first
    yield from rest


def _image_url(part: Mapping[str, Any]) -> str:
    kind = part.get("type")
    if kind == "image_url":
        value = part.get("image_url")
        if isinstance(value, Mapping):
            value = value.get("url")
        url = value
    elif kind in ("input_image", "image"):
        url = part.get("image_url", part.get("url", part.get("image")))
    else:
        url = None
    if not isinstance(url, str) or not url.strip():
        raise UnsupportedContent("image content needs a non-empty image URL")
    url = url.strip()
    # Keep the worker loopback/offline: only inline data URLs are accepted,
    # never remote HTTP fetches from a model request.
    if not url.startswith("data:image/"):
        raise UnsupportedContent("only inline data:image/... URLs are accepted")
    return url


def _normalize_content(content: Any, *, allow_images: bool = False,
                       role: str = "user") -> Any:
    """Return text, or a normalized content-part list when images exist.

    Text-only workers keep the historical refusal. Vision-capable workers
    accept inline data:image parts on user messages.
    """
    if content is None:
        return ""
    if isinstance(content, str):
        return content
    if isinstance(content, list):
        pieces = []
        normalized_parts = []
        has_image = False
        for part in content:
            if isinstance(part, str):
                pieces.append(part)
                normalized_parts.append({"type": "text", "text": part})
                continue
            if not isinstance(part, Mapping):
                raise UnsupportedContent("message content parts must be objects")
            kind = part.get("type")
            if kind in ("text", "input_text", "output_text"):
                text = part.get("text")
                if not isinstance(text, str):
                    raise RequestError("text content part needs a string text field")
                pieces.append(text)
                normalized_parts.append({"type": "text", "text": text})
                continue
            if kind in ("image_url", "input_image", "image"):
                if not allow_images:
                    raise UnsupportedContent(
                        "this Unsloth text pilot accepts text only; image/audio parts are not supported"
                    )
                if role != "user":
                    raise UnsupportedContent("image content is only supported in user messages")
                normalized_parts.append({"type": "image_url",
                                         "image_url": {"url": _image_url(part)}})
                has_image = True
                continue
            if kind in ("audio", "input_audio"):
                raise UnsupportedContent("audio content is not supported")
            raise UnsupportedContent("unsupported message content type %r" % (kind,))
        return normalized_parts if has_image else "".join(pieces)
    raise RequestError("message content must be a string or a list of text parts")


def _content_text(content: Any) -> str:
    """Return plain text, refusing image/audio/other multimodal parts."""
    value = _normalize_content(content, allow_images=False)
    if not isinstance(value, str):
        raise UnsupportedContent("image content is not supported")
    return value


def normalize_messages(messages: Any, *, allow_images: bool = False) -> List[Dict[str, Any]]:
    if not isinstance(messages, list) or not messages:
        raise RequestError("messages must be a non-empty list")
    normalized = []
    for index, message in enumerate(messages):
        if not isinstance(message, Mapping):
            raise RequestError("messages[%d] must be an object" % index)
        role = message.get("role")
        if role == "developer":
            role = "system"
        if role not in ("system", "user", "assistant", "tool"):
            raise RequestError("messages[%d].role is invalid" % index)
        item: Dict[str, Any] = {
            "role": role,
            "content": _normalize_content(
                message.get("content"), allow_images=allow_images, role=role),
        }
        if role == "assistant" and message.get("tool_calls") is not None:
            tool_calls = message.get("tool_calls")
            if not isinstance(tool_calls, list):
                raise RequestError("messages[%d].tool_calls must be a list" % index)
            cleaned = []
            for call in tool_calls:
                if not isinstance(call, Mapping):
                    raise RequestError("tool_calls entries must be objects")
                function = call.get("function")
                if not isinstance(function, Mapping) or not isinstance(function.get("name"), str):
                    raise RequestError("tool_calls entries need function.name")
                arguments = function.get("arguments", {})
                if isinstance(arguments, str):
                    try:
                        arguments = json.loads(arguments)
                    except ValueError:
                        # Keep a JSON string as the template value; the model sees one string,
                        # not a half-parsed structure.
                        arguments = arguments
                entry = {
                    "id": str(call.get("id") or "call_" + uuid.uuid4().hex[:24]),
                    "type": "function",
                    "function": {"name": function["name"], "arguments": arguments},
                }
                cleaned.append(entry)
            item["tool_calls"] = cleaned
        if role == "tool":
            if message.get("tool_call_id") is not None:
                item["tool_call_id"] = str(message["tool_call_id"])
            if message.get("name") is not None:
                item["name"] = str(message["name"])
        if isinstance(message.get("reasoning_content"), str):
            item["reasoning_content"] = message["reasoning_content"]
        normalized.append(item)
    return normalized


def normalize_tools(tools: Any) -> Optional[List[Dict[str, Any]]]:
    if tools is None:
        return None
    if not isinstance(tools, list):
        raise RequestError("tools must be a list")
    cleaned = []
    names = set()
    for tool in tools:
        if not isinstance(tool, Mapping):
            raise RequestError("tools entries must be objects")
        if tool.get("type") != "function" or not isinstance(tool.get("function"), Mapping):
            raise RequestError("only OpenAI function tools are supported")
        name = tool["function"].get("name")
        if not isinstance(name, str) or not name:
            raise RequestError("tool function needs a name")
        if name in names:
            raise RequestError("duplicate tool name %r" % name)
        names.add(name)
        cleaned.append(dict(tool))
    return cleaned


_CLOSED_CHANNEL_THOUGHT_RE = re.compile(
    r"<\|channel>\s*thought\b[\s\S]*?<channel\|>\s*", re.IGNORECASE
)
_UNCLOSED_CHANNEL_THOUGHT_RE = re.compile(
    r"<\|channel>\s*thought\b[\s\S]*$", re.IGNORECASE
)
_LEADING_ORPHAN_CHANNEL_END_RE = re.compile(r"^\s*<channel\|>\s*", re.IGNORECASE)
_CLOSED_THINK_RE = re.compile(
    r"<\s*think\b[^>]*>[\s\S]*?<\s*/\s*think\s*>\s*", re.IGNORECASE
)
_UNCLOSED_THINK_RE = re.compile(r"<\s*think\b[^>]*>[\s\S]*$", re.IGNORECASE)
_CLOSE_THINK_TAG_RE = re.compile(r"<\s*/\s*think\s*>", re.IGNORECASE)
_CHANNEL_THOUGHT_OPEN_START_RE = re.compile(
    r"^<\|channel>\s*thought(?=$|[^A-Za-z0-9_])", re.IGNORECASE
)
_THINK_OPEN_START_RE = re.compile(r"^<\s*think\b[^>]*>", re.IGNORECASE)
_THINK_OPEN_PENDING_RE = re.compile(r"^<\s*think\b[^>]{0,64}$", re.IGNORECASE)
_UNCLOSED_LEADING_THOUGHT_RE = re.compile(
    r"^\s*(?:<\|channel>\s*thought\b|<\s*think\b)", re.IGNORECASE
)
_GEMMA_CALL_HEAD_RE = re.compile(
    r"<\|(?:tool_call>\s*call:|call:)\s*([A-Za-z0-9_.:-]+)\s*(?=\{)"
)
_GEMMA_NUM_RE = re.compile(r"-?(?:0|[1-9]\d*)(?:\.\d+)?(?:[eE][+-]?\d+)?")
_GEMMA_BARE_KEY_RE = re.compile(r"[A-Za-z0-9_.-]+")
_TOOL_WRAPPER_RE = re.compile(
    r"<tool_call\b[^>]*>[\s\S]*?</tool_call\s*>|"
    r"```tool_call[\s\S]*?```|"
    r"<\|python_tag\|>[\s\S]*$",
    re.IGNORECASE,
)
_STREAM_TOOL_TAG_PREFIXES = (
    "<|tool_call>",
    "<|tool_call_start|>",
    "<|call:",
    "<|python_tag|>",
    "<tool_call>",
    "<tool_call ",
    "<function=",
)


def strip_model_thought_tags(text: str) -> str:
    """Remove Gemma 4 ``<|channel>thought...<channel|>`` and ``<think>`` blocks.

    Handles empty thought blocks (``<|channel>thought\\n<channel|>``), unclosed
    trailing/leading thought preambles, and orphan leading ``<channel|>`` end
    markers when a chat template injected the opening tag into the prompt.
    """
    raw = str(text or "")
    if not raw:
        return ""
    cleaned = _CLOSED_CHANNEL_THOUGHT_RE.sub("", raw)
    cleaned = _CLOSED_THINK_RE.sub("", cleaned)
    cleaned = _UNCLOSED_CHANNEL_THOUGHT_RE.sub("", cleaned)
    cleaned = _UNCLOSED_THINK_RE.sub("", cleaned)
    cleaned = _LEADING_ORPHAN_CHANNEL_END_RE.sub("", cleaned)
    return cleaned.strip()


def _skip_ws(text: str, pos: int) -> int:
    n = len(text)
    while pos < n and text[pos].isspace():
        pos += 1
    return pos


_MAX_GEMMA_PARSE_DEPTH = 16


def _parse_gemma_value(text: str, pos: int, depth: int = 0) -> Tuple[Any, int]:
    if depth > _MAX_GEMMA_PARSE_DEPTH:
        raise ValueError("Gemma call nesting too deep")
    pos = _skip_ws(text, pos)
    if pos >= len(text):
        raise ValueError("unexpected end of Gemma call argument")
    if text.startswith('<|"|>', pos):
        end = text.find('<|"|>', pos + 5)
        if end < 0:
            raise ValueError("unterminated Gemma string")
        return text[pos + 5:end], end + 5
    ch = text[pos]
    if ch == '"':
        return json.JSONDecoder().raw_decode(text, pos)
    if ch == "{":
        return _parse_gemma_object(text, pos, depth + 1)
    if ch == "[":
        items: List[Any] = []
        pos = _skip_ws(text, pos + 1)
        if pos < len(text) and text[pos] == "]":
            return items, pos + 1
        while pos < len(text):
            val, pos = _parse_gemma_value(text, pos, depth + 1)
            items.append(val)
            pos = _skip_ws(text, pos)
            if pos < len(text) and text[pos] == ",":
                pos += 1
                continue
            if pos < len(text) and text[pos] == "]":
                return items, pos + 1
            raise ValueError("expected ',' or ']' in Gemma array")
        raise ValueError("unterminated Gemma array")
    for literal, value in (("true", True), ("false", False), ("null", None)):
        if text.startswith(literal, pos):
            end = pos + len(literal)
            if end >= len(text) or not (text[end].isalnum() or text[end] == "_"):
                return value, end
    match = _GEMMA_NUM_RE.match(text, pos)
    if match:
        token = match.group(0)
        return (float(token) if ("." in token or "e" in token or "E" in token) else int(token)), match.end()
    raise ValueError("unsupported Gemma literal")


def _parse_gemma_object(text: str, pos: int, depth: int = 0) -> Tuple[Dict[str, Any], int]:
    if depth > _MAX_GEMMA_PARSE_DEPTH:
        raise ValueError("Gemma call nesting too deep")
    pos = _skip_ws(text, pos)
    if pos >= len(text) or text[pos] != "{":
        raise ValueError("expected '{'")
    pos = _skip_ws(text, pos + 1)
    result: Dict[str, Any] = {}
    if pos < len(text) and text[pos] == "}":
        return result, pos + 1
    while pos < len(text):
        pos = _skip_ws(text, pos)
        if pos >= len(text):
            raise ValueError("unterminated Gemma object")
        if text.startswith('<|"|>', pos):
            end = text.find('<|"|>', pos + 5)
            if end < 0:
                raise ValueError("unterminated Gemma key")
            key = text[pos + 5:end]
            pos = end + 5
        elif text[pos] == '"':
            key, pos = json.JSONDecoder().raw_decode(text, pos)
        else:
            match = _GEMMA_BARE_KEY_RE.match(text, pos)
            if not match:
                raise ValueError("expected Gemma key")
            key = match.group(0)
            pos = match.end()
        pos = _skip_ws(text, pos)
        if pos >= len(text) or text[pos] != ":":
            raise ValueError("expected ':' after Gemma key")
        val, pos = _parse_gemma_value(text, pos + 1, depth + 1)
        result[key] = val
        pos = _skip_ws(text, pos)
        if pos < len(text) and text[pos] == ",":
            pos += 1
            continue
        if pos < len(text) and text[pos] == "}":
            return result, pos + 1
        raise ValueError("expected ',' or '}' in Gemma object")
    raise ValueError("unterminated Gemma object")


def _gemma_tool_payloads(text: str, names: set) -> Tuple[List[Dict[str, Any]], List[Tuple[int, int]]]:
    """Parse Gemma 4 ``<|tool_call>call:...<tool_call|>`` and ``<|call:...|>`` blocks."""
    calls: List[Dict[str, Any]] = []
    spans: List[Tuple[int, int]] = []
    cursor = 0
    while cursor < len(text):
        match = _GEMMA_CALL_HEAD_RE.search(text, cursor)
        if match is None:
            break
        raw_name = match.group(1)
        tool_name = raw_name if raw_name in names else raw_name.rsplit(":", 1)[-1]
        try:
            args, end_pos = _parse_gemma_object(text, match.end())
        except ValueError:
            cursor = match.end()
            continue
        close_pos = _skip_ws(text, end_pos)
        if text.startswith("<tool_call|>", close_pos):
            close_pos += len("<tool_call|>")
        elif text.startswith("|>", close_pos):
            close_pos += 2
        else:
            close_pos = end_pos
        if tool_name in names:
            calls.append({"name": tool_name, "arguments": args})
            spans.append((match.start(), close_pos))
        cursor = close_pos
    return calls, spans


def _classify_json_tool_prefix(buf: str) -> str:
    """Return ``'tool'``, ``'pending'``, or ``'none'`` for a ``{``/``[`` prefix."""
    n = len(buf)
    pos = 0
    if buf[0] == "[":
        pos = 1
        ws_start = pos
        while pos < n and buf[pos].isspace():
            pos += 1
            if pos - ws_start > 32:
                return "none"
        if pos == n:
            return "pending"
        if buf[pos] != "{":
            return "none"
    pos += 1
    ws_start = pos
    while pos < n and buf[pos].isspace():
        pos += 1
        if pos - ws_start > 32:
            return "none"
    if pos == n:
        return "pending"
    rem = buf[pos:]
    for key in ('"name"', '"function"'):
        if rem.startswith(key):
            after = pos + len(key)
            ws_after = after
            while after < n and buf[after].isspace():
                after += 1
                if after - ws_after > 32:
                    return "none"
            if after == n:
                return "pending"
            return "tool" if buf[after] == ":" else "none"
        if key.startswith(rem):
            return "pending"
    return "none"


def _match_stream_marker(
    buf: str, *, tools_enabled: bool, allow_orphan_channel_end: bool
) -> Tuple[str, int]:
    """Classify a buffer starting at a potential thought or tool marker."""
    lower = buf.lower()
    first = buf[0]
    if first == "<":
        match = _CHANNEL_THOUGHT_OPEN_START_RE.match(buf)
        if match is not None:
            return "channel_thought", match.end()
        if "<|channel>thought".startswith(lower):
            return "pending", 0
        if lower.startswith("<|channel>"):
            rem = lower[10:]
            ws_len = len(rem) - len(rem.lstrip())
            if ws_len <= 16 and "thought".startswith(rem.lstrip()):
                return "pending", 0
        match = _THINK_OPEN_START_RE.match(buf)
        if match is not None:
            return "think", match.end()
        if _THINK_OPEN_PENDING_RE.match(buf) is not None or "<think".startswith(lower):
            return "pending", 0
        if allow_orphan_channel_end:
            if lower.startswith("<channel|>"):
                return "orphan_channel_end", len("<channel|>")
            if "<channel|>".startswith(lower):
                return "pending", 0
        if tools_enabled:
            for tag in _STREAM_TOOL_TAG_PREFIXES:
                if lower.startswith(tag):
                    return "tool", 0
                if tag.startswith(lower):
                    return "pending", 0
        return "none", 0
    if tools_enabled and first == "`":
        if lower.startswith("```tool_call"):
            return "tool", 0
        if "```tool_call".startswith(lower):
            return "pending", 0
        return "none", 0
    if tools_enabled and first in ("{", "["):
        return _classify_json_tool_prefix(buf), 0
    return "none", 0


class _IncrementalStreamFilter:
    """Bounded lookahead stream filter for thought stripping and tool detection.

    Holds back tokens ONLY while inside ``<|channel>thought...<channel|>`` or
    ``<think>...</think>`` blocks, or while a potential Gemma/Qwen/Llama/JSON
    tool-call prefix is forming. Unambiguous prose flushes immediately so
    first-token latency stays at TTFB even when ``tools`` are passed.
    """

    def __init__(self, *, tools_enabled: bool = False):
        self.tools_enabled = bool(tools_enabled)
        self._state = "prose"
        self._buf = ""
        self._tool_buf = ""
        self._emitted_any = False
        self._skip_leading_ws = False
        self._last_emitted_char = ""
        self._trigger_chars = "<{[`" if self.tools_enabled else "<"

    def _emit_piece(self, out: List[str], text: str) -> None:
        if not text:
            return
        out.append(text)
        self._emitted_any = True
        self._skip_leading_ws = False
        self._last_emitted_char = text[-1]

    def _earliest_trigger(self, text: str) -> int:
        best = -1
        for ch in self._trigger_chars:
            pos = text.find(ch)
            if pos >= 0 and (best < 0 or pos < best):
                best = pos
        return best

    def feed(self, delta: str) -> str:
        if not delta:
            return ""
        if self._state == "in_tool_call":
            self._tool_buf += delta
            return ""
        self._buf += delta
        out: List[str] = []
        while self._buf:
            if self._state == "in_channel_thought":
                end_idx = self._buf.lower().find("<channel|>")
                if end_idx >= 0:
                    self._buf = self._buf[end_idx + len("<channel|>"):]
                    self._state = "prose"
                    if not self._emitted_any or self._last_emitted_char.isspace():
                        self._skip_leading_ws = True
                    continue
                if len(self._buf) > 9:
                    self._buf = self._buf[-9:]
                break
            if self._state == "in_think":
                match = _CLOSE_THINK_TAG_RE.search(self._buf)
                if match is not None:
                    self._buf = self._buf[match.end():]
                    self._state = "prose"
                    if not self._emitted_any or self._last_emitted_char.isspace():
                        self._skip_leading_ws = True
                    continue
                last_lt = self._buf.rfind("<")
                if last_lt >= 0:
                    self._buf = self._buf[last_lt:][-16:]
                else:
                    self._buf = ""
                break
            # self._state == "prose"
            if self._skip_leading_ws:
                stripped = self._buf.lstrip()
                if not stripped:
                    self._buf = ""
                    break
                self._buf = stripped
            if not self._emitted_any:
                stripped = self._buf.lstrip()
                if not stripped:
                    # Hold leading whitespace until we know whether prose,
                    # a thought block, or a tool call follows.
                    break
                ws_len = len(self._buf) - len(stripped)
                if ws_len > 0 and stripped[0] in self._trigger_chars:
                    kind, consume = _match_stream_marker(
                        stripped,
                        tools_enabled=self.tools_enabled,
                        allow_orphan_channel_end=True,
                    )
                    if kind == "pending":
                        break
                    if kind == "channel_thought":
                        self._buf = stripped[consume:]
                        self._state = "in_channel_thought"
                        self._skip_leading_ws = True
                        continue
                    if kind == "think":
                        self._buf = stripped[consume:]
                        self._state = "in_think"
                        self._skip_leading_ws = True
                        continue
                    if kind == "orphan_channel_end":
                        self._buf = stripped[consume:]
                        self._skip_leading_ws = True
                        continue
                    if kind == "tool":
                        self._tool_buf = stripped
                        self._buf = ""
                        self._state = "in_tool_call"
                        break
            idx = self._earliest_trigger(self._buf)
            if idx < 0:
                self._emit_piece(out, self._buf)
                self._buf = ""
                break
            if idx > 0:
                self._emit_piece(out, self._buf[:idx])
                self._buf = self._buf[idx:]
                continue
            kind, consume = _match_stream_marker(
                self._buf,
                tools_enabled=self.tools_enabled,
                allow_orphan_channel_end=not self._emitted_any,
            )
            if kind == "pending":
                break
            if kind == "channel_thought":
                self._buf = self._buf[consume:]
                self._state = "in_channel_thought"
                if not self._emitted_any:
                    self._skip_leading_ws = True
                continue
            if kind == "think":
                self._buf = self._buf[consume:]
                self._state = "in_think"
                if not self._emitted_any:
                    self._skip_leading_ws = True
                continue
            if kind == "orphan_channel_end":
                self._buf = self._buf[consume:]
                self._skip_leading_ws = True
                continue
            if kind == "tool":
                self._tool_buf = self._buf
                self._buf = ""
                self._state = "in_tool_call"
                break
            # Definite non-marker trigger character: emit it and keep scanning.
            self._emit_piece(out, self._buf[0])
            self._buf = self._buf[1:]
        return "".join(out)

    def finish(self) -> Tuple[str, str]:
        """Return ``(tail_prose, tool_buffer)`` when the upstream stream ends."""
        if self._state in ("in_channel_thought", "in_think"):
            self._buf = ""
            return "", ""
        if self._state == "in_tool_call":
            buf, self._tool_buf = self._tool_buf, ""
            return "", buf
        rem, self._buf = self._buf, ""
        if not rem:
            return "", ""
        if not self._emitted_any and not rem.strip():
            return "", ""
        if _UNCLOSED_LEADING_THOUGHT_RE.match(rem):
            return "", ""
        if self._skip_leading_ws:
            rem = rem.lstrip()
        return rem, ""


def _tool_payloads(text: str) -> List[Dict[str, Any]]:
    """Find JSON tool call objects in common open-model output formats."""
    candidates: List[Dict[str, Any]] = []
    stripped = text.strip()
    if stripped.startswith("<|python_tag|>"):
        stripped = stripped[len("<|python_tag|>"):].strip()
    # Handle one JSON object or a small concatenated sequence of objects.
    decoder = json.JSONDecoder()
    cursor = 0
    while cursor < len(stripped):
        while cursor < len(stripped) and stripped[cursor] not in "{[":
            cursor += 1
        if cursor >= len(stripped):
            break
        try:
            value, end = decoder.raw_decode(stripped, cursor)
        except ValueError:
            cursor += 1
            continue
        if isinstance(value, list):
            candidates.extend(item for item in value if isinstance(item, dict))
        elif isinstance(value, dict):
            candidates.append(value)
        cursor = end
    return candidates


def _convert_tool_call(call: Mapping[str, Any], names: set) -> Optional[Dict[str, Any]]:
    if isinstance(call.get("function"), Mapping):
        function = call["function"]
        name = function.get("name")
        arguments = function.get("arguments", {})
    else:
        name = call.get("name")
        arguments = call.get("parameters", call.get("arguments", {}))
    if not isinstance(name, str) or name not in names:
        return None
    if isinstance(arguments, str):
        try:
            # Validate a JSON string; OpenAI sends arguments as a JSON string on the wire.
            parsed = json.loads(arguments)
        except ValueError:
            parsed = arguments
    else:
        parsed = arguments
    if isinstance(parsed, str):
        arg_text = parsed
    else:
        arg_text = json.dumps(parsed, ensure_ascii=False, separators=(",", ":"))
    return {
        "id": str(call.get("id") or "call_" + uuid.uuid4().hex[:24]),
        "type": "function",
        "function": {"name": name, "arguments": arg_text},
    }


def normalize_template_kwargs(body: Mapping[str, Any]) -> Optional[Dict[str, Any]]:
    """Merge chat_template_kwargs with OpenAI-compatible thinking controls."""
    value = body.get("chat_template_kwargs")
    if value is None:
        args: Dict[str, Any] = {}
    elif not isinstance(value, Mapping):
        raise RequestError("chat_template_kwargs must be an object")
    else:
        args = dict(value)
    top_enable = body.get("enable_thinking")
    if top_enable is not None and not isinstance(top_enable, bool):
        raise RequestError("enable_thinking must be a boolean")
    reasoning_enabled = None
    effort = None
    reasoning = body.get("reasoning")
    if reasoning is not None:
        if isinstance(reasoning, bool):
            reasoning_enabled = reasoning
        elif isinstance(reasoning, str):
            normalized = reasoning.strip().lower()
            if normalized:
                reasoning_enabled = normalized not in ("none", "off", "disabled", "false", "0")
                effort = reasoning
        elif isinstance(reasoning, Mapping):
            raw_effort = reasoning.get("effort")
            if raw_effort is None:
                reasoning_enabled = True
            else:
                normalized = str(raw_effort).strip().lower()
                if normalized:
                    reasoning_enabled = normalized not in ("none", "off", "disabled", "false", "0")
                    effort = str(raw_effort)
        else:
            raise RequestError("reasoning is invalid")
    elif body.get("reasoning_effort") is not None:
        raw_effort = body["reasoning_effort"]
        normalized = str(raw_effort).strip().lower()
        if normalized:
            reasoning_enabled = normalized not in ("none", "off", "disabled", "false", "0")
            effort = str(raw_effort)
    if top_enable is not None:
        args["enable_thinking"] = top_enable
    elif reasoning_enabled is not None and "enable_thinking" not in args:
        args["enable_thinking"] = reasoning_enabled
    if effort is not None:
        args.setdefault("reasoning_effort", effort)
        args.setdefault("reasoning_strength", effort)
    return args or None


def normalize_logit_bias(value: Any) -> Optional[Dict[int, float]]:
    if value is None:
        return None
    if not isinstance(value, Mapping):
        raise RequestError("logit_bias must be an object", code="invalid_logit_bias")
    cleaned: Dict[int, float] = {}
    for key, bias in value.items():
        try:
            if isinstance(key, bool):
                raise ValueError
            token_id = int(key)
        except (TypeError, ValueError) as error:
            raise RequestError("logit_bias keys must be token ids",
                               code="invalid_logit_bias") from error
        if token_id < 0 or isinstance(bias, bool) or not isinstance(bias, (int, float)) \
                or not math.isfinite(float(bias)):
            raise RequestError("logit_bias values must be finite numbers",
                               code="invalid_logit_bias")
        cleaned[token_id] = float(bias)
    return cleaned or None


def flatten_messages(messages: Sequence[Mapping[str, Any]]):
    """Flatten user text/image parts and collect validated data-URL strings."""
    flattened = []
    image_urls = []
    for message in messages:
        item = dict(message)
        content = item.get("content")
        if isinstance(content, list):
            text_parts = []
            for part in content:
                if not isinstance(part, Mapping):
                    continue
                if part.get("type") == "text":
                    text_parts.append(str(part.get("text") or ""))
                elif part.get("type") == "image_url":
                    url = ((part.get("image_url") or {}) if isinstance(
                        part.get("image_url"), Mapping) else {}).get("url")
                    if not isinstance(url, str) or not url.startswith("data:image/"):
                        raise UnsupportedContent("only inline data:image/... URLs are accepted")
                    image_urls.append(url)
            item["content"] = "".join(text_parts)
        flattened.append(item)
    return flattened, image_urls


def parse_tool_calls(
    text: str,
    tools: Optional[Sequence[Mapping[str, Any]]],
    parser: Optional[Any] = None,
) -> Tuple[str, List[Dict[str, Any]]]:
    """Return (assistant content, OpenAI tool_calls) for the worker response."""
    cleaned_text = strip_model_thought_tags(text)
    if not tools:
        return cleaned_text, []
    names = {
        str(tool["function"]["name"])
        for tool in tools
        if isinstance(tool, Mapping) and isinstance(tool.get("function"), Mapping)
        and isinstance(tool["function"].get("name"), str)
    }
    parsed_calls: List[Dict[str, Any]] = []
    gemma_spans: List[Tuple[int, int]] = []
    if callable(parser):
        try:
            parsed = parser(cleaned_text, list(tools))
            if isinstance(parsed, Mapping):
                parsed = [parsed]
            if isinstance(parsed, list):
                for item in parsed:
                    if not isinstance(item, Mapping):
                        continue
                    converted = _convert_tool_call(item, names)
                    if converted is not None:
                        parsed_calls.append(converted)
        except Exception:
            parsed_calls = []
    if not parsed_calls:
        gemma_items, gemma_spans = _gemma_tool_payloads(cleaned_text, names)
        for item in gemma_items:
            converted = _convert_tool_call(item, names)
            if converted is not None:
                parsed_calls.append(converted)
    if not parsed_calls:
        for item in _tool_payloads(cleaned_text):
            converted = _convert_tool_call(item, names)
            if converted is not None:
                parsed_calls.append(converted)
    if not parsed_calls:
        return cleaned_text, []
    # A tool call response normally carries no visible prose. Strip Gemma/Qwen/
    # Llama/JSON tool markup cleanly while preserving any preceding prose.
    if gemma_spans:
        pieces: List[str] = []
        pos = 0
        for start, end in gemma_spans:
            if start > pos:
                pieces.append(cleaned_text[pos:start])
            pos = max(pos, end)
        if pos < len(cleaned_text):
            pieces.append(cleaned_text[pos:])
        content = "".join(pieces).strip()
        return content, parsed_calls
    stripped = _TOOL_WRAPPER_RE.sub("", cleaned_text).strip()
    if stripped != cleaned_text.strip():
        return stripped, parsed_calls
    content = cleaned_text.strip()
    if content.startswith("<|python_tag|>"):
        content = ""
    elif len(_tool_payloads(cleaned_text)) >= 1:
        # If the entire output was JSON tool calls, do not echo it as content;
        # mixed prose/tool output keeps the prose outside the JSON span.
        first_brace = cleaned_text.find("{")
        first_bracket = cleaned_text.find("[")
        candidates = [idx for idx in (first_brace, first_bracket) if idx >= 0]
        first = min(candidates) if candidates else -1
        content = cleaned_text[:first].strip() if first > 0 else ""
    return content, parsed_calls


class WorkerServer(HTTPServer):
    # Single-threaded on purpose: MLX work stays on the thread that loaded the
    # model (MLX rejects streams created on another thread). The Fluxibri
    # worker contract serves one admitted generation at a time anyway.
    allow_reuse_address = True

    def __init__(self, address, engine, *, model_name: str = DEFAULT_MODEL_NAME,
                 max_request_bytes: int = DEFAULT_MAX_REQUEST_BYTES,
                 max_output_tokens: int = DEFAULT_MAX_OUTPUT_TOKENS,
                 quiet: bool = False):
        super().__init__(address, Handler)
        self.engine = engine
        self.model_name = model_name
        self.max_request_bytes = int(max_request_bytes)
        self.max_output_tokens = int(max_output_tokens)
        self.quiet = bool(quiet)

    def capabilities(self):
        result = dict(MODEL_CAPABILITIES)
        result["vision"] = bool(getattr(self.engine, "supports_vision", False))
        return result


class Handler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def log_message(self, fmt, *args):  # noqa: A002 - stdlib signature
        if getattr(self.server, "quiet", False):
            return
        sys.stderr.write("[unsloth-text] " + (fmt % args) + "\n")

    def _send_json(self, payload: Mapping[str, Any], status: int = 200,
                   extra_headers: Optional[Mapping[str, str]] = None):
        body = json.dumps(payload, ensure_ascii=False).encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        for key, value in (extra_headers or {}).items():
            self.send_header(key, value)
        self.end_headers()
        if self.command != "HEAD":
            self.wfile.write(body)

    def _send_error(self, error: RequestError):
        self._send_json(
            {"error": {"message": error.message, "type": error.error_type, "code": error.code}},
            status=error.status,
            extra_headers={"X-Fluxibri-Error-Code": error.code},
        )

    def _read_json(self) -> Dict[str, Any]:
        lengths = self.headers.get_all("Content-Length", ["0"])
        if self.headers.get("Transfer-Encoding") is not None or len(lengths) != 1:
            raise RequestError("send one Content-Length without Transfer-Encoding")
        try:
            length = int(lengths[0])
        except ValueError as error:
            raise RequestError("invalid Content-Length") from error
        if length < 0:
            raise RequestError("invalid Content-Length")
        if length > self.server.max_request_bytes:
            raise RequestError(
                "request body exceeds %d bytes" % self.server.max_request_bytes,
                status=413, code="request_too_large", error_type="request_too_large",
            )
        raw = self.rfile.read(length) if length else b"{}"
        try:
            value = json.loads(raw.decode("utf-8"))
        except (UnicodeDecodeError, ValueError) as error:
            raise RequestError("request body must be valid UTF-8 JSON", code="invalid_json") from error
        if not isinstance(value, dict):
            raise RequestError("request body must be a JSON object")
        return value

    def do_HEAD(self):  # noqa: N802
        self.do_GET()

    def do_GET(self):  # noqa: N802
        path = urlsplit(self.path).path
        if path in ("/healthz", "/health"):
            info = self.server.engine.describe() if hasattr(self.server.engine, "describe") else {}
            self._send_json({
                "status": "ok",
                "ready": True,
                "model_ready": True,
                "model": self.server.model_name,
                "backend": info.get("backend", "unsloth-core-mlx"),
                "unsloth": info.get("unsloth", "unknown"),
                "max_seq_length": info.get("max_seq_length", None),
                "capabilities": self.server.capabilities(),
            })
            return
        if path == "/v1/models":
            self._send_json({
                "object": "list",
                "data": [{
                    "id": self.server.model_name,
                    "object": "model",
                    "created": 0,
                    "owned_by": "fluxibri",
                    "capabilities": self.server.capabilities(),
                }],
            })
            return
        if path == "/v1/props":
            info = self.server.engine.describe() if hasattr(self.server.engine, "describe") else {}
            self._send_json({
                "model": self.server.model_name,
                "backend": info.get("backend", "unsloth-core-mlx"),
                "max_seq_length": info.get("max_seq_length"),
                "capabilities": self.server.capabilities(),
            })
            return
        self._send_error(RequestError("not found", status=404, code="not_found",
                                      error_type="not_found"))

    def _messages_from_responses_input(self, body: Mapping[str, Any]):
        raw_input = body.get("input")
        messages = []
        if isinstance(raw_input, str):
            if raw_input:
                messages.append({"role": "user", "content": raw_input})
        elif isinstance(raw_input, list) and raw_input:
            for item in raw_input:
                if isinstance(item, str):
                    messages.append({"role": "user", "content": item})
                    continue
                if not isinstance(item, Mapping):
                    raise RequestError("each responses input item must be an object")
                role = item.get("role", "user")
                if role == "developer":
                    role = "system"
                content = item.get("content")
                if isinstance(content, list):
                    parts = []
                    for part in content:
                        if not isinstance(part, Mapping) or part.get("type") not in (
                                "input_text", "text", "output_text"):
                            raise UnsupportedContent("token counting supports text input only")
                        text = part.get("text")
                        if not isinstance(text, str):
                            raise RequestError("text input part needs a string text field")
                        parts.append(text)
                    content = "".join(parts)
                elif not isinstance(content, str):
                    raise RequestError("responses input content must be text")
                messages.append({"role": role, "content": content})
        else:
            raise RequestError("input must be a string or a non-empty list")
        instructions = body.get("instructions")
        if instructions is not None:
            if not isinstance(instructions, str):
                raise RequestError("instructions must be a string")
            if instructions:
                messages.insert(0, {"role": "system", "content": instructions})
        if not messages:
            raise RequestError("input is required")
        return normalize_messages(messages)

    def _count_tokens(self, path: str, body: Mapping[str, Any]):
        if path == "/v1/responses/input_tokens":
            messages = self._messages_from_responses_input(body)
        else:
            messages = normalize_messages(body.get("messages"))
        counter = getattr(self.server.engine, "count_tokens", None)
        if not callable(counter) or body.get("tools"):
            raise RequestError("this worker cannot count this request", status=501,
                               code="context_counter_unavailable",
                               error_type="not_implemented")
        chat_template_kwargs = normalize_template_kwargs(body)
        count = counter(messages, chat_template_kwargs=chat_template_kwargs)
        if not isinstance(count, int) or count < 0:
            raise RequestError("worker token count is invalid", status=502,
                               code="invalid_token_count", error_type="upstream_error")
        return {"input_tokens": count}

    def _parse_tool_calls(self, text: str, tools):
        method = getattr(self.server.engine, "parse_tool_calls", None)
        if callable(method):
            return method(text, tools)
        return parse_tool_calls(text, tools, getattr(self.server.engine, "tool_parser", None))

    def do_POST(self):  # noqa: N802
        path = urlsplit(self.path).path
        count_paths = ("/v1/chat/completions/input_tokens", "/v1/responses/input_tokens")
        if path not in count_paths + ("/v1/chat/completions",):
            self._send_error(RequestError("not found", status=404, code="not_found",
                                          error_type="not_found"))
            return
        started = time.perf_counter()
        stream = False
        result_for_log: Optional[Completion] = None
        try:
            body = self._read_json()
            if path in count_paths:
                self._send_json(self._count_tokens(path, body))
                return
            allow_images = bool(getattr(self.server.engine, "supports_vision", False))
            messages = normalize_messages(body.get("messages"), allow_images=allow_images)
            if allow_images:
                image_count = sum(
                    1 for message in messages if isinstance(message.get("content"), list)
                    for part in message["content"]
                    if isinstance(part, Mapping) and part.get("type") == "image_url"
                )
                if image_count > 1:
                    raise UnsupportedContent("only one image per request is supported")
            tools = body.get("tools")
            tool_choice = body.get("tool_choice")
            if tool_choice is not None and tool_choice not in ("auto", "none", "required"):
                if not isinstance(tool_choice, Mapping):
                    raise RequestError("tool_choice is invalid")
            if tool_choice == "none":
                tools = None
            normalized_tools = normalize_tools(tools)
            stream = bool(body.get("stream", False))
            include_usage = normalize_stream_options(body.get("stream_options"))
            raw_max = body.get("max_tokens", body.get("max_completion_tokens", 1024))
            if isinstance(raw_max, bool) or not isinstance(raw_max, int) or raw_max <= 0:
                raise RequestError("max_tokens must be a positive integer", code="invalid_max_tokens")
            if raw_max > self.server.max_output_tokens:
                raise RequestError(
                    "max_tokens exceeds this worker's %d limit" % self.server.max_output_tokens,
                    code="invalid_max_tokens",
                )
            max_tokens = raw_max
            temperature = body.get("temperature", 0.7)
            if isinstance(temperature, bool) or not isinstance(temperature, (int, float)) or temperature < 0:
                raise RequestError("temperature must be a non-negative number")
            top_p = body.get("top_p", 0.95)
            if isinstance(top_p, bool) or not isinstance(top_p, (int, float)) or not 0 < top_p <= 1:
                raise RequestError("top_p must be in (0, 1]")
            top_k = body.get("top_k", 0)
            if isinstance(top_k, bool) or not isinstance(top_k, int) or top_k < 0:
                raise RequestError("top_k must be a non-negative integer")
            stop = normalize_stop(body.get("stop"))
            chat_template_kwargs = normalize_template_kwargs(body)
            logit_bias = normalize_logit_bias(body.get("logit_bias"))
            if stream:
                if callable(getattr(self.server.engine, "stream", None)):
                    self._stream_live(
                        messages, max_tokens=max_tokens, temperature=temperature,
                        top_p=top_p, top_k=top_k, stop=stop, tools=normalized_tools,
                        chat_template_kwargs=chat_template_kwargs, logit_bias=logit_bias,
                        include_usage=include_usage,
                    )
                else:
                    result_for_log = self.server.engine.generate(
                        messages, max_tokens=max_tokens, temperature=temperature,
                        top_p=top_p, top_k=top_k, stop=stop, tools=normalized_tools,
                        chat_template_kwargs=chat_template_kwargs, logit_bias=logit_bias,
                    )
                    self._stream_buffered(result_for_log, normalized_tools,
                                          include_usage=include_usage)
                return
            completion = self.server.engine.generate(
                messages, max_tokens=max_tokens, temperature=temperature,
                top_p=top_p, top_k=top_k, stop=stop, tools=normalized_tools,
                chat_template_kwargs=chat_template_kwargs, logit_bias=logit_bias,
            )
            result_for_log = completion
            cleaned_text = strip_model_thought_tags(completion.text)
            content, tool_calls = self._parse_tool_calls(cleaned_text, normalized_tools)
            content = strip_model_thought_tags(content)
            if not content.strip() and not tool_calls:
                raise RequestError("model returned an empty answer", status=502,
                                   code="empty_answer", error_type="upstream_error")
            message: Dict[str, Any] = {"role": "assistant", "content": content}
            finish_reason = completion.finish_reason
            if tool_calls:
                message["tool_calls"] = tool_calls
                finish_reason = "tool_calls"
            response = {
                "id": "chatcmpl-" + uuid.uuid4().hex[:24],
                "object": "chat.completion",
                "created": int(time.time()),
                "model": self.server.model_name,
                "choices": [{
                    "index": 0,
                    "message": message,
                    "finish_reason": finish_reason,
                }],
                "usage": _usage_payload(completion),
            }
            self._send_json(response)
            self._log_completion("ok", started, completion)
        except RequestError as error:
            self._send_error(error)
            self._log_error(error.code, started)
        except (BrokenPipeError, ConnectionResetError):
            self._log_error("client_disconnected", started)
        except Exception as error:  # noqa: BLE001 - contain worker failures at the HTTP boundary
            # Never echo prompt text or model output in diagnostics.
            self._log_error("generation_failed:%s" % type(error).__name__, started)
            try:
                self._send_error(RequestError(
                    "model generation failed", status=502, code="generation_failed",
                    error_type="upstream_error",
                ))
            except OSError:
                pass

    def _sse_start(self):
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream")
        self.send_header("Cache-Control", "no-cache")
        self.send_header("Connection", "close")
        self.end_headers()
        self.close_connection = True

    def _sse_write(self, payload: Mapping[str, Any]):
        data = json.dumps(payload, ensure_ascii=False).encode("utf-8")
        self.wfile.write(b"data: " + data + b"\n\n")
        self.wfile.flush()

    def _chunk(self, *, delta: Mapping[str, Any], finish_reason: Optional[str] = None):
        return {
            "id": self._current_id,
            "object": "chat.completion.chunk",
            "created": self._created,
            "model": self.server.model_name,
            "choices": [{
                "index": 0,
                "delta": dict(delta),
                "finish_reason": finish_reason,
            }],
        }

    def _usage_chunk(self, completion: Completion) -> Dict[str, Any]:
        return {
            "id": self._current_id,
            "object": "chat.completion.chunk",
            "created": self._created,
            "model": self.server.model_name,
            "choices": [],
            "usage": _usage_payload(completion),
        }

    def _stream_live(self, messages, *, max_tokens, temperature, top_p, top_k, stop,
                     tools, chat_template_kwargs, logit_bias=None,
                     include_usage: bool = False):
        started = time.perf_counter()
        final: Optional[Completion] = None
        stream_kwargs = dict(
            max_tokens=max_tokens, temperature=temperature,
            top_p=top_p, top_k=top_k, stop=stop, tools=tools,
            chat_template_kwargs=chat_template_kwargs,
        )
        if logit_bias is not None:
            stream_kwargs["logit_bias"] = logit_bias
        updates = iter(self.server.engine.stream(messages, **stream_kwargs))
        # Pull the first update before sending SSE headers, so prompt/template
        # validation failures still produce an ordinary JSON 400 response.
        first = next(updates, None)
        self._current_id = "chatcmpl-" + uuid.uuid4().hex[:24]
        self._created = int(time.time())
        self._sse_start()
        sent_role = False
        stream_filter = _IncrementalStreamFilter(tools_enabled=bool(tools))
        raw_parts: List[str] = []

        def emit_content(text: str) -> None:
            nonlocal sent_role
            if not text:
                return
            if not sent_role:
                self._sse_write(self._chunk(delta={"role": "assistant"}))
                sent_role = True
            self._sse_write(self._chunk(delta={"content": text}))

        try:
            pending = updates if first is None else _chain(first, updates)
            for update in pending:
                if update.delta:
                    raw_parts.append(update.delta)
                    safe_delta = stream_filter.feed(update.delta)
                    if safe_delta:
                        emit_content(safe_delta)
                if update.result is not None:
                    final = update.result
            tail_prose, tool_buffer = stream_filter.finish()
            if tail_prose:
                emit_content(tail_prose)
            if final is None:
                final = Completion("", "stop", 0, 0)
            tool_calls: List[Dict[str, Any]] = []
            if tools:
                if tool_buffer:
                    cleaned_buf = strip_model_thought_tags(tool_buffer)
                    tool_content, parsed_calls = self._parse_tool_calls(cleaned_buf, tools)
                    if parsed_calls:
                        tool_content = strip_model_thought_tags(tool_content)
                        if tool_content:
                            emit_content(tool_content)
                        tool_calls = parsed_calls
                    elif cleaned_buf:
                        # False-positive prefix (e.g. prose JSON without a
                        # configured tool name): flush cleanly without loss.
                        emit_content(cleaned_buf)
                else:
                    raw_streamed = "".join(raw_parts)
                    candidate_text = (
                        final.text if final.text and final.text != raw_streamed else raw_streamed
                    )
                    cleaned_candidate = strip_model_thought_tags(candidate_text)
                    if cleaned_candidate:
                        _, parsed_calls = self._parse_tool_calls(cleaned_candidate, tools)
                        if parsed_calls:
                            tool_calls = parsed_calls
            if not sent_role:
                self._sse_write(self._chunk(delta={"role": "assistant"}))
                sent_role = True
            if tool_calls:
                deltas = []
                for index, call in enumerate(tool_calls):
                    item = dict(call)
                    item["index"] = index
                    deltas.append(item)
                self._sse_write(self._chunk(delta={"tool_calls": deltas}))
            finish_reason = "tool_calls" if tool_calls else final.finish_reason
            self._sse_write(self._chunk(delta={}, finish_reason=finish_reason))
            if include_usage:
                self._sse_write(self._usage_chunk(final))
            self.wfile.write(b"data: [DONE]\n\n")
            self.wfile.flush()
            self._log_completion("stream_tools" if tools else "stream", started, final)
        except (BrokenPipeError, ConnectionResetError):
            self._log_error("client_disconnected", started)
        except Exception as error:  # noqa: BLE001 - stream already started
            self._log_error("generation_failed:%s" % type(error).__name__, started)
            try:
                self._sse_write(self._chunk(delta={}, finish_reason="error"))
                self.wfile.write(b"data: [DONE]\n\n")
                self.wfile.flush()
            except OSError:
                pass

    def _stream_buffered(self, completion: Completion, tools, *,
                         include_usage: bool = False):
        cleaned_text = strip_model_thought_tags(completion.text)
        content, tool_calls = self._parse_tool_calls(cleaned_text, tools)
        content = strip_model_thought_tags(content)
        if not content.strip() and not tool_calls:
            raise RequestError("model returned an empty answer", status=502,
                               code="empty_answer", error_type="upstream_error")
        self._current_id = "chatcmpl-" + uuid.uuid4().hex[:24]
        self._created = int(time.time())
        self._sse_start()
        self._sse_write(self._chunk(delta={"role": "assistant"}))
        if content:
            self._sse_write(self._chunk(delta={"content": content}))
        if tool_calls:
            deltas = []
            for index, call in enumerate(tool_calls):
                item = dict(call)
                item["index"] = index
                deltas.append(item)
            self._sse_write(self._chunk(delta={"tool_calls": deltas}))
        finish_reason = "tool_calls" if tool_calls else completion.finish_reason
        self._sse_write(self._chunk(delta={}, finish_reason=finish_reason))
        if include_usage:
            self._sse_write(self._usage_chunk(completion))
        self.wfile.write(b"data: [DONE]\n\n")
        self.wfile.flush()
        self._log_completion("stream_tools", time.perf_counter(), completion)

    def _log_completion(self, mode: str, started: float, completion: Completion):
        if getattr(self.server, "quiet", False):
            return
        cached_tokens = max(0, int(getattr(completion, "cached_tokens", 0) or 0))
        sys.stderr.write(
            "[unsloth-text] mode=%s status=200 elapsed=%.2fs prompt_tokens=%d cached_tokens=%d completion_tokens=%d\n"
            % (mode, time.perf_counter() - started,
               completion.prompt_tokens, cached_tokens, completion.completion_tokens)
        )
        sys.stderr.flush()

    def _log_error(self, code: str, started: float):
        if getattr(self.server, "quiet", False):
            return
        sys.stderr.write(
            "[unsloth-text] status=error code=%s elapsed=%.2fs\n"
            % (code, time.perf_counter() - started)
        )
        sys.stderr.flush()


