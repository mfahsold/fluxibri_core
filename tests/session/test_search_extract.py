"""Deterministic tests for generic search, HTML extraction, and BM25 passage selection."""

from __future__ import annotations

import json
from pathlib import Path
import sys
import unittest
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parents[2]))

from fluxibri import search_core as core
from fluxibri import tools
from fluxibri.answer_sources import SourceCollector
from fluxibri.tools import extract_main_text, search_with_source, searxng_search


class _FakeHttpResponse:
    def __init__(self, payload: bytes):
        self._payload = payload

    def read(self, _limit: int = -1) -> bytes:
        return self._payload

    def __enter__(self):
        return self

    def __exit__(self, *_exc):
        return False


class TrafilaturaAndHtmlExtractorTests(unittest.TestCase):
    STRUCTURED_TABLE_HTML = (
        "<html><head><title>Messwerte und Tagesübersicht</title></head>"
        '<body class="has-cookie-banner">'
        "<header><nav>Home Startseite Impressum Datenschutz Kontakt Login</nav></header>"
        '<div id="onetrust-consent-sdk" class="cookie-banner">'
        "<div>Wir verwenden Cookies und Partnerangebote.</div>"
        "Alle Cookies akzeptieren oder Einstellungen verwalten."
        "</div>"
        "<main>"
        "<h1>Tagesübersicht Station Nord</h1>"
        "<table>"
        "<thead><tr><th>Datum</th><th>Status</th><th>Temperatur</th><th>Anteil</th><th>Geschwindigkeit</th></tr></thead>"
        "<tbody>"
        "<tr><td>Sonntag, 27.12.2026</td><td>Normal</td><td>6 °C / 2 °C</td><td>45 % · 1,2 mm</td><td>24 km/h</td></tr>"
        "<tr><td>Montag, 28.12.2026</td><td>Erhöht</td><td>5 °C / 1 °C</td><td>80 % · 4,8 mm</td><td>31 km/h</td></tr>"
        "<tr><td>Dienstag, 29.12.2026</td><td>Ruhig</td><td>4 °C / 0 °C</td><td>20 % · 0,0 mm</td><td>18 km/h</td></tr>"
        "</tbody>"
        "</table>"
        "</main>"
        "<footer>Copyright Portal · Impressum · Datenschutz</footer>"
        "</body></html>"
    )

    def test_trafilatura_dates_only_regression_falls_back_to_structured_stdlib(self):
        # When trafilatura strips a structured table down to bare dates with 0 measurements,
        # extract_main_text falls back to the richer newline/table-preserving stdlib extractor.
        dates_only = (
            "Tagesübersicht Station Nord\n"
            "Sonntag, 27.12.2026\nMontag, 28.12.2026\nDienstag, 29.12.2026\n"
            "Mittwoch, 30.12.2026\nDonnerstag, 31.12.2026"
        )
        fake_traf = mock.Mock()
        fake_traf.extract.return_value = dates_only

        with mock.patch.object(tools, "trafilatura", fake_traf):
            extracted = extract_main_text(
                self.STRUCTURED_TABLE_HTML,
                url="https://data.example/station-nord/tagesuebersicht/",
                max_chars=4000,
            )

        self.assertIn("\n", extracted)
        self.assertIn("Sonntag, 27.12.2026 | Normal | 6 °C / 2 °C | 45 % · 1,2 mm | 24 km/h", extracted)
        self.assertIn("Montag, 28.12.2026 | Erhöht | 5 °C / 1 °C | 80 % · 4,8 mm | 31 km/h", extracted)
        self.assertNotIn("Cookies akzeptieren", extracted)
        self.assertNotIn("Startseite", extracted)
        self.assertNotIn("Impressum", extracted)

    def test_trafilatura_is_kept_for_normal_prose_articles(self):
        article = (
            "Die europäische Fusionsforschung macht bei Wendelstein 7-X und ITER Fortschritte. "
            "Forschende erreichten längere Plasmadauern und stabilere Magnetfelder im Versuchsbetrieb. "
        ) * 6
        html = f"<html><body><nav>Menü</nav><main><article><p>{article}</p></article></main></body></html>"
        fake_traf = mock.Mock()
        fake_traf.extract.return_value = "TRAFILATURA_CLEAN: " + article

        with mock.patch.object(tools, "trafilatura", fake_traf):
            extracted = extract_main_text(html, url="https://news.example/fusion", max_chars=4000)

        self.assertTrue(extracted.startswith("TRAFILATURA_CLEAN:"))

    def test_stdlib_extractor_keeps_block_newlines_table_cells_and_skips_nested_cmp(self):
        html = (
            '<html class="cookie-accepted"><body class="has-cmp">'
            '<div class="usercentrics-root"><div>Nested CMP text</div>Still inside CMP</div>'
            "<section><h2>Messreihe</h2>"
            "<div>Morgens: 2 °C</div><div>Mittags: 6 °C</div>"
            "<dl><dt>Durchsatz</dt><dd>24 km/h</dd></dl>"
            "</section>"
            "</body></html>"
        )
        with mock.patch.object(tools, "trafilatura", None):
            extracted = extract_main_text(html, max_chars=2000)

        self.assertNotIn("Nested CMP", extracted)
        self.assertNotIn("Still inside CMP", extracted)
        lines = extracted.splitlines()
        self.assertIn("Messreihe", lines)
        self.assertIn("Morgens: 2 °C", lines)
        self.assertIn("Mittags: 6 °C", lines)
        self.assertIn("Durchsatz", lines)
        self.assertIn("24 km/h", lines)


class Bm25AndPassageSelectionTests(unittest.TestCase):
    def test_bm25_preserves_dates_temperatures_percentages_and_units(self):
        docs = [
            "Station Nord Übersicht im Dezember mit allgemeinen Hinweisen.",
            "So 27.12. | Normal | 6 °C / 2 °C | 45 % | 1,2 mm | 24 km/h",
            "Mo 28.12. | Erhöht | -2° / -5° | 80 % | 5 mm | 35 km/h",
        ]
        # Full ISO/German date matches compact DD.MM. row.
        scores_date = core.bm25_scores("27.12.2026", docs)
        self.assertGreater(scores_date[1], 0.0)
        self.assertEqual(scores_date[0], 0.0)
        self.assertEqual(scores_date[2], 0.0)

        scores_iso = core.bm25_scores("2026-12-27", docs)
        self.assertGreater(scores_iso[1], 0.0)

        scores_prose = core.bm25_scores("27. Dezember 2026", docs)
        self.assertGreater(scores_prose[1], 0.0)

        # Temperatures, percentages, and short units are tokenized and scored.
        self.assertGreater(core.bm25_scores("-2°", docs)[2], 0.0)
        self.assertGreater(core.bm25_scores("6°C 45% mm km/h", docs)[1],
                           core.bm25_scores("6°C 45% mm km/h", docs)[0])

    def test_select_passages_does_not_strand_on_short_title_match(self):
        # When passage 0 is a short 58-char title match and body passages have 0 BM25 overlap,
        # select_passages must still fill a useful excerpt rather than collapsing to 58 chars.
        title = "Monatsbericht Dezember 2026: Übersicht und Kennzahlen Nord"
        body_paragraphs = [
            f"Abschnitt {i}: Die Anlage erreichte stabile Messwerte zwischen 2 °C und 7 °C "
            f"sowie einen gleichmäßigen Tagesverlauf ohne größere Ausreißer."
            for i in range(1, 16)
        ]
        page = "\n\n".join([title, *body_paragraphs])
        selected = core.select_passages(page, "Monatsbericht 27.12.2026", max_chars=1750)
        self.assertGreater(len(selected), 600)
        self.assertLessEqual(len(selected), 1750)
        self.assertIn(title, selected)
        self.assertIn("Abschnitt 1:", selected)
        for piece in selected.split("\n\n"):
            self.assertIn(piece, page)

    def test_select_passages_prefers_dated_table_rows_over_generic_intro(self):
        intro = (
            "Die Messwerte an Station Nord ändern sich im Jahresverlauf deutlich. "
            "Hier finden Sie allgemeine Erläuterungen zur Region und zur Auswertung."
        )
        other_days = "\n\n".join(
            f"Tag {d:02d}.12.: Ruhiger Verlauf bei 3 °C bis 5 °C und mäßigem Durchsatz."
            for d in range(18, 27)
        )
        target_row = "Sonntag, 27.12.2026 | Normal | 6 °C / 2 °C | 45 % | 1,2 mm | 24 km/h"
        page = "\n\n".join([intro, other_days, target_row])
        selected = core.select_passages(page, "Station Nord 27.12.2026", max_chars=300)
        self.assertIn("27.12.2026", selected)
        self.assertIn("6 °C / 2 °C", selected)


class SearchBackupAndSearxngTests(unittest.TestCase):
    def test_searxng_harvests_answers_and_infoboxes_with_dedup(self):
        payload = {
            "answers": [
                {"answer": "Direktwert für Station Nord", "url": "https://answer.example/nord",
                 "title": "Direktantwort", "engine": "instant"},
            ],
            "results": [
                {"title": "Station Nord Übersicht", "url": "https://portal.example/nord",
                 "content": "Aktuelle Daten", "engine": "bing"},
            ],
            "infoboxes": [
                {"infobox": "Station Nord", "content": "Referenzstandort",
                 "attributes": [{"label": "Höhe", "value": "6 m"}],
                 "urls": [{"title": "Wiki", "url": "https://info.example/nord"}],
                 "engine": "wikidata"},
                {"infobox": "Duplicate", "content": "Dup",
                 "urls": [{"url": "https://portal.example/nord/"}],
                 "engine": "wikidata"},
            ],
        }
        raw = json.dumps(payload).encode("utf-8")
        with mock.patch("fluxibri.network_profile.open_endpoint", return_value=_FakeHttpResponse(raw)):
            out = searxng_search("Station Nord", max_results=5, base_url="http://searx.test")

        self.assertIn("https://answer.example/nord", out)
        self.assertIn("https://portal.example/nord", out)
        self.assertIn("https://info.example/nord", out)
        self.assertIn("Höhe: 6 m", out)
        self.assertEqual(out.count("https://portal.example/nord"), 1)

    def test_search_with_source_uses_backup_hits_when_top_three_fail_or_nav_only(self):
        urls = [f"https://site{i}.example/report" for i in range(1, 6)]
        previews = "\n".join(f"{i}. Station Nord Bericht — {u}" for i, u in enumerate(urls, 1))
        pages = {
            urls[0]: RuntimeError("HTTP 403 Forbidden"),
            urls[1]: "Home Startseite Impressum Datenschutz Kontakt Login",
            urls[2]: "Station Nord Bericht: heute 4 °C und stabiler Betrieb.",
            urls[3]: "Station Nord Bericht: 27.12. 6 °C, 45 % Anteil und 24 km/h.",
            urls[4]: "Station Nord Bericht: 28.12. 5 °C und erhöhter Wert.",
        }

        def fake_fetch(url, _max_chars=20000):
            item = pages[url]
            if isinstance(item, Exception):
                raise item
            return item

        collector = SourceCollector(previews=False)
        out = search_with_source(
            "Station Nord Bericht",
            search_fn=lambda *_: previews,
            fetch_fn=fake_fetch,
            sources=collector,
        )
        self.assertIn(urls[2], out)
        self.assertIn(urls[3], out)
        self.assertIn(urls[4], out)
        self.assertEqual([card["url"] for card in collector.cards], [urls[2], urls[3], urls[4]])


if __name__ == "__main__":
    unittest.main()
