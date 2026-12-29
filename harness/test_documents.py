#!/usr/bin/env python3
"""Tests for the local document tool: boundaries, limits and the receipt."""

from __future__ import annotations

import io
import os
import json
from pathlib import Path
import sys
import tempfile
import unittest
from unittest import mock
import zipfile

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
sys.path.insert(0, str(Path(__file__).resolve().parent))

from fluxibri import config, documents, exports  # noqa: E402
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

    def test_a_pdf_without_a_text_layer_points_to_the_vision_tier_without_ocr_helpers(self):
        path = self.write("scan.pdf", b"%PDF-1.7\n/Type /Page\n/Count 1\n")
        empty = mock.Mock(returncode=0, stdout=b"", stderr=b"")

        def helper(name):
            return "/usr/bin/pdftotext" if name == "pdftotext" else None

        with mock.patch.object(documents, "converter", side_effect=helper), \
                mock.patch.object(documents.subprocess, "run", return_value=empty):
            with self.assertRaises(documents.DocumentError) as caught:
                documents.extract(str(path))
        self.assertIn("Vision-Tier", str(caught.exception))

    def test_image_only_pdf_falls_back_to_bounded_local_page_ocr(self):
        path = self.write("scan.pdf", b"%PDF-1.7\n/Type /Page\n/Count 2\n")
        calls = []

        def helper(name):
            return "/fake/" + name

        def run(argv, timeout, payload=None):
            calls.append((argv[0], argv[1:]))
            if argv[0] == "/fake/pdftotext":
                return 0, "\f\f", ""
            if argv[0] == "/fake/pdftoppm":
                page = int(argv[argv.index("-f") + 1])
                prefix = Path(argv[-1])
                prefix.with_suffix(".png").write_bytes(bytes([page]))
                return 0, "", ""
            if argv[0] == "/fake/tesseract":
                if argv[1] == "--list-langs":
                    return 0, "List of available languages (2):\ndeu\neng\n", ""
                page = payload[0]
                return 0, "Gedruckte Seite %d" % page, ""
            raise AssertionError(argv)

        with mock.patch.object(documents, "converter", side_effect=helper), \
                mock.patch.object(documents, "_run", side_effect=run):
            result = documents.extract(str(path))
        self.assertEqual(result["engine"], "pdftoppm+tesseract deu")
        self.assertEqual(result["pages"], 2)
        self.assertEqual(result["pages_read"], 2)
        self.assertEqual(result["text"], "Gedruckte Seite 1\nGedruckte Seite 2")
        self.assertEqual([segment["location"] for segment in result["segments"]],
                         ["PDF p. 1", "PDF p. 2"])
        self.assertIn("PDF gelesen mit pdftoppm+tesseract deu", documents.receipt(result))
        self.assertEqual(sum(1 for argv, _ in calls if argv == "/fake/pdftoppm"), 2)

    def test_pdf_ocr_is_capped_and_respects_page_limit(self):
        path = self.write("many-scan.pdf", b"%PDF-1.7\n/Type /Page\n/Count 20\n")

        def helper(name):
            return "/fake/" + name

        def run(argv, timeout, payload=None):
            if argv[0] == "/fake/pdftotext":
                return 0, "\f" * 20, ""
            if argv[0] == "/fake/pdftoppm":
                page = int(argv[argv.index("-f") + 1])
                Path(argv[-1] + ".png").write_bytes(bytes([page]))
                return 0, "", ""
            if argv[0] == "/fake/tesseract":
                if argv[1] == "--list-langs":
                    return 0, "List of available languages (1):\neng\n", ""
                return 0, "OCR page %d" % payload[0], ""
            raise AssertionError(argv)

        with mock.patch.object(documents, "converter", side_effect=helper), \
                mock.patch.object(documents, "_run", side_effect=run):
            result = documents.extract(str(path))
        self.assertEqual(result["pages"], 20)
        self.assertEqual(result["pages_read"], documents.PDF_OCR_MAX_PAGES)
        self.assertEqual(len(result["segments"]), documents.PDF_OCR_MAX_PAGES)
        self.assertIn("davon 8 gelesen", documents.receipt(result))
        self.assertNotIn("OCR page 9", result["text"])

        with mock.patch.object(documents, "converter", side_effect=helper), \
                mock.patch.object(documents, "_run", side_effect=run):
            limited = documents.extract(str(path), pages_limit=2)
        self.assertEqual((limited["pages_read"], len(limited["segments"])), (2, 2))
        self.assertNotIn("OCR page 3", limited["text"])

    def test_hybrid_pdf_ocrs_only_missing_pages(self):
        path = self.write("hybrid.pdf", b"%PDF-1.7\n/Type /Page\n/Count 3\n")
        rendered = []

        def helper(name):
            return "/fake/" + name

        def run(argv, timeout, payload=None):
            if argv[0] == "/fake/pdftotext":
                return 0, "Text Seite 1\f\fText Seite 3\f", ""
            if argv[0] == "/fake/pdftoppm":
                page = int(argv[argv.index("-f") + 1])
                rendered.append(page)
                Path(argv[-1] + ".png").write_bytes(bytes([page]))
                return 0, "", ""
            if argv[0] == "/fake/tesseract":
                if argv[1] == "--list-langs":
                    return 0, "List of available languages (1):\ndeu\n", ""
                return 0, "OCR Seite %d" % payload[0], ""
            raise AssertionError(argv)

        with mock.patch.object(documents, "converter", side_effect=helper), \
                mock.patch.object(documents, "_run", side_effect=run):
            result = documents.extract(str(path), pages_limit=3)
        self.assertEqual(rendered, [2])
        self.assertEqual([segment["location"] for segment in result["segments"]],
                         ["PDF p. 1", "PDF p. 2", "PDF p. 3"])
        self.assertIn("OCR Seite 2", result["text"])

    def test_pdf_pages_uses_pdfinfo_fallback_for_compressed_pdfs(self):
        path = self.write("compressed.pdf", b"%PDF-1.7\n% no plain page tree\n")
        self.assertEqual(documents._pdf_page_count(path.read_bytes()), 0)
        with mock.patch.object(documents, "converter", return_value="/fake/pdfinfo"), \
                mock.patch.object(documents, "_run",
                                  return_value=(0, "Title: X\nPages: 12\nEncrypted: no\n", "")):
            self.assertEqual(documents.pdf_pages(path), 12)

    def test_pdf_tool_timeout_is_a_clean_document_refusal(self):
        path = self.write("slow.pdf", b"%PDF-1.7\n/Type /Page\n/Count 1\n")
        with mock.patch.object(documents, "converter", return_value="/fake/pdftotext"), \
                mock.patch.object(documents, "_run",
                                  side_effect=documents.subprocess.TimeoutExpired("pdftotext", 60)):
            with self.assertRaises(documents.DocumentError) as caught:
                documents.extract(str(path))
        self.assertIn("werkzeug-fehler", str(caught.exception))
        self.assertIn("timeout", str(caught.exception))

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


def _make_zip_bytes(entries):
    buf = io.BytesIO()
    with zipfile.ZipFile(buf, "w", compression=zipfile.ZIP_DEFLATED) as zf:
        for name, data in entries.items():
            zf.writestr(name, data)
    return buf.getvalue()


class StdlibOfficeExtractionTest(unittest.TestCase):
    def setUp(self):
        self._tmp = tempfile.TemporaryDirectory()
        self.tmp = Path(self._tmp.name)

    def tearDown(self):
        self._tmp.cleanup()

    def write(self, name, content):
        path = self.tmp / name
        path.write_bytes(content)
        return path

    def test_docx_stdlib_extracts_headings_paragraphs_and_tables(self):
        doc_xml = (
            '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>'
            '<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">'
            "<w:body>"
            '<w:p><w:pPr><w:pStyle w:val="Heading1"/></w:pPr>'
            "<w:r><w:t>Solarbericht 2026</w:t></w:r></w:p>"
            "<w:p><w:r><w:t>Ertrag für März: 420 kWh.</w:t></w:r>"
            "<w:del><w:r><w:delText>GELÖSCHT</w:delText></w:r></w:del></w:p>"
            "<w:tbl>"
            "<w:tr>"
            "<w:tc><w:p><w:r><w:t>Posten</w:t></w:r></w:p></w:tc>"
            "<w:tc><w:p><w:r><w:t>Wert</w:t></w:r></w:p></w:tc>"
            "</w:tr>"
            "<w:tr>"
            "<w:tc><w:p><w:r><w:t>PV-Ertrag</w:t></w:r></w:p></w:tc>"
            "<w:tc><w:p><w:r><w:t>4200 kWh</w:t></w:r></w:p></w:tc>"
            "</w:tr>"
            "</w:tbl>"
            "</w:body></w:document>"
        )
        path = self.write("bericht.docx", _make_zip_bytes({"word/document.xml": doc_xml}))
        self.assertEqual(documents.document_path(f"Lies {path}"), str(path))
        with mock.patch.object(documents, "configured_converter", return_value=""):
            result = documents.extract(str(path))
        self.assertEqual(result["kind"], "docx")
        self.assertEqual(result["engine"], "stdlib-docx")
        self.assertIn("# Solarbericht 2026", result["text"])
        self.assertIn("Ertrag für März: 420 kWh.", result["text"])
        self.assertNotIn("GELÖSCHT", result["text"])
        self.assertIn("| Posten | Wert |", result["text"])
        self.assertIn("| PV-Ertrag | 4200 kWh |", result["text"])
        self.assertEqual([seg["location"] for seg in result["segments"]],
                         ["Paragraph 1", "Paragraph 2", "Table 1"])

    def test_xlsx_stdlib_extracts_shared_strings_inline_strings_and_numbers(self):
        wb_xml = (
            '<?xml version="1.0" encoding="UTF-8"?>'
            '<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" '
            'xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">'
            '<sheets>'
            '<sheet name="Energie" sheetId="1" r:id="rId1"/>'
            '<sheet name="Notizen" sheetId="2" r:id="rId2"/>'
            '</sheets></workbook>'
        )
        rels_xml = (
            '<?xml version="1.0" encoding="UTF-8"?>'
            '<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">'
            '<Relationship Id="rId1" Target="worksheets/sheet1.xml"/>'
            '<Relationship Id="rId2" Target="/xl/worksheets/sheet2.xml"/>'
            '</Relationships>'
        )
        sst_xml = (
            '<?xml version="1.0" encoding="UTF-8"?>'
            '<sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" count="3" uniqueCount="3">'
            "<si><t>Posten</t></si>"
            "<si><r><t>PV-</t></r><r><t>Anlage</t></r></si>"
            "<si><t>Aktiv</t></si>"
            "</sst>"
        )
        sheet1_xml = (
            '<?xml version="1.0" encoding="UTF-8"?>'
            '<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">'
            "<sheetData>"
            '<row r="1">'
            '<c r="A1" t="s"><v>0</v></c>'
            '<c r="B1" t="inlineStr"><is><t>Watt</t></is></c>'
            '<c r="C1" t="s"><v>2</v></c>'
            "</row>"
            '<row r="2">'
            '<c r="A2" t="s"><v>1</v></c>'
            '<c r="B2"><v>-42.5</v></c>'
            '<c r="C2" t="b"><v>1</v></c>'
            "</row>"
            '<row r="3">'
            '<c r="A3" t="inlineStr"><is><t>Summe</t></is></c>'
            '<c r="B3"><f>SUM(B2:B2)</f><v>1170</v></c>'
            '<c r="C3" t="b"><v>0</v></c>'
            "</row>"
            "</sheetData></worksheet>"
        )
        sheet2_xml = (
            '<?xml version="1.0" encoding="UTF-8"?>'
            '<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">'
            "<sheetData>"
            '<row r="1"><c r="A1" t="inlineStr"><is><t>Hinweis</t></is></c>'
            '<c r="C1" t="inlineStr"><is><t>Dach Süd</t></is></c></row>'
            "</sheetData></worksheet>"
        )
        payload = _make_zip_bytes({
            "xl/workbook.xml": wb_xml,
            "xl/_rels/workbook.xml.rels": rels_xml,
            "xl/sharedStrings.xml": sst_xml,
            "xl/worksheets/sheet1.xml": sheet1_xml,
            "xl/worksheets/sheet2.xml": sheet2_xml,
        })
        path = self.write("bilanz.xlsx", payload)
        with mock.patch.object(documents, "configured_converter", return_value=""):
            result = documents.extract(str(path))
        self.assertEqual(result["kind"], "xlsx")
        self.assertEqual(result["engine"], "stdlib-xlsx")
        self.assertIn("| Posten | Watt | Aktiv |", result["text"])
        self.assertIn("| PV-Anlage | -42.5 | TRUE |", result["text"])
        self.assertIn("| Summe | 1170 | FALSE |", result["text"])
        self.assertIn("Dach Süd", result["text"])
        self.assertEqual(result["segments"][0]["location"], "Energie!A1:C3")
        self.assertEqual(result["segments"][1]["location"], "Notizen!A1:C1")

        # Round-trip an .xlsx generated by fluxibri/exports.py.
        exported = exports.build_xlsx_bytes([
            {"name": "Matrix", "has_header": True, "rows": [["Knoten", "Watt"], ["jetson", 20]]},
        ])
        rt_path = self.write("exported.xlsx", exported)
        with mock.patch.object(documents, "configured_converter", return_value=""):
            rt_result = documents.extract(str(rt_path))
        self.assertEqual(rt_result["engine"], "stdlib-xlsx")
        self.assertIn("| jetson | 20 |", rt_result["text"])

    def test_odt_stdlib_extracts_headings_paragraphs_lists_and_tables(self):
        content_xml = (
            '<?xml version="1.0" encoding="UTF-8"?>'
            '<office:document-content '
            'xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" '
            'xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0" '
            'xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0">'
            "<office:body><office:text>"
            '<text:h text:outline-level="1">Haushaltsplan</text:h>'
            "<text:p>Hallo <text:span>Welt</text:span> im Haus.</text:p>"
            "<text:list><text:list-item><text:p>Milch</text:p></text:list-item></text:list>"
            "<table:table>"
            "<table:table-row>"
            "<table:table-cell><text:p>Tag</text:p></table:table-cell>"
            "<table:table-cell><text:p>Plan</text:p></table:table-cell>"
            '<table:table-cell table:number-columns-repeated="1024"/>'
            "</table:table-row>"
            "<table:table-row>"
            "<table:table-cell><text:p>Montag</text:p></table:table-cell>"
            "<table:table-cell><text:p>Waschen</text:p></table:table-cell>"
            "</table:table-row>"
            "</table:table>"
            "</office:text></office:body></office:document-content>"
        )
        path = self.write("plan.odt", _make_zip_bytes({"content.xml": content_xml}))
        with mock.patch.object(documents, "configured_converter", return_value=""):
            result = documents.extract(str(path))
        self.assertEqual(result["kind"], "odt")
        self.assertEqual(result["engine"], "stdlib-odt")
        self.assertIn("# Haushaltsplan", result["text"])
        self.assertIn("Hallo Welt im Haus.", result["text"])
        self.assertIn("- Milch", result["text"])
        self.assertIn("| Montag | Waschen |", result["text"])

    def test_office_zip_bomb_and_member_limits_are_rejected(self):
        # 1. Decompressed entry exceeding OFFICE_MAX_MEMBER_BYTES (highly compressible payload).
        oversize_xml = (
            '<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">'
            "<w:body><w:p><w:r><w:t>" + ("A" * (documents.OFFICE_MAX_MEMBER_BYTES + 1024))
            + "</w:t></w:r></w:p></w:body></w:document>"
        )
        bomb_path = self.write("bomb.docx", _make_zip_bytes({"word/document.xml": oversize_xml}))
        with mock.patch.object(documents, "configured_converter", return_value=""):
            with self.assertRaises(documents.DocumentError):
                documents.extract(str(bomb_path))

        # 2. Archive exceeding OFFICE_MAX_MEMBERS count.
        too_many = {f"extra/{i}.xml": "<x/>" for i in range(documents.OFFICE_MAX_MEMBERS + 1)}
        many_path = self.write("many.docx", _make_zip_bytes(too_many))
        with mock.patch.object(documents, "configured_converter", return_value=""):
            with self.assertRaises(documents.DocumentError):
                documents.extract(str(many_path))

        # 3. Streaming decompression cap catches forged file_size metadata in the ZIP header.
        # Use a large incompressible payload so streaming aborts on byte budget before EOF/CRC.
        incompressible = bytes((i * 73 + 19) % 251 for i in range(48 * 1024))
        small_zip = _make_zip_bytes({"word/document.xml": incompressible})
        with zipfile.ZipFile(io.BytesIO(small_zip), "r") as zf:
            zf.getinfo("word/document.xml").file_size = 10
            with self.assertRaises((ValueError, zipfile.BadZipFile)):
                documents._read_zip_member(zf, "word/document.xml", [1024], max_member_bytes=1024)

    def test_office_xxe_doctype_and_entity_payloads_are_rejected(self):
        xxe_docx = (
            '<?xml version="1.0" encoding="UTF-8"?>'
            '<!DOCTYPE doc [ <!ENTITY xxe SYSTEM "file:///etc/passwd"> ]>'
            '<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">'
            "<w:body><w:p><w:r><w:t>&xxe;</w:t></w:r></w:p></w:body></w:document>"
        )
        docx_path = self.write("xxe.docx", _make_zip_bytes({"word/document.xml": xxe_docx}))
        with mock.patch.object(documents, "configured_converter", return_value=""):
            with self.assertRaises(documents.DocumentError):
                documents.extract(str(docx_path))

        xxe_sst = (
            '<?xml version="1.0" encoding="UTF-8"?>'
            '<!DOCTYPE sst [ <!ENTITY lol "billion"> ]>'
            '<sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">'
            "<si><t>&lol;</t></si></sst>"
        )
        sheet_xml = (
            '<?xml version="1.0" encoding="UTF-8"?>'
            '<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">'
            '<sheetData><row r="1"><c r="A1" t="s"><v>0</v></c></row></sheetData></worksheet>'
        )
        xlsx_path = self.write("xxe.xlsx", _make_zip_bytes({
            "xl/sharedStrings.xml": xxe_sst,
            "xl/worksheets/sheet1.xml": sheet_xml,
        }))
        with mock.patch.object(documents, "configured_converter", return_value=""):
            with self.assertRaises(documents.DocumentError):
                documents.extract(str(xlsx_path))

        # UTF-16 encoded DTD smuggling must also be rejected before ElementTree runs.
        utf16_xxe = xxe_docx.encode("utf-16")
        utf16_path = self.write("xxe16.docx", _make_zip_bytes({"word/document.xml": utf16_xxe}))
        with mock.patch.object(documents, "configured_converter", return_value=""):
            with self.assertRaises(documents.DocumentError):
                documents.extract(str(utf16_path))

    def test_office_corrupt_encrypted_and_pptx_without_converter_fail_closed(self):
        corrupt_docx = self.write("broken.docx", b"not a valid zip archive")
        corrupt_xlsx = self.write("broken.xlsx", b"PK\x03\x04truncated")
        with mock.patch.object(documents, "configured_converter", return_value=""):
            for bad in (corrupt_docx, corrupt_xlsx):
                with self.subTest(bad=bad.name), self.assertRaises(documents.DocumentError):
                    documents.extract(str(bad))

        # Encrypted zip entry (bit 0 set in general purpose bit flag).
        raw_zip = bytearray(_make_zip_bytes({"word/document.xml": "<w:document/>"}))
        # Set bit 0 in local header (offset 6) and central directory header.
        raw_zip[6] |= 0x01
        cd_pos = raw_zip.index(b"PK\x01\x02")
        raw_zip[cd_pos + 8] |= 0x01
        enc_path = self.write("encrypted.docx", bytes(raw_zip))
        with mock.patch.object(documents, "configured_converter", return_value=""):
            with self.assertRaises(documents.DocumentError):
                documents.extract(str(enc_path))

        # .pptx remains behind optional oa-convert and fails closed when unconfigured.
        pptx_path = self.write("deck.pptx", _make_zip_bytes({"ppt/slides/slide1.xml": "<p/>"}))
        with mock.patch.object(documents, "configured_converter", return_value=""):
            with self.assertRaises(documents.DocumentError) as caught:
                documents.extract(str(pptx_path))
        self.assertIn("Dokumentkonverter", str(caught.exception))


if __name__ == "__main__":
    unittest.main()
