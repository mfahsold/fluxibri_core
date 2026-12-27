"""Deterministic tests for search, HTML extraction, BM25 selection, and weather tool wiring."""

from __future__ import annotations

import datetime as _datetime
import json
from pathlib import Path
import sys
import unittest
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parents[2]))

from fluxibri import search_core as core
from fluxibri import tools
from fluxibri.answer_sources import SourceCollector
from fluxibri.tools import FluxibriToolbox, extract_main_text, search_with_source, searxng_search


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
    WEATHER_HTML = (
        "<html><head><title>10-Tage-Wetter Hamburg</title></head>"
        '<body class="has-cookie-banner">'
        "<header><nav>Home Vorhersagen RegenRadar Impressum Datenschutz Login</nav></header>"
        '<div id="onetrust-consent-sdk" class="cookie-banner">'
        "<div>Wir verwenden Cookies und Partnerangebote.</div>"
        "Alle Cookies akzeptieren oder Einstellungen verwalten."
        "</div>"
        "<main>"
        "<h1>10-Tage-Wettervorhersage Hamburg</h1>"
        "<table>"
        "<thead><tr><th>Tag</th><th>Wetter</th><th>Temp</th><th>Regen</th><th>Wind</th></tr></thead>"
        "<tbody>"
        "<tr><td>Sonntag, 27.12.2026</td><td>Bewölkt</td><td>6 °C / 2 °C</td><td>45 % · 1,2 mm</td><td>24 km/h</td></tr>"
        "<tr><td>Montag, 28.12.2026</td><td>Regen</td><td>5 °C / 1 °C</td><td>80 % · 4,8 mm</td><td>31 km/h</td></tr>"
        "<tr><td>Dienstag, 29.12.2026</td><td>Teilweise bewölkt</td><td>4 °C / 0 °C</td><td>20 % · 0,0 mm</td><td>18 km/h</td></tr>"
        "</tbody>"
        "</table>"
        "</main>"
        "<footer>Copyright Wetterdienst · Impressum · Datenschutz</footer>"
        "</body></html>"
    )

    def test_trafilatura_dates_only_regression_falls_back_to_structured_stdlib(self):
        # Live bug (#99): trafilatura stripped wetterdienst.de down to bare dates with 0 temperatures.
        dates_only = (
            "10-Tage-Trend Hamburg\n"
            "Sonntag, 27.12.2026\nMontag, 28.12.2026\nDienstag, 29.12.2026\n"
            "Mittwoch, 30.12.2026\nDonnerstag, 31.12.2026"
        )
        fake_traf = mock.Mock()
        fake_traf.extract.return_value = dates_only

        with mock.patch.object(tools, "trafilatura", fake_traf):
            extracted = extract_main_text(
                self.WEATHER_HTML,
                url="https://wetterdienst.example/Hamburg/10-Tage-Trend/",
                max_chars=4000,
            )

        self.assertIn("\n", extracted)
        self.assertIn("Sonntag, 27.12.2026 | Bewölkt | 6 °C / 2 °C | 45 % · 1,2 mm | 24 km/h", extracted)
        self.assertIn("Montag, 28.12.2026 | Regen | 5 °C / 1 °C | 80 % · 4,8 mm | 31 km/h", extracted)
        self.assertNotIn("Cookies akzeptieren", extracted)
        self.assertNotIn("RegenRadar", extracted)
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
            "<section><h2>Vorhersage</h2>"
            "<div>Morgens: 2 °C</div><div>Mittags: 6 °C</div>"
            "<dl><dt>Wind</dt><dd>24 km/h</dd></dl>"
            "</section>"
            "</body></html>"
        )
        with mock.patch.object(tools, "trafilatura", None):
            extracted = extract_main_text(html, max_chars=2000)

        self.assertNotIn("Nested CMP", extracted)
        self.assertNotIn("Still inside CMP", extracted)
        lines = extracted.splitlines()
        self.assertIn("Vorhersage", lines)
        self.assertIn("Morgens: 2 °C", lines)
        self.assertIn("Mittags: 6 °C", lines)
        self.assertIn("Wind", lines)
        self.assertIn("24 km/h", lines)


class Bm25AndPassageSelectionTests(unittest.TestCase):
    def test_bm25_preserves_dates_temperatures_percentages_and_units(self):
        docs = [
            "Wetter Hamburg Übersicht im Dezember mit allgemeinen Hinweisen.",
            "So 27.12. | Bewölkt | 6 °C / 2 °C | 45 % | 1,2 mm | 24 km/h",
            "Mo 28.12. | Regen | -2° / -5° | 80 % | 5 mm | 35 km/h",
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
        # Regression (#99): wetterprognose page (2175 chars) collapsed to a 58-char title.
        title = "Wetter Dezember 2026: Prognose und Trend für Deutschland"
        body_paragraphs = [
            f"Abschnitt {i}: Zwischen Hochdruck über Mitteleuropa und atlantischen Tiefs "
            f"bleiben die Temperaturen tagsüber zwischen 2 °C und 7 °C mit zeitweiligem Sprühregen."
            for i in range(1, 16)
        ]
        page = "\n\n".join([title, *body_paragraphs])
        selected = core.select_passages(page, "Wetter Vorhersage 27.12.2026", max_chars=1750)
        self.assertGreater(len(selected), 600)
        self.assertLessEqual(len(selected), 1750)
        self.assertIn(title, selected)
        self.assertIn("Abschnitt 1:", selected)
        for piece in selected.split("\n\n"):
            self.assertIn(piece, page)

    def test_select_passages_prefers_dated_forecast_rows_over_seo_intro(self):
        seo_intro = (
            "Das Wetter in Hamburg kann sich im Winter rasch ändern. "
            "Hier finden Sie allgemeine Informationen zur Region und zum Klima."
        )
        other_days = "\n\n".join(
            f"Tag {d:02d}.12.: Wechselhaft bei 3 °C bis 5 °C und mäßigem Wind."
            for d in range(18, 27)
        )
        tomorrow_row = "Sonntag, 27.12.2026 | Bewölkt | 6 °C / 2 °C | 45 % Regen | 1,2 mm | 24 km/h"
        page = "\n\n".join([seo_intro, other_days, tomorrow_row])
        selected = core.select_passages(page, "Wetter Hamburg 27.12.2026", max_chars=300)
        self.assertIn("27.12.2026", selected)
        self.assertIn("6 °C / 2 °C", selected)


class SearchBackupAndSearxngTests(unittest.TestCase):
    def test_searxng_harvests_answers_and_infoboxes_with_dedup(self):
        payload = {
            "answers": [
                {"answer": "Direktwert für Hamburg", "url": "https://answer.example/hh",
                 "title": "Wetter-Antwort", "engine": "instant"},
            ],
            "results": [
                {"title": "Wetter Hamburg", "url": "https://wetter.example/hh",
                 "content": "Regen", "engine": "bing"},
            ],
            "infoboxes": [
                {"infobox": "Hamburg Klima", "content": "Maritimes Klima",
                 "attributes": [{"label": "Höhe", "value": "6 m"}],
                 "urls": [{"title": "Wiki", "url": "https://info.example/hh"}],
                 "engine": "wikidata"},
                {"infobox": "Duplicate", "content": "Dup",
                 "urls": [{"url": "https://wetter.example/hh/"}],
                 "engine": "wikidata"},
            ],
        }
        raw = json.dumps(payload).encode("utf-8")
        with mock.patch("powergate.network.open_endpoint", return_value=_FakeHttpResponse(raw)):
            out = searxng_search("Wetter Hamburg", max_results=5, base_url="http://searx.test")

        self.assertIn("https://answer.example/hh", out)
        self.assertIn("https://wetter.example/hh", out)
        self.assertIn("https://info.example/hh", out)
        self.assertIn("Höhe: 6 m", out)
        self.assertEqual(out.count("https://wetter.example/hh"), 1)

    def test_search_with_source_uses_backup_hits_when_top_three_fail_or_nav_only(self):
        urls = [f"https://site{i}.example/weather" for i in range(1, 6)]
        previews = "\n".join(f"{i}. Wetter Hamburg — {u}" for i, u in enumerate(urls, 1))
        pages = {
            urls[0]: RuntimeError("HTTP 403 Forbidden"),
            urls[1]: "Home Vorhersagen RegenRadar Impressum Datenschutz Login",
            urls[2]: "Wetter Hamburg heute 4 °C und leichter Wind.",
            urls[3]: "Wetter Hamburg morgen 6 °C, 45 % Regen und 24 km/h Wind.",
            urls[4]: "Wetter Hamburg 3-Tage-Trend: Montag 5 °C und Regen.",
        }

        def fake_fetch(url, _max_chars=20000):
            item = pages[url]
            if isinstance(item, Exception):
                raise item
            return item

        collector = SourceCollector(previews=False)
        out = search_with_source(
            "Wetter Hamburg",
            search_fn=lambda *_: previews,
            fetch_fn=fake_fetch,
            sources=collector,
        )
        self.assertIn(urls[2], out)
        self.assertIn(urls[3], out)
        self.assertIn(urls[4], out)
        self.assertEqual([card["url"] for card in collector.cards], [urls[2], urls[3], urls[4]])


class ToolboxWeatherForecastTests(unittest.TestCase):
    def test_toolbox_executes_weather_forecast_end_to_end_with_mocked_json(self):
        geocode_json = {
            "results": [{
                "name": "Hamburg",
                "admin1": "Hamburg",
                "country": "Deutschland",
                "country_code": "DE",
                "latitude": 53.5511,
                "longitude": 9.9937,
                "timezone": "Europe/Berlin",
            }]
        }
        brightsky_json = {
            "weather": [
                {
                    "timestamp": "2026-12-27T09:00:00+01:00",
                    "temperature": 2.0,
                    "precipitation": 0.4,
                    "precipitation_probability": 40,
                    "wind_speed": 18.0,
                    "condition": "dry",
                    "icon": "cloudy",
                },
                {
                    "timestamp": "2026-12-27T14:00:00+01:00",
                    "temperature": 6.0,
                    "precipitation": 0.8,
                    "precipitation_probability": 45,
                    "wind_speed": 24.0,
                    "condition": "rain",
                    "icon": "rain",
                },
            ],
            "sources": [{"station_name": "Hamburg-Fuhlsbüttel"}],
        }

        def fake_fetch_json(url: str, _timeout: float):
            if "geocoding-api.open-meteo.com" in url:
                return geocode_json
            if "api.brightsky.dev" in url:
                return brightsky_json
            raise AssertionError(f"unexpected URL: {url}")

        from fluxibri.weather import run_weather_forecast

        fixed_now = _datetime.datetime(2026, 12, 26, 22, 41, 0)
        toolbox = FluxibriToolbox(
            weather_forecast_fn=lambda **kw: run_weather_forecast(
                **kw, now=fixed_now, fetch_json=fake_fetch_json
            ),
            config_location_fn=lambda: None,
            source_instructions=True,
        )
        collector = SourceCollector(previews=False)
        output = toolbox.run_tool(
            "weather_forecast",
            {"location": "Hamburg", "date": "2026-12-27"},
            sources=collector,
        )

        self.assertFalse(output.startswith("werkzeug-fehler:"), output)
        self.assertIn("Quelle: https://brightsky.dev", output)
        self.assertIn("Beleg [1]", output)
        self.assertIn("27.12.2026", output)
        self.assertIn("Hamburg", output)
        self.assertIn("6", output)
        self.assertEqual(len(collector.cards), 1)
        self.assertEqual(collector.cards[0]["url"], "https://brightsky.dev")
        self.assertIn("BrightSky", collector.cards[0]["title"])

    def test_toolbox_weather_forecast_fails_closed_without_cards_when_location_missing(self):
        from fluxibri.weather import run_weather_forecast

        fixed_now = _datetime.datetime(2026, 12, 26, 22, 41, 0)
        toolbox = FluxibriToolbox(
            weather_forecast_fn=lambda **kw: run_weather_forecast(
                **kw, now=fixed_now, fetch_json=lambda *_: self.fail("no network without location")
            ),
            config_location_fn=lambda: None,
            source_instructions=True,
        )
        collector = SourceCollector(previews=False)
        output = toolbox.run_tool("weather_forecast", {"location": ""}, sources=collector)
        self.assertTrue(output.startswith("werkzeug-fehler:"), output)
        self.assertIn("Ort", output)
        self.assertEqual(collector.cards, [])

    def test_toolbox_weather_forecast_uses_configured_location_from_config(self):
        import os
        import tempfile

        brightsky_json = {
            "weather": [
                {
                    "timestamp": "2026-12-27T12:00:00+01:00",
                    "temperature": 5.5,
                    "precipitation": 0.0,
                    "precipitation_probability": 10,
                    "wind_speed": 14.0,
                    "condition": "dry",
                    "icon": "partly-cloudy-day",
                }
            ],
            "sources": [{"station_name": "Hamburg-Fuhlsbüttel"}],
        }
        cfg = {
            "schema": 1,
            "location": {
                "city": "Hamburg",
                "lat": 53.5511,
                "lon": 9.9937,
                "timezone": "Europe/Berlin",
            },
        }
        with tempfile.TemporaryDirectory() as tmpdir:
            cfg_path = Path(tmpdir) / "config.json"
            cfg_path.write_text(json.dumps(cfg), encoding="utf-8")
            with mock.patch.dict(os.environ, {"FLUXIBRI_CONFIG": str(cfg_path)}), \
                    mock.patch("fluxibri.weather._default_fetch_json", return_value=brightsky_json), \
                    mock.patch("fluxibri.weather._datetime") as fake_dt:
                fake_dt.datetime.now.return_value = _datetime.datetime(2026, 12, 26, 22, 41, 0)
                fake_dt.timedelta = _datetime.timedelta
                fake_dt.date = _datetime.date
                collector = SourceCollector(previews=False)
                output = FluxibriToolbox(source_instructions=True).run_tool(
                    "weather_forecast", {"date": "2026-12-27"}, sources=collector
                )
        self.assertFalse(output.startswith("werkzeug-fehler:"), output)
        self.assertIn("Quelle: https://brightsky.dev", output)
        self.assertIn("Beleg [1]", output)
        self.assertIn("Hamburg", output)
        self.assertEqual(len(collector.cards), 1)

    def test_toolbox_weather_forecast_rejects_boolean_days(self):
        toolbox = FluxibriToolbox(
            weather_forecast_fn=lambda **_kw: self.fail("should not execute"),
            config_location_fn=lambda: None,
        )
        collector = SourceCollector(previews=False)
        output = toolbox.run_tool("weather_forecast", {"location": "Hamburg", "days": True}, sources=collector)
        self.assertTrue(output.startswith("werkzeug-fehler:"))
        self.assertEqual(collector.cards, [])


if __name__ == "__main__":
    unittest.main()
