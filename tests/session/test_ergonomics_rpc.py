"""Tests for Ask stop/cancel, conversation/task deletion, and EdgeEver sessiond RPCs."""

from __future__ import annotations

from concurrent.futures import ThreadPoolExecutor
import fcntl
import io
import json
import os
from pathlib import Path
from types import SimpleNamespace
import tempfile
import threading
import time
import unittest
from unittest.mock import patch

from fluxibri import edgeever_bridge
from fluxibri.api import ApiError, ControlClient, ControlHandler, ControlServer
from fluxibri.config import default_config
from fluxibri.service import SessionActiveError, SessionService
from fluxibri.tasks import (
    RECEIPT_CHECKPOINT_DIR,
    SCHEDULER_LOCK,
    SCHEDULER_STATE,
    TaskActiveError,
    create_task,
    delete_task,
    write_queue_json,
)


def _pid_alive(pid: int) -> bool:
    try:
        os.kill(pid, 0)
        return True
    except ProcessLookupError:
        return False
    except PermissionError:
        return True


class AskCancelRuntimeTests(unittest.TestCase):
    def setUp(self):
        self._tmp = tempfile.TemporaryDirectory(dir="/tmp", prefix="fx-cancel-")
        self.root = Path(self._tmp.name)
        self.script = self.root / "harness" / "ask.py"
        self.script.parent.mkdir(parents=True, exist_ok=True)
        self.service = SessionService(
            self.root,
            config=default_config(),
            runtime_dir=self.root / "run",
            state_dir=self.root / "state",
            power_required=False,
        )

    def tearDown(self):
        self.service.shutdown()
        self._tmp.cleanup()

    def test_cancel_terminates_process_group_without_orphans_and_is_idempotent(self):
        self.script.write_text(
            "import os, subprocess, sys, time\n"
            "sys.stdin.read()\n"
            "child = subprocess.Popen([sys.executable, '-c', 'import time; time.sleep(30)'])\n"
            "print(f'{os.getpid()},{child.pid}', flush=True)\n"
            "time.sleep(30)\n",
            encoding="utf-8",
        )
        pids_ready = threading.Event()
        pids: list[int] = []
        result_box: dict = {}

        def progress(chunk: str):
            text = chunk.strip()
            if "," in text and not pids:
                p1, p2 = text.splitlines()[0].split(",", 1)
                pids.extend([int(p1), int(p2)])
                pids_ready.set()

        def run_ask():
            result_box["res"] = self.service.text_runtime.ask(
                "Long question",
                "http://127.0.0.1:8091",
                progress=progress,
                disconnected=lambda: False,
                request_id="req_abort_1",
            )

        worker = threading.Thread(target=run_ask, daemon=True)
        worker.start()
        self.assertTrue(pids_ready.wait(5.0), "Ask fixture did not print parent/child PIDs")

        first = self.service.cancel_ask(request_id="req_abort_1")
        self.assertEqual(first, {"ok": True, "cancelled": True})
        worker.join(timeout=5.0)
        self.assertFalse(worker.is_alive(), "Ask thread did not finish after cancel")

        res = result_box["res"]
        self.assertEqual(res["exit_code"], 130)
        self.assertTrue(res["cancelled"])
        self.assertEqual(res["receipt"]["error_type"], "cancelled")

        # Neither parent ask.py nor grandchild process may survive as an orphan.
        deadline = time.monotonic() + 2.0
        while time.monotonic() < deadline and any(_pid_alive(pid) for pid in pids):
            time.sleep(0.05)
        for pid in pids:
            self.assertFalse(_pid_alive(pid), f"Process {pid} survived ask cancel")

        # Second cancel is strictly idempotent.
        second = self.service.cancel_ask(request_id="req_abort_1")
        self.assertEqual(second, {"ok": True, "cancelled": False})

    def test_cancel_falls_back_to_sigkill_when_sigterm_ignored(self):
        self.script.write_text(
            "import os, signal, sys, time\n"
            "signal.signal(signal.SIGTERM, signal.SIG_IGN)\n"
            "sys.stdin.read()\n"
            "print(os.getpid(), flush=True)\n"
            "time.sleep(30)\n",
            encoding="utf-8",
        )
        started = threading.Event()
        pid_box: list[int] = []
        result_box: dict = {}

        def progress(chunk: str):
            text = chunk.strip()
            if text.isdigit() and not pid_box:
                pid_box.append(int(text))
                started.set()

        worker = threading.Thread(
            target=lambda: result_box.setdefault(
                "res",
                self.service.text_runtime.ask(
                    "Stubborn",
                    "http://127.0.0.1:8091",
                    progress=progress,
                    disconnected=lambda: False,
                    request_id="req_sigkill",
                ),
            ),
            daemon=True,
        )
        worker.start()
        self.assertTrue(started.wait(5.0))
        reply = self.service.text_runtime.cancel(request_id="req_sigkill", kill_timeout=0.3)
        self.assertEqual(reply, {"ok": True, "cancelled": True})
        worker.join(timeout=5.0)
        self.assertFalse(worker.is_alive())
        self.assertFalse(_pid_alive(pid_box[0]))
        self.assertTrue(result_box["res"]["cancelled"])

    def test_pre_cancel_race_aborts_before_spawning(self):
        self.script.write_text("raise SystemExit(99)\n", encoding="utf-8")
        early = self.service.cancel_ask(request_id="req_early_1")
        self.assertEqual(early, {"ok": True, "cancelled": False})
        res = self.service.text_runtime.ask(
            "Never spawns",
            "http://127.0.0.1:8091",
            progress=lambda _: None,
            disconnected=lambda: False,
            request_id="req_early_1",
        )
        self.assertTrue(res["cancelled"])
        self.assertEqual(res["exit_code"], 130)

    def test_cancel_is_scoped_by_request_id(self):
        self.script.write_text(
            "import os, sys, time\n"
            "sys.stdin.read()\n"
            "print(os.getpid(), flush=True)\n"
            "time.sleep(30)\n",
            encoding="utf-8",
        )
        ready_a = threading.Event()
        ready_b = threading.Event()
        box: dict = {}

        t_a = threading.Thread(
            target=lambda: box.setdefault(
                "a",
                self.service.text_runtime.ask(
                    "A",
                    "http://127.0.0.1:8091",
                    progress=lambda c: ready_a.set() if c.strip().isdigit() else None,
                    disconnected=lambda: False,
                    request_id="req_a",
                ),
            ),
            daemon=True,
        )
        t_b = threading.Thread(
            target=lambda: box.setdefault(
                "b",
                self.service.text_runtime.ask(
                    "B",
                    "http://127.0.0.1:8091",
                    progress=lambda c: ready_b.set() if c.strip().isdigit() else None,
                    disconnected=lambda: False,
                    request_id="req_b",
                ),
            ),
            daemon=True,
        )
        t_a.start()
        t_b.start()
        self.assertTrue(ready_a.wait(5.0))
        self.assertTrue(ready_b.wait(5.0))
        self.assertEqual(self.service.cancel_ask(request_id="req_a"), {"ok": True, "cancelled": True})
        t_a.join(timeout=5.0)
        self.assertFalse(t_a.is_alive())
        self.assertTrue(t_b.is_alive(), "Cancelling req_a must not kill unrelated req_b")
        self.assertEqual(self.service.cancel_ask(request_id="req_b"), {"ok": True, "cancelled": True})
        t_b.join(timeout=5.0)
        self.assertFalse(t_b.is_alive())


class ConversationAndTaskDeleteServiceTests(unittest.TestCase):
    def setUp(self):
        self._tmp = tempfile.TemporaryDirectory(dir="/tmp", prefix="fx-del-")
        self.root = Path(self._tmp.name)
        self.service = SessionService(
            self.root,
            config=default_config(),
            runtime_dir=self.root / "run",
            state_dir=self.root / "state",
            power_required=False,
        )
        self.service.tasks_dir = self.root / "tasks"

    def tearDown(self):
        self.service.shutdown()
        self._tmp.cleanup()

    def test_delete_conversation_removes_closed_record_atomically_and_is_idempotent(self):
        created = self.service.create_session(kind="text")
        sid = created["id"]
        self.service.start(sid)
        self.service.update_transcript(sid, "Hello solar", turn="t1")
        self.service.update_answer(sid, "Hi there", turn="t1")
        # Create an auxiliary session directory too.
        aux_dir = self.service.store.session_dir(sid)
        aux_dir.mkdir(parents=True, exist_ok=True)
        (aux_dir / "state.jsonl").write_text("{}\n", encoding="utf-8")

        # Refuses deletion while active (fail-closed).
        with self.assertRaises(SessionActiveError):
            self.service.delete_conversation(sid)
        self.assertTrue(self.service.store.record_path(sid).is_file())

        self.service.end(sid)
        deleted = self.service.delete_conversation(sid)
        self.assertEqual(deleted, {"ok": True, "deleted": True, "session_id": sid})
        self.assertFalse(self.service.store.record_path(sid).exists())
        self.assertFalse(aux_dir.exists())
        self.assertEqual(self.service.list_sessions(), [])

        # Repeat deletion is idempotent.
        again = self.service.delete_conversation(sid)
        self.assertEqual(again, {"ok": True, "deleted": False, "session_id": sid})

    def test_delete_conversation_refuses_active_child_context_and_active_ask(self):
        parent = self.service.create_session(kind="text")["id"]
        self.service.start(parent)
        self.service.end(parent)

        child = self.service.create_session(kind="text", context_session=parent)["id"]
        self.service.start(child)
        with self.assertRaises(SessionActiveError):
            self.service.delete_conversation(parent)
        self.service.end(child)

        # Simulate active Ask subprocess referencing parent.
        with patch.object(self.service.text_runtime, "is_session_active", return_value=True):
            with self.assertRaises(SessionActiveError):
                self.service.delete_conversation(parent)

        # Reject invalid IDs / traversal fail-closed.
        for bad in ("", "../s_0123456789ab", "s_123", "not-a-session"):
            with self.assertRaises(ValueError):
                self.service.delete_conversation(bad)

    def test_delete_task_queued_finished_idempotent_and_fail_closed(self):
        # Missing tasks_dir must not be created.
        missing_dir_res = self.service.delete_task("001")
        self.assertEqual(missing_dir_res, {"ok": True, "deleted": False, "id": "001", "removed": []})
        self.assertFalse(self.service.tasks_dir.exists())

        # Queued task deletion + idempotent repeat.
        p1 = create_task("Check inverter logs", tasks_dir=self.service.tasks_dir)
        self.assertEqual(p1.stem, "001")
        first = self.service.delete_task("001")
        self.assertEqual(first, {"ok": True, "deleted": True, "id": "001", "removed": ["pending"]})
        self.assertFalse(p1.exists())
        second = self.service.delete_task("001")
        self.assertEqual(second, {"ok": True, "deleted": False, "id": "001", "removed": []})

        # Finished task with done/, results/, and .receipts/ files.
        done_path = self.service.tasks_dir / "done" / "002.json"
        res_path = self.service.tasks_dir / "results" / "002.json"
        chk_path = self.service.tasks_dir / RECEIPT_CHECKPOINT_DIR / "002.json"
        write_queue_json(done_path, {"prompt": "Compare bills"})
        write_queue_json(res_path, {"answer": "Done"})
        write_queue_json(chk_path, {"stages": []})
        removed = self.service.delete_task("002")
        self.assertTrue(removed["ok"])
        self.assertTrue(removed["deleted"])
        self.assertEqual(removed["removed"], ["done", "results", "receipt_checkpoint"])
        self.assertFalse(done_path.exists())
        self.assertFalse(res_path.exists())
        self.assertFalse(chk_path.exists())

        # Path traversal, symlinks, hidden files, and 3D IDs fail closed.
        for bad in (
            "",
            "../001",
            "done/001",
            "/etc/passwd",
            ".scheduler.lock",
            "001.json",
            "m3-0123456789abcdef01234567",
        ):
            with self.assertRaises(ValueError):
                delete_task(bad, tasks_dir=self.service.tasks_dir)

        outside = self.root / "secret.json"
        outside.write_text("{}", encoding="utf-8")
        symlink = self.service.tasks_dir / "009.json"
        symlink.symlink_to(outside)
        with self.assertRaises(ValueError):
            delete_task("009", tasks_dir=self.service.tasks_dir)
        self.assertTrue(outside.exists())

        # Active scheduler task refuses deletion (fail-closed).
        p3 = create_task("Running now", tasks_dir=self.service.tasks_dir)
        lock_file = self.service.tasks_dir / SCHEDULER_LOCK
        lock_file.write_text("owner-test-1\n", encoding="utf-8")
        write_queue_json(
            self.service.tasks_dir / SCHEDULER_STATE,
            {"owner": "owner-test-1", "state": "running", "task_id": p3.stem},
        )
        with lock_file.open("r+", encoding="utf-8") as lock_handle:
            fcntl.flock(lock_handle.fileno(), fcntl.LOCK_EX | fcntl.LOCK_NB)
            try:
                with self.assertRaises(TaskActiveError):
                    self.service.delete_task(p3.stem)
                self.assertTrue(p3.exists())
            finally:
                fcntl.flock(lock_handle.fileno(), fcntl.LOCK_UN)


class EdgeEverServiceTests(unittest.TestCase):
    def setUp(self):
        self._tmp = tempfile.TemporaryDirectory(dir="/tmp", prefix="fx-ee-")
        self.root = Path(self._tmp.name)
        self.service = SessionService(
            self.root,
            config=default_config(),
            runtime_dir=self.root / "run",
            state_dir=self.root / "state",
            power_required=False,
        )

    def tearDown(self):
        self.service.shutdown()
        self._tmp.cleanup()

    def test_status_returns_structured_json_without_secrets(self):
        cfg = edgeever_bridge.EdgeEverConfig(
            url="http://127.0.0.1:3000",
            token="super-secret-bearer-token",
            notebook="Household Notes",
        )
        with (
            patch.object(edgeever_bridge, "load_edgeever_config", return_value=cfg),
            patch.object(
                edgeever_bridge,
                "load_edgeever_login_meta",
                return_value={"has_login": True, "username": "admin", "store": "/home/secret/login.json"},
            ),
            patch.object(edgeever_bridge, "check_health", return_value=True),
            patch.object(edgeever_bridge, "emit_edgeever_event"),
        ):
            status = self.service.edgeever_status()
        self.assertTrue(status["configured"])
        self.assertTrue(status["reachable"])
        self.assertEqual(status["url"], "http://127.0.0.1:3000")
        self.assertEqual(status["notebook"], "Household Notes")
        self.assertEqual(status["login_store"], "file")
        serialized = json.dumps(status)
        self.assertNotIn("super-secret-bearer-token", serialized)
        self.assertNotIn("/home/secret", serialized)

    def test_resolve_single_flight_deduplicates_double_click_and_serializes_notebook(self):
        cfg = edgeever_bridge.EdgeEverConfig(
            url="http://127.0.0.1:3000",
            token="tok-secret-xyz",
            notebook="Fluxibri Workspace",
        )
        note_calls = 0
        active_now = 0
        max_overlap = 0
        gate_lock = threading.Lock()
        started = threading.Event()
        release = threading.Event()

        def fake_note(client, memo_id, *, resolver_fn, max_comments=10):
            nonlocal note_calls, active_now, max_overlap
            with gate_lock:
                note_calls += 1
                active_now += 1
                max_overlap = max(max_overlap, active_now)
            started.set()
            release.wait(timeout=2.0)
            with gate_lock:
                active_now -= 1
            return {
                "memo_id": memo_id,
                "revision": 4,
                "handled": 2,
                "url": f"http://127.0.0.1:3000/memos/{memo_id}",
                "unexpected_secret": "must_not_leak",
            }

        def fake_notebook(client, *, resolver_fn, max_comments_per_note=5, limit=50):
            nonlocal active_now, max_overlap
            with gate_lock:
                active_now += 1
                max_overlap = max(max_overlap, active_now)
            time.sleep(0.05)
            with gate_lock:
                active_now -= 1
            return {"notebook": cfg.notebook, "notes_scanned": 2, "notes_updated": 1, "handled": 1, "updated": []}

        with (
            patch.object(edgeever_bridge, "load_edgeever_config", return_value=cfg),
            patch.object(edgeever_bridge, "process_note_comments", side_effect=fake_note),
            patch.object(edgeever_bridge, "process_notebook_comments", side_effect=fake_notebook),
            patch.object(edgeever_bridge, "emit_edgeever_event"),
        ):
            with ThreadPoolExecutor(max_workers=3) as pool:
                f1 = pool.submit(self.service.edgeever_resolve, memo_id="m_42")
                self.assertTrue(started.wait(2.0))
                # Double-click same note while flight 1 is active -> coalesced single-flight!
                f2 = pool.submit(self.service.edgeever_resolve, memo_id="m_42")
                # Concurrent notebook scan must wait until m_42 finishes -> zero overlap!
                f3 = pool.submit(self.service.edgeever_resolve)
                time.sleep(0.08)
                release.set()
                r1, r2, r3 = f1.result(timeout=5.0), f2.result(timeout=5.0), f3.result(timeout=5.0)

        self.assertEqual(note_calls, 1, "Double-click on same note must execute only once")
        self.assertEqual(max_overlap, 1, "Notebook and note comment resolution must never overlap")
        self.assertTrue(r1["ok"])
        self.assertEqual(r1["handled"], 2)
        self.assertNotIn("unexpected_secret", r1)
        self.assertTrue(r2["ok"])
        self.assertTrue(r2.get("deduplicated"))
        self.assertEqual(r2["handled"], 2)
        self.assertTrue(r3["ok"])
        self.assertEqual(r3["handled"], 1)

    def test_resolve_redacts_token_on_error(self):
        cfg = edgeever_bridge.EdgeEverConfig(
            url="http://127.0.0.1:3000",
            token="secret-token-999",
            notebook="Fluxibri Workspace",
        )
        with (
            patch.object(edgeever_bridge, "load_edgeever_config", return_value=cfg),
            patch.object(
                edgeever_bridge,
                "process_note_comments",
                side_effect=edgeever_bridge.EdgeEverError("Auth failed for secret-token-999"),
            ),
            patch.object(edgeever_bridge, "emit_edgeever_event"),
        ):
            reply = self.service.edgeever_resolve(memo_id="m_1")
        self.assertFalse(reply["ok"])
        self.assertNotIn("secret-token-999", reply["error"])
        self.assertIn("[redacted]", reply["error"])


class ErgonomicsApiDispatchTests(unittest.TestCase):
    """In-process ControlHandler framing + dispatch tests (run without Unix-socket bind)."""

    def setUp(self):
        self._tmp = tempfile.TemporaryDirectory(dir="/tmp", prefix="fx-dispatch-")
        self.root = Path(self._tmp.name)
        self.service = SessionService(
            self.root,
            config=default_config(),
            runtime_dir=self.root / "run",
            state_dir=self.root / "state",
            power_required=False,
        )
        self.service.tasks_dir = self.root / "tasks"

    def tearDown(self):
        self.service.shutdown()
        self._tmp.cleanup()

    def _call_frame(self, method: str, **params) -> dict:
        handler = object.__new__(ControlHandler)
        handler.server = SimpleNamespace(service=self.service)
        handler.connection = None
        handler._peer_uid = lambda: os.getuid()
        handler.rfile = io.BytesIO(
            (json.dumps({"id": 1, "method": method, "params": params}) + "\n").encode("utf-8")
        )
        out = io.BytesIO()
        handler.wfile = out
        handler.handle()
        return json.loads(out.getvalue().decode("utf-8").splitlines()[-1])

    def test_handler_dispatches_all_ergonomics_rpcs_and_errors(self):
        caps = self._call_frame("system.capabilities")
        self.assertTrue(caps["ok"])
        for cap in ("ask_cancel", "conversations_delete", "tasks_delete", "workspace_edgeever"):
            self.assertTrue(caps["result"].get(cap), f"missing capability {cap}")

        # 1) session.ask.cancel
        self.assertEqual(
            self._call_frame("session.ask.cancel")["result"],
            {"ok": True, "cancelled": False},
        )
        bad_cancel = self._call_frame("session.ask.cancel", request_id="../bad")
        self.assertFalse(bad_cancel["ok"])
        self.assertEqual(bad_cancel["error"]["code"], "bad_request")

        # 2) conversations.delete & session.delete
        sid = self._call_frame("session.create", kind="text")["result"]["id"]
        self._call_frame("session.start", session_id=sid)
        active_err = self._call_frame("conversations.delete", session_id=sid)
        self.assertFalse(active_err["ok"])
        self.assertEqual(active_err["error"]["code"], "session_active")
        self._call_frame("session.end", session_id=sid)
        deleted = self._call_frame("conversations.delete", session_id=sid)
        self.assertEqual(deleted["result"], {"ok": True, "deleted": True, "session_id": sid})
        deleted_again = self._call_frame("session.delete", session_id=sid)
        self.assertEqual(deleted_again["result"], {"ok": True, "deleted": False, "session_id": sid})

        # 3) tasks.delete & task.delete
        tid = self._call_frame("task.create", prompt="Dispatch delete task")["result"]["id"]
        del_task = self._call_frame("tasks.delete", id=tid)
        self.assertTrue(del_task["ok"])
        self.assertTrue(del_task["result"]["deleted"])
        del_task_again = self._call_frame("task.delete", id=tid)
        self.assertTrue(del_task_again["ok"])
        self.assertFalse(del_task_again["result"]["deleted"])
        trav = self._call_frame("tasks.delete", id="../evil")
        self.assertFalse(trav["ok"])
        self.assertEqual(trav["error"]["code"], "bad_request")

        # Active scheduler task maps to task_active error code cleanly.
        p_run = create_task("Active job", tasks_dir=self.service.tasks_dir)
        lock_file = self.service.tasks_dir / SCHEDULER_LOCK
        lock_file.write_text("owner-dispatch\n", encoding="utf-8")
        write_queue_json(
            self.service.tasks_dir / SCHEDULER_STATE,
            {"owner": "owner-dispatch", "state": "running", "task_id": p_run.stem},
        )
        with lock_file.open("r+", encoding="utf-8") as handle:
            fcntl.flock(handle.fileno(), fcntl.LOCK_EX | fcntl.LOCK_NB)
            try:
                busy = self._call_frame("tasks.delete", id=p_run.stem)
                self.assertFalse(busy["ok"])
                self.assertEqual(busy["error"]["code"], "task_active")
            finally:
                fcntl.flock(handle.fileno(), fcntl.LOCK_UN)

        # 4) workspace.edgeever.status & workspace.edgeever.resolve
        with (
            patch.object(edgeever_bridge, "load_edgeever_config", return_value=None),
            patch.object(
                edgeever_bridge,
                "load_edgeever_login_meta",
                return_value={"has_login": False, "username": "", "store": ""},
            ),
            patch.object(edgeever_bridge, "emit_edgeever_event"),
        ):
            st = self._call_frame("workspace.edgeever.status")
            self.assertTrue(st["ok"])
            self.assertFalse(st["result"]["configured"])
            res = self._call_frame("workspace.edgeever.resolve", memo_id="m_9")
            self.assertTrue(res["ok"])
            self.assertFalse(res["result"]["ok"])
        extra = self._call_frame("workspace.edgeever.resolve", bogus="x")
        self.assertFalse(extra["ok"])
        self.assertEqual(extra["error"]["code"], "bad_request")


class ErgonomicsRpcSocketTests(unittest.TestCase):
    def setUp(self):
        self._tmp = tempfile.TemporaryDirectory(dir="/tmp", prefix="fx-ergo-")
        self.root = Path(self._tmp.name)
        self.sock = self.root / "s.sock"
        self.script = self.root / "harness" / "ask.py"
        self.script.parent.mkdir(parents=True, exist_ok=True)
        self.service = SessionService(
            self.root,
            config=default_config(),
            runtime_dir=self.root / "run",
            state_dir=self.root / "state",
            power_required=False,
        )
        self.service.tasks_dir = self.root / "tasks"
        self.server = ControlServer(self.sock, self.service)
        self.thread = threading.Thread(
            target=self.server.serve_forever, kwargs={"poll_interval": 0.02}, daemon=True
        )
        self.thread.start()
        self.client = ControlClient(self.sock, timeout=5.0)

    def tearDown(self):
        self.server.shutdown()
        self.server.server_close()
        self.service.shutdown()
        self._tmp.cleanup()

    def test_capabilities_and_rpcs_over_unix_socket(self):
        caps = self.client.call("system.capabilities")
        for cap in ("ask_cancel", "conversations_delete", "tasks_delete", "workspace_edgeever"):
            self.assertTrue(caps.get(cap), f"missing capability {cap}")

        # 1) Ask cancel RPC (idempotent when idle)
        self.assertEqual(self.client.call("session.ask.cancel"), {"ok": True, "cancelled": False})
        with self.assertRaises(ApiError) as ctx:
            self.client.call("session.ask.cancel", unknown="x")
        self.assertEqual(ctx.exception.code, "bad_request")

        # 2) Conversations delete RPC: active fails closed, closed deletes cleanly + idempotently
        sid = self.client.call("session.create", kind="text")["id"]
        self.client.call("session.start", session_id=sid)
        with self.assertRaises(ApiError) as ctx:
            self.client.call("conversations.delete", session_id=sid)
        self.assertEqual(ctx.exception.code, "session_active")
        self.client.call("session.end", session_id=sid)
        self.assertEqual(
            self.client.call("conversations.delete", session_id=sid),
            {"ok": True, "deleted": True, "session_id": sid},
        )
        self.assertEqual(
            self.client.call("session.delete", session_id=sid),
            {"ok": True, "deleted": False, "session_id": sid},
        )

        # 3) Tasks delete RPC: queued + traversal refusal + idempotency
        created = self.client.call("task.create", prompt="Queued RPC task")
        tid = created["id"]
        self.assertTrue(self.client.call("tasks.delete", id=tid)["deleted"])
        self.assertFalse(self.client.call("tasks.delete", id=tid)["deleted"])
        with self.assertRaises(ApiError) as ctx:
            self.client.call("tasks.delete", id="../escape")
        self.assertEqual(ctx.exception.code, "bad_request")

        # 4) EdgeEver RPCs over sessiond socket
        with (
            patch.object(edgeever_bridge, "load_edgeever_config", return_value=None),
            patch.object(
                edgeever_bridge,
                "load_edgeever_login_meta",
                return_value={"has_login": False, "username": "", "store": ""},
            ),
            patch.object(edgeever_bridge, "emit_edgeever_event"),
        ):
            status = self.client.call("workspace.edgeever.status")
            self.assertFalse(status["configured"])
            self.assertFalse(status["reachable"])
            resolve = self.client.call("workspace.edgeever.resolve", memo_id="m_1")
            self.assertFalse(resolve["ok"])
        with self.assertRaises(ApiError) as ctx:
            self.client.call("workspace.edgeever.status", extra=1)
        self.assertEqual(ctx.exception.code, "bad_request")


if __name__ == "__main__":
    unittest.main()
