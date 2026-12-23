#!/usr/bin/env python3
"""Loopback OpenAI-compatible text worker using Unsloth Core on Apple MLX.

This is the bare-metal, headless pilot worker: it imports the Apache-2.0
``unsloth`` Core package only, not Unsloth Studio or Desktop (both AGPL-3.0),
runs on 127.0.0.1, serves one loaded model and keeps the standard Fluxibri
worker contract:

    GET  /healthz
    GET  /v1/models
    POST /v1/chat/completions   stream=False JSON, stream=True SSE

The surrounding ``workers/on_demand.py`` proxy owns process lifecycle and
idle memory release. This process starts, loads the model once, serves requests
and exits on SIGTERM; it never downloads weights at request time. Fetch the
model explicitly with ``workers/unsloth-text/start.sh fetch`` before serving.

Text and OpenAI-style tool calls are supported. Image/audio inputs are rejected
with a structured 400 in this text pilot; the existing unified Gemma MLX
worker remains the production vision path.
"""

from __future__ import annotations

import argparse
from dataclasses import dataclass
import hashlib
import json
import os
from pathlib import Path
import sys
import threading
import time
import uuid
from http.server import BaseHTTPRequestHandler, HTTPServer
from typing import Any, Dict, Iterable, List, Mapping, Optional, Sequence, Tuple
from urllib.parse import urlsplit

DEFAULT_HOST = "127.0.0.1"
DEFAULT_PORT = 8099
DEFAULT_MODEL = "mlx-community/Llama-3.2-1B-Instruct-4bit"
DEFAULT_MODEL_NAME = "unsloth-mlx"
DEFAULT_MAX_REQUEST_BYTES = 8 * 1024 * 1024
DEFAULT_MAX_OUTPUT_TOKENS = 8192
DEFAULT_MAX_SEQ_LENGTH = 4096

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


def _chain(first: StreamUpdate, rest: Iterable[StreamUpdate]) -> Iterable[StreamUpdate]:
    yield first
    yield from rest


def _content_text(content: Any) -> str:
    """Return plain text, refusing image/audio/other multimodal parts."""
    if content is None:
        return ""
    if isinstance(content, str):
        return content
    if isinstance(content, list):
        pieces = []
        for part in content:
            if isinstance(part, str):
                pieces.append(part)
                continue
            if not isinstance(part, Mapping):
                raise UnsupportedContent("message content parts must be objects")
            kind = part.get("type")
            if kind in ("text", "input_text", "output_text"):
                text = part.get("text")
                if not isinstance(text, str):
                    raise RequestError("text content part needs a string text field")
                pieces.append(text)
                continue
            if kind in ("image_url", "input_image", "image", "audio", "input_audio"):
                raise UnsupportedContent(
                    "this Unsloth text pilot accepts text only; image/audio parts are not supported"
                )
            raise UnsupportedContent("unsupported message content type %r" % (kind,))
        return "".join(pieces)
    raise RequestError("message content must be a string or a list of text parts")


def normalize_messages(messages: Any) -> List[Dict[str, Any]]:
    if not isinstance(messages, list) or not messages:
        raise RequestError("messages must be a non-empty list")
    normalized = []
    for index, message in enumerate(messages):
        if not isinstance(message, Mapping):
            raise RequestError("messages[%d] must be an object" % index)
        role = message.get("role")
        if role not in ("system", "user", "assistant", "tool"):
            raise RequestError("messages[%d].role is invalid" % index)
        item: Dict[str, Any] = {
            "role": role,
            "content": _content_text(message.get("content")),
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


def parse_tool_calls(
    text: str,
    tools: Optional[Sequence[Mapping[str, Any]]],
    parser: Optional[Any] = None,
) -> Tuple[str, List[Dict[str, Any]]]:
    """Return (assistant content, OpenAI tool_calls) for the worker response."""
    if not tools:
        return text, []
    names = {
        str(tool["function"]["name"])
        for tool in tools
        if isinstance(tool, Mapping) and isinstance(tool.get("function"), Mapping)
        and isinstance(tool["function"].get("name"), str)
    }
    parsed_calls: List[Dict[str, Any]] = []
    if callable(parser):
        try:
            parsed = parser(text, list(tools))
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
        for item in _tool_payloads(text):
            converted = _convert_tool_call(item, names)
            if converted is not None:
                parsed_calls.append(converted)
    if not parsed_calls:
        return text, []
    # A tool call response normally carries no visible prose. Keep any text
    # before a python_tag marker or outside a pure JSON tool call.
    content = text.strip()
    if content.startswith("<|python_tag|>"):
        content = ""
    elif len(_tool_payloads(text)) >= 1:
        # If the entire output was JSON tool calls, do not echo it as content;
        # mixed prose/tool output keeps the prose outside the JSON span.
        first = text.find("{")
        content = text[:first].strip() if first > 0 else ""
    return content, parsed_calls


class UnslothEngine:
    """Thin model adapter over Unsloth Core's MLX FastLanguageModel API."""

    def __init__(self, model_id: str, *, max_seq_length: int = DEFAULT_MAX_SEQ_LENGTH):
        # Import only the Apache-2.0 Core package here so module import and
        # contract tests do not need the model stack.
        from unsloth import FastLanguageModel
        from unsloth_zoo.mlx.generate import (
            GenerationDefaults,
            GenerationRequest,
            SamplingParams,
            generate_batch,
            stream_batch,
        )

        self.model_id = model_id
        self.max_seq_length = int(max_seq_length)
        self._GenerationDefaults = GenerationDefaults
        self._GenerationRequest = GenerationRequest
        self._SamplingParams = SamplingParams
        self._generate_batch = generate_batch
        self._stream_batch = stream_batch
        self._lock = threading.Lock()
        self.model, self.tokenizer = FastLanguageModel.from_pretrained(
            model_name=model_id,
            max_seq_length=self.max_seq_length,
            load_in_4bit=True,
        )
        if not hasattr(self.model, "_tokenizer"):
            self.model._tokenizer = self.tokenizer
        self._tool_parser = getattr(self.tokenizer, "tool_parser", None)
        self.version = self._package_version("unsloth")

    @staticmethod
    def _package_version(name: str) -> str:
        try:
            from importlib.metadata import version
            return version(name)
        except Exception:
            return "unknown"

    def describe(self) -> Dict[str, Any]:
        return {
            "backend": "unsloth-core-mlx",
            "unsloth": self.version,
            "model": self.model_id,
            "max_seq_length": self.max_seq_length,
        }

    def _prepare(self, messages: Any, tools: Any, chat_template_kwargs: Any):
        normalized = normalize_messages(messages)
        normalized_tools = normalize_tools(tools)
        template_args: Dict[str, Any] = {}
        if chat_template_kwargs is not None:
            if not isinstance(chat_template_kwargs, Mapping):
                raise RequestError("chat_template_kwargs must be an object")
            template_args.update(chat_template_kwargs)
        if normalized_tools:
            template_args["tools"] = normalized_tools
            try:
                prompt = self.tokenizer.apply_chat_template(
                    normalized, tokenize=False, add_generation_prompt=True, **template_args
                )
            except TypeError as error:
                raise RequestError(
                    "this model's chat template does not support tools: %s" % error,
                    status=400, code="unsupported_tools", error_type="invalid_request",
                ) from error
        else:
            prompt = self.tokenizer.apply_chat_template(
                normalized, tokenize=False, add_generation_prompt=True, **template_args
            )
        if not isinstance(prompt, str) or not prompt:
            raise RequestError("chat template produced an empty prompt", status=400)
        try:
            prompt_tokens = len(self.tokenizer.encode(prompt))
        except Exception:
            prompt_tokens = 0
        if prompt_tokens and prompt_tokens > self.max_seq_length:
            raise ContextLengthError(prompt_tokens, self.max_seq_length)
        return normalized, normalized_tools, prompt

    def _sampling(self, *, max_tokens: int, temperature: float, top_p: float,
                  top_k: int, stop: Tuple[str, ...]):
        return self._GenerationDefaults(
            max_tokens=int(max_tokens),
            sampling=self._SamplingParams(
                temperature=float(temperature),
                top_p=float(top_p),
                top_k=int(top_k),
            ),
            stop_strings=tuple(stop),
        )

    def _completion(self, result: Any) -> Completion:
        text = result.text if isinstance(getattr(result, "text", None), str) else ""
        return Completion(
            text=text,
            finish_reason=str(getattr(result, "finish_reason", "stop") or "stop"),
            prompt_tokens=int(getattr(result, "prompt_token_count", 0) or 0),
            completion_tokens=len(getattr(result, "token_ids", ()) or ()),
        )

    def generate(self, messages: Any, *, max_tokens: int = 1024, temperature: float = 0.7,
                 top_p: float = 0.95, top_k: int = 0, stop: Tuple[str, ...] = (),
                 tools: Any = None, chat_template_kwargs: Any = None) -> Completion:
        with self._lock:
            _normalized, _tools, prompt = self._prepare(messages, tools, chat_template_kwargs)
            defaults = self._sampling(
                max_tokens=max_tokens, temperature=temperature, top_p=top_p,
                top_k=top_k, stop=stop,
            )
            request = self._GenerationRequest(prompt=prompt)
            results = self._generate_batch(self.model, self.tokenizer, [request], defaults=defaults)
            if not results:
                raise RuntimeError("Unsloth MLX returned no generation result")
            return self._completion(results[0])

    def stream(self, messages: Any, *, max_tokens: int = 1024, temperature: float = 0.7,
               top_p: float = 0.95, top_k: int = 0, stop: Tuple[str, ...] = (),
               tools: Any = None,
               chat_template_kwargs: Any = None) -> Iterable[StreamUpdate]:
        def run():
            with self._lock:
                _normalized, _tools, prompt = self._prepare(messages, tools, chat_template_kwargs)
                defaults = self._sampling(
                    max_tokens=max_tokens, temperature=temperature, top_p=top_p,
                    top_k=top_k, stop=stop,
                )
                request = self._GenerationRequest(prompt=prompt)
                for event in self._stream_batch(
                    self.model, self.tokenizer, [request], defaults=defaults
                ):
                    delta = getattr(event, "delta", "") or ""
                    if delta:
                        yield StreamUpdate(delta=delta)
                    result = getattr(event, "result", None)
                    if result is not None:
                        yield StreamUpdate(result=self._completion(result))
        return run()

    @property
    def tool_parser(self):
        return self._tool_parser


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
                "capabilities": dict(MODEL_CAPABILITIES),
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
                    "capabilities": dict(MODEL_CAPABILITIES),
                }],
            })
            return
        if path == "/v1/props":
            info = self.server.engine.describe() if hasattr(self.server.engine, "describe") else {}
            self._send_json({
                "model": self.server.model_name,
                "backend": info.get("backend", "unsloth-core-mlx"),
                "max_seq_length": info.get("max_seq_length"),
                "capabilities": dict(MODEL_CAPABILITIES),
            })
            return
        self._send_error(RequestError("not found", status=404, code="not_found",
                                      error_type="not_found"))

    def do_POST(self):  # noqa: N802
        path = urlsplit(self.path).path
        if path != "/v1/chat/completions":
            self._send_error(RequestError("not found", status=404, code="not_found",
                                          error_type="not_found"))
            return
        started = time.perf_counter()
        stream = False
        result_for_log: Optional[Completion] = None
        try:
            body = self._read_json()
            messages = normalize_messages(body.get("messages"))
            tools = body.get("tools")
            tool_choice = body.get("tool_choice")
            if tool_choice is not None and tool_choice not in ("auto", "none", "required"):
                if not isinstance(tool_choice, Mapping):
                    raise RequestError("tool_choice is invalid")
            if tool_choice == "none":
                tools = None
            normalized_tools = normalize_tools(tools)
            stream = bool(body.get("stream", False))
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
            chat_template_kwargs = body.get("chat_template_kwargs")
            if normalized_tools and stream:
                # Keep tool markup out of visible SSE content: generate first,
                # then emit a valid OpenAI SSE stream with the parsed result.
                result_for_log = self.server.engine.generate(
                    messages, max_tokens=max_tokens, temperature=temperature,
                    top_p=top_p, top_k=top_k, stop=stop, tools=normalized_tools,
                    chat_template_kwargs=chat_template_kwargs,
                )
                self._stream_buffered(result_for_log, normalized_tools)
                return
            if stream:
                self._stream_live(
                    messages, max_tokens=max_tokens, temperature=temperature,
                    top_p=top_p, top_k=top_k, stop=stop, tools=normalized_tools,
                    chat_template_kwargs=chat_template_kwargs,
                )
                return
            completion = self.server.engine.generate(
                messages, max_tokens=max_tokens, temperature=temperature,
                top_p=top_p, top_k=top_k, stop=stop, tools=normalized_tools,
                chat_template_kwargs=chat_template_kwargs,
            )
            result_for_log = completion
            content, tool_calls = parse_tool_calls(
                completion.text, normalized_tools,
                getattr(self.server.engine, "tool_parser", None),
            )
            if not content.strip() and not tool_calls:
                raise RequestError("model returned an empty answer", status=502,
                                   code="empty_answer", error_type="upstream_error")
            message: Dict[str, Any] = {"role": "assistant", "content": content}
            finish_reason = completion.finish_reason
            if tool_calls:
                message["tool_calls"] = tool_calls
                finish_reason = "tool_calls"
            elif not content:
                content = completion.text
                message["content"] = content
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
                "usage": {
                    "prompt_tokens": completion.prompt_tokens,
                    "completion_tokens": completion.completion_tokens,
                    "total_tokens": completion.prompt_tokens + completion.completion_tokens,
                },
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

    def _stream_live(self, messages, *, max_tokens, temperature, top_p, top_k, stop,
                     tools, chat_template_kwargs):
        started = time.perf_counter()
        final: Optional[Completion] = None
        updates = iter(self.server.engine.stream(
            messages, max_tokens=max_tokens, temperature=temperature,
            top_p=top_p, top_k=top_k, stop=stop, tools=tools,
            chat_template_kwargs=chat_template_kwargs,
        ))
        # Pull the first update before sending SSE headers, so prompt/template
        # validation failures still produce an ordinary JSON 400 response.
        first = next(updates, None)
        self._current_id = "chatcmpl-" + uuid.uuid4().hex[:24]
        self._created = int(time.time())
        self._sse_start()
        sent_role = False
        try:
            pending = updates if first is None else _chain(first, updates)
            for update in pending:
                if update.delta:
                    if not sent_role:
                        self._sse_write(self._chunk(delta={"role": "assistant"}))
                        sent_role = True
                    self._sse_write(self._chunk(delta={"content": update.delta}))
                if update.result is not None:
                    final = update.result
            if not sent_role:
                self._sse_write(self._chunk(delta={"role": "assistant"}))
            if final is None:
                final = Completion("", "stop", 0, 0)
            self._sse_write(self._chunk(delta={}, finish_reason=final.finish_reason))
            self.wfile.write(b"data: [DONE]\n\n")
            self.wfile.flush()
            self._log_completion("stream", started, final)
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

    def _stream_buffered(self, completion: Completion, tools):
        content, tool_calls = parse_tool_calls(
            completion.text, tools, getattr(self.server.engine, "tool_parser", None),
        )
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
        self.wfile.write(b"data: [DONE]\n\n")
        self.wfile.flush()
        self._log_completion("stream_tools", time.perf_counter(), completion)

    def _log_completion(self, mode: str, started: float, completion: Completion):
        if getattr(self.server, "quiet", False):
            return
        sys.stderr.write(
            "[unsloth-text] mode=%s status=200 elapsed=%.2fs prompt_tokens=%d completion_tokens=%d\n"
            % (mode, time.perf_counter() - started,
               completion.prompt_tokens, completion.completion_tokens)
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


def configure_offline_environment():
    """Never let a serving worker download weights or emit telemetry."""
    os.environ.setdefault("HF_HUB_OFFLINE", "1")
    os.environ.setdefault("TRANSFORMERS_OFFLINE", "1")
    os.environ.setdefault("HF_HUB_DISABLE_TELEMETRY", "1")
    os.environ.setdefault("TOKENIZERS_PARALLELISM", "false")
    os.environ.setdefault(
        "UNSLOTH_COMPILE_LOCATION",
        str(Path.home() / ".cache" / "fluxibri" / "unsloth-compiled"),
    )


def parse_args(argv: Optional[Sequence[str]] = None):
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--host", default=os.environ.get("UNSLOTH_HOST", DEFAULT_HOST))
    parser.add_argument("--port", type=int,
                        default=int(os.environ.get("UNSLOTH_PORT", str(DEFAULT_PORT))))
    parser.add_argument("--model", default=os.environ.get("UNSLOTH_MODEL", DEFAULT_MODEL),
                        help="local model directory or cached MLX/Unsloth repo id")
    parser.add_argument("--model-name", default=os.environ.get("UNSLOTH_MODEL_NAME", DEFAULT_MODEL_NAME),
                        help="OpenAI model alias served by this worker")
    parser.add_argument("--max-seq-length", type=int,
                        default=int(os.environ.get("UNSLOTH_MAX_SEQ_LENGTH",
                                                   str(DEFAULT_MAX_SEQ_LENGTH))))
    parser.add_argument("--max-request-bytes", type=int,
                        default=int(os.environ.get("UNSLOTH_MAX_REQUEST_BYTES",
                                                   str(DEFAULT_MAX_REQUEST_BYTES))))
    parser.add_argument("--max-output-tokens", type=int,
                        default=int(os.environ.get("UNSLOTH_MAX_OUTPUT_TOKENS",
                                                   str(DEFAULT_MAX_OUTPUT_TOKENS))))
    parser.add_argument("--quiet", action="store_true")
    return parser.parse_args(argv)


def main(argv: Optional[Sequence[str]] = None):
    args = parse_args(argv)
    if args.max_seq_length <= 0 or args.max_request_bytes <= 0 or args.max_output_tokens <= 0:
        print("limits must be positive", file=sys.stderr)
        return 2
    configure_offline_environment()
    try:
        engine = UnslothEngine(args.model, max_seq_length=args.max_seq_length)
    except Exception as error:
        print("unsloth-text failed to load model %r: %s: %s"
              % (args.model, type(error).__name__, error), file=sys.stderr)
        return 1
    server = WorkerServer(
        (args.host, args.port), engine, model_name=args.model_name,
        max_request_bytes=args.max_request_bytes,
        max_output_tokens=args.max_output_tokens, quiet=args.quiet,
    )
    print("unsloth-text on http://%s:%d/v1 model=%s alias=%s backend=unsloth-core-mlx"
          % (args.host, args.port, args.model, args.model_name), flush=True)
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        pass
    finally:
        server.server_close()
    return 0


if __name__ == "__main__":
    sys.exit(main())
