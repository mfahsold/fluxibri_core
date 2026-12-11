#!/usr/bin/env python3
"""The Pi TTS worker's release pin and small local text helpers.

The worker runs on another host; these tests use its source and standard
library only, so CI never needs the Pi, ONNX Runtime, torch or model weights.
"""
import ast
import os
from pathlib import Path
import re
import shlex
import unittest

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
        service = (ROOT / "deploy/hosts/pi5/pi-tts.service").read_text()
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


if __name__ == "__main__":
    unittest.main()
