import os
from pathlib import Path
import tempfile
from types import SimpleNamespace
import unittest
from unittest.mock import Mock, patch

from fluxibri.webxtract_bridge import extract_article


class WebxtractBridgeTest(unittest.TestCase):
    def setUp(self):
        self.directory = tempfile.TemporaryDirectory()
        self.addCleanup(self.directory.cleanup)
        root = Path(self.directory.name)
        (root / "tiny.bin").write_bytes(b"fixture, not model weights")
        self.body = ("Der Gemeinderat hat den Ausbau der Solaranlage beschlossen. "
                     "Die Arbeiten beginnen im Herbst und werden unabhängig geprüft.")
        self.package = SimpleNamespace(
            __version__="0.0.2", __file__=str(root / "__init__.py"),
            extract=Mock(return_value=SimpleNamespace(is_article=True, body_text=self.body)),
        )

    def test_explicit_package_checkpoint_overrides_environment(self):
        with patch.dict(os.environ, {"WEBXTRACT_CHECKPOINT": "/outside/override.npz"}), \
             patch("fluxibri.webxtract_bridge.importlib.import_module", return_value=self.package):
            self.assertEqual(extract_article("<article>Artikel</article>", url="https://example.org/a"), self.body)
        args = self.package.extract.call_args
        self.assertEqual(args.kwargs["url"], "https://example.org/a")
        self.assertEqual(args.kwargs["bundle_path"], Path(self.directory.name).resolve() / "tiny.bin")

    def test_missing_dependency_or_unsupported_version_falls_back(self):
        with patch("fluxibri.webxtract_bridge.importlib.import_module", side_effect=ImportError):
            self.assertIsNone(extract_article("<article>Artikel</article>"))
        self.package.__version__ = "0.0.3"
        with patch("fluxibri.webxtract_bridge.importlib.import_module", return_value=self.package):
            self.assertIsNone(extract_article("<article>Artikel</article>"))
        self.package.extract.assert_not_called()

    def test_missing_checkpoint_and_unusable_result_fall_back(self):
        with patch("fluxibri.webxtract_bridge.importlib.import_module", return_value=self.package):
            for result in (None, SimpleNamespace(is_article=False, body_text=self.body),
                           SimpleNamespace(is_article=True, body_text=None),
                           SimpleNamespace(is_article=True, body_text="zu kurz"),
                           SimpleNamespace(is_article=True, body_text="x" * 400_001)):
                with self.subTest(result=type(result).__name__):
                    self.package.extract.return_value = result
                    self.assertIsNone(extract_article("<article>Artikel</article>"))
            self.package.extract.reset_mock()
            (Path(self.directory.name) / "tiny.bin").unlink()
            self.assertIsNone(extract_article("<article>Artikel</article>"))
            self.package.extract.assert_not_called()

    def test_bad_inputs_never_call_the_package(self):
        with patch("fluxibri.webxtract_bridge.importlib.import_module") as importer:
            for value in (None, b"<html>", "", "x" * 400_001, "\ud800"):
                self.assertIsNone(extract_article(value))
            self.assertIsNone(extract_article("<html></html>", url=3))
            importer.assert_not_called()

    def test_extraction_error_reports_only_type_and_can_retry(self):
        self.package.extract.side_effect = [RuntimeError("private page text and URL"),
                                            SimpleNamespace(is_article=True, body_text=self.body)]
        with patch("fluxibri.webxtract_bridge.importlib.import_module", return_value=self.package):
            with self.assertLogs("fluxibri.webxtract_bridge", level="WARNING") as logs:
                self.assertIsNone(extract_article("<article>private text</article>"))
            self.assertIn("RuntimeError", logs.output[0])
            self.assertNotIn("private", logs.output[0])
            self.assertEqual(extract_article("<article>again</article>"), self.body)


if __name__ == "__main__":
    unittest.main()
