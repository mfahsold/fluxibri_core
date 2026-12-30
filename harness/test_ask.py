import contextlib
import base64
import io
import json
import time
import os
from pathlib import Path
import re
import shutil
import socket
import tempfile
import threading
import unittest
from unittest import mock

import ask
from ask import friendly

# Operator calibration, user config, and live burst swarm stay hermetic in unit tests.
_REAL_DEFAULT_CONFIGURED_MODEL = ask._default_configured_model
_REAL_MAYBE_RUN_BURST_SWARM = ask._maybe_run_burst_swarm
ask._default_configured_model = lambda: ask.AUTO_TEXT_MODEL
ask.load_calibration = lambda: {}
ask._maybe_run_burst_swarm = lambda *_a, **_kw: False
ask.append_ask_event = lambda *_a, **_kw: None


class FriendlyTest(unittest.TestCase):
    """The refusals a person reads must be one honest sentence each."""

    def test_power_refusal_names_the_sun_and_the_wait(self):
        text = friendly(503, {"error": {"type": "power", "message": "not enough surplus"}},
                        {"Retry-After": "900"})
        self.assertIn("solar surplus", text)
        self.assertIn("15 min", text)

    def test_budget_refusal_is_not_a_sun_refusal(self):
        text = friendly(503, {"error": {"type": "power_budget",
                                        "message": "background energy budget spent for today"}},
                        {"Retry-After": "3600"})
        self.assertIn("budget", text)
        self.assertNotIn("solar surplus", text)

    def test_answer_is_the_content(self):
        text = friendly(200, {"choices": [{"message": {"content": "Hallo!"}}]}, {})
        self.assertEqual(text, "Hallo!")

    def test_session_and_busy(self):
        self.assertIn("Voice request", friendly(403, {"error": {"type": "session",
                                                                "message": "no voice channel"}}, {}))
        self.assertIn("already running", friendly(429, {"error": {"type": "session",
                                                              "message": "x"}}, {"Retry-After": "30"}))

    def test_empty_content_says_so(self):
        text = friendly(200, {"choices": [{"message": {"content": ""}}]}, {})
        self.assertIn("no visible answer", text)

    def test_busy_and_context_refusals_name_the_next_step(self):
        busy = friendly(429, {"error": {"type": "capacity"}}, {"Retry-After": "30"})
        self.assertIn("busy", busy)
        self.assertIn("30", busy)
        self.assertIn("not sent", busy)
        context = friendly(413, {"error": {"type": "context_window"}}, {})
        self.assertIn("context window", context)
        self.assertIn("Shorten", context)

    def test_on_demand_loading_is_shown_as_starting_not_unreachable(self):
        text = friendly(503, {"error": {
            "type": "model_loading", "code": "model_loading", "loading": True,
            "retry_after_s": 5, "message": "still loading"}}, {"Retry-After": "5"})
        self.assertIn("starting on demand", text)
        self.assertIn("5 s", text)
        self.assertNotIn("unreachable", text)
        self.assertNotIn("Tailscale", text)

    def test_model_loading_keeps_retrying_across_a_cold_start_window(self):
        from fluxibri.gate_retry import retry_action

        loading = {"error": {"type": "model_loading", "code": "model_loading",
                             "loading": True, "retry_after_s": 5}}
        action = retry_action(503, loading, {"Retry-After": "5"}, attempt=0,
                              loading_started=None, now=100.0)
        self.assertEqual(action, {"loading": True, "loading_started": 100.0,
                                  "delay": 5.0})
        # More than three attempts are allowed while the model is loading.
        action = retry_action(503, loading, {"Retry-After": "5"}, attempt=10,
                              loading_started=100.0, now=160.0)
        self.assertTrue(action["loading"])
        self.assertEqual(action["delay"], 5.0)
        # The loading wait is bounded and then stops.
        self.assertIsNone(retry_action(503, loading, {"Retry-After": "5"}, attempt=20,
                                      loading_started=100.0, now=190.0))
        # Ordinary transient refusals keep the three-attempt budget.
        busy = {"error": {"type": "capacity"}}
        self.assertIsNone(retry_action(429, busy, {"Retry-After": "5"}, attempt=2,
                                       loading_started=None, now=100.0))

    def test_direct_chat_retries_loading_and_reports_progress(self):
        replies = [
            (503, {"error": {"type": "model_loading", "code": "model_loading",
                             "loading": True, "retry_after_s": 5}}, {"Retry-After": "5"}),
            (200, {"choices": [{"message": {"content": "Hallo!"}}]}, {}),
        ]
        err = io.StringIO()
        with mock.patch.object(ask, "post_chat", side_effect=replies), \
                mock.patch.object(ask.time, "sleep") as sleep, \
                contextlib.redirect_stderr(err):
            status, payload, headers = ask._post_chat_retry(
                "http://127.0.0.1:8091", "Hallo?", timeout=30, progress=True)
        self.assertEqual(status, 200)
        self.assertEqual(payload["choices"][0]["message"]["content"], "Hallo!")
        sleep.assert_called_once_with(5.0)
        self.assertIn("starting on demand", err.getvalue())
        self.assertIn("5s", err.getvalue())


class VisionAskTest(unittest.TestCase):
    def test_describing_an_attachment_sends_pixels_without_a_text_tool(self):
        png = base64.b64decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJ"
                               "AAAADUlEQVQIHWP4z8DwHwAFgAI/ScLttAAAAABJRU5ErkJggg==")
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "attached image.png"
            path.write_bytes(png)
            receipt = Path(directory) / "receipt.json"
            response = (200, {"choices": [{"message": {"content": "Ein rotes Bild."}}]},
                        {"X-Power-Model": "local-vision"})
            with mock.patch.object(ask, "post_chat", return_value=response) as post, \
                    mock.patch.object(ask.documents, "extract") as ocr, \
                    contextlib.redirect_stdout(io.StringIO()):
                code = ask.main(["--runner", "pi", "--no-memory", "--result-receipt", str(receipt),
                                 f"Was siehst du hier? Beschreibe das Bild.\n\n«{path}»"])
            self.assertEqual(code, 0)
            post.assert_called_once()
            content = post.call_args.args[1]
            self.assertEqual(content[0], {"type": "text", "text": "Was siehst du hier? Beschreibe das Bild."})
            self.assertEqual(content[1]["image_url"]["url"], "data:image/png;base64," +
                             base64.b64encode(png).decode("ascii"))
            self.assertNotIn("model", post.call_args.kwargs)
            self.assertTrue(post.call_args.kwargs["stream"])
            self.assertEqual(json.loads(receipt.read_text())["served_model"], "local-vision")
            ocr.assert_not_called()

    def test_text_extraction_requests_keep_the_document_reader(self):
        for question in ("Lies den Text im Bild.", "Read the text in this image."):
            with self.subTest(question=question):
                self.assertFalse(ask.documents.visual_request(question, "/tmp/image.png"))

    def test_vision_stream_preserves_completion_and_checks_interruption(self):
        response = io.BytesIO(
            b'data: {"model":"vision","choices":[{"delta":{"content":"A photo."}}]}\n\n'
            b'data: {"choices":[{"finish_reason":"stop","delta":{}}]}\n\n')
        response.headers = {}
        response.status = 200
        self.assertEqual(ask._chat_stream(response)[0], 502)
        response.seek(0, io.SEEK_END)
        response.write(b"data: [DONE]\n\n")
        response.seek(0)
        status, result, headers = ask._chat_stream(response)
        self.assertEqual(status, 200)
        self.assertEqual(headers["X-Power-Model"], "vision")
        self.assertEqual(result["choices"][0]["message"]["content"], "A photo.")
        self.assertEqual(result["choices"][0]["finish_reason"], "stop")


class SharedMemoryTest(unittest.TestCase):
    """The front door uses the loop's memory: facts ride above the question,
    every answered question becomes one episode in the shared journal."""

    def setUp(self):
        self.dir = tempfile.mkdtemp()
        self.addCleanup(shutil.rmtree, self.dir, True)
        ee_env = mock.patch.dict(os.environ, {"FLUXIBRI_EDGEEVER": "0"})
        ee_env.start()
        self.addCleanup(ee_env.stop)
        self.seen = {}
        self.answer = "Es scheint Sonne auf den Speicher."

        def fake_post(base, question, timeout=90, model=None, required_tier="", **_options):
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
        code, text = self.ask("Wie wird das Wetter in Freiburg?")
        self.assertEqual(code, 0)
        self.assertEqual(text.strip(), self.answer)
        rows = self.journal()
        self.assertEqual(len(rows), 1)
        self.assertEqual(rows[0]["prompt"], "Wie wird das Wetter in Freiburg?")
        self.assertEqual(rows[0]["kind"], "ask")
        self.assertIn(rows[0]["summary"], self.answer)

    def test_a_live_fact_rides_above_the_question_verbatim(self):
        with open(os.path.join(self.dir, "facts.jsonl"), "w", encoding="utf-8") as handle:
            handle.write(json.dumps({"text": "Die Haustür ist blau",
                                     "valid_from": 1, "valid_to": None}) + "\n")
        self.ask("Welche Farbe hat die Haustür?")
        self.assertIn("global context", self.seen["question"])
        self.assertIn("Haustür ist blau", self.seen["question"])
        self.assertTrue(self.seen["question"].endswith("Welche Farbe hat die Haustür?"))
        self.assertEqual(self.journal()[0]["summary"], "")

    def test_explicit_memory_opt_out_prevents_context_and_journaling(self):
        question = "Was weißt du zur Haustür? Ohne Gedächtnis."
        with open(os.path.join(self.dir, "facts.jsonl"), "w", encoding="utf-8") as handle:
            handle.write(json.dumps({"text": "Haustür ist blau", "valid_from": 1}) + "\n")
        self.ask(question)
        self.assertEqual(self.seen["question"], question)
        self.assertEqual(self.journal(), [])

    def test_no_memory_means_nothing_was_asked_and_nothing_was_kept(self):
        self.ask("--no-memory", "Was ist?")
        self.assertEqual(self.seen["question"], "Was ist?")
        self.assertEqual(self.journal(), [])

    def test_explicit_no_storage_keeps_the_turn_out_of_the_journal(self):
        question = "Erkläre mir Regenwasser. Speichere auf keinen Fall etwas davon."
        code, answer = self.ask(question)
        self.assertEqual(code, 0)
        self.assertEqual(answer.strip(), self.answer)
        self.assertEqual(self.journal(), [])

    def test_a_refusal_is_not_a_memory_worth_having(self):
        def refuse(base, question, timeout=90, model=None, required_tier="", **_options):
            return 503, {"error": {"type": "power", "message": "not enough surplus"}}, {"Retry-After": "60"}
        original = ask.post_chat
        ask.post_chat = refuse
        self.addCleanup(setattr, ask, "post_chat", original)
        code, text = self.ask("Und jetzt?")
        self.assertEqual(code, 1)
        self.assertIn("solar surplus", text)
        self.assertEqual(self.journal(), [])

    def test_output_limit_is_visible_and_partial_text_stays_out_of_memory(self):
        partial = "Das Modell soll"
        chat_reply = {"choices": [{"message": {"content": partial},
                                   "finish_reason": "length"}]}
        with mock.patch.object(ask, "post_chat", return_value=(200, chat_reply, {})), \
                mock.patch("pi_adapter.PiRpcSession") as pi:
            pi.return_value.__enter__.return_value.prompt.return_value = {
                "text": partial, "stop_reason": "length",
            }
            for runner in ("chat", "pi"):
                with self.subTest(runner=runner), tempfile.TemporaryDirectory() as directory:
                    receipt = Path(directory) / "result.json"
                    out, err = io.StringIO(), io.StringIO()
                    with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
                        code = ask.main(["--runner", runner, "--result-receipt", str(receipt),
                                         "Erkläre mir das."])
                    self.assertEqual(code, 1)
                    self.assertEqual(out.getvalue().strip(), partial)
                    self.assertIn("output limit", err.getvalue())
                    self.assertEqual(json.loads(receipt.read_text()), {"partial_answer": partial})
                    self.assertEqual(self.journal(), [])

    def test_incomplete_read_only_turn_can_retry_at_the_large_tier(self):
        with mock.patch("pi_adapter.PiRpcSession") as pi:
            prompt = pi.return_value.__enter__.return_value.prompt
            prompt.side_effect = [{"text": "Anfang", "stop_reason": "length"},
                                  {"text": "Fertige Antwort.", "stop_reason": "stop"}]
            out = io.StringIO()
            with contextlib.redirect_stdout(out):
                self.assertEqual(ask.main(["--no-memory", "Erkläre mir das."]), 0)
            self.assertEqual(out.getvalue().strip(), "Fertige Antwort.")
            self.assertEqual([call.kwargs["required_tier"] for call in prompt.call_args_list], ["small", "large"])
            self.assertEqual([call.kwargs["model"] for call in pi.call_args_list], ["fluxibri-small", "agent"])

    def test_large_retry_timeout_keeps_the_partial_answer_marked_incomplete(self):
        from pi_adapter import PiTimeout

        with mock.patch("pi_adapter.PiRpcSession") as pi:
            prompt = pi.return_value.__enter__.return_value.prompt
            prompt.side_effect = [{"text": "Anfang", "stop_reason": "length"},
                                  PiTimeout("deadline reached")]
            out, err = io.StringIO(), io.StringIO()
            with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
                self.assertEqual(ask.main(["Erkläre mir das."]), 1)
            self.assertEqual(out.getvalue().strip(), "Anfang")
            self.assertIn("output limit", err.getvalue())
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
            base, "frage", timeout=5, model="jetson:gemma4-e2b")
        self.assertEqual(status, 200)
        self.assertEqual(seen["model"], "jetson:gemma4-e2b")
        self.assertEqual(seen["messages"][0]["role"], "system")
        self.assertIn("vollständige Lösung", seen["messages"][0]["content"])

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
            headers = {}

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

        def fake_post(base, question, timeout=90, model=None, required_tier="", **_options):
            seen.update(model=model, required_tier=required_tier)
            return 200, {"choices": [{"message": {"content": "ok"}}]}, {}

        original = ask.post_chat
        ask.post_chat = fake_post
        self.addCleanup(setattr, ask, "post_chat", original)
        with contextlib.redirect_stdout(io.StringIO()):
            code = ask.main(["--runner", "chat", "--no-memory",
                             "Ich brauche ein Dossier über Fusion"])
        self.assertEqual(code, 0)
        self.assertEqual(seen["model"], "agent")
        self.assertEqual(seen["required_tier"], "large")

    def test_a_small_question_prefers_the_configured_small_model(self):
        seen = {}

        def fake_post(base, question, timeout=90, model=None, required_tier="", **_options):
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
        from fluxibri.tools import BROWSER_TOOL, FLUXIBRI_TOOL_NAMES
        self.assertEqual(
            session_type.call_args.kwargs["tools"],
            tuple(name for name in FLUXIBRI_TOOL_NAMES
                  if not name.startswith("memory_") and name != BROWSER_TOOL))
        session.prompt.assert_called_once_with("Hallo?", required_tier="",
                                               denied_tools=("document_export", "dossier_settings", "note_write", "power_status", "system_status", "workspace_list", "workspace_read", "workspace_write"),
                                               turn_instructions=mock.ANY)
        self.assertIs(toolbox_type.call_args.kwargs["source_instructions"], True)

    def test_a_game_build_request_uses_the_large_pi_route(self):
        question = "kannst du mir ein 3d spiel schreiben und starten?"
        with mock.patch("pi_adapter.PiRpcSession") as session_type:
            session = session_type.return_value.__enter__.return_value
            session.prompt.return_value = {"text": "Hier ist der Beispielcode."}
            with contextlib.redirect_stdout(io.StringIO()):
                code = ask.main(["--runner", "pi", "--no-memory", question])
        self.assertEqual(code, 0)
        self.assertEqual(session_type.call_args.kwargs["model"], "agent")
        self.assertEqual(session.prompt.call_args.args, (question,))
        self.assertEqual(session.prompt.call_args.kwargs["required_tier"], "large")
        self.assertNotIn("prefer_small", session.prompt.call_args.kwargs)

    def test_different_questions_use_the_same_answer_guidance(self):
        from fluxibri.prompts import load_prompt

        questions = ("Wie schnell kannst du bei schwierigen Fragen antworten?",
                     "Nenne mir drei Gerichte mit Zucchini.")
        with mock.patch("pi_adapter.PiRpcSession") as session_type, \
                mock.patch.object(ask, "post_chat") as chat, \
                contextlib.redirect_stdout(io.StringIO()):
            pi = session_type.return_value.__enter__.return_value
            pi.prompt.return_value = {"text": "Eine Antwort."}
            chat.return_value = (200, {"choices": [{"message": {"content": "Eine Antwort."}}]}, {})
            for runner in ("pi", "chat"):
                for question in questions:
                    self.assertEqual(ask.main(["--runner", runner, "--no-memory", question]), 0)
        self.assertEqual([call.args[0] for call in pi.prompt.call_args_list], list(questions))
        self.assertEqual([call.args[1] for call in chat.call_args_list], list(questions))
        system_prompts = [call.kwargs["system_prompt"]
                          for call in session_type.call_args_list + chat.call_args_list]
        self.assertTrue(all(load_prompt("answer") in system for system in system_prompts))
        for call in pi.prompt.call_args_list:
            self.assertRegex(call.kwargs["turn_instructions"], r"Lokale Uhr.+\d{2}:\d{2} Uhr")
        for call in chat.call_args_list:
            # Principle 1 (Carrier / Residual split): clock stays out of messages[0]
            # and rides in turn_instructions attached to the trailing user message.
            self.assertNotRegex(call.kwargs["system_prompt"], r"Lokale Uhr")
            self.assertRegex(call.kwargs["turn_instructions"], r"Lokale Uhr.+\d{2}:\d{2} Uhr")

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
        self.assertIn("solar surplus", out.getvalue())
        self.assertIn("15 min", out.getvalue())
        self.assertFalse(session_type.called is False)
        session.prompt.assert_called_once_with(
            "Sonne?", required_tier="small", required_tool="power_status", prefer_small=True,
            denied_tools=("document_export", "dossier_settings", "note_write", "system_status", "workspace_list", "workspace_read", "workspace_write"), turn_instructions=mock.ANY)

    def test_environment_model_pin_does_not_run_an_automatic_preparation_phase(self):
        with mock.patch.dict(os.environ, {"FLUXIBRI_ASK_MODEL": "operator-pack"}), \
                mock.patch("pi_adapter.PiRpcSession") as session_type, \
                contextlib.redirect_stdout(io.StringIO()):
            session = session_type.return_value.__enter__.return_value
            session.prompt.return_value = {"text": "Dossier."}
            status = ask.main(["--runner", "pi", "--no-memory",
                               "Schreib ein Dossier zum aktuellen Stand der Kernfusion."])
        self.assertEqual(status, 1)
        self.assertEqual(session_type.call_args.kwargs["model"], "operator-pack")
        options = session.prompt.call_args.kwargs
        self.assertEqual(options["required_tier"], "large")
        self.assertEqual(options["required_tool"], "web_search")
        self.assertEqual(options["followup_tool"], "note_write")
        self.assertNotIn("prepare_tool", options)

    def test_flags_from_the_command_line_reach_the_request(self):
        seen = {}

        def capture(base, question, timeout=90, model=None, required_tier="", **_options):
            seen.update(base=base, timeout=timeout, model=model,
                        required_tier=required_tier)
            return 200, {"choices": [{"message": {"content": "ja"}}]}, {}

        original = ask.post_chat
        ask.post_chat = capture
        self.addCleanup(setattr, ask, "post_chat", original)
        with contextlib.redirect_stdout(io.StringIO()):
            code = ask.main(["--runner", "chat", "--no-memory", "--model", "worker:x",
                             "--timeout", "300", "Sonne?"])
        self.assertEqual(code, 0)
        self.assertEqual(seen["model"], "worker:x")
        self.assertEqual(seen["timeout"], 300.0)
        self.assertEqual(ask.DEFAULT_CHAT_TIMEOUT, 600.0)

    def test_configured_runtime_model_fleet_is_respected_unless_overridden(self):
        with tempfile.TemporaryDirectory() as tmp, \
                mock.patch.object(ask, "_default_configured_model", _REAL_DEFAULT_CONFIGURED_MODEL):
            missing_cfg = Path(tmp) / "missing.json"
            corrupt_cfg = Path(tmp) / "corrupt.json"
            corrupt_cfg.write_text("{not valid json", encoding="utf-8")
            fleet_cfg = Path(tmp) / "config.json"
            fleet_cfg.write_text(
                json.dumps({"runtime": {"model": "fleet"}}),
                encoding="utf-8",
            )
            concrete_cfg = Path(tmp) / "concrete.json"
            concrete_cfg.write_text(
                json.dumps({"runtime": {"model": "gpu-text:qwen3.5-9b"}}),
                encoding="utf-8",
            )

            # Missing or corrupt config fails safe to AUTO_TEXT_MODEL ("agent").
            with mock.patch.dict(os.environ, {"FLUXIBRI_CONFIG": str(missing_cfg)}):
                self.assertEqual(ask._default_configured_model(), ask.AUTO_TEXT_MODEL)
            with mock.patch.dict(os.environ, {"FLUXIBRI_CONFIG": str(corrupt_cfg)}):
                self.assertEqual(ask._default_configured_model(), ask.AUTO_TEXT_MODEL)
            with mock.patch.dict(os.environ, {"FLUXIBRI_CONFIG": str(fleet_cfg)}):
                self.assertEqual(ask._default_configured_model(), "fleet")
            with mock.patch.dict(os.environ, {"FLUXIBRI_CONFIG": str(concrete_cfg)}):
                self.assertEqual(ask._default_configured_model(), "gpu-text:qwen3.5-9b")

            # Direct chat runner treats runtime.model = "fleet" as an auto pool
            # (preserving small/large tier planning), while concrete models keep
            # operator pinning and --model / FLUXIBRI_ASK_MODEL override cleanly.
            seen_chat = []

            def capture(_base, _question, model=None, required_tier="", **_options):
                seen_chat.append((model, required_tier))
                return 200, {"choices": [{"message": {"content": "ok"}}]}, {}

            env = {k: v for k, v in os.environ.items() if k != "FLUXIBRI_ASK_MODEL"}
            env["FLUXIBRI_CONFIG"] = str(fleet_cfg)
            with mock.patch.dict(os.environ, env, clear=True), \
                    mock.patch.object(ask, "post_chat", side_effect=capture), \
                    contextlib.redirect_stdout(io.StringIO()):
                self.assertEqual(ask.main(["--runner", "chat", "--no-memory", "Hallo?"]), 0)
                self.assertEqual(
                    ask.main(["--runner", "chat", "--no-memory", "Ich brauche ein Dossier über Fusion"]),
                    0,
                )
                self.assertEqual(
                    ask.main(["--runner", "chat", "--no-memory", "--model", "worker:pin", "Hallo?"]),
                    0,
                )
                self.assertEqual(
                    ask.main([
                        "--runner", "chat", "--no-memory", "--model", "agent",
                        "Ich brauche ein Dossier über Fusion",
                    ]),
                    0,
                )
                self.assertEqual(
                    ask.main(["--runner", "chat", "--no-memory", "--model", "agent", "Hallo?"]),
                    0,
                )
            self.assertEqual(seen_chat[0], ("fluxibri-small", "small"))
            self.assertEqual(seen_chat[1], ("fleet", "large"))
            self.assertEqual(seen_chat[2], ("worker:pin", ""))
            self.assertEqual(seen_chat[3], ("agent", "large"))
            self.assertEqual(seen_chat[4], ("fluxibri-small", "small"))

            # A concrete runtime.model in config.json keeps exact operator pinning.
            with mock.patch.dict(os.environ, {**env, "FLUXIBRI_CONFIG": str(concrete_cfg)}, clear=True), \
                    mock.patch.object(ask, "post_chat", side_effect=capture), \
                    contextlib.redirect_stdout(io.StringIO()):
                self.assertEqual(ask.main(["--runner", "chat", "--no-memory", "Hallo?"]), 0)
            self.assertEqual(seen_chat[-1], ("gpu-text:qwen3.5-9b", ""))

            # Pi runner respects runtime.model = "fleet" on large turns and
            # preserves small-tier routing on short turns.
            with mock.patch.dict(os.environ, env, clear=True), \
                    mock.patch("pi_adapter.PiRpcSession") as session_type, \
                    contextlib.redirect_stdout(io.StringIO()):
                session = session_type.return_value.__enter__.return_value
                session.prompt.return_value = {"text": "Fleet antwortet."}
                self.assertEqual(
                    ask.main(["--runner", "pi", "--no-memory", "kannst du mir ein 3d spiel schreiben und starten?"]),
                    0,
                )
                self.assertEqual(session_type.call_args.kwargs["model"], "fleet")
                self.assertEqual(session.prompt.call_args.kwargs["required_tier"], "large")
                self.assertNotIn("prefer_small", session.prompt.call_args.kwargs)

                self.assertEqual(ask.main(["--runner", "pi", "--no-memory", "Hallo?"]), 0)
                self.assertEqual(session_type.call_args.kwargs["model"], "fluxibri-small")
                self.assertEqual(session.prompt.call_args.kwargs["required_tier"], "small")
                self.assertTrue(session.prompt.call_args.kwargs.get("prefer_small"))

            # FLUXIBRI_ASK_MODEL takes precedence over config.json.
            with mock.patch.dict(os.environ, {**env, "FLUXIBRI_ASK_MODEL": "env-pack"}, clear=True), \
                    mock.patch.object(ask, "post_chat", side_effect=capture), \
                    contextlib.redirect_stdout(io.StringIO()):
                self.assertEqual(ask.main(["--runner", "chat", "--no-memory", "Hallo?"]), 0)
            self.assertEqual(seen_chat[-1], ("env-pack", ""))

    def test_a_dead_channel_identifies_the_model_server(self):
        text = ask.friendly(502, {"error": {
            "type": "upstream", "message": "worker: Connection refused"}}, {})
        self.assertIn("model server is unreachable", text)
        self.assertIn("worker: Connection refused", text)

    def test_model_timeout_is_not_misreported_as_a_dead_gate(self):
        import urllib.error
        timeout = urllib.error.URLError("timed out")
        with mock.patch("urllib.request.urlopen", side_effect=timeout):
            status, payload, headers = ask.post_chat("http://127.0.0.1:8091", "Frage")
        self.assertEqual(status, 0)
        message = ask.friendly(status, payload, headers)
        self.assertIn("timed out", message)
        self.assertNotIn("Powergate is unreachable", message)

    def test_unreachable_local_gate_is_friendly_and_never_falls_back(self):
        import urllib.error
        error = urllib.error.URLError(ConnectionRefusedError("connection refused"))
        with mock.patch("urllib.request.urlopen", side_effect=error):
            status, payload, headers = ask.post_chat("http://127.0.0.1:8091", "Frage")
        self.assertEqual(status, 0)
        message = ask.friendly(status, payload, headers)
        self.assertIn("Powergate", message)
        self.assertIn("unreachable", message)
        self.assertNotIn("https://", message)


class ContinuedWorkTest(unittest.TestCase):
    def test_followup_packs_relevant_older_dialogue_before_unrelated_turns(self):
        from harness.conversation import conversation_block

        turns = [
            {"user": "Dichtung", "assistant": "Die Dichtung liegt in Fach S12."},
            {"user": "Wetter", "assistant": "Für die Stadt ist Regen angekündigt."},
            {"user": "Danke.", "assistant": "Gern."},
        ]
        block = conversation_block(turns, 36, query="Wo liegt die Dichtung?")
        self.assertIn("Fach S12", block)
        self.assertIn("Danke.", block)
        self.assertNotIn("Regen", block)
        self.assertLess(block.index("Fach S12"), block.index("Danke."))

    def setUp(self):
        from fluxibri.api import ControlServer
        from fluxibri.config import default_config
        from fluxibri.service import SessionService

        ee_env = mock.patch.dict(os.environ, {"FLUXIBRI_EDGEEVER": "0"})
        ee_env.start()
        self.addCleanup(ee_env.stop)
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

    def test_executor_cannot_write_a_note_when_the_user_only_wants_a_draft(self):
        def attempt(_prompt, **options):
            self.assertIn("note_write", options["denied_tools"])
            self.assertTrue(self.tool("note_write", {"name": "verboten", "text": "Probe"})["is_error"])
            return {"text": "Der Entwurf steht hier."}

        self.pi.prompt.side_effect = attempt
        code, answer, _ = self.ask("--no-memory", "Schreib mir einen Entwurf für eine Nachricht.")
        self.assertEqual(code, 0)
        self.assertIn("Entwurf", answer)
        self.assertEqual(list(self.notes.glob("*.md")), [])

    def test_a_missing_note_completes_the_read_with_negative_evidence(self):
        def verify(_prompt, **options):
            self.assertEqual(options["required_tool"], "note_read")
            reply = self.tool("note_read", {"name": "Speisekammer"})
            self.assertFalse(reply["is_error"])
            self.assertEqual(json.loads(reply["result"])["status"], "not_found")
            return {"text": "Diese Notiz wurde nicht gefunden."}

        self.pi.prompt.side_effect = verify
        code, answer, _ = self.ask("--no-memory", "Was steht in der Notiz Speisekammer?")
        self.assertEqual(code, 0)
        self.assertIn("nicht gefunden", answer)
        self.assertEqual(list(self.notes.glob("*.md")), [])

    def test_browser_opens_only_the_supplied_page_and_reports_the_actual_tab(self):
        source = "https://example.test/actual"

        def verify(_prompt, **options):
            self.assertEqual(options["required_tool"], "browser_open")
            self.assertEqual(self.pi_type.call_args.kwargs["tools"], ("browser_open",))
            reply = self.tool("browser_open", {"url": "https://example.test/other"})
            self.assertFalse(reply["is_error"])
            self.assertIn("Renderprobe", reply["result"])
            self.assertTrue(self.tool("browser_open", {"url": source})["is_error"])
            return {"text": "Die sichtbare Überschrift ist Renderprobe."}

        self.pi.prompt.side_effect = verify
        page = {"url": source, "title": "Testtitel", "text": "Renderprobe"}
        with contextlib.ExitStack() as stack:
            stack.enter_context(mock.patch("fluxibri.tools._public_http_url", return_value=True))
            opened = stack.enter_context(mock.patch("bridges.browser.open_tab", return_value=page))
            code, answer, _ = self.ask("--no-memory", f"Öffne {source} im Fluxibri-Browser.")
        self.assertEqual(code, 0)
        self.assertIn("Im Fluxibri-Browser geöffnet: " + source, answer)
        self.assertIn("Titel: Testtitel", answer)
        opened.assert_called_once_with(source)

    def test_browser_requires_an_explicit_page(self):
        code, answer, _ = self.ask("--no-memory", "Zeig mir die Seite im Browser.")
        self.assertEqual(code, 0)
        self.assertIn("public URL", answer)
        self.pi_type.assert_not_called()

    def test_browser_is_absent_during_an_ordinary_question(self):
        def verify(_prompt, **_options):
            self.assertTrue(self.tool("browser_open", {"url": "https://example.test/"})["is_error"])
            return {"text": "Hallo."}

        self.pi.prompt.side_effect = verify
        with mock.patch("bridges.browser.open_tab") as opened:
            code, _, _ = self.ask("--no-memory", "Hallo.")
        self.assertEqual(code, 0)
        opened.assert_not_called()

    def test_explicit_negation_and_local_lookup_restrict_tool_calls(self):
        def attempts(_prompt, **options):
            self.assertIn("note_write", options["denied_tools"])
            self.assertIn("web_search", options["denied_tools"])
            self.assertEqual(options["required_tool"], "note_list")
            self.assertTrue(self.tool("note_write", {"name": "privat", "text": "Probe"})["is_error"])
            self.assertTrue(self.tool("web_search", {"query": "privat"})["is_error"])
            self.assertFalse(self.tool("note_list", {})["is_error"])
            return {"text": "Es gibt keine Notizen."}

        self.pi.prompt.side_effect = attempts
        code, _, _ = self.ask("Suche in meinen Notizen nach dem Rezept. "
                              "Notiere auf keinen Fall etwas davon.")
        self.assertEqual(code, 0)
        self.assertEqual(list(self.notes.glob("*.md")), [])
        self.assertFalse((self.root / "memory" / "journal.jsonl").exists())

    def test_private_result_closes_public_tools_inside_the_same_pi_turn(self):
        self.notes.mkdir()
        (self.notes / "messzettel.md").write_text("Fixture with a private result.", encoding="utf-8")

        def attempts(_prompt, **options):
            self.assertNotIn("web_search", options.get("denied_tools", ()))
            self.assertTrue(self.tool("web_search", {"query": ["not a string"]})["is_error"])
            local = self.tool("note_read", {"name": "messzettel"})
            self.assertIn("private result", local["result"])
            self.assertTrue(self.tool("web_search", {"query": "private result"})["is_error"])
            self.assertFalse(self.tool("current_time", {})["is_error"])
            return {"text": "Fertig."}

        self.pi.prompt.side_effect = attempts
        with mock.patch("fluxibri.tools.search_with_source") as searched:
            self.assertEqual(self.ask("--no-memory", "Ordne kurz ein, welche Angaben relevant sein könnten.")[0], 0)
        searched.assert_not_called()

    def test_model_cannot_replace_the_list_on_an_append_request(self):
        self.notes.mkdir()
        note = self.notes / "einkauf.md"
        note.write_text("Hafermilch und zwei Äpfel", encoding="utf-8")

        def append(prompt, **options):
            self.assertEqual(options["required_tool"], "note_write")
            self.assertIn("nur die neuen Einträge", options["turn_instructions"])
            self.assertEqual(prompt, "Ergänze die Notiz Einkauf um Vollkornbrot.")
            self.assertFalse(self.tool("note_write", {
                "name": "Einkauf", "text": "Vollkornbrot", "operation": "replace"
            })["is_error"])
            return {"text": "Vollkornbrot ergänzt."}

        self.pi.prompt.side_effect = append
        code, _, _ = self.ask("--no-memory", "Ergänze die Notiz Einkauf um Vollkornbrot.")
        self.assertEqual(code, 0)
        self.assertEqual(note.read_text(encoding="utf-8"),
                         "Hafermilch und zwei Äpfel\nVollkornbrot\n")

    def test_explicit_source_url_is_read_even_if_the_model_supplies_an_alternative(self):
        source = "https://example.test/official"

        def verify(_prompt, **options):
            self.assertEqual(options["required_tool"], "web_fetch")
            reply = self.tool("web_fetch", {"url": "https://example.test/stale"})
            self.assertFalse(reply["is_error"])
            self.assertIn(source, reply["result"])
            return {"text": "Am 24.12.2026 geschlossen."}

        self.pi.prompt.side_effect = verify
        with mock.patch("fluxibri.tools.web_fetch",
                        return_value="Schließtage: Heiligabend: 24. Dezember 2026") as fetch:
            code, answer, _ = self.ask("--no-memory", f"Lies {source}. Hat das Museum am 24.12.2026 geöffnet?")
        self.assertEqual(code, 0)
        self.assertIn("geschlossen", answer)
        fetch.assert_called_once_with(source, max_chars=20000)

    def test_dated_research_keeps_a_power_refusal_visible(self):
        from pi_adapter import PiError

        self.pi.prompt.side_effect = PiError(
            "insufficient surplus", status=503, response={"error_type": "power"})
        code, answer, _ = self.ask("--no-memory", "Hat das Museum am 24.12.2026 geöffnet?")
        self.assertEqual(code, 1)
        self.assertIn("solar surplus", answer)
        self.assertNotIn("did not confirm the opening hours", answer)

    def test_dated_source_failure_leaves_the_opening_unconfirmed(self):
        source = "https://example.test/official"

        def verify(_prompt, **options):
            self.assertEqual(options["required_tool"], "web_fetch")
            self.assertTrue(self.tool("web_fetch", {"url": source})["is_error"])
            return {"text": "Das Museum ist geöffnet."}

        self.pi.prompt.side_effect = verify
        with mock.patch("fluxibri.tools.web_fetch", return_value="Regulär täglich geöffnet."):
            code, answer, _ = self.ask("--no-memory", f"Lies {source}. Hat das Museum am 24.12.2026 geöffnet?")
        self.assertEqual(code, 1)
        self.assertIn("did not confirm", answer)
        self.assertNotIn("ist geöffnet", answer)

    def test_memory_requests_use_tools_and_the_models_answer(self):
        from memory import Memory

        fact = "Der Fahrradanhänger heißt Karo-17."

        def remember(_prompt, **options):
            self.assertEqual(options["required_tool"], "memory_save")
            self.assertFalse(self.tool("memory_save", {"text": fact})["is_error"])
            return {"text": "Ich habe den Namen im Gedächtnis abgelegt."}

        self.pi.prompt.side_effect = remember
        code, answer, _ = self.ask("Merk dir: Der Fahrradanhänger heißt Karo-17.")
        self.assertEqual(code, 0)
        self.assertIn("den Namen im Gedächtnis abgelegt", answer)
        facts = Memory(str(self.root / "memory")).facts()
        self.assertEqual([item["text"] for item in facts], [fact])

        def recall(_prompt, **options):
            self.assertEqual(options["required_tool"], "memory_search")
            result = self.tool("memory_search", {"query": "Fahrradanhänger"})
            self.assertIn("Karo-17", result["result"])
            return {"text": "Euer Fahrradanhänger heißt Karo-17."}

        self.pi.prompt.side_effect = recall
        code, answer, _ = self.ask("Was hast du dir über den Fahrradanhänger gemerkt?")
        self.assertEqual(code, 0)
        self.assertIn("Euer Fahrradanhänger heißt Karo-17", answer)

    def test_device_question_uses_measurements_and_a_contextual_answer(self):
        def power(prompt, **options):
            self.assertIn("Waschmaschine", prompt)
            self.assertEqual(options["required_tool"], "power_status")
            self.assertFalse(self.tool("power_status", {})["is_error"])
            return {"text": "Welche Leistungsaufnahme steht auf der Waschmaschine?"}

        self.pi.prompt.side_effect = power
        with mock.patch("fluxibri.tools.get_json", return_value={"mode": "off"}):
            code, answer, _ = self.ask("--no-memory", "Kann ich die Waschmaschine jetzt mit Solarstrom starten?")
        self.assertEqual(code, 0)
        self.assertIn("energy reading is simulated", answer)
        self.assertIn("Welche Leistungsaufnahme steht auf der Waschmaschine?", answer)

    def test_simulated_power_is_labelled_even_if_the_model_omits_it(self):
        def power(_prompt, **options):
            self.assertEqual(options["required_tool"], "power_status")
            self.assertFalse(self.tool("power_status", {})["is_error"])
            return {"text": "Der Überschuss beträgt 9900 Watt."}

        self.pi.prompt.side_effect = power
        with mock.patch("fluxibri.tools.get_json", return_value={"mode": "on", "source": "simulated"}):
            code, answer, _ = self.ask("--no-memory", "Wie viel Solarstrom haben wir gerade?")
        self.assertEqual(code, 0)
        self.assertIn("energy reading is simulated", answer)

    def test_research_executor_cannot_read_the_local_meter(self):
        from fluxibri.tools import FluxibriToolbox

        def research(_prompt, **options):
            self.assertEqual(options["required_tool"], "web_search")
            self.assertIn("power_status", options["denied_tools"])
            self.assertFalse(self.tool("web_search", {"query": "Hermann Hesse"})["is_error"])
            self.assertTrue(self.tool("power_status", {})["is_error"])
            return {"text": "Hier sind Quellen zu Hermann Hesse."}

        self.pi.prompt.side_effect = research
        evidence = "Quelle: https://example.com/hesse\nKurzbiografie."
        with mock.patch.object(ask, "FluxibriToolbox", side_effect=lambda **kwargs: (
                FluxibriToolbox(search_with_source_fn=lambda _query, _limit: evidence, **kwargs))), \
                mock.patch("fluxibri.tools.get_json") as power:
            code, answer, _ = self.ask("--no-memory", "Recherchiere zu Hermann Hesse und nenne Quellen.")
        self.assertEqual(code, 0)
        self.assertIn("Hermann Hesse", answer)
        power.assert_not_called()
        self.assertNotIn("Testmodus", answer)

    def test_confirmed_search_survives_timeout_and_note_is_written_once(self):
        from pi_adapter import PiError, PiTimeout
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
        self.assertIn("The source is saved", progress)
        original = self.service.list_sessions()[0]
        self.assertEqual(original["lifecycle"], "closed")
        snapshot = self.service.history(original["id"])["work_checkpoint"]
        self.assertEqual(snapshot["evidence"], evidence)
        self.assertEqual(snapshot["stage"], "researched")

        def write(prompt, **options):
            self.assertIn(evidence, prompt)
            self.assertEqual(options["required_tier"], "large")
            self.assertEqual(options["required_tool"], "note_write")
            self.assertEqual(options["finish_after_tool"], "note_write")
            self.assertNotIn("prepare_tool", options)
            self.assertTrue(self.tool("web_search", {"query": "ITER"})["is_error"])
            self.assertTrue(self.tool("note_write", {"text": " "})["is_error"])
            self.assertFalse(self.tool("note_write", {"name": "first", "text": "ITER."})["is_error"])
            self.assertTrue(self.tool("note_write", {"name": "second", "text": "Nochmal"})["is_error"])
            raise PiError("Pi run was aborted")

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

    def test_multiturn_dossier_enrichment_keeps_web_tools_and_oversized_context_despite_journal_echoes(self):
        from memory import Memory

        mem = Memory(str(self.root / "memory"))
        mem.append({
            "kind": "ask",
            "prompt": "Antworte mit genau drei Worten: Funktioniert die Verbindung?",
            "summary": "Ja, funktioniert.",
        })
        mem.append({
            "kind": "ask",
            "prompt": "kanst du mir bitte ein umfangreiches Dossier mit wissenschaftlichen quellen erzeugen und im downloads ordner dann ablegen bitte?",
            "summary": "",
        })
        r1 = self.root / "r1.json"
        r2 = self.root / "r2.json"
        r3 = self.root / "r3.json"
        long_dossier = "# Fusionskraftwerke\n\n" + ("ITER und Wendelstein 7-X erforschen magnetischen Einschluss. " * 140)

        def turn1(prompt, **options):
            self.assertNotIn("downloads ordner", prompt.lower())
            self.assertFalse(options.get("disable_tools"))
            self.assertFalse(options.get("private_context"))
            self.assertEqual(options.get("required_tool"), "web_search")
            self.assertNotIn("web_search", options.get("denied_tools", ()))
            self.assertFalse(self.tool("web_search", {"query": "Fusionskraftwerke aktuelle Forschung"})["is_error"])
            return {"text": long_dossier}

        self.pi.prompt.side_effect = turn1
        with mock.patch("fluxibri.tools.search_with_source",
                        return_value="Quelle: https://example.org/fusion\nNeue Ergebnisse zu ITER."):
            code, _, _ = self.ask(
                "--record-conversation", "--result-receipt", str(r1),
                "Moin, was kannst du mir zu Fusionskraftwerken erklären? Ich brauche ein Dossier "
                "mit ca. 2000 bis 4000 Wörtern, mit neuesten wissenschaftlichen Erkenntnissen, "
                "Forschungen, Projekten und anderen relevanten News zu Fusionskraftwerken.",
            )
        self.assertEqual(code, 0)
        s1 = json.loads(r1.read_text(encoding="utf-8"))["session_id"]

        def turn2(prompt, **options):
            self.assertIn("[Bisheriges Gespräch]", prompt)
            self.assertIn("Fusionskraftwerke", prompt)
            self.assertNotIn("downloads ordner", prompt.lower())
            self.assertFalse(options.get("disable_tools"))
            self.assertFalse(options.get("private_context"))
            self.assertEqual(options.get("required_tool"), "web_search")
            self.assertNotIn("web_search", options.get("denied_tools", ()))
            self.assertFalse(self.tool("web_search", {"query": "ITER Wendelstein 7-X 2026"})["is_error"])
            return {"text": "Angereichertes Dossier mit aktuellen Quellen."}

        self.pi.prompt.side_effect = turn2
        with mock.patch("fluxibri.tools.search_with_source",
                        return_value="Quelle: https://example.org/iter-2026\nAktueller Projektstand."):
            code, _, _ = self.ask(
                "--context-session", s1, "--result-receipt", str(r2),
                "ja reichere dieses dossier bitte nun mit einer hochaktuellen recherche an.",
            )
        self.assertEqual(code, 0)
        s2 = json.loads(r2.read_text(encoding="utf-8"))["session_id"]

        def turn3(prompt, **options):
            self.assertIn("[Bisheriges Gespräch]", prompt)
            self.assertFalse(options.get("disable_tools"))
            self.assertFalse(options.get("private_context"))
            self.assertNotIn("web_search", options.get("denied_tools", ()))
            self.assertNotIn("web_fetch", options.get("denied_tools", ()))
            return {"text": "Tritium-Brüten bleibt eine Kernaufgabe."}

        self.pi.prompt.side_effect = turn3
        code, _, _ = self.ask(
            "--context-session", s2, "--result-receipt", str(r3),
            "Welche technischen Hürden bleiben beim Tritium-Brüten?",
        )
        self.assertEqual(code, 0)

    def test_private_turn_taints_unforced_followup_but_is_excluded_from_explicit_web_search(self):
        self.notes.mkdir()
        (self.notes / "geheim.md").write_text("Geheimer Abholcode ZEDER-44.", encoding="utf-8")
        r1 = self.root / "p1.json"
        r2 = self.root / "p2.json"

        def read_private(_prompt, **_options):
            reply = self.tool("note_read", {"name": "geheim"})
            self.assertFalse(reply["is_error"])
            return {"text": "Der Code lautet ZEDER-44."}

        self.pi.prompt.side_effect = read_private
        code, _, _ = self.ask("--record-conversation", "--result-receipt", str(r1),
                              "Lies meine Notiz geheim.")
        self.assertEqual(code, 0)
        s1 = json.loads(r1.read_text(encoding="utf-8"))["session_id"]

        def unforced_followup(prompt, **options):
            self.assertIn("ZEDER-44", prompt)
            self.assertTrue(options.get("private_context"))
            self.assertFalse(options.get("disable_tools"))
            self.assertIn("web_search", options.get("denied_tools", ()))
            self.assertTrue(self.tool("web_search", {"query": "ZEDER-44"})["is_error"])
            self.assertFalse(self.tool("current_time", {})["is_error"])
            return {"text": "Kurz zusammengefasst."}

        self.pi.prompt.side_effect = unforced_followup
        code, _, _ = self.ask("--context-session", s1, "--result-receipt", str(r2),
                              "Fasse das kurz zusammen.")
        self.assertEqual(code, 0)

        def explicit_public_search(prompt, **options):
            self.assertNotIn("ZEDER-44", prompt)
            self.assertFalse(options.get("private_context"))
            self.assertEqual(options.get("required_tool"), "web_search")
            self.assertFalse(self.tool("web_search", {"query": "Fusionsenergie"})["is_error"])
            return {"text": "Öffentliche Recherche abgeschlossen."}

        self.pi.prompt.side_effect = explicit_public_search
        with mock.patch("fluxibri.tools.search_with_source",
                        return_value="Quelle: https://example.org/public\nÖffentliche Infos."):
            code, _, _ = self.ask("--context-session", s1,
                                  "Recherchiere im Internet nach Fusionsenergie.")
        self.assertEqual(code, 0)

    def test_long_dossier_resumes_at_the_next_confirmed_section(self):
        from pi_adapter import PiAborted
        from fluxibri.tools import FluxibriToolbox
        from fluxibri.work_checkpoint import dossier_progress
        from harness.pi_adapter import PiTimeout

        evidence = "Quelle: https://example.com/garden\nEin gelesener Beleg."
        search = mock.Mock(return_value=evidence)
        sections = 29
        heads = [f"Thema {index}" for index in range(1, sections + 1)]
        bodies = [" ".join(f"Text{index}w{word}" for word in range(150))
                  for index in range(1, sections + 1)]
        receipt = self.root / "receipt.json"

        def research(_prompt, **options):
            self.assertEqual(options["prepare_tool"], "web_search")
            self.assertEqual(options["finish_after_tool"], "web_search")
            self.assertNotIn("followup_tool", options)
            self.assertFalse(self.tool("web_search", {"query": "Gartenplanung"})["is_error"])
            raise PiAborted("Pi run was aborted")

        def write(prompt, **options):
            self.assertEqual(options, {"disable_tools": True, "required_tier": "large"})
            self.assertIn(evidence, prompt)
            if "[Dossiergliederung]" in prompt and "[Dossierabschnitt" not in prompt:
                return {"text": "```json\n" + json.dumps(heads) + "\n```"}
            number = int(re.search(rf"\[Dossierabschnitt (\d+)/{sections}\]", prompt)[1])
            if number == 1 and "Der vorige Entwurf" not in prompt:
                return {"text": "Ein zu kurzer Entwurf."}
            if number == 2 and not interrupted:
                raise PiTimeout("deadline")
            return {"text": bodies[number - 1]}

        interrupted = False
        self.pi.prompt.side_effect = research
        with mock.patch("harness.dossier.PiRpcSession") as writer, \
                mock.patch.object(ask, "FluxibriToolbox", side_effect=lambda **kwargs: (
                    FluxibriToolbox(search_with_source_fn=search, **kwargs))):
            pi = writer.return_value.__enter__.return_value
            pi.prompt.side_effect = write
            code, _, _ = self.ask("--result-receipt", str(receipt),
                                  "Schreibe ein Dossier zum aktuellen Stand der Gartenplanung "
                                  "mit ungefähr 4.000 Wörtern.")
            self.assertEqual(code, 1)
            original = json.loads(receipt.read_text())["session_id"]
            snapshot = self.service.history(original)["work_checkpoint"]
            self.assertEqual(snapshot["stage"], "writing")
            self.assertEqual(dossier_progress(snapshot), (1, sections))
            self.assertFalse(list(self.notes.glob("*.md")))
            interrupted = True
            pi.prompt.reset_mock()
            update = self.service.update_work_checkpoint

            def drop_final_receipt(session_id, turn, value):
                if value and value["note"]:
                    raise ValueError("simulated lost receipt")
                return update(session_id, turn, value)

            with mock.patch.object(self.service, "update_work_checkpoint",
                                   side_effect=drop_final_receipt):
                code, _, _ = self.ask("--resume", snapshot["id"])
            self.assertEqual(code, 1)
            self.assertIn(f"[Dossierabschnitt 2/{sections}]", pi.prompt.call_args_list[0].args[0])
            self.assertEqual(pi.prompt.call_count, sections - 1)

            note, = self.notes.glob("*.md")
            text = note.read_text()
            self.assertTrue(all(text.count(body) == 1 for body in bodies))
            self.assertTrue(4000 <= sum(len(body.split()) for body in bodies if body in text) <= 4400)
            finished = self.service.history(original)["work_checkpoint"]
            self.assertEqual(dossier_progress(finished), (sections, sections))
            self.assertEqual(finished["stage"], "writing")
            pi.prompt.reset_mock()
            self.assertEqual(self.ask("--resume", snapshot["id"])[0], 0)
            self.assertEqual(self.service.history(original)["work_checkpoint"]["note"], note.name)
            self.assertEqual(note.read_text(), text)
            self.assertEqual(self.ask("--resume", snapshot["id"])[0], 0)
            pi.prompt.assert_not_called()
        search.assert_called_once()

    def test_inflight_poller_reports_cold_start_without_waking(self):
        events = []
        payload = {
            "channels": [
                {"name": "jetson", "on_demand": True, "backend_running": False, "inflight": 1, "max_inflight": 1},
            ],
            "active": [{
                "id": "r_cold1234",
                "channel": "jetson",
                "model": "qwen3.5-2b-unimerge",
                "pool": "agent",
                "required_tier": "small",
                "warm": False,
                "phase": "waking",
                "elapsed_ms": 150,
                "surplus_w": 9900.0,
                "rejected": ["t14s-lfm3"],
            }],
        }

        with mock.patch("fluxibri.gate_http.fetch_channels", return_value=payload):
            with ask._InflightPoller(
                "http://127.0.0.1:8091/v1/chat/completions",
                emit_live=lambda **kw: events.append(kw),
                show_cli=False,
                interval_s=0.05,
            ):
                deadline = time.monotonic() + 1.0
                while len(events) < 3 and time.monotonic() < deadline:
                    time.sleep(0.02)
        self.assertTrue(any(e.get("kind") == "cluster" and e.get("busy") == 1
                            and e.get("active_channels") == ["jetson"] for e in events))
        self.assertTrue(any(e.get("kind") == "route" and e.get("warm") is False
                            and e.get("channel") == "jetson" for e in events))
        self.assertTrue(any(e.get("kind") == "stage" and e.get("stage") == "waking"
                            and "cold start" in e.get("label", "") for e in events))


    def test_find_unverified_urls_flags_fabricated_links(self):
        from fluxibri.answer_sources import find_unverified_urls

        answer = (
            "Quellen:\n"
            "- https://www.tjorncamping.se/\n"
            "- https://www.bergslagen.se/**\n"
            "- https://example.org/verified/\n"
            "- https://www.user-link.de/route"
        )
        flagged = find_unverified_urls(
            answer,
            verified_sources=[{"url": "https://example.org/verified"}],
            allowed_text="Schau mal https://www.user-link.de/route",
        )
        self.assertEqual(flagged, ["https://www.tjorncamping.se/", "https://www.bergslagen.se/"])
        self.assertEqual(
            find_unverified_urls(
                "https://example.org/verified",
                verified_sources=[{"url": "http://example.org/verified"}],
            ),
            ["https://example.org/verified"],
        )

    def test_unbacked_work_claims_are_flagged_without_tool_success(self):
        from fluxibri.answer_sources import find_unbacked_work_claims

        self.assertEqual(find_unbacked_work_claims("Ich habe die Notiz gespeichert.", set()),
                         ["note_write"])
        self.assertEqual(find_unbacked_work_claims("I have written the note.", set()),
                         ["note_write"])
        self.assertEqual(find_unbacked_work_claims("Die EdgeEver-Notiz wurde erstellt.", set()),
                         ["workspace_write"])
        self.assertEqual(find_unbacked_work_claims("Die Datei wurde als PDF exportiert.", set()),
                         ["document_export"])
        self.assertEqual(find_unbacked_work_claims("Ich habe die Notiz gespeichert.", {"note_write"}), [])
        self.assertEqual(find_unbacked_work_claims("Die EdgeEver-Notiz wurde erstellt.", {"workspace_write"}), [])
        self.assertEqual(find_unbacked_work_claims("Ich kann die Notiz speichern.", set()), [])
        self.assertEqual(find_unbacked_work_claims("Die Notiz wurde nicht gespeichert.", set()), [])
        self.assertEqual(find_unbacked_work_claims("I can save the note.", set()), [])

    def test_ask_tool_diagnostics_are_bounded_and_prompt_free(self):
        import logging
        diag = ask._AskToolDiagnosticsLogger(max_entries=3)
        diag.log(logging.INFO, "started", extra={
            "event": "tool.start",
            "fields": {"tool": "web_search", "query": "TOP_SECRET_PROMPT", "arguments": {"secret": "tok_123"}},
        })
        diag.log(logging.DEBUG, "raw result", extra={
            "event": "tool.result",
            "fields": {"tool": "web_search", "result": "PRIVATE_CONTENT"},
        })
        diag.log(logging.INFO, "fetched", extra={
            "event": "tool.source_fetched",
            "fields": {
                "url": "https://www.example.org/private-path?token=secret123",
                "chars": 1200, "raw_chars": 4500,
            },
        })
        diag.log(logging.INFO, "done", extra={
            "event": "tool.complete",
            "fields": {"tool": "web_search", "source_host": "api.example.org", "duration_ms": 140, "result_chars": 980},
        })
        diag.log(logging.WARNING, "overflow", extra={
            "event": "tool.failed",
            "fields": {"tool": "web_fetch", "error": "TimeoutError('secret-url')"},
        })
        self.assertEqual(len(diag.entries), 3)
        serialized = json.dumps(diag.entries)
        for forbidden in ("TOP_SECRET_PROMPT", "tok_123", "PRIVATE_CONTENT", "secret123", "private-path"):
            self.assertNotIn(forbidden, serialized)
        self.assertEqual(diag.entries[1]["domain"], "example.org")
        self.assertEqual(diag.entries[1]["status"], "fetched")
        self.assertEqual(diag.entries[1]["chars"], 1200)
        self.assertEqual(diag.entries[2]["domain"], "api.example.org")
        self.assertEqual(diag.entries[2]["status"], "ok")
        self.assertEqual(diag.entries[2]["duration_ms"], 140)

    def test_maybe_run_burst_swarm_forwards_turn_instructions(self):
        from fluxibri.answer_sources import SourceCollector
        from fluxibri.task_profile import plan_turn

        captured = {}

        def fake_burst(_url, _prompt, **kwargs):
            captured.update(kwargs)
            return None

        plan = plan_turn(
            "Vergleiche die Veranstaltungen morgen am 27.12.2026 in Hamburg.",
            tools=("web_search", "web_fetch"),
            required_tool="web_search",
        )
        args = mock.Mock(model="", memory_only=False, progress=False, url="http://127.0.0.1:8091", timeout=60.0)
        ti = "Morgen: Sonntag, 27.12.2026."
        with mock.patch("burst_swarm.run_burst_swarm", side_effect=fake_burst):
            res = _REAL_MAYBE_RUN_BURST_SWARM(
                args, "Vergleiche Veranstaltungen morgen", "prompt", plan,
                SourceCollector(), "sys", work=None, resuming=False,
                previous_document="", allowed_browser_url="", context_private=False,
                context_turns=(), emit_live=lambda **_kw: None, report=lambda **_kw: None,
                sink={}, turn_instructions=ti,
            )
        self.assertFalse(res)
        self.assertEqual(captured.get("turn_instructions"), ti)

    def test_post_chat_prunes_stale_tool_outputs_and_captures_power_tokens(self):
        from harness.turn_budget import format_turn_meter, is_pruned_tool_output

        sent_bodies = []
        observed_budgets = []

        class FakeResponse:
            status = 200
            headers = {
                "Content-Type": "application/json",
                "X-Power-Model": "qwen3.5-9b",
                "X-Fluxibri-Channel": "rocm",
                "X-Power-Tier": "large",
                "X-Power-Tokens": "1024",
                "X-Power-Surplus-W": "1420",
                "X-Fluxibri-Warm": "true",
            }

            def read(self):
                return b'{"choices":[{"message":{"content":"Antwort"}}]}'

            def __enter__(self):
                return self

            def __exit__(self, *_exc):
                return False

        def fake_urlopen(request, timeout=None):
            sent_bodies.append(json.loads(request.data.decode("utf-8")))
            return FakeResponse()

        messages = [
            {"role": "system", "content": "System"},
            {"role": "user", "content": "Fasse zusammen"},
            {"role": "tool", "tool_call_id": "t1", "name": "note_read", "content": "Geheime Notiz " * 140},
            {"role": "tool", "tool_call_id": "t2", "name": "web_search", "content": "Ergebnis 2"},
            {"role": "tool", "tool_call_id": "t3", "name": "web_fetch", "content": "Ergebnis 3"},
        ]
        snapshot = json.loads(json.dumps(messages))

        with mock.patch.object(ask.urllib.request, "urlopen", fake_urlopen):
            status, _payload, headers = ask.post_chat(
                "http://127.0.0.1:8091",
                "",
                messages=messages,
                context_window=600,
                tool_round=2,
                max_tool_rounds=3,
                on_budget=observed_budgets.append,
            )

        self.assertEqual(status, 200)
        self.assertEqual(messages, snapshot)
        self.assertEqual(headers["X-Power-Tokens"], "1024")
        dispatched = sent_bodies[0]["messages"]
        self.assertTrue(is_pruned_tool_output(dispatched[2]["content"]))
        self.assertIn("PRIVATE_RESULT", dispatched[2]["content"])
        self.assertEqual(dispatched[3]["content"], "Ergebnis 2")
        self.assertEqual(dispatched[4]["content"], "Ergebnis 3")
        self.assertEqual(len(observed_budgets), 1)
        meter = format_turn_meter(observed_budgets[0])
        self.assertIn("round=2/3", meter)
        self.assertIn("gate=large/1024tok/+1420W", meter)
        self.assertIn("pruned=1", meter)

    def test_run_chat_tool_loop_prunes_oldest_stale_outputs_before_followup_rounds(self):
        from harness.turn_budget import is_pruned_tool_output

        dispatched_rounds = []
        budgets = []
        replies = [
            (200, {"choices": [{"message": {
                "role": "assistant", "content": "",
                "tool_calls": [{"id": "c1", "type": "function",
                                "function": {"name": "note_read", "arguments": '{"name":"privat"}'}}],
            }}]}, {"X-Fluxibri-Channel": "jetson", "X-Power-Tier": "small", "X-Power-Tokens": "512", "X-Power-Surplus-W": "420"}),
            (200, {"choices": [{"message": {
                "role": "assistant", "content": "",
                "tool_calls": [{"id": "c2", "type": "function",
                                "function": {"name": "current_time", "arguments": "{}"}}],
            }}]}, {"X-Fluxibri-Channel": "jetson", "X-Power-Tier": "small", "X-Power-Tokens": "512", "X-Power-Surplus-W": "430"}),
            (200, {"choices": [{"message": {
                "role": "assistant", "content": "",
                "tool_calls": [{"id": "c3", "type": "function",
                                "function": {"name": "current_time", "arguments": "{}"}}],
            }}]}, {"X-Fluxibri-Channel": "jetson", "X-Power-Tier": "small", "X-Power-Tokens": "512", "X-Power-Surplus-W": "440"}),
            (200, {"choices": [{"message": {"role": "assistant", "content": "Fertig."}}]},
             {"X-Fluxibri-Channel": "jetson", "X-Power-Tier": "small", "X-Power-Tokens": "512", "X-Power-Surplus-W": "450"}),
        ]

        def fake_post(_base, _question, *, messages=None, **_kwargs):
            dispatched_rounds.append(json.loads(json.dumps(messages)))
            return replies[len(dispatched_rounds) - 1]

        def fake_tool(name, _args):
            if name == "note_read":
                return "Vertrauliche Haushaltsnotiz: " + ("Detailtext " * 200)
            return "12:00 Uhr"

        initial = [
            {"role": "system", "content": "System"},
            {"role": "user", "content": "Prüfe die Notiz und Uhrzeit."},
        ]
        initial_copy = json.loads(json.dumps(initial))

        status, payload, _headers, _final_msgs, final_budget = ask.run_chat_tool_loop(
            "http://127.0.0.1:8091",
            initial,
            execute_tool=fake_tool,
            max_rounds=3,
            context_window=600,
            post_fn=fake_post,
            on_budget=budgets.append,
        )

        self.assertEqual(status, 200)
        self.assertEqual(initial, initial_copy)
        self.assertEqual(payload["choices"][0]["message"]["content"], "Fertig.")
        self.assertEqual(len(dispatched_rounds), 4)
        # Before the 4th dispatch (after 3 tool results), the oldest note_read output is pruned with PRIVATE_RESULT intact.
        final_tool_msgs = [m for m in dispatched_rounds[-1] if m.get("role") == "tool"]
        self.assertEqual(len(final_tool_msgs), 3)
        self.assertTrue(is_pruned_tool_output(final_tool_msgs[0]["content"]))
        self.assertIn("PRIVATE_RESULT", final_tool_msgs[0]["content"])
        self.assertEqual(final_tool_msgs[1]["content"], "12:00 Uhr")
        self.assertEqual(final_tool_msgs[2]["content"], "12:00 Uhr")
        self.assertEqual(final_budget.tool_round, 3)
        self.assertEqual(final_budget.power_tier, "small")
        self.assertEqual(final_budget.power_tokens, 512)
        self.assertEqual(len(budgets), 4)

    def test_ask_emits_turn_budget_live_event_and_prompt_free_telemetry(self):
        from fluxibri.presentation import LIVE_EVENT_PREFIX

        logged = []
        err = io.StringIO()
        out = io.StringIO()
        with mock.patch.dict(os.environ, {"FLUXIBRI_ASK_LIVE_EVENTS": "1", "FLUXIBRI_EDGEEVER": "0"}), \
                mock.patch.object(ask, "append_ask_event", side_effect=logged.append), \
                mock.patch.object(ask, "_InflightPoller", return_value=contextlib.nullcontext()), \
                mock.patch.object(
                    ask, "post_chat",
                    return_value=(
                        200,
                        {"choices": [{"message": {"content": "Sonnig."}}]},
                        {"X-Power-Model": "m1", "X-Fluxibri-Channel": "jetson",
                         "X-Power-Tier": "small", "X-Power-Tokens": "512", "X-Power-Surplus-W": "650"},
                    ),
                ), \
                contextlib.redirect_stdout(out), \
                contextlib.redirect_stderr(err):
            code = ask.main(["--runner", "chat", "--no-memory", "--progress", "Wie ist der Stand?"])

        self.assertEqual(code, 0)
        lines = err.getvalue().splitlines()
        self.assertTrue(any(line.startswith("[turn-budget] ctx=") and "gate=small/512tok/+650W" in line for line in lines))
        live = [json.loads(line[len(LIVE_EVENT_PREFIX):]) for line in lines if line.startswith(LIVE_EVENT_PREFIX)]
        budget_events = [ev for ev in live if ev.get("kind") == "budget"]
        self.assertEqual(len(budget_events), 1)
        self.assertEqual(budget_events[0]["power_tier"], "small")
        self.assertEqual(budget_events[0]["power_tokens"], 512)
        self.assertIn("[turn-budget]", budget_events[0]["meter"])
        self.assertEqual(len(logged), 1)
        self.assertEqual(logged[0]["turn_budget"]["power_tier"], "small")
        self.assertNotIn("Wie ist der Stand?", json.dumps(logged[0]["turn_budget"]))

    def test_sanitize_out_of_range_citations_strips_phantoms_and_preserves_code(self):
        from fluxibri.presentation import sanitize_out_of_range_citations

        cleaned, removed = sanitize_out_of_range_citations(
            "Es wird sonnig mit 20°C und 25°C. Die Quellenlage: [2]", 0
        )
        self.assertEqual(cleaned, "Es wird sonnig mit 20°C und 25°C.")
        self.assertEqual(removed, [2])
        self.assertEqual(sanitize_out_of_range_citations(cleaned, 0), (cleaned, []))

        cleaned2, removed2 = sanitize_out_of_range_citations(
            "Laut Bericht [1, 4] stabil (Quelle: [3]).\nQuelle: [5]", 2
        )
        self.assertEqual(cleaned2, "Laut Bericht [1] stabil.")
        self.assertEqual(removed2, [3, 4, 5])

        # Preserve valid Round-2 source numbers explicitly.
        kept, removed_r2 = sanitize_out_of_range_citations(
            "Messwert 6 °C [4] und 24 km/h [5], aber nicht [2].",
            3,
            valid_numbers={1, 4, 5},
        )
        self.assertEqual(kept, "Messwert 6 °C [4] und 24 km/h [5], aber nicht.")
        self.assertEqual(removed_r2, [2])

        # Never corrupt fenced code, inline code, or array indexing.
        code_reply = "Nutze `arr[1]` oder:\n```python\nx = [1, 2]\ny = items[3]\n```\nEnde."
        self.assertEqual(sanitize_out_of_range_citations(code_reply, 0), (code_reply, []))

    def test_ask_sanitizes_out_of_range_citations_when_zero_sources_exist(self):
        logged = []
        receipt = self.root / "oor-receipt.json"
        self.pi.prompt.return_value = {
            "text": "Es werden 20°C und 25°C. Die Quellenlage: [2]",
            "stop_reason": "stop",
        }
        with mock.patch.object(ask, "append_ask_event", side_effect=logged.append):
            code, answer, _ = self.ask(
                "--no-memory", "--result-receipt", str(receipt),
                "Hallo, fasse kurz zusammen.",
            )
        self.assertEqual(code, 0)
        self.assertNotIn("[2]", answer)
        self.assertNotIn("Die Quellenlage", answer)
        saved = json.loads(receipt.read_text(encoding="utf-8"))
        self.assertNotIn("[2]", saved["answer"])
        self.assertEqual(saved["out_of_range_citations"], [2])
        self.assertEqual(len(logged), 1)
        self.assertEqual(logged[0]["sources_count"], 0)
        self.assertEqual(logged[0]["out_of_range_citations"], [2])

    def test_short_prior_answer_with_citation_upgrades_context_followup_to_large(self):
        r1 = self.root / "ctx1.json"
        r2 = self.root / "ctx2.json"
        # Short (<240 chars) prior reply containing a verified URL (no sources list)
        # still upgrades a follow-up turn to large so synthesis/verification avoids 2B.
        self.pi.prompt.return_value = {
            "text": "Kurzfassung laut https://example.org/bericht.",
            "stop_reason": "stop",
        }
        code, _, _ = self.ask(
            "--record-conversation", "--result-receipt", str(r1),
            "Prüfe https://example.org/bericht kurz.",
        )
        self.assertEqual(code, 0)
        s1 = json.loads(r1.read_text(encoding="utf-8"))["session_id"]

        seen_options = {}
        seen_models = []

        def followup(_prompt, **options):
            seen_options.update(options)
            seen_models.append(self.pi_type.call_args.kwargs["model"])
            return {"text": "Nachprüfung erfolgt.", "stop_reason": "stop"}

        self.pi.prompt.side_effect = followup
        code, _, _ = self.ask(
            "--context-session", s1, "--result-receipt", str(r2),
            "Ordne das bitte nochmal genauer ein.",
        )
        self.assertEqual(code, 0)
        self.assertEqual(seen_options.get("required_tier"), "large")
        self.assertNotIn("prefer_small", seen_options)
        self.assertEqual(seen_models, ["agent"])

    def test_runtime_model_fleet_preserves_tier_continuation_prepare_and_retry(self):
        from fluxibri.answer_sources import SourceCollector
        from fluxibri.task_profile import plan_turn

        fleet_cfg = self.root / "fleet-config.json"
        fleet_cfg.write_text(json.dumps({"runtime": {"model": "fleet"}}), encoding="utf-8")
        concrete_cfg = self.root / "concrete-config.json"
        concrete_cfg.write_text(
            json.dumps({"runtime": {"model": "gpu-text:qwen3.5-9b"}}),
            encoding="utf-8",
        )
        base_env = {k: v for k, v in os.environ.items() if k != "FLUXIBRI_ASK_MODEL"}
        fleet_env = {**base_env, "FLUXIBRI_CONFIG": str(fleet_cfg)}

        with mock.patch.object(ask, "_default_configured_model", _REAL_DEFAULT_CONFIGURED_MODEL), \
                mock.patch.dict(os.environ, fleet_env, clear=True):
            # 1. Work/dossier planning keeps required_tier="large" and prepare_tool="web_search"
            #    while routing to "fleet".
            seen_work_options = {}
            seen_work_models = []

            def capture_work(_prompt, **options):
                seen_work_options.update(options)
                seen_work_models.append(self.pi_type.call_args.kwargs["model"])
                return {"text": "Dossier."}

            self.pi.prompt.side_effect = capture_work
            code, _, _ = self.ask(
                "--no-memory", "Schreibe ein Dossier zum aktuellen Stand des ITER.",
            )
            self.assertEqual(code, 1)
            self.assertEqual(seen_work_models, ["fleet"])
            self.assertEqual(seen_work_options.get("required_tier"), "large")
            self.assertEqual(seen_work_options.get("required_tool"), "web_search")
            self.assertEqual(seen_work_options.get("followup_tool"), "note_write")
            self.assertEqual(seen_work_options.get("prepare_tool"), "web_search")
            self.assertNotIn("prefer_small", seen_work_options)

            # 2. Multi-turn context_continuation still upgrades to required_tier="large"
            #    and routes via "fleet".
            r1 = self.root / "fleet-ctx1.json"
            r2 = self.root / "fleet-ctx2.json"
            self.pi.prompt.side_effect = None
            self.pi.prompt.return_value = {
                "text": "Kurzfassung laut https://example.org/bericht.",
                "stop_reason": "stop",
            }
            code, _, _ = self.ask(
                "--record-conversation", "--result-receipt", str(r1),
                "Prüfe https://example.org/bericht kurz.",
            )
            self.assertEqual(code, 0)
            s1 = json.loads(r1.read_text(encoding="utf-8"))["session_id"]

            seen_ctx_options = {}
            seen_ctx_models = []

            def followup(_prompt, **options):
                seen_ctx_options.update(options)
                seen_ctx_models.append(self.pi_type.call_args.kwargs["model"])
                return {"text": "Nachprüfung erfolgt.", "stop_reason": "stop"}

            self.pi.prompt.side_effect = followup
            code, _, _ = self.ask(
                "--context-session", s1, "--result-receipt", str(r2),
                "Ordne das bitte nochmal genauer ein.",
            )
            self.assertEqual(code, 0)
            self.assertEqual(seen_ctx_options.get("required_tier"), "large")
            self.assertNotIn("prefer_small", seen_ctx_options)
            self.assertEqual(seen_ctx_models, ["fleet"])

            # 3. Incomplete small read-only turn retries at required_tier="large" on "fleet".
            self.pi_type.reset_mock()
            self.pi.prompt.reset_mock()
            self.pi.prompt.side_effect = [
                {"text": "Anfang", "stop_reason": "length"},
                {"text": "Fertige Fleet-Antwort.", "stop_reason": "stop"},
            ]
            code, out, _ = self.ask("--no-memory", "Erkläre mir das.")
            self.assertEqual(code, 0)
            self.assertEqual(out.strip(), "Fertige Fleet-Antwort.")
            self.assertEqual(
                [call.kwargs["required_tier"] for call in self.pi.prompt.call_args_list],
                ["small", "large"],
            )
            self.assertEqual(
                [call.kwargs["model"] for call in self.pi_type.call_args_list],
                ["fluxibri-small", "fleet"],
            )
            self.assertIs(self.pi.prompt.call_args_list[1].kwargs.get("prefer_small"), False)

            # 4. Burst swarm treats "fleet" as an auto pool, whereas a concrete pin disables it.
            burst_plan = plan_turn(
                "Vergleiche die Veranstaltungen morgen am 27.12.2026 in Hamburg.",
                tools=("web_search", "web_fetch"),
                required_tool="web_search",
            )
            for model_arg, expected_calls in (("fleet", 1), ("worker:pin", 0)):
                args = mock.Mock(
                    model=model_arg, memory_only=False, progress=False,
                    url="http://127.0.0.1:8091", timeout=60.0,
                )
                with mock.patch("burst_swarm.run_burst_swarm", return_value=None) as run_burst:
                    _REAL_MAYBE_RUN_BURST_SWARM(
                        args, "Vergleiche Veranstaltungen morgen", "prompt", burst_plan,
                        SourceCollector(), "sys", work=None, resuming=False,
                        previous_document="", allowed_browser_url="", context_private=False,
                        context_turns=(), emit_live=lambda **_kw: None, report=lambda **_kw: None,
                        sink={}, turn_instructions="",
                    )
                self.assertEqual(run_burst.call_count, expected_calls)

        # Concrete runtime.model in config.json still disables automatic preparation.
        concrete_env = {**base_env, "FLUXIBRI_CONFIG": str(concrete_cfg)}
        with mock.patch.object(ask, "_default_configured_model", _REAL_DEFAULT_CONFIGURED_MODEL), \
                mock.patch.dict(os.environ, concrete_env, clear=True):
            seen_concrete_options = {}

            def capture_concrete(_prompt, **options):
                seen_concrete_options.update(options)
                return {"text": "Dossier."}

            self.pi_type.reset_mock()
            self.pi.prompt.side_effect = capture_concrete
            code, _, _ = self.ask(
                "--no-memory", "Schreibe ein Dossier zum aktuellen Stand des ITER.",
            )
            self.assertEqual(code, 1)
            self.assertEqual(self.pi_type.call_args.kwargs["model"], "gpu-text:qwen3.5-9b")
            self.assertNotIn("prepare_tool", seen_concrete_options)

    def test_grounded_repair_loop_replaces_fabricated_measurements_and_logs_count(self):
        from fluxibri.tools import FluxibriToolbox

        logged = []
        calls = []
        empty_shell_evidence = (
            "Quelle: https://portal.example/sylt\n"
            "Beleg [1]\n"
            "| 30.12.2026 | 31.12.2026 |\n"
            "| --- | --- |\n"
            "Detailansicht für Sylt-Ost"
        )

        def fake_search(_query, _limit, **kwargs):
            sources = kwargs.get("sources")
            if sources is not None:
                sources.add("https://portal.example/sylt", "| 30.12.2026 | 31.12.2026 |")
            return empty_shell_evidence

        def run_pi(prompt, **options):
            calls.append((prompt, options, self.pi_type.call_args.kwargs["model"]))
            if len(calls) == 1:
                tool_reply = self.tool("web_search", {"query": "Sylt Werte am 31.12.2026"})
                self.assertFalse(tool_reply["is_error"])
                self.assertIn("[Quellenprüfung]", tool_reply["result"])
                return {
                    "text": "Es wird sonnig mit 20°C bis 25°C. Quelle: [2]",
                    "stop_reason": "stop",
                }
            # Bounded repair turn receives explicit ungrounded values and disable_tools=True.
            self.assertTrue(options.get("disable_tools"))
            self.assertNotIn("prefer_small", options)
            self.assertIn("20°C", prompt)
            self.assertIn("25°C", prompt)
            return {
                "text": "Die abgerufenen Seiten enthielten keine konkreten Messwerte für den 31.12.2026.",
                "stop_reason": "stop",
            }

        self.pi.prompt.side_effect = run_pi
        with mock.patch.object(ask, "append_ask_event", side_effect=logged.append), \
                mock.patch.object(ask, "FluxibriToolbox", side_effect=lambda **kwargs: (
                    FluxibriToolbox(search_with_source_fn=fake_search, **kwargs))):
            code, answer, _ = self.ask(
                "--no-memory", "Wie sind die Werte am 31.12.2026 auf Sylt?",
            )

        self.assertEqual(code, 0)
        self.assertEqual(len(calls), 2)
        self.assertEqual(calls[1][2], "agent")
        self.assertNotIn("20°C", answer)
        self.assertNotIn("25°C", answer)
        self.assertNotIn("[2]", answer)
        self.assertIn("keine konkreten Messwerte", answer)
        self.assertEqual(len(logged), 1)
        self.assertEqual(logged[0]["ungrounded_measurements_count"], 2)
        # Telemetry must stay prompt/value-free (count only).
        self.assertNotIn("20°C", json.dumps(logged[0]))

    def test_grounded_repair_fails_honest_when_repair_still_fabricates_numbers(self):
        from fluxibri.tools import FluxibriToolbox

        logged = []
        calls = []
        empty_shell_evidence = (
            "Quelle: https://portal.example/sylt\n"
            "Beleg [1]\n"
            "30.12.2026\n31.12.2026\nDetailansicht für Sylt-Ost"
        )

        def fake_search(_query, _limit, **kwargs):
            sources = kwargs.get("sources")
            if sources is not None:
                sources.add("https://portal.example/sylt", "30.12.2026\n31.12.2026")
            return empty_shell_evidence

        def run_pi(_prompt, **_options):
            calls.append(1)
            if len(calls) == 1:
                self.tool("web_search", {"query": "Sylt Daten am 31.12.2026"})
                return {"text": "Zwischen 20°C und 25°C.", "stop_reason": "stop"}
            # Second attempt STILL hallucinates an ungrounded measurement!
            return {"text": "Wahrscheinlich 18°C.", "stop_reason": "stop"}

        self.pi.prompt.side_effect = run_pi
        with mock.patch.object(ask, "append_ask_event", side_effect=logged.append), \
                mock.patch.object(ask, "FluxibriToolbox", side_effect=lambda **kwargs: (
                    FluxibriToolbox(search_with_source_fn=fake_search, **kwargs))):
            code, answer, _ = self.ask(
                "--no-memory", "Wie sind die Daten am 31.12.2026 auf Sylt?",
            )

        self.assertEqual(code, 0)
        self.assertEqual(len(calls), 2)
        self.assertNotIn("18°C", answer)
        self.assertNotIn("20°C", answer)
        self.assertIn("nicht belastbar belegen", answer)
        # Uncited junk source cards are suppressed on the honest refusal.
        self.assertNotIn("https://portal.example/sylt", answer)
        self.assertEqual(logged[0]["ungrounded_measurements_count"], 2)
        self.assertEqual(logged[0]["sources_count"], 0)

    def test_grounded_web_answer_with_verified_numbers_skips_repair_turn(self):
        from fluxibri.tools import FluxibriToolbox

        logged = []
        calls = []
        real_evidence = (
            "Quelle: https://station.example/sylt\n"
            "Beleg [1]\n"
            "Donnerstag, 31.12.2026 | 4 °C / 1 °C | Wind 28 km/h | Anteil 80 %"
        )

        def fake_search(_query, _limit, **kwargs):
            sources = kwargs.get("sources")
            if sources is not None:
                sources.add("https://station.example/sylt", "Donnerstag, 31.12.2026: 4 °C / 1 °C, 28 km/h, 80 %")
            return real_evidence

        def run_pi(_prompt, **_options):
            calls.append(1)
            tool_reply = self.tool("web_search", {"query": "Sylt Station am 31.12.2026"})
            self.assertFalse(tool_reply["is_error"])
            self.assertNotIn("[Quellenprüfung]", tool_reply["result"])
            return {
                "text": "Am 31.12.2026 liegen die Werte bei 4°C bis 1°C, 28 km/h und 80% [1].",
                "stop_reason": "stop",
            }

        self.pi.prompt.side_effect = run_pi
        with mock.patch.object(ask, "append_ask_event", side_effect=logged.append), \
                mock.patch.object(ask, "FluxibriToolbox", side_effect=lambda **kwargs: (
                    FluxibriToolbox(search_with_source_fn=fake_search, **kwargs))):
            code, answer, _ = self.ask(
                "--no-memory", "Wie sind die Messwerte am 31.12.2026 auf Sylt?",
            )

        self.assertEqual(code, 0)
        self.assertEqual(len(calls), 1)
        self.assertIn("4°C", answer)
        self.assertIn("[1]", answer)
        self.assertEqual(logged[0]["ungrounded_measurements_count"], 0)
        self.assertEqual(logged[0]["out_of_range_citations"], [])

    def test_tty_renders_openui_while_receipt_and_session_keep_raw_block(self):
        raw_reply = (
            "Aktuell steht reichlich Solarstrom bereit.\n\n"
            "```openui\n"
            "root = Stack([stats, chart])\n"
            'stats = MetricRow([Metric("Solar Surplus", "+1.420 W", "+18%", "ok")])\n'
            'chart = BarChart("Throughput", [Bar("gpu-text", 150, 180, "tok/s", "ok")])\n'
            "```"
        )
        self.pi.prompt.return_value = {"text": raw_reply, "stop_reason": "stop"}
        receipt = self.root / "openui_tty.json"

        with mock.patch.object(ask, "_stdout_is_tty", return_value=True), \
                mock.patch.dict(os.environ, {"NO_COLOR": "1"}):
            code, out, _ = self.ask(
                "--record-conversation", "--result-receipt", str(receipt),
                "Vergleiche Solar und Durchsatz kurz.",
            )

        self.assertEqual(code, 0)
        self.assertIn("Aktuell steht reichlich Solarstrom bereit.", out)
        self.assertIn("╭", out)
        self.assertIn("█", out)
        self.assertIn("+1.420 W", out)
        self.assertNotIn("```openui", out)

        saved = json.loads(receipt.read_text(encoding="utf-8"))
        self.assertEqual(saved["answer"], raw_reply)
        history = self.service.history(saved["session_id"])
        self.assertEqual(history["turns"][-1]["assistant"], raw_reply)

    def test_piped_stdout_preserves_raw_openui_block(self):
        raw_reply = (
            "Kurzer Vergleich.\n\n"
            "```openui\n"
            'Badge("Solar OK", "ok")\n'
            "```"
        )
        self.pi.prompt.return_value = {"text": raw_reply, "stop_reason": "stop"}
        receipt = self.root / "openui_pipe.json"
        code, out, _ = self.ask(
            "--no-memory", "--result-receipt", str(receipt), "Status?",
        )
        self.assertEqual(code, 0)
        self.assertEqual(out.strip(), raw_reply)
        self.assertEqual(json.loads(receipt.read_text(encoding="utf-8"))["answer"], raw_reply)

    def test_tty_invalid_openui_block_falls_back_cleanly(self):
        invalid_reply = (
            "Antwort mit ungültigem Block.\n\n"
            "```openui\n"
            'root = UnknownWidget("broken")\n'
            "```"
        )
        self.pi.prompt.return_value = {"text": invalid_reply, "stop_reason": "stop"}
        with mock.patch.object(ask, "_stdout_is_tty", return_value=True), \
                mock.patch.dict(os.environ, {"NO_COLOR": "1"}):
            code, out, _ = self.ask("--no-memory", "Test?")
        self.assertEqual(code, 0)
        self.assertEqual(out.strip(), invalid_reply)

    def test_ask_system_prompt_carries_openui_guidance(self):
        self.assertIn("```openui", ask.SYSTEM_PROMPT)
        self.assertIn("MetricRow/Metric", ask.SYSTEM_PROMPT)


if __name__ == "__main__":
    unittest.main()
