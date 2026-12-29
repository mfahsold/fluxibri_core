#!/usr/bin/env python3
"""OpenAI-compatible worker around the local Bonsai packs (MLX).

This worker binds locally and is not the editor endpoint. ACP and other
clients must use Powergate (the workstation default is :8091), which routes
approved requests here. Standard library plus the packs' own runtime.

    .venv/bin/python server.py            # 127.0.0.1:8090, Bonsai 2.5 27B

Endpoints:

    GET  /healthz                 readiness plus model name
    GET  /v1/models               OpenAI model list
    POST /v1/chat/completions     stream=False JSON, stream=True SSE

One generation at a time; the model stays loaded between requests.
"""

from __future__ import annotations

import argparse
import json
import os
import socket
import sys
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

REPO = Path(__file__).resolve().parents[2]
MODELS = Path(os.environ.get("BONSAI_MODELS", REPO / "models"))

MAX_TOKENS_DEFAULT = 1024
MAX_BODY_BYTES = 32 * 1024 * 1024
CLIENT_SOCKET_TIMEOUT_S = 60.0


def normalize_stream_options(value):
    """Return whether the caller requested a final SSE usage chunk."""
    if value is None:
        return False
    if not isinstance(value, dict):
        raise ValueError("stream_options must be an object")
    include_usage = value.get("include_usage")
    if include_usage is None:
        return False
    if not isinstance(include_usage, bool):
        raise ValueError("stream_options.include_usage must be a boolean")
    return include_usage


def _extract_response_usage(response):
    prompt_tokens = getattr(response, "prompt_tokens", None)
    completion_tokens = getattr(response, "generation_tokens", None)
    if completion_tokens is None:
        completion_tokens = getattr(response, "completion_tokens", None)
    prompt_val = (
        prompt_tokens
        if type(prompt_tokens) is int and prompt_tokens >= 0
        else None
    )
    completion_val = (
        completion_tokens
        if type(completion_tokens) is int and completion_tokens >= 0
        else None
    )
    return prompt_val, completion_val


def _build_usage(prompt_tokens, completion_tokens):
    prompt_count = max(0, int(prompt_tokens))
    completion_count = max(0, int(completion_tokens))
    return {
        "prompt_tokens": prompt_count,
        "completion_tokens": completion_count,
        "total_tokens": prompt_count + completion_count,
    }


class Engine27:
    """Bonsai 2.5 27B text pack via mlx-lm, one generation at a time."""

    name = "bonsai-27b"
    pack = "bonsai-25-text"

    def __init__(self, think=False):
        pack = MODELS / self.pack
        if not pack.is_dir():
            sys.exit(f"model pack missing: {pack}\nSee docs/models.md")
        sys.path.insert(0, str(pack / "runtime"))
        from artifact import load_model
        from mlx_lm.generate import stream_generate
        from mlx_lm.sample_utils import make_logits_processors, make_sampler
        from mlx_lm.utils import load_tokenizer
        from jinja2.sandbox import ImmutableSandboxedEnvironment
        import transformers

        transformers.logging.set_verbosity_error()
        self.model, _ = load_model(pack)
        self.tokenizer = load_tokenizer(pack)
        self.stream_generate = stream_generate
        self.make_sampler = make_sampler
        self.processors = make_logits_processors(repetition_penalty=None)
        self.template = ImmutableSandboxedEnvironment(
            trim_blocks=True, lstrip_blocks=True
        ).from_string((pack / "chat_template.jinja").read_text())
        self.think = think
        self.lock = threading.Lock()
        self.ready = True

    def _prompt(self, messages):
        return self.template.render(
            messages=messages, add_generation_prompt=True, enable_thinking=self.think,
        )

    def stream_with_usage(self, messages, max_tokens, temperature):
        prompt = self._prompt(messages)
        sampler = self.make_sampler(
            temp=temperature if temperature is not None else 0.2,
            top_p=0.95, top_k=20, min_p=0.0,
        )
        prompt_tokens = None
        completion_tokens = None
        pieces = []
        with self.lock:
            for response in self.stream_generate(
                self.model, self.tokenizer, prompt, max_tokens=max_tokens,
                sampler=sampler, logits_processors=self.processors,
            ):
                p_tok, c_tok = _extract_response_usage(response)
                if p_tok is not None:
                    prompt_tokens = p_tok
                if c_tok is not None:
                    completion_tokens = c_tok
                text = getattr(response, "text", str(response))
                if completion_tokens is None and text:
                    pieces.append(text)
                yield text, None
        if prompt_tokens is None:
            prompt_tokens = self.count(prompt)
        if completion_tokens is None:
            completion_tokens = self.count("".join(pieces))
        yield "", _build_usage(prompt_tokens, completion_tokens)

    def stream(self, messages, max_tokens, temperature):
        for piece, _usage in self.stream_with_usage(messages, max_tokens, temperature):
            if piece:
                yield piece

    def count(self, text):
        try:
            return len(self.tokenizer.encode(text))
        except Exception:  # noqa: BLE001 - usage is advisory only
            return len(text.split())


class Engine9(Engine27):
    """Bonsai 2 9B multimodal pack via mlx-vlm."""

    name = "bonsai-9b"
    pack = "bonsai-9b-mlx"

    def __init__(self, think=False):
        from mlx_vlm import load, stream_generate

        pack = MODELS / self.pack
        if not pack.is_dir():
            sys.exit(f"model pack missing: {pack}\nSee docs/models.md")
        self.model, self.processor = load(pack)
        self.stream_generate = stream_generate
        from mlx_vlm.prompt_utils import apply_chat_template

        self.apply_chat_template = apply_chat_template
        self.think = think
        self.lock = threading.Lock()
        self.ready = True

    def stream_with_usage(self, messages, max_tokens, temperature):
        prompt = self.apply_chat_template(
            self.processor, self.model.config, messages[-1]["content"],
            num_images=0, enable_thinking=self.think,
        )
        prompt_tokens = None
        completion_tokens = None
        pieces = []
        with self.lock:
            for response in self.stream_generate(
                self.model, self.processor, prompt, image=None,
                max_tokens=max_tokens, verbose=False,
                temperature=temperature if temperature is not None else 0.2,
                top_p=0.95, top_k=20,
            ):
                p_tok, c_tok = _extract_response_usage(response)
                if p_tok is not None:
                    prompt_tokens = p_tok
                if c_tok is not None:
                    completion_tokens = c_tok
                text = getattr(response, "text", str(response))
                if completion_tokens is None and text:
                    pieces.append(text)
                yield text, None
        if prompt_tokens is None:
            prompt_tokens = self.count(prompt)
        if completion_tokens is None:
            completion_tokens = self.count("".join(pieces))
        yield "", _build_usage(prompt_tokens, completion_tokens)

    def count(self, text):
        try:
            return len(self.processor.tokenizer.encode(text))
        except Exception:  # noqa: BLE001
            return len(text.split())


ENGINES = {"27b": Engine27, "9b": Engine9}


class Registry:
    """Lazy, locked engine cache: the first requested pack wins the memory."""

    def __init__(self, default="27b"):
        self.default = default
        self.engines = {}
        self.lock = threading.Lock()

    def get(self, requested):
        key = "9b" if requested and "9b" in requested.lower() else self.default
        engine = self.engines.get(key)
        if engine is None:
            with self.lock:
                if key not in self.engines:
                    self.engines.clear()  # one pack at a time on 16 GB
                    self.engines[key] = ENGINES[key]()
                engine = self.engines[key]
        return engine


class Handler(BaseHTTPRequestHandler):
    registry: Registry = None  # set in main()
    timeout = CLIENT_SOCKET_TIMEOUT_S
    protocol_version = "HTTP/1.1"

    def log_message(self, fmt, *args):  # noqa: A003 - concise single line
        sys.stderr.write("[bonsai-serve] " + (fmt % args) + "\n")

    def _send_json(self, payload, status=200):
        body = json.dumps(payload).encode("utf-8")
        self.send_response(status)
        self.send_header("content-type", "application/json")
        self.send_header("content-length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):  # noqa: N802 - http.server API
        if self.path in ("/healthz", "/health"):
            engine = next(iter(self.registry.engines.values()), None)
            self._send_json({
                "status": "ok",
                "ready": bool(engine and engine.ready),
                "model": engine.name if engine else "loading on first request",
            })
            return
        if self.path == "/v1/models":
            self._send_json({
                "object": "list",
                "data": [
                    {"id": "bonsai-27b", "object": "model", "owned_by": "fluxibri"},
                    {"id": "bonsai-9b", "object": "model", "owned_by": "fluxibri"},
                ],
            })
            return
        self._send_json({"error": {"message": "not found"}}, status=404)

    def do_POST(self):  # noqa: N802
        if self.path.rstrip("/") != "/v1/chat/completions":
            self._send_json({"error": {"message": "not found"}}, status=404)
            return
        lengths = self.headers.get_all("content-length") or []
        if self.headers.get("transfer-encoding") is not None or len(lengths) > 1:
            self.close_connection = True
            self._send_json({"error": {"message": "invalid Content-Length"}}, status=400)
            return
        try:
            length = int(lengths[0]) if lengths else 0
        except (KeyError, ValueError):
            self.close_connection = True
            self._send_json({"error": {"message": "invalid Content-Length"}}, status=400)
            return
        if length < 0:
            self.close_connection = True
            self._send_json({"error": {"message": "invalid Content-Length"}}, status=400)
            return
        if length > MAX_BODY_BYTES:
            self.close_connection = True
            self._send_json({"error": {"message": "request body exceeds 32 MiB"}}, status=413)
            return
        try:
            raw = self.rfile.read(length) if length else b""
        except (TimeoutError, socket.timeout):
            self.close_connection = True
            self._send_json({"error": {"message": "request body read timed out"}}, status=408)
            return
        if len(raw) != length:
            self.close_connection = True
            self._send_json({"error": {"message": "incomplete request body"}}, status=400)
            return
        try:
            body = json.loads(raw or b"{}")
        except ValueError:
            self._send_json({"error": {"message": "invalid JSON body"}}, status=400)
            return
        if not isinstance(body, dict):
            self._send_json({"error": {"message": "JSON body must be an object"}}, status=400)
            return
        messages = body.get("messages") or []
        if not messages:
            self._send_json({"error": {"message": "messages is required"}}, status=400)
            return
        model_name = str(body.get("model") or "bonsai-27b")
        try:
            max_tokens = int(body.get("max_tokens") or MAX_TOKENS_DEFAULT)
        except (TypeError, ValueError):
            self._send_json({"error": {"message": "invalid max_tokens"}}, status=400)
            return
        temperature = body.get("temperature")
        try:
            include_usage = normalize_stream_options(body.get("stream_options"))
        except ValueError as error:
            self._send_json({"error": {"message": str(error)}}, status=400)
            return
        engine = self.registry.get(model_name)
        stream = bool(body.get("stream"))
        started = time.perf_counter()
        if not stream:
            pieces = []
            usage = None
            for piece, chunk_usage in self._iter_engine(engine, messages, max_tokens, temperature):
                if chunk_usage is not None:
                    usage = chunk_usage
                if piece:
                    pieces.append(piece)
            answer = "".join(pieces).strip()
            if not answer:
                self._send_json(
                    {"error": {"message": "empty answer; raise max_tokens"}}, status=502,
                )
                return
            if usage is None:
                usage = _build_usage(
                    engine.count(json.dumps(messages)),
                    engine.count(answer),
                )
            completion_tokens = usage["completion_tokens"]
            self._send_json({
                "id": "chatcmpl-bonsai",
                "object": "chat.completion",
                "created": int(time.time()),
                "model": engine.name,
                "choices": [{
                    "index": 0,
                    "message": {"role": "assistant", "content": answer},
                    "finish_reason": "stop",
                }],
                "usage": usage,
            })
            sys.stderr.write(
                "[bonsai-serve] %s: %d tok in %.1fs (%.1f tok/s)\n"
                % (engine.name, completion_tokens, time.perf_counter() - started,
                   completion_tokens / max(time.perf_counter() - started, 1e-9))
            )
            return
        # stream=True: OpenAI-style server-sent events
        created = int(time.time())
        chunk_id = "chatcmpl-bonsai"
        self.send_response(200)
        self.send_header("content-type", "text/event-stream")
        self.send_header("cache-control", "no-cache")
        self.send_header("connection", "close")
        self.close_connection = True
        self.end_headers()
        role_chunk = {
            "id": chunk_id, "object": "chat.completion.chunk",
            "created": created, "model": engine.name,
            "choices": [{"index": 0, "delta": {"role": "assistant"}, "finish_reason": None}],
        }
        self.wfile.write(b"data: " + json.dumps(role_chunk).encode("utf-8") + b"\n\n")
        usage = None
        for piece, chunk_usage in self._iter_engine(engine, messages, max_tokens, temperature):
            if chunk_usage is not None:
                usage = chunk_usage
            if not piece:
                continue
            delta_chunk = {
                "id": chunk_id, "object": "chat.completion.chunk",
                "created": created, "model": engine.name,
                "choices": [{"index": 0, "delta": {"content": piece}, "finish_reason": None}],
            }
            self.wfile.write(b"data: " + json.dumps(delta_chunk).encode("utf-8") + b"\n\n")
            self.wfile.flush()
        finish_chunk = {
            "id": chunk_id, "object": "chat.completion.chunk",
            "created": created, "model": engine.name,
            "choices": [{"index": 0, "delta": {}, "finish_reason": "stop"}],
        }
        self.wfile.write(b"data: " + json.dumps(finish_chunk).encode("utf-8") + b"\n\n")
        if include_usage:
            if usage is None:
                usage = _build_usage(engine.count(json.dumps(messages)), 0)
            usage_chunk = {
                "id": chunk_id, "object": "chat.completion.chunk",
                "created": created, "model": engine.name,
                "choices": [],
                "usage": usage,
            }
            self.wfile.write(b"data: " + json.dumps(usage_chunk).encode("utf-8") + b"\n\n")
        self.wfile.write(b"data: [DONE]\n\n")
        self.wfile.flush()

    @staticmethod
    def _iter_engine(engine, messages, max_tokens, temperature):
        if hasattr(engine, "stream_with_usage"):
            yield from engine.stream_with_usage(messages, max_tokens, temperature)
            return
        pieces = []
        for piece in engine.stream(messages, max_tokens, temperature):
            if piece:
                pieces.append(piece)
            yield piece, None
        yield "", _build_usage(
            engine.count(json.dumps(messages)),
            engine.count("".join(pieces)),
        )


def parse_args(argv):
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--host", default=os.environ.get("BONSAI_SERVE_HOST") or "127.0.0.1")
    parser.add_argument("--port", type=int,
                        default=int(os.environ.get("BONSAI_SERVE_PORT") or 8090))
    parser.add_argument("--engine", choices=("27b", "9b"),
                        default=os.environ.get("BONSAI_SERVE_ENGINE") or "27b",
                        help="pack loaded on the first request without a known model name")
    parser.add_argument("--think", action="store_true", help="enable explicit thinking")
    return parser.parse_args(argv)


def main(argv=None):
    args = parse_args(sys.argv[1:] if argv is None else argv)
    Handler.registry = Registry(default=args.engine)
    server = ThreadingHTTPServer((args.host, args.port), Handler)
    server.daemon_threads = True
    print(f"bonsai-serve on http://{args.host}:{args.port}/v1 (engine default: "
          f"{args.engine}; model loads on first request)")
    sys.stdout.flush()
    server.serve_forever()
    return 0


if __name__ == "__main__":
    sys.exit(main())
