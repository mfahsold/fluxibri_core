#!/usr/bin/env python3
"""The Pi TTS worker's release pin and small local text helpers.

The worker runs on another host; these tests use its source and standard
library only, so CI never needs the Pi, ONNX Runtime, torch or model weights.
"""
import ast
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import os
from pathlib import Path
import re
import shlex
import subprocess
from tempfile import TemporaryDirectory
from threading import Thread
import unittest
from unittest import mock

ROOT = Path(__file__).resolve().parents[1]
WORKER = ROOT / "deploy/hosts/pi5/pi-tts.py"
INSTALLER = ROOT / "scripts/install_pi_tts.sh"


def load_text_helpers():
    """Execute only the worker's dependency-free sentence helpers."""
    tree = ast.parse(WORKER.read_text(encoding="utf-8"))
    wanted = {"_SENTENCE_END", "_NOT_AN_END", "finished", "sentences"}
    body = []
    for node in tree.body:
        names = []
        if isinstance(node, ast.FunctionDef):
            names = [node.name]
        elif isinstance(node, ast.Assign):
            names = [target.id for target in node.targets
                     if isinstance(target, ast.Name)]
        if any(name in wanted for name in names):
            body.append(node)
    namespace = {"re": re}
    exec(compile(ast.Module(body=body, type_ignores=[]), str(WORKER), "exec"),
         namespace)
    return namespace


class PiTtsReleaseTests(unittest.TestCase):
    def test_worker_pins_current_code_and_speech_model(self):
        source = WORKER.read_text(encoding="utf-8")
        self.assertIn("v0.1.2", source)
        self.assertIn("v0.1.1", source)
        # v0.1.2 has no base-model asset; v0.1.1's ONNX is still current.
        installer = INSTALLER.read_text(encoding="utf-8")
        self.assertIn('CODE_TAG="v0.1.2"', installer)
        self.assertIn('MODEL_TAG="v0.1.1"', installer)
        self.assertIn(
            "2820b4238ee9ac6a62684e3a4a4496c9c9d78b24c3f24993dc0e793029d3be74",
            installer)

    def test_onnx_worker_does_not_import_training_helpers(self):
        source = WORKER.read_text(encoding="utf-8")
        # tiny_voca.__init__ imports torch; the worker must load text as a
        # namespace package and must not import tiny_voca.infer's CLI/training
        # helpers. torch is imported only when Vocos is enabled.
        self.assertIn('sys.modules["tiny_voca"] = _pkg', source)
        self.assertNotIn("from tiny_voca.infer", source)
        self.assertIn("    import torch\n", source)

    def test_health_reports_code_model_and_post_filter(self):
        source = WORKER.read_text(encoding="utf-8")
        self.assertIn('"version": VERSION', source)
        self.assertIn('"model_sha256"', source)
        self.assertIn('"vocos"', source)

    def test_voice_cpu_session_disables_onnx_spin_waits(self):
        source = WORKER.read_text(encoding="utf-8")
        self.assertIn(
            'SESSION_OPTIONS.add_session_config_entry("session.intra_op.allow_spinning", "0")',
            source)
        self.assertIn("sess_options=SESSION_OPTIONS", source)

    def test_vocos_is_default_and_can_be_switched_off(self):
        source = WORKER.read_text(encoding="utf-8")
        self.assertIn('os.environ.get("TINY_VOCA_VOCOS", "big")', source)
        self.assertIn('("big", "small")', source)
        self.assertIn('("", "off", "none", "0", "false")', source)
        service = (ROOT / "deploy/hosts/pi5/pi-tts.service.template").read_text()
        self.assertIn("Environment=TINY_VOCA_VOCOS=big", service)

    def test_vocos_filter_assets_are_pinned_by_digest(self):
        installer = INSTALLER.read_text(encoding="utf-8")
        self.assertIn(
            "0ffd6cd0078dc1bff4e6bc3ac1f5e31d4a981df7458beec5902787ee03035e03",
            installer)
        self.assertIn(
            "e8a72c5d43f00c534049eb73a1c3602e4368e7309684005c45d3dd9193c1fedd",
            installer)

    def test_local_sentence_split_matches_the_pinned_rules(self):
        helpers = load_text_helpers()
        for text, expected in [
            ("Das Haus spricht. Es ist 18:30 Uhr.",
             ["Das Haus spricht.", "Es ist 18:30 Uhr."]),
            ("Am 3. Mai um 18:30 Uhr.", ["Am 3. Mai um 18:30 Uhr."]),
            ("Dr. Müller kommt. Danach geht er.",
             ["Dr. Müller kommt.", "Danach geht er."]),
            ("Das ist z. B. gut. Wirklich?",
             ["Das ist z. B. gut.", "Wirklich?"]),
            ("Hallo, wie geht es dir", ["Hallo, wie geht es dir."]),
        ]:
            self.assertEqual(
                helpers["sentences"](helpers["finished"](text)), expected)

    def test_installer_is_shell_syntax_clean(self):
        # os.system, not subprocess.run: other test modules patch
        # subprocess.Popen globally, which breaks run's context manager.
        self.assertEqual(os.system("bash -n " + shlex.quote(str(INSTALLER))), 0)

    def test_installer_shares_the_vision_proxy_path(self):
        installer = INSTALLER.read_text(encoding="utf-8")
        self.assertIn('ON_DEMAND_PROXY="/opt/npu-vision/on_demand.py"', installer)
        self.assertIn('install -D -o root -g root -m 0644 "$repo/workers/on_demand.py" "$ON_DEMAND_PROXY"', installer)
        template = (ROOT / "deploy/hosts/pi5/pi-tts.service.template").read_text(encoding="utf-8")
        self.assertIn("/opt/npu-vision/fluxibri-on-demand", template)
        self.assertNotIn("fluxibri-on-demand.py", template)

    def test_installer_rejects_port_without_room_for_backend(self):
        with TemporaryDirectory() as directory:
            result = self.run_installer(directory, "--dry-run", TINY_VOCA_PORT="55536")
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("55535", result.stderr)

    def run_installer(self, directory, argument, *, installed="", **settings):
        stub = Path(directory) / "systemctl"
        stub.write_text('#!/bin/sh\n[ "$1" = show ] || exit 99\nprintf "%s\\n" "$TEST_UNIT"\n')
        stub.chmod(0o755)
        return subprocess.run(["bash", str(INSTALLER), argument], capture_output=True, text=True,
                              env={"PATH": str(directory) + os.pathsep + os.defpath,
                                   "TEST_UNIT": installed, **settings}, timeout=8)

    def test_installer_renders_custom_home_owner_and_port_into_the_unit(self):
        with TemporaryDirectory() as directory:
            custom = str(Path(directory) / "voice 75% $small")
            result = self.run_installer(directory, "--dry-run", TINY_VOCA_HOME=custom,
                                        FLUXIBRI_USER="tts-test", TINY_VOCA_PORT="18085")
            self.assertEqual(result.returncode, 0, result.stderr)
            self.assertFalse(Path(custom).exists())
            self.assertIn("/opt/npu-vision/fluxibri-on-demand", result.stdout)
            self.assertNotIn("$TINY_VOCA_HOME/fluxibri-on-demand.py", result.stdout)
            self.assertIn("--backend-port %d" % (int("18085") + 10000), result.stdout)
            self.assertIn("fluxibri-pi-tts.py", result.stdout)
        escaped = custom.replace("%", "%%")
        self.assertIn(f'Environment="TINY_VOCA_HOME={escaped}"', result.stdout)
        self.assertIn("User=tts-test\n", result.stdout)
        self.assertIn("Group=tts-test\n", result.stdout)
        self.assertIn("Environment=TINY_VOCA_PORT=18085\n", result.stdout)
        self.assertIn("# Health check: http://127.0.0.1:18085/health", result.stdout)

    def test_installer_health_follows_installed_port_and_accepts_small_filter(self):
        class Health(BaseHTTPRequestHandler):
            def do_GET(self):
                if self.path != "/health":
                    return self.send_error(404)
                raw = json.dumps({"status": "ok", "model": "tiny-voca-de", "version": {
                    "code": "v0.1.2", "model": "v0.1.1", "vocos": "small"}}).encode()
                self.send_response(200)
                self.end_headers()
                self.wfile.write(raw)

            def log_message(self, _format, *_args):
                pass

        # macOS ephemeral ports can exceed the installer's supported public range.
        with TemporaryDirectory() as directory, ThreadingHTTPServer(("127.0.0.1", 0), Health) as server:
            thread = Thread(target=server.serve_forever, kwargs={"poll_interval": 0.02}, daemon=True)
            thread.start()
            port = server.server_port
            installed = 'User=tts-test\nEnvironment="TINY_VOCA_HOME=/var/lib/voice data" TINY_VOCA_PORT=18085'
            try:
                health = self.run_installer(directory, "--check", installed=installed,
                                            FLUXIBRI_TTS_URL=f"http://127.0.0.1:{port}/health")
                plan = self.run_installer(directory, "--dry-run", installed=installed)
            finally:
                server.shutdown()
                thread.join()
        self.assertEqual(health.returncode, 0, health.stderr)
        self.assertEqual(json.loads(health.stdout)["version"]["vocos"], "small")
        self.assertEqual(plan.returncode, 0, plan.stderr)
        self.assertIn("TINY_VOCA_PORT=18085", plan.stdout)
        self.assertIn('Environment="TINY_VOCA_HOME=/var/lib/voice data"', plan.stdout)
        self.assertIn("User=tts-test\n", plan.stdout)

    def test_invalid_installer_settings_fail_before_an_install(self):
        with TemporaryDirectory() as directory:
            result = self.run_installer(directory, "--dry-run", TINY_VOCA_PORT="65536")
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("TINY_VOCA_PORT", result.stderr)

    def test_worker_listener_uses_the_port_set_by_its_service(self):
        tree = ast.parse(WORKER.read_text(encoding="utf-8"))
        listener = mock.Mock()
        handler = object()
        env = mock.Mock(environ={"TINY_VOCA_PORT": "18085"})
        code = compile(ast.Module(body=[tree.body[-1]], type_ignores=[]), str(WORKER), "exec")
        exec(code, {"__name__": "__main__", "os": env, "ThreadingHTTPServer": listener, "Handler": handler})
        listener.assert_called_once_with(("0.0.0.0", 18085), handler)
        listener.return_value.serve_forever.assert_called_once()


if __name__ == "__main__":
    unittest.main()
