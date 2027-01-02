"""Tests for the centralized Fluxibri modules: prompts, tasks, presentation, fleet, and defaults."""

from __future__ import annotations

import datetime
import fcntl
import json
import os
from pathlib import Path
import plistlib
import subprocess
import sys
import tempfile
import threading
from types import SimpleNamespace
import unittest
from unittest import mock

from fluxibri import config, fleet, presentation, prompts, tasks
from fluxibri.power import workspace_power
from fluxibri.ui_strings import t


class PromptsTest(unittest.TestCase):
    def test_defaults_load_from_repo_prompt_files_with_dynamic_date(self):
        day = datetime.date(2027, 4, 15)
        ask_prompt = prompts.ask_system_prompt(today=day)
        self.assertIn("Fluxibri", ask_prompt)
        self.assertIn("vollständige Lösung", ask_prompt)
        self.assertIn("Donnerstag, der 15.04.2027", ask_prompt)

        persona = prompts.resolve_persona("default", today=day)
        self.assertIn("ohne Werkzeugaufruf", persona)
        clock = prompts.load_prompt("turn_context", today=day, location=None)
        self.assertIn("Donnerstag, 15.04.2027", clock)
        self.assertIn("Freitag, 16.04.2027", clock)
        self.assertNotIn("am Standort der Installation", clock)
        self.assertNotIn("Konfigurierter Installationsstandort", clock)

        with_loc = prompts.load_prompt(
            "turn_context",
            today=day,
            location={"city": "Freiburg", "lat": None, "lon": None, "timezone": ""},
        )
        self.assertIn("Konfigurierter Installationsstandort: Freiburg", with_loc)

    def test_ask_and_voice_share_answer_guidance(self):
        guidance = prompts.load_prompt("answer")
        self.assertIn(guidance, prompts.ask_system_prompt())
        self.assertIn(guidance, prompts.compose_voice_system_prompt())

    def test_default_prompts_avoid_internal_tool_names_and_echo_jargon(self):
        day = datetime.date(2027, 4, 15)
        ask_prompt = prompts.ask_system_prompt(today=day)
        clock = prompts.load_prompt("turn_context", today=day, location=None)
        for internal in ("power_status", "current_time"):
            self.assertNotIn(internal, ask_prompt)
            self.assertNotIn(internal, clock)
        for jargon in ("reversiblen Annahmen", "Fragenmodus", "Kalendertag am Zielort"):
            self.assertNotIn(jargon, ask_prompt)
            self.assertNotIn(jargon, clock)
        self.assertIn("Systemregeln", ask_prompt)
        self.assertIn("Alltagsdeutsch", ask_prompt)

    def test_user_prompt_directory_overrides_repo_defaults_and_adds_personas(self):
        with tempfile.TemporaryDirectory() as tmp:
            override_dir = Path(tmp)
            (override_dir / "personas").mkdir()
            (override_dir / "answer.txt").write_text(
                "Eigene Hinweise für Antworten.", encoding="utf-8"
            )
            (override_dir / "ask.txt").write_text("Eigener Ask-Prompt für {year}.", encoding="utf-8")
            (override_dir / "personas" / "anna.txt").write_text(
                "Du bist Anna am {date}.", encoding="utf-8"
            )
            with mock.patch.dict(os.environ, {"FLUXIBRI_PROMPTS_DIR": str(override_dir)}):
                day = datetime.date(2028, 1, 2)
                self.assertEqual(prompts.ask_system_prompt(today=day), "Eigener Ask-Prompt für 2028.")
                self.assertEqual(prompts.resolve_persona("anna", today=day), "Du bist Anna am 02.01.2028.")
                self.assertIn("Eigene Hinweise für Antworten.",
                              prompts.compose_voice_system_prompt("anna", today=day))
                self.assertEqual(
                    prompts.resolve_persona("Du bist ein Test-Bot am {date}.", today=day),
                    "Du bist ein Test-Bot am 02.01.2028.",
                )

    def test_path_traversal_is_rejected(self):
        with self.assertRaises(ValueError):
            prompts.load_prompt("../README")

    def test_persona_display_name(self):
        self.assertEqual(prompts.persona_display_name("default"), "Fluxibri Voice")
        self.assertEqual(prompts.persona_display_name("assistant"), "Fluxibri Voice")
        self.assertEqual(prompts.persona_display_name(""), "Fluxibri Voice")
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

    def test_workspace_power_keeps_the_vision_verdict_and_refusal_codes(self):
        projected = workspace_power({
            "mode": "on",
            "signals": {"pv_w": 0.0, "load_w": 100.0, "battery_soc": 80.0},
            "decision": {"allowed": True, "tier": "small", "surplus_w": -200.0,
                         "reason": "battery buffer above threshold", "retry_after_s": 0},
            "vision": {
                "allowed": False, "reason": "not enough surplus for vision",
                "code": "insufficient_surplus", "model": "vision:qwen-vl",
                "surplus_w": -200.0, "min_surplus_w": 150.0, "retry_after_s": 120,
                "internal": "drop",
            },
            "voice": {
                "allowed": False, "reason": "surplus -200 W does not cover a 300 W voice session",
                "code": "insufficient_surplus", "seconds": 0, "busy": False,
                "image_busy": False, "retry_after_s": 300,
            },
        })
        self.assertEqual(projected["vision"]["code"], "insufficient_surplus")
        self.assertEqual(projected["vision"]["min_surplus_w"], 150.0)
        self.assertNotIn("internal", projected["vision"])
        summary = presentation.summarize_power_state(projected)
        self.assertTrue(summary["vision_configured"])
        self.assertFalse(summary["vision_ok"])
        self.assertEqual(summary["vision_code"], "insufficient_surplus")
        self.assertEqual(summary["vision_reason"], t("power.reason.little_surplus"))
        self.assertEqual(summary["vision_wait"], "about 2 min")


class FleetTest(unittest.TestCase):
    def test_workspace_fleet_rpc_keeps_on_demand_and_session_unverified(self):
        from fluxibri.api import ApiError, ControlClient, ControlServer
        gate = "http://127.0.0.1:8091"
        replies = {
            gate + "/healthz": (200, {"mode": "on"}, 1),
            gate + "/power": (200, {"mode": "on"}, 1),
            gate + "/channels": (200, {"channels": [{
                "name": "cold", "base": "http://127.0.0.1:8188/v1",
                "capability": "text", "on_demand": True}, {
                "name": "misconfigured", "base": "http://127.0.0.1:8199/v1",
                "capability": "text", "on_demand": False, "inflight": 1,
                "circuit_open": True, "last_status": 503,
                "last_outcome": "upstream_error"}]}, 1),
        }
        with tempfile.TemporaryDirectory() as tmp:
            sock = Path(tmp) / "session.sock"
            service = SimpleNamespace(effective_config=lambda: {"runtime": {"gate_url": gate}})
            server = ControlServer(sock, service)
            thread = threading.Thread(target=server.serve_forever, kwargs={"poll_interval": 0.01}, daemon=True)
            thread.start()
            try:
                with mock.patch.object(fleet, "_http_json", side_effect=lambda url, timeout: replies[url]) as http, \
                     mock.patch.object(fleet, "_probe_sessiond") as session_probe, \
                     mock.patch.object(fleet, "load_config", return_value={}), \
                     mock.patch("fluxibri.network.voice_runtime", return_value={
                         "asr_url": "http://127.0.0.1:8186/asr"}):
                    result = ControlClient(sock).call("workspace.fleet")
                    self.assertIsNone(result["ok"])
                    self.assertIsNone(result["sessiond"]["ok"])
                    self.assertIsNone(result["channels"][0]["ok"])
                    self.assertIsNone(result["channels"][1]["ok"])
                    self.assertEqual(result["channels"][1]["inflight"], 1)
                    self.assertTrue(result["channels"][1]["circuit_open"])
                    self.assertEqual(result["channels"][1]["last_status"], 503)
                    self.assertIsNone(result["workers"][0]["ok"])
                    self.assertTrue(result["channel_inventory"]["ok"])
                    self.assertEqual({call.args[0] for call in http.call_args_list}, set(replies))
                    session_probe.assert_not_called()
                    with self.assertRaises(ApiError) as error:
                        ControlClient(sock).call("workspace.fleet", gate_url="http://outside")
                    self.assertEqual(error.exception.code, "bad_request")
            finally:
                server.shutdown()
                server.server_close()
                thread.join(timeout=1)

    def test_unprobed_session_cannot_mask_gate_and_inventory_failure(self):
        with mock.patch.object(fleet, "_http_json", return_value=(None, {"error": "offline"}, 0)), \
             mock.patch.object(fleet, "_probe_sessiond") as session_probe, \
             mock.patch.object(fleet, "load_config", return_value={}), \
             mock.patch("fluxibri.network.voice_runtime", return_value={}):
            result = fleet.collect_fleet(gate_url="http://127.0.0.1:8091", probe_session=False)
        self.assertFalse(result["ok"])
        self.assertFalse(result["gate"]["ok"])
        self.assertFalse(result["channel_inventory"]["ok"])
        self.assertIsNone(result["sessiond"]["ok"])
        session_probe.assert_not_called()

    def test_explicit_worker_readiness_cannot_be_overridden_by_an_inventory(self):
        base = "http://127.0.0.1:8090"
        channel = {"name": "text", "base": base + "/v1", "capability": "text"}
        with mock.patch.object(fleet, "_http_json", return_value=(
                200, {"status": "healthy", "model_ready": False}, 2)) as request:
            worker = fleet._probe_channel(channel, 4)
        request.assert_called_once_with(base + "/health", 4)
        self.assertFalse(worker["ok"])
        self.assertEqual(worker["detail"], "Model is loading")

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

    def test_fleet_and_system_status_preserve_host_groups_and_annotate_tunnels(self):
        from fluxibri import system_status

        raw_channels = [
            {"name": "gpu-text", "capability": "text", "energy_class": "burst",
             "base": "http://127.0.0.1:8188/v1", "host_group": "fluxibri-server",
             "io_host_group": "fluxibri-server", "draw_w": 180.0, "on_demand": True,
             "models": ["gpu-m"]},
            {"name": "mac-text", "capability": "text", "energy_class": "burst",
             "base": "http://127.0.0.1:8090/v1", "host_group": "local",
             "io_host_group": "", "draw_w": 35.0, "on_demand": True, "default": True,
             "models": ["mac-m"]},
            {"name": "pi-vision", "capability": "vision", "energy_class": "forward",
             "base": "http://192.0.2.14:8082/v1", "host_group": "pi",
             "io_host_group": "pi", "draw_w": 8.0, "on_demand": True, "models": ["ax-vision"]},
            {"name": "pi-voice", "capability": "voice", "energy_class": "continuous",
             "base": "http://192.0.2.14:8085", "host_group": "local",
             "io_host_group": "pi", "draw_w": 10.0, "on_demand": True, "models": ["chain"]},
        ]
        probed = [fleet._probe_channel(ch, 2.0, passive_only=True) for ch in raw_channels]
        by_name = {ch["name"]: ch for ch in probed}
        self.assertEqual(by_name["gpu-text"]["host_group"], "fluxibri-server")
        self.assertTrue(by_name["gpu-text"]["tunneled"])
        self.assertEqual(by_name["pi-voice"]["host_group"], "local")
        self.assertEqual(by_name["pi-voice"]["io_host_group"], "pi")
        self.assertFalse(by_name["pi-voice"]["tunneled"])

        rendered = fleet.render_fleet({
            "ok": True,
            "gate": {"url": "http://127.0.0.1:8091", "ok": True, "mode": "on",
                     "dev_mode": False, "latency_ms": 2.0, "power": None, "error": ""},
            "sessiond": {"ok": True, "pid": 1, "active_sessions": 0, "detail": "ok"},
            "channels": probed,
            "workers": [],
        })
        self.assertIn("Host mac (local)", rendered)
        self.assertIn("Host fluxibri-server", rendered)
        self.assertIn("Host pi ", rendered)
        self.assertNotIn("Host 127.0.0.1", rendered)
        self.assertNotIn("Host 192.0.2.14", rendered)
        self.assertIn(":8188 (tunnel)", rendered)
        self.assertLess(rendered.index("Host mac (local)"), rendered.index("Host fluxibri-server"))
        # pi-vision and pi-voice share the single "Host pi" bucket.
        pi_block = rendered.split("Host pi ", 1)[1]
        self.assertIn("pi-vision", pi_block)
        self.assertIn("pi-voice", pi_block)

        status_snap = system_status.build_system_status(None, {"channels": raw_channels})
        devices = {d["name"]: d for d in status_snap["cluster"]["devices"]}
        self.assertEqual(devices["gpu-text"]["host_group"], "fluxibri-server")
        self.assertEqual(devices["gpu-text"]["io_host_group"], "fluxibri-server")
        self.assertEqual(devices["pi-voice"]["host_group"], "local")
        self.assertEqual(devices["pi-voice"]["io_host_group"], "pi")

    def test_format_system_status_text_includes_power_and_hardware_metadata_without_mid_fleet_truncation(self):
        from fluxibri import system_status

        channels = [
            {
                "name": f"lane-{idx:02d}",
                "capability": "text",
                "accelerator": "gpu" if idx == 0 else "npu",
                "size_class": "large" if idx == 0 else "small",
                "context_window": 16384 if idx == 0 else 8192,
                "base": f"http://127.0.0.1:{8100 + idx}/v1",
                "draw_w": 180.0 if idx == 0 else 15.0,
                "on_demand": True,
                "backend_running": idx == 0,
                "max_inflight": 2,
                "models": [f"model-{idx:02d}"],
            }
            for idx in range(14)
        ]
        power = {
            "mode": "off",
            "source": "development",
            "decision": {"allowed": True, "tier": "large", "surplus_w": 9900.0},
            "vision": {"allowed": True},
            "voice": {"allowed": True, "busy": False, "seconds": 7200},
        }
        snap = system_status.build_system_status(power, {"channels": channels})
        rendered = system_status.format_system_status_text(snap)
        self.assertIn("180 W", rendered)
        self.assertIn("15 W", rendered)
        self.assertIn("gpu, large, 16k ctx", rendered)
        self.assertIn("lane-13", rendered)
        self.assertIn("Freigaben:", rendered)


class ConfigResolversTest(unittest.TestCase):
    def test_second_session_daemon_cannot_recover_the_live_owners_state(self):
        with tempfile.TemporaryDirectory(prefix="fluxibri-owner-", dir="/tmp") as directory:
            root = Path(directory)
            state = root / "state"
            state.mkdir()
            with (state / "sessiond.lock").open("a+b") as owner:
                fcntl.flock(owner, fcntl.LOCK_EX | fcntl.LOCK_NB)
                attempt = subprocess.run(
                    [sys.executable, "-m", "fluxibri.daemon", "--socket", str(root / "other.sock"),
                     "--config", str(root / "profile.json")], cwd=config.repo_root(),
                    env={**os.environ, "FLUXIBRI_STATE_DIR": str(state)}, capture_output=True,
                    text=True, timeout=5,
                )
            self.assertEqual(attempt.returncode, 1, attempt.stderr)
            self.assertIn("already owns this state directory", attempt.stderr)
            self.assertFalse((state / "sessions").exists())
            self.assertFalse((root / "other.sock").exists())

    def test_installed_mac_paths_apply_only_to_their_checkout_and_yield_to_overrides(self):
        with tempfile.TemporaryDirectory() as temporary, \
                mock.patch.object(config.sys, "platform", "darwin"), \
                mock.patch.dict(os.environ, {}, clear=True):
            home = Path(temporary)
            checkout = home / "checkout"
            setup = home / "settings folder" / "user.json"
            socket = home / "run folder" / "user.sock"
            agents = home / "Library" / "LaunchAgents"
            agents.mkdir(parents=True)
            agent = agents / (config.SESSIOND_LABEL + ".plist")
            agent.write_bytes(plistlib.dumps({
                "Label": config.SESSIOND_LABEL,
                "WorkingDirectory": str(checkout),
                "ProgramArguments": ["/usr/bin/python3", "-m", "fluxibri.daemon",
                                     "--root", str(checkout), "--socket", str(socket),
                                     "--config", str(setup)],
            }))
            agent.chmod(0o644)
            with mock.patch.object(Path, "home", return_value=home):
                os.environ["HOME"] = str(home)
                os.environ["FLUXIBRI_CORE"] = str(checkout)
                self.assertEqual(config.default_path(), setup)
                self.assertEqual(config.default_socket(), socket)
                with mock.patch.dict(os.environ, {"FLUXIBRI_CONFIG": "~/temporary.json"}):
                    self.assertEqual(config.default_path(), home / "temporary.json")
                    self.assertEqual(config.default_socket(), socket)

                os.environ["FLUXIBRI_CORE"] = str(home / "other-checkout")
                self.assertEqual(config.default_path(), home / ".fluxibri" / "config.json")
                self.assertEqual(config.default_socket(), home / ".fluxibri" / "session.sock")
                self.assertEqual(config.default_path(previous_install=True), setup)
                self.assertEqual(config.default_socket(previous_install=True), socket)
                with mock.patch.object(config.sys, "platform", "linux"):
                    self.assertEqual(config.default_socket(previous_install=True),
                                     home / ".fluxibri" / "session.sock")

    def test_mac_paths_ignore_untrusted_or_invalid_launch_agents(self):
        with tempfile.TemporaryDirectory() as temporary, \
                mock.patch.object(config.sys, "platform", "darwin"), \
                mock.patch.dict(os.environ, {}, clear=True):
            home = Path(temporary)
            agents = home / "Library" / "LaunchAgents"
            agents.mkdir(parents=True)
            agent = agents / (config.SESSIOND_LABEL + ".plist")
            args = ["/usr/bin/python3", "-m", "fluxibri.daemon",
                    "--root", str(home), "--socket", str(home / "private.sock"),
                    "--config", str(home / "private.json")]
            record = {"Label": config.SESSIOND_LABEL, "WorkingDirectory": str(home),
                      "ProgramArguments": args}
            fallback = home / ".fluxibri" / "session.sock"
            with mock.patch.object(Path, "home", return_value=home):
                for value in (dict(record, Label="another.service"),
                              dict(record, ProgramArguments=args[:-1] + ["relative.json"]),
                              dict(record, ProgramArguments=args[:2] + ["another.daemon"] + args[3:]),
                              dict(record, ProgramArguments=args[:7] + ["--socket", args[-1]])):
                    agent.write_bytes(plistlib.dumps(value))
                    self.assertEqual(config.default_socket(previous_install=True), fallback)
                agent.write_bytes(b"p" * (65 * 1024))
                self.assertEqual(config.default_socket(previous_install=True), fallback)
                agent.write_bytes(plistlib.dumps(record))
                agent.chmod(0o666)
                self.assertEqual(config.default_socket(previous_install=True), fallback)
                linked = agent.with_name("elsewhere.plist")
                agent.rename(linked)
                linked.chmod(0o644)
                agent.symlink_to(linked)
                self.assertEqual(config.default_socket(previous_install=True), fallback)

    def test_custom_gate_derives_chat_url_when_only_gate_is_set(self):
        with tempfile.TemporaryDirectory() as temporary:
            path = Path(temporary) / "config.json"
            path.write_text('{"runtime":{"gate_url":"http://127.0.0.1:19091/v1"}}')
            runtime = config.load(path)["runtime"]
            self.assertEqual(runtime["gate_url"], "http://127.0.0.1:19091")
            self.assertEqual(runtime["chat_url"],
                             "http://127.0.0.1:19091/v1/chat/completions")

    def test_a_partial_prompt_override_can_use_the_user_prompt_directory(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            overrides, user_prompts = root / "experiment", root / ".fluxibri" / "prompts"
            overrides.mkdir()
            user_prompts.mkdir(parents=True)
            (overrides / "answer.txt").write_text("Experiment")
            (user_prompts / "ask.txt").write_text("User prompt: {answer_guidance}")
            with mock.patch.dict(os.environ, {"FLUXIBRI_PROMPTS_DIR": str(overrides)}), \
                    mock.patch.object(Path, "home", return_value=root):
                self.assertEqual(prompts.ask_system_prompt(), "User prompt: Experiment")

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
