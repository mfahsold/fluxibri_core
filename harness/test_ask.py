import contextlib
import io
import json
import os
from pathlib import Path
import shutil
import socket
import tempfile
import threading
import unittest
from unittest import mock

import ask
from ask import friendly

# Operator calibration is home-directory data; tests stay hermetic.
ask.load_calibration = lambda: {}


class FriendlyTest(unittest.TestCase):
    """The refusals a person reads must be one honest sentence each."""

    def test_power_refusal_names_the_sun_and_the_wait(self):
        text = friendly(503, {"error": {"type": "power", "message": "not enough surplus"}},
                        {"Retry-After": "900"})
        self.assertIn("Sonnenstrom", text)
        self.assertIn("15 Minuten", text)

    def test_budget_refusal_is_not_a_sun_refusal(self):
        text = friendly(503, {"error": {"type": "power_budget",
                                        "message": "background energy budget spent for today"}},
                        {"Retry-After": "3600"})
        self.assertIn("Budget", text)
        self.assertNotIn("Sonnenstrom", text)

    def test_answer_is_the_content(self):
        text = friendly(200, {"choices": [{"message": {"content": "Hallo!"}}]}, {})
        self.assertEqual(text, "Hallo!")

    def test_session_and_busy(self):
        self.assertIn("Sprachanfrage", friendly(403, {"error": {"type": "session",
                                                                "message": "no voice channel"}}, {}))
        self.assertIn("schon jemand", friendly(429, {"error": {"type": "session",
                                                              "message": "x"}}, {"Retry-After": "30"}))

    def test_empty_content_says_so(self):
        text = friendly(200, {"choices": [{"message": {"content": ""}}]}, {})
        self.assertIn("leere Antwort", text)


class SharedMemoryTest(unittest.TestCase):
    """The front door uses the loop's memory: facts ride above the question,
    every answered question becomes one episode in the shared journal."""

    def setUp(self):
        self.dir = tempfile.mkdtemp()
        self.addCleanup(shutil.rmtree, self.dir, True)
        self.seen = {}
        self.answer = "Es scheint Sonne auf den Speicher."

        def fake_post(base, question, timeout=90, model=None, required_tier=""):
            self.seen["question"] = question
            return 200, {"choices": [{"message": {"content": self.answer}}]}, {}

        self.original_post = ask.post_chat
        ask.post_chat = fake_post
        self.addCleanup(setattr, ask, "post_chat", self.original_post)
        self.previous_env = os.environ.get("FLUXIBRI_MEMORY")
        os.environ["FLUXIBRI_MEMORY"] = self.dir
        self.addCleanup(self._restore_env)

    def _restore_env(self):
        if self.previous_env is None:
            os.environ.pop("FLUXIBRI_MEMORY", None)
        else:
            os.environ["FLUXIBRI_MEMORY"] = self.previous_env

    def ask(self, *argv):
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            code = ask.main(["--runner", "chat", "--url", "http://x", *argv])
        return code, out.getvalue()

    def journal(self):
        path = os.path.join(self.dir, "journal.jsonl")
        if not os.path.exists(path):
            return []
        with open(path, encoding="utf-8") as handle:
            return [json.loads(line) for line in handle.read().strip().splitlines()]

    def test_one_answered_question_becomes_one_episode(self):
        code, text = self.ask("Wie wird das Wetter?")
        self.assertEqual(code, 0)
        self.assertEqual(text.strip(), self.answer)
        rows = self.journal()
        self.assertEqual(len(rows), 1)
        self.assertEqual(rows[0]["prompt"], "Wie wird das Wetter?")
        self.assertEqual(rows[0]["kind"], "ask")
        self.assertIn(rows[0]["summary"], self.answer)

    def test_a_live_fact_rides_above_the_question_verbatim(self):
        with open(os.path.join(self.dir, "facts.jsonl"), "w", encoding="utf-8") as handle:
            handle.write(json.dumps({"text": "Die Haustür ist blau",
                                     "valid_from": 1, "valid_to": None}) + "\n")
        self.ask("Wie ist die Tür?")
        self.assertIn("[global context]", self.seen["question"])
        self.assertIn("Haustür ist blau", self.seen["question"])
        self.assertTrue(self.seen["question"].endswith("Wie ist die Tür?"))

    def test_no_memory_means_nothing_was_asked_and_nothing_was_kept(self):
        self.ask("--no-memory", "Was ist?")
        self.assertEqual(self.seen["question"], "Was ist?")
        self.assertEqual(self.journal(), [])

    def test_a_refusal_is_not_a_memory_worth_having(self):
        def refuse(base, question, timeout=90, model=None, required_tier=""):
            return 503, {"error": {"type": "power", "message": "no"}}, {"Retry-After": "60"}
        original = ask.post_chat
        ask.post_chat = refuse
        self.addCleanup(setattr, ask, "post_chat", original)
        code, text = self.ask("Und jetzt?")
        self.assertEqual(code, 1)
        self.assertIn("Sonnenstrom", text)
        self.assertEqual(self.journal(), [])


class RoutingTest(unittest.TestCase):
    """`make ask MOD=…` is a promise the plumbing must keep: the name goes
    into the request body (naming is routing), the timeout is the caller's,
    and a channel nobody answers gets one honest sentence."""

    def serve(self, handler):
        import http.server

        class Server(http.server.BaseHTTPRequestHandler):
            def do_POST(self):
                length = int(self.headers.get("Content-Length", 0))
                body = json.loads(self.rfile.read(length))
                handler(body)
                payload = json.dumps({"choices": [{"message": {"content": "ok"}}]}).encode()
                self.send_response(200)
                self.send_header("Content-Type", "application/json")
                self.end_headers()
                self.wfile.write(payload)

            def log_message(self, *a):
                pass

        httpd = http.server.HTTPServer(("127.0.0.1", 0), Server)
        thread = threading.Thread(target=httpd.serve_forever, daemon=True)
        thread.start()

        def close_server():
            httpd.shutdown()
            httpd.server_close()
            thread.join(timeout=1)

        self.addCleanup(close_server)
        return "http://127.0.0.1:%d" % httpd.server_address[1]

    def test_default_timeout_matches_powergate_text_deadline(self):
        seen = {}
        base = self.serve(seen.update)
        ask.post_chat(base, "frage")
        self.assertEqual(ask.DEFAULT_CHAT_TIMEOUT, 600.0)

    def test_named_model_rides_in_the_body(self):
        seen = {}
        base = self.serve(seen.update)
        status, payload, headers = ask.post_chat(
            base, "frage", timeout=5, model="omarchy:qwen3-4b-llamacpp")
        self.assertEqual(status, 200)
        self.assertEqual(seen["model"], "omarchy:qwen3-4b-llamacpp")
        self.assertEqual(seen["messages"][0]["role"], "system")
        self.assertIn("vollständigen Beispielcode", seen["messages"][0]["content"])
        self.assertIn("auch für 3D-Spiele", seen["messages"][0]["content"])

    def test_unnamed_ask_names_nothing(self):
        seen = {}
        base = self.serve(seen.update)
        ask.post_chat(base, "frage", timeout=5)
        self.assertNotIn("model", seen)
        self.assertEqual(seen["messages"][0]["role"], "system")

    def test_required_tier_is_sent_as_a_gate_header(self):
        captured = {}

        class FakeResponse:
            status = 200

            def read(self):
                return b'{"choices":[{"message":{"content":"ok"}}]}'

            def __enter__(self):
                return self

            def __exit__(self, *args):
                return False

        def fake_urlopen(request, timeout=None):
            captured.update({key.lower(): value
                             for key, value in request.header_items()})
            return FakeResponse()

        with mock.patch.object(ask.urllib.request, "urlopen", fake_urlopen):
            ask.post_chat("http://gate", "frage", required_tier="large")
        self.assertEqual(captured.get("x-required-tier"), "large")

    def test_a_heavy_question_leaves_placement_to_the_gate(self):
        seen = {}

        def fake_post(base, question, timeout=90, model=None, required_tier=""):
            seen.update(model=model, required_tier=required_tier)
            return 200, {"choices": [{"message": {"content": "ok"}}]}, {}

        original = ask.post_chat
        ask.post_chat = fake_post
        self.addCleanup(setattr, ask, "post_chat", original)
        with contextlib.redirect_stdout(io.StringIO()):
            code = ask.main(["--runner", "chat", "--no-memory",
                             "Ich brauche ein Dossier über Fusion"])
        self.assertEqual(code, 0)
        self.assertIsNone(seen["model"])
        self.assertEqual(seen["required_tier"], "large")

    def test_a_small_question_prefers_the_configured_small_model(self):
        seen = {}

        def fake_post(base, question, timeout=90, model=None, required_tier=""):
            seen.update(model=model, required_tier=required_tier)
            return 200, {"choices": [{"message": {"content": "ok"}}]}, {}

        original = ask.post_chat
        ask.post_chat = fake_post
        self.addCleanup(setattr, ask, "post_chat", original)
        with contextlib.redirect_stdout(io.StringIO()):
            code = ask.main(["--runner", "chat", "--no-memory",
                             "Wie spät ist es?"])
        self.assertEqual(code, 0)
        self.assertEqual(seen["model"], "fluxibri-small")
        self.assertEqual(seen["required_tier"], "small")

    def test_the_ask_prompt_names_the_web_tools_instead_of_forbidding_them(self):
        self.assertIn("web_search", ask.SYSTEM_PROMPT)
        self.assertIn("web_fetch", ask.SYSTEM_PROMPT)
        self.assertNotIn("nur Informationen, die in der Anfrage", ask.SYSTEM_PROMPT)

    def test_pi_runner_uses_the_interactive_gate_profile(self):
        from pi_adapter import PiRpcSession
        with mock.patch("pi_adapter.PiRpcSession") as session_type, \
                mock.patch.object(ask, "FluxibriToolbox") as toolbox_type:
            session = session_type.return_value.__enter__.return_value
            session.prompt.return_value = {"text": "Pi antwortet lokal."}
            out = io.StringIO()
            with contextlib.redirect_stdout(out):
                code = ask.main(["--runner", "pi", "--no-memory", "--url",
                                 "http://127.0.0.1:8091", "--model", "bonsai-9b", "Hallo?"])
        self.assertEqual(code, 0)
        self.assertIn("Pi antwortet lokal", out.getvalue())
        self.assertEqual(session_type.call_args.kwargs["job_class"], "interactive")
        self.assertEqual(session_type.call_args.kwargs["model"], "bonsai-9b")
        from fluxibri.tools import FLUXIBRI_TOOL_NAMES
        self.assertEqual(
            session_type.call_args.kwargs["tools"],
            tuple(name for name in FLUXIBRI_TOOL_NAMES
                  if not name.startswith("memory_")))
        session.prompt.assert_called_once_with("Hallo?", required_tier="")
        self.assertIs(toolbox_type.call_args.kwargs["grounded_web"], True)

    def test_pi_power_refusal_is_not_retried_as_direct_chat(self):
        from pi_adapter import PiError
        with mock.patch("pi_adapter.PiRpcSession") as session_type:
            session = session_type.return_value.__enter__.return_value
            session.prompt.side_effect = PiError("insufficient surplus", status=503,
                                                 retry_after="900")
            out = io.StringIO()
            with contextlib.redirect_stdout(out):
                code = ask.main(["--runner", "pi", "--no-memory", "Sonne?"])
        self.assertEqual(code, 1)
        self.assertIn("Sonnenstrom", out.getvalue())
        self.assertIn("15 Minuten", out.getvalue())
        self.assertFalse(session_type.called is False)
        session.prompt.assert_called_once_with(
            "Sonne?", required_tier="small", required_tool="power_status", prefer_small=True)

    def test_flags_from_the_command_line_reach_the_request(self):
        seen = {}

        def capture(base, question, timeout=90, model=None, required_tier=""):
            seen.update(base=base, timeout=timeout, model=model,
                        required_tier=required_tier)
            return 200, {"choices": [{"message": {"content": "ja"}}]}, {}

        original = ask.post_chat
        ask.post_chat = capture
        self.addCleanup(setattr, ask, "post_chat", original)
        with contextlib.redirect_stdout(io.StringIO()):
            code = ask.main(["--runner", "chat", "--no-memory", "--model", "omarchy:x",
                             "--timeout", "300", "Sonne?"])
        self.assertEqual(code, 0)
        self.assertEqual(seen["model"], "omarchy:x")
        self.assertEqual(seen["timeout"], 300.0)
        self.assertEqual(ask.DEFAULT_CHAT_TIMEOUT, 600.0)

    def test_a_dead_channel_reads_as_a_closed_lease(self):
        text = ask.friendly(502, {"error": {
            "type": "upstream", "message": "omarchy: Connection refused"}}, {})
        self.assertIn("Leas", text)
        self.assertIn("omarchy", text)

    def test_model_timeout_is_not_misreported_as_a_dead_gate(self):
        import urllib.error
        timeout = urllib.error.URLError("timed out")
        with mock.patch("urllib.request.urlopen", side_effect=timeout):
            status, payload, headers = ask.post_chat("http://127.0.0.1:8091", "Frage")
        self.assertEqual(status, 0)
        message = ask.friendly(status, payload, headers)
        self.assertIn("Zeitlimit überschritten", message)
        self.assertNotIn("Powergate ist nicht erreichbar", message)

    def test_unreachable_local_gate_is_friendly_and_never_falls_back(self):
        import urllib.error
        error = urllib.error.URLError(ConnectionRefusedError("connection refused"))
        with mock.patch("urllib.request.urlopen", side_effect=error):
            status, payload, headers = ask.post_chat("http://127.0.0.1:8091", "Frage")
        self.assertEqual(status, 0)
        message = ask.friendly(status, payload, headers)
        self.assertIn("lokale Powergate", message)
        self.assertIn("nicht erreichbar", message)
        self.assertNotIn("https://", message)


class ContinuedWorkTest(unittest.TestCase):
    def setUp(self):
        from fluxibri.api import ControlServer
        from fluxibri.config import default_config
        from fluxibri.service import SessionService

        temporary = tempfile.TemporaryDirectory(prefix="flx-ask-", dir="/tmp")
        self.addCleanup(temporary.cleanup)
        self.root = Path(temporary.name)
        self.notes = self.root / "notes"
        service = SessionService(self.root, config=default_config(),
                                 runtime_dir=self.root / "run",
                                 power_factory=mock.Mock(side_effect=AssertionError("voice lease")),
                                 runtime_factory=mock.Mock(side_effect=AssertionError("voice runtime")))
        self.service = service
        server = ControlServer(service.control_socket, service)
        thread = threading.Thread(target=server.serve_forever,
                                  kwargs={"poll_interval": 0.01}, daemon=True)
        thread.start()

        def stop():
            server.shutdown()
            server.server_close()
            thread.join(timeout=1)
            service.shutdown()

        self.addCleanup(stop)
        patchers = (
            mock.patch.object(ask, "default_socket", return_value=service.control_socket),
            mock.patch.dict(os.environ, {"NOTES_DIR": str(self.notes),
                                         "FLUXIBRI_MEMORY": str(self.root / "memory")}),
            mock.patch("pi_adapter.PiRpcSession"),
        )
        for patcher in patchers:
            self.addCleanup(patcher.stop)
            patched = patcher.start()
        self.pi_type = patched
        self.pi = self.pi_type.return_value.__enter__.return_value

    def tool(self, tool, args):
        path = self.pi_type.call_args.kwargs["tool_socket"]
        with socket.socket(socket.AF_UNIX) as connection:
            connection.settimeout(3)
            connection.connect(str(path))
            connection.sendall(json.dumps({"name": tool, "args": args}).encode() + b"\n")
            with connection.makefile("rb") as reply:
                return json.loads(reply.readline())

    def ask(self, *args):
        out, err = io.StringIO(), io.StringIO()
        with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            code = ask.main(["--runner", "pi", *args])
        return code, out.getvalue(), err.getvalue()

    def test_confirmed_search_survives_timeout_and_note_is_written_once(self):
        from pi_adapter import PiTimeout
        from fluxibri.tools import FluxibriToolbox

        evidence = "Quelle: https://example.com/iter\nITER ist ein Versuchskraftwerk."

        def research(prompt, **options):
            self.assertEqual(options["prepare_tool"], "web_search")
            self.assertTrue(self.tool("web_search", {"query": "ITER"})["is_error"])
            self.assertTrue(self.tool("note_write", {"text": "Keine bestätigte Quelle"})["is_error"])
            self.assertFalse(self.tool("web_search", {"query": "ITER"})["is_error"])
            raise PiTimeout("deadline")

        searches = mock.Mock(side_effect=["Keine Ergebnisse", evidence])
        self.pi.prompt.side_effect = research
        with mock.patch.object(ask, "FluxibriToolbox", side_effect=lambda **kwargs: (
                FluxibriToolbox(search_with_source_fn=searches, **kwargs))):
            code, _, progress = self.ask("Schreibe ein Dossier zum aktuellen Stand des ITER.")
        self.assertEqual(code, 1)
        self.assertIn("Quellen sind gespeichert", progress)
        original = self.service.list_sessions()[0]
        self.assertEqual(original["lifecycle"], "closed")
        snapshot = self.service.history(original["id"])["work_checkpoint"]
        self.assertEqual(snapshot["evidence"], evidence)
        self.assertEqual(snapshot["stage"], "researched")

        def write(prompt, **options):
            self.assertIn(evidence, prompt)
            self.assertEqual(options["required_tier"], "large")
            self.assertEqual(options["required_tool"], "note_write")
            self.assertNotIn("prepare_tool", options)
            self.assertTrue(self.tool("web_search", {"query": "ITER"})["is_error"])
            self.assertTrue(self.tool("note_write", {"text": " "})["is_error"])
            self.assertFalse(self.tool("note_write", {"name": "first", "text": "ITER."})["is_error"])
            self.assertTrue(self.tool("note_write", {"name": "second", "text": "Nochmal"})["is_error"])
            raise PiTimeout("no final model response")

        self.pi.prompt.side_effect = write
        code, answer, _ = self.ask("Setze das Dossier über ITER fort.")
        self.assertEqual(code, 0)
        self.assertEqual(searches.call_count, 2)
        files = list(self.notes.glob("*.md"))
        self.assertEqual(len(files), 1)
        self.assertEqual(files[0].read_text(encoding="utf-8"), "ITER.")
        self.assertIn(str(files[0]), answer)
        self.pi_type.reset_mock()
        code, answer, _ = self.ask("--resume", snapshot["id"])
        self.assertEqual(code, 0)
        self.assertIn(str(files[0]), answer)
        self.pi_type.assert_not_called()
        self.assertTrue(all(item["lifecycle"] == "closed" for item in self.service.list_sessions()))

    def test_no_memory_keeps_a_write_only_plan_inside_the_request(self):
        def write(prompt, **options):
            self.assertEqual(options["required_tool"], "note_write")
            self.assertNotIn("prepare_tool", options)
            self.assertFalse(self.tool("note_write", {"name": "plan", "text": "Ein Plan."})["is_error"])
            return {"text": "Eine unbelegte Angabe"}

        self.pi.prompt.side_effect = write
        code, answer, _ = self.ask("--no-memory", "Erstelle einen Bericht über die Gartenplanung.")
        self.assertEqual(code, 0)
        self.assertIn("plan.md", answer)
        self.assertNotIn("unbelegte Angabe", answer)
        self.assertEqual(self.service.list_sessions(), [])


if __name__ == "__main__":
    unittest.main()
