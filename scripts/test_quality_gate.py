"""Quality-gate tests against a local fake OpenAI endpoint."""

import contextlib
import io
import json
import os
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path
import tempfile
import threading
import unittest
from unittest.mock import patch

import quality_gate as gate


class _Handler(BaseHTTPRequestHandler):
    flip = False
    count_offset = 0

    def log_message(self, *args):
        pass

    def do_POST(self):
        length = int(self.headers.get("Content-Length", "0"))
        body = json.loads(self.rfile.read(length) or b"{}")
        prompt = " ".join(str(message.get("content", ""))
                          for message in body.get("messages", []))
        answer = ("GEDREHT " if self.server.flip else "ANTWORT ") + prompt[:12]
        logprobs = None
        if body.get("logprobs") and not self.server.omit_logprobs:
            content = []
            for index, token in enumerate(answer.split(" ")):
                content.append({
                    "token": token,
                    "logprob": -0.1 * (index + 1),
                    "top_logprobs": [
                        {"token": token, "logprob": -0.1 * (index + 1)},
                        {"token": "KONSTANT",
                         "logprob": -0.5 if self.server.flip_tops else -2.0},
                    ]})
            logprobs = {"content": content}
        payload = {
            "choices": [{"message": {"role": "assistant", "content": answer},
                         "finish_reason": "stop", "logprobs": logprobs}],
            "usage": {"prompt_tokens": len(prompt) + self.server.count_offset,
                      "completion_tokens": len(answer)},
        }
        data = json.dumps(payload).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)


class _Server:
    def __init__(self):
        self.httpd = HTTPServer(("127.0.0.1", 0), _Handler)
        self.httpd.flip = False
        self.httpd.flip_tops = False
        self.httpd.omit_logprobs = False
        self.httpd.count_offset = 0
        self.thread = threading.Thread(target=self.httpd.serve_forever, daemon=True)
        self.thread.start()

    @property
    def url(self):
        return "http://127.0.0.1:%d" % self.httpd.server_port

    def close(self):
        self.httpd.shutdown()
        self.httpd.server_close()
        self.thread.join(timeout=2)


def _quiet(call, *args):
    with contextlib.redirect_stdout(io.StringIO()), \
            contextlib.redirect_stderr(io.StringIO()):
        return call(*args)


class QualityGateTests(unittest.TestCase):
    def setUp(self):
        self.server = _Server()
        self.addCleanup(self.server.close)
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name)
        self.panel = self.root / "panel.jsonl"
        self.panel.write_text(
            json.dumps({"id": "a", "prompt": "Erste ausreichend lange Frage"}) + "\n" +
            json.dumps({"id": "b", "prompt": "Zweite ausreichend lange Frage"}) + "\n",
            encoding="utf-8")
        self.baseline = self.root / "baseline.json"

    def _args(self, action, *extra, threshold="8"):
        return ["--url", self.server.url, "--model", "probe",
                "--panel", str(self.panel), "--min-prompt-tokens", threshold,
                "--max-tokens", "8", action, str(self.baseline), *extra]

    def test_record_then_check_is_identical(self):
        self.assertEqual(_quiet(gate.main, self._args("--record")), 0)
        self.assertTrue(self.baseline.exists())
        self.assertEqual(_quiet(gate.main, self._args("--check")), 0)
        saved = json.loads(self.baseline.read_text())
        self.assertEqual(saved["schema"], 1)
        self.assertEqual([item["id"] for item in saved["items"]], ["a", "b"])

    def test_record_uses_gate_config_without_an_endpoint_flag(self):
        config = self.root / "config.json"
        config.write_text(json.dumps({"runtime": {"gate_url": self.server.url}}), encoding="utf-8")
        args = self._args("--record")[2:]
        with patch.dict(os.environ, {"FLUXIBRI_CONFIG": str(config)}, clear=True):
            self.assertEqual(_quiet(gate.main, args), 0)
        saved = json.loads(self.baseline.read_text())
        self.assertEqual(saved["endpoint"], self.server.url + "/v1/chat/completions")

    def test_changed_output_fails_the_check(self):
        self.assertEqual(_quiet(gate.main, self._args("--record")), 0)
        self.server.httpd.flip = True
        self.assertEqual(_quiet(gate.main, self._args("--check")), 1)

    def test_changed_tokenization_fails_the_check(self):
        self.assertEqual(_quiet(gate.main, self._args("--record")), 0)
        self.server.httpd.count_offset = 1
        self.assertEqual(_quiet(gate.main, self._args("--check")), 1)

    def test_logprob_baseline_is_remembered_and_checked(self):
        self.assertEqual(_quiet(gate.main, self._args("--record", "--logprobs")), 0)
        saved = json.loads(self.baseline.read_text())
        self.assertTrue(saved["logprobs"])
        self.assertIn("logprobs", saved["items"][0])
        # --logprobs is not repeated: the baseline itself turns it on.
        self.assertEqual(_quiet(gate.main, self._args("--check")), 0)

    def test_topk_shift_fails_the_kl_gate_with_identical_text(self):
        self.assertEqual(_quiet(gate.main, self._args("--record", "--logprobs")), 0)
        self.server.httpd.flip_tops = True
        self.assertEqual(
            _quiet(gate.main, self._args("--check", "--max-kl", "0.0001")), 1)
        # Without a threshold the text hash still passes: KL is the second layer.
        self.assertEqual(_quiet(gate.main, self._args("--check")), 0)

    def test_a_server_without_logprobs_only_checks_the_text(self):
        self.server.httpd.omit_logprobs = True
        self.assertEqual(_quiet(gate.main, self._args("--record", "--logprobs")), 0)
        self.assertEqual(
            _quiet(gate.main, self._args("--check", "--max-kl", "0.0")), 0)

    def test_probability_metrics_are_empty_on_the_chosen_token_alone(self):
        expected = [{"token": "a", "logprob": -0.5, "top": []}]
        actual = [{"token": "a", "logprob": -0.7, "top": []}]
        metrics = gate.probability_metrics(expected, actual)
        self.assertAlmostEqual(metrics["nll_delta"], 0.2)
        self.assertIsNone(metrics["kl"])

    def test_short_panel_is_refused_unless_explicit(self):
        self.assertEqual(_quiet(gate.main, self._args("--record", threshold="1000")), 2)
        self.assertFalse(self.baseline.exists())
        self.assertEqual(
            _quiet(gate.main, self._args("--record", "--allow-short-panel",
                                         threshold="1000")), 0)

    def test_panel_formats_and_validation(self):
        text = self.root / "panel.txt"
        text.write_text("Eine ganze Datei als ein Prompt", encoding="utf-8")
        items = gate.load_panel(text)
        self.assertEqual(len(items), 1)
        self.assertEqual(items[0]["messages"][0]["content"],
                         "Eine ganze Datei als ein Prompt")
        bad = self.root / "bad.jsonl"
        bad.write_text(json.dumps({"id": "x", "prompt": ""}) + "\n", encoding="utf-8")
        with self.assertRaises(gate.GateError):
            gate.load_panel(bad)

    def test_endpoint_accepts_base_v1_or_full_path(self):
        self.assertEqual(gate.chat_endpoint("http://h:1"),
                         "http://h:1/v1/chat/completions")
        self.assertEqual(gate.chat_endpoint("http://h:1/v1"),
                         "http://h:1/v1/chat/completions")
        self.assertEqual(gate.chat_endpoint("http://h:1/v1/chat/completions"),
                         "http://h:1/v1/chat/completions")


if __name__ == "__main__":
    unittest.main()
