import os
from pathlib import Path
import tempfile
import unittest
from unittest import mock

from fluxibri import gate_config as config, network, network_profile as profile


class NetworkTest(unittest.TestCase):
    def setUp(self):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        self.path = Path(directory.name) / "network.json"
        environment = mock.patch.dict(os.environ, {"FLUXIBRI_NETWORK_CONFIG": str(self.path)})
        environment.start()
        self.addCleanup(environment.stop)
        self.settings = {"mode": "tailscale", "hosts": {"pi.local": "100.80.32.11",
                                                        "meter.local": "fd7a:115c:a1e0::3"}}

    def test_gate_and_voice_share_profile_without_moving_loopback(self):
        network.save(self.settings)
        gate = config.load({
            "ENERGY_ENDPOINT": "http://meter.local:9123/energy",
            "UPSTREAM_BASE": "http://pi.local:8080/v1",
        }, network_path=self.path)
        self.assertEqual(gate.upstream, "http://100.80.32.11:8080/v1")
        self.assertEqual(gate.endpoint, "http://[fd7a:115c:a1e0::3]:9123/energy")
        self.assertEqual(gate.bind, "127.0.0.1")
        base = {"gate_url": "http://127.0.0.1:8091", "asr_url": "http://pi.local:8086/asr",
                "tts_profiles": {"quality": {"url": "http://pi.local:8085/tts", "model": "tts"},
                                 "economy": {"url": "http://127.0.0.1:8085/tts", "model": "tts"}}}
        with mock.patch.object(network, "_gate", return_value=gate.network_profile):
            runtime = network.voice_runtime(base, base["gate_url"])
        self.assertEqual(runtime["asr_url"], "http://100.80.32.11:8086/asr")
        self.assertEqual(runtime["tts_profiles"]["quality"]["url"], "http://100.80.32.11:8085/tts")
        self.assertEqual(runtime["tts_profiles"]["economy"], base["tts_profiles"]["economy"])
        self.assertEqual(base["asr_url"], "http://pi.local:8086/asr")

    def test_saved_settings_have_private_permissions_and_invalid_save_preserves_previous(self):
        network.save(self.settings)
        self.assertEqual(self.path.stat().st_mode & 0o777, 0o600)
        for malformed in [{"localhost": "100.90.10.1"}, {"pi.local": "1.1.1.1"},
                          {"pi.local": "web.tailnet.ts.net"}, {"pi.local": "100.90.10.1:8080"}]:
            with self.subTest(malformed=malformed), self.assertRaises(ValueError):
                network.save({"mode": "tailscale", "hosts": malformed})
        self.assertEqual(network.settings(), self.settings)

    def test_pending_profile_and_unreachable_worker_are_distinct(self):
        network.save(self.settings)
        replies = {"mode": "lan", "revision": "old"}
        peers = {"Peer": {"a": {"TailscaleIPs": ["100.80.32.11"], "Online": False}}}
        with mock.patch.object(network, "_gate", side_effect=[replies, {"channels": []}]), \
                mock.patch.object(network, "_tailscale_status", return_value=(peers, "running")), \
                mock.patch("fluxibri.fleet.resident_connections",
                           return_value={"pi": (False, "pi.local", 8080)}):
            result = network.check("http://127.0.0.1:8091")
        self.assertFalse(result["ok"])
        self.assertEqual({row["lan"]: row["state"] for row in result["peers"]}["pi.local"], "offline")
        self.assertEqual(result["workers_down"], ["pi"])
        self.assertIn("waiting to be applied", result["message"])
        self.assertIn("Worker ports unavailable", result["message"])

    def test_apply_refuses_to_interrupt_existing_work(self):
        network.save(self.settings)
        with mock.patch.object(network.sys, "platform", "darwin"), \
                mock.patch.object(network, "_gate", side_effect=[{}, {"voice_busy": True}]), \
                mock.patch.object(network.subprocess, "run") as run:
            with self.assertRaisesRegex(ValueError, "serving work"):
                network.apply("http://127.0.0.1:8091")
        run.assert_not_called()

    def test_tailscale_status_forces_cli_mode_even_without_a_terminal(self):
        response = mock.Mock(stdout=b'{"BackendState":"Running"}', returncode=0)
        with mock.patch.object(network.shutil, "which", return_value="/fixture/tailscale"), \
                mock.patch.object(network.os, "access", return_value=True), \
                mock.patch.object(network.subprocess, "run", return_value=response) as run:
            data, state = network._tailscale_status()
        self.assertEqual((data["BackendState"], state), ("Running", "running"))
        self.assertEqual(run.call_args.kwargs["env"]["TAILSCALE_BE_CLI"], "1")

    def test_tailnet_transport_uses_a_direct_no_redirect_opener(self):
        for url in ("http://100.80.32.11:8080/v1", "http://127.0.0.1:8091/power", "http://192.168.1.20:8080/v1"):
            with self.subTest(url=url), \
                    mock.patch.object(profile.urllib.request, "build_opener") as create, \
                    mock.patch.object(profile.urllib.request, "urlopen") as normal:
                profile.open_endpoint(url, timeout=1)
            proxy, redirect, _https = create.call_args.args
            self.assertEqual(proxy.proxies, {})
            self.assertIsInstance(redirect, profile.NoRedirects)
            normal.assert_not_called()
