from concurrent.futures import ThreadPoolExecutor
import json
import os
from pathlib import Path
import socket
import tempfile
import threading
import unittest
from unittest.mock import patch

from fluxibri.api import ApiError, ControlClient, ControlServer
from fluxibri.config import default_config
from fluxibri.service import SessionService


class TextRuntimeTests(unittest.TestCase):
    def setUp(self):
        directory = tempfile.TemporaryDirectory(prefix="fluxibri-text-test-")
        self.addCleanup(directory.cleanup)
        self.root = Path(directory.name)
        self.socket = self.root / "session.sock"
        self.service = SessionService(self.root, config=default_config(),
                                      runtime_dir=self.root / "run")
        self.addCleanup(self.service.shutdown)
        self.server = ControlServer(self.socket, self.service)
        self.addCleanup(self.server.server_close)
        server = threading.Thread(target=self.server.serve_forever,
                                  kwargs={"poll_interval": 0.01}, daemon=True)
        server.start()
        self.addCleanup(self.server.shutdown)
        self.script = self.root / "harness" / "ask.py"
        self.script.parent.mkdir()

    def test_network_settings_can_be_saved_without_powergate_or_tailscale(self):
        config_path = self.root / "network.json"
        with patch.dict(os.environ, {"FLUXIBRI_NETWORK_CONFIG": str(config_path)}):
            client = ControlClient(self.socket)
            self.assertEqual(client.call("network.settings"), {"mode": "lan", "hosts": {}})
            saved = client.call("network.save", mode="tailscale", hosts={"pi.local": "100.80.32.11"})
            self.assertEqual(client.call("network.settings"), saved)
            with self.assertRaises(ApiError) as error:
                client.call("network.save", mode="tailscale", hosts={"pi.local": "8.8.8.8"})
            self.assertEqual(error.exception.code, "network_error")
            self.assertEqual(client.call("network.settings"), saved)

    def test_api_passes_question_privately_and_returns_the_receipt(self):
        self.script.write_text(
            "import json, os, sys\n"
            "from pathlib import Path\n"
            "args = sys.argv\n"
            "assert '--record-conversation' in args and '--question-stdin' in args\n"
            "assert os.environ['FLUXIBRI_SESSION_SOCKET'].endswith('/session.sock')\n"
            "question = sys.stdin.read()\n"
            "assert question not in args\n"
            "Path(args[args.index('--result-receipt') + 1]).write_text("
            "json.dumps({'answer': question}))\n"
            "print(question)\n", encoding="utf-8")
        response = ControlClient(self.socket).call("session.ask", question="Question for the house")
        self.assertEqual(response, {"exit_code": 0, "output": "Question for the house",
                                    "receipt": {"answer": "Question for the house"}})

    def test_control_client_waits_for_the_final_reply_in_both_ask_modes(self):
        client = ControlClient(self.socket)
        for method in ("session.ask", "session.ask_memory"):
            with self.subTest(method=method):
                def answer(question, gate, *, progress, **options):
                    progress("Reading")
                    if question == "Fail":
                        raise ApiError("test_refusal", "Request refused")
                    return {"receipt": {"answer": "Acknowledged"}}

                with patch.object(self.service.text_runtime, "ask", side_effect=answer):
                    self.assertEqual(client.call(method, question="Read", progress=True),
                                     {"receipt": {"answer": "Acknowledged"}})
                    with self.assertRaises(ApiError) as error:
                        client.call(method, question="Fail", progress=True)
                    self.assertEqual(error.exception.code, "test_refusal")

    def test_api_streams_progress_and_stops_ask_on_disconnect(self):
        self.script.write_text(
            "import os, sys, time\n"
            "sys.stdin.read()\n"
            "print(os.getpid(), flush=True)\n"
            "time.sleep(30)\n", encoding="utf-8")
        request = {"id": 2, "method": "session.ask",
                   "params": {"question": "Synthetic question", "progress": True}}
        finished = threading.Event()
        with patch("fluxibri.api.log") as log:
            log.debug.side_effect = lambda *_: finished.set()
            with socket.socket(socket.AF_UNIX, socket.SOCK_STREAM) as client:
                client.settimeout(4)
                client.connect(str(self.socket))
                client.sendall(json.dumps(request).encode("utf-8") + b"\n")
                with client.makefile("rb") as stream:
                    event = json.loads(stream.readline())
                    self.assertEqual(event["id"], 2)
                    self.assertEqual(event["event"], "ask.output")
                    pid = int(event["text"])
            self.assertTrue(finished.wait(4), "Ask did not settle after the client disconnected")
            log.debug.assert_called_once_with("Ask client disconnected")
            log.exception.assert_not_called()
        with self.assertRaises(ProcessLookupError):
            os.kill(pid, 0)

    def test_successful_process_with_missing_or_invalid_receipt_is_reported_as_failed(self):
        for contents in (None, "broken JSON", "[]"):
            with self.subTest(contents=contents):
                self.script.write_text(
                    "import sys\nfrom pathlib import Path\n"
                    "sys.stdin.read()\n"
                    "print('Usable answer')\n"
                    "contents = " + repr(contents) + "\n"
                    "if contents is not None:\n"
                    "    Path(sys.argv[sys.argv.index('--result-receipt') + 1]).write_text(contents)\n",
                    encoding="utf-8")
                result = ControlClient(self.socket).call("session.ask", question="Synthetic")
                self.assertEqual(result["exit_code"], 1)
                self.assertEqual(result["output"], "Usable answer")
                self.assertEqual(result["receipt"]["error_type"], "result_receipt_unavailable")

    def test_api_passes_work_id_to_the_existing_resume_command(self):
        self.script.write_text(
            "import sys\n"
            "assert '--question-stdin' not in sys.argv\n"
            "print(sys.argv[sys.argv.index('--resume') + 1])\n", encoding="utf-8")
        client = ControlClient(self.socket)
        work_id = "s_123456789abc/t_123"
        result = client.call("session.ask", resume=work_id)
        self.assertEqual(result["output"], work_id)

    def test_concurrent_queue_submissions_preserve_all_tasks_and_one_status_per_id(self):
        def enqueue(index):
            return ControlClient(self.socket).call("task.create", prompt="Queue job %d" % index)["id"]

        with ThreadPoolExecutor(max_workers=8) as executor:
            ids = list(executor.map(enqueue, range(16)))
        self.assertEqual(len(set(ids)), 16)
        client = ControlClient(self.socket)
        results = self.service.tasks_dir / "results"
        results.mkdir()
        (results / (ids[0] + ".json")).write_text(json.dumps({"answer": "Ready"}), encoding="utf-8")
        queue = client.call("task.list")
        self.assertEqual(len(queue["pending"]), 15)
        self.assertEqual(queue["finished"][0]["id"], ids[0])
        self.assertEqual(client.call("task.get", id=ids[0])["answer"], "Ready")

    def test_notes_are_read_only_by_confirmed_conversation_receipt(self):
        from fluxibri.api import ApiError

        client = ControlClient(self.socket)
        session = client.call("session.create", kind="text")["id"]
        client.call("session.start", session_id=session)
        prompt = "Schreibe einen Bericht in eine Notiz."
        client.call("session.transcript", session_id=session, turn="t1", transcript=prompt)
        item = client.call("session.work_checkpoint", session_id=session, turn="t1",
                           checkpoint={"origin_turn": "t1", "request": prompt, "steps": ["note_write"]})["work"]
        client.call("session.work_checkpoint", session_id=session, turn="t1",
                    checkpoint={**item, "note": "confirmed.md"})
        self.assertEqual(client.call("session.recent")["sessions"][0]["title"], prompt)
        with patch.dict(os.environ, {"NOTES_DIR": str(self.root)}):
            (self.root / "confirmed.md").write_text("Saved answer", encoding="utf-8")
            (self.root / "hidden.md").write_text("Hidden answer", encoding="utf-8")
            note = client.call("session.note", session_id=session, file="confirmed.md")
            self.assertEqual(note["text"], "Saved answer")
            with self.assertRaises(ApiError):
                client.call("session.note", session_id=session, file="hidden.md")
            (self.root / "confirmed.md").unlink()
            (self.root / "confirmed.md").symlink_to(self.root / "hidden.md")
            with self.assertRaises(ApiError):
                client.call("session.note", session_id=session, file="confirmed.md")
