"""Socket-free unit tests for workers/apple-text/server.py SSE usage support."""

from __future__ import annotations

import email.parser
import importlib.util
import io
import json
from pathlib import Path
import threading
from types import SimpleNamespace
import unittest

SERVER_PATH = Path(__file__).resolve().parent / "server.py"


def _load_apple_server():
    spec = importlib.util.spec_from_file_location("apple_text_server_unit", SERVER_PATH)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


apple_server = _load_apple_server()


class FakeMlxEngine:
    name = "bonsai-27b"
    ready = True

    def __init__(self, pieces=("Hel", "lo"), prompt_tokens=19, completion_tokens=6):
        self.pieces = pieces
        self.prompt_tokens = prompt_tokens
        self.completion_tokens = completion_tokens
        self.calls = []

    def stream_with_usage(self, messages, max_tokens, temperature):
        self.calls.append((messages, max_tokens, temperature))
        for piece in self.pieces:
            yield piece, None
        yield "", {
            "prompt_tokens": self.prompt_tokens,
            "completion_tokens": self.completion_tokens,
            "total_tokens": self.prompt_tokens + self.completion_tokens,
        }

    def count(self, text):
        return len(text.split())


class LegacyFakeEngine:
    """Engine implementing only the original stream() + count() surface."""

    name = "bonsai-9b"
    ready = True

    def stream(self, messages, max_tokens, temperature):
        yield "one "
        yield "two"

    def count(self, text):
        return len(text.split())


class FakeRegistry:
    def __init__(self, engine):
        self.engine = engine
        self.engines = {"27b": engine}

    def get(self, _requested):
        return self.engine


def _dispatch_post(handler_cls, path: str, payload: dict):
    raw_body = json.dumps(payload).encode("utf-8")
    handler = object.__new__(handler_cls)
    handler.path = path
    handler.command = "POST"
    handler.request_version = "HTTP/1.1"
    handler.requestline = f"POST {path} HTTP/1.1"
    handler.client_address = ("127.0.0.1", 0)
    handler.close_connection = False
    handler.rfile = io.BytesIO(raw_body)
    handler.wfile = io.BytesIO()
    headers = email.parser.HeaderParser().parsestr(
        f"Content-Type: application/json\r\nContent-Length: {len(raw_body)}\r\n"
    )
    handler.headers = headers
    handler.log_message = lambda *_args: None
    handler.do_POST()
    raw_response = handler.wfile.getvalue()
    head, _, body = raw_response.partition(b"\r\n\r\n")
    status_line = head.splitlines()[0].decode("ascii")
    status = int(status_line.split()[1])
    resp_headers = email.parser.HeaderParser().parsestr(
        head.split(b"\r\n", 1)[1].decode("iso-8859-1")
    )
    return status, resp_headers, body


def _parse_sse(body: bytes):
    lines = [line for line in body.decode("utf-8").splitlines() if line.startswith("data: ")]
    return lines, [json.loads(line[6:]) for line in lines if line != "data: [DONE]"]


class AppleTextUsageTests(unittest.TestCase):
    def _handler_cls(self, engine):
        return type("BoundHandler", (apple_server.Handler,), {"registry": FakeRegistry(engine)})

    def test_normalize_stream_options(self):
        self.assertFalse(apple_server.normalize_stream_options(None))
        self.assertFalse(apple_server.normalize_stream_options({}))
        self.assertFalse(apple_server.normalize_stream_options({"include_usage": None}))
        self.assertFalse(apple_server.normalize_stream_options({"include_usage": False}))
        self.assertTrue(apple_server.normalize_stream_options({"include_usage": True}))
        for bad in ("yes", [], 1, {"include_usage": "true"}, {"include_usage": 1}):
            with self.subTest(bad=bad), self.assertRaises(ValueError):
                apple_server.normalize_stream_options(bad)

    def test_engine27_extracts_exact_mlx_response_token_counts(self):
        engine = object.__new__(apple_server.Engine27)
        engine.lock = threading.Lock()
        engine.think = False
        engine.model = object()
        engine.tokenizer = SimpleNamespace(encode=lambda s: [1, 2, 3])
        engine.processors = []
        engine.make_sampler = lambda **_kw: object()
        engine._prompt = lambda _msgs: "rendered prompt"
        engine.stream_generate = lambda *_a, **_kw: iter([
            SimpleNamespace(text="Hi", prompt_tokens=42, generation_tokens=1),
            SimpleNamespace(text=" there", prompt_tokens=42, generation_tokens=3),
        ])
        events = list(engine.stream_with_usage([{"role": "user", "content": "hi"}], 32, 0.0))
        texts = [text for text, usage in events if usage is None]
        usages = [usage for _text, usage in events if usage is not None]
        self.assertEqual("".join(texts), "Hi there")
        self.assertEqual(usages, [{"prompt_tokens": 42, "completion_tokens": 3, "total_tokens": 45}])

    def test_engine9_extracts_exact_mlx_vlm_token_counts_and_fallback(self):
        engine = object.__new__(apple_server.Engine9)
        engine.lock = threading.Lock()
        engine.think = False
        engine.model = SimpleNamespace(config={})
        engine.processor = SimpleNamespace(tokenizer=SimpleNamespace(encode=lambda s: s.split()))
        engine.apply_chat_template = lambda *_a, **_kw: "one two three"
        engine.stream_generate = lambda *_a, **_kw: iter([
            SimpleNamespace(text="ok", prompt_tokens=15, generation_tokens=2),
        ])
        events = list(engine.stream_with_usage([{"role": "user", "content": "hi"}], 16, 0.2))
        self.assertEqual(events[-1][1], {"prompt_tokens": 15, "completion_tokens": 2, "total_tokens": 17})

        # Fallback to tokenizer count when responses lack prompt/generation_tokens attributes.
        engine.stream_generate = lambda *_a, **_kw: iter([SimpleNamespace(text="alpha beta")])
        fallback = list(engine.stream_with_usage([{"role": "user", "content": "hi"}], 16, 0.2))
        self.assertEqual(fallback[-1][1], {"prompt_tokens": 3, "completion_tokens": 2, "total_tokens": 5})

    def test_streaming_emits_usage_chunk_when_include_usage_true(self):
        engine = FakeMlxEngine(pieces=("Hel", "lo"), prompt_tokens=23, completion_tokens=7)
        status, headers, body = _dispatch_post(
            self._handler_cls(engine),
            "/v1/chat/completions",
            {
                "model": "bonsai-27b",
                "messages": [{"role": "user", "content": "Hello"}],
                "stream": True,
                "stream_options": {"include_usage": True},
            },
        )
        self.assertEqual(status, 200)
        self.assertEqual(headers["content-type"], "text/event-stream")
        lines, chunks = _parse_sse(body)
        self.assertEqual(lines[-1], "data: [DONE]")
        content = "".join(
            chunk["choices"][0]["delta"].get("content", "")
            for chunk in chunks
            if chunk["choices"]
        )
        self.assertEqual(content, "Hello")
        self.assertEqual(chunks[-2]["choices"][0]["finish_reason"], "stop")
        usage_chunk = chunks[-1]
        self.assertEqual(usage_chunk["object"], "chat.completion.chunk")
        self.assertEqual(usage_chunk["id"], chunks[0]["id"])
        self.assertEqual(usage_chunk["model"], "bonsai-27b")
        self.assertEqual(usage_chunk["choices"], [])
        self.assertEqual(
            usage_chunk["usage"],
            {"prompt_tokens": 23, "completion_tokens": 7, "total_tokens": 30},
        )

    def test_streaming_omits_usage_chunk_when_stream_options_omitted_or_false(self):
        for extra in ({}, {"stream_options": {"include_usage": False}}):
            with self.subTest(extra=extra):
                engine = FakeMlxEngine(pieces=("Hi",), prompt_tokens=10, completion_tokens=2)
                payload = {
                    "model": "bonsai-27b",
                    "messages": [{"role": "user", "content": "Hi"}],
                    "stream": True,
                    **extra,
                }
                status, _, body = _dispatch_post(
                    self._handler_cls(engine), "/v1/chat/completions", payload
                )
                self.assertEqual(status, 200)
                lines, chunks = _parse_sse(body)
                self.assertEqual(lines[-1], "data: [DONE]")
                self.assertEqual(chunks[-1]["choices"][0]["finish_reason"], "stop")
                for chunk in chunks:
                    self.assertNotIn("usage", chunk)

    def test_invalid_stream_options_returns_400_before_engine(self):
        engine = FakeMlxEngine()
        status, _, body = _dispatch_post(
            self._handler_cls(engine),
            "/v1/chat/completions",
            {
                "model": "bonsai-27b",
                "messages": [{"role": "user", "content": "Hi"}],
                "stream": True,
                "stream_options": {"include_usage": "yes"},
            },
        )
        self.assertEqual(status, 400)
        self.assertIn("stream_options", json.loads(body)["error"]["message"])
        self.assertEqual(engine.calls, [])

    def test_non_streaming_and_legacy_engine_fallback_report_usage(self):
        engine = FakeMlxEngine(pieces=("Answer",), prompt_tokens=11, completion_tokens=4)
        status, _, body = _dispatch_post(
            self._handler_cls(engine),
            "/v1/chat/completions",
            {
                "model": "bonsai-27b",
                "messages": [{"role": "user", "content": "Hi"}],
                "stream": False,
            },
        )
        self.assertEqual(status, 200)
        self.assertEqual(
            json.loads(body)["usage"],
            {"prompt_tokens": 11, "completion_tokens": 4, "total_tokens": 15},
        )

        legacy = LegacyFakeEngine()
        status, _, body = _dispatch_post(
            self._handler_cls(legacy),
            "/v1/chat/completions",
            {
                "model": "bonsai-9b",
                "messages": [{"role": "user", "content": "Hi"}],
                "stream": True,
                "stream_options": {"include_usage": True},
            },
        )
        self.assertEqual(status, 200)
        _, chunks = _parse_sse(body)
        self.assertEqual(chunks[-1]["choices"], [])
        self.assertEqual(chunks[-1]["usage"]["completion_tokens"], 2)


if __name__ == "__main__":
    unittest.main()
