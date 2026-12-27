"""Deterministic unit tests for structured weather forecasts, location config, and routing."""

from __future__ import annotations

import datetime
import json
import tempfile
import unittest
import urllib.error
from pathlib import Path

from fluxibri import config, prompts, task_profile, tool_catalog, weather
from fluxibri.tool_access import ToolAccess
from fluxibri.tool_intent import ToolIntent


_FIXED_NOW = datetime.datetime(2026, 12, 26, 22, 41, 0)


def _brightsky_fixture() -> dict:
    return {
        "sources": [{"station_name": "Hamburg-Fuhlsbüttel"}],
        "weather": [
            {
                "timestamp": "2026-12-27T08:00:00+01:00",
                "temperature": 2.1,
                "precipitation": 0.4,
                "precipitation_probability": 40,
                "wind_speed": 18.0,
                "icon": "cloudy",
                "condition": "dry",
            },
            {
                "timestamp": "2026-12-27T14:00:00+01:00",
                "temperature": 6.2,
                "precipitation": 0.8,
                "precipitation_probability": 45,
                "wind_speed": 24.3,
                "icon": "cloudy",
                "condition": "dry",
            },
            {
                "timestamp": "2026-12-27T20:00:00+01:00",
                "temperature": 3.0,
                "precipitation": 0.0,
                "precipitation_probability": 20,
                "wind_speed": 15.0,
                "icon": "partly-cloudy-night",
                "condition": "dry",
            },
        ],
    }


def _open_meteo_fixture(tz: str = "Europe/Berlin") -> dict:
    return {
        "timezone": tz,
        "daily": {
            "time": ["2026-12-26", "2026-12-27", "2026-12-28"],
            "weather_code": [3, 61, 1],
            "temperature_2m_max": [5.1, 6.4, 4.2],
            "temperature_2m_min": [1.0, 2.2, -0.4],
            "apparent_temperature_max": [2.8, 4.0, 1.9],
            "apparent_temperature_min": [-1.2, 0.1, -3.0],
            "precipitation_sum": [0.0, 1.2, 0.0],
            "precipitation_probability_max": [10, 45, 5],
            "wind_speed_10m_max": [19.4, 24.1, 14.0],
        },
    }


def _geocode_fixture(name: str, lat: float, lon: float, country: str, tz: str) -> dict:
    return {
        "results": [
            {
                "name": name,
                "latitude": lat,
                "longitude": lon,
                "country": country,
                "timezone": tz,
            }
        ]
    }


class WeatherEngineTest(unittest.TestCase):
    def test_brightsky_de_success_aggregates_daily_values(self):
        seen_urls = []

        def fake_fetch(url: str, timeout: float):
            seen_urls.append(url)
            if "geocoding-api.open-meteo.com" in url:
                return _geocode_fixture("Hamburg", 53.5511, 9.9937, "Deutschland", "Europe/Berlin")
            if "api.brightsky.dev" in url:
                return _brightsky_fixture()
            raise AssertionError(f"unexpected URL: {url}")

        res = weather.run_weather_forecast(
            "Hamburg",
            date="2026-12-27",
            now=_FIXED_NOW,
            fetch_json=fake_fetch,
        )
        self.assertTrue(res.ok)
        self.assertEqual(res.error_code, "")
        self.assertEqual(res.place, "Hamburg, Deutschland")
        self.assertEqual(res.source_url, "https://brightsky.dev")
        self.assertIn("BrightSky / DWD", res.source_title)
        self.assertIn("Sonntag, 27.12.2026", res.text)
        self.assertIn("Bewölkt", res.text)
        self.assertIn("Min 2 °C / Max 6 °C", res.text)
        self.assertIn("Niederschlag 1,2 mm (45 %)", res.text)
        self.assertIn("Wind bis 24 km/h", res.text)
        self.assertIn("Morgens 2 °C, Mittags 6 °C, Abends 3 °C", res.text)
        self.assertEqual(len(seen_urls), 2)
        self.assertTrue(any("api.brightsky.dev" in u for u in seen_urls))

    def test_brightsky_failure_falls_back_to_open_meteo(self):
        seen_urls = []

        def fake_fetch(url: str, timeout: float):
            seen_urls.append(url)
            if "geocoding-api.open-meteo.com" in url:
                return _geocode_fixture("Hamburg", 53.5511, 9.9937, "Deutschland", "Europe/Berlin")
            if "api.brightsky.dev" in url:
                raise urllib.error.URLError("brightsky temporarily down")
            if "api.open-meteo.com" in url:
                return _open_meteo_fixture("Europe/Berlin")
            raise AssertionError(f"unexpected URL: {url}")

        res = weather.run_weather_forecast(
            "Hamburg",
            date="2026-12-27",
            now=_FIXED_NOW,
            fetch_json=fake_fetch,
        )
        self.assertTrue(res.ok)
        self.assertEqual(res.source_url, "https://open-meteo.com")
        self.assertIn("Open-Meteo", res.source_title)
        self.assertIn("Sonntag, 27.12.2026", res.text)
        self.assertIn("Leichter Regen", res.text)
        self.assertIn("Min 2 °C / Max 6 °C", res.text)
        self.assertIn("Niederschlag 1,2 mm (45 %)", res.text)
        self.assertEqual(len(seen_urls), 3)

    def test_global_non_de_city_uses_open_meteo_directly(self):
        seen_urls = []

        def fake_fetch(url: str, timeout: float):
            seen_urls.append(url)
            if "geocoding-api.open-meteo.com" in url:
                return _geocode_fixture("Kuala Lumpur", 3.1390, 101.6869, "Malaysia", "Asia/Kuala_Lumpur")
            if "api.open-meteo.com" in url:
                return {
                    "timezone": "Asia/Kuala_Lumpur",
                    "daily": {
                        "time": ["2026-12-26", "2026-12-27", "2026-12-28"],
                        "weather_code": [95, 80, 2],
                        "temperature_2m_max": [32.0, 31.4, 32.5],
                        "temperature_2m_min": [24.0, 23.6, 24.2],
                        "apparent_temperature_max": [36.0, 35.1, 36.2],
                        "apparent_temperature_min": [26.0, 25.4, 26.1],
                        "precipitation_sum": [12.4, 5.5, 0.2],
                        "precipitation_probability_max": [85, 70, 20],
                        "wind_speed_10m_max": [14.0, 12.2, 10.5],
                    },
                }
            raise AssertionError(f"unexpected URL: {url}")

        res = weather.run_weather_forecast(
            "Kuala Lumpur",
            days=2,
            now=_FIXED_NOW,
            fetch_json=fake_fetch,
        )
        self.assertTrue(res.ok)
        self.assertEqual(res.place, "Kuala Lumpur, Malaysia")
        self.assertEqual(res.source_url, "https://open-meteo.com")
        self.assertFalse(any("brightsky" in u for u in seen_urls))
        self.assertIn("Samstag, 26.12.2026", res.text)
        self.assertIn("Sonntag, 27.12.2026", res.text)
        self.assertIn("Leichte Regenschauer", res.text)
        self.assertIn("31 °C", res.text)

    def test_config_location_lat_lon_skips_geocoding_and_explicit_overrides(self):
        seen_urls = []

        def fake_fetch(url: str, timeout: float):
            seen_urls.append(url)
            if "api.brightsky.dev" in url:
                return _brightsky_fixture()
            if "geocoding-api.open-meteo.com" in url:
                return _geocode_fixture("München", 48.1351, 11.5820, "Deutschland", "Europe/Berlin")
            raise AssertionError(f"unexpected URL: {url}")

        cfg_loc = {"city": "Hamburg", "lat": 53.5511, "lon": 9.9937, "timezone": "Europe/Berlin"}
        res = weather.run_weather_forecast(
            "",
            date="2026-12-27",
            config_location=cfg_loc,
            now=_FIXED_NOW,
            fetch_json=fake_fetch,
        )
        self.assertTrue(res.ok)
        self.assertEqual(res.place, "Hamburg")
        self.assertFalse(any("geocoding-api" in u for u in seen_urls))

        seen_urls.clear()
        explicit = weather.run_weather_forecast(
            "München",
            date="2026-12-27",
            config_location=cfg_loc,
            now=_FIXED_NOW,
            fetch_json=fake_fetch,
        )
        self.assertTrue(explicit.ok)
        self.assertEqual(explicit.place, "München, Deutschland")
        self.assertTrue(any("geocoding-api" in u for u in seen_urls))

    def test_missing_or_placeholder_location_fails_closed(self):
        called = []

        def no_network(url: str, timeout: float):
            called.append(url)
            raise AssertionError("network must not be called without location")

        for raw in ("", "   ", "hier", "bei uns", "hier in meiner Position", "mein Standort"):
            with self.subTest(location=raw):
                res = weather.run_weather_forecast(raw, now=_FIXED_NOW, fetch_json=no_network)
                self.assertFalse(res.ok)
                self.assertEqual(res.error_code, "location_required")
                self.assertEqual(res.source_url, "")
                self.assertIn("Ort", res.text)
        self.assertEqual(called, [])

    def test_unknown_city_returns_place_not_found(self):
        res = weather.run_weather_forecast(
            "Nimmerlandxyz",
            now=_FIXED_NOW,
            fetch_json=lambda _url, _t: {"results": []},
        )
        self.assertFalse(res.ok)
        self.assertEqual(res.error_code, "place_not_found")
        self.assertEqual(res.source_url, "")

    def test_timeout_returns_provider_unavailable(self):
        def timeout_fetch(url: str, timeout: float):
            if "geocoding-api" in url:
                return _geocode_fixture("Tokyo", 35.6762, 139.6503, "Japan", "Asia/Tokyo")
            raise TimeoutError("timed out")

        res = weather.run_weather_forecast("Tokyo", now=_FIXED_NOW, fetch_json=timeout_fetch)
        self.assertFalse(res.ok)
        self.assertEqual(res.error_code, "provider_unavailable")
        self.assertEqual(res.source_url, "")

    def test_malformed_json_returns_invalid_response(self):
        def bad_payload(url: str, timeout: float):
            if "geocoding-api" in url:
                return _geocode_fixture("Tokyo", 35.6762, 139.6503, "Japan", "Asia/Tokyo")
            return {"daily": {"time": ["2026-12-26"], "temperature_2m_max": ["hot"], "temperature_2m_min": [True]}}

        res = weather.run_weather_forecast("Tokyo", now=_FIXED_NOW, fetch_json=bad_payload)
        self.assertFalse(res.ok)
        self.assertEqual(res.error_code, "invalid_response")
        self.assertEqual(res.source_url, "")

    def test_out_of_range_and_invalid_dates_fail_closed_without_network(self):
        called = []

        def no_network(url: str, timeout: float):
            called.append(url)
            raise AssertionError("network must not be called for out-of-range date")

        for kwargs in (
            {"date": "2026-12-25"},   # past
            {"date": "2027-01-10"},   # > 7 days away
            {"date": "not-a-date"},   # malformed
            {"days": 0},
            {"days": 14},
        ):
            with self.subTest(kwargs=kwargs):
                res = weather.run_weather_forecast(
                    "Hamburg", now=_FIXED_NOW, fetch_json=no_network, **kwargs
                )
                self.assertFalse(res.ok)
                self.assertEqual(res.error_code, "date_out_of_range")
                self.assertEqual(res.source_url, "")
        self.assertEqual(called, [])


class WeatherLocationAndIntentTest(unittest.TestCase):
    def test_weather_needs_location_catches_natural_de_en_and_live_regressions(self):
        missing_cases = (
            "Wie wird das Wetter morgen?",
            "Fluxibri, sag mal, wie wird denn das Wetter morgen?",
            "Ähm, Fluxibri Voice, wie wird das Wetter morgen?",
            "Wie wird denn das Wetter morgen eigentlich?",
            "Wie ist das Wetter hier in meiner Position?",
            "Wie wird das Wetter morgen bei uns?",
            "Wie wird das Wetter morgen vor Ort?",
            "Wie wird das Wetter draußen?",
            "Wie wird das Wetter morgen bitte?",
            "Sag mal, wie wird das Wetter am Wochenende?",
            "Gibt es einen Wetterbericht für morgen?",
            "Wetterbericht morgen",
            "Wettervorhersage heute",
            "Regnet es morgen eigentlich?",
            "Schneit es übermorgen?",
            "Wie warm wird es morgen?",
            "Wie kalt wird es heute Abend?",
            "Kannst du mal schauen, wie das Wetter morgen wird?",
            "What's the weather tomorrow?",
            "How is the weather today?",
            "Will it rain tomorrow?",
        )
        for question in missing_cases:
            with self.subTest(question=question):
                self.assertTrue(task_profile.weather_needs_location(question), question)

    def test_weather_needs_location_false_when_place_config_or_context_present(self):
        explicit_places = (
            ("Wie wird das Wetter morgen in Hamburg?", "Hamburg"),
            ("Wie wird denn das Wetter morgen in Kuala Lumpur?", "Kuala Lumpur"),
            ("Wetter für morgen in Frankfurt am Main", "Frankfurt am Main"),
            ("Wie wird das Wetter morgen in St. Peter-Ording?", "St. Peter-Ording"),
            ("Wetter Hamburg", "Hamburg"),
            ("Wetterbericht München morgen", "München"),
            ("Wetter morgen 20095", "20095"),
            ("Wie wird das Wetter morgen?\nOrt: Bonn", "Bonn"),
            ("What's the weather tomorrow in Tokyo?", "Tokyo"),
        )
        for question, expected_place in explicit_places:
            with self.subTest(question=question):
                self.assertFalse(task_profile.weather_needs_location(question), question)
                self.assertEqual(task_profile.extract_weather_location(question), expected_place)

        # Configured installation location suppresses clarification.
        self.assertFalse(
            task_profile.weather_needs_location(
                "Wie wird denn das Wetter morgen eigentlich?",
                configured_location={"city": "Hamburg", "lat": None, "lon": None, "timezone": ""},
            )
        )
        self.assertFalse(
            task_profile.weather_needs_location(
                "Wie wird denn das Wetter morgen eigentlich?",
                configured_location={"city": "", "lat": 53.55, "lon": 9.99, "timezone": ""},
            )
        )
        # Empty location dict does NOT suppress clarification.
        self.assertTrue(
            task_profile.weather_needs_location(
                "Wie wird denn das Wetter morgen eigentlich?",
                configured_location={"city": "", "lat": None, "lon": None, "timezone": ""},
            )
        )

        # Recent user context turn with explicit city suppresses clarification.
        self.assertFalse(
            task_profile.weather_needs_location(
                "Wie wird das Wetter übermorgen?",
                context_turns=[{"user": "Wie wird das Wetter morgen in Hamburg?", "assistant": "6 °C"}],
            )
        )
        self.assertFalse(
            task_profile.weather_needs_location(
                "Regnet es morgen?",
                context_turns=[{"user": "Wie wird das Wetter heute?\nOrt: Bonn", "assistant": "Trocken"}],
            )
        )
        # Assistant prose alone must NOT choose the household's location.
        self.assertTrue(
            task_profile.weather_needs_location(
                "Wie wird das Wetter übermorgen?",
                context_turns=[{"user": "Erkläre mir Kernfusion", "assistant": "In Hamburg gibt es Forschung."}],
            )
        )

    def test_non_weather_and_meta_questions_never_trigger_weather(self):
        non_weather = (
            "Wie funktioniert eine Wettervorhersage?",
            "Was ist ein Regenwald?",
            "Erkläre mir Regenwasser.",
            "Wie spät ist es?",
            "Freiburg",
            "Guten Morgen",
            "Wie warm wird der Backofen beim Brotbacken?",
            "Wie warm ist die Heizung im Wohnzimmer?",
            "Wie wird das Wetter morgen? Antworte bitte offline.",
            "Notiere Wetter: Regen",
        )
        intent = ToolIntent()
        for question in non_weather:
            with self.subTest(question=question):
                self.assertFalse(task_profile.weather_needs_location(question), question)
                self.assertNotEqual(intent._tool_for_turn(question.lower()), "weather_forecast", question)

    def test_tool_catalog_intent_plan_and_access_for_weather_forecast(self):
        self.assertEqual(len(tool_catalog.FLUXIBRI_TOOL_NAMES), 18)
        self.assertEqual(tool_catalog.TOOL_SCHEMAS[0]["function"]["name"], "web_search")
        self.assertIn("weather_forecast", tool_catalog.WEB_READ_TOOLS)
        self.assertIn("weather_forecast", tool_catalog.PUBLIC_TOOLS)
        self.assertIn("weather_forecast", tool_catalog.READ_ONLY_TOOLS)
        self.assertIn("weather_forecast", tool_catalog.PREPARATION_TOOLS)
        self.assertIn("weather_forecast", tool_catalog.VOICE_TOOL_NAMES)
        self.assertNotIn("weather_forecast", tool_catalog.PRIVATE_RESULT_TOOLS)
        self.assertNotIn("weather_forecast", tool_catalog.REPEAT_SAFE_TOOLS)

        intent = ToolIntent()
        for q in (
            "Wie wird das Wetter morgen in Hamburg?",
            "Wie wird denn das Wetter morgen eigentlich?",
            "Gibt es eine Wettervorhersage für heute?",
            "Regnet es morgen in Berlin?",
            "Wie warm wird es morgen in München?",
        ):
            with self.subTest(q=q):
                self.assertEqual(intent._tool_for_turn(q.lower()), "weather_forecast")
        # Explicit web-search command stays on web_search.
        self.assertEqual(intent._tool_for_turn("such im web nach wetter"), "web_search")

        plan = task_profile.plan_turn(
            "Wie wird das Wetter morgen in Hamburg?",
            tools=tool_catalog.FLUXIBRI_TOOL_NAMES,
            required_tool=intent._tool_for_turn("wie wird das wetter morgen in hamburg?"),
        )
        self.assertEqual(plan.tools, ("weather_forecast",))
        self.assertEqual(plan.floor, "large")
        self.assertTrue(plan.public_lookup)
        self.assertTrue(plan.prepare)
        self.assertNotIn("memory_search", plan.access.allowed())

        # Graceful fallback when caller omits weather_forecast from tools.
        fallback_plan = task_profile.plan_turn(
            "Wie wird das Wetter morgen in Hamburg?",
            tools=("web_search", "web_fetch", "note_read"),
            required_tool="weather_forecast",
        )
        self.assertEqual(fallback_plan.tools, ("web_search",))

        # ToolAccess validation & privacy isolation.
        access = ToolAccess(
            available=frozenset(tool_catalog.FLUXIBRI_TOOL_NAMES),
            granted=frozenset(tool_catalog.FLUXIBRI_TOOL_NAMES),
        )
        self.assertEqual(access.prepare("weather_forecast", {}), {})
        self.assertEqual(
            access.prepare("weather_forecast", {"location": "Hamburg", "days": 3, "date": ""}),
            {"location": "Hamburg", "days": 3, "date": ""},
        )
        with self.assertRaises(ValueError):
            access.prepare("weather_forecast", {"location": "Hamburg", "days": 9})
        private_access = ToolAccess(
            available=frozenset(tool_catalog.FLUXIBRI_TOOL_NAMES),
            granted=frozenset(tool_catalog.FLUXIBRI_TOOL_NAMES),
            private_context=True,
        )
        with self.assertRaises(ValueError):
            private_access.prepare("weather_forecast", {"location": "Hamburg"})


class LocationConfigAndPromptTest(unittest.TestCase):
    def test_config_location_validation_and_configured_location(self):
        base = config.default_config()
        self.assertIsNone(config.configured_location(base))

        # Empty location block validates but returns None from configured_location.
        empty_loc = {**base, "location": {"city": "", "lat": None, "lon": None, "timezone": ""}}
        config.validate(empty_loc)
        self.assertIsNone(config.configured_location(empty_loc))

        # Valid city-only and full coordinates.
        city_only = {**base, "location": {"city": "Hamburg"}}
        config.validate(city_only)
        self.assertEqual(
            config.configured_location(city_only),
            {"city": "Hamburg", "lat": None, "lon": None, "timezone": ""},
        )
        full = {
            **base,
            "location": {"city": "Hamburg", "lat": 53.5511, "lon": 9.9937, "timezone": "Europe/Berlin"},
        }
        config.validate(full)
        resolved = config.resolve(full)
        self.assertEqual(resolved["location"]["city"], "Hamburg")
        self.assertEqual(config.configured_location(resolved)["timezone"], "Europe/Berlin")

        # Invalid cases fail closed.
        invalid_blocks = (
            {"city": "Hamburg", "extra": 1},
            {"lat": 53.55},                   # lon missing
            {"lon": 9.99},                    # lat missing
            {"lat": 91.0, "lon": 10.0},       # lat out of range
            {"lat": 53.0, "lon": -181.0},     # lon out of range
            {"lat": True, "lon": 10.0},       # bool rejected
            {"lat": float("nan"), "lon": 10.0},
            {"city": "Hamburg", "timezone": "Europe/Berlin; rm -rf"},
            {"city": 123},
        )
        for bad in invalid_blocks:
            with self.subTest(bad=bad):
                with self.assertRaises(config.ConfigError):
                    config.validate({**base, "location": bad})

    def test_config_load_reads_location_from_json_file(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "config.json"
            path.write_text(json.dumps({"location": {"city": "Bonn", "timezone": "Europe/Berlin"}}), encoding="utf-8")
            loaded = config.load(path)
            self.assertEqual(
                config.configured_location(loaded),
                {"city": "Bonn", "lat": None, "lon": None, "timezone": "Europe/Berlin"},
            )

    def test_turn_context_prompt_omits_misleading_location_when_unset_and_injects_when_set(self):
        day = datetime.date(2026, 12, 26)
        unset = prompts.load_prompt("turn_context", today=day, location=None)
        self.assertNotIn("am Standort der Installation", unset)
        self.assertNotIn("Konfigurierter Installationsstandort", unset)
        self.assertIn("Morgen: Sonntag, 27.12.2026.", unset)

        configured = prompts.load_prompt(
            "turn_context",
            today=day,
            location={"city": "Hamburg", "lat": None, "lon": None, "timezone": ""},
        )
        self.assertIn("Morgen: Sonntag, 27.12.2026.", configured)
        self.assertIn("Konfigurierter Installationsstandort: Hamburg", configured)


if __name__ == "__main__":
    unittest.main()
