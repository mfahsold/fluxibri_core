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
                    SMOLSWARM_PLIST=root / "smolswarm.plist"), \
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
