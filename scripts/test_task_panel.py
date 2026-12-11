"""Fixture-backed scoring for the public task panel."""

import json
import unittest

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
