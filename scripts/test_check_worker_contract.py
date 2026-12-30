import json
import threading
import unittest
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

import check_worker_contract as probe


class StubHandler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def log_message(self, *args):
        pass

    def _json(self, payload, status=200):
        body = json.dumps(payload).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        if self.path == "/healthz":
            return self._json({"status": "ok"})
        if self.path == "/v1/models":
            return self._json({"data": [{"id": "stub"}]})
        return self._json({"error": {"message": "not found"}}, 404)

    def do_POST(self):
        raw = self.rfile.read(int(self.headers.get("Content-Length", "0")))
        body = json.loads(raw or b"{}")
        if self.path in ("/v1/chat/completions/input_tokens", "/v1/responses/input_tokens"):
            if not getattr(self.server, "token_supported", True):
                return self._json({"error": {"message": "not found"}}, 404)
            return self._json({"input_tokens": 3})
        messages = body.get("messages") or []
        if not messages:
            return self._json({"error": {"message": "messages required"}}, 400)
        content = messages[0].get("content")
        if isinstance(content, list) and any(part.get("type") == "image_url" for part in content):
            return self._json({"error": {"message": "text only", "code": "unsupported_content"}}, 400)
        if body.get("stream"):
            self.send_response(200)
            self.send_header("Content-Type", "text/event-stream")
            self.send_header("Connection", "close")
            self.end_headers()
            chunk = {"choices": [{"delta": {"content": "OK"}, "finish_reason": None}]}
            final = {"choices": [{"delta": {}, "finish_reason": "stop"}]}
            self.wfile.write(("data: " + json.dumps(chunk) + "\n\n").encode())
            self.wfile.write(("data: " + json.dumps(final) + "\n\n").encode())
            self.wfile.write(b"data: [DONE]\n\n")
            self.close_connection = True
            return
        if body.get("tools"):
            message = {"role": "assistant", "content": "", "tool_calls": [{
                "id": "call_1", "type": "function",
                "function": {"name": "get_weather", "arguments": "{\"city\":\"Berlin\"}"},
            }]}
            return self._json({"object": "chat.completion", "choices": [{
                "message": message, "finish_reason": "tool_calls"}],
                "usage": {"prompt_tokens": 1, "completion_tokens": 1, "total_tokens": 2}})
        return self._json({"object": "chat.completion", "choices": [{
            "message": {"role": "assistant", "content": "OK"}, "finish_reason": "stop"}],
            "usage": {"prompt_tokens": 1, "completion_tokens": 1, "total_tokens": 2}})


class ContractProbeTest(unittest.TestCase):
    def setUp(self):
        self.server = ThreadingHTTPServer(("127.0.0.1", 0), StubHandler)
        self.thread = threading.Thread(target=self.server.serve_forever, daemon=True)
        self.thread.start()
        self.base = "http://127.0.0.1:%d" % self.server.server_address[1]

    def tearDown(self):
        self.server.shutdown()
        self.server.server_close()
        self.thread.join(timeout=5)

    def test_probe_checks_contract_without_echoing_content(self):
        report = probe.check(self.base, model="stub", timeout=5, require_tools=True,
                             expect_text_only=True)
        self.assertTrue(report["ok"], report)
        self.assertTrue(report["checks"]["tools"])
        self.assertTrue(report["checks"]["token_count"])
        self.assertTrue(report["tool_calls_valid"])
        self.assertEqual(report["vision_error_code"], "unsupported_content")
        self.assertNotIn("OK", json.dumps(report))

    def test_llama_cpp_profile_accepts_unadvertised_token_endpoint(self):
        self.server.token_supported = False
        for spelling in ("llama-cpp", "llama.cpp", "dust"):
            with self.subTest(spelling=spelling):
                report = probe.check(self.base, model="stub", timeout=5,
                                     runtime=spelling)
                self.assertTrue(report["ok"], report)
                self.assertEqual(report["runtime"], "llama-cpp")
                self.assertFalse(report["token_count_supported"])
        tarkh = probe.check(self.base, model="stub", timeout=5, runtime="tarkh")
        self.assertTrue(tarkh["ok"], tarkh)
        self.assertEqual(tarkh["runtime"], "tarkh")
        for mlx_spelling in ("unsloth-mlx", "unsloth-core-mlx"):
            with self.subTest(spelling=mlx_spelling):
                strict = probe.check(self.base, model="stub", timeout=5,
                                     runtime=mlx_spelling)
                self.assertEqual(strict["runtime"], "unsloth-mlx")
                self.assertFalse(strict["ok"])
                self.assertFalse(strict["checks"]["token_count"])

    def test_missing_model_is_a_failed_check(self):
        report = probe.check(self.base, model="other", timeout=5)
        self.assertFalse(report["ok"])
        self.assertFalse(report["checks"]["models"])

    def test_tiny_png_is_valid_png_with_iend(self):
        import base64
        prefix = "data:image/png;base64,"
        self.assertTrue(probe.TINY_PNG.startswith(prefix))
        raw = base64.b64decode(probe.TINY_PNG[len(prefix):], validate=True)
        self.assertTrue(raw.startswith(b"\x89PNG\r\n\x1a\n"))
        self.assertTrue(raw.endswith(b"\x00\x00\x00\x00IEND\xaeB`\x82"))


if __name__ == "__main__":
    unittest.main()
