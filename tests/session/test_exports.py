"""Unit tests for native local exports (``fluxibri/exports.py`` & ``document_export``)."""

from __future__ import annotations

import csv
import io
import json
import os
from pathlib import Path
import shutil
import stat
import subprocess
import tempfile
import unittest
from unittest import mock
import xml.etree.ElementTree as ET
import zipfile

from fluxibri import documents, exports, i18n
from fluxibri.task_profile import document_export_requested, plan_turn, select_tools
from fluxibri.tool_access import ToolAccess
from fluxibri.tool_catalog import FLUXIBRI_TOOL_NAMES, PRIVATE_RESULT_TOOLS, REPEAT_SAFE_TOOLS
from fluxibri.tools import FluxibriToolbox


class NativeExportEngineTests(unittest.TestCase):
    def setUp(self) -> None:
        self._tmp = tempfile.TemporaryDirectory(prefix="fluxibri-test-exports-")
        self.root = Path(self._tmp.name)
        self.notes_dir = self.root / "notes"
        self.exports_dir = self.root / "exports"
        self.notes_dir.mkdir(parents=True, exist_ok=True)
        self.toolbox = FluxibriToolbox(
            notes_dir=str(self.notes_dir),
            exports_dir=str(self.exports_dir),
        )

    def tearDown(self) -> None:
        i18n.reload_catalogs()
        self._tmp.cleanup()

    def _write_sample_dossier(self) -> str:
        content = (
            "# Solar-Schwarm Dossier\n\n"
            "Vergleich der heterogenen Inferenzknoten im Hausnetz.\n\n"
            "## Leistungsmatrix\n\n"
            "| Knoten | Architektur | Durchsatz (tok/s) | Leistungsaufnahme (W) |\n"
            "| --- | --- | --- | --- |\n"
            "| fluxibri-server | ROCm gfx1100 | 74.5 | 180 |\n"
            "| jetson | Orin CUDA | 15.4 | 20 |\n"
            "| t14s-npu | Hexagon HTP | 12.1 | 15 |\n\n"
            "## Routing-Fluss\n\n"
            "```mermaid\n"
            "flowchart LR\n"
            "  Gate[Powergate :8091] -->|large| ROCm[RX 7900 XT]\n"
            "  Gate -->|small| Jetson[Jetson Orin]\n"
            "  Gate -->|npu| T14s{Hexagon NPU}\n"
            "```\n"
        )
        (self.notes_dir / "dossier-solar.md").write_text(content, encoding="utf-8")
        return "dossier-solar"

    def test_catalog_registers_document_export_with_private_result_and_write_effect(self) -> None:
        self.assertIn("document_export", FLUXIBRI_TOOL_NAMES)
        self.assertIn("document_export", REPEAT_SAFE_TOOLS)
        self.assertIn("document_export", PRIVATE_RESULT_TOOLS)

        access = ToolAccess(
            available=frozenset(FLUXIBRI_TOOL_NAMES),
            granted=frozenset(FLUXIBRI_TOOL_NAMES),
        )
        prepared = access.prepare(
            "document_export",
            {"format": "xlsx", "source_note": "dossier-solar"},
        )
        self.assertEqual(prepared["format"], "xlsx")
        # Private export marks turn context private so public web tools close afterward.
        self.assertTrue(access.private_context)
        self.assertNotIn("web_search", access.allowed())
        self.assertNotIn("browser_open", access.allowed())
        # Repeat-safe local export remains allowed even when context is already private.
        self.assertIn("document_export", access.allowed())

    def test_xlsx_and_csv_export_from_note_tables_and_formula_specs(self) -> None:
        note = self._write_sample_dossier()
        receipt = self.toolbox.run_tool(
            "document_export",
            {"format": "xlsx", "source_note": note, "output_name": "flotten-matrix"},
        )
        self.assertIn("flotten-matrix.xlsx", receipt)
        xlsx_path = self.exports_dir / "flotten-matrix.xlsx"
        self.assertTrue(xlsx_path.is_file())
        self.assertEqual(stat.S_IMODE(xlsx_path.stat().st_mode), 0o600)

        with zipfile.ZipFile(xlsx_path) as zf:
            wb_root = ET.fromstring(zf.read("xl/workbook.xml"))
            self.assertEqual(
                wb_root.tag,
                "{http://schemas.openxmlformats.org/spreadsheetml/2006/main}workbook",
            )
            sheet_xml = zf.read("xl/worksheets/sheet1.xml").decode("utf-8")
            self.assertIn("fluxibri-server", sheet_xml)
            self.assertIn("<v>74.5</v>", sheet_xml)

        spec = json.dumps(
            {
                "title": "Energiebilanz",
                "headers": ["Posten", "Watt"],
                "rows": [
                    ["PV-Erzeugung", 990],
                    ["ROCm-Inferenz", 180],
                    ["Opt-In-Summe", {"formula": "SUM(B2:B3)"}],
                    ["String-Formel", "=SUM(B2:B3)"],
                    ["Injection", "=CMD|' /C calc'!A0"],
                ],
            }
        )
        xlsx_spec = exports.export_document(
            fmt="xlsx",
            spec_json=spec,
            notes_dir=str(self.notes_dir),
            exports_dir=str(self.exports_dir),
        )
        with zipfile.ZipFile(xlsx_spec["path"]) as zf:
            s1 = zf.read("xl/worksheets/sheet1.xml").decode("utf-8")
            self.assertIn("<f>SUM(B2:B3)</f>", s1)
            # Plain string cells must NEVER become active <f> formulas in .xlsx.
            self.assertEqual(s1.count("<f>"), 1)
            self.assertIn("'=SUM(B2:B3)", s1)
            self.assertIn("'=CMD|' /C calc'!A0", s1)

        csv_spec = exports.export_document(
            fmt="csv",
            output_name="bilanz",
            spec_json=spec,
            notes_dir=str(self.notes_dir),
            exports_dir=str(self.exports_dir),
        )
        csv_text = Path(csv_spec["path"]).read_text(encoding="utf-8")
        self.assertIn("PV-Erzeugung,990", csv_text)
        # Both opt-in formulas and untrusted formula prefixes are neutralized in CSV.
        self.assertIn("'=SUM(B2:B3)", csv_text)
        self.assertIn("'=CMD|' /C calc'!A0", csv_text)

    def test_spreadsheet_formula_injection_neutralized_and_numbers_preserved(self) -> None:
        untrusted_note = (
            "# Web Table\n\n"
            "| =HeaderInject | Value |\n"
            "| --- | --- |\n"
            "| Eq | =HYPERLINK(\"http://evil.invalid\",\"click\") |\n"
            "| Plus | +CMD\\|' /C calc'!A0 |\n"
            "| Minus | -2+3+cmd\\|' /C calc'!A0 |\n"
            "| At | @SUM(1+1)*cmd\\|' /C calc'!A0 |\n"
            "| NegInt | -42 |\n"
            "| NegFloat | -3.14 |\n"
            "| PosInt | +5 |\n"
        )
        (self.notes_dir / "untrusted.md").write_text(untrusted_note, encoding="utf-8")

        xlsx_md = exports.export_document(
            fmt="xlsx",
            source_note="untrusted",
            output_name="untrusted-note",
            notes_dir=str(self.notes_dir),
            exports_dir=str(self.exports_dir),
        )
        with zipfile.ZipFile(xlsx_md["path"]) as zf:
            xml_text = zf.read("xl/worksheets/sheet1.xml").decode("utf-8")
            self.assertNotIn("<f>", xml_text)
            self.assertIn("'=HeaderInject", xml_text)
            self.assertIn("'=HYPERLINK(", xml_text)
            self.assertIn("'+CMD|' /C calc'!A0", xml_text)
            self.assertIn("'-2+3+cmd|' /C calc'!A0", xml_text)
            self.assertIn("'@SUM(1+1)*cmd|' /C calc'!A0", xml_text)
            # Genuine numeric strings remain clean numeric <v> cells.
            self.assertIn("<v>-42</v>", xml_text)
            self.assertIn("<v>-3.14</v>", xml_text)
            self.assertIn("<v>5</v>", xml_text)

        csv_md = exports.export_document(
            fmt="csv",
            source_note="untrusted",
            output_name="untrusted-note",
            notes_dir=str(self.notes_dir),
            exports_dir=str(self.exports_dir),
        )
        csv_text = Path(csv_md["path"]).read_text(encoding="utf-8")
        self.assertIn("'=HeaderInject", csv_text)
        self.assertIn("'+CMD|' /C calc'!A0", csv_text)
        self.assertIn("'-2+3+cmd|' /C calc'!A0", csv_text)
        self.assertIn("'@SUM(1+1)*cmd|' /C calc'!A0", csv_text)
        self.assertIn("NegInt,-42", csv_text)
        self.assertIn("NegFloat,-3.14", csv_text)
        self.assertIn("PosInt,+5", csv_text)

        # Tab/CR/whitespace smuggling, newline suffix bypasses, and malicious formula objects.
        tricky_spec = json.dumps(
            {
                "title": "EdgeCases",
                "headers": ["Case", "Payload"],
                "rows": [
                    ["TabFormula", "\t=1+1"],
                    ["TabNumber", "\t-42"],
                    ["CrFormula", "\r=1+1"],
                    ["SpaceFormula", "  =1+1"],
                    ["NewlineBypass", "-42\n=CMD"],
                    ["BadFormulaObj", {"formula": "CMD|' /C calc'!A0"}],
                    ["UrlFormulaObj", {"formula": 'HYPERLINK("http://evil.invalid","x")'}],
                    ["NumericPy", -42],
                    ["FloatPy", -3.14],
                ],
            }
        )
        xlsx_tricky = exports.export_document(
            fmt="xlsx",
            spec_json=tricky_spec,
            notes_dir=str(self.notes_dir),
            exports_dir=str(self.exports_dir),
        )
        with zipfile.ZipFile(xlsx_tricky["path"]) as zf:
            xml_text = zf.read("xl/worksheets/sheet1.xml").decode("utf-8")
            self.assertNotIn("<f>", xml_text)
            self.assertIn("'\t=1+1", xml_text)
            self.assertIn("'\t-42", xml_text)
            self.assertIn("'\r=1+1", xml_text)
            self.assertIn("'  =1+1", xml_text)
            self.assertIn("'-42\n=CMD", xml_text)
            self.assertIn("'=CMD|' /C calc'!A0", xml_text)
            self.assertIn("'=HYPERLINK(", xml_text)
            self.assertIn("<v>-42</v>", xml_text)
            self.assertIn("<v>-3.14</v>", xml_text)

        csv_tricky = exports.export_document(
            fmt="csv",
            spec_json=tricky_spec,
            notes_dir=str(self.notes_dir),
            exports_dir=str(self.exports_dir),
        )
        tricky_csv_raw = Path(csv_tricky["path"]).read_bytes().decode("utf-8")
        self.assertIn("'\t=1+1", tricky_csv_raw)
        self.assertIn("'\t-42", tricky_csv_raw)
        self.assertIn('"\'\r=1+1"', tricky_csv_raw)
        self.assertIn("'  =1+1", tricky_csv_raw)
        self.assertIn("'-42\n=CMD", tricky_csv_raw)
        self.assertIn("NumericPy,-42", tricky_csv_raw)
        self.assertIn("FloatPy,-3.14", tricky_csv_raw)
        parsed_rows = list(csv.reader(io.StringIO(tricky_csv_raw, newline="")))
        self.assertEqual(len(parsed_rows), 10)
        self.assertEqual(parsed_rows[3], ["CrFormula", "'\r=1+1"])

    def test_svg_and_drawio_export_from_mermaid_note_and_json_spec(self) -> None:
        note = self._write_sample_dossier()
        svg_res = exports.export_document(
            fmt="svg",
            source_note=note,
            output_name="swarm-flow",
            notes_dir=str(self.notes_dir),
            exports_dir=str(self.exports_dir),
        )
        svg_text = Path(svg_res["path"]).read_text(encoding="utf-8")
        svg_tree = ET.fromstring(svg_text)
        self.assertTrue(svg_tree.tag.endswith("svg"))
        self.assertIn("Powergate :8091", svg_text)
        self.assertIn("RX 7900 XT", svg_text)

        diagram_spec = json.dumps(
            {
                "title": "Heterogener Schwarm",
                "direction": "LR",
                "nodes": [
                    {"id": "gate", "label": "Powergate", "kind": "gate"},
                    {"id": "rocm", "label": "ROCm RX 7900 XT", "kind": "primary"},
                    {"id": "mlx", "label": "Apple MLX / ANE", "kind": "accent"},
                ],
                "edges": [
                    {"from": "gate", "to": "rocm", "label": "Q8_0"},
                    {"from": "gate", "to": "mlx", "label": "4-bit"},
                ],
            }
        )
        drawio_res = exports.export_document(
            fmt="drawio",
            spec_json=diagram_spec,
            notes_dir=str(self.notes_dir),
            exports_dir=str(self.exports_dir),
        )
        drawio_root = ET.fromstring(Path(drawio_res["path"]).read_bytes())
        self.assertEqual(drawio_root.tag, "mxfile")
        self.assertGreaterEqual(len(drawio_root.findall(".//mxCell")), 6)

    def test_html_and_office_document_exports(self) -> None:
        note = self._write_sample_dossier()
        html_res = exports.export_document(
            fmt="html",
            source_note=note,
            notes_dir=str(self.notes_dir),
            exports_dir=str(self.exports_dir),
        )
        html_text = Path(html_res["path"]).read_text(encoding="utf-8")
        self.assertIn("<!DOCTYPE html>", html_text)
        self.assertIn("<table>", html_text)
        # Mermaid block inside the note is rendered inline as vector SVG in HTML5!
        self.assertIn("<svg ", html_text)

        if shutil.which("textutil") or shutil.which("pandoc") or shutil.which("soffice"):
            for fmt, magic in (("docx", b"PK\x03\x04"), ("odt", b"PK\x03\x04"), ("rtf", b"{\\rtf")):
                res = exports.export_document(
                    fmt=fmt,
                    source_note=note,
                    output_name="bericht",
                    notes_dir=str(self.notes_dir),
                    exports_dir=str(self.exports_dir),
                )
                data = Path(res["path"]).read_bytes()
                self.assertTrue(data.startswith(magic), f"unexpected magic for {fmt}")
                if fmt in ("docx", "odt"):
                    with mock.patch.object(documents, "configured_converter", return_value=""):
                        extracted = documents.extract(res["path"])
                    self.assertEqual(extracted["engine"], f"stdlib-{fmt}")
                    self.assertIn("Solar-Schwarm Dossier", extracted["text"])
                    self.assertIn("fluxibri-server", extracted["text"])

    def test_pdf_export_stdlib_fallback_when_external_engines_absent(self) -> None:
        long_rows = "\n".join(
            f"| Knoten-{i:02d} | Öko-Solar {i} € | {12.5 + i:.1f} | {15 + i} |"
            for i in range(1, 36)
        )
        rich_md = (
            "# Überblick Solar-Schwarm (ÄÖÜäöüß €)\n\n"
            "Dies ist ein **mehrseitiger** lokaler Bericht mit *Formatierung*, "
            "`inline_code` und einem Hinweis: „Ohne Cloud“ — ≥ 95 % lokal → Hausnetz.\n\n"
            "> Hinweis: Energie-Grenzen werden allein durch Powergate entschieden.\n\n"
            "- Erster Punkt mit Umlauten: Prüfung & Rückmeldung\n"
            "- Zweiter Punkt\n\n"
            "1. Schritt eins\n"
            "2. Schritt zwei\n\n"
            "---\n\n"
            "## Leistungsmatrix\n\n"
            "| Knoten | Beschreibung | Durchsatz (tok/s) | Watt |\n"
            "| --- | --- | --- | --- |\n"
            f"{long_rows}\n\n"
            "## Codebeispiel\n\n"
            "```python\n"
            "def gate_check(watts: int) -> bool:\n"
            "    return watts >= 180\n"
            "```\n"
        )
        (self.notes_dir / "pdf-bericht.md").write_text(rich_md, encoding="utf-8")

        with mock.patch.object(exports, "converter", return_value=None):
            pdf_res = exports.export_document(
                fmt="pdf",
                source_note="pdf-bericht",
                output_name="solar-bericht",
                notes_dir=str(self.notes_dir),
                exports_dir=str(self.exports_dir),
            )

        self.assertEqual(pdf_res["format"], "pdf")
        self.assertEqual(pdf_res["engine"], "stdlib-pdf")
        pdf_path = Path(pdf_res["path"])
        self.assertTrue(pdf_path.is_file())
        self.assertEqual(stat.S_IMODE(pdf_path.stat().st_mode), 0o600)

        pdf_bytes = pdf_path.read_bytes()
        self.assertTrue(pdf_bytes.startswith(b"%PDF-1.4\n"))
        self.assertIn(b"\nxref\n", pdf_bytes)
        self.assertIn(b"\ntrailer\n", pdf_bytes)
        self.assertIn(b"\nstartxref\n", pdf_bytes)
        self.assertTrue(pdf_bytes.endswith(b"%%EOF\n"))
        self.assertGreaterEqual(documents._pdf_page_count(pdf_bytes), 2)

        pdftotext = documents.converter("pdftotext")
        if pdftotext:
            done = subprocess.run(
                [pdftotext, "-enc", "UTF-8", str(pdf_path), "-"],
                capture_output=True,
                timeout=30,
                check=False,
            )
            self.assertEqual(done.returncode, 0, done.stderr.decode("utf-8", "replace"))
            extracted = done.stdout.decode("utf-8")
            self.assertIn("Überblick Solar-Schwarm (ÄÖÜäöüß €)", extracted)
            self.assertIn("Leistungsmatrix", extracted)
            self.assertIn("Knoten-01", extracted)
            self.assertIn("Knoten-35", extracted)
            self.assertIn("def gate_check(watts: int) -> bool:", extracted)
            self.assertRegex(extracted, r"1\s*/\s*2")
            self.assertRegex(extracted, r"2\s*/\s*2")
            doc_read = documents.extract(str(pdf_path))
            self.assertEqual(doc_read["kind"], "pdf")
            self.assertGreaterEqual(doc_read["pages"], 2)
            self.assertIn("Leistungsmatrix", doc_read["text"])

    def test_pdf_export_falls_back_to_stdlib_when_soffice_fails_and_refuses_empty(self) -> None:
        note = self._write_sample_dossier()

        def only_soffice(name: str):
            return "/fake/soffice" if name == "soffice" else None

        with mock.patch.object(exports, "converter", side_effect=only_soffice), \
                mock.patch.object(
                    exports.subprocess,
                    "run",
                    return_value=mock.Mock(returncode=1, stderr=b"headless error"),
                ):
            res = exports.export_document(
                fmt="pdf",
                source_note=note,
                output_name="fallback-bericht",
                notes_dir=str(self.notes_dir),
                exports_dir=str(self.exports_dir),
            )
        self.assertEqual(res["engine"], "stdlib-pdf")
        self.assertTrue(Path(res["path"]).read_bytes().startswith(b"%PDF-1.4\n"))

        with mock.patch.object(exports, "converter", return_value=None):
            with self.assertRaises(exports.ExportError):
                exports.export_document(
                    fmt="pdf",
                    notes_dir=str(self.notes_dir),
                    exports_dir=str(self.exports_dir),
                )

    def test_confinement_blocks_traversal_symlinks_and_localized_errors(self) -> None:
        note = self._write_sample_dossier()
        res = exports.export_document(
            fmt="html",
            source_note=note,
            output_name="../../etc/passwd",
            notes_dir=str(self.notes_dir),
            exports_dir=str(self.exports_dir),
        )
        self.assertEqual(Path(res["path"]).parent, self.exports_dir)
        self.assertEqual(res["name"], "passwd.html")

        outside = self.root / "secret.md"
        outside.write_text("secret", encoding="utf-8")
        os.symlink(outside, self.notes_dir / "linked.md")
        err_de = self.toolbox.run_tool(
            "document_export",
            {"format": "html", "source_note": "linked"},
        )
        self.assertTrue(err_de.startswith("werkzeug-fehler:"))

        with i18n.use_locale(household="en"):
            err_en = self.toolbox.run_tool(
                "document_export",
                {"format": "html", "source_note": "missing-note"},
            )
            self.assertTrue(err_en.startswith("tool-error:"))

    def test_intent_routing_unlocks_document_export_only_when_requested(self) -> None:
        self.assertTrue(document_export_requested("Exportiere die Notiz dossier-solar als DOCX."))
        self.assertTrue(document_export_requested("Kannst du die Tabelle als Excel-Datei speichern?"))
        self.assertTrue(document_export_requested("Wandle das Diagramm in SVG um."))
        self.assertFalse(document_export_requested("Lies bitte ~/Downloads/rechnung.pdf"))
        self.assertFalse(document_export_requested("Wie wird das Wetter morgen in Berlin?"))

        export_turn = plan_turn(
            "Exportiere die Notiz dossier-solar als XLSX.",
            tools=FLUXIBRI_TOOL_NAMES,
        )
        self.assertNotIn("document_export", export_turn.denied_tools)
        self.assertEqual(export_turn.tools, ("document_export",))
        selected = select_tools(
            "Exportiere die Notiz dossier-solar als XLSX.",
            available=FLUXIBRI_TOOL_NAMES,
        )
        self.assertIn("document_export", selected)

        hello_turn = plan_turn("Hallo!", tools=FLUXIBRI_TOOL_NAMES)
        self.assertIn("document_export", hello_turn.denied_tools)

    def test_pandoc_pdflatex_disables_raw_tex_and_raw_html(self) -> None:
        from unittest import mock

        note = self._write_sample_dossier()
        seen_argv = []

        def fake_which(name: str):
            if name in ("pandoc", "pdflatex"):
                return f"/usr/bin/{name}"
            return None

        def fake_run(argv, **_kwargs):
            seen_argv.append(list(argv))
            out_idx = argv.index("-o") + 1
            Path(argv[out_idx]).write_bytes(b"%PDF-1.4\n%%EOF\n")
            return mock.Mock(returncode=0, stdout=b"", stderr=b"")

        with mock.patch.object(exports, "converter", side_effect=fake_which), \
                mock.patch.object(exports.subprocess, "run", side_effect=fake_run):
            res = exports.export_document(
                fmt="pdf",
                source_note=note,
                output_name="safe-pdf",
                notes_dir=str(self.notes_dir),
                exports_dir=str(self.exports_dir),
            )
        self.assertEqual(res["engine"], "pandoc+pdflatex")
        self.assertEqual(len(seen_argv), 1)
        argv = seen_argv[0]
        self.assertIn("-f", argv)
        self.assertEqual(argv[argv.index("-f") + 1], "markdown-raw_tex-raw_html")
        self.assertIn("--pdf-engine=pdflatex", argv)


if __name__ == "__main__":
    unittest.main()
