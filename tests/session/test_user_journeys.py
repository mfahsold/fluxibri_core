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

from fluxibri.api import ControlClient, ControlServer
from fluxibri.config import default_config
from fluxibri.service import SessionService
from powergate.test_server import Gate, Stub
from test_session import FakeRuntime


ROOT = Path(__file__).resolve().parents[2]


class UserJourneysTest(unittest.TestCase):
    def setUp(self):
        directory = tempfile.TemporaryDirectory(prefix="fluxibri-journey-", dir="/tmp")
        self.addCleanup(directory.cleanup)
        self.root = Path(directory.name)
        self.socket = self.root / "session.sock"
        self.config_path = self.root / "config.json"
        self.tasks = self.root / "tasks"
        self.requests = []
        self.pv_w = 0
        self.exporter_connected = True
        self.answer = "Freitag um 09:30 Uhr."

        # Child processes inherit only the test's explicit routes and data paths.
        environment = {
            "PATH": os.defpath,
            "no_proxy": "127.0.0.1",
            "FLUXIBRI_CONFIG": str(self.config_path),
            "FLUXIBRI_ASK_RUNNER": "chat",
            "FLUXIBRI_TASKS_DIR": str(self.tasks),
            "FLUXIBRI_MEMORY": str(self.root / "memory"),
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
                if self.path != "/energy":
                    return self.send_error(404)
                if not scenario.exporter_connected:
                    return self.send_error(503)
                self.respond({"pv_w": scenario.pv_w, "load_w": 150, "battery_soc": 28,
                              "battery_charge_w": 0})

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
            "MODEL_SMALL": "text:fixture", "MODEL_LARGE": "text:fixture", "VOICE_ALIAS": "voice:chain",
        })
        self.addCleanup(self.gate.close)
        config = default_config()
        config["runtime"].update(gate_url=self.gate.url,
                                 chat_url=self.gate.url + "/v1/chat/completions")
        self.config_path.write_text(json.dumps(config), encoding="utf-8")
        self.service = SessionService(ROOT, config_path=self.config_path, runtime_dir=self.root / "run",
                                      runtime_factory=FakeRuntime)
        self.addCleanup(self.service.shutdown)
        server = ControlServer(self.socket, self.service)
        thread = threading.Thread(target=server.serve_forever, kwargs={"poll_interval": 0.02}, daemon=True)
        thread.start()
        self.addCleanup(thread.join, 2)
        self.addCleanup(server.server_close)
        self.addCleanup(server.shutdown)
        self.client = ControlClient(self.socket, timeout=10)

    def test_household_member_replies_to_weather_clarification_in_the_same_question(self):
        self.pv_w = 1600
        question = "Wie wird das Wetter morgen?"
        first = self.client.call("session.ask", question=question)
        self.assertEqual(first["exit_code"], 0, first)
        self.assertEqual(first["receipt"]["clarification"]["field"], "Ort")
        self.assertEqual(self.requests, [])

        self.answer = "Für Bonn ist Regen vorhergesagt."
        second = self.client.call("session.ask", question=question, clarification_reply="Bonn")
        self.assertEqual(second["exit_code"], 0, second)
        receipt = second["receipt"]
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
