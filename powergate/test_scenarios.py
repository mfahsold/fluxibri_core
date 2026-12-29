#!/usr/bin/env python3
"""A whole simulated day through the real gate: crossings, grants, revokes.

The unit tests in test_server.py pin single decisions at fixed snapshots.
These run plant_sim.py (scripts/) against the gate and watch behaviour over
an accelerated day: the dark refusal at 06:30, the morning crossings, a
voice grant that lives through lunch, the cloud front that revokes it at
the next renew, and the re-grant after the front passes. Deterministic by
seed, slow enough that every assertion waits on conditions, not wall time.
"""

from __future__ import annotations

import json
import os
import subprocess
import sys
import time
import unittest
import urllib.error
import urllib.request

from test_server import Stub, Gate, clean_env, free_port, tagged_upstream, STATE

HERE = os.path.dirname(os.path.abspath(__file__))
PLANT = os.path.join(HERE, "..", "scripts", "plant_sim.py")

POLICY = {
    "reserve_w": 100.0,
    "small_threshold_w": 100.0,
    "large_threshold_w": 450.0,
    "batch_threshold_w": 900.0,
    "small_max_tokens": 256,
    "large_max_tokens": 512,
    "batch_max_tokens": 1024,
    "battery_floor": 30.0,
    "battery_buffer": 70.0,
    "voice_min_surplus_w": 300.0,
    "voice_draw_w": 20.0,
    "voice_max_minutes": 10,
    "vision_min_surplus_w": 150.0,
}

SPEED = 900.0  # simulated seconds per real second; one hour is 4 real seconds


def get(url, timeout=5.0):
    with urllib.request.urlopen(url, timeout=timeout) as response:
        return json.loads(response.read())


class PlantSim:
    """The plant as a subprocess, exactly like a real exporter is one."""

    def __init__(self, **flags):
        self.port = free_port()
        args = [sys.executable, PLANT, "--port", str(self.port), "--speed", str(SPEED)]
        for key, value in flags.items():
            args += ["--" + key.replace("_", "-"), str(value)]
        self.process = subprocess.Popen(args, stdout=subprocess.DEVNULL,
                                        stderr=subprocess.DEVNULL, env=clean_env())
        deadline = time.time() + 10
        while time.time() < deadline:
            try:
                get(self.url + "/energy", timeout=1.0)
                return
            except (urllib.error.URLError, OSError):
                time.sleep(0.1)
        raise AssertionError("plant_sim did not answer on " + self.url)

    @property
    def url(self):
        return "http://127.0.0.1:%d" % self.port

    def clock(self):
        return get(self.url + "/clock")["sim_clock_s"] / 3600.0

    def stop(self):
        self.process.terminate()
        try:
            self.process.wait(timeout=5)
        except subprocess.TimeoutExpired:
            self.process.kill()


class DayCycleTest(unittest.TestCase):
    def setUp(self):
        STATE["snapshot"] = {"pv_w": 0.0, "load_w": 100.0, "battery_soc": 20.0}
        STATE["status"] = 200
        STATE["requests"] = []
        # A low starting SOC can absorb up to 800 W before either floor opens.
        self.plant = PlantSim(seed=11, start_hour=6.5, front_at=13.0,
                              front_dur=3600, start_soc=20, peak_pv=1500)
        self.addCleanup(self.plant.stop)
        self.text = Stub(tagged_upstream("text"))
        self.voice = Stub(tagged_upstream("voice"))
        self.addCleanup(self.text.close)
        self.addCleanup(self.voice.close)
        channels = {
            "text": {"base": self.text.url + "/v1", "capability": "text"},
            "voice": {"base": self.voice.url + "/v1", "capability": "voice"},
        }
        env = {
            "POLICY_JSON": json.dumps(POLICY),
            "CHANNELS_JSON": json.dumps(channels),
            "MODEL_VOICE": "voice:haru",
            "ENERGY_TTL": "0.5",
            "ENERGY_STALE_MAX": "120",
        }
        self.gate = self.make_gate(env)

    def make_gate(self, extra_env):
        gate = Gate(self.plant.url, self.text.url, extra_env)
        self.addCleanup(gate.close)
        return gate

    # ------------------------------------------------------------- helpers

    def surplus(self):
        power = get(self.gate.url + "/power")
        return power["decision"]["surplus_w"], power

    def wait_for(self, predicate, deadline_hour, what):
        """Poll until the plant crosses into a regime, or fail with context."""
        samples = []
        while self.plant.clock() < deadline_hour:
            surplus, power = self.surplus()
            samples.append((round(self.plant.clock(), 2), surplus, power["decision"]["tier"]))
            if predicate(surplus, power):
                return
            time.sleep(0.3)
        self.fail("never saw %s before %.1f h; tail: %s"
                  % (what, deadline_hour, samples[-8:]))

    def session(self):
        return self.gate.request("/v1/session", {"capability": "voice"})

    # ------------------------------------------------------------- the day

    def test_the_day_walks_the_budget(self):
        # 1. dark early morning: refuse, and say so honestly
        surplus, _ = self.surplus()
        self.assertLess(surplus, POLICY["small_threshold_w"])
        status, _h, _b = self.gate.post({"model": "x", "messages": [{"role": "user", "content": "hi"}]})
        self.assertEqual(status, 503)
        status, _h, _b = self.session()
        self.assertEqual(status, 503)

        # 2. the morning crossing: text is allowed before voice may start
        self.wait_for(lambda s, p: p["decision"]["allowed"], 11.6,
                      "first allowed text decision")
        # voice must not be grantable yet (surplus < 300 W at the crossing)
        surplus, _ = self.surplus()
        if surplus < POLICY["voice_min_surplus_w"]:
            status, _h, _b = self.session()
            self.assertEqual(status, 503)

        # 3. late morning: surplus covers a session; grant it
        self.wait_for(lambda s, p: s >= POLICY["voice_min_surplus_w"] + 40,
                      12.2, "surplus for a voice session")
        status, _h, grant = self.session()
        self.assertEqual(status, 200)
        self.assertTrue(grant["base_url"].startswith(self.voice.url))
        grant_id = grant["grant_id"]

        # 4. the lunch front rolls in: renew revokes instead of dragging
        self.wait_for(lambda s, p: s < POLICY["voice_min_surplus_w"] - 40,
                      13.6, "the front dropping surplus below the voice floor")
        status, _h, body = self.gate.request("/v1/session/renew", {"grant_id": grant_id})
        self.assertEqual(status, 410)
        self.assertIn("revoked", body["error"]["message"])

        # 5. the slot is free and the afternoon grants again
        self.wait_for(lambda s, p: s >= POLICY["voice_min_surplus_w"] + 40,
                      15.1, "recovered surplus after the front")
        status, _h, second = self.session()
        self.assertEqual(status, 200)
        status, _h, _body = self.gate.request("/v1/session/end",
                                              {"grant_id": second["grant_id"]})
        self.assertTrue(status == 200 and _body is not None)

    def test_a_silent_exporter_revokes_mid_grant(self):
        # grant while the sun is high, then the exporter dies
        self.plant.stop()  # clock jumps ahead are fine: we only need one window
        # restart later in the day with a short stale window so 410 is quick
        self.plant = PlantSim(seed=11, start_hour=11.5, start_soc=45, peak_pv=800)
        env = {"POLICY_JSON": json.dumps(POLICY),
               "CHANNELS_JSON": json.dumps({
                   "text": {"base": self.text.url + "/v1", "capability": "text"},
                   "voice": {"base": self.voice.url + "/v1", "capability": "voice"}}),
               "MODEL_VOICE": "voice:haru",
               "ENERGY_TTL": "0.5", "ENERGY_STALE_MAX": "3"}
        gate = self.make_gate(env)
        deadline = time.time() + 30
        status = 503
        while time.time() < deadline:
            status, _h, grant = gate.request("/v1/session", {"capability": "voice"})
            if status == 200:
                break
            time.sleep(0.5)
        self.assertEqual(status, 200, "no grant before the exporter died")
        grant_id = grant["grant_id"]

        # kill the exporter: the renew fails closed, not "last known good"
        self.plant.stop()
        time.sleep(4.5)  # past ENERGY_STALE_MAX (3 s) with TTL 0.5 s
        status, _h, body = gate.request("/v1/session/renew", {"grant_id": grant_id})
        self.assertEqual(status, 410)
        self.assertIn("stale", body["error"]["message"])


if __name__ == "__main__":
    unittest.main()
