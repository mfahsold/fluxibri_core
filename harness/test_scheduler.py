#!/usr/bin/env python3
"""Tests for the ambient agent loop: it acts on surplus and never on hope.

The stub gate answers /power and /v1/chat/completions from a mutable dict;
sleep is injected, so every test asserts the agent's exact behaviour (what
it asked, what it ran, what stayed pending) without real waiting.
"""

from __future__ import annotations

from concurrent.futures import ThreadPoolExecutor
import json
import os
from pathlib import Path
import shutil
import tempfile
import threading
import time
import unittest
from unittest import mock
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

from scheduler import (ChatRefused, GateClient, PiRunner, RETRY_WHEN_UNREACHABLE,
                        TIER_RANK, pi_provider_for_job_class, run_cycle)

STATE = {
    "decision": {"allowed": True, "tier": "large", "retry_after_s": 0,
                 "reason": "test"},
    "age_s": 0.0, "error": "",
    "chat_status": 200, "chat_retry_after": "90",
    "chat_requests": [], "chat_headers": [], "required_tier": [], "power_query": [],
}


class PiProviderProfileTests(unittest.TestCase):
    def test_interactive_and_background_providers_send_distinct_job_classes(self):
        path = os.path.join(os.path.dirname(__file__), "..", "deploy",
                            "harness", "pi", "models.json.example")
        with open(path, encoding="utf-8") as handle:
            providers = json.load(handle)["providers"]
        self.assertEqual(providers["fluxibri"]["headers"]["X-Job-Class"],
                         "interactive")
        self.assertEqual(
            providers["fluxibri-background"]["headers"]["X-Job-Class"],
            "background")
        self.assertEqual(pi_provider_for_job_class("interactive"), "fluxibri")
        self.assertEqual(pi_provider_for_job_class("background"),
                         "fluxibri-background")
        self.assertEqual(PiRunner(job_class="interactive").provider, "fluxibri")
        self.assertEqual(PiRunner(job_class="background").provider,
                         "fluxibri-background")


class StubGate(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def log_message(self, *args):
        pass

    def _blob(self, body, status=200, headers=None):
        raw = json.dumps(body).encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(raw)))
        for key, value in (headers or {}).items():
            self.send_header(key, value)
        self.end_headers()
        self.wfile.write(raw)

    def do_GET(self):
        route, _, query = self.path.partition("?")
        if route == "/power":
            STATE["power_query"].append(query)
            self._blob({"decision": STATE["decision"], "age_s": STATE["age_s"],
                        "error": STATE["error"], **STATE.get("power_extra", {})})
        else:
            self._blob({"error": "nope"}, 404)

    def do_POST(self):
        length = int(self.headers.get("Content-Length", "0") or 0)
        STATE["chat_requests"].append(json.loads(self.rfile.read(length).decode("utf-8")))
        STATE["chat_headers"].append(self.headers.get("X-Job-Class", ""))
        STATE["required_tier"].append(self.headers.get("X-Required-Tier", ""))
        if STATE["chat_status"] != 200:
            return self._blob({"error": {"message": "not admitted"}}, STATE["chat_status"],
                              {"Retry-After": STATE["chat_retry_after"]})
        self._blob({"choices": [{"message": {"role": "assistant", "content": STATE["chat_answer"]},
                                 "finish_reason": STATE["chat_finish_reason"]}]},
                   headers={"X-Power-Tier": STATE["decision"]["tier"],
                            "X-Power-Model": "bonsai-27b",
                            "X-Power-Surplus-W": "612"})


class AgentLoopHarness:
    def setUp(self):
        STATE["decision"] = {"allowed": True, "tier": "large",
                             "retry_after_s": 0, "reason": "test"}
        STATE["chat_status"] = 200
        STATE["chat_retry_after"] = "90"
        STATE["chat_finish_reason"] = "stop"
        STATE["chat_answer"] = "done"
        STATE["chat_requests"] = []
        STATE["chat_headers"] = []
        STATE["required_tier"] = []
        STATE["power_query"] = []
        STATE["age_s"] = 0.0
        STATE["error"] = ""
        self.server = ThreadingHTTPServer(("127.0.0.1", 0), StubGate)
        self.server_thread = threading.Thread(target=self.server.serve_forever,
                                              daemon=True)
        self.server_thread.start()
        self.server_closed = False
        self.client = GateClient("http://127.0.0.1:%d" % self.server.server_address[1], 2)
        self.dir = tempfile.mkdtemp()
        self.addCleanup(shutil.rmtree, self.dir, True)
        self.addCleanup(self.close_server)
        self.slept = []
        self.logs = []

    def close_server(self):
        if self.server_closed:
            return
        self.server.shutdown()
        self.server.server_close()
        self.server_thread.join(timeout=1)
        self.server_closed = True

    def sleep(self, seconds):
        self.slept.append(seconds)

    def log(self, message):
        self.logs.append(message)

    def task(self, name, prompt="summaries please", **extra):
        body = {"prompt": prompt, **extra}
        with open(os.path.join(self.dir, name), "w", encoding="utf-8") as handle:
            json.dump(body, handle)

    def pending(self):
        return sorted(n for n in os.listdir(self.dir) if n.endswith(".json"))

    # ------------------------------------------------------------------ refuse


class AgentLoopTest(AgentLoopHarness, unittest.TestCase):
    def test_a_refusal_sleeps_the_retry_after_and_asks_nothing(self):
        STATE["decision"] = {"allowed": False, "tier": "idle",
                             "retry_after_s": 300, "reason": "not enough surplus"}
        self.task("001.json")
        publish = mock.Mock()
        owed = run_cycle(self.client, self.dir, self.log, now=time_clock, sleep=self.sleep, publish=publish)
        self.assertEqual(owed, 0.0)
        self.assertEqual(self.slept, [300.0])
        self.assertEqual(STATE["chat_requests"], [])
        self.assertEqual(self.pending(), ["001.json"])
        publish.assert_called_once_with("waiting_for_power", retry_in=300.0)

    def test_stale_status_cannot_outlive_the_scheduler_lock(self):
        from scheduler import run_scheduler
        from fluxibri.tasks import scheduler_status

        def verify_lease(_delay):
            self.assertEqual(scheduler_status(Path(self.dir)), {"state": "idle"})
            self.assertEqual(run_scheduler(self.client, self.dir, self.log), 1)
            raise KeyboardInterrupt

        with mock.patch("scheduler.time.sleep", side_effect=verify_lease), \
                self.assertRaises(KeyboardInterrupt):
            run_scheduler(self.client, self.dir, self.log)
        self.assertEqual(scheduler_status(Path(self.dir)), {"state": "stopped"})

    def test_invalid_scheduler_config_never_falls_back_to_the_default_gate(self):
        import scheduler

        config_path = Path(self.dir) / "config.json"
        config_path.write_text('{"runtime":{"gate_url":"http://127.0.0.1:8001",'
                               '"chat_url":"http://127.0.0.1:8091/v1/chat/completions"}}')
        with mock.patch.object(scheduler, "default_path", return_value=config_path), \
                mock.patch.object(scheduler, "GateClient") as client, \
                mock.patch("sys.stderr"), self.assertRaises(SystemExit) as error:
            scheduler.main(["--once", "--no-memory"])
        self.assertEqual(error.exception.code, 2)
        client.assert_not_called()

    def test_once_is_a_probe_not_a_daemon_and_never_sleeps_the_debt(self):
        import scheduler
        import contextlib
        import io
        STATE["decision"] = {"allowed": False, "tier": "idle",
                             "retry_after_s": 900, "reason": "not enough surplus"}
        self.task("001.json")
        real = scheduler.GateClient
        scheduler.GateClient = lambda *args, **kw: self.client
        out = io.StringIO()
        profiles = {"runtime": {"gate_url": "http://127.0.0.1:8091"},
                    "model3d": {"model": "dust:test"}}
        try:
            with contextlib.redirect_stdout(out), mock.patch.object(scheduler, "load", return_value=profiles):
                code = scheduler.main(["--url", "http://unused", "--once",
                                       "--tasks", self.dir, "--runner", "chat"])
        finally:
            scheduler.GateClient = real
        self.assertEqual(code, 0)
        self.assertEqual(self.pending(), ["001.json"])   # refused: stays queued
        self.assertIn("owes 900 s", out.getvalue())      # reported, not slept
        self.assertEqual(self.slept, [])

    def test_an_unreachable_gate_never_becomes_a_silent_yes(self):
        self.close_server()
        self.task("001.json")
        owed = run_cycle(self.client, self.dir, self.log, now=time_clock, sleep=self.sleep)
        self.assertEqual(owed, RETRY_WHEN_UNREACHABLE)
        self.assertEqual(self.pending(), ["001.json"])

    # -------------------------------------------------------------------- run

    def test_surplus_runs_the_oldest_task_and_writes_the_ledger(self):
        self.task("001.json", prompt="first")
        self.task("002.json", prompt="second")
        run_cycle(self.client, self.dir, self.log, now=time_clock, sleep=self.sleep)
        self.assertEqual([r["messages"][0]["content"] for r in STATE["chat_requests"]],
                         ["first"])
        self.assertEqual(self.pending(), ["002.json"])
        with open(os.path.join(self.dir, "done", "001.json"), encoding="utf-8") as handle:
            json.load(handle)  # moved, still valid JSON
        with open(os.path.join(self.dir, "results", "001.json"), encoding="utf-8") as handle:
            result = json.load(handle)
        self.assertEqual(result["answer"], "done")
        self.assertEqual(result["tier"], "large")       # from the gate's headers
        self.assertEqual(result["model"], "bonsai-27b")
        self.assertEqual(result["surplus_w"], 612.0)

    def test_a_second_scheduler_does_not_run_the_claimed_task(self):
        self.task("001.json")
        running = threading.Event()
        finish = threading.Event()

        def runner(prompt, model, cwd):
            running.set()
            if not finish.wait(3):
                raise AssertionError("the competing cycle failed to return")
            return {"answer": "done"}

        with ThreadPoolExecutor(max_workers=1) as first:
            future = first.submit(run_cycle, self.client, self.dir, self.log,
                                  runner=runner, sleep=self.sleep)
            try:
                self.assertTrue(running.wait(3))
                self.assertEqual(run_cycle(self.client, self.dir, self.log, sleep=self.sleep),
                                 RETRY_WHEN_UNREACHABLE)
                self.assertEqual(STATE["chat_requests"], [])
                self.assertEqual(self.pending(), ["001.json"])
            finally:
                finish.set()
            self.assertEqual(future.result(timeout=3), 0.0)
        self.assertEqual(self.pending(), [])

    def test_write_failure_keeps_input_and_leaves_no_partial_result(self):
        self.task("001.json")
        with mock.patch("scheduler.os.fsync", side_effect=OSError("write failed")):
            owed = run_cycle(self.client, self.dir, self.log, sleep=self.sleep)
        self.assertEqual(owed, RETRY_WHEN_UNREACHABLE)
        self.assertEqual(self.pending(), ["001.json"])
        self.assertEqual(list((Path(self.dir) / "results").iterdir()), [])
        self.assertFalse((Path(self.dir) / "done" / "001.json").exists())

    def test_reconciles_unarchived_result_without_a_second_model_call(self):
        self.task("001.json", prompt="keep the first result")
        with mock.patch.object(Path, "replace", side_effect=OSError("archive failed")):
            owed = run_cycle(self.client, self.dir, self.log, sleep=self.sleep)
        self.assertEqual(owed, RETRY_WHEN_UNREACHABLE)
        result = Path(self.dir) / "results" / "001.json"
        original_bytes = result.read_bytes()
        self.assertEqual(result.stat().st_mode & 0o777, 0o600)
        self.assertEqual(self.pending(), ["001.json"])
        STATE["decision"] = {"allowed": False, "tier": "idle", "retry_after_s": 60}
        run_cycle(self.client, self.dir, self.log, sleep=self.sleep)
        self.assertEqual(self.pending(), [])
        self.assertEqual(len(STATE["chat_requests"]), 1)
        self.assertEqual(result.read_bytes(), original_bytes)
        self.assertTrue((Path(self.dir) / "done" / "001.json").is_file())

    def test_never_overwrites_a_conflicting_old_result(self):
        self.task("001.json", prompt="a different instruction")
        result = Path(self.dir) / "results" / "001.json"
        result.parent.mkdir()
        result.write_text('{"answer":"old answer"}', encoding="utf-8")
        run_cycle(self.client, self.dir, self.log, sleep=self.sleep)
        self.assertEqual(STATE["chat_requests"], [])
        self.assertEqual(self.pending(), ["001.json"])
        self.assertEqual(json.loads(result.read_text(encoding="utf-8"))["answer"], "old answer")

    def test_empty_model_text_keeps_task_pending(self):
        self.task("001.json")
        owed = run_cycle(self.client, self.dir, self.log, sleep=self.sleep,
                         runner=lambda *args: {"answer": "  "})
        self.assertEqual(owed, RETRY_WHEN_UNREACHABLE)
        self.assertEqual(self.pending(), ["001.json"])
        self.assertFalse((Path(self.dir) / "results").exists())

    def test_chat_output_limit_keeps_task_pending_until_a_complete_retry(self):
        self.task("001.json")
        STATE["chat_finish_reason"] = "length"
        owed = run_cycle(self.client, self.dir, self.log, sleep=self.sleep)
        self.assertEqual(owed, RETRY_WHEN_UNREACHABLE)
        self.assertEqual(self.pending(), ["001.json"])
        self.assertFalse((Path(self.dir) / "done").exists())
        self.assertFalse((Path(self.dir) / "results").exists())
        self.assertTrue(any("output limit" in line for line in self.logs))

        STATE["chat_finish_reason"] = "stop"
        run_cycle(self.client, self.dir, self.log, sleep=self.sleep)
        self.assertEqual(self.pending(), [])
        result = json.loads((Path(self.dir) / "results" / "001.json").read_text())
        self.assertEqual(result["answer"], "done")
        self.assertNotIn("finish_reason", result)

    def test_invalid_queue_estimate_leaves_that_task_pending(self):
        self.task("001.json", est_s="later")
        self.task("002.json", prompt="answer this task")
        run_cycle(self.client, self.dir, self.log, sleep=self.sleep)
        self.assertEqual(self.pending(), ["001.json"])
        self.assertEqual(STATE["chat_requests"][0]["messages"][0]["content"], "answer this task")

    def test_an_invalid_allowed_value_does_not_dispatch(self):
        STATE["decision"] = {"allowed": "false", "tier": "large", "retry_after_s": "NaN"}
        self.task("001.json")
        run_cycle(self.client, self.dir, self.log, sleep=self.sleep)
        self.assertEqual(self.pending(), ["001.json"])
        self.assertEqual(STATE["chat_requests"], [])
        self.assertEqual(self.slept, [60.0])

    def test_current_dossier_stays_pending_without_household_tools(self):
        self.task("001.json", prompt="Erstelle ein aktuelles Dossier zu Stromspeichern.")
        self.task("002.json", prompt="Schreibe einen Unit Test für die Funktion.")
        run_cycle(self.client, self.dir, self.log, sleep=self.sleep)
        self.assertEqual(self.pending(), ["001.json"])
        self.assertEqual(len(STATE["chat_requests"]), 1)
        self.assertIn("Unit Test", STATE["chat_requests"][0]["messages"][0]["content"])
        self.assertIn("needs current sources and a Fluxibri note", " ".join(self.logs))

    def test_a_small_tier_does_not_pay_for_a_large_task(self):
        STATE["decision"] = {"allowed": True, "tier": "small",
                             "retry_after_s": 0, "reason": "test"}
        self.task("001.json", min_tier="large")
        owed = run_cycle(self.client, self.dir, self.log, now=time_clock, sleep=self.sleep)
        self.assertEqual(STATE["chat_requests"], [])
        self.assertEqual(self.pending(), ["001.json"])
        self.assertEqual(owed, 60.0)  # idle wait, not a sleep-on-refusal

    def test_a_task_that_outlives_the_named_window_waits_for_a_longer_one(self):
        # arXiv 2610.13047 applied to the harness: dispatch what can finish.
        STATE["power_extra"] = {"window_len_s": 120.0}
        try:
            self.task("001.json", prompt="long digest", est_s=900.0)
            self.task("002.json", prompt="short job")   # no est_s: no gate on it
            run_cycle(self.client, self.dir, self.log, now=time_clock, sleep=self.sleep)
            self.assertEqual([r["messages"][0]["content"] for r in STATE["chat_requests"]],
                             ["short job"])
            self.assertEqual(self.pending(), ["001.json"])
            self.assertIn("the window holds 120 s", " ".join(self.logs))
        finally:
            STATE.pop("power_extra", None)

    def test_an_unknown_window_length_blocks_nothing(self):
        STATE["power_extra"] = {"window_len_s": None}
        try:
            self.task("001.json", prompt="long digest", est_s=100000.0)
            run_cycle(self.client, self.dir, self.log, now=time_clock, sleep=self.sleep)
            self.assertEqual([r["messages"][0]["content"] for r in STATE["chat_requests"]],
                             ["long digest"])   # unknowable is not a refusal
        finally:
            STATE.pop("power_extra", None)

    def test_a_503_midrun_leaves_the_task_pending(self):
        STATE["chat_status"] = 503
        self.task("001.json")
        run_cycle(self.client, self.dir, self.log, now=time_clock, sleep=self.sleep)
        self.assertEqual(len(STATE["chat_requests"]), 1)
        self.assertEqual(self.pending(), ["001.json"])
        self.assertEqual(self.slept, [90.0])  # the gate's Retry-After, honoured

    def test_capacity_refusal_waits_without_retrying_or_completing_the_chat_task(self):
        STATE["chat_status"] = 429
        STATE["chat_retry_after"] = "5"
        self.task("001.json")
        run_cycle(self.client, self.dir, self.log, now=time_clock, sleep=self.sleep)
        self.assertEqual(len(STATE["chat_requests"]), 1)
        self.assertEqual(self.pending(), ["001.json"])
        self.assertEqual(self.slept, [5])

    def test_a_lower_tier_task_runs_when_higher_is_queued_first(self):
        self.task("001.json", prompt="needs large", min_tier="large")
        self.task("002.json", prompt="cheap one", min_tier="small")
        STATE["decision"] = {"allowed": True, "tier": "small",
                             "retry_after_s": 0, "reason": "test"}
        run_cycle(self.client, self.dir, self.log, now=time_clock, sleep=self.sleep)
        self.assertEqual([r["messages"][0]["content"] for r in STATE["chat_requests"]],
                         ["cheap one"])
        self.assertEqual(self.pending(), ["001.json"])

    def test_the_agent_asks_and_posts_as_background_by_default(self):
        self.task("001.json")
        run_cycle(self.client, self.dir, self.log, now=time_clock, sleep=self.sleep)
        self.assertEqual(STATE["power_query"], ["class=background"])
        self.assertEqual(STATE["chat_headers"], ["background"])
        self.assertEqual(STATE["chat_requests"][0]["model"], "fluxibri-small")
        self.assertEqual(STATE["required_tier"], ["small"])

    def test_a_small_stored_minimum_does_not_downgrade_complex_work(self):
        self.task("001.json", prompt="Analysiere diesen Bericht über Speicher.", min_tier="small")
        STATE["decision"]["tier"] = "small"
        run_cycle(self.client, self.dir, self.log, now=time_clock, sleep=self.sleep)
        self.assertEqual(self.pending(), ["001.json"])
        self.assertEqual(STATE["chat_requests"], [])
        STATE["decision"]["tier"] = "large"
        run_cycle(self.client, self.dir, self.log, now=time_clock, sleep=self.sleep)
        self.assertEqual(self.pending(), [])
        self.assertEqual(len(STATE["chat_requests"]), 1)
        self.assertEqual(STATE["chat_requests"][0]["model"], "agent")
        self.assertEqual(STATE["required_tier"], ["large"])

    def test_a_classless_client_still_works(self):
        client = GateClient(self.client.base, 2, job_class="interactive")
        self.task("001.json")
        run_cycle(client, self.dir, self.log, now=time_clock, sleep=self.sleep)
        self.assertEqual(STATE["power_query"], ["class=interactive"])
        self.assertEqual(STATE["chat_headers"], ["interactive"])

    # ------------------------------------------------------------------- pi

    def pi_stub(self, answer="pi answered", code=0):
        script = os.path.join(self.dir, "pi-stub.sh")
        text = ('#!/bin/sh\n'
                'printf "%s\n" "$@" > "$ARGS_FILE"\n'
                + 'printf "' + answer + '"\n'
                + 'exit ' + str(code) + '\n')
        with open(script, "w", encoding="utf-8") as handle:
            handle.write(text)
        os.chmod(script, 0o755)
        return script

    def run_pi(self, error=None, *, stop_reason="stop"):
        runner = PiRunner("pi-stub", "fluxibri-background", timeout=10,
                          gate_url=self.client.base)
        with mock.patch("pi_adapter.PiRpcSession") as session_type:
            session = session_type.return_value.__enter__.return_value
            session.prompt.return_value = {"text": "pi answered", "served_model": "served-pack",
                                           "stop_reason": stop_reason}
            if error is not None:
                session.prompt.side_effect = error
            run_cycle(self.client, self.dir, self.log, now=time_clock,
                      sleep=self.sleep, runner=runner)
            return session_type, session

    def test_a_named_earlier_window_shortens_the_wait_but_not_below_the_floor(self):
        self.task("001.json")
        STATE["decision"] = {"allowed": False, "tier": "idle", "model": "bonsai-9b",
                             "max_tokens": 0, "retry_after_s": 900,
                             "reason": "background job waits for batch surplus"}
        STATE["power_extra"] = {"next_window_s": 300}
        run_cycle(self.client, self.dir, self.log, now=time_clock, sleep=self.sleep)
        self.assertEqual(self.slept, [300.0])   # wake at the window, not 900 later
        self.slept = []
        STATE["power_extra"] = {"next_window_s": 12}
        run_cycle(self.client, self.dir, self.log, now=time_clock, sleep=self.sleep)
        self.assertEqual(self.slept, [60.0])    # MIN_POLL: no busy-polling
        self.slept = []
        STATE["power_extra"] = {}
        run_cycle(self.client, self.dir, self.log, now=time_clock, sleep=self.sleep)
        self.assertEqual(self.slept, [900.0])   # without a window: Retry-After
        self.assertEqual(self.pending(), ["001.json"])

    def test_the_pi_runner_uses_isolated_rpc_with_background_job_class(self):
        self.task("001.json", prompt="rechne")
        STATE["decision"] = {"allowed": True, "tier": "large",
                             "model": "bonsai-27b", "retry_after_s": 0,
                             "reason": "test", "surplus_w": 900.0}
        session_type, session = self.run_pi()
        self.assertEqual(session_type.call_args.kwargs["gate_url"], self.client.base)
        self.assertEqual(session_type.call_args.kwargs["job_class"], "background")
        self.assertEqual(session_type.call_args.kwargs["provider"], "fluxibri-background")
        self.assertEqual(session_type.call_args.kwargs["model"], "fluxibri-small")
        self.assertEqual(session_type.call_args.kwargs["tools"], ())
        self.assertIn("single value", session_type.call_args.kwargs["system_prompt"])
        session.prompt.assert_called_once_with("rechne", required_tier="small", prefer_small=True)
        self.assertEqual(self.pending(), [])
        with open(os.path.join(self.dir, "results", "001.json"), encoding="utf-8") as handle:
            result = json.load(handle)
        self.assertEqual(result["model"], "served-pack")   # the gate served it
        self.assertEqual(result["tier"], "large")         # from the decision

    def test_a_gated_pi_refusal_waits_the_full_retry_after(self):
        from pi_adapter import PiError
        self.task("001.json")
        self.run_pi(PiError("gate refused", status=503, retry_after="3600"))
        self.assertEqual(self.slept, [3600.0])
        self.assertEqual(self.pending(), ["001.json"])

    def test_a_capacity_refusal_waits_without_retrying_the_pi_prompt(self):
        from pi_adapter import PiError
        self.task("001.json")
        _, session = self.run_pi(PiError("gate at capacity", status=429, retry_after="5"))
        session.prompt.assert_called_once()
        self.assertEqual(self.slept, [5])
        self.assertEqual(self.pending(), ["001.json"])

    def test_a_failing_pi_leaves_the_task_pending(self):
        self.task("001.json")
        owed = 0.0

        def boom(prompt, model, cwd):
            raise ChatRefused("pi exited 1")

        owed = run_cycle(self.client, self.dir, self.log, now=time_clock,
                         sleep=self.sleep, runner=boom)
        self.assertEqual(self.pending(), ["001.json"])
        self.assertEqual(owed, RETRY_WHEN_UNREACHABLE)

    def test_pi_output_limit_does_not_publish_or_archive(self):
        self.task("001.json")
        self.run_pi(stop_reason="length")
        self.assertEqual(self.pending(), ["001.json"])
        self.assertFalse((Path(self.dir) / "done").exists())
        self.assertFalse((Path(self.dir) / "results").exists())
        self.assertTrue(any("output limit" in line for line in self.logs))

    def test_the_chat_runner_stays_available_without_pi(self):
        # runner=None keeps the single-call path for machines without pi
        self.task("001.json")
        run_cycle(self.client, self.dir, self.log, now=time_clock, sleep=self.sleep)
        self.assertEqual(len(STATE["chat_requests"]), 1)

    def test_tier_ranks_keep_batch_and_large_on_the_same_side(self):
        self.assertGreaterEqual(TIER_RANK["batch"], TIER_RANK["large"])
        self.assertGreaterEqual(TIER_RANK["background"], TIER_RANK["large"])
        self.assertGreater(TIER_RANK["large"], TIER_RANK["small"])
        self.assertEqual(TIER_RANK["idle"], 0)

    def test_background_task_waits_for_background_surplus(self):
        STATE["decision"] = {"allowed": True, "tier": "small",
                             "retry_after_s": 0, "reason": "test"}
        self.task("001.json", min_tier="background")
        owed = run_cycle(self.client, self.dir, self.log, now=time_clock,
                         sleep=self.sleep)
        self.assertEqual(STATE["chat_requests"], [])
        self.assertEqual(self.pending(), ["001.json"])
        self.assertEqual(owed, 60.0)
        STATE["decision"] = {"allowed": True, "tier": "large",
                             "retry_after_s": 0, "reason": "test"}
        run_cycle(self.client, self.dir, self.log, now=time_clock,
                  sleep=self.sleep)
        self.assertEqual(len(STATE["chat_requests"]), 1)

    def test_unknown_min_tier_is_not_silently_a_small_task(self):
        self.task("001.json", min_tier="irgendwas")
        run_cycle(self.client, self.dir, self.log, now=time_clock,
                  sleep=self.sleep)
        self.assertEqual(STATE["chat_requests"], [])
        self.assertEqual(self.pending(), ["001.json"])
        self.assertIn("unknown min_tier", " ".join(self.logs))


class MemoryIntegrationTest(AgentLoopHarness, unittest.TestCase):
    """The memory hooks, on the same stub gate as the scheduling tests."""

    def test_memory_injection_and_journal(self):
        from memory import Memory
        directory = tempfile.mkdtemp()
        self.addCleanup(shutil.rmtree, directory, True)
        mem = Memory(directory)
        mem.add_fact("Der Einkaufsplan enthält Hafermilch.")
        self.task("t.json", prompt="Was steht im Einkaufsplan?")
        run_cycle(self.client, self.dir, self.log, now=time_clock,
                  sleep=self.sleep, mem=mem)
        sent = STATE["chat_requests"][0]["messages"][-1]["content"]
        system = STATE["chat_requests"][0]["messages"][0]
        self.assertEqual(system["role"], "system")
        self.assertIn("trust=unverified", system["content"])
        self.assertIn("global context", sent)
        self.assertIn("Der Einkaufsplan enthält Hafermilch.", sent)
        self.assertIn("Was steht im Einkaufsplan?", sent)
        with open(os.path.join(directory, "journal.jsonl"), encoding="utf-8") as handle:
            row = json.loads(handle.read().strip().splitlines()[-1])
        self.assertEqual(row["task"], "t.json")

    def test_a_lean_grant_injects_less_memory_than_a_deep_one(self):
        """The grant already bought a shape: a 256-token turn must not
        carry the context block of a 1024-token one."""
        from memory import Memory
        directory = tempfile.mkdtemp()
        self.addCleanup(shutil.rmtree, directory, True)
        mem = Memory(directory)
        fact = "Einkaufsplan: Hafermilch bleibt auf der Liste."
        mem.add_fact(fact)
        # Many small episodes, so both depths fit some and the deeper one fits more.
        for i in range(60):
            age = 60 * i
            mem.append({"ts": time.time() - age, "prompt": "Einkaufsplan %d" % i,
                        "summary": "Milch %d" % i})
        sent = {}
        for grant in (256, 1024):
            STATE["decision"] = {"allowed": True, "tier": "large", "retry_after_s": 0,
                                 "reason": "test", "max_tokens": grant}
            STATE["chat_requests"] = []
            self.task("%d.json" % grant, prompt="Was steht im Einkaufsplan?")
            run_cycle(self.client, self.dir, self.log, now=time_clock,
                      sleep=self.sleep, mem=mem)
            sent[grant] = STATE["chat_requests"][0]["messages"][-1]["content"]
            self.assertIn(fact, sent[grant])       # a fact is never truncated
            self.assertIn("Was steht im Einkaufsplan?", sent[grant])
        self.assertLess(len(sent[256]), len(sent[1024]))
        self.assertGreaterEqual(sent[1024].count("Einkaufsplan "), 6)  # more matches in the deep turn

    def test_reflect_task_saves_a_proposal_without_writing_a_fact_or_recalling_it(self):
        from memory import Memory
        directory = tempfile.mkdtemp()
        self.addCleanup(shutil.rmtree, directory, True)
        mem = Memory(directory)
        quote = "Ab Januar wird die Papiertonne donnerstags abgeholt."
        mem.append({"ts": time.time(), "prompt": quote, "summary": "Ungeprüfte Modellantwort"})
        self.task("r.json", prompt="ignored", kind="reflect")
        STATE["chat_answer"] = json.dumps([
            {"text": quote, "evidence": "e1", "change": "new", "replaces": None},
        ])
        run_cycle(self.client, self.dir, self.log, now=lambda: time.time(),
                  sleep=self.sleep, mem=mem,
                  runner=lambda *_: self.fail("reflection used the tool-capable runner"))
        prompt = STATE["chat_requests"][0]["messages"][0]["content"]
        self.assertIn(quote, prompt)
        self.assertNotIn("Ungeprüfte Modellantwort", prompt)
        self.assertEqual(STATE["chat_headers"], ["background"])
        self.assertNotIn("tools", STATE["chat_requests"][0])
        result = json.loads((Path(self.dir) / "results" / "r.json").read_text())
        self.assertEqual(result["kind"], "reflect")
        self.assertEqual(result["memory_proposals"][0]["evidence"]["quote"], quote)
        self.assertEqual(len(mem.journal_store.load()), 1)
        self.assertEqual(mem.facts(), [])

    def test_reflect_with_unstructured_output_stays_pending(self):
        from memory import Memory
        directory = tempfile.mkdtemp()
        self.addCleanup(shutil.rmtree, directory, True)
        mem = Memory(directory)
        mem.append({"ts": time.time(), "prompt": "Heute lief der Testkanal mit 26 t/s"})
        self.task("r.json", prompt="ignored", kind="reflect")
        STATE["chat_answer"] = "- Der Testkanal liefert 26 Token pro Sekunde"
        run_cycle(self.client, self.dir, self.log, now=lambda: time.time(),
                  sleep=self.sleep, mem=mem)
        self.assertEqual(self.pending(), ["r.json"])
        self.assertEqual(mem.facts(), [])


def time_clock():
    return 1000.0


if __name__ == "__main__":
    unittest.main()
