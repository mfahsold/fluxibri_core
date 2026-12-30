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
                 completion_tokens=5, cached_tokens=0, midstream_error=None,
                 deltas=None, on_delta=None):
        self.text = text
        self.finish = finish
        self.prompt_tokens = prompt_tokens
        self.completion_tokens = completion_tokens
        self.cached_tokens = cached_tokens
        self.midstream_error = midstream_error
        self.deltas = deltas
        self.on_delta = on_delta
        self.calls = []
        self.tool_parser = None

    def generate(self, messages, **kwargs):
        self.calls.append(("generate", messages, kwargs))
        return contract.Completion(
            self.text, self.finish,
            prompt_tokens=self.prompt_tokens,
            completion_tokens=self.completion_tokens,
            cached_tokens=self.cached_tokens,
        )

    def stream(self, messages, **kwargs):
        self.calls.append(("stream", messages, kwargs))

        def run():
            if self.deltas is not None:
                for index, piece in enumerate(self.deltas):
                    if self.on_delta is not None:
                        self.on_delta(index, piece)
                    yield contract.StreamUpdate(delta=piece)
                if self.midstream_error is not None:
                    raise self.midstream_error
            else:
                yield contract.StreamUpdate(delta="Hal")
                if self.midstream_error is not None:
                    raise self.midstream_error
                yield contract.StreamUpdate(delta="lo")
            yield contract.StreamUpdate(
                result=contract.Completion(
                    self.text, self.finish,
                    prompt_tokens=self.prompt_tokens,
                    completion_tokens=self.completion_tokens,
                    cached_tokens=self.cached_tokens,
                )
            )
        return run()


def _dispatch_post(engine, path: str, payload: dict, *, model_name="gemma-4-12b",
                   wfile=None):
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
    handler.wfile = wfile if wfile is not None else io.BytesIO()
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
            {
                "prompt_tokens": 31,
                "completion_tokens": 9,
                "total_tokens": 40,
                "prompt_tokens_details": {"cached_tokens": 0},
            },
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
            {
                "prompt_tokens": 50,
                "completion_tokens": 11,
                "total_tokens": 61,
                "prompt_tokens_details": {"cached_tokens": 0},
            },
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

    def test_json_and_sse_usage_expose_cached_tokens_details(self):
        self.assertEqual(contract.Completion("ok", "stop", 10, 2).cached_tokens, 0)

        for cached in (0, 1200):
            with self.subTest(cached=cached, mode="json"):
                engine = FakeEngine(
                    prompt_tokens=1350, completion_tokens=12, cached_tokens=cached
                )
                status, _, body = _dispatch_post(
                    engine,
                    "/v1/chat/completions",
                    {
                        "model": "gemma-4-12b",
                        "messages": [{"role": "user", "content": "Hello"}],
                        "stream": False,
                    },
                )
                self.assertEqual(status, 200)
                parsed = json.loads(body)
                self.assertEqual(
                    parsed["usage"],
                    {
                        "prompt_tokens": 1350,
                        "completion_tokens": 12,
                        "total_tokens": 1362,
                        "prompt_tokens_details": {"cached_tokens": cached},
                    },
                )

            with self.subTest(cached=cached, mode="sse"):
                engine = FakeEngine(
                    prompt_tokens=1350, completion_tokens=12, cached_tokens=cached
                )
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
                self.assertEqual(
                    chunks[-1]["usage"],
                    {
                        "prompt_tokens": 1350,
                        "completion_tokens": 12,
                        "total_tokens": 1362,
                        "prompt_tokens_details": {"cached_tokens": cached},
                    },
                )


class UnslothToolStreamingAndThoughtStripTests(unittest.TestCase):
    WEATHER_TOOLS = [{
        "type": "function",
        "function": {
            "name": "get_weather",
            "parameters": {"type": "object", "properties": {"city": {"type": "string"}}},
        },
    }]

    def test_strip_model_thought_tags_pure_helper(self):
        cases = (
            ("", ""),
            ("Hallo Welt", "Hallo Welt"),
            ("<|channel>thought\n<channel|>Hallo Welt", "Hallo Welt"),
            ("<|channel>thought\n<channel|>\nHallo Welt", "Hallo Welt"),
            ("<|channel>thought<channel|>Hallo Welt", "Hallo Welt"),
            ("<|channel>thought\nIch pruefe das...\n<channel|>\nHallo Welt", "Hallo Welt"),
            ("  <|channel>thought\n<channel|>\n  Hallo Welt", "Hallo Welt"),
            ("<|channel>thought\n<channel|>", ""),
            ("<|channel>thought\nUnclosed thinking preamble", ""),
            ("<|channel>thought", ""),
            ("<channel|>Hallo Welt", "Hallo Welt"),
            ("Teil 1. <|channel>thought\nIntern\n<channel|> Teil 2.", "Teil 1. Teil 2."),
            ("<think>secret</think>\nAntwort.", "Antwort."),
            ("Sichtbar <think>unclosed", "Sichtbar"),
        )
        for raw, expected in cases:
            with self.subTest(raw=raw):
                self.assertEqual(contract.strip_model_thought_tags(raw), expected)

    def test_live_prose_streaming_with_tools_flushes_before_generation_finishes(self):
        wfile = io.BytesIO()
        observed_before_second_token = []

        def on_delta(index, _piece):
            if index == 1:
                observed_before_second_token.append(wfile.getvalue().decode("utf-8"))

        engine = FakeEngine(
            text="Die Sonne scheint.",
            deltas=("Die ", "Sonne ", "scheint."),
            prompt_tokens=42,
            completion_tokens=7,
            on_delta=on_delta,
        )
        status, headers, body = _dispatch_post(
            engine,
            "/v1/chat/completions",
            {
                "model": "gemma-4-12b",
                "messages": [{"role": "user", "content": "Wetter?"}],
                "tools": self.WEATHER_TOOLS,
                "stream": True,
                "stream_options": {"include_usage": True},
            },
            wfile=wfile,
        )
        self.assertEqual(status, 200)
        self.assertEqual(headers["Content-Type"], "text/event-stream")
        self.assertEqual(engine.calls[0][0], "stream")
        # Proof of incremental TTFB: the first delta was flushed over SSE
        # before the generator even yielded the second token.
        self.assertEqual(len(observed_before_second_token), 1)
        self.assertIn('"content": "Die "', observed_before_second_token[0])
        lines, chunks = _parse_sse(body)
        self.assertEqual(lines[-1], "data: [DONE]")
        content = "".join(
            chunk["choices"][0]["delta"].get("content", "")
            for chunk in chunks
            if chunk["choices"]
        )
        self.assertEqual(content, "Die Sonne scheint.")
        self.assertEqual(chunks[-2]["choices"][0]["finish_reason"], "stop")
        self.assertEqual(
            chunks[-1]["usage"],
            {
                "prompt_tokens": 42,
                "completion_tokens": 7,
                "total_tokens": 49,
                "prompt_tokens_details": {"cached_tokens": 0},
            },
        )

    def test_live_prose_after_gemma_thought_with_tools_flushes_incrementally(self):
        wfile = io.BytesIO()
        observed_before_final_token = []

        def on_delta(index, _piece):
            if index == 4:
                observed_before_final_token.append(wfile.getvalue().decode("utf-8"))

        deltas = ("<|channel>", "thought\n", "<channel|>", "Hallo ", "Welt!")
        engine = FakeEngine(
            text="".join(deltas),
            deltas=deltas,
            prompt_tokens=20,
            completion_tokens=6,
            on_delta=on_delta,
        )
        status, _, body = _dispatch_post(
            engine,
            "/v1/chat/completions",
            {
                "model": "gemma-4-12b",
                "messages": [{"role": "user", "content": "Sag Hallo"}],
                "tools": self.WEATHER_TOOLS,
                "stream": True,
                "stream_options": {"include_usage": True},
            },
            wfile=wfile,
        )
        self.assertEqual(status, 200)
        self.assertEqual(len(observed_before_final_token), 1)
        self.assertIn('"content": "Hallo "', observed_before_final_token[0])
        self.assertNotIn("<|channel>", observed_before_final_token[0])
        self.assertNotIn("<channel|>", body.decode("utf-8"))
        lines, chunks = _parse_sse(body)
        self.assertEqual(lines[-1], "data: [DONE]")
        content = "".join(
            chunk["choices"][0]["delta"].get("content", "")
            for chunk in chunks
            if chunk["choices"]
        )
        self.assertEqual(content, "Hallo Welt!")
        self.assertEqual(chunks[-2]["choices"][0]["finish_reason"], "stop")
        self.assertEqual(chunks[-1]["usage"]["total_tokens"], 26)

    def test_tool_call_detection_streams_cleanly_across_formats_and_chunk_splits(self):
        cases = (
            (
                "gemma_short_call",
                ("<", "|call:", 'default_api:get_weather{city:<|"|>Berlin<|"|>}|>'),
                "Berlin",
                ("<|call:", "|>"),
            ),
            (
                "gemma_tool_call_with_thought",
                (
                    "<|channel>thought\nSuche Wetter\n<channel|>",
                    "<|tool_call>",
                    'call:get_weather{city:<|"|>Hamburg<|"|>}',
                    "<tool_call|>",
                ),
                "Hamburg",
                ("<|channel>", "<channel|>", "<|tool_call>", "<tool_call|>"),
            ),
            (
                "qwen_tool_call",
                ("<tool_", 'call>{"name": "get_weather", ', '"arguments": {"city": "Koeln"}}</tool_call>'),
                "Koeln",
                ("<tool_call>", "</tool_call>"),
            ),
            (
                "llama_python_tag",
                ("<|python", '_tag|>{"name": "get_weather", "parameters": {"city": "Muenchen"}}'),
                "Muenchen",
                ("<|python_tag|>",),
            ),
            (
                "raw_json_split",
                ("{", ' "name"', ': "get_weather", "arguments": {"city": "Bonn"}}'),
                "Bonn",
                ('"get_weather"',),
            ),
        )
        for label, deltas, city, forbidden in cases:
            with self.subTest(label=label):
                full_text = "".join(deltas)
                engine = FakeEngine(
                    text=full_text,
                    deltas=deltas,
                    prompt_tokens=64,
                    completion_tokens=15,
                )
                status, _, body = _dispatch_post(
                    engine,
                    "/v1/chat/completions",
                    {
                        "model": "gemma-4-12b",
                        "messages": [{"role": "user", "content": f"Wetter in {city}?"}],
                        "tools": self.WEATHER_TOOLS,
                        "stream": True,
                        "stream_options": {"include_usage": True},
                    },
                )
                self.assertEqual(status, 200)
                self.assertEqual(engine.calls[0][0], "stream")
                lines, chunks = _parse_sse(body)
                self.assertEqual(lines[-1], "data: [DONE]")
                visible = "".join(
                    chunk["choices"][0]["delta"].get("content", "")
                    for chunk in chunks
                    if chunk["choices"]
                )
                self.assertEqual(visible, "")
                for marker in forbidden:
                    self.assertNotIn(marker, visible)
                tool_calls = [
                    tc
                    for chunk in chunks
                    if chunk["choices"]
                    for tc in chunk["choices"][0]["delta"].get("tool_calls", [])
                ]
                self.assertEqual(len(tool_calls), 1)
                self.assertEqual(tool_calls[0]["index"], 0)
                self.assertEqual(tool_calls[0]["function"]["name"], "get_weather")
                self.assertEqual(json.loads(tool_calls[0]["function"]["arguments"]), {"city": city})
                self.assertEqual(chunks[-2]["choices"][0]["finish_reason"], "tool_calls")
                self.assertEqual(
                    chunks[-1]["usage"],
                    {
                        "prompt_tokens": 64,
                        "completion_tokens": 15,
                        "total_tokens": 79,
                        "prompt_tokens_details": {"cached_tokens": 0},
                    },
                )

    def test_mixed_prose_then_tool_call_streams_prose_and_hides_tool_markup(self):
        deltas = ("Moment bitte. ", "<|call:", 'get_weather{city:<|"|>Berlin<|"|>}|>')
        engine = FakeEngine(text="".join(deltas), deltas=deltas, prompt_tokens=30, completion_tokens=12)
        status, _, body = _dispatch_post(
            engine,
            "/v1/chat/completions",
            {
                "model": "gemma-4-12b",
                "messages": [{"role": "user", "content": "Wetter?"}],
                "tools": self.WEATHER_TOOLS,
                "stream": True,
            },
        )
        self.assertEqual(status, 200)
        _, chunks = _parse_sse(body)
        visible = "".join(
            chunk["choices"][0]["delta"].get("content", "")
            for chunk in chunks
            if chunk["choices"]
        )
        self.assertEqual(visible, "Moment bitte. ")
        self.assertNotIn("<|call:", visible)
        tool_calls = [
            tc
            for chunk in chunks
            if chunk["choices"]
            for tc in chunk["choices"][0]["delta"].get("tool_calls", [])
        ]
        self.assertEqual(len(tool_calls), 1)
        self.assertEqual(tool_calls[0]["function"]["name"], "get_weather")
        self.assertEqual(chunks[-1]["choices"][0]["finish_reason"], "tool_calls")

    def test_false_positive_json_prefix_with_tools_flushes_without_loss(self):
        deltas = ("Beispiel: ", "{", '"name"', ': "Alice"} ist kein Tool.')
        engine = FakeEngine(text="".join(deltas), deltas=deltas)
        status, _, body = _dispatch_post(
            engine,
            "/v1/chat/completions",
            {
                "model": "gemma-4-12b",
                "messages": [{"role": "user", "content": "JSON Beispiel"}],
                "tools": self.WEATHER_TOOLS,
                "stream": True,
            },
        )
        self.assertEqual(status, 200)
        _, chunks = _parse_sse(body)
        visible = "".join(
            chunk["choices"][0]["delta"].get("content", "")
            for chunk in chunks
            if chunk["choices"]
        )
        self.assertEqual(visible, 'Beispiel: {"name": "Alice"} ist kein Tool.')
        self.assertEqual(chunks[-1]["choices"][0]["finish_reason"], "stop")

    def test_gemma_thought_stripped_in_non_streaming_and_empty_fails_closed(self):
        for raw, expected in (
            ("<|channel>thought\n<channel|>Hallo Welt", "Hallo Welt"),
            ("<|channel>thought\nUeberlegung...\n<channel|>\nAntwort.", "Antwort."),
            ("<channel|>Direkte Antwort.", "Direkte Antwort."),
        ):
            with self.subTest(raw=raw):
                engine = FakeEngine(text=raw)
                status, _, body = _dispatch_post(
                    engine,
                    "/v1/chat/completions",
                    {
                        "model": "gemma-4-12b",
                        "messages": [{"role": "user", "content": "Hi"}],
                        "stream": False,
                    },
                )
                self.assertEqual(status, 200)
                parsed = json.loads(body)
                self.assertEqual(parsed["choices"][0]["message"]["content"], expected)
                self.assertNotIn("<|channel>", expected)
                self.assertNotIn("<channel|>", expected)

        # Pure thought-only outputs fail closed as empty_answer (502).
        for empty_raw in ("<|channel>thought\n<channel|>", "<|channel>thought\nNur Gedanken"):
            with self.subTest(empty_raw=empty_raw):
                engine = FakeEngine(text=empty_raw)
                status, headers, body = _dispatch_post(
                    engine,
                    "/v1/chat/completions",
                    {
                        "model": "gemma-4-12b",
                        "messages": [{"role": "user", "content": "Hi"}],
                        "stream": False,
                    },
                )
                self.assertEqual(status, 502)
                self.assertEqual(headers["X-Fluxibri-Error-Code"], "empty_answer")
                self.assertEqual(json.loads(body)["error"]["code"], "empty_answer")

    def test_streaming_strips_unclosed_and_midstream_thought_blocks(self):
        # Unclosed leading thought emits no leaked tokens.
        engine = FakeEngine(
            text="<|channel>thought\nGeheime Gedanken",
            deltas=("<|chan", "nel>thought\n", "Geheime Gedanken"),
            finish="length",
        )
        status, _, body = _dispatch_post(
            engine,
            "/v1/chat/completions",
            {
                "model": "gemma-4-12b",
                "messages": [{"role": "user", "content": "Hi"}],
                "stream": True,
            },
        )
        self.assertEqual(status, 200)
        _, chunks = _parse_sse(body)
        visible = "".join(
            chunk["choices"][0]["delta"].get("content", "")
            for chunk in chunks
            if chunk["choices"]
        )
        self.assertEqual(visible, "")
        self.assertEqual(chunks[-1]["choices"][0]["finish_reason"], "length")

        # Mid-answer thought block is cleanly removed with natural spacing.
        mid_deltas = ("Teil 1. ", "<|channel>thought\n", "Hidden", "<channel|> ", "Teil 2.")
        engine2 = FakeEngine(text="".join(mid_deltas), deltas=mid_deltas)
        status, _, body = _dispatch_post(
            engine2,
            "/v1/chat/completions",
            {
                "model": "gemma-4-12b",
                "messages": [{"role": "user", "content": "Hi"}],
                "stream": True,
            },
        )
        self.assertEqual(status, 200)
        _, chunks = _parse_sse(body)
        visible = "".join(
            chunk["choices"][0]["delta"].get("content", "")
            for chunk in chunks
            if chunk["choices"]
        )
        self.assertEqual(visible, "Teil 1. Teil 2.")


if __name__ == "__main__":
    unittest.main()
