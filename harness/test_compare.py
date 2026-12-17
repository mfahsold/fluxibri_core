"""Tests for the multi-model comparison tool."""

import json
import sys
import tempfile
import threading
import unittest
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
sys.path.insert(0, str(Path(__file__).resolve().parent))

from compare import Answer, agreement, ask_all, ask_model, fleet_models, summarize


class Stub:
    """A tiny OpenAI-compatible chat server for the tests.

    ``behaviour`` maps a model name to ``(status, reply)``; models without
    an entry get the default reply.
    """

    def __init__(self, reply="pong", status=200, delay=0.0, behaviour=None):
        outer = self

        class Handler(BaseHTTPRequestHandler):
            protocol_version = "HTTP/1.1"

            def log_message(self, *args):
                pass

            def do_POST(self):
                length = int(self.headers.get("Content-Length", "0") or 0)
                body = json.loads(self.rfile.read(length).decode("utf-8"))
                model = body.get("model")
                outer.models.append(model)
                if outer.delay:
                    threading.Event().wait(outer.delay)
                model_status, model_reply = outer.behaviour.get(
                    model, (outer.status, outer.reply))
                if model_status != 200:
                    payload = json.dumps({"error": {"type": "busy"}}).encode("utf-8")
                    self.send_response(model_status)
                else:
                    payload = json.dumps({
                        "model": model,
                        "choices": [{"message": {"role": "assistant", "content": model_reply}}],
                        "usage": {"completion_tokens": 7, "prompt_tokens": 11},
                    }).encode("utf-8")
                    self.send_response(200)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(payload)))
                self.end_headers()
                self.wfile.write(payload)

        self.models = []
        self.reply = reply
        self.status = status
        self.delay = delay
        self.behaviour = behaviour or {}
        self.server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        self.port = self.server.server_address[1]
        self.thread = threading.Thread(target=self.server.serve_forever, daemon=True)
        self.thread.start()

    @property
    def url(self):
        return "http://127.0.0.1:%d/v1" % self.port

    def close(self):
        self.server.shutdown()
        self.server.server_close()


class CompareTest(unittest.TestCase):
    def setUp(self):
        self.stubs = []

    def tearDown(self):
        for stub in self.stubs:
            stub.close()

    def stub(self, **kwargs):
        stub = Stub(**kwargs)
        self.stubs.append(stub)
        return stub

    def test_one_answer_reports_time_and_tokens(self):
        stub = self.stub(reply="Berlin")
        answer = ask_model(stub.url, "small", "Hauptstadt?")
        self.assertTrue(answer.ok)
        self.assertEqual(answer.text, "Berlin")
        self.assertEqual(answer.completion_tokens, 7)
        self.assertEqual(answer.prompt_tokens, 11)
        self.assertEqual(stub.models, ["small"])

    def test_a_refusal_is_a_result_not_a_crash(self):
        stub = self.stub(status=429)
        answer = ask_model(stub.url, "small", "Hauptstadt?")
        self.assertFalse(answer.ok)
        self.assertIn("busy", answer.error)

    def test_a_dead_gate_is_a_result_not_a_crash(self):
        answer = ask_model("http://127.0.0.1:1/v1", "small", "Hauptstadt?")
        self.assertFalse(answer.ok)
        self.assertTrue(answer.error)

    def test_all_models_are_asked_even_when_one_fails(self):
        gate = self.stub(behaviour={"b": (503, "")})
        answers = ask_all(gate.url, ["a", "b"], "Hauptstadt?")
        self.assertEqual(len(answers), 2)
        self.assertEqual([answer.ok for answer in answers], [True, False])

    def test_the_report_counts_answers_and_failures(self):
        gate = self.stub(behaviour={"b": (500, "")})
        report = summarize(ask_all(gate.url, ["a", "b"], "Hauptstadt?"))
        self.assertEqual((report["asked"], report["answered"], report["failed"]), (2, 1, 1))
        self.assertEqual(report["fastest"], "a")
        self.assertEqual(report["slowest"], "a")

    def test_agreement_measures_shared_words(self):
        answers = [
            Answer(model="a", ok=True, text="Die Hauptstadt ist Berlin"),
            Answer(model="b", ok=True, text="Die Hauptstadt ist Berlin"),
        ]
        self.assertEqual(agreement(answers), 1.0)
        answers[1].text = "Something completely different here"
        self.assertLess(agreement(answers), 0.2)

    def test_agreement_needs_two_answers(self):
        self.assertEqual(agreement([Answer(model="a", ok=True, text="Berlin")]), 0.0)

    def test_the_candidates_come_from_the_gate(self):
        """The gate owns the channel table; the tool asks it."""
        class Channels(BaseHTTPRequestHandler):
            protocol_version = "HTTP/1.1"

            def log_message(self, *args):
                pass

            def do_GET(self):
                blob = json.dumps({"channels": [
                    {"name": "text", "capability": "text",
                     "models": ["big"]},
                    {"name": "idle", "capability": "text", "on_demand": True,
                     "models": ["sleeper"]},
                    {"name": "eye", "capability": "vision", "models": ["vision"]},
                ]}).encode("utf-8")
                self.send_response(200)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(blob)))
                self.end_headers()
                self.wfile.write(blob)

        server = ThreadingHTTPServer(("127.0.0.1", 0), Channels)
        self.addCleanup(server.server_close)
        self.addCleanup(server.shutdown)
        threading.Thread(target=server.serve_forever, daemon=True).start()
        base = "http://127.0.0.1:%d" % server.server_address[1]
        self.assertEqual(fleet_models(base), ["big"])

    def test_the_report_is_json_serialisable(self):
        good = self.stub(reply="Berlin")
        report = summarize(ask_all(good.url, ["a"], "Hauptstadt?"))
        self.assertEqual(json.loads(json.dumps(report))["answered"], 1)


if __name__ == "__main__":
    unittest.main()
