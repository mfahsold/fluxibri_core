"""Tests for the optional DeskDive desktop bridge (no binary required)."""

from __future__ import annotations

import json
import os
from pathlib import Path
import stat
import tempfile
import unittest
from unittest import mock

from fluxibri import desktop


class DesktopConfigTest(unittest.TestCase):
    def test_config_routes_brain_through_powergate_and_keeps_other_roles_local(self):
        text = desktop.config_text("http://127.0.0.1:8091/v1/", "fleet")
        self.assertIn(desktop.CONFIG_MARKER, text)
        self.assertIn('endpoint = "http://127.0.0.1:8091/v1"', text)
        self.assertIn('model = "fleet"', text)
        self.assertIn('brain = { provider = "powergate", model = "fleet" }', text)
        self.assertIn('speech = "disabled"', text)
        self.assertIn('decide = "local"', text)
        self.assertIn('motor = "direct"', text)
        self.assertIn('verify = "os"', text)
        self.assertIn('X-Job-Class = "interactive"', text)
        self.assertNotIn("api_key", text)
        self.assertNotIn("api.deepseek", text)

    def test_write_config_is_private_and_does_not_clobber_without_force(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "state" / "deskdive.toml"
            written = desktop.write_config(path, gate_url="http://127.0.0.1:8091")
            self.assertEqual(written, path)
            self.assertEqual(stat.S_IMODE(path.stat().st_mode), 0o600)
            self.assertIn('endpoint = "http://127.0.0.1:8091/v1"', path.read_text())
            with self.assertRaises(desktop.DesktopError):
                desktop.write_config(path, gate_url="http://127.0.0.1:9191")
            desktop.write_config(path, gate_url="http://127.0.0.1:9191", force=True)
            self.assertIn('endpoint = "http://127.0.0.1:9191/v1"', path.read_text())
            desktop.ensure_config(path, gate_url="http://127.0.0.1:9291")
            self.assertIn('endpoint = "http://127.0.0.1:9191/v1"', path.read_text())

    def test_ensure_config_creates_a_missing_file(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "deskdive.toml"
            self.assertEqual(desktop.ensure_config(path, gate_url="http://127.0.0.1:8091"), path)
            self.assertTrue(path.exists())
            self.assertEqual(stat.S_IMODE(path.stat().st_mode), 0o600)

    def test_invalid_gate_url_is_rejected(self):
        with self.assertRaises(ValueError):
            desktop.config_text("file:///tmp/gate")


class DesktopBinaryTest(unittest.TestCase):
    def test_find_binary_uses_desktive_bin_only_when_executable(self):
        with tempfile.TemporaryDirectory() as tmp:
            binary = Path(tmp) / "deskdive"
            binary.write_text("#!/bin/sh\nexit 0\n", encoding="utf-8")
            source = Path(tmp) / "source.toml"
            source.write_text("version = 1\n", encoding="utf-8")
            binary.chmod(0o755)
            with mock.patch.dict(os.environ, {"DESKDIVE_BIN": str(binary)}, clear=False):
                self.assertEqual(desktop.find_binary(), str(binary))
            with mock.patch.dict(os.environ, {"DESKDIVE_BIN": str(source)}, clear=False):
                self.assertIsNone(desktop.find_binary())

    def test_status_normalises_binary_checks_and_power(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "deskdive.toml"
            desktop.write_config(path, gate_url="http://127.0.0.1:8091")
            calls = []

            def response(command, **kwargs):
                calls.append(command)
                class Result:
                    returncode = 0
                    stderr = ""
                    stdout = ""
                result = Result()
                if "--version" in command:
                    result.stdout = "deskdive 0.4.2\n"
                elif "doctor" in command:
                    result.stdout = json.dumps({"status": "ok", "checks": []})
                elif "daemon" in command:
                    result.stdout = json.dumps({"ok": False, "error": "unavailable"})
                elif "session" in command:
                    result.stdout = json.dumps({"ok": False, "error": "unavailable"})
                return result

            power = {"reachable": True, "mode": "on", "decision": {
                "allowed": True, "tier": "small", "surplus_w": 200.0,
                "reason": "surplus covers the small model"},
                "voice": {"allowed": True, "seconds": 120}}
            with mock.patch.object(desktop, "find_binary", return_value="/opt/deskdive"), \
                    mock.patch.object(desktop.subprocess, "run", side_effect=response), \
                    mock.patch.object(desktop.PowerClient, "status", return_value=power):
                snapshot = desktop.status(config=path, include_power=True)
            self.assertTrue(snapshot["installed"])
            self.assertEqual(snapshot["version"], "0.4.2")
            self.assertEqual(snapshot["doctor"]["status"], "ok")
            self.assertFalse(snapshot["daemon"]["ok"])
            self.assertTrue(snapshot["power"]["decision"]["allowed"])
            joined = " ".join(" ".join(call) for call in calls)
            self.assertIn("--config %s doctor --json" % path, joined)
            self.assertIn("daemon status --json", joined)
            self.assertIn("session status --json", joined)

    def test_mcp_config_uses_the_fluxibri_wrapper_and_headless_default(self):
        with tempfile.TemporaryDirectory() as tmp:
            binary = Path(tmp) / "deskdive"
            binary.write_text("#!/bin/sh\nexit 0\n", encoding="utf-8")
            binary.chmod(0o755)
            path = Path(tmp) / "deskdive.toml"
            with mock.patch.dict(os.environ, {"DESKDIVE_BIN": str(binary)}, clear=False):
                argv = desktop.mcp_argv(config=path)
                self.assertIn("mcp", argv)
                self.assertIn("--headless", argv)
                self.assertIn(str(path), argv)
                block = desktop.mcp_config(path)
                self.assertEqual(block["mcpServers"]["fluxibri-desktop"]["command"],
                                 "fluxibri")
                self.assertEqual(block["mcpServers"]["fluxibri-desktop"]["args"],
                                 ["desktop", "mcp", "--headless", "--config", str(path)])
                launched = desktop.launch_argv("run", ["--text-only"], config=path)
                self.assertEqual(launched[0], str(binary))
                self.assertIn("--config", launched)
                self.assertEqual(launched[-2:], ["run", "--text-only"])


if __name__ == "__main__":
    unittest.main()
