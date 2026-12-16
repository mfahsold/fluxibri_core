#!/usr/bin/env python3
"""Tests for the local document tool: boundaries, limits and the receipt."""

from __future__ import annotations

import os
from pathlib import Path
import sys
import tempfile
import unittest
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
sys.path.insert(0, str(Path(__file__).resolve().parent))

from fluxibri import documents  # noqa: E402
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
