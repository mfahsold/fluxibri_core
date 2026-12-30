"""Contract tests for the Unsloth Core MLX text worker on 127.0.0.1."""

from __future__ import annotations

import importlib.util
import json
from pathlib import Path
import sys
import threading
import unittest
import urllib.error
import urllib.request

ROOT = Path(__file__).resolve().parents[2]
SERVER = ROOT / "workers" / "unsloth-text" / "server.py"


def _load_server():
    spec = importlib.util.spec_from_file_location("unsloth_text_server", SERVER)
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


server = _load_server()


class FakeEngine:
    supports_vision = False

    def __init__(self, text="Hallo Welt", finish="stop", error=None):
        self.text = text
        self.finish = finish
        self.error = error
        self.calls = []
        self.tool_parser = None
        self.count_value = 7

    def describe(self):
        return {
            "backend": "unsloth-core-mlx",
            "unsloth": "test",
            "model": "fake-model",
            "max_seq_length": 4096,
            "supports_vision": self.supports_vision,
        }

    def count_tokens(self, messages, chat_template_kwargs=None):
        self.calls.append(("count_tokens", messages, {"chat_template_kwargs": chat_template_kwargs}))
        return self.count_value

    def generate(self, messages, **kwargs):
        self.calls.append(("generate", messages, kwargs))
        if self.error is not None:
            raise self.error
        result = server.Completion(self.text, self.finish,
                                   prompt_tokens=12, completion_tokens=4)
        return result

    def stream(self, messages, **kwargs):
        self.calls.append(("stream", messages, kwargs))

        def run():
            if self.error is not None:
                raise self.error
            for piece in ("Hal", "lo"):
                yield server.StreamUpdate(delta=piece)
            yield server.StreamUpdate(
                result=server.Completion(self.text, self.finish,
                                         prompt_tokens=12, completion_tokens=4)
            )
        return run()


class UnslothWorkerContractTest(unittest.TestCase):
    def setUp(self):
        self.engine = FakeEngine()
        self.httpd = server.WorkerServer(
            ("127.0.0.1", 0), self.engine, model_name="test-model",
            max_request_bytes=2048, quiet=True,
        )
        self.thread = threading.Thread(
            target=self.httpd.serve_forever,
            kwargs={"poll_interval": 0.01}, daemon=True)
        self.thread.start()
        self.base = "http://127.0.0.1:%d" % self.httpd.server_address[1]

    def tearDown(self):
        self.httpd.shutdown()
        self.httpd.server_close()
        self.thread.join(timeout=5)

    def _request(self, path, body=None, method=None):
        data = None if body is None else json.dumps(body).encode()
        request = urllib.request.Request(
            self.base + path, data=data, method=method or ("POST" if data else "GET"),
            headers={"Content-Type": "application/json"} if data else {})
        try:
            with urllib.request.urlopen(request, timeout=5) as response:
                return response.status, response.headers, response.read()
        except urllib.error.HTTPError as error:
            return error.code, error.headers, error.read()

    def _json(self, path, body=None, method=None):
        status, headers, raw = self._request(path, body, method)
        return status, headers, json.loads(raw)

    def test_health_and_models_expose_the_same_contract(self):
        status, headers, health = self._json("/healthz")
        self.assertEqual(status, 200)
        self.assertEqual(health["status"], "ok")
        self.assertTrue(health["ready"])
        self.assertTrue(health["model_ready"])
        self.assertEqual(health["model"], "test-model")
        self.assertEqual(health["backend"], "unsloth-core-mlx")
        self.assertTrue(health["capabilities"]["text"])
        self.assertTrue(health["capabilities"]["tools"])
        self.assertFalse(health["capabilities"]["vision"])
        status, _, models = self._json("/v1/models")
        self.assertEqual(status, 200)
        self.assertEqual(models["data"][0]["id"], "test-model")
        self.assertEqual(models["data"][0]["capabilities"]["streaming"], True)

    def test_non_stream_chat_shape_usage_and_parameters(self):
        status, _, body = self._json("/v1/chat/completions", {
            "model": "test-model",
            "messages": [{"role": "user", "content": "Sag Hallo"}],
            "max_tokens": 32, "temperature": 0.0, "stream": False,
        })
        self.assertEqual(status, 200)
        self.assertEqual(body["object"], "chat.completion")
        self.assertEqual(body["model"], "test-model")
        choice = body["choices"][0]
        self.assertEqual(choice["message"], {"role": "assistant", "content": "Hallo Welt"})
        self.assertEqual(choice["finish_reason"], "stop")
        self.assertEqual(body["usage"], {
            "prompt_tokens": 12,
            "completion_tokens": 4,
            "total_tokens": 16,
            "prompt_tokens_details": {"cached_tokens": 0},
        })
        call = self.engine.calls[0]
        self.assertEqual(call[0], "generate")
        self.assertEqual(call[2]["max_tokens"], 32)
        self.assertEqual(call[2]["temperature"], 0.0)

    def test_streaming_sse_preserves_deltas_and_finish_reason(self):
        status, headers, raw = self._request("/v1/chat/completions", {
            "model": "test-model",
            "messages": [{"role": "user", "content": "Sag Hallo"}],
            "max_tokens": 16, "stream": True,
        })
        self.assertEqual(status, 200)
        self.assertTrue(headers["Content-Type"].startswith("text/event-stream"))
        lines = [line for line in raw.decode().splitlines() if line.startswith("data: ")]
        self.assertEqual(lines[-1], "data: [DONE]")
        chunks = [json.loads(line[6:]) for line in lines[:-1]]
        content = "".join(chunk["choices"][0]["delta"].get("content", "") for chunk in chunks)
        self.assertEqual(content, "Hallo")
        self.assertEqual(chunks[-1]["choices"][0]["finish_reason"], "stop")
        self.assertEqual(self.engine.calls[0][0], "stream")

    def test_tool_call_is_parsed_into_openai_shape_both_modes(self):
        self.engine.text = '<|python_tag|>{"name": "get_weather", "parameters": {"city": "Berlin"}}'
        tools = [{"type": "function", "function": {
            "name": "get_weather", "description": "Weather",
            "parameters": {"type": "object", "properties": {"city": {"type": "string"}}},
        }}]
        status, _, body = self._json("/v1/chat/completions", {
            "model": "test-model",
            "messages": [{"role": "user", "content": "Wetter in Berlin?"}],
            "tools": tools, "max_tokens": 32, "stream": False,
        })
        self.assertEqual(status, 200)
        choice = body["choices"][0]
        self.assertEqual(choice["finish_reason"], "tool_calls")
        self.assertEqual(choice["message"]["content"], "")
        call = choice["message"]["tool_calls"][0]
        self.assertEqual(call["type"], "function")
        self.assertEqual(call["function"]["name"], "get_weather")
        self.assertEqual(json.loads(call["function"]["arguments"]), {"city": "Berlin"})
        self.assertEqual(self.engine.calls[0][2]["tools"], tools)

        status, _, raw = self._request("/v1/chat/completions", {
            "model": "test-model",
            "messages": [{"role": "user", "content": "Wetter in Berlin?"}],
            "tools": tools, "max_tokens": 32, "stream": True,
        })
        self.assertEqual(status, 200)
        lines = [line for line in raw.decode().splitlines() if line.startswith("data: ")]
        chunks = [json.loads(line[6:]) for line in lines[:-1]]
        self.assertNotIn("<|python_tag|>", raw.decode())
        tool_calls = [tc for chunk in chunks
                      for tc in chunk["choices"][0]["delta"].get("tool_calls", [])]
        self.assertEqual(tool_calls[0]["function"]["name"], "get_weather")
        self.assertEqual(chunks[-1]["choices"][0]["finish_reason"], "tool_calls")

    def test_image_content_is_rejected_before_generation(self):
        status, headers, body = self._json("/v1/chat/completions", {
            "model": "test-model",
            "messages": [{"role": "user", "content": [
                {"type": "text", "text": "Was steht hier?"},
                {"type": "image_url", "image_url": {"url": "data:image/png;base64,AA=="}},
            ]}],
        })
        self.assertEqual(status, 400)
        self.assertEqual(body["error"]["code"], "unsupported_content")
        self.assertEqual(headers["X-Fluxibri-Error-Code"], "unsupported_content")
        self.assertEqual(self.engine.calls, [])

    def test_context_error_before_stream_is_json_400(self):
        self.engine.error = server.ContextLengthError(5000, 4096)
        for stream in (False, True):
            with self.subTest(stream=stream):
                status, headers, body = self._json("/v1/chat/completions", {
                    "model": "test-model",
                    "messages": [{"role": "user", "content": "lang"}],
                    "max_tokens": 8, "stream": stream,
                })
                self.assertEqual(status, 400)
                self.assertEqual(body["error"]["code"], "context_length_exceeded")
                self.assertEqual(headers["X-Fluxibri-Error-Code"], "context_length_exceeded")

    def test_request_limits_and_validation_are_structured(self):
        status, headers, body = self._json("/v1/chat/completions", {
            "messages": [{"role": "user", "content": "x" * 4000}],
        })
        self.assertEqual(status, 413)
        self.assertEqual(body["error"]["code"], "request_too_large")
        self.assertEqual(headers["X-Fluxibri-Error-Code"], "request_too_large")
        status, _, body = self._json("/v1/chat/completions", {"messages": []})
        self.assertEqual(status, 400)
        self.assertEqual(body["error"]["code"], "invalid_request")
        status, _, body = self._json("/v1/chat/completions", {
            "messages": [{"role": "user", "content": "x"}], "max_tokens": 0})
        self.assertEqual(status, 400)
        self.assertEqual(body["error"]["code"], "invalid_max_tokens")
        status, _, body = self._json("/v1/unknown")
        self.assertEqual(status, 404)

    def test_vision_engine_accepts_inline_images_and_rejects_remote_urls(self):
        self.engine.supports_vision = True
        status, _, health = self._json("/healthz")
        self.assertTrue(health["capabilities"]["vision"])
        status, _, body = self._json("/v1/chat/completions", {
            "model": "test-model",
            "messages": [{"role": "user", "content": [
                {"type": "text", "text": "Beschreibe das Bild."},
                {"type": "image_url", "image_url": {
                    "url": "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/"}},
            ]}],
            "max_tokens": 8,
        })
        self.assertEqual(status, 200)
        call = self.engine.calls[0]
        self.assertIsInstance(call[1][0]["content"], list)
        status, headers, body = self._json("/v1/chat/completions", {
            "model": "test-model",
            "messages": [{"role": "user", "content": [
                {"type": "image_url", "image_url": {"url": "https://example.test/a.png"}}]}],
        })
        self.assertEqual(status, 400)
        self.assertEqual(body["error"]["code"], "unsupported_content")
        self.assertEqual(headers["X-Fluxibri-Error-Code"], "unsupported_content")

    def test_logit_bias_is_forwarded_and_validated(self):
        status, _, body = self._json("/v1/chat/completions", {
            "model": "test-model",
            "messages": [{"role": "user", "content": "Hallo"}],
            "logit_bias": {"258882": -100, "258883": -100},
            "max_tokens": 8,
        })
        self.assertEqual(status, 200)
        self.assertEqual(self.engine.calls[0][2]["logit_bias"],
                         {258882: -100.0, 258883: -100.0})
        for bias in ({"abc": -100}, {"1": "bad"}, {"1": True}):
            with self.subTest(bias=bias):
                status, _, body = self._json("/v1/chat/completions", {
                    "model": "test-model",
                    "messages": [{"role": "user", "content": "Hallo"}],
                    "logit_bias": bias,
                })
                self.assertEqual(status, 400)
                self.assertEqual(body["error"]["code"], "invalid_logit_bias")

    def test_context_token_count_endpoints(self):
        status, _, body = self._json("/v1/chat/completions/input_tokens", {
            "model": "test-model",
            "messages": [{"role": "user", "content": "Hallo Welt"}],
        })
        self.assertEqual(status, 200)
        self.assertEqual(body, {"input_tokens": 7})
        status, _, body = self._json("/v1/responses/input_tokens", {
            "model": "test-model",
            "instructions": "Sei kurz.",
            "input": [{"role": "user", "content": [
                {"type": "input_text", "text": "Hallo Welt"}]}],
        })
        self.assertEqual(status, 200)
        self.assertEqual(body, {"input_tokens": 7})
        messages = self.engine.calls[-1][1]
        self.assertEqual(messages[0], {"role": "system", "content": "Sei kurz."})
        self.assertEqual(messages[1]["content"], "Hallo Welt")

    def test_vision_rejects_more_than_one_image(self):
        self.engine.supports_vision = True
        image = {"type": "image_url", "image_url": {
            "url": "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/"}}
        status, _, body = self._json("/v1/chat/completions", {
            "model": "test-model",
            "messages": [{"role": "user", "content": [
                {"type": "text", "text": "Vergleiche."}, image, image]}],
        })
        self.assertEqual(status, 400)
        self.assertEqual(body["error"]["code"], "unsupported_content")
        self.assertEqual(self.engine.calls, [])

    def test_thinking_controls_are_merged_into_template_kwargs(self):
        status, _, _ = self._json("/v1/chat/completions", {
            "model": "test-model",
            "messages": [{"role": "user", "content": "Hallo"}],
            "chat_template_kwargs": {"enable_thinking": True},
            "reasoning_effort": "none",
            "max_tokens": 8,
        })
        self.assertEqual(status, 200)
        self.assertEqual(self.engine.calls[0][2]["chat_template_kwargs"],
                         {"enable_thinking": True, "reasoning_effort": "none",
                          "reasoning_strength": "none"})
        status, _, _ = self._json("/v1/chat/completions", {
            "model": "test-model",
            "messages": [{"role": "user", "content": "Hallo"}],
            "enable_thinking": False,
            "max_tokens": 8,
        })
        self.assertEqual(status, 200)
        self.assertEqual(self.engine.calls[-1][2]["chat_template_kwargs"],
                         {"enable_thinking": False})
        status, _, _ = self._json("/v1/responses/input_tokens", {
            "model": "test-model",
            "input": [{"role": "developer", "content": "Sei kurz."},
                      {"role": "user", "content": "Hallo"}],
            "enable_thinking": False,
        })
        self.assertEqual(status, 200)
        self.assertEqual(self.engine.calls[-1][2]["chat_template_kwargs"],
                         {"enable_thinking": False})
        self.assertEqual(self.engine.calls[-1][1][0]["role"], "system")

    def test_adapter_tool_parser_converts_gemma_calls(self):
        from types import SimpleNamespace, ModuleType
        from unittest import mock
        engine = object.__new__(server.UnslothEngine)
        engine._tool_module = SimpleNamespace()
        fake_extractor = ModuleType("mlx_vlm.tools.extractor")
        fake_extractor.process_tool_calls = lambda text, module, tools: SimpleNamespace(
            calls=[{"name": "power_status", "parameters": {}}], remaining_text="")
        packages = {
            "mlx_vlm": ModuleType("mlx_vlm"),
            "mlx_vlm.tools": ModuleType("mlx_vlm.tools"),
            "mlx_vlm.tools.extractor": fake_extractor,
        }
        tools = [{"type": "function", "function": {
            "name": "power_status", "parameters": {"type": "object", "properties": {}}}}]
        with mock.patch.dict(sys.modules, packages):
            content, calls = engine.parse_tool_calls(
                "<|tool_call>call:power_status{}<tool_call|>", tools)
        self.assertEqual(content, "")
        self.assertEqual(calls[0]["function"]["name"], "power_status")
        self.assertEqual(calls[0]["function"]["arguments"], "{}")

    def test_vendor_imports_stay_in_the_unsloth_adapter(self):
        contract = (SERVER.parent / "worker_contract.py").read_text(encoding="utf-8")
        entrypoint = SERVER.read_text(encoding="utf-8")
        trainer = (ROOT / "scripts" / "unsloth_train.py").read_text(encoding="utf-8")
        adapter = (SERVER.parent / "unsloth_mlx.py").read_text(encoding="utf-8")
        vendor = r"(?m)^\s*(?:from|import)\s+(?:unsloth|unsloth_zoo|mlx|mlx_vlm|PIL|datasets|torch|transformers)\b"
        for name, source in (("contract", contract), ("entrypoint", entrypoint),
                             ("trainer", trainer)):
            with self.subTest(name=name):
                self.assertNotRegex(source, vendor)
        self.assertIn("from unsloth import FastLanguageModel", adapter)
        self.assertIn("from unsloth_zoo.mlx.trainer", adapter)
        self.assertIn("from PIL import Image", adapter)

    def test_tool_parser_fallback_keeps_plain_text_when_no_tool_matches(self):
        content, calls = server.parse_tool_calls("einfach nur Text", [{
            "type": "function", "function": {"name": "known"}}])
        self.assertEqual(content, "einfach nur Text")
        self.assertEqual(calls, [])
        content, calls = server.parse_tool_calls(
            '{"name": "known", "parameters": {"x": 1}}',
            [{"type": "function", "function": {"name": "known"}}])
        self.assertEqual(content, "")
        self.assertEqual(calls[0]["function"]["name"], "known")
        self.assertEqual(json.loads(calls[0]["function"]["arguments"]), {"x": 1})

    def test_unsloth_mlx_imports_context_length_error_and_raises_it(self):
        import importlib.util

        spec = importlib.util.spec_from_file_location(
            "unsloth_mlx_test_mod", SERVER.parent / "unsloth_mlx.py"
        )
        mod = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(mod)
        engine = object.__new__(mod.UnslothEngine)
        engine.supports_vision = False
        engine.max_seq_length = 10
        engine._render_prompt = lambda *_a, **_kw: "prompt"
        engine._count_prompt = lambda _p: 25
        with self.assertRaises(mod.ContextLengthError):
            engine._prepare([{"role": "user", "content": "hi"}], None, None)


if __name__ == "__main__":
    unittest.main()
