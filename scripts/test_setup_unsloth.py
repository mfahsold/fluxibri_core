import os
from pathlib import Path
import plistlib
import tempfile
import unittest
from unittest import mock

import setup


class UnslothInstallTest(unittest.TestCase):
    def test_optional_unsloth_plist_renders_only_when_prepared_and_not_opted_out(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            fake_python = root / "python"
            fake_python.write_text("#!/bin/sh\n", encoding="utf-8")
            fake_python.chmod(0o755)
            plist = root / "com.fluxibri.unsloth.plist"
            log = root / "unsloth.log"
            args = mock.Mock(dry_run=False, no_start=True)
            with mock.patch.multiple(
                    setup, REPO=root, UNSLOTH_PYTHON=fake_python,
                    UNSLOTH_PLIST=plist, UNSLOTH_LOG=log,
                    PIXELART_PLIST=root / "pixelart.plist",
                    IMAGE_PLIST=root / "image.plist",
                    CODE_PLIST=root / "com.fluxibri.code.plist",
                    LEGACY_CODE_PLIST=root / "com.fluxibri.smolswarm.plist",
                    CODE_MODEL=root / "missing-code.gguf"), \
                    mock.patch.dict(os.environ, {"UNSLOTH_MODEL_NAME": "pilot-test",
                                                 "UNSLOTH_MAX_SEQ_LENGTH": "2048"},
                                    clear=False):
                os.environ.pop("FLUXIBRI_INSTALL_UNSLOTH", None)
                self.assertEqual(setup.install_local_workers(args), 0)
                record = plistlib.loads(plist.read_bytes())
                arguments = record["ProgramArguments"]
                self.assertIn("8099", arguments)
                self.assertIn("8299", arguments)
                self.assertIn("workers/unsloth-text/server.py",
                              " ".join(str(item) for item in arguments))
                self.assertIn("pilot-test", arguments)
                self.assertIn("2048", arguments)
                self.assertEqual(record["EnvironmentVariables"]["HF_HUB_OFFLINE"], "1")
                self.assertEqual(record["EnvironmentVariables"]["TRANSFORMERS_OFFLINE"], "1")
                plist.unlink()
                with mock.patch.dict(os.environ, {"FLUXIBRI_INSTALL_UNSLOTH": "0"}):
                    self.assertEqual(setup.install_local_workers(args), 0)
                self.assertFalse(plist.exists())

    def test_code_plist_install_retires_legacy_smolswarm_agent(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            fake_model = root / "models" / "smolswarm-9b" / "demo.gguf"
            fake_model.parent.mkdir(parents=True)
            fake_model.write_bytes(b"GGUF")
            code_plist = root / "com.fluxibri.code.plist"
            legacy_plist = root / "com.fluxibri.smolswarm.plist"
            legacy_plist.write_text("<plist/>", encoding="utf-8")
            args = mock.Mock(dry_run=False, no_start=False)
            run_calls = []
            boot_calls = []

            def fake_run(cmd, dry=False, check=True):
                run_calls.append(cmd)
                return mock.Mock(returncode=0)

            def fake_bootstrap(label, url, log, wait_s=30):
                boot_calls.append((label, url))
                return 0

            with mock.patch.multiple(
                    setup,
                    REPO=root,
                    PLIST_DIR=root,
                    UNSLOTH_PYTHON=root / "missing-python",
                    CODE_PLIST=code_plist,
                    CODE_LOG=root / "code.log",
                    CODE_MODEL=fake_model,
                    LEGACY_CODE_PLIST=legacy_plist), \
                    mock.patch.object(setup.shutil, "which", return_value="/opt/homebrew/bin/llama-server"), \
                    mock.patch.object(setup, "loaded", side_effect=lambda lbl: lbl == "com.fluxibri.smolswarm"), \
                    mock.patch.object(setup, "wait_for_unload", return_value=True), \
                    mock.patch.object(setup, "run", side_effect=fake_run), \
                    mock.patch.object(setup, "bootstrap_label", side_effect=fake_bootstrap):
                self.assertEqual(setup.install_local_workers(args), 0)

            record = plistlib.loads(code_plist.read_bytes())
            self.assertEqual(record["Label"], "com.fluxibri.code")
            self.assertIn("8095", record["ProgramArguments"])
            self.assertIn("8295", record["ProgramArguments"])
            self.assertFalse(legacy_plist.exists())
            self.assertTrue(any("bootout" in c and any("com.fluxibri.smolswarm" in p for p in c) for c in run_calls))
            self.assertEqual(boot_calls, [("com.fluxibri.code", "http://127.0.0.1:8095/healthz")])

            # Failure path: if legacy smolswarm refuses to unload, do not remove plist or start com.fluxibri.code.
            legacy_plist.write_text("<plist/>", encoding="utf-8")
            boot_calls.clear()
            with mock.patch.multiple(
                    setup,
                    REPO=root,
                    PLIST_DIR=root,
                    UNSLOTH_PYTHON=root / "missing-python",
                    CODE_PLIST=code_plist,
                    CODE_LOG=root / "code.log",
                    CODE_MODEL=fake_model,
                    LEGACY_CODE_PLIST=legacy_plist), \
                    mock.patch.object(setup.shutil, "which", return_value="/opt/homebrew/bin/llama-server"), \
                    mock.patch.object(setup, "loaded", side_effect=lambda lbl: lbl == "com.fluxibri.smolswarm"), \
                    mock.patch.object(setup, "wait_for_unload", return_value=False), \
                    mock.patch.object(setup, "run", side_effect=fake_run), \
                    mock.patch.object(setup, "bootstrap_label", side_effect=fake_bootstrap):
                self.assertNotEqual(setup.install_local_workers(args), 0)
            self.assertTrue(legacy_plist.exists())
            self.assertEqual(boot_calls, [])

    def test_unified_vision_plist_uses_unsloth_worker_and_keeps_token_limits(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            plist = root / "vision.plist"
            args = mock.Mock(dry_run=False, no_start=True)
            with mock.patch.multiple(setup, PLIST_DIR=root, VISION_PLIST=plist,
                                     VISION_LOG=root / "vision.log"), \
                    mock.patch.object(setup, "vision_ready", return_value=True):
                self.assertEqual(setup.install_vision(args, "example/model"), 0)
                generated = plistlib.loads(plist.read_bytes())
                self.assertEqual(generated["EnvironmentVariables"]["HF_HUB_OFFLINE"], "1")
                self.assertEqual(generated["EnvironmentVariables"]["PREFILL_STEP_SIZE"], "512")
                arguments = generated["ProgramArguments"]
                self.assertIn("workers/unsloth-text/server.py",
                              " ".join(str(item) for item in arguments))
                self.assertIn("--max-seq-length", arguments)
                self.assertIn("--prefill-step-size", arguments)
                self.assertIn("33554432", arguments)
                self.assertNotIn("mlx_vlm", arguments)


if __name__ == "__main__":
    unittest.main()
