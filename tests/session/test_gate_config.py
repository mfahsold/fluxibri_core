"""Unit tests for the thin Rust Powergate CLI bridge (`fluxibri/gate_config.py`)."""

from __future__ import annotations

import json
import os
from pathlib import Path
import tempfile
import unittest
from unittest import mock

from fluxibri import gate_config


class GateConfigBridgeTest(unittest.TestCase):
    def test_load_is_env_only_and_materializes_channels_aliases_and_swarm(self):
        channels = {
            "mac-text": {
                "base": "http://127.0.0.1:8090/v1",
                "capability": "text",
                "default": True,
                "draw_w": 35.0,
                "max_inflight": 1,
                "models": ["gemma-12b"],
                "family": "gemma",
                "accelerator": "apple",
                "size_class": "large",
                "params": {"chat_template_kwargs": {"enable_thinking": False}},
            },
            "gpu-text": {
                "base": "http://gpu.local:8188/v1",
                "capability": "text",
                "host_group": "gpu-box",
                "draw_w": 180.0,
                "max_inflight": 2,
                "on_demand": True,
                "models": ["qwen-35b"],
            },
            "pi-voice": {
                "base": "http://pi.local:8085",
                "capability": "voice",
                "io_host_group": "pi",
                "draw_w": 10.0,
            },
        }
        pools = {"aliases": {"code": [{"model": "gpu-text:qwen-35b", "quality_rank": 0}]}}
        # Ambient env vars must never leak into deterministic gate_config.load().
        with mock.patch.dict(os.environ, {"POWERGATE_PORT": "19999", "POWERGATE_MODE": "on"}):
            settings = gate_config.load({
                "POWERGATE_MODE": "off",
                "CHANNELS_JSON": json.dumps(channels),
                "MODEL_SMALL": "gpu-text:qwen-35b",
                "MODEL_LARGE": "mac-text:gemma-12b",
                "VOICE_ALIAS": "pi-voice:chain",
                "MODEL_POOLS_JSON": json.dumps(pools),
            })
        self.assertEqual(settings.port, 8091)
        self.assertEqual(settings.mode, "off")
        self.assertEqual(settings.default_channel().name, "mac-text")
        self.assertEqual(settings.upstream, "http://127.0.0.1:8090/v1")
        self.assertEqual(settings.channels["pi-voice"].physical_group, "local")
        self.assertEqual(settings.channels["pi-voice"].io_host_group, "pi")
        self.assertEqual(settings.channels["mac-text"].params,
                         {"chat_template_kwargs": {"enable_thinking": False}})
        self.assertEqual(settings.channels["mac-text"].family, "gemma")
        self.assertEqual(settings.channels["mac-text"].max_slots, 1)
        self.assertIn("code", settings.model_aliases)
        self.assertTrue(settings.model_aliases["code"].ordered)
        self.assertEqual([m.model for m in settings.swarm_members()],
                         ["mac-text:gemma-12b", "gpu-text:qwen-35b"])

    def test_default_models_are_generic_tier_placeholders(self):
        self.assertEqual(gate_config.DEFAULT_MODELS, {"small": "small", "large": "large"})
        self.assertEqual(gate_config.DEFAULTS["MODEL_SMALL"], "small")
        self.assertEqual(gate_config.DEFAULTS["MODEL_LARGE"], "large")
        settings = gate_config.load({"POWERGATE_MODE": "off"})
        self.assertEqual(settings.models, {"small": "small", "large": "large"})

    def test_invalid_config_and_missing_binary_fail_closed(self):
        with self.assertRaises(gate_config.ConfigError) as caught:
            gate_config.load({"POWERGATE_PORT": "not-a-port", "POWERGATE_MODE": "off"})
        self.assertTrue(any("POWERGATE_PORT must be a number" in p for p in caught.exception.problems))

        with mock.patch.dict(os.environ, {"FLUXIBRI_GATE_BIN": "/nonexistent/fluxibri-gate"}):
            with self.assertRaises(gate_config.ConfigError):
                gate_config.gate_binary()

    def test_network_override_rewrites_lan_endpoints(self):
        with tempfile.TemporaryDirectory() as tmp:
            net = Path(tmp) / "network.json"
            net.write_text(json.dumps({
                "mode": "tailscale",
                "hosts": {"meter.local": "100.80.32.10"},
            }), encoding="utf-8")
            settings = gate_config.load({
                "POWERGATE_MODE": "on",
                "ENERGY_ENDPOINT": "http://meter.local:9102/energy",
            }, network_path=net)
        self.assertEqual(settings.endpoint, "http://100.80.32.10:9102/energy")
        self.assertEqual(settings.network_profile["mode"], "tailscale")
        self.assertTrue(settings.network_profile["revision"])

    def test_eval_policy_and_eval_fleet_batch_and_persistent_evaluator(self):
        rows = gate_config.eval_policy_batch([
            {"payload": {"pv_w": 1100, "load_w": 100, "battery_soc": 50, "extra": 1}},
            {"signals": {"pv_w": 1100, "load_w": 100, "battery_soc": 50}, "stale": True},
        ])
        self.assertEqual(len(rows), 2)
        self.assertTrue(rows[0]["ok"])
        self.assertEqual(rows[0]["rank"], [3, 3, 1, 1])
        self.assertEqual(rows[0]["warnings"], ["unused keys: extra"])
        self.assertEqual(rows[1]["rank"], [0, 0, 0, 0])

        with gate_config.PolicyEvaluator() as ev:
            reply = ev.evaluate({"signals": {"pv_w": 0, "load_w": 120, "battery_soc": 0}})
        self.assertFalse(reply["decision"]["allowed"])

        fleet = gate_config.eval_fleet_batch([{
            "request": {"isImage": False, "metered": False, "single": False,
                        "availableW": 0, "reservedW": 0, "anyActive": False, "ordered": False},
            "workers": [{"id": 7, "hostGroup": 0, "capabilityOk": True, "online": True,
                         "activeSlots": 0, "maxSlots": 2, "drawW": 40, "additionalW": 40,
                         "onDemand": False, "backendRunning": True, "hostImageBusy": False,
                         "hostVoiceYield": False, "hostAnyBusy": False, "qualityRank": 0,
                         "latencyBucket": 0}],
            "maxCap": 4,
            "includeOnDemand": True,
        }])
        self.assertEqual(fleet, [{"selected": 7, "autoWorkers": 2}])


if __name__ == "__main__":
    unittest.main()
