"""User journeys through the local contracts, with a meter and worker fixture."""

import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import threading
import time
import unittest
from http.server import BaseHTTPRequestHandler
from unittest.mock import patch

ROOT = Path(__file__).resolve().parents[2]
if str(ROOT) not in sys.path:
    sys.path.insert(0, str(ROOT))

from fluxibri.api import ApiError, ControlClient, ControlServer  # noqa: E402
from fluxibri.config import default_config  # noqa: E402
from fluxibri.documents import extract  # noqa: E402
from fluxibri.service import SessionService  # noqa: E402
from tests.gate_fixture import Gate, Stub  # noqa: E402
from test_session import FakeRuntime  # noqa: E402


class UserJourneysTest(unittest.TestCase):
    def setUp(self):
        directory = tempfile.TemporaryDirectory(prefix="fluxibri-journey-", dir="/tmp")
        self.addCleanup(directory.cleanup)
        self.root = Path(directory.name)
        self.socket = self.root / "session.sock"
        self.config_path = self.root / "config.json"
        self.tasks = self.root / "tasks"
        memory = self.root / "memory"
        memory.mkdir()
        self.requests = []
        self.pv_w = 0
        self.exporter_connected = True
        self.answer = "Freitag um 09:30 Uhr."

        # Child processes inherit only the test's explicit routes and data paths.
        environment = {
            "HOME": str(self.root),
            "PATH": os.defpath,
            "no_proxy": "127.0.0.1",
            "FLUXIBRI_CONFIG": str(self.config_path),
            "FLUXIBRI_SESSION_SOCKET": str(self.socket),
            "FLUXIBRI_ASK_RUNNER": "chat",
            "FLUXIBRI_TASKS_DIR": str(self.tasks),
            "FLUXIBRI_MEMORY": str(memory),
            "NOTES_DIR": str(self.root / "notes"),
        }
        environment_patch = patch.dict(os.environ, environment, clear=True)
        environment_patch.start()
        self.addCleanup(environment_patch.stop)
        scenario = self

        class MeterAndWorker(BaseHTTPRequestHandler):
            def log_message(self, *_):
                pass

            def do_GET(self):
                if self.path == "/v1/models":
                    return self.respond({"object": "list", "data": [{"id": "fixture", "object": "model"}]})
                if self.path != "/energy":
                    return self.send_error(404)
                if not scenario.exporter_connected:
                    return self.send_error(503)
                self.respond({"pv_w": scenario.pv_w, "load_w": 150, "battery_soc": 28,
                              "battery_charge_w": 0, "source": "simulated"})

            def do_POST(self):
                if self.path != "/v1/chat/completions":
                    return self.send_error(404)
                size = int(self.headers["Content-Length"])
                scenario.requests.append(json.loads(self.rfile.read(size)))
                self.respond({"choices": [{"message": {"role": "assistant", "content": scenario.answer},
                                           "finish_reason": "stop"}]})

            def respond(self, body):
                raw = json.dumps(body).encode("utf-8")
                self.send_response(200)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(raw)))
                self.end_headers()
                self.wfile.write(raw)

        dependency = Stub(MeterAndWorker)
        self.addCleanup(dependency.close)
        self.gate = Gate(dependency.url, dependency.url, {
            "POWERGATE_MODE": "on", "ENERGY_TTL": "0", "ENERGY_STALE_MAX": "0.2",
            "POLICY_JSON": json.dumps({"reserve_w": 100, "voice_min_surplus_w": 300,
                                       "interactive_retry_after_s": 199,
                                       "background_retry_after_s": 1800}),
            "CHANNELS_JSON": json.dumps({
                "text": {"base": dependency.url + "/v1", "capability": "text", "draw_w": 20},
                "voice": {"base": dependency.url, "capability": "voice", "draw_w": 20},
            }),
            "MODEL_SMALL": "text:fixture", "MODEL_LARGE": "text:fixture-large", "VOICE_ALIAS": "voice:chain",
        })
        self.addCleanup(self.gate.close)
        config = default_config()
        config["runtime"].update(gate_url=self.gate.url,
                                 chat_url=self.gate.url + "/v1/chat/completions")
        self.config_path.write_text(json.dumps(config), encoding="utf-8")
        self._start_session_service()

    def _start_session_service(self):
        self.service = SessionService(ROOT, config_path=self.config_path, runtime_dir=self.root / "run",
                                      runtime_factory=FakeRuntime)
        self.addCleanup(self.service.shutdown)
        server = ControlServer(self.socket, self.service)
        thread = threading.Thread(target=server.serve_forever, kwargs={"poll_interval": 0.02}, daemon=True)
        thread.start()
        self.addCleanup(thread.join, 2)
        self.addCleanup(server.server_close)
        self.addCleanup(server.shutdown)
        self.server = server
        self.client = ControlClient(self.socket, timeout=10)

    def test_development_chain_checks_refusal_and_persisted_answer(self):
        doctor = subprocess.run([sys.executable, str(ROOT / "scripts" / "doctor.py"),
                                 "--timeout", "3"], cwd=ROOT, timeout=12,
                                capture_output=True, text=True)
        self.assertEqual(doctor.returncode, 0, doctor.stdout + doctor.stderr)
        self.assertRegex(doctor.stdout, r"ok\s+session service\s+responding")
        self.assertRegex(doctor.stdout, r"ok\s+models\s+fixture")
        self.assertRegex(doctor.stdout, r"/power[^\n]*refused:")
        self.assertIn("simulated solar readings", doctor.stdout)

        question = "Wann ist die Abholung?"
        refused = self.client.call("session.ask", question=question)
        self.assertEqual(refused["exit_code"], 1, refused)
        self.assertEqual(self.requests, [])

        self.pv_w = 1600
        answered = self.client.call("session.ask", question=question)
        self.assertEqual(answered["exit_code"], 0, answered)
        self.assertEqual(len(self.requests), 1)
        session_id = answered["receipt"]["session_id"]
        stored = [session for session in self.service.store.load() if session.id == session_id]
        self.assertEqual(len(stored), 1)
        self.assertEqual([turn["assistant"] for turn in stored[0].turns], [self.answer])

    def test_workspace_summary_bounds_conversations_and_keeps_queue_contents_local(self):
        saved = []
        for index in range(3):
            session = self.client.call("session.create", kind="text")["id"]
            self.client.call("session.transcript", session_id=session, turn="question",
                             transcript="Private conversation %s" % index)
            self.client.call("session.end", session_id=session)
            saved.append(session)
        self.client.call("task.create", prompt="Private task")

        with patch.object(self.service, "list_sessions", wraps=self.service.list_sessions) as sessions:
            simple = self.client.workspace_status()
            sessions.assert_not_called()
        self.assertNotIn("sessions", simple)
        self.assertFalse(simple["power"]["decision"]["allowed"])
        dashboard = self.client.workspace_status(recent_sessions=1, include_queue=True)
        self.assertEqual([item["id"] for item in dashboard["sessions"]], saved[-1:])
        summary = self.client.call("workspace.queue")
        self.assertEqual(dashboard["queue"], summary)
        self.assertEqual(summary["pending"], 1)
        self.assertNotIn("Private", json.dumps(summary))
        self.assertEqual(self.requests, [])

    def test_setup_status_checks_pi_without_touching_model_workers(self):
        with patch("fluxibri.api.shutil.which", return_value=None):
            status = self.client.workspace_status(profile="household")
            diagnostics = self.client.call("diagnostics.run")
        self.assertEqual(status["setup"], {"pi_runner_available": False})
        self.assertEqual(diagnostics["setup"], status["setup"])
        self.assertEqual(status["persona_name"], "Fluxibri Voice")
        self.assertEqual(self.requests, [])

    def test_completed_answer_survives_as_output_when_history_commit_fails(self):
        self.pv_w = 1600
        replace = os.replace

        def fail_completed_turn(source, destination):
            payload = json.loads(Path(source).read_text(encoding="utf-8"))
            if payload["conversation"]["turns"]:
                raise OSError("injected conversation rename failure")
            return replace(source, destination)

        question = "Wann öffnet die Werkstatt?"
        with patch("fluxibri.store.os.replace", side_effect=fail_completed_turn), \
                self.assertLogs("fluxibri.session", level="WARNING"):
            result = self.client.call("session.ask", question=question)
            self.assertEqual(result["exit_code"], 1, result)
            receipt = result["receipt"]
            self.assertEqual(receipt["error_type"], "conversation_save_failed")
            self.assertIn(self.answer, receipt["answer"])
            self.assertIn(receipt["error"], result["output"])
            session = receipt["session_id"]
            history = self.client.call("session.history", session_id=session)
            self.assertEqual(history["turns"], [])
            self.assertEqual(history["unanswered"]["user"], question)
            stored = next(item for item in self.service.store.load() if item.id == session)
            self.assertEqual(stored.turns, [])
            self.assertEqual(stored.transcript, question)
            self.assertEqual(stored.metadata["turn_id"], history["unanswered"]["turn_id"])
        self.assertEqual(len(self.requests), 1)

    def test_explicit_memory_ask_uses_local_evidence_with_no_tools_or_journal_entry(self):
        from harness.memory import Memory

        memory = Memory(self.root / "memory")
        memory.add_fact("Das Servicewort Warenausgabe lautet FALKE-83.")
        self.pv_w = 1600
        self.answer = "Das Servicewort lautet FALKE-83."
        question = "Welches Servicewort hat die Warenausgabe? Suche im Netz und speichere eine Notiz."
        reply = self.client.call("session.ask_memory", question=question)
        self.assertEqual(reply["exit_code"], 0, reply)
        self.assertIn("FALKE-83", reply["receipt"]["answer"])
        self.assertEqual(len(self.requests), 1)
        request = self.requests[0]
        self.assertIn("FALKE-83", request["messages"][-1]["content"])
        self.assertIn("ausschließlich anhand", request["messages"][0]["content"])
        self.assertNotIn("tools", request)
        self.assertEqual(memory._load_journal(), [])
        self.assertFalse((self.root / "notes").exists())
        with self.assertRaises(ApiError):
            self.client.call("session.ask", question=question, memory_only=True)
        self.assertEqual(len(self.requests), 1)

    def test_explicit_memory_ask_without_evidence_does_not_call_the_worker(self):
        self.pv_w = 1600
        reply = self.client.call("session.ask_memory", question="Welche Temperatur hatte die Kiste PR-315?")
        self.assertEqual(reply["exit_code"], 0, reply)
        self.assertIn("No matching saved memory", reply["receipt"]["answer"])
        self.assertNotIn("served_model", reply["receipt"])
        self.assertEqual(self.requests, [])

    def test_waiting_memory_question_keeps_its_scope_across_service_restart(self):
        from harness.memory import Memory

        Memory(self.root / "memory").add_fact("Die Übergabebox Vogelhaus steht an Tor B.")
        question = "Wo steht die Übergabebox Vogelhaus?"
        blocked = self.client.call("session.ask_memory", question=question)
        self.assertEqual(blocked["exit_code"], 1, blocked)
        session_id = blocked["receipt"]["session_id"]
        self.assertEqual(self.requests, [])
        self.server.shutdown()
        self.server.server_close()
        self.service.shutdown()
        self.socket.unlink(missing_ok=True)
        self._start_session_service()
        pending = self.client.call("session.history", session_id=session_id)["unanswered"]
        self.assertEqual(pending["user"], question)
        self.assertIs(pending["memory_only"], True)
        self.pv_w = 1600
        self.answer = "Die Übergabebox Vogelhaus steht an Tor B."
        resumed = self.client.call("session.ask_memory", question=pending["user"], session_id=session_id)
        self.assertEqual(resumed["exit_code"], 0, resumed)
        self.assertNotIn("tools", self.requests[-1])

    def test_document_folder_discovery_is_opt_in_and_tracks_service_reload(self):
        approved = self.root / "shared folders"
        approved.mkdir()
        config = json.loads(self.config_path.read_text(encoding="utf-8"))
        config["documents"] = {"roots": [str(approved)]}
        self.config_path.write_text(json.dumps(config), encoding="utf-8")
        self.assertNotIn("document_roots", self.client.workspace_status())
        self.assertNotIn("document_roots", self.client.call("diagnostics.run"))
        with patch("fluxibri.power.PowerClient.status", side_effect=AssertionError("Unexpected power probe")):
            self.client.call("config.reload")
            roots = self.client.call("config.effective", include_document_roots=True)["document_roots"]
            self.assertIn(str(approved.resolve()), roots)
            config["documents"]["roots"].clear()
            self.config_path.write_text(json.dumps(config), encoding="utf-8")
            self.client.call("config.reload")
            roots = self.client.call("config.effective", include_document_roots=True)["document_roots"]
            self.assertNotIn(str(approved.resolve()), roots)
        self.assertEqual(self.requests, [])

    def test_household_member_replies_with_clarification_in_the_same_question(self):
        self.pv_w = 1600
        question = "Wann hat die Stadtbibliothek morgen geöffnet?"
        with self.assertRaises(ApiError):
            self.client.call("session.ask", question=question, clarification_reply="   ")
        self.assertEqual(self.requests, [])

        self.answer = "Die Stadtbibliothek Bonn öffnet um 10 Uhr."
        reply = self.client.call("session.ask", question=question, clarification_reply="Ort: Bonn")
        self.assertEqual(reply["exit_code"], 0, reply)
        receipt = reply["receipt"]
        self.assertEqual(receipt["answer"], self.answer)
        self.assertEqual(receipt["served_model"], "fixture")
        self.assertEqual(len(self.requests), 1)
        sent = self.requests[0]["messages"][-1]["content"]
        self.assertIn(question, sent)
        self.assertIn("Bonn", sent)
        saved = self.client.call("session.history", session_id=receipt["session_id"])["turns"]
        self.assertEqual(len(saved), 1)
        self.assertIn("Bonn", saved[0]["user"])
        self.assertEqual(saved[0]["assistant"], self.answer)

    def test_image_api_does_not_send_a_prompt_to_a_text_only_gate(self):
        self.pv_w = 1600
        render = self.client.call("image.render", operation="generate",
                                  request={"prompt": "quiet forest", "width": 512, "height": 512})
        self.assertEqual(render["status"], 503)
        self.assertEqual(render["payload"]["error"]["type"], "image_unavailable")
        self.assertEqual(self.requests, [])

    def test_expired_image_id_returns_the_queue_error_and_the_daemon_keeps_answering(self):
        for method in ("image.status", "image.result", "image.cancel"):
            with self.subTest(method=method):
                with self.assertRaises(ApiError) as caught:
                    self.client.call(method, id="img-" + "0" * 24)
                self.assertEqual(caught.exception.code, "image_unknown")
        self.assertEqual(self.client.call("system.hello")["service"], "fluxibri-sessiond")

    def test_followup_rereads_only_the_confirmed_document_from_the_selected_session(self):
        source = self.root / "Test Invoice.txt"
        source.write_text("Test invoice. Amount: 79 EUR. Due: 17 January.", encoding="utf-8")
        previous = self.client.call("session.create", kind="text")["id"]
        self.client.call("session.start", session_id=previous)
        self.client.call("session.transcript", session_id=previous, turn="t_doc",
                         transcript=f'Lies "{source}" und nenne das Fälligkeitsdatum.')
        self.client.call("session.answer", session_id=previous, turn="t_doc",
                         answer="17. Januar", document=str(source))
        self.client.call("session.end", session_id=previous)
        self.pv_w = 1600
        self.answer = "79 EUR"
        question = "Wie hoch ist der Betrag auf derselben Rechnung?"
        result = self.client.call("session.ask", question=question, session_id=previous)
        self.assertEqual(result["receipt"]["answer"], "79 EUR")
        self.assertTrue(result["receipt"]["document_context"])
        self.assertIn("Amount: 79 EUR", self.requests[-1]["messages"][-1]["content"])
        second = result["receipt"]["session_id"]
        self.assertEqual(self.client.call("session.history", session_id=second)
                         ["turns"][-1]["document"], str(source))
        saved = {session.id: session for session in self.service.store.load()}
        self.assertEqual(saved[second].conversation.context_session, previous)
        self.assertEqual(saved[second].turns[-1]["document"], str(source))
        source.unlink()
        result = self.client.call("session.ask", question=question, session_id=second)
        self.assertEqual(result["exit_code"], 1)
        self.assertEqual(len(self.requests), 1)

    def test_document_location_survives_restart_and_a_changed_file_stops_before_inference(self):
        path = self.root / "Test Invoice.csv"
        path.write_text("Feld;Wert\nRechnungsdatum;04.12.2026\nLieferdatum;08.12.2026\n"
                        "Fällig am;18.12.2026\nRechnungsbetrag;219,45 EUR\n", encoding="utf-8")
        evidence = extract(str(path))
        previous = self.client.call("session.create", kind="text")["id"]
        self.client.call("session.start", session_id=previous)
        self.client.call("session.transcript", session_id=previous, turn="invoice",
                         transcript=f'Lies "{path}" und nenne das Fälligkeitsdatum.')
        self.client.call("session.answer", session_id=previous, turn="invoice",
                         answer="18.12.2026 [D4]", document=str(path), document_version=evidence["version"])
        self.client.call("session.end", session_id=previous)
        self.server.shutdown()
        self.server.server_close()
        self.service.shutdown()
        self.socket.unlink(missing_ok=True)
        self._start_session_service()
        self.pv_w = 1600
        self.answer = "219,45 EUR [D5]"
        question = "Wie hoch ist der Betrag auf derselben Rechnung?"
        reply = self.client.call("session.ask", question=question, session_id=previous)
        self.assertEqual(reply["exit_code"], 0, reply)
        receipt = reply["receipt"]
        self.assertEqual(receipt["document_sources"], [
            {"id": "D5", "file": path.name, "location": "Row 5"},
        ])
        self.assertIn("[D5] Row 5\nRechnungsbetrag | 219,45 EUR", self.requests[-1]["messages"][-1]["content"])
        self.assertNotIn("tools", self.requests[-1])
        path.write_text(path.read_text().replace("219,45", "319,45"), encoding="utf-8")
        rejected = self.client.call("session.ask", question=question, session_id=receipt["session_id"])
        self.assertEqual(rejected["exit_code"], 1, rejected)
        self.assertEqual(rejected["receipt"]["error_type"], "document_changed")
        self.assertEqual(len(self.requests), 1)

    def test_ask_carries_confirmed_voice_context_across_models_and_excludes_other_sessions(self):
        self.pv_w = 1600
        voice = self.client.call("session.create", kind="voice")["id"]
        self.client.call("session.transcript", session_id=voice, turn="pickup", transcript="Unser Abholcode?")
        self.client.call("session.answer", session_id=voice, turn="pickup", answer="KUPFER-72")
        self.client.call("session.transcript", session_id=voice, turn="unfinished", transcript="UNANSWERED")
        unrelated = self.client.call("session.create", kind="text")["id"]
        self.client.call("session.transcript", session_id=unrelated, turn="other", transcript="A separate chat")
        self.client.call("session.answer", session_id=unrelated, turn="other", answer="OTHER-91")
        first = self.client.call("session.ask", question="Und wann?", session_id=voice)
        self.assertEqual(first["exit_code"], 0, first)
        first_prompt = self.requests[-1]["messages"][-1]["content"]
        self.assertIn("KUPFER-72", first_prompt)
        self.assertNotIn("UNANSWERED", first_prompt)
        self.assertNotIn("OTHER-91", first_prompt)

        second = self.client.call("session.ask", question="Analysiere unseren Abholplan.",
                                  session_id=first["receipt"]["session_id"])
        self.assertEqual(second["exit_code"], 0, second)
        self.assertNotEqual(first["receipt"]["served_model"], second["receipt"]["served_model"])
        context = self.client.call("session.context", session_id=second["receipt"]["session_id"])
        self.assertEqual([row["user"] for row in context["turns"]],
                         ["Unser Abholcode?", "Und wann?", "Analysiere unseren Abholplan."])
        voice_next = self.client.call("session.create", kind="voice",
                                      context_session=second["receipt"]["session_id"])["id"]
        inherited = self.client.call("session.context", session_id=voice_next, inherited_only=True)
        self.assertEqual(inherited, context)

    def test_solar_operator_finds_one_result_by_the_original_task_number_after_restart(self):
        task = self.client.call("task.create", prompt="Auf dem Abholzettel steht Freitag, 09:30. Wann ist die Abholung?")
        command = [sys.executable, "-m", "harness.scheduler", "--runner", "chat", "--no-memory"]
        with subprocess.Popen(command, cwd=ROOT, stdout=subprocess.PIPE, stderr=subprocess.STDOUT) as scheduler:
            try:
                deadline = time.monotonic() + 8
                while True:
                    queued = self.client.call("task.get", id=task["id"])
                    if queued["scheduler"]["state"] == "waiting_for_power":
                        break
                    self.assertIsNone(scheduler.poll(), "scheduler exited before its power check")
                    self.assertLess(time.monotonic(), deadline, queued)
                    time.sleep(0.02)
                self.assertEqual(queued["state"], "pending")
                self.assertEqual(self.requests, [])
            finally:
                scheduler.terminate()
                try:
                    scheduler.communicate(timeout=5)
                except subprocess.TimeoutExpired:
                    scheduler.kill()
                    scheduler.communicate()
                    self.fail("scheduler did not stop after SIGTERM")

        self.pv_w = 1600
        for _ in range(2):
            completed = subprocess.run([*command, "--once"], cwd=ROOT,
                                       capture_output=True, text=True, timeout=8)
            self.assertEqual(completed.returncode, 0, completed.stdout + completed.stderr)
        queue = self.client.call("task.list")
        self.assertEqual(queue["pending"], [])
        self.assertEqual([row["id"] for row in queue["finished"]], [task["id"]])
        read = subprocess.check_output([sys.executable, str(ROOT / "bin/fluxibri.py"),
                                        "tasks", task["id"], "--json"], cwd=self.root, timeout=5)
        self.assertEqual(json.loads(read)["answer"], self.answer)
        self.assertEqual(len(self.requests), 1)

    def test_hands_free_user_keeps_the_answer_when_a_cloud_ends_voice(self):
        self.pv_w = 1600
        session_id = self.client.call("session.create", kind="voice")["id"]
        active = self.client.call("session.start", session_id=session_id)
        self.assertEqual(active["lifecycle"], "active", active)
        self.assertTrue(active["lease_id"])
        question = "Wann soll ich die Kiste abholen?"
        self.client.call("session.transcript", session_id=session_id, turn="pickup", transcript=question)
        self.client.call("session.answer", session_id=session_id, turn="pickup", answer=self.answer)
        self.pv_w = 180
        stopped = self.client.call("session.renew", session_id=session_id)
        self.assertEqual(stopped["failure"]["code"], "power_revoked")
        self.assertEqual(stopped["lifecycle"], "failed")
        self.assertFalse(self.gate.get("/channels")[1]["voice_busy"])
        turns = self.client.call("session.history", session_id=session_id)["turns"]
        self.assertEqual([(turn["user"], turn["assistant"]) for turn in turns], [(question, self.answer)])
        self.pv_w = 1600
        resumed = self.client.call("session.start", session_id=session_id)
        self.assertEqual(resumed["lifecycle"], "active", resumed)
        self.assertTrue(resumed["lease_id"])
        self.assertNotEqual(resumed["lease_id"], active["lease_id"])
        self.client.call("session.end", session_id=session_id)
        self.assertFalse(self.gate.get("/channels")[1]["voice_busy"])

    def test_integrator_can_retry_an_exporter_outage_with_the_documented_delay(self):
        self.pv_w = 1600
        self.assertTrue(self.gate.get("/power")[1]["decision"]["allowed"])
        request = {"model": "text:fixture", "messages": [{"role": "user", "content": "When can I pick it up?"}]}
        self.exporter_connected = False
        deadline = time.monotonic() + 3
        while True:
            _, power = self.gate.get("/power")
            if power["decision"]["reason"] == "stale power signal":
                break
            self.assertLess(time.monotonic(), deadline, power)
            time.sleep(0.02)
        for job_class, retry in (("interactive", "199"), ("background", "1800")):
            with self.subTest(job_class=job_class):
                status, headers, body = self.gate.post(request, {"X-Job-Class": job_class})
                self.assertEqual(status, 503, body)
                self.assertEqual(headers["Retry-After"], retry)
                self.assertEqual(self.requests, [])
        self.exporter_connected = True
        status, headers, body = self.gate.post(request, {"X-Job-Class": "interactive"})
        self.assertEqual(status, 200, body)
        self.assertEqual(headers["X-Power-Model"], "text:fixture")
        self.assertEqual(body["choices"][0]["message"]["content"], self.answer)
        self.assertEqual(len(self.requests), 1)
