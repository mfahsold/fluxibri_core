"""Properties of the pure retrieval core: total, deterministic, bounded."""

import math
from pathlib import Path
import sys
import unittest

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from fluxibri import search_core as core  # noqa: E402


class NormalizationTest(unittest.TestCase):
    def test_normalize_is_nfc_and_idempotent(self):
        raw = "  Cafe\u0301   mit   Milch\n"
        once = core.normalize_query(raw)
        self.assertEqual(once, "Café mit Milch")
        self.assertEqual(once, core.normalize_query(once))

    def test_fold_is_idempotent_and_folds_german(self):
        self.assertEqual(core.fold_text("ÄÖÜß"), "aeoeuess")
        for text in ("", "Fusionskraftwerk", "Übermorgen", "Straße"):
            folded = core.fold_text(text)
            self.assertEqual(folded, core.fold_text(folded), text)


class HitIdentityTest(unittest.TestCase):
    def test_canonical_url_ignores_case_port_fragment_and_trailing_slash(self):
        self.assertEqual(
            core.canonical_url("HTTPS://Example.COM:443/a/?b=1#x"),
            "https://example.com/a?b=1")
        self.assertEqual(
            core.canonical_url("http://example.com:80/a/"),
            "http://example.com/a")
        self.assertEqual(
            core.canonical_url("http://example.com:8092/x/"),
            "http://example.com:8092/x")
        # The default port depends on the scheme: :80 is not default for https.
        self.assertEqual(
            core.canonical_url("https://example.com:80/x"),
            "https://example.com:80/x")

    def test_dedupe_keeps_the_first_hit_and_is_stable(self):
        hits = [core.SearchHit("https://a/"), core.SearchHit("https://a"),
                core.SearchHit("https://b/")]
        first = tuple(hit.url for hit in core.dedupe_hits(hits))
        self.assertEqual(first, ("https://a/", "https://b/"))
        self.assertEqual(first, tuple(hit.url for hit in core.dedupe_hits(hits)))

    def test_malformed_urls_are_total(self):
        for url in ("", "not a url", "http://[::1", "http://x:bad/"):
            with self.subTest(url=url):
                self.assertIsInstance(core.canonical_url(url), str)


class Bm25Test(unittest.TestCase):
    def test_scores_are_permutation_equivariant(self):
        documents = ["alpha beta", "gamma delta", "beta gamma"]
        scores = core.bm25_scores("beta gamma", documents)
        order = (2, 0, 1)
        permuted = [documents[index] for index in order]
        permuted_scores = core.bm25_scores("beta gamma", permuted)
        for new, old in enumerate(order):
            self.assertAlmostEqual(scores[old], permuted_scores[new])

    def test_scores_are_finite_and_non_negative(self):
        documents = ["", "abc", "übergröße", "🎉 abc"]
        for query in ("", "a", "übergrößé", "x" * 10000, "🎉"):
            with self.subTest(query=query[:20]):
                scores = core.bm25_scores(query, documents)
                self.assertEqual(len(scores), len(documents))
                for score in scores:
                    self.assertTrue(math.isfinite(score))
                    self.assertGreaterEqual(score, 0.0)


class SelectionTest(unittest.TestCase):
    TEXT = ("\n\n".join(
        "Absatz %d über ein anderes Thema und noch etwas Text." % index
        for index in range(30))
        + "\n\nITER ist das modernste Fusionskraftwerk in Europa "
          "und steht in Cadarache.")

    def test_budget_is_never_exceeded(self):
        for budget in (0, 1, 10, 100, 1000, 3500):
            with self.subTest(budget=budget):
                out = core.select_passages(
                    self.TEXT, "modernstes Fusionskraftwerk Europa", budget)
                self.assertLessEqual(len(out), budget)

    def test_invalid_budgets_are_clamped_not_sliced_from_the_end(self):
        query = "modernstes Fusionskraftwerk Europa"
        self.assertEqual(core.select_passages(self.TEXT, query, -5), "")
        self.assertLessEqual(len(core.select_passages(self.TEXT, query, None)), 0)
        self.assertLessEqual(len(core.select_passages(self.TEXT, query, "10")), 10)

    def test_output_pieces_are_substrings_of_the_input(self):
        out = core.select_passages(self.TEXT, "Fusionskraftwerk Europa", 500)
        for piece in out.split("\n\n"):
            self.assertIn(piece, self.TEXT)

    def test_is_deterministic(self):
        first = core.select_passages(self.TEXT, "Fusionskraftwerk Europa", 500)
        for _ in range(5):
            self.assertEqual(
                first, core.select_passages(
                    self.TEXT, "Fusionskraftwerk Europa", 500))

    def test_total_on_odd_inputs(self):
        for text in ("", " ", "\x00", "🎉" * 100, "a\nb\nc", "ü" * 10000):
            for query in ("", "ü", "🎉", "a b", "Fusionskraftwerk"):
                with self.subTest(text=text[:10], query=query):
                    out = core.select_passages(text, query, 50)
                    self.assertIsInstance(out, str)
                    self.assertLessEqual(len(out), 50)

    def test_select_passages_filters_leading_accessibility_and_menu_chrome(self):
        page = (
            "Hinweise zur Barrierefreiheit\n"
            "Zum Inhalt springen\n"
            "Zur Fußzeile springen\n"
            "Startseite\nAktuelles\nService\nKontakt\nPresse\n"
            "Donnerstag, 31.12.2026: Tarifpreis 28,5 ct/kWh ab 09:00 Uhr.\n"
            "© 2026 Beispielportal"
        )
        out = core.select_passages(page, "Tarifpreis 31.12.2026", 400)
        self.assertIn("28,5 ct/kWh", out)
        self.assertNotIn("Zum Inhalt springen", out)
        self.assertNotIn("Barrierefreiheit", out)
        self.assertNotIn("Startseite", out)
        self.assertNotIn("© 2026", out)
        for piece in out.split("\n\n"):
            self.assertIn(piece, page)

    def test_select_passages_returns_empty_for_chrome_only_page(self):
        chrome = (
            "Skip to main content\n"
            "Hinweise zur Barrierefreiheit\n"
            "Zum Inhalt springen\n"
            "© 2026 Portal"
        )
        self.assertEqual(core.select_passages(chrome, "Tarif 31.12.2026", 500), "")


class ChromeAndEvidenceTest(unittest.TestCase):
    def test_strip_page_chrome_is_idempotent_and_preserves_tables_and_prose(self):
        raw = (
            "Skip to main content\n"
            "Hinweise zur Barrierefreiheit\n"
            "Zum Inhalt springen\n"
            "Zur Fußzeile springen\n"
            "Startseite\n"
            "Themen\n"
            "Service\n"
            "Kontakt\n"
            "Über uns\n"
            "\n"
            "Tagesbericht Nord\n"
            "| Datum | Wert | Anteil |\n"
            "| 31.12.2026 | 4 °C | 80 % |\n"
            "\n"
            "Die Anlage läuft im Normalbetrieb ohne Einschränkungen.\n"
            "Aktuell keine neuen Meldungen vorhanden.\n"
            "© 2026 Beispiel GmbH\n"
        )
        cleaned = core.strip_page_chrome(raw)
        self.assertEqual(cleaned, core.strip_page_chrome(cleaned))
        self.assertIn("| 31.12.2026 | 4 °C | 80 % |", cleaned)
        self.assertIn("Normalbetrieb ohne Einschränkungen.", cleaned)
        for noise in (
            "Skip to main content",
            "Barrierefreiheit",
            "Zum Inhalt springen",
            "Zur Fußzeile springen",
            "Startseite",
            "Aktuell keine neuen Meldungen",
            "© 2026",
        ):
            self.assertNotIn(noise, cleaned)

    def test_assess_rejects_chrome_only_and_offtopic_voucher_boilerplate(self):
        voucher_page = (
            "Hinweise zur Barrierefreiheit\n"
            "Zum Inhalt springen\n"
            "Zur Fußzeile springen\n"
            "Insel Sylt Tourismus-Service\n"
            "Der Online-Verkauf von Gutscheinen ist derzeit nicht möglich.\n"
            "Aktuell keine neuen Meldungen vorhanden.\n"
        )
        for query in (
            "Sylt Wetter am 31.12.2026",
            "Wie wird das Wetter morgen in Sylt?",
            "Sylt Strompreis am 31.12.2026",
        ):
            with self.subTest(query=query):
                ev = core.assess_source_evidence(voucher_page, query)
                self.assertFalse(ev.substantive)
                self.assertEqual(ev.reason, "boilerplate_or_offtopic")
                self.assertFalse(ev.has_concrete_values)

        chrome_only = "Skip to content\nCookie-Einstellungen\n© 2026 Example"
        ev_chrome = core.assess_source_evidence(chrome_only, "Berlin Fahrplan")
        self.assertFalse(ev_chrome.substantive)
        self.assertEqual(ev_chrome.reason, "boilerplate_or_offtopic")
        self.assertEqual(ev_chrome.content_chars, 0)

    def test_assess_detects_empty_dynamic_date_shells(self):
        js_widget_shell = (
            "Startseite\n"
            "Übersicht\n"
            "Karten\n"
            "Archiv\n"
            "Kontakt\n"
            "30.12.2026\n"
            "Mittwoch, 30.12.2026\n"
            "31.12.2026\n"
            "Donnerstag, 31.12.2026\n"
            "Detailansicht für Sylt-Ost\n"
            "© 2026 Portal.de\n"
        )
        ev_widget = core.assess_source_evidence(js_widget_shell, "Sylt Werte am 31.12.2026")
        self.assertFalse(ev_widget.substantive)
        self.assertEqual(ev_widget.reason, "empty_dynamic_shell")
        self.assertFalse(ev_widget.has_concrete_values)

        empty_table_shell = (
            "Tagesübersicht Nord\n"
            "| 30.12.2026 | 31.12.2026 | 01.01.2027 | 02.01.2027 |\n"
            "| --- | --- | --- | --- |\n"
        )
        ev_table = core.assess_source_evidence(empty_table_shell, "Nord Bericht am 31.12.2026")
        self.assertFalse(ev_table.substantive)
        self.assertEqual(ev_table.reason, "empty_dynamic_shell")
        self.assertFalse(ev_table.has_concrete_values)

    def test_assess_flags_evergreen_overviews_only_for_date_specific_queries(self):
        overview_with_empty_dates = (
            "Beste Reisezeit für Sylt und Jahresdurchschnitt\n"
            "Im allgemeinen Überblick liegen die langjährigen Durchschnittswerte "
            "im Sommer bei 20 °C und im Winter bei 3 °C.\n"
            "| 30.12.2026 | 31.12.2026 | 01.01.2027 |\n"
        )
        ev_dated = core.assess_source_evidence(overview_with_empty_dates, "Sylt Daten am 31.12.2026")
        self.assertTrue(ev_dated.substantive)
        self.assertTrue(ev_dated.evergreen_overview)
        self.assertEqual(ev_dated.reason, "evergreen_overview")

        ev_relative = core.assess_source_evidence(overview_with_empty_dates, "Sylt Daten morgen")
        self.assertTrue(ev_relative.evergreen_overview)

        # Undated overview query genuinely wants the evergreen page.
        ev_undated = core.assess_source_evidence(overview_with_empty_dates, "Beste Reisezeit Sylt")
        self.assertTrue(ev_undated.substantive)
        self.assertFalse(ev_undated.evergreen_overview)
        self.assertEqual(ev_undated.reason, "ok")

        # Multi-month seasonal price table without a dated 31.12.2026 entry is also evergreen.
        seasonal_prices = (
            "Hotelpreise Berlin nach Monaten\n"
            "Januar: 85 €, Februar: 90 €, März: 105 €, April: 120 €, Mai: 135 €.\n"
        )
        ev_seasonal = core.assess_source_evidence(seasonal_prices, "Hotelpreise Berlin am 31.12.2026")
        self.assertTrue(ev_seasonal.evergreen_overview)

    def test_assess_accepts_legitimate_dated_tables_and_dated_prose(self):
        dated_table = (
            "Messstation Sylt\n"
            "| Datum | Wert | Wind | Anteil |\n"
            "| Mittwoch, 30.12.2026 | 5 °C / 2 °C | 22 km/h | 30 % |\n"
            "| Donnerstag, 31.12.2026 | 4 °C / 1 °C | 35 km/h | 80 % |\n"
        )
        ev_table = core.assess_source_evidence(dated_table, "Sylt Messstation am 31.12.2026")
        self.assertTrue(ev_table.substantive)
        self.assertEqual(ev_table.reason, "ok")
        self.assertTrue(ev_table.has_concrete_values)
        self.assertFalse(ev_table.evergreen_overview)

        dated_prose = (
            "Stadtbibliothek Freiburg — Feiertagsregelung\n"
            "Am Donnerstag, 31.12.2026 bleibt die Stadtbibliothek Freiburg ganztägig geschlossen.\n"
            "Ab dem 02.01.2027 gelten wieder die regulären Zeiten.\n"
        )
        ev_prose = core.assess_source_evidence(dated_prose, "Stadtbibliothek Freiburg am 31.12.2026")
        self.assertTrue(ev_prose.substantive)
        self.assertEqual(ev_prose.reason, "ok")
        self.assertFalse(ev_prose.evergreen_overview)

        tariff_page = (
            "Tarifübersicht Strom 2026\n"
            "Der Arbeitspreis beträgt 29,4 ct/kWh bei einem Grundpreis von 11,90 € pro Monat.\n"
        )
        ev_tariff = core.assess_source_evidence(tariff_page, "Strom Tarifübersicht")
        self.assertTrue(ev_tariff.substantive)
        self.assertTrue(ev_tariff.has_concrete_values)
        self.assertFalse(ev_tariff.evergreen_overview)


class UngroundedMeasurementsTest(unittest.TestCase):
    def test_catches_fabricated_temperatures_prices_percentages_and_specs(self):
        evidence = "Quelle: https://example.org/overview\n| 30.12.2026 | 31.12.2026 |"
        self.assertEqual(
            core.find_ungrounded_measurements(
                "Trocken mit Temperaturen zwischen 20°C und 25°C [2].", evidence
            ),
            ("20°C", "25°C"),
        )
        self.assertEqual(
            core.find_ungrounded_measurements(
                "Werte zwischen 20 und 25 °C bei 85% Anteil und 49 € Gebühr.", evidence
            ),
            ("20 °C", "25 °C", "85%", "49 €"),
        )
        self.assertEqual(
            core.find_ungrounded_measurements(
                "Wind 45 km/h, 1013 hPa, 12 mm, 2025 €, 250 ms auf 16 GB RAM, offen bis 19:30 Uhr.",
                "Keine konkreten Werte vorhanden.",
            ),
            ("45 km/h", "1013 hPa", "12 mm", "2025 €", "250 ms", "16 GB", "19:30 Uhr"),
        )

    def test_allows_measurements_backed_by_evidence_or_context_variants(self):
        evidence = (
            "Station Nord: 20 °C, Tiefstwert -2°, Eintritt 12.50 EUR, "
            "Speicher 1.200 EUR, geöffnet 09:00–18:00, Wind 24 km/h."
        )
        context = "Was kostet ein 50 kWh Speicher im Vergleich?"
        answer = (
            "Laut Beleg [1] liegen die Werte bei 20,0°C und −2 °C, 24 km/h Wind, "
            "12,50 € Eintritt, 1200 € für das Paket, offen von 9 Uhr bis 18 Uhr "
            "bei einem 50 kWh Speicher am 31.12.2026."
        )
        self.assertEqual(
            core.find_ungrounded_measurements(answer, evidence, context=context),
            (),
        )

    def test_table_header_unit_backs_bare_cell_without_cross_unit_leakage(self):
        table_evidence = "| Datum | Temperatur (°C) | Anteil (%) |\n| --- | --- | --- |\n| 31.12.2026 | 6 | 45 |"
        self.assertEqual(
            core.find_ungrounded_measurements("Es wurden 6 °C und 45 % gemessen.", table_evidence),
            (),
        )
        # 20 EUR + 5 °C must NOT back a fabricated "20 °C".
        cross_unit = "Der Eintritt kostet 20 EUR und die Temperatur lag bei 5 °C."
        self.assertEqual(
            core.find_ungrounded_measurements("Es werden 20 °C erwartet.", cross_unit),
            ("20 °C",),
        )

    def test_ignores_calendar_dates_citations_and_urls(self):
        answer = (
            "Am 30.12.2026 und 31.12.2026 (ISO 2026-12-31) liegen laut [1, 2] "
            "auf https://example.org/2026/500W keine konkreten Zahlen vor."
        )
        self.assertEqual(core.find_ungrounded_measurements(answer, ""), ())


if __name__ == "__main__":
    unittest.main()
