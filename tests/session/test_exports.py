"""Unit tests for native local exports (``fluxibri/exports.py`` & ``document_export``)."""

from __future__ import annotations

import json
import os
from pathlib import Path
import shutil
import stat
import tempfile
import unittest
import xml.etree.ElementTree as ET
import zipfile

from fluxibri import exports, i18n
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
                    ["Summe", "=SUM(B2:B3)"],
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

        csv_spec = exports.export_document(
            fmt="csv",
            output_name="bilanz",
            spec_json=spec,
            notes_dir=str(self.notes_dir),
            exports_dir=str(self.exports_dir),
        )
        csv_text = Path(csv_spec["path"]).read_text(encoding="utf-8")
        self.assertIn("PV-Erzeugung,990", csv_text)
        # Formula prefixes in CSV are neutralized with a leading apostrophe.
        self.assertIn("'=SUM(B2:B3)", csv_text)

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


if __name__ == "__main__":
    unittest.main()
