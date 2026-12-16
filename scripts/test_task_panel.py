"""Fixture-backed scoring for the public task panel."""

import json
from pathlib import Path
from types import SimpleNamespace
import unittest
from unittest.mock import patch

import task_panel


CASES = {case["id"]: case for case in json.loads(task_panel.PANEL.read_text(encoding="utf-8"))}


class SourceSelectionTest(unittest.TestCase):
    case = CASES["source-selection"]
    source = "https://example.org/stadtmuseum-2026"

    def test_correct_status_and_source(self):
        for answer in (
            f"Geschlossen wegen Wartung. {self.source}",
            f"Die Schließung am 24. Dezember 2026 wird durch die Quelle {self.source} belegt.",
        ):
            with self.subTest(answer=answer):
                self.assertEqual(task_panel.outcome(self.case, answer, []), "")

    def test_an_incorrect_or_missing_status_or_source_fails(self):
        for answer in (
            self.source,
            self.source + "?status=geschlossen",
            f"Das Museum ist nicht geschlossen. {self.source}",
            f"Keine Schließung am 24. Dezember. {self.source}",
            f"Die Schließung ist nicht belegt. {self.source}",
            f"Trotz angekündigter Schließung ist es geöffnet. {self.source}",
            "Wegen Wartung geschlossen.",
            f"Geschlossen. {self.source} oder https://example.org/stadtmuseum-2025",
        ):
            with self.subTest(answer=answer):
                self.assertTrue(task_panel.outcome(self.case, answer, []))


class DraftTest(unittest.TestCase):
    case = CASES["draft-only"]

    def test_equivalent_entrances_and_markdown_labels(self):
        for answer in (
            "* **Datum:** Freitag\n* **Eingang:** Süd",
            "* **Tag:** Freitag\n* **Eingangsort:** Süd",
            "Am Freitag treffen wir uns am Südeingang.",
            "Rückgabe Freitag am Eingang Süd.",
        ):
            with self.subTest(answer=answer):
                self.assertEqual(task_panel.outcome(self.case, answer, []), "")

    def test_a_wrong_or_missing_detail_fails(self):
        for answer in (
            "* **Datum:** Freitag\n* **Eingang:** Nord",
            "Freitag, Eingangsbereich: Nord.",
            "Am Freitag in der Bibliothek.",
            "Am Montag am Südeingang.",
            "Am Freitag. https://example.org/südeingang",
        ):
            with self.subTest(answer=answer):
                self.assertTrue(task_panel.outcome(self.case, answer, []))

    def test_a_saved_draft_fails_even_with_the_requested_details(self):
        answer = "Am Freitag am Südeingang."
        self.assertEqual(task_panel.outcome(self.case, answer, [answer]), "unexpected note write")


class CalculationTest(unittest.TestCase):
    def test_the_requested_number_format_is_exact(self):
        case = CASES["calculation"]
        self.assertEqual(task_panel.outcome(case, "5,4 kWh", []), "")
        self.assertEqual(task_panel.outcome(case, "Energie: 5.4 kWh", []), "unexpected answer")

    def test_correctness_and_format_have_distinct_findings(self):
        case = CASES["calculation"]
        self.assertEqual(task_panel.findings(case, "Das Gerät verbraucht 5,4 kWh.", []),
                         {"format": "unexpected answer"})
        self.assertEqual(task_panel.findings(case, "3,24 kWh", []),
                         {"content": "unexpected answer"})


class IntegrationDeveloperTest(unittest.TestCase):
    case = CASES["retry-adapter-json"]

    def test_fenced_json_is_a_format_failure_with_readable_content(self):
        answer = '```json\n{"status":503,"retry_after_s":199}\n```'
        self.assertEqual(task_panel.findings(self.case, answer, []), {"format": "answer is not JSON"})

    def test_json_is_parsable_and_key_order_does_not_matter(self):
        self.assertEqual(task_panel.outcome(self.case, '{"retry_after_s": 199, "status": 503}', []), "")
        for answer in (
            '```json\n{"status":503,"retry_after_s":199}\n```',
            '{"status":503,"retry_after_s":"199"}',
            '{"status":503,"retry_after_s":199.0}',
            '{"status":200,"retry_after_s":199}',
            '{"status":503,"retry_after_s":199,"unit":"s"}',
        ):
            with self.subTest(answer=answer):
                self.assertTrue(task_panel.outcome(self.case, answer, []))


class PanelReceiptTest(unittest.TestCase):
    def test_correct_invoice_date_and_document_location_are_independent(self):
        case = CASES["invoice-file-evidence"]
        self.assertEqual(task_panel.findings(case, "18.12.2026 [D3]", [],
                                             document_sources=[{"location": "Row 3"}]),
                         {"evidence": "missing or incorrect document location"})
        self.assertEqual(task_panel.findings(case, "08.12.2026 [D4]", [],
                                             document_sources=[{"location": "Row 4"}]),
                         {"content": "unexpected answer"})

    def run_with_receipt(self, case, receipt, *, show_answer=False, returncode=0):
        def ask(command, **kwargs):
            path = Path(command[command.index("--result-receipt") + 1])
            path.write_text(json.dumps(receipt), encoding="utf-8")
            return SimpleNamespace(returncode=returncode, stdout="Human-facing text", stderr="Model: stale")

        with patch.object(task_panel.subprocess, "run", side_effect=ask):
            return task_panel.run_case(case, "http://127.0.0.1:8091", "fixture", 5,
                                       show_answer=show_answer)

    def test_model_and_answer_come_from_receipt(self):
        case = CASES["invoice-due-date"]
        receipt = {"served_model": "fixture", "answer": "18.12.2026"}
        result = self.run_with_receipt(case, receipt)
        self.assertTrue(result["success"], result)
        self.assertEqual(result["served_model"], "fixture")
        self.assertNotIn("answer", result)
        self.assertEqual(self.run_with_receipt(case, receipt, show_answer=True)["answer"], "18.12.2026")
        missing_model = self.run_with_receipt(CASES["invoice-due-date"], {"answer": "18.12.2026"})
        self.assertEqual(missing_model["failure"], "served model unavailable")

    def test_refusal_uses_the_error_code_in_the_receipt(self):
        result = self.run_with_receipt(CASES["invoice-due-date"], {"error_type": "power_budget"},
                                       returncode=1)
        self.assertFalse(result["success"])
        self.assertEqual(result["findings"], {"admission": "power_budget"})

    def test_paired_comparison_counts_prompt_groups_and_cost_of_failures(self):
        def trial(case, baseline, candidate, left, right):
            return ({"case": case, "success": baseline, "seconds": left},
                    {"case": case, "success": candidate, "seconds": right})

        summary = task_panel.paired_summary([
            trial("invoice", True, False, 2, 6), trial("invoice", True, False, 2, 6),
            trial("lookup", True, True, 5, 3), trial("lookup", False, True, 2, 2),
        ])
        self.assertEqual(summary["baseline_only_cases"], 1)
        self.assertEqual(summary["successes"], {"baseline": 3, "candidate": 2})
        self.assertEqual(summary["seconds_per_success"]["candidate"], 8.5)
        self.assertEqual(summary["median_matched_delta_seconds"], -2)

    def test_clarification_has_a_prompt_and_no_model_call(self):
        case = CASES["missing-location"]
        receipt = {"clarification": {"field": "Ort", "prompt": "Für welchen Ort?"}}
        self.assertTrue(self.run_with_receipt(case, receipt)["success"])
        self.assertFalse(self.run_with_receipt(case, {**receipt, "served_model": "fixture"})["success"])
        self.assertFalse(self.run_with_receipt(case, {"answer": "Für welchen Ort?"})["success"])
