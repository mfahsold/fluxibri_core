"""Tests for configurable dossier limits, Fleet swarm execution, dialog tool, and RPCs."""

from __future__ import annotations

import json
from pathlib import Path
import re
import tempfile
import threading
import time
import unittest
from unittest import mock

from fluxibri import config
from fluxibri.api import ApiError, ControlClient, ControlServer
from fluxibri.service import SessionService
from fluxibri.task_profile import (
    dossier_mode_override,
    dossier_settings_requested,
    dossier_workers_override,
    long_output_size,
    plan_turn,
    select_tools,
)
from fluxibri.tools import FLUXIBRI_TOOL_NAMES, FluxibriToolbox
from fluxibri.work_checkpoint import (
    DossierLengthError,
    advance_work,
    checkpoint,
    confirm_dossier_text,
    dossier_limits,
    dossier_parallel_bounds,
    dossier_plan,
    dossier_progress,
    dossier_status,
    work_status,
)
from fluxibri.presentation import format_work_status


class DossierConfigTests(unittest.TestCase):
    def test_defaults_and_save_round_trip(self):
        with tempfile.TemporaryDirectory() as tmp:
            cfg_path = Path(tmp) / "config.json"
            self.assertEqual(config.dossier_config(config.default_config()), config.DEFAULT_DOSSIER_CONFIG)

            saved = config.save_dossier_config(
                {"mode": "swarm", "max_words": 80000, "parallel_workers": 5, "words_per_page": 400},
                path=cfg_path,
            )
            self.assertEqual(saved["mode"], "swarm")
            self.assertEqual(saved["max_words"], 80000)
            self.assertEqual(saved["parallel_workers"], 5)
            self.assertEqual(saved["words_per_page"], 400)
            reloaded = config.load(cfg_path)
            self.assertEqual(config.dossier_config(reloaded), saved)

    def test_validation_rejects_out_of_range_values(self):
        bad_cases = (
            {"mode": "turbo"},
            {"max_words": 100},
            {"max_words": 500000},
            {"max_chars": 1000},
            {"max_sections": 2},
            {"max_sections": 300},
            {"section_words": 50},
            {"words_per_page": 50},
            {"parallel_workers": -1},
            {"parallel_workers": 17},
            {"swarm_model": "   "},
        )
        for bad in bad_cases:
            with self.subTest(bad=bad), self.assertRaises(config.ConfigError):
                config.validate_dossier_config({**config.DEFAULT_DOSSIER_CONFIG, **bad})


class DossierPlanAndProfileTests(unittest.TestCase):
    def test_pages_and_large_word_counts_plan_cleanly(self):
        self.assertEqual(long_output_size("Schreibe 20 Seiten über Energie."), (7000, None, "words"))
        self.assertEqual(long_output_size("Write 10-15 pages about storage.", words_per_page=400),
                         (4000, 6000, "words"))
        self.assertEqual(long_output_size("Erstelle ein Dossier mit 50.000 Wörtern."), (50000, None, "words"))

        plan_50k = dossier_plan("Erstelle ein Dossier mit 50.000 Wörtern.")
        self.assertEqual(plan_50k["lower"], 50000)
        self.assertEqual(plan_50k["unit"], "words")
        self.assertLessEqual(plan_50k["count"], 64)
        self.assertGreater(plan_50k["section_target"], 140)

        plan_20p = dossier_plan("Schreibe ein Dossier mit 20 Seiten im Schwarm mit 4 Workern.")
        self.assertEqual(plan_20p["lower"], 7000)
        self.assertEqual(dossier_mode_override("Schreibe ein Dossier mit 20 Seiten im Schwarm mit 4 Workern."), "swarm")
        self.assertEqual(dossier_workers_override("Schreibe ein Dossier mit 20 Seiten im Schwarm mit 4 Workern."), 4)

    def test_structured_length_errors_distinguish_inverted_and_exceeds_max(self):
        with self.assertRaises(DossierLengthError) as inverted:
            dossier_limits("4.000 bis 2.000 Wörter")
        self.assertEqual(inverted.exception.reason, "inverted_range")

        with self.assertRaises(DossierLengthError) as too_long:
            dossier_limits("60.000 Wörter")
        self.assertEqual(too_long.exception.reason, "exceeds_max")
        self.assertEqual(too_long.exception.requested, 60000)
        self.assertEqual(too_long.exception.limit, 50000)
        self.assertEqual(too_long.exception.unit, "words")

        # Raising max_words in config unlocks 60,000 words immediately.
        plan = dossier_plan("60.000 Wörter", config={"max_words": 100000, "max_sections": 100})
        self.assertEqual(plan["lower"], 60000)
        self.assertLessEqual(plan["count"], 100)

    def test_frozen_plan_remains_immutable_across_advance_work(self):
        cfg = {"max_words": 50000, "section_words": 500}
        plan = dossier_plan("Schreibe ein Dossier mit 10.000 Wörtern.", config=cfg)
        work = checkpoint(
            {"origin_turn": "t1", "request": "Schreibe ein Dossier mit 10.000 Wörtern.",
             "evidence": "Quelle: https://example.com/a\nBeleg."},
            "s_000000000001",
            config=cfg,
        )
        self.assertEqual(work["dossier"]["plan"], plan)
        tampered = {**work, "dossier": {**work["dossier"], "plan": {**plan, "count": plan["count"] + 1}}}
        with self.assertRaises(ValueError):
            advance_work(work, tampered, "s_000000000001", "t1")

    def test_inline_overrides_and_dialog_tool_gating(self):
        self.assertEqual(dossier_mode_override("Schreibe das Dossier im Schwarm."), "swarm")
        self.assertEqual(dossier_mode_override("Bitte sequentiell nacheinander schreiben."), "sequential")
        self.assertEqual(dossier_mode_override("Bitte sequenziell schreiben."), "sequential")
        self.assertEqual(dossier_mode_override("Write it sequential."), "sequential")
        self.assertEqual(dossier_workers_override("Nutze 4 Worker im Schwarm."), 4)
        self.assertTrue(dossier_settings_requested("Erhöhe das Dossier-Limit auf 100.000 Wörter."))
        self.assertTrue(dossier_settings_requested("Zeig mir die aktuellen Schwarm-Einstellungen für Dossiers."))
        self.assertTrue(dossier_settings_requested("Setze das Limit für Dossiers auf 80.000 Wörter."))
        self.assertTrue(dossier_settings_requested("Aktiviere den Schwarm-Modus."))
        self.assertFalse(dossier_settings_requested("Wie wird das Wetter morgen?"))
        self.assertFalse(dossier_settings_requested("Schreibe ein Dossier über Windkraft im Schwarm."))

        normal = plan_turn("Hallo!", tools=FLUXIBRI_TOOL_NAMES)
        self.assertIn("dossier_settings", normal.denied_tools)
        settings_turn = plan_turn(
            "Stelle das Dossier-Limit auf 100.000 Wörter und aktiviere den Schwarm mit 4 Workern.",
            tools=FLUXIBRI_TOOL_NAMES,
        )
        self.assertNotIn("dossier_settings", settings_turn.denied_tools)
        self.assertIn("dossier_settings", select_tools(
            "Zeig mir die Dossier-Einstellungen.", available=FLUXIBRI_TOOL_NAMES))


class DossierToolAndRpcTests(unittest.TestCase):
    def test_dossier_settings_tool_reads_updates_and_resets(self):
        with tempfile.TemporaryDirectory() as tmp:
            cfg_path = Path(tmp) / "config.json"
            reloaded = []
            with mock.patch("fluxibri.config.default_path", return_value=cfg_path), \
                    mock.patch("fluxibri.api.ControlClient") as client_cls:
                client_cls.return_value.call.side_effect = (
                    lambda method, **params: reloaded.append(method) or {}
                )
                box = FluxibriToolbox(notes_dir=str(Path(tmp) / "notes"))

                get_res = box.run_tool("dossier_settings", {})
                self.assertIn("50000 Wörter", get_res)

                set_res = box.run_tool("dossier_settings", {
                    "mode": "swarm",
                    "max_words": 120000,
                    "parallel_workers": 6,
                })
                self.assertIn("120000 Wörter", set_res)
                self.assertIn("Modus: swarm", set_res)
                self.assertIn("parallele Worker: 6", set_res)
                self.assertIn("config.reload", reloaded)

                bad_res = box.run_tool("dossier_settings", {"max_words": 999999})
                self.assertIn("werkzeug-fehler", bad_res)

                reset_res = box.run_tool("dossier_settings", {"reset": True})
                self.assertIn("50000 Wörter", reset_res)
                self.assertIn("Modus: auto", reset_res)

    def test_api_dossier_settings_and_save_rpcs(self):
        with tempfile.TemporaryDirectory(dir="/tmp") as tmp:
            root = Path(tmp)
            cfg_path = root / "config.json"
            sock_path = root / "session.sock"
            service = SessionService(
                root,
                config_path=cfg_path,
                runtime_dir=root / "run",
                state_dir=root / "state",
                power_required=False,
            )
            server = ControlServer(sock_path, service)
            thread = threading.Thread(target=server.serve_forever, daemon=True)
            thread.start()
            try:
                client = ControlClient(sock_path)
                caps = client.call("system.capabilities")
                self.assertTrue(caps["dossier_settings"])

                current = client.call("dossier.settings")
                self.assertEqual(current["max_words"], 50000)
                self.assertEqual(current["mode"], "auto")
                self.assertIn("50,000 words", current["summary"])

                saved = client.call(
                    "dossier.save",
                    mode="swarm",
                    max_words=75000,
                    parallel_workers=4,
                    swarm_model="fleet",
                )
                self.assertEqual(saved["mode"], "swarm")
                self.assertEqual(saved["max_words"], 75000)
                self.assertEqual(saved["parallel_workers"], 4)
                self.assertEqual(service.effective_config()["dossier"]["max_words"], 75000)

                with self.assertRaises(ApiError):
                    client.call("dossier.save", unknown_key=1)

                reset = client.call("dossier.save", reset=True)
                self.assertEqual(reset["max_words"], 50000)
                self.assertEqual(reset["mode"], "auto")
            finally:
                server.shutdown()
                server.server_close()


class DossierSwarmExecutionTests(unittest.TestCase):
    def test_swarm_parallel_waves_commit_in_order_and_fallback_on_worker_error(self):
        from harness.dossier import write_dossier
        from harness.pi_adapter import PiTimeout

        with tempfile.TemporaryDirectory() as tmp:
            notes_dir = Path(tmp) / "notes"
            notes_dir.mkdir()
            request = "Schreibe ein Dossier über Batteriespeicher mit 6.000 Wörtern im Schwarm mit 3 Workern."
            evidence = "Quelle: https://example.com/storage\nLFP-Zellen sind langlebig."
            cfg = {**config.DEFAULT_DOSSIER_CONFIG, "mode": "swarm", "parallel_workers": 3, "section_words": 500}
            work = checkpoint(
                {"origin_turn": "turn1", "request": request, "evidence": evidence},
                "s_000000000001",
                config=cfg,
            )
            total = work["dossier"]["plan"]["count"]
            self.assertGreaterEqual(total, 6)
            headings = [f"Abschnitt {i}" for i in range(1, total + 1)]
            outlined = confirm_dossier_text(work, json.dumps(headings))

            saved_snapshots = []
            progress_messages = []
            models_seen = []
            failed_once = [False]

            def make_session(*args, **kwargs):
                model = kwargs.get("model", "")
                models_seen.append(model)
                session = mock.MagicMock()

                def prompt(text, **options):
                    if "[Dossiergliederung]" in text and "[Dossierabschnitt" not in text:
                        return {"text": json.dumps(headings)}
                    match = re.search(rf"\[Dossierabschnitt (\d+)/{total}\]", text)
                    assert match is not None, f"missing section marker in {text[:200]}"
                    num = int(match.group(1))
                    # Simulate a transient worker timeout on section 2 on the fleet route,
                    # verifying ordered fallback to primary model.
                    if num == 2 and model == "swarm" and not failed_once[0]:
                        failed_once[0] = True
                        raise PiTimeout("worker timeout")
                    low, high = dossier_parallel_bounds(outlined, num - 1)
                    target_words = max(low + 20, (low + high) // 2)
                    body = " ".join(f"S{num}W{w}" for w in range(target_words))
                    return {"text": body}

                session.__enter__.return_value.prompt.side_effect = prompt
                return session

            def save(snapshot):
                saved_snapshots.append(snapshot)
                return snapshot

            with mock.patch("harness.dossier.PiRpcSession", side_effect=make_session):
                finished = write_dossier(
                    work,
                    save,
                    gate_url="http://127.0.0.1:8090",
                    model="agent",
                    binary="pi",
                    deadline=time.monotonic() + 120.0,
                    notes_dir=str(notes_dir),
                    config=cfg,
                    progress=progress_messages.append,
                )

            self.assertEqual(dossier_progress(finished), (total, total))
            self.assertTrue(finished["note"])
            text = (notes_dir / finished["note"]).read_text(encoding="utf-8")
            self.assertIn("swarm", models_seen)
            self.assertIn("agent", models_seen)
            self.assertTrue(failed_once[0])
            positions = [text.index(f"## {head}") for head in headings]
            self.assertEqual(positions, sorted(positions))
            self.assertTrue(any("Swarm" in msg for msg in progress_messages))


    def test_auto_workers_resolves_from_live_powergate_capacity(self):
        from harness.dossier import _resolve_execution

        work = {"request": "Schreibe ein Dossier im Schwarm."}
        cfg = {**config.DEFAULT_DOSSIER_CONFIG, "mode": "swarm", "parallel_workers": 0}
        with mock.patch("harness.dossier.live_swarm_status", return_value={
            "reachable": True, "routes": ["swarm", "fleet"], "nodes": 5,
            "online_nodes": 5, "resident_slots": 6, "total_slots": 8,
            "auto_workers": 7, "members": [],
        }):
            use_swarm, workers, swarm_model, auto_scale = _resolve_execution(
                work, 20, cfg, "agent", gate_url="http://127.0.0.1:8091"
            )
            self.assertTrue(use_swarm)
            self.assertEqual(workers, 7)
            self.assertEqual(swarm_model, "swarm")
            self.assertTrue(auto_scale)

        # Explicit dialog override takes precedence over auto.
        work_override = {"request": "Schreibe ein Dossier im Schwarm mit 12 Workern."}
        use_swarm, workers, _model, auto_scale = _resolve_execution(
            work_override, 20, cfg, "agent", gate_url="http://127.0.0.1:8091"
        )
        self.assertTrue(use_swarm)
        self.assertEqual(workers, 12)
        self.assertFalse(auto_scale)

    def test_spelled_out_number_words_and_dokument_trigger_dossier_and_auto_swarm(self):
        from harness.dossier import _resolve_execution

        req = (
            "Bitte schreibe mir ein ca. f\u00fcnftausend w\u00f6rter langes dokument "
            "\u00fcber die neuestne entwicklungen bei Fusionskraftwerken weltweit. "
            "recherchiere nach wissenschaftliche nartikeln und expertenmeinungen aus dem aktuellen Monaten."
        )
        self.assertEqual(long_output_size(req), (5000, None, "words"))
        self.assertEqual(long_output_size("Schreibe drei bis f\u00fcnftausend W\u00f6rter."), (3000, 5000, "words"))
        self.assertEqual(long_output_size("Erstelle zehn Seiten \u00fcber Solarenergie."), (3500, None, "words"))
        self.assertEqual(long_output_size("Write five thousand words about fusion."), (5000, None, "words"))
        self.assertEqual(long_output_size("Schreibe 5k W\u00f6rter \u00fcber Batterien."), (5000, None, "words"))
        plan = dossier_plan(req)
        self.assertIsNotNone(plan)
        self.assertEqual(plan["lower"], 5000)
        self.assertGreaterEqual(plan["count"], 4)

        turn = plan_turn(req, tools=FLUXIBRI_TOOL_NAMES)
        self.assertEqual(turn.work_steps, ("web_search", "note_write"))
        self.assertEqual(turn.floor, "large")
        self.assertTrue(turn.prepare)

        # In auto mode, a reachable fleet activates swarm starting at 4 sections.
        cfg = {**config.DEFAULT_DOSSIER_CONFIG, "mode": "auto", "parallel_workers": 0}
        with mock.patch("harness.dossier.live_swarm_status", return_value={
            "reachable": True, "routes": ["swarm"], "nodes": 6,
            "online_nodes": 6, "resident_slots": 7, "total_slots": 8,
            "auto_workers": 8, "members": [],
        }):
            use_swarm, workers, swarm_model, _ = _resolve_execution(
                {"request": req}, 6, cfg, "agent", gate_url="http://127.0.0.1:8091"
            )
            self.assertTrue(use_swarm)
            self.assertEqual(workers, 8)
            self.assertEqual(swarm_model, "swarm")

            use_small, _, _, _ = _resolve_execution(
                {"request": req}, 3, cfg, "agent", gate_url="http://127.0.0.1:8091"
            )
            self.assertFalse(use_small)

        # When gate is unreachable in auto mode, stay safely sequential.
        with mock.patch("harness.dossier.live_swarm_status", return_value={
            "reachable": False, "routes": [], "nodes": 0, "online_nodes": 0,
            "resident_slots": 0, "total_slots": 0, "auto_workers": 1, "members": [],
        }):
            use_offline, workers_offline, _, _ = _resolve_execution(
                {"request": req}, 10, cfg, "agent", gate_url="http://127.0.0.1:8091"
            )
            self.assertFalse(use_offline)
            self.assertEqual(workers_offline, 1)

class WorkStatusTests(unittest.TestCase):
    def test_dossier_status_shows_done_open_and_excerpts(self):
        cp = checkpoint({"origin_turn": "t1",
                         "request": "Schreibe ein Dossier mit 5000 Wörtern über Fusionskraftwerke",
                         "steps": ["web_search", "note_write"]}, "s_test")
        status = dossier_status(cp)
        self.assertEqual(status["kind"], "dossier")
        self.assertEqual(status["done"], 0)
        self.assertEqual(status["total"], 36)
        self.assertFalse(status["outline_ready"])

        work = dict(cp)
        work["dossier"] = {**cp["dossier"],
                           "headings": [f"Abschnitt {i}" for i in range(1, 37)],
                           "sections": ["Kernfusion liefert Energie. " * 20,
                                        "Plasma wird magnetisch eingeschlossen. " * 20]}
        status = work_status(work)
        self.assertEqual(status["done"], 2)
        self.assertEqual(status["total"], 36)
        self.assertTrue(status["outline_ready"])
        self.assertEqual(status["sections"][0]["status"], "done")
        self.assertEqual(status["sections"][0]["heading"], "Abschnitt 1")
        self.assertIn("Kernfusion", status["sections"][0]["excerpt"])
        self.assertEqual(status["sections"][2]["status"], "open")
        self.assertEqual(status["sections"][2]["heading"], "Abschnitt 3")

        text = format_work_status(work)
        self.assertIn("Dossier progress: 2/36 sections saved", text)
        self.assertIn("[done] 1. Abschnitt 1", text)
        self.assertIn("[open] 3. Abschnitt 3", text)
        self.assertIn("Kernfusion", text)


if __name__ == "__main__":
    unittest.main()
