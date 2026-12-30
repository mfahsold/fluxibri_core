"""Receipt queue acceptance through the scheduler's normal entry point."""

from contextlib import redirect_stdout
from http.server import BaseHTTPRequestHandler
import io
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import threading
import time
from types import SimpleNamespace
import unittest
from unittest.mock import patch
from urllib.error import HTTPError

_REPO_ROOT = Path(__file__).resolve().parents[1]
if str(_REPO_ROOT) not in sys.path:
    sys.path.insert(0, str(_REPO_ROOT))

from fluxibri.api import ControlClient, ControlServer  # noqa: E402
from fluxibri.config import repo_root  # noqa: E402
from fluxibri.receipt_work import (Receipt, ReceiptError, accept_receipt, new_checkpoint,  # noqa: E402
                                   release_attempt, start_attempt)
from fluxibri.tasks import create_receipt_task, receipt_checkpoint, task_snapshot  # noqa: E402
from fluxibri.tui import _tasks_menu  # noqa: E402
from harness.pi_tool_bridge import make_socket_dir  # noqa: E402
from harness.scheduler import run_cycle  # noqa: E402
from tests.gate_fixture import Gate, Plant, STATE, Stub  # noqa: E402


def invoice(issuer, identifier, amount="52,10", due="05.01.2027", note=""):
    return f"{issuer}\nInvoice {identifier}\nTotal: {amount} EUR\nDue: {due}\n{note}"


def response(issuer, identifier, amount="52,10", cents=5210, due="05.01.2027", iso="2027-01-05"):
    return {"issuer": issuer, "receipt_id": identifier, "amount_cents": cents, "currency": "EUR",
            "due": iso, "evidence": {"issuer": issuer, "receipt_id": f"Invoice {identifier}",
                                    "amount_cents": f"Total: {amount} EUR", "currency": "EUR",
                                    "due": f"Due: {due}"}}


class SolarGate:
    job_class = "background"

    def __init__(self, *answers, allowed=True):
        self.allowed = allowed
        self.answers = iter(answers)
        self.calls = []

    def power(self):
        return {"decision": {"allowed": self.allowed, "tier": "large", "retry_after_s": 199}}

    def chat(self, prompt, headers, model):
        self.calls.append((prompt, headers))
        answer = next(self.answers)
        if isinstance(answer, BaseException):
            raise answer
        return {"answer": json.dumps(answer), "model": "fixture-text", "finish_reason": "stop"}


class ReceiptQueueTest(unittest.TestCase):
    def setUp(self):
        workspace = tempfile.TemporaryDirectory()
        self.addCleanup(workspace.cleanup)
        self.root = Path(workspace.name)
        self.tasks = self.root / "tasks"
        self.first = self.root / "Household receipt.txt"
        self.second = self.root / "Kitchen receipt.txt"
        self.first.write_text(invoice("North", "N-81"), encoding="utf-8")
        self.second.write_text(invoice("South", "S-20", "9,99", "02.01.2027"), encoding="utf-8")
        self.north = response("North", "N-81")
        self.south = response("South", "S-20", "9,99", 999, "02.01.2027", "2027-01-02")
        self.sleeps = []

    def submit(self):
        return create_receipt_task([str(self.first), str(self.second)], tasks_dir=self.tasks)

    def cycle(self, gate, **options):
        return run_cycle(gate, self.tasks, lambda _: None, sleep=self.sleeps.append, **options)

    def test_cloud_and_restart_resume_the_same_job_from_the_snapshot(self):
        job = self.submit()
        initial = SolarGate(self.north)
        self.cycle(initial)
        pending = task_snapshot(self.tasks, job.stem)
        self.assertEqual(pending["progress"], {"accepted": 1, "total": 2})
        self.assertNotIn("sources", pending)
        self.assertNotIn("North", str(pending))
        self.assertEqual(initial.calls[0][1], {"X-Job-Class": "background", "X-Required-Tier": "large"})
        self.first.unlink()
        self.second.write_text("Edited after submission.", encoding="utf-8")
        cloud = SolarGate(allowed=False)
        self.cycle(cloud)
        self.assertEqual(cloud.calls, [])
        self.assertEqual(self.sleeps, [199])
        restarted = SolarGate(self.south)
        self.cycle(restarted)
        self.assertEqual(len(restarted.calls), 1)
        self.assertIn("Invoice S-20", restarted.calls[0][0])
        self.assertNotIn("Invoice N-81", restarted.calls[0][0])
        self.assertNotIn("Edited after", restarted.calls[0][0])
        finished = task_snapshot(self.tasks, job.stem)
        self.assertEqual(finished["state"], "finished")
        self.assertEqual(finished["comparison"],
                         {"currency": "EUR", "total_cents": 6209, "first_due": "2027-01-02",
                          "first_receipts": ["S-20"]})
        self.assertIn("62.09 EUR", finished["answer"])
        self.assertEqual(len(list((self.tasks / "results").iterdir())), 1)
        self.cycle(restarted)
        self.assertEqual(len(restarted.calls), 1)

    def test_attempt_interrupted_and_superseded_after_restart(self):
        job = self.submit()
        self.cycle(SolarGate(self.north))
        with self.assertRaises(KeyboardInterrupt):
            self.cycle(SolarGate(KeyboardInterrupt()))
        path = receipt_checkpoint(self.tasks, job.stem)
        interrupted = json.loads(path.read_text())
        self.assertEqual(interrupted["stages"][1], {"state": "active", "attempt": 1})
        retry = SolarGate(self.south)
        self.cycle(retry)
        finished = json.loads(path.read_text())
        self.assertEqual(finished["stages"][0], interrupted["stages"][0])
        self.assertEqual(finished["stages"][1]["attempt"], 2)
        self.assertIs(accept_receipt(finished, 1, 1, finished["version"], self.north), finished)
        self.assertIs(release_attempt(finished, 1, 1, finished["version"]), finished)
        self.assertEqual(len(retry.calls), 1)

    def test_cloud_during_dispatch_releases_only_that_attempt(self):
        job = self.submit()
        cloud = HTTPError("http://127.0.0.1", 503, "cloud", {"Retry-After": "199"}, None)
        self.cycle(SolarGate(self.north))
        self.cycle(SolarGate(cloud))
        work = json.loads(receipt_checkpoint(self.tasks, job.stem).read_text())
        self.assertEqual([row["state"] for row in work["stages"]], ["accepted", "pending"])
        self.assertEqual(self.sleeps, [199])
        self.cycle(SolarGate(self.south))
        self.assertEqual(task_snapshot(self.tasks, job.stem)["state"], "finished")

    def test_restart_recovers_a_published_result_without_another_request(self):
        job = self.submit()
        self.cycle(SolarGate(self.north))
        with patch.object(Path, "replace", side_effect=OSError("interrupted archive move")):
            self.cycle(SolarGate(self.south))
        self.assertTrue(job.exists())
        self.assertEqual(task_snapshot(self.tasks, job.stem)["state"], "finished")
        resumed = SolarGate(allowed=False)
        self.cycle(resumed)
        self.assertFalse(job.exists())
        self.assertTrue((self.tasks / "done" / job.name).exists())
        self.assertEqual(len(list((self.tasks / "results").iterdir())), 1)
        self.assertEqual(resumed.calls, [])

    def test_completed_checkpoints_publish_without_another_power_preview(self):
        job = self.submit()
        self.cycle(SolarGate(self.north))
        with patch("harness.scheduler._publish_task", side_effect=OSError("interrupted publication")):
            self.cycle(SolarGate(self.south))
        self.assertEqual(task_snapshot(self.tasks, job.stem)["progress"]["accepted"], 2)
        offline = SolarGate()
        with patch.object(offline, "power", side_effect=AssertionError("unnecessary power preview")):
            self.cycle(offline)
        self.assertEqual(task_snapshot(self.tasks, job.stem)["state"], "finished")
        self.assertEqual(offline.calls, [])

    def test_duplicate_and_conflicting_records_do_not_publish_a_total(self):
        self.second.write_text(self.first.read_text(), encoding="utf-8")
        with self.assertRaisesRegex(ReceiptError, "same receipt text"):
            self.submit()
        for alternate, diagnostic in (("52,10", "same receipt"), ("62,10", "disagree")):
            self.second.write_text(invoice("NORTH", "N-81", alternate, note="Copy"), encoding="utf-8")
            job = self.submit()
            self.cycle(SolarGate(self.north))
            cents = 5210 if alternate == "52,10" else 6210
            self.cycle(SolarGate(response("NORTH", "N-81", alternate, cents)))
            result = task_snapshot(self.tasks, job.stem)
            self.assertEqual(result["state"], "needs_review")
            self.assertIn(diagnostic, result["answer"])
            self.assertNotIn("comparison", result)

    def test_edited_snapshot_cannot_use_an_old_accepted_receipt(self):
        job = self.submit()
        self.cycle(SolarGate(self.north))
        record = json.loads(job.read_text())
        record["sources"][0]["text"] += "Unauthorized edit."
        job.write_text(json.dumps(record))
        gate = SolarGate()
        self.cycle(gate)
        self.assertEqual(gate.calls, [])
        self.assertEqual(task_snapshot(self.tasks, job.stem)["state"], "needs_review")

    def test_parser_rejects_duplicate_fields_and_fabricated_amounts(self):
        source = {"text": self.first.read_text()}
        dup = json.dumps(self.north).replace('"amount_cents": 5210', '"amount_cents": 1, "amount_cents": 5210')
        with self.assertRaises(ReceiptError):
            Receipt.parse(dup, source)
        with self.assertRaises(ReceiptError):
            Receipt.parse(json.dumps({**self.north, "amount_cents": 5211}), source)

    def test_parser_separates_amount_due_from_credit_and_due_date_from_issue_date(self):
        wrong_date = {**self.north, "due": "2027-01-03",
                      "evidence": {**self.north["evidence"], "due": "Invoice date: 03.01.2027"}}
        negative = {**self.north, "evidence": {**self.north["evidence"], "amount_cents": "- 52,10 EUR"}}
        subtotal = {**response("North", "N-81", "40,00", 4000),
                    "evidence": {**self.north["evidence"], "amount_cents": "Subtotal: 40,00 EUR"}}
        partial_amount = response("North", "N-81", "234,56", 23456)
        partial_amount["evidence"]["amount_cents"] = "234,56 EUR"
        for document, payload in (
                (invoice("North", "N-81", "- 52,10"), negative),
                (invoice("North", "N-81", note="Credit note"), self.north),
                (invoice("North", "N-81", note="Invoice date: 03.01.2027"), wrong_date),
                (invoice("North", "N-81", note="Due date: 31.01.2027"), self.north),
                (invoice("North", "N-81", "1 234,56"), partial_amount),
                (invoice("North", "N-81", note="Subtotal: 40,00 EUR"), subtotal)):
            with self.subTest(document=document), self.assertRaises(ReceiptError):
                Receipt.parse(json.dumps(payload), {"text": document})

    def test_checkpoint_ids_are_reserved_even_after_queue_files_are_removed(self):
        first = self.submit()
        self.cycle(SolarGate(self.north))
        first.unlink()
        second = self.submit()
        self.assertNotEqual(second.stem, first.stem)

    def test_a_late_response_cannot_settle_an_active_retry(self):
        checkpoint = start_attempt(start_attempt(new_checkpoint("one"), 0), 0)
        self.assertIs(accept_receipt(checkpoint, 0, 1, "one", self.north), checkpoint)
        self.assertIs(release_attempt(checkpoint, 0, 1, "one"), checkpoint)
        self.assertIs(accept_receipt(checkpoint, 0, 2, "other", self.north), checkpoint)
        self.assertEqual(accept_receipt(checkpoint, 0, 2, "one", self.north)["stages"][0]["state"],
                         "accepted")

    def test_native_socket_cli_and_terminal_menu_share_the_queue(self):
        service = SimpleNamespace(tasks_dir=self.tasks, model3d_enabled=False)
        sock_dir = make_socket_dir("flx-rq-")
        self.addCleanup(shutil.rmtree, sock_dir, True)
        sock_path = sock_dir / "control.sock"
        with ControlServer(sock_path, service) as server:
            worker = threading.Thread(target=server.serve_forever, kwargs={"poll_interval": .01},
                                      daemon=True)
            worker.start()
            try:
                client = ControlClient(sock_path)
                queued = client.call("task.create", kind="receipts",
                                     paths=[str(self.first), str(self.second)])
                task_id = queued["id"]
                env = {**os.environ, "FLUXIBRI_TASKS_DIR": str(self.tasks)}
                cli = subprocess.check_output(
                    [sys.executable, str(repo_root() / "bin" / "fluxibri.py"), "tasks", task_id, "--json"],
                    env=env, text=True, timeout=10,
                )
                self.assertEqual(json.loads(cli), client.call("task.get", id=task_id))
                self.cycle(SolarGate(self.north))
                output = io.StringIO()
                with patch("builtins.input", side_effect=[task_id, ""]), redirect_stdout(output):
                    _tasks_menu(self.tasks)
                self.assertIn("1 of 2 receipts checked", output.getvalue())
                self.assertEqual(client.call("task.list")["pending"][0]["progress"]["accepted"], 1)
                subprocess.check_output(
                    [sys.executable, str(repo_root() / "bin" / "fluxibri.py"), "task",
                     "--receipts", self.first.name, self.second.name],
                    cwd=self.root, env=env, text=True, timeout=10,
                )
                self.assertEqual(len(client.call("task.list")["pending"]), 2)
            finally:
                server.shutdown()
                worker.join(timeout=3)

    def test_isolated_http_gate_resumes_after_two_scheduler_process_exits(self):
        hits = []
        replies = [self.north, self.south]

        class Worker(BaseHTTPRequestHandler):
            def log_message(self, *_):
                pass

            def do_POST(self):
                request = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
                hits.append(request["messages"][0]["content"])
                blob = json.dumps({"choices": [{"finish_reason": "stop",
                    "message": {"content": json.dumps(replies[len(hits) - 1])}}]}).encode()
                self.send_response(200)
                self.send_header("Content-Length", str(len(blob)))
                self.end_headers()
                self.wfile.write(blob)

        def once(gate):
            time.sleep(.35)  # expire the isolated gate's 300 ms plant snapshot
            return subprocess.check_output(
                [sys.executable, str(repo_root() / "harness" / "scheduler.py"),
                 "--once", "--no-memory", "--runner", "chat", "--tasks", str(self.tasks),
                 "--url", gate.url],
                env={**os.environ, "FLUXIBRI_MODEL3D_ONLY": "0"}, text=True, timeout=8,
            )

        job = self.submit()
        sunny = {"pv_w": 1500, "load_w": 100, "battery_soc": 55}
        with patch.dict(STATE, {"snapshot": sunny, "status": 200}):
            plant, worker = Stub(Plant), Stub(Worker)
            self.addCleanup(plant.close)
            self.addCleanup(worker.close)
            gate = Gate(plant.url, worker.url, extra_env={"POWERGATE_MODE": "on"})
            self.addCleanup(gate.close)
            once(gate)
            self.assertEqual(task_snapshot(self.tasks, job.stem)["progress"]["accepted"], 1)
            STATE["snapshot"] = {**sunny, "pv_w": 100}
            self.assertIn("refused", once(gate))
            self.assertEqual(len(hits), 1)
            STATE["snapshot"] = sunny
            once(gate)
            self.assertEqual(len(hits), 2)
            self.assertIn("Invoice S-20", hits[1])
            self.assertEqual(task_snapshot(self.tasks, job.stem)["comparison"]["total_cents"], 6209)
