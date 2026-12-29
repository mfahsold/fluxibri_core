"""Socket-free unit tests for Powergate trace correlation and token usage."""

import email.parser
import io
import json
import os
import sys
import time
import unittest
from unittest import mock

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

import config  # noqa: E402
import server  # noqa: E402


class _FakeUpstreamResponse:
    def __init__(self, status: int, content_type: str, body: bytes, extra_headers=None):
        self.status = status
        self._stream = io.BytesIO(body)
        header_lines = [f"Content-Type: {content_type}"]
        for key, value in (extra_headers or []):
            header_lines.append(f"{key}: {value}")
        self.headers = email.parser.HeaderParser().parsestr("\r\n".join(header_lines) + "\r\n")

    def readline(self):
        return self._stream.readline()

    def read(self, n=-1):
        return self._stream.read(n)

    def close(self):
        self._stream.close()

    def __enter__(self):
        return self

    def __exit__(self, *_exc):
        self.close()
        return False


def _make_handler(method="POST", path="/v1/chat/completions", headers=None, body=b""):
    settings = config.load({
        "POWERGATE_MODE": "off",
        "UPSTREAM_BASE": "http://127.0.0.1:18090/v1",
    })
    handler = object.__new__(server.Handler)
    handler.settings = settings
    handler.circuits = server.Circuits()
    handler.ledger = server.ChannelLedger()
    handler.energy = server.EnergyMeter()
    handler.latencies = server.LatencyTracker()
    handler.active_requests = {}
    handler.command = method
    handler.path = path
    handler.request_version = "HTTP/1.1"
    handler.requestline = f"{method} {path} HTTP/1.1"
    handler.client_address = ("127.0.0.1", 0)
    handler.close_connection = False
    handler.rfile = io.BytesIO(body)
    handler.wfile = io.BytesIO()
    raw_headers = [f"{k}: {v}" for k, v in (headers or {}).items()]
    handler.headers = email.parser.HeaderParser().parsestr("\r\n".join(raw_headers) + "\r\n")
    handler.log_message = lambda *_args: None
    handler.begin_request()
    return handler


def _parse_response(raw: bytes):
    head, _, body = raw.partition(b"\r\n\r\n")
    status = int(head.splitlines()[0].decode("ascii").split()[1])
    headers = email.parser.HeaderParser().parsestr(
        head.split(b"\r\n", 1)[1].decode("iso-8859-1")
    )
    return status, headers, body


def _parse_gate_forwards(stderr_text: str):
    events = []
    for line in stderr_text.splitlines():
        parts = line.split(" ", 2)
        if len(parts) == 3 and parts[1] == "gate.forward":
            fields = {}
            for token in parts[2].split():
                key, _, value = token.partition("=")
                fields[key] = value.strip('"')
            events.append(fields)
    return events


class ProxyTraceAndUsageTests(unittest.TestCase):
    def test_trace_id_sanitization_and_fallback(self):
        self.assertEqual(server.sanitize_trace_id("  trace_01.AB-cd\t"), "trace_01.AB-cd")
        self.assertEqual(server.sanitize_trace_id("a" * 64), "a" * 64)
        self.assertIsNone(server.sanitize_trace_id("a" * 65))
        for bad in (None, "", "   ", "bad trace!", "a/b", "a:b", "ok\r\nX: 1", "tr\u00e4ce"):
            with self.subTest(bad=bad):
                self.assertIsNone(server.sanitize_trace_id(bad))
        self.assertEqual(server.effective_trace_id("t-1", "r_abc"), "t-1")
        self.assertEqual(server.effective_trace_id("bad trace!", "r_abc"), "r_abc")
        self.assertEqual(server.effective_trace_id(None, "r_abc"), "r_abc")

    def test_extract_json_usage_strict_integers_only(self):
        self.assertEqual(
            server.extract_json_usage(
                b'{"choices":[],"usage":{"prompt_tokens":15,"completion_tokens":7}}'
            ),
            (15, 7),
        )
        self.assertEqual(
            server.extract_json_usage(b'{"usage":{"prompt_tokens":0,"completion_tokens":0}}'),
            (0, 0),
        )
        for raw in (
            b"",
            b"not json",
            b'{"usage":null}',
            b'{"usage":{"prompt_tokens":-1,"completion_tokens":1.5}}',
            b'{"usage":{"prompt_tokens":true,"completion_tokens":"3"}}',
            b'{"usage":{"prompt_tokens":NaN,"completion_tokens":Infinity}}',
            b'{"usage":{"prompt_tokens":18446744073709551616}}',
        ):
            with self.subTest(raw=raw):
                self.assertEqual(server.extract_json_usage(raw), (None, None))

    def test_sse_inspector_handles_split_chunks_and_oversized_lines(self):
        inspector = server.SseInspector()
        inspector.feed(b'data: {"choices":[{"delta":{"content":"hi"}}],"usage":null}\n\n')
        huge = b'data: {"choices":[{"delta":{"content":"' + (b"x" * (server.MAX_SSE_INSPECT_LINE_BYTES + 128)) + b'"}}]}\n\n'
        inspector.feed(huge)
        inspector.feed(b'data: {"id":"1","choices":[],"usa')
        inspector.feed(b'ge":{"prompt_tokens":28,"completion_tokens":9}}\n\n')
        inspector.feed(b"data: [DO")
        inspector.feed(b"NE]\n\n")
        inspector.finish()
        self.assertTrue(inspector.saw_data)
        self.assertTrue(inspector.saw_done)
        self.assertEqual(inspector.usage, (28, 9))

    def test_build_request_and_emit_enforce_trace_sanitization(self):
        channel = config.Channel(
            name="text",
            base="http://127.0.0.1:18090/v1",
            capability="text",
            timeout=30.0,
            headers={"X-Fluxibri-Trace": "channel-spoof"},
        )
        valid = _make_handler(headers={
            "X-Request-ID": "req-1",
            "X-Fluxibri-Trace": "  trace.valid-1 ",
        })
        req = valid.build_request(b"{}", channel)
        self.assertEqual(req.get_header("X-fluxibri-trace"), "trace.valid-1")
        valid.emit(200, [("Content-Type", "application/json"), ("X-Fluxibri-Trace", "spoof")],
                   b"{}", {"X-Fluxibri-Request": "req-1"})
        status, headers, _ = _parse_response(valid.wfile.getvalue())
        self.assertEqual(status, 200)
        self.assertEqual(headers["X-Fluxibri-Trace"], "trace.valid-1")

        invalid = _make_handler(headers={
            "X-Request-ID": "req-2",
            "X-Fluxibri-Trace": "prompt secret with spaces",
        })
        req2 = invalid.build_request(b"{}", channel)
        self.assertIsNone(req2.get_header("X-fluxibri-trace"))
        invalid.emit(200, [("Content-Type", "application/json"), ("X-Fluxibri-Trace", "spoof")],
                     b"{}", {"X-Fluxibri-Request": "req-2"})
        status, headers, _ = _parse_response(invalid.wfile.getvalue())
        self.assertEqual(status, 200)
        self.assertIsNone(headers.get("X-Fluxibri-Trace"))

    def test_non_streaming_forward_logs_trace_id_and_token_usage(self):
        handler = _make_handler(headers={
            "X-Request-ID": "req-json-1",
            "X-Fluxibri-Trace": "harness-trace-9",
        })
        channel = handler.settings.default_channel()
        route = server.select_route(
            payload={"model": "tiny", "messages": [{"role": "user", "content": "secret"}]},
            job_class="interactive", metered=False, settings=handler.settings,
            signals=None, stale=False, path="/v1/chat/completions",
        )
        upstream_body = json.dumps({
            "id": "chatcmpl-1",
            "object": "chat.completion",
            "choices": [{"index": 0, "message": {"role": "assistant", "content": "private output"}}],
            "usage": {"prompt_tokens": 33, "completion_tokens": 11, "total_tokens": 44},
        }).encode("utf-8")
        handler.forward = lambda _body, _ch: (200, [("Content-Type", "application/json")], upstream_body)
        stderr = io.StringIO()
        with mock.patch("sys.stderr", stderr):
            handler.forward_admitted(
                b"{}", {"model": "tiny", "messages": [{"role": "user", "content": "secret"}]},
                route, "interactive", False, time.monotonic(),
            )
        status, headers, _ = _parse_response(handler.wfile.getvalue())
        self.assertEqual(status, 200)
        self.assertEqual(headers["X-Fluxibri-Trace"], "harness-trace-9")
        forwards = _parse_gate_forwards(stderr.getvalue())
        self.assertEqual(len(forwards), 1)
        self.assertEqual(forwards[0]["id"], "req-json-1")
        self.assertEqual(forwards[0]["trace_id"], "harness-trace-9")
        self.assertEqual(forwards[0]["prompt_tokens"], "33")
        self.assertEqual(forwards[0]["completion_tokens"], "11")
        self.assertNotIn("secret", stderr.getvalue())
        self.assertNotIn("private output", stderr.getvalue())

    def test_streaming_forward_logs_usage_and_falls_back_to_request_id(self):
        handler = _make_handler(headers={
            "X-Request-ID": "req-sse-1",
            "X-Fluxibri-Trace": "invalid trace with spaces!",
        })
        channel = handler.settings.default_channel()
        sse_body = (
            b'data: {"id":"c1","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"content":"secret answer"},"finish_reason":null}]}\n\n'
            b'data: {"id":"c1","object":"chat.completion.chunk","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}\n\n'
            b'data: {"id":"c1","object":"chat.completion.chunk","choices":[],"usage":{"prompt_tokens":45,"completion_tokens":19,"total_tokens":64}}\n\n'
            b"data: [DONE]\n\n"
        )
        handler.open_upstream = lambda _body, _ch: _FakeUpstreamResponse(
            200, "text/event-stream", sse_body
        )
        stderr = io.StringIO()
        with mock.patch("sys.stderr", stderr):
            handler.forward_stream(
                b"{}", channel, {"X-Fluxibri-Request": "req-sse-1"}, False,
                "interactive", time.monotonic(),
            )
        status, headers, body = _parse_response(handler.wfile.getvalue())
        self.assertEqual(status, 200)
        self.assertIsNone(headers.get("X-Fluxibri-Trace"))
        self.assertIn(b"data: [DONE]", body)
        forwards = _parse_gate_forwards(stderr.getvalue())
        self.assertEqual(len(forwards), 1)
        self.assertEqual(forwards[0]["id"], "req-sse-1")
        self.assertEqual(forwards[0]["trace_id"], "req-sse-1")
        self.assertEqual(forwards[0]["stream"], "true")
        self.assertEqual(forwards[0]["outcome"], "complete")
        self.assertEqual(forwards[0]["prompt_tokens"], "45")
        self.assertEqual(forwards[0]["completion_tokens"], "19")
        self.assertNotIn("invalid trace", stderr.getvalue())
        self.assertNotIn("secret answer", stderr.getvalue())


if __name__ == "__main__":
    unittest.main()
