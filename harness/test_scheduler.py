#!/usr/bin/env python3
"""Tests for the ambient agent loop: it acts on surplus and never on hope.

The stub gate answers /power and /v1/chat/completions from a mutable dict;
sleep is injected, so every test asserts the agent's exact behaviour (what
it asked, what it ran, what stayed pending) without real waiting.
"""

from __future__ import annotations

import json
import os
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
    "chat_requests": [], "chat_headers": [], "power_query": [],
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
        if STATE["chat_status"] == 503:
            return self._blob({"error": {"message": "sun went away"}}, 503,
                              {"Retry-After": STATE["chat_retry_after"]})
        self._blob({"choices": [{"message": {"role": "assistant", "content": "done"}}]},
                   headers={"X-Power-Tier": STATE["decision"]["tier"],
                            "X-Power-Model": "bonsai-27b",
                            "X-Power-Surplus-W": "612"})


class AgentLoopHarness:
    def setUp(self):
        STATE["decision"] = {"allowed": True, "tier": "large",
                             "retry_after_s": 0, "reason": "test"}
        STATE["chat_status"] = 200
        STATE["chat_requests"] = []
        STATE["chat_headers"] = []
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
        owed = run_cycle(self.client, self.dir, self.log, now=time_clock, sleep=self.sleep)
        self.assertEqual(owed, 0.0)
        self.assertEqual(self.slept, [300.0])
        self.assertEqual(STATE["chat_requests"], [])
        self.assertEqual(self.pending(), ["001.json"])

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
        try:
            with contextlib.redirect_stdout(out):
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

    def run_pi(self, error=None):
        runner = PiRunner("pi-stub", "fluxibri-background", timeout=10,
                          gate_url=self.client.base)
        with mock.patch("pi_adapter.PiRpcSession") as session_type:
            session = session_type.return_value.__enter__.return_value
            session.prompt.return_value = {"text": "pi answered", "served_model": "served-pack"}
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
        self.assertEqual(session_type.call_args.kwargs["model"], "bonsai-27b")
        self.assertIn("bash", session_type.call_args.kwargs["tools"])
        session.prompt.assert_called_once_with("rechne", required_tier="small")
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

    def test_a_failing_pi_leaves_the_task_pending(self):
        self.task("001.json")
        owed = 0.0

        def boom(prompt, model, cwd):
            raise ChatRefused("pi exited 1")

        owed = run_cycle(self.client, self.dir, self.log, now=time_clock,
                         sleep=self.sleep, runner=boom)
        self.assertEqual(self.pending(), ["001.json"])
        self.assertEqual(owed, RETRY_WHEN_UNREACHABLE)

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
        mem.add_fact("Dauervorgabe: Antworten auf Deutsch")
        self.task("t.json", prompt="Was ist der Plan?")
        run_cycle(self.client, self.dir, self.log, now=time_clock,
                  sleep=self.sleep, mem=mem)
        sent = STATE["chat_requests"][0]["messages"][0]["content"]
        self.assertIn("[global context]", sent)
        self.assertIn("Antworten auf Deutsch", sent)
        self.assertIn("Was ist der Plan?", sent)
        with open(os.path.join(directory, "journal.jsonl"), encoding="utf-8") as handle:
            row = json.loads(handle.read().strip().splitlines()[-1])
        self.assertEqual(row["task"], "t.json")

    def test_reflect_task_proposes_facts(self):
        from memory import Memory
        directory = tempfile.mkdtemp()
        self.addCleanup(shutil.rmtree, directory, True)
        mem = Memory(directory)
        mem.append({"ts": time.time(), "summary": "Heute lief der Omarchy-Kanal mit 26 t/s"})
        self.task("r.json", prompt="ignored", kind="reflect")
        run_cycle(self.client, self.dir, self.log, now=lambda: time.time(),
                  sleep=self.sleep, mem=mem)
        prompt = STATE["chat_requests"][0]["messages"][0]["content"]
        self.assertIn("Episoden", prompt)
        self.assertIn("Omarchy-Kanal", prompt)
        # The stub answer has no bullet prefix, so it proposes no facts.
        self.assertEqual(mem.facts(), [])

    def test_reflect_applies_bullet_lines(self):
        from memory import Memory
        directory = tempfile.mkdtemp()
        self.addCleanup(shutil.rmtree, directory, True)
        mem = Memory(directory)
        mem.append({"ts": time.time(), "summary": "Heute lief der Omarchy-Kanal mit 26 t/s"})
        self.task("r.json", prompt="ignored", kind="reflect")
        run_cycle(self.client, self.dir, self.log, now=lambda: time.time(),
                  sleep=self.sleep, mem=mem,
                  runner=lambda prompt, model, cwd: {
                      "answer": "- Der Omarchy-Kanal liefert 26 Token pro Sekunde"
                                "\nnur Fließtext ohne Strich"})
        facts = mem.facts()
        self.assertTrue(any("26 Token" in f["text"] for f in facts))
        self.assertFalse(any("Fließtext" in f["text"] for f in facts))


def time_clock():
    return 1000.0


if __name__ == "__main__":
    unittest.main()
