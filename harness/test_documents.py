#!/usr/bin/env python3
"""Tests for the local document tool: boundaries, limits and the receipt."""

from __future__ import annotations

import os
import json
from pathlib import Path
import sys
import tempfile
import unittest
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
sys.path.insert(0, str(Path(__file__).resolve().parent))

from fluxibri import config, documents  # noqa: E402
from fluxibri.tool_intent import ToolIntent  # noqa: E402
from fluxibri.tools import FluxibriToolbox, document_path  # noqa: E402
from memory_depth import DEEP, LEAN, NORMAL, depth_for_grant  # noqa: E402


class PathBoundaryTest(unittest.TestCase):
    def test_relative_and_empty_paths_are_refused(self):
        for raw in ("", "   ", "rechnung.pdf", "../etc/passwd"):
            with self.subTest(raw=raw), self.assertRaises(documents.DocumentError):
                documents.resolve_path(raw)

    def test_a_path_outside_the_house_roots_is_refused(self):
        with self.assertRaises(documents.DocumentError):
            documents.resolve_path("/etc/hosts")

    def test_quoted_paths_are_accepted(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "liste.txt"
            path.write_text("Milch", encoding="utf-8")
            self.assertEqual(documents.resolve_path('"' + str(path) + '"'), path.resolve())

    def test_configured_folder_is_used_by_the_reader_and_ignores_stale_legacy_roots(self):
        with tempfile.TemporaryDirectory() as tmp:
            base = Path(tmp).resolve()
            builtin, approved, legacy = (base / name for name in ("builtin", "shared folders", "old"))
            for folder in (builtin, approved, legacy):
                folder.mkdir()
                (folder / "receipt.txt").write_text("Fixture", encoding="utf-8")
            config_path = base / "config.json"
            config_path.write_text(json.dumps({"documents": {"roots": [str(approved)]}}), encoding="utf-8")
            (approved / "symlink.txt").symlink_to(legacy / "receipt.txt")
            with mock.patch.object(documents, "ALLOWED_ROOTS", (str(builtin),)), \
                    mock.patch.object(documents.tempfile, "gettempdir", return_value=str(builtin)), \
                    mock.patch.dict(os.environ, {"FLUXIBRI_CONFIG": str(config_path),
                                                 "FLUXIBRI_DOCUMENT_ROOTS": str(legacy)}):
                self.assertEqual(set(documents.allowed_roots()), {str(builtin), str(approved)})
                self.assertEqual(documents.resolve_path(str(approved / "receipt.txt")), approved / "receipt.txt")
                for denied in (legacy / "receipt.txt", approved / "symlink.txt"):
                    with self.subTest(path=denied.name), self.assertRaises(documents.DocumentError):
                        documents.resolve_path(str(denied))

    def test_a_configured_folder_cannot_extend_access_to_the_filesystem_root(self):
        with tempfile.TemporaryDirectory() as tmp:
            target = Path(tmp) / "config.json"
            target.write_text(json.dumps({"documents": {"roots": ["/"]}}), encoding="utf-8")
            with self.assertRaises(config.ConfigError):
                config.load(target)
            alias = Path(tmp) / "all"
            alias.symlink_to("/", target_is_directory=True)
            self.assertNotIn("/", documents.allowed_roots({"documents": {"roots": [str(alias)]}}))


class ExtractionTest(unittest.TestCase):
    def setUp(self):
        self._tmp = tempfile.TemporaryDirectory()
        self.tmp = Path(self._tmp.name)

    def tearDown(self):
        self._tmp.cleanup()

    def write(self, name, content, encoding="utf-8"):
        path = self.tmp / name
        path.write_bytes(content if isinstance(content, bytes) else content.encode(encoding))
        return path

    def test_a_text_file_is_read_with_a_local_receipt(self):
        path = self.write("notiz.txt", "Zucchini und Feta")
        result = documents.extract(str(path), char_limit=4000)
        self.assertEqual(result["kind"], "text")
        self.assertEqual(result["text"], "Zucchini und Feta")
        self.assertFalse(result["truncated"])
        line = documents.receipt(result)
        self.assertIn("in diesem Haus", line)
        self.assertIn("ohne Modellaufruf", line)
        self.assertNotIn(" W", line)

    def test_a_binary_file_is_refused_politely(self):
        path = self.write("foto.dat", b"\x00\x01\x02PNG\x00")
        with self.assertRaises(documents.DocumentError) as caught:
            documents.extract(str(path))
        self.assertIn("Binaerdatei", str(caught.exception))

    def test_a_csv_becomes_a_visible_table(self):
        path = self.write("konto.csv", "datum;betrag\n01.12.;-42,00\n")
        result = documents.extract(str(path))
        self.assertEqual(result["kind"], "tabelle")
        self.assertEqual(result["text"], "datum | betrag\n01.12. | -42,00")
        self.assertEqual(documents.citations("[D2] [D9]", result), [
            {"id": "D2", "file": "konto.csv", "location": "Row 2"},
        ])

    def test_followup_ranks_evidence_without_renumbering_the_receipt(self):
        path = self.write("rechnung.csv", "Referenz;Inhalt\n"
                          "A;" + "Anhang " * 20 + "\n"
                          "B;Fälligkeit 31.12.2026\n")
        original = documents.extract(str(path), char_limit=65)
        followup = documents.extract(str(path), char_limit=65, version=original["version"],
                                     query="Steht dort die Fälligkeit?")
        self.assertNotIn("31.12.2026", original["text"])
        self.assertIn("31.12.2026", followup["text"])
        self.assertEqual(documents.citations("[D3]", followup), [
            {"id": "D3", "file": "rechnung.csv", "location": "Row 3"},
        ])
        self.assertEqual(followup["version"], original["version"])

    def test_a_same_size_edit_is_detected_before_conversion(self):
        path = self.write("receipt.txt", "Due 18.12.2026")
        first = documents.extract(str(path))
        stat = path.stat()
        path.write_text("Due 19.12.2026", encoding="utf-8")
        os.utime(path, ns=(stat.st_atime_ns, stat.st_mtime_ns))
        with self.assertRaises(documents.DocumentChanged):
            documents.extract(str(path), version=first["version"])

    def test_configured_converter_keeps_exact_sheet_range(self):
        path = self.write("Konto.xlsx", b"test fixture used by the mock")

        def run(argv, *, input, stdout, **_):
            self.assertEqual(argv, ["/optional/oa-convert", "-", "--json", "--type", "xlsx"])
            self.assertEqual(input, path.read_bytes())
            stdout.write(json.dumps({"segments": [
                {"type": "image", "data": "skip me"},
                {"type": "text", "text": "18.12.2026", "locator": {"sheet": "Bank", "cell_range": "B3:D5"}},
            ]}).encode())
            return mock.Mock(returncode=0)

        with mock.patch.object(documents, "configured_converter", return_value="/optional/oa-convert"), \
                mock.patch.object(documents.subprocess, "run", side_effect=run):
            result = documents.extract(str(path))
        self.assertEqual(result["engine"], "oa-convert")
        self.assertEqual(result["segments"], [
            {"id": "D1", "location": "Bank!B3:D5", "text": "18.12.2026"},
        ])

    def test_the_excerpt_is_bounded_and_says_so(self):
        path = self.write("lang.txt", "x" * 9000)
        result = documents.extract(str(path), char_limit=4000)
        self.assertTrue(result["truncated"])
        self.assertEqual(len(result["text"]), 4000)
        self.assertIn("[Auszug: 4000 von 9000 Zeichen", documents.render(result))

    def test_a_missing_converter_is_a_refusal_not_an_install(self):
        path = self.write("rechnung.pdf", b"%PDF-1.7\n/Type /Page\n/Count 3\n")
        self.assertEqual(documents.pdf_pages(path), 3)
        with mock.patch.object(documents, "converter", return_value=None):
            with self.assertRaises(documents.DocumentError) as caught:
                documents.extract(str(path))
        self.assertIn("kein pdftotext", str(caught.exception))

    def test_a_pdf_without_a_text_layer_points_to_the_vision_tier(self):
        path = self.write("scan.pdf", b"%PDF-1.7\n/Type /Page\n/Count 1\n")
        empty = mock.Mock(returncode=0, stdout=b"", stderr=b"")
        with mock.patch.object(documents, "converter", return_value="/usr/bin/pdftotext"), \
                mock.patch.object(documents.subprocess, "run", return_value=empty):
            with self.assertRaises(documents.DocumentError) as caught:
                documents.extract(str(path))
        self.assertIn("Vision-Tier", str(caught.exception))

    def test_pdftotext_output_is_bounded_by_pages(self):
        path = self.write("bericht.pdf", b"%PDF-1.7\n/Type /Page\n/Count 3\n")
        pages = mock.Mock(returncode=0,
                           stdout=b"Seite eins\fSeite zwei\fSeite drei\f", stderr=b"")
        with mock.patch.object(documents, "converter", return_value="/usr/bin/pdftotext"), \
                mock.patch.object(documents.subprocess, "run", return_value=pages) as run:
            result = documents.extract(str(path), pages_limit=2)
        self.assertEqual(result["pages"], 3)
        self.assertEqual(result["pages_read"], 2)
        self.assertIn("-l", run.call_args.args[0])
        self.assertNotIn("Seite drei", result["text"])
        self.assertEqual([segment["location"] for segment in result["segments"]], ["PDF p. 1", "PDF p. 2"])
        self.assertIn("3 Seiten, davon 2 gelesen", documents.receipt(result))


class DepthTest(unittest.TestCase):
    def test_the_grant_sizes_the_document(self):
        self.assertEqual(depth_for_grant(256).document_pages, LEAN.document_pages)
        self.assertEqual(depth_for_grant(512).document_chars, NORMAL.document_chars)
        self.assertEqual(depth_for_grant(1024).document_pages, 0)
        self.assertGreater(DEEP.document_chars, NORMAL.document_chars)
        self.assertGreater(NORMAL.document_chars, LEAN.document_chars)


class ToolTest(unittest.TestCase):
    def setUp(self):
        self._tmp = tempfile.TemporaryDirectory()
        self.tmp = Path(self._tmp.name)
        self.path = self.tmp / "liste.md"
        self.path.write_text("- Milch\n- Brot", encoding="utf-8")

    def tearDown(self):
        self._tmp.cleanup()

    def test_the_toolbox_reads_the_file_with_the_declared_depth(self):
        seen = LEAN
        toolbox = FluxibriToolbox(document_depth_fn=lambda: seen)
        output = toolbox.run_tool("document_read", {"path": str(self.path)},
                                  heard="Lies bitte " + str(self.path))
        self.assertIn("- Milch", output)
        self.assertIn("Tiefe lean", output)
        self.assertFalse(output.startswith("werkzeug-fehler:"))

    def test_only_the_document_named_in_the_request_can_be_read(self):
        toolbox = FluxibriToolbox()
        intended = self.tmp / "Einkauf Dezember.md"
        intended.write_text("KAESE", encoding="utf-8")
        for quote in ('"{}"', '„{}“'):
            request = "Lies bitte " + quote.format(intended)
            self.assertEqual(ToolIntent()._tool_for_turn(request), "document_read")
            answer = toolbox.run_tool("document_read", {"path": str(intended)}, heard=request)
            self.assertIn("KAESE", answer)
            with mock.patch.object(documents, "extract") as extract:
                for heard in (request, "Bitte hilf mir."):
                    answer = toolbox.run_tool("document_read", {"path": str(self.path)}, heard=heard)
                    self.assertTrue(answer.startswith("werkzeug-fehler:"))
                extract.assert_not_called()

    def test_a_refusal_is_a_werkzeug_fehler(self):
        toolbox = FluxibriToolbox()
        self.assertTrue(toolbox.run_tool("document_read", {"path": "/etc/hosts"})
                        .startswith("werkzeug-fehler:"))
        self.assertTrue(toolbox.run_tool("document_read", {})
                        .startswith("werkzeug-fehler:"))


class RoutingTest(unittest.TestCase):
    def test_attachment_path_keeps_apostrophes_and_spaces(self):
        path = "/tmp/Taylor's receipt.png"
        request = f"«{path}»\nWann ist die Rechnung fällig?"
        self.assertEqual(document_path(request), path)
        self.assertEqual(ToolIntent()._tool_for_turn(request), "document_read")

    def test_a_typed_path_is_a_document_request(self):
        self.assertEqual(document_path("Was steht in /tmp/rechnung.pdf?"), "/tmp/rechnung.pdf")
        self.assertEqual(document_path("was ist die uhrzeit"), "")
        self.assertEqual(ToolIntent()._tool_for_turn("Lies ~/konto.csv bitte"),
                         "document_read")
        # Memory questions keep their rules even when a file is named.
        self.assertEqual(ToolIntent()._tool_for_turn("lies die notiz einkauf"), "note_read")


if __name__ == "__main__":
    unittest.main()
