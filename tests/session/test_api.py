"""Session control API tests for models.* RPCs and streaming benchmark progress."""

from __future__ import annotations

import json
from pathlib import Path
import socket
import tempfile
import threading
import unittest
from unittest.mock import patch

from fluxibri import config as user_config
from fluxibri import models_ctl
from fluxibri.api import ApiError, ControlClient, ControlServer
from fluxibri.service import SessionService


class ModelsApiRpcTests(unittest.TestCase):
    def setUp(self):
        # Keep Unix socket path short for macOS's 104-byte sun_path limit.
        self._tmp = tempfile.TemporaryDirectory(dir="/tmp", prefix="fx-api-")
        self.root = Path(self._tmp.name)
        self.cfg_path = self.root / "config.json"
        self.cfg_path.write_text(json.dumps(user_config.default_config()), encoding="utf-8")
        self.sock_path = self.root / "s.sock"
        self.service = SessionService(
            user_config.repo_root(),
            config_path=self.cfg_path,
            runtime_dir=self.root / "run",
            state_dir=self.root / "state",
            power_required=False,
        )
        self.server = ControlServer(self.sock_path, self.service)
        self.thread = threading.Thread(target=self.server.serve_forever, kwargs={"poll_interval": 0.05}, daemon=True)
        self.thread.start()
        self.client = ControlClient(self.sock_path, timeout=5.0)

    def tearDown(self):
        self.server.shutdown()
        self.server.server_close()
        self.service.shutdown()
        self._tmp.cleanup()

    def test_capabilities_advertises_models_settings(self):
        caps = self.client.call("system.capabilities")
        self.assertTrue(caps.get("models_settings"))

    def test_models_inventory_and_history_rpcs(self):
        sample_inv = {
            "gate_reachable": True,
            "gate_mode": "on",
            "power_source": "simulated",
            "busy": False,
            "busy_reason": "",
            "tiers": {"small": "edge:m1", "large": "text:m2", "vision": "", "voice": ""},
            "client_prefs": {"runtime_model": "agent", "dossier_swarm_model": "swarm"},
            "channels": [],
            "aliases": {},
            "local_workers": [],
            "local_packs": [],
            "rollback_available": {"gate": False, "vision": False, "smolswarm": False, "unsloth": False},
            "summary": "Powergate on (simulated)",
        }
        sample_hist = {"runs": [], "rankings": {}, "proposed_aliases": {}, "summary": "No recorded benchmark runs yet."}
        with patch.object(models_ctl, "collect_inventory", return_value=sample_inv) as mock_inv, \
                patch.object(models_ctl, "benchmark_history", return_value=sample_hist) as mock_hist:
            inv = self.client.call("models.inventory")
            hist = self.client.call("models.benchmarks.history", limit=25)
        self.assertEqual(inv["gate_mode"], "on")
        self.assertEqual(hist["summary"], sample_hist["summary"])
        self.assertTrue(mock_inv.called)
        self.assertEqual(mock_hist.call_args.kwargs["limit"], 25)

        with self.assertRaises(ApiError) as ctx:
            self.client.call("models.inventory", extra=1)
        self.assertEqual(ctx.exception.code, "bad_request")

    def test_models_benchmark_streams_progress_frames_before_final_reply(self):
        def fake_bench(routes, *, profile, compare_thinking, gate_url, progress_cb):
            progress_cb("Warming up edge:m1…", 0, 2)
            progress_cb("Testing edge:m1…", 1, 2)
            progress_cb("Computing model rankings…", 2, 2)
            return {
                "run_id": "bench_test",
                "profile": profile,
                "recorded_path": "/tmp/benchmarks.jsonl",
                "results": [],
                "rankings": {},
                "proposed_aliases": {},
                "summary": "Benchmark bench_test (quick): 1/1 run(s) completed.",
            }

        with patch.object(models_ctl, "run_benchmark", side_effect=fake_bench):
            # 1) Raw socket verification of exact NDJSON progress frames
            frames = []
            with socket.socket(socket.AF_UNIX, socket.SOCK_STREAM) as raw:
                raw.settimeout(5.0)
                raw.connect(str(self.sock_path))
                req = {
                    "id": 7,
                    "method": "models.benchmark",
                    "params": {"routes": ["edge:m1"], "profile": "quick", "compare_thinking": False},
                }
                raw.sendall(json.dumps(req).encode("utf-8") + b"\n")
                with raw.makefile("rb") as stream:
                    while True:
                        line = stream.readline()
                        if not line:
                            break
                        frame = json.loads(line)
                        frames.append(frame)
                        if "ok" in frame:
                            break
            progress = [f for f in frames if f.get("event") == "benchmark.progress"]
            self.assertEqual(len(progress), 3)
            self.assertEqual(progress[0], {"id": 7, "event": "benchmark.progress", "text": "Warming up edge:m1…", "done": 0, "total": 2})
            self.assertEqual(progress[-1]["done"], 2)
            self.assertTrue(frames[-1]["ok"])
            self.assertEqual(frames[-1]["result"]["run_id"], "bench_test")

            # 2) ControlClient.call handles streaming progress transparently
            result = self.client.call("models.benchmark", routes=["edge:m1"], profile="quick")
            self.assertEqual(result["run_id"], "bench_test")

    def test_models_mutations_propagate_structured_errors_and_reload_config(self):
        with self.assertRaises(ApiError) as ctx:
            self.client.call("models.local.swap", service="vision", pack_id="mlx-community/demo", confirm=False)
        self.assertEqual(ctx.exception.code, "confirmation_required")

        with self.assertRaises(ApiError) as ctx:
            self.client.call("models.local.unload", port=8088)
        self.assertEqual(ctx.exception.code, "forbidden_port")

        with self.assertRaises(ApiError) as ctx:
            self.client.call("models.rollback", target="gate", confirm=False)
        self.assertEqual(ctx.exception.code, "confirmation_required")

        # Client preference update persists to config.json and reloads sessiond effective config.
        def fake_save_apply(**kwargs):
            user_config.save_client_route_prefs(kwargs["client_prefs"], path=kwargs["config_path"])
            return {"ok": True, "applied": False, "rolled_back": False, "warning": "", "inventory": {}}

        with patch.object(models_ctl, "save_and_apply_routing", side_effect=fake_save_apply):
            reply = self.client.call(
                "models.routing.save_apply",
                client_prefs={"runtime_model": "fleet"},
                apply=False,
            )
        self.assertTrue(reply["ok"])
        eff = self.client.call("config.effective")
        self.assertEqual(eff["runtime"]["model"], "fleet")


if __name__ == "__main__":
    unittest.main()
