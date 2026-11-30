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
import unittest
import urllib.error
import urllib.request
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

from agent_loop import GateClient, TIER_RANK, RETRY_WHEN_UNREACHABLE, run_cycle

STATE = {
    "decision": {"allowed": True, "tier": "large", "retry_after_s": 0,
                 "reason": "test"},
    "age_s": 0.0, "error": "",
    "chat_status": 200, "chat_retry_after": "90",
    "chat_requests": [],
}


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
        if self.path == "/power":
            self._blob({"decision": STATE["decision"], "age_s": STATE["age_s"],
                        "error": STATE["error"]})
        else:
            self._blob({"error": "nope"}, 404)

    def do_POST(self):
        length = int(self.headers.get("Content-Length", "0") or 0)
        STATE["chat_requests"].append(json.loads(self.rfile.read(length).decode("utf-8")))
        if STATE["chat_status"] == 503:
            return self._blob({"error": {"message": "sun went away"}}, 503,
                              {"Retry-After": STATE["chat_retry_after"]})
        self._blob({"choices": [{"message": {"role": "assistant", "content": "done"}}]},
                   headers={"X-Power-Tier": STATE["decision"]["tier"],
                            "X-Power-Model": "bonsai-27b",
                            "X-Power-Surplus-W": "612"})


class AgentLoopTest(unittest.TestCase):
    def setUp(self):
        STATE["decision"] = {"allowed": True, "tier": "large",
                             "retry_after_s": 0, "reason": "test"}
        STATE["chat_status"] = 200
        STATE["chat_requests"] = []
        STATE["age_s"] = 0.0
        STATE["error"] = ""
        self.server = ThreadingHTTPServer(("127.0.0.1", 0), StubGate)
        threading.Thread(target=self.server.serve_forever, daemon=True).start()
        self.client = GateClient("http://127.0.0.1:%d" % self.server.server_address[1], 2)
        self.dir = tempfile.mkdtemp()
        self.addCleanup(shutil.rmtree, self.dir, True)
        self.slept = []
        self.logs = []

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

    def test_a_refusal_sleeps_the_retry_after_and_asks_nothing(self):
        STATE["decision"] = {"allowed": False, "tier": "idle",
                             "retry_after_s": 300, "reason": "not enough surplus"}
        self.task("001.json")
        owed = run_cycle(self.client, self.dir, self.log, now=time_clock, sleep=self.sleep)
        self.assertEqual(owed, 0.0)
        self.assertEqual(self.slept, [300.0])
        self.assertEqual(STATE["chat_requests"], [])
        self.assertEqual(self.pending(), ["001.json"])

    def test_an_unreachable_gate_never_becomes_a_silent_yes(self):
        self.server.shutdown()
        self.server.server_close()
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

    def test_tier_ranks_keep_batch_and_large_on_the_same_side(self):
        self.assertGreaterEqual(TIER_RANK["batch"], TIER_RANK["large"])
        self.assertGreater(TIER_RANK["large"], TIER_RANK["small"])
        self.assertEqual(TIER_RANK["idle"], 0)


def time_clock():
    return 1000.0


if __name__ == "__main__":
    unittest.main()
