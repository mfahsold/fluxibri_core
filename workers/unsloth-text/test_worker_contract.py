"""Socket-free unit tests for workers/unsloth-text/worker_contract.py SSE usage."""

from __future__ import annotations

import email.parser
import io
import json
from pathlib import Path
import sys
from types import SimpleNamespace
import unittest

WORKER_DIR = Path(__file__).resolve().parent
if str(WORKER_DIR) not in sys.path:
    sys.path.insert(0, str(WORKER_DIR))

import worker_contract as contract  # noqa: E402


class FakeEngine:
    supports_vision = False

    def __init__(self, text="Hallo Welt", finish="stop", prompt_tokens=14,
                 completion_tokens=5, midstream_error=None):
        self.text = text
        self.finish = finish
        self.prompt_tokens = prompt_tokens
        self.completion_tokens = completion_tokens
        self.midstream_error = midstream_error
        self.calls = []
        self.tool_parser = None

    def generate(self, messages, **kwargs):
        self.calls.append(("generate", messages, kwargs))
        return contract.Completion(
            self.text, self.finish,
            prompt_tokens=self.prompt_tokens,
            completion_tokens=self.completion_tokens,
        )

    def stream(self, messages, **kwargs):
        self.calls.append(("stream", messages, kwargs))

        def run():
            yield contract.StreamUpdate(delta="Hal")
            if self.midstream_error is not None:
                raise self.midstream_error
            yield contract.StreamUpdate(delta="lo")
            yield contract.StreamUpdate(
                result=contract.Completion(
                    self.text, self.finish,
                    prompt_tokens=self.prompt_tokens,
                    completion_tokens=self.completion_tokens,
                )
            )
        return run()


def _dispatch_post(engine, path: str, payload: dict, *, model_name="gemma-4-12b"):
    raw_body = json.dumps(payload).encode("utf-8")
    handler = object.__new__(contract.Handler)
    handler.server = SimpleNamespace(
        engine=engine,
        model_name=model_name,
        max_request_bytes=contract.DEFAULT_MAX_REQUEST_BYTES,
        max_output_tokens=contract.DEFAULT_MAX_OUTPUT_TOKENS,
        quiet=True,
    )
    handler.path = path
    handler.command = "POST"
    handler.request_version = "HTTP/1.1"
    handler.requestline = f"POST {path} HTTP/1.1"
    handler.client_address = ("127.0.0.1", 0)
    handler.close_connection = False
    handler.rfile = io.BytesIO(raw_body)
    handler.wfile = io.BytesIO()
    handler.headers = email.parser.HeaderParser().parsestr(
        f"Content-Type: application/json\r\nContent-Length: {len(raw_body)}\r\n"
    )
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


class UnslothStreamUsageTests(unittest.TestCase):
    def test_normalize_stream_options(self):
        self.assertFalse(contract.normalize_stream_options(None))
        self.assertFalse(contract.normalize_stream_options({}))
        self.assertFalse(contract.normalize_stream_options({"include_usage": None}))
        self.assertFalse(contract.normalize_stream_options({"include_usage": False}))
        self.assertTrue(contract.normalize_stream_options({"include_usage": True}))
        for bad in ("true", [], 1, {"include_usage": "true"}, {"include_usage": 1}):
            with self.subTest(bad=bad), self.assertRaises(contract.RequestError):
                contract.normalize_stream_options(bad)

    def test_live_stream_emits_usage_chunk_when_requested(self):
        engine = FakeEngine(prompt_tokens=31, completion_tokens=9)
        status, headers, body = _dispatch_post(
            engine,
            "/v1/chat/completions",
            {
                "model": "gemma-4-12b",
                "messages": [{"role": "user", "content": "Hello"}],
                "stream": True,
                "stream_options": {"include_usage": True},
            },
        )
        self.assertEqual(status, 200)
        self.assertEqual(headers["Content-Type"], "text/event-stream")
        lines, chunks = _parse_sse(body)
        self.assertEqual(lines[-1], "data: [DONE]")
        content = "".join(
            chunk["choices"][0]["delta"].get("content", "")
            for chunk in chunks
            if chunk["choices"]
        )
        self.assertEqual(content, "Hallo")
        self.assertEqual(chunks[-2]["choices"][0]["finish_reason"], "stop")
        usage_chunk = chunks[-1]
        self.assertEqual(usage_chunk["object"], "chat.completion.chunk")
        self.assertEqual(usage_chunk["id"], chunks[0]["id"])
        self.assertEqual(usage_chunk["created"], chunks[0]["created"])
        self.assertEqual(usage_chunk["model"], "gemma-4-12b")
        self.assertEqual(usage_chunk["choices"], [])
        self.assertEqual(
            usage_chunk["usage"],
            {"prompt_tokens": 31, "completion_tokens": 9, "total_tokens": 40},
        )

    def test_live_stream_omits_usage_chunk_when_omitted_or_false(self):
        for extra in ({}, {"stream_options": {"include_usage": False}}):
            with self.subTest(extra=extra):
                engine = FakeEngine(prompt_tokens=31, completion_tokens=9)
                status, _, body = _dispatch_post(
                    engine,
                    "/v1/chat/completions",
                    {
                        "model": "gemma-4-12b",
                        "messages": [{"role": "user", "content": "Hello"}],
                        "stream": True,
                        **extra,
                    },
                )
                self.assertEqual(status, 200)
                lines, chunks = _parse_sse(body)
                self.assertEqual(lines[-1], "data: [DONE]")
                self.assertEqual(chunks[-1]["choices"][0]["finish_reason"], "stop")
                for chunk in chunks:
                    self.assertNotIn("usage", chunk)

    def test_buffered_tool_stream_honors_include_usage(self):
        tools = [{
            "type": "function",
            "function": {
                "name": "get_weather",
                "parameters": {"type": "object", "properties": {"city": {"type": "string"}}},
            },
        }]
        engine = FakeEngine(
            text='<|python_tag|>{"name": "get_weather", "parameters": {"city": "Berlin"}}',
            prompt_tokens=50,
            completion_tokens=11,
        )
        status, _, body = _dispatch_post(
            engine,
            "/v1/chat/completions",
            {
                "model": "gemma-4-12b",
                "messages": [{"role": "user", "content": "Weather?"}],
                "tools": tools,
                "stream": True,
                "stream_options": {"include_usage": True},
            },
        )
        self.assertEqual(status, 200)
        lines, chunks = _parse_sse(body)
        self.assertEqual(lines[-1], "data: [DONE]")
        self.assertEqual(chunks[-2]["choices"][0]["finish_reason"], "tool_calls")
        self.assertEqual(chunks[-1]["choices"], [])
        self.assertEqual(
            chunks[-1]["usage"],
            {"prompt_tokens": 50, "completion_tokens": 11, "total_tokens": 61},
        )

        # Without stream_options, buffered tool stream stays backwards compatible.
        status, _, body = _dispatch_post(
            engine,
            "/v1/chat/completions",
            {
                "model": "gemma-4-12b",
                "messages": [{"role": "user", "content": "Weather?"}],
                "tools": tools,
                "stream": True,
            },
        )
        self.assertEqual(status, 200)
        _, chunks = _parse_sse(body)
        self.assertEqual(chunks[-1]["choices"][0]["finish_reason"], "tool_calls")
        for chunk in chunks:
            self.assertNotIn("usage", chunk)

    def test_invalid_stream_options_rejected_before_generation(self):
        engine = FakeEngine()
        status, headers, body = _dispatch_post(
            engine,
            "/v1/chat/completions",
            {
                "model": "gemma-4-12b",
                "messages": [{"role": "user", "content": "Hello"}],
                "stream": True,
                "stream_options": "bad",
            },
        )
        self.assertEqual(status, 400)
        self.assertEqual(headers["X-Fluxibri-Error-Code"], "invalid_request")
        self.assertEqual(json.loads(body)["error"]["code"], "invalid_request")
        self.assertEqual(engine.calls, [])

    def test_midstream_failure_does_not_fabricate_usage_chunk(self):
        engine = FakeEngine(midstream_error=RuntimeError("boom"))
        status, _, body = _dispatch_post(
            engine,
            "/v1/chat/completions",
            {
                "model": "gemma-4-12b",
                "messages": [{"role": "user", "content": "Hello"}],
                "stream": True,
                "stream_options": {"include_usage": True},
            },
        )
        self.assertEqual(status, 200)
        lines, chunks = _parse_sse(body)
        self.assertEqual(lines[-1], "data: [DONE]")
        self.assertEqual(chunks[-1]["choices"][0]["finish_reason"], "error")
        for chunk in chunks:
            self.assertNotIn("usage", chunk)


if __name__ == "__main__":
    unittest.main()
