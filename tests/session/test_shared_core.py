"""Tests for the centralized Fluxibri modules: prompts, tasks, presentation, fleet, and defaults."""

from __future__ import annotations

import datetime
import json
import os
from pathlib import Path
import tempfile
import unittest
from unittest import mock

from fluxibri import config, fleet, presentation, prompts, tasks
from fluxibri.ui_strings import t


class PromptsTest(unittest.TestCase):
    def test_defaults_load_from_repo_prompt_files_with_dynamic_date(self):
        day = datetime.date(2027, 4, 15)
        ask_prompt = prompts.ask_system_prompt(today=day)
        self.assertIn("Fluxibri", ask_prompt)
        self.assertIn("vollständige Lösung", ask_prompt)
        self.assertIn("Donnerstag, der 15.04.2027", ask_prompt)

        persona = prompts.resolve_persona("guenther", today=day)
        self.assertIn("15.04.2027", persona)
        self.assertIn("2027", persona)
        self.assertIn("ohne Werkzeugaufruf", persona)

    def test_capability_prompt_describes_only_selected_tools(self):
        from fluxibri.tools import TOOL_SPECS

        descriptions = {spec["name"]: spec["description"] for spec in TOOL_SPECS}
        prompt = prompts.capability_prompt(("note_read",))
        self.assertIn(descriptions["note_read"], prompt)
        self.assertNotIn(descriptions["note_write"], prompt)

    def test_user_prompt_directory_overrides_repo_defaults_and_adds_personas(self):
        with tempfile.TemporaryDirectory() as tmp:
            override_dir = Path(tmp)
            (override_dir / "personas").mkdir()
            (override_dir / "ask.txt").write_text("Eigener Ask-Prompt für {year}.", encoding="utf-8")
            (override_dir / "personas" / "anna.txt").write_text(
                "Du bist Anna am {date}.", encoding="utf-8"
            )
            with mock.patch.dict(os.environ, {"FLUXIBRI_PROMPTS_DIR": str(override_dir)}):
                day = datetime.date(2028, 1, 2)
                self.assertEqual(prompts.ask_system_prompt(today=day), "Eigener Ask-Prompt für 2028.")
                self.assertEqual(prompts.resolve_persona("anna", today=day), "Du bist Anna am 02.01.2028.")
                self.assertEqual(
                    prompts.resolve_persona("Du bist ein Test-Bot am {date}.", today=day),
                    "Du bist ein Test-Bot am 02.01.2028.",
                )

    def test_path_traversal_is_rejected(self):
        with self.assertRaises(ValueError):
            prompts.load_prompt("../README")

    def test_persona_display_name(self):
        self.assertEqual(prompts.persona_display_name("guenther"), "Günther")
        self.assertEqual(prompts.persona_display_name(""), "Günther")
        self.assertEqual(prompts.persona_display_name("anna"), "Anna")
        self.assertEqual(prompts.persona_display_name("Du bist ein eigener Systemprompt."), "Fluxibri")


class TasksStoreTest(unittest.TestCase):
    def test_create_list_and_find_result_never_reuse_slots(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "done").mkdir()
            (root / "results").mkdir()
            (root / "done" / "001.json").write_text(
                json.dumps({"prompt": "Wochenplan erstellen"}), encoding="utf-8"
            )
            (root / "results" / "001.json").write_text(
                json.dumps({"answer": "Montag: Suppe", "seconds": 1.8}), encoding="utf-8"
            )
            (root / "bad.json").write_text("{broken", encoding="utf-8")

            created = tasks.create_task("Einkaufsliste schreiben", tasks_dir=root, tier="small")
            self.assertEqual(created.name, "002.json")

            pending, results = tasks.list_tasks(root)
            self.assertEqual([item["id"] for item in pending], ["002"])
            self.assertEqual(pending[0]["prompt"], "Einkaufsliste schreiben")
            self.assertEqual(len(results), 1)
            self.assertEqual(results[0]["prompt"], "Wochenplan erstellen")

            self.assertIsNotNone(tasks.find_result("1", results))
            self.assertIsNotNone(tasks.find_result("001.json", results))
            self.assertIsNone(tasks.find_result("999", results))


class PresentationTest(unittest.TestCase):
    def test_summarize_power_state_pause_full_sun_and_dev_mode(self):
        pause = presentation.summarize_power_state({
            "mode": "on",
            "signals": {"pv_w": 0, "load_w": 400, "battery_soc": 22},
            "decision": {
                "allowed": False,
                "surplus_w": -400,
                "reason": "no production and battery below floor",
                "retry_after_s": 300,
            },
            "voice": {"allowed": False, "reason": "surplus does not cover voice"},
        })
        self.assertEqual(pause["icon"], "🌙")
        self.assertFalse(pause["dev_mode"])
        self.assertEqual(pause["headline"], "Waiting for power")
        self.assertIn("battery below its reserve", pause["reason"])
        self.assertEqual(pause["wait"], "about 5 min")

        sunny = presentation.summarize_power_state({
            "mode": "on",
            "signals": {"pv_w": 1500, "load_w": 300, "battery_soc": 95},
            "decision": {"allowed": True, "tier": "large", "surplus_w": 1200, "reason": "large surplus"},
            "voice": {"allowed": True, "seconds": 180},
        })
        self.assertEqual(sunny["icon"], "☀️")
        self.assertFalse(sunny["dev_mode"])
        self.assertTrue(sunny["voice_ok"])
        self.assertEqual(sunny["voice_minutes"], 3)

        dev = presentation.summarize_power_state({
            "mode": "off",
            "signals": {"pv_w": 10000, "load_w": 0, "battery_soc": 0},
            "decision": {"allowed": True, "tier": "large", "surplus_w": 9900, "reason": "surplus covers a batch run"},
            "voice": {"allowed": True, "seconds": 7200},
        })
        self.assertEqual(dev["icon"], "🧪")
        self.assertTrue(dev["dev_mode"])
        self.assertEqual(dev["headline"], t("power.headline.dev"))

    def test_voice_capacity_is_separate_from_available_power(self):
        result = presentation.summarize_power_state({
            "mode": "on",
            "decision": {"allowed": True, "tier": "large"},
            "voice": {"allowed": True, "seconds": 180, "busy": True},
        })
        self.assertTrue(result["allowed"])
        self.assertTrue(result["voice_busy"])
        self.assertFalse(result["voice_ok"])
        self.assertEqual(result["voice_minutes"], 0)
        self.assertEqual(result["voice_reason"], t("power.reason.busy"))


class FleetTest(unittest.TestCase):
    def test_on_demand_inventory_reports_load_without_contacting_the_socket(self):
        gate = "http://127.0.0.1:8091"
        cold = "http://127.0.0.1:8188"
        warm = "http://127.0.0.1:8189"
        channels = [
            {"name": "cold", "base": cold + "/v1", "capability": "text",
             "on_demand": True, "models": ["candidate"], "inflight": 1},
            {"name": "alias", "base": cold, "capability": "vision", "inflight": 1},
            {"name": "warm", "base": warm + "/v1", "capability": "text", "on_demand": False},
        ]
        replies = {
            gate + "/healthz": {"mode": "on"},
            gate + "/power": {"mode": "on"},
            gate + "/channels": {"channels": channels},
            warm + "/health": {"status": "ok"},
            warm + "/v1/models": {"data": [{"id": "resident"}]},
        }
        with mock.patch.object(fleet, "_http_json",
                               side_effect=lambda url, timeout: (200, replies[url], 1)) as http, \
                mock.patch.object(fleet, "_probe_sessiond", return_value={
                    "ok": True, "pid": 42, "active_sessions": 0,
                }), mock.patch.object(fleet, "load_config", return_value={
                    "runtime": {"tts_url": cold + "/tts"},
                }):
            snapshot = fleet.collect_fleet(gate_url=gate)
        self.assertEqual({call.args[0] for call in http.call_args_list}, set(replies))
        self.assertTrue(snapshot["ok"])
        self.assertIsNone(snapshot["channels"][0]["ok"])
        self.assertIsNone(snapshot["channels"][0]["latency_ms"])
        self.assertEqual(snapshot["channels"][0]["inflight"], 1)
        self.assertEqual(snapshot["channels"][0]["live_models"], [])
        self.assertTrue(snapshot["channels"][1]["on_demand"])
        self.assertTrue(snapshot["channels"][2]["ok"])
        self.assertIn("On demand · 1 in flight · unprobed", fleet.render_fleet(snapshot))

    def test_inventory_must_respond_before_fleet_is_healthy(self):
        channel = {"name": "text", "base": "http://127.0.0.1:8080/v1"}
        cases = (
            (None, {}, "No response"),
            (503, {}, "HTTP 503"),
            (200, {"unexpected": True}, "Invalid or empty"),
            (200, {"channels": []}, "Invalid or empty"),
            (200, {"channels": ["text"]}, "Invalid or empty"),
            (200, {"channels": [channel]}, ""),
        )
        for status, body, expected_error in cases:
            with self.subTest(status=status, body=body), \
                    mock.patch.object(fleet, "_http_json", side_effect=[
                        (200, {"mode": "on"}, 1), (200, {"mode": "on"}, 1), (status, body, 1),
                    ]), \
                    mock.patch.object(fleet, "_probe_sessiond", return_value={
                        "ok": True, "pid": 42, "active_sessions": 0,
                    }), \
                    mock.patch.object(fleet, "load_config", return_value={}), \
                    mock.patch.object(fleet, "_probe_channel",
                                      return_value={"ok": True}) as probe:
                snapshot = fleet.collect_fleet(gate_url="http://127.0.0.1:8091")
                self.assertTrue(snapshot["gate"]["ok"])
                self.assertEqual(snapshot["ok"], not expected_error)
                self.assertEqual(snapshot["channel_inventory"]["ok"], not expected_error)
                if expected_error:
                    self.assertIn(expected_error, fleet.render_fleet(snapshot))
                    probe.assert_not_called()
                else:
                    probe.assert_called_once_with(channel, 4.0)

    def test_render_fleet_shows_hosts_workers_and_dev_mode_warning(self):
        snapshot = {
            "ok": True,
            "gate": {
                "url": "http://127.0.0.1:8091",
                "ok": True,
                "mode": "off",
                "dev_mode": True,
                "latency_ms": 4.2,
                "voice_busy": False,
                "power": presentation.summarize_power_state({
                    "mode": "off",
                    "signals": {"pv_w": 10000, "load_w": 0, "battery_soc": 0},
                    "decision": {"allowed": True, "tier": "large", "surplus_w": 9900},
                    "voice": {"allowed": True, "seconds": 7200},
                }),
                "error": "",
            },
            "sessiond": {"ok": True, "pid": 1234, "active_sessions": 0, "detail": "ok"},
            "channels": [
                {
                    "name": "jetson",
                    "capability": "text",
                    "energy_class": "burst",
                    "host": "127.0.0.1",
                    "port": 8080,
                    "draw_w": 15.0,
                    "configured_models": ["gemma4-e2b"],
                    "live_models": ["gemma4-e2b"],
                    "ok": True,
                    "latency_ms": 11.5,
                    "detail": "ok",
                }
            ],
            "workers": [
                {
                    "name": "voice-tts",
                    "host": "127.0.0.1",
                    "port": 8085,
                    "ok": True,
                    "latency_ms": 8.0,
                    "model": "tiny-voca-de",
                    "version": "v0.1.2 model:v0.1.1",
                    "detail": "ok",
                }
            ],
        }
        rendered = fleet.render_fleet(snapshot)
        self.assertIn("Development mode", rendered)
        self.assertIn("gemma4-e2b", rendered)
        self.assertIn("tiny-voca-de", rendered)
        self.assertIn("fluxibri dev off", rendered)


class ConfigResolversTest(unittest.TestCase):
    def test_default_gate_url_and_active_persona(self):
        cfg = config.default_config()
        cfg["profiles"]["household"]["persona"] = "anna"
        cfg["runtime"]["gate_url"] = "http://127.0.0.1:8099"
        with mock.patch.dict(os.environ, {}, clear=False):
            os.environ.pop("FLUXIBRI_URL", None)
            self.assertEqual(config.default_gate_url(cfg), "http://127.0.0.1:8099")
            self.assertEqual(config.active_persona(config=cfg), "anna")
        with mock.patch.dict(os.environ, {"FLUXIBRI_URL": "http://127.0.0.1:9999/"}):
            self.assertEqual(config.default_gate_url(cfg), "http://127.0.0.1:9999")


if __name__ == "__main__":
    unittest.main()
