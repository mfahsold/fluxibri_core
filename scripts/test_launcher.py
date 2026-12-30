#!/usr/bin/env python3
"""The front door and the first-install profile, tested without a house."""
import io
import json
import os
import plistlib
import re
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import time
import unittest
from unittest import mock

ROOT = Path(__file__).resolve().parents[1]
HAS_GIT_CHECKOUT = (ROOT / ".git").exists() and shutil.which("git") is not None
sys.path.insert(0, str(ROOT))
import importlib.util

CLI_SPEC = importlib.util.spec_from_file_location(
    "fluxibri_cli", ROOT / "bin" / "fluxibri.py")
fluxibri = importlib.util.module_from_spec(CLI_SPEC)
CLI_SPEC.loader.exec_module(fluxibri)

SETUP_SPEC = importlib.util.spec_from_file_location(
    "fluxibri_setup", ROOT / "scripts" / "setup.py")
setup = importlib.util.module_from_spec(SETUP_SPEC)
SETUP_SPEC.loader.exec_module(setup)

from fluxibri import gate_config as config


class LauncherTest(unittest.TestCase):
    def test_installed_command_finds_its_package_when_pythonpath_already_names_the_checkout(self):
        with tempfile.TemporaryDirectory(prefix="fluxibri shell ") as directory:
            cwd = Path(directory)
            command = cwd / "fluxibri"
            command.symlink_to(ROOT / "bin" / "fluxibri.py")
            result = subprocess.run([sys.executable, str(command), "--version"], cwd=cwd,
                                    env={**os.environ, "PYTHONPATH": str(ROOT)},
                                    capture_output=True, text=True, timeout=5, check=True)
        self.assertRegex(result.stdout, r"^Fluxibri \d+\.\d+\.\d+")

    def test_string_guard_checks_ask_and_native_client_sources(self):
        from scripts import check_strings

        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            for name, source in (
                    ("ask.py", 'print("Der Sprachserver ist nicht erreichbar.")\n'),
                    ("App.swift", 'let title = "Prüfen"\n'),
                    ("chat.ts", 'ctx.ui.notify("Der Dienst ist nicht erreichbar.");\n')):
                with self.subTest(name=name):
                    path = root / name
                    path.write_text(source, encoding="utf-8")
                    self.assertEqual(len(check_strings.strings_in(path)), 1)
            self.assertIn(ROOT / "harness" / "ask.py", check_strings.targets([]))

    def test_doctor_checks_the_gate_unless_a_different_endpoint_is_explicit(self):
        from scripts import doctor

        with tempfile.TemporaryDirectory() as directory, \
                mock.patch.dict(os.environ, {}, clear=True), \
                mock.patch.object(doctor, "check") as check, \
                mock.patch.object(doctor, "check_local_setup"), \
                mock.patch("sys.stdout", new_callable=io.StringIO):
            config_path = Path(directory) / "config.json"
            os.environ["FLUXIBRI_CONFIG"] = str(config_path)
            os.environ["FLUXIBRI_TASKS_DIR"] = directory
            self.assertEqual(doctor.main([]), 0)
            self.assertEqual(check.call_args.args[0], "http://127.0.0.1:8091")
            config_path.write_text(json.dumps({"runtime": {"gate_url": "http://localhost:9001",
                                                             "chat_url": "http://localhost:9001/v1/chat/completions"}}),
                                   encoding="utf-8")
            self.assertEqual(doctor.main([]), 0)
            self.assertEqual(check.call_args.args[0], "http://localhost:9001")
            os.environ["FLUXIBRI_URL"] = "http://localhost:9002/"
            self.assertEqual(doctor.main([]), 0)
            self.assertEqual(check.call_args.args[0], "http://localhost:9002")
            self.assertEqual(doctor.main(["--url", "http://127.0.0.1:8090"]), 0)
            self.assertEqual(check.call_args.args[0], "http://127.0.0.1:8090")

    def test_doctor_reports_the_missing_runner_in_the_session_environment(self):
        from scripts import doctor

        report = doctor.Report()
        with mock.patch.object(doctor, "ControlClient") as client:
            client.return_value.workspace_status.return_value = {"setup": {"pi_runner_available": False}}
            doctor.check_local_setup(1, report)
        self.assertIn((doctor.OK, "session service", "responding"), report.rows)
        self.assertIn((doctor.WARN, "Pi coding agent", "not available to the session service"), report.rows)
        self.assertIn("https://docs.pi.dev/latest/quickstart", report.hints[-1])

    def test_doctor_reports_invalid_client_configuration_before_probing(self):
        from scripts import doctor

        with tempfile.TemporaryDirectory() as directory:
            config_path = Path(directory) / "config.json"
            config_path.write_text('{"runtime":{"gate_url":"bad"}}')
            with mock.patch.dict(os.environ, {"FLUXIBRI_CONFIG": str(config_path)}, clear=True), \
                    mock.patch.object(doctor, "check") as check, \
                    mock.patch("sys.stdout", new_callable=io.StringIO) as output:
                self.assertEqual(doctor.main([]), 1)
                self.assertIn("runtime.gate_url", output.getvalue())
            check.assert_not_called()

    def test_doctor_front_door_forwards_diagnostic_options(self):
        options = ["--acp", "--timeout", "3", "--memory-dir", "journal"]
        with mock.patch.object(fluxibri, "run_script", return_value=1) as run:
            self.assertEqual(fluxibri.main(["doctor", *options]), 1)
        run.assert_called_once_with("doctor.py", *options)

    def test_doctor_probes_resident_channels_and_skips_cold_default_models(self):
        from scripts import doctor

        gate = "http://127.0.0.1:8091"
        channels = [
            {"name": "primary", "capability": "text", "energy_class": "burst",
             "base": "http://127.0.0.1:8188/v1", "on_demand": True, "inflight": 1},
            {"name": "secondary", "capability": "text", "energy_class": "burst",
             "base": "http://127.0.0.1:8189/v1"},
        ]
        for on_demand in (True, False):
            with self.subTest(on_demand=on_demand):
                channels[0]["on_demand"] = on_demand
                replies = {
                    gate + "/healthz": {"mode": "on"},
                    gate + "/power": {"decision": {}, "age_s": 1},
                    gate + "/channels": {"channels": channels},
                }
                if not on_demand:
                    replies[gate + "/v1/models"] = {"data": [{"id": "resident"}]}
                report = doctor.Report()
                with mock.patch.object(doctor, "get",
                                       side_effect=lambda url, timeout: (200, replies[url], 1)) as get, \
                        mock.patch("fluxibri.fleet.socket.create_connection") as connect:
                    doctor.check(gate, 5, False, report)
                self.assertEqual({call.args[0] for call in get.call_args_list}, set(replies))
                expected_ports = {8189} if on_demand else {8188, 8189}
                self.assertEqual({call.args[0][1] for call in connect.call_args_list}, expected_ports)
                if on_demand:
                    self.assertIn((doctor.SKIP, "channel primary/text",
                                   "On demand · 1 in flight · unprobed"), report.rows)
                    self.assertTrue(any(state == doctor.SKIP and name == "models"
                                        for state, name, _ in report.rows))
                self.assertFalse(report.failed)

    def test_question_never_needs_a_terminal_in_the_repo(self):
        with mock.patch.object(fluxibri.subprocess, "call", return_value=0) as call:
            fluxibri.ask(["Was", "ist", "los?"])
        argv = call.call_args[0][0]
        self.assertIn("ask.py", argv[1])
        self.assertEqual(argv[-1], "Was ist los?")
        self.assertNotIn("tasks", argv)

    def test_status_reads_the_public_gate(self):
        body = {"signals": {"pv_w": 800, "load_w": 200},
                "decision": {"allowed": False, "surplus_w": 500,
                             "reason": "night"}}
        class Response(io.BytesIO):
            def __enter__(self): return self
            def __exit__(self, *args): return False
        with mock.patch("urllib.request.urlopen",
                        return_value=Response(json.dumps(body).encode())):
            self.assertEqual(fluxibri.status([]), 0)

    def test_hosts_groups_by_logical_host_and_annotates_tunneled_ports(self):
        payload = {
            "channels": [
                {"name": "gpu-text", "capability": "text", "energy_class": "burst",
                 "base": "http://127.0.0.1:8188/v1", "host_group": "fluxibri-server",
                 "io_host_group": "fluxibri-server", "draw_w": 180, "on_demand": True,
                 "models": ["gpu-m"]},
                {"name": "mac-text", "capability": "text", "energy_class": "burst",
                 "base": "http://127.0.0.1:8090/v1", "host_group": "local",
                 "io_host_group": "", "default": True, "draw_w": 35, "on_demand": True,
                 "models": ["mac-m"]},
                {"name": "pi-vision", "capability": "vision", "energy_class": "forward",
                 "base": "http://192.0.2.14:8082/v1", "host_group": "pi",
                 "io_host_group": "pi", "draw_w": 8, "models": ["ax-vision"]},
                {"name": "pi-voice", "capability": "voice", "energy_class": "continuous",
                 "base": "http://192.0.2.14:8085", "host_group": "local",
                 "io_host_group": "pi", "draw_w": 10, "models": ["chain"]},
            ]
        }

        class Response(io.BytesIO):
            def __enter__(self): return self
            def __exit__(self, *args): return False

        output = io.StringIO()
        with mock.patch("urllib.request.urlopen",
                        return_value=Response(json.dumps(payload).encode())), \
                mock.patch("sys.stdout", output):
            self.assertEqual(fluxibri.hosts(["--url", "http://127.0.0.1:8091"]), 0)
        rendered = output.getvalue()
        self.assertIn("\n  mac (local)\n", rendered)
        self.assertIn("\n  fluxibri-server\n", rendered)
        self.assertIn("\n  pi\n", rendered)
        self.assertNotIn("\n  127.0.0.1\n", rendered)
        self.assertNotIn("\n  192.0.2.14\n", rendered)
        self.assertIn("port 8188 (tunnel)", rendered)
        self.assertLess(rendered.index("\n  mac (local)\n"), rendered.index("\n  fluxibri-server\n"))
        pi_section = rendered.split("\n  pi\n", 1)[1]
        self.assertIn("pi-vision", pi_section)
        self.assertIn("pi-voice", pi_section)

    def test_task_gets_the_next_free_slot(self):
        with tempfile.TemporaryDirectory() as tmp:
            tasks = Path(tmp) / "tasks"
            tasks.mkdir()
            (tasks / "001.json").write_text('{"prompt":"old"}')
            with mock.patch.object(fluxibri, "REPO", Path(tmp)):
                fluxibri.task(["Neue", "Aufgabe"])
            created = json.loads((tasks / "002.json").read_text())
            self.assertEqual(created, {"prompt": "Neue Aufgabe", "min_tier": "small"})

    def test_task_never_overwrites_a_finished_result(self):
        with tempfile.TemporaryDirectory() as tmp:
            tasks = Path(tmp) / "tasks"
            (tasks / "done").mkdir(parents=True)
            (tasks / "results").mkdir()
            (tasks / "done" / "001.json").write_text('{"prompt":"old"}')
            (tasks / "results" / "002.json").write_text('{"answer":"old"}')
            with mock.patch.object(fluxibri, "REPO", Path(tmp)):
                fluxibri.task(["Neue", "Aufgabe"])
            self.assertTrue((tasks / "003.json").exists())
            self.assertEqual(json.loads((tasks / "results" / "002.json").read_text()),
                             {"answer": "old"})

    def test_unknown_question_is_not_swallowed_as_a_subcommand(self):
        output = io.StringIO()
        with mock.patch("sys.stdout", output):
            self.assertEqual(fluxibri.main(["--help"]), 0)
        help_text = output.getvalue()
        for heading in ("Ask and voice", "Status and fleet",
                        "Clients and integrations", "Service and configuration"):
            self.assertIn(heading, help_text)
        for command in ("fluxibri voice", "fluxibri status", "fluxibri mcp",
                        "fluxibri desktop", "fluxibri service"):
            self.assertIn(command, help_text)
        with mock.patch.object(fluxibri, "ask", return_value=0) as ask:
            fluxibri.main(["Wie", "spät", "ist", "es?"])
            ask.assert_called_once_with(["Wie", "spät", "ist", "es?"])

    def test_desktop_config_prints_a_powergate_routed_bridge(self):
        with tempfile.TemporaryDirectory() as tmp:
            output = io.StringIO()
            with mock.patch("sys.stdout", output), \
                    mock.patch.dict(os.environ, {
                        "FLUXIBRI_DESKDIVE_CONFIG": str(Path(tmp) / "deskdive.toml"),
                    }):
                self.assertEqual(fluxibri.main(["desktop", "config"]), 0)
            text = output.getvalue()
            self.assertIn('endpoint = "http://127.0.0.1:8091/v1"', text)
            self.assertIn('brain = { provider = "powergate", model = "fleet" }', text)
            self.assertIn('decide = "local"', text)
            self.assertIn('speech = "disabled"', text)

    def test_memory_review_sends_only_saved_user_text_and_requires_each_approval(self):
        from harness import memory_cli

        source = "My dog's name is Sora.\nThe guest room has two beds."
        session = mock.Mock()
        session.call.return_value = {"session_id": "s_example", "turns": [
            {"turn_id": "old", "user": "Other source text"},
            {"turn_id": "chosen", "user": source, "assistant": "Assistant assertion",
             "tool": "Tool output"},
        ]}
        gate = mock.Mock()
        gate.power.return_value = {"decision": {"allowed": True}}
        gate.chat.return_value = {"finish_reason": "stop", "answer": json.dumps([
            {"text": "The dog's name is Sora.", "evidence": "e1", "change": "new", "replaces": None},
            {"text": "The guest room has two beds.", "evidence": "e2", "change": "new", "replaces": None},
        ])}
        output = io.StringIO()
        with tempfile.TemporaryDirectory() as memory_dir, \
                mock.patch.object(memory_cli, "ControlClient", return_value=session), \
                mock.patch.object(memory_cli, "local_review_gate", return_value=gate), \
                mock.patch("sys.stdout", output), \
                mock.patch.object(output, "isatty", return_value=True), \
                mock.patch("sys.stdin.isatty", return_value=True), \
                mock.patch("builtins.input", side_effect=["speichern 1", ""]):
            self.assertEqual(fluxibri.main(["memory", "review", "--session", "s_example",
                                            "--turn", "chosen", "--memory-dir", memory_dir]), 0)
            facts = memory_cli.Memory(memory_dir).facts()

        prompt = gate.chat.call_args.args[0]
        for line in source.splitlines():
            self.assertIn(line, prompt)
        for excluded in ("Other source text", "Assistant assertion", "Tool output"):
            self.assertNotIn(excluded, prompt)
        self.assertIn("Quote", output.getvalue())
        self.assertEqual([fact["text"] for fact in facts], ["The dog's name is Sora."])
        self.assertEqual(facts[0]["evidence"]["quote"], "My dog's name is Sora.")

    def test_voice_is_managed_and_talk_stays_compatible(self):
        with mock.patch.object(fluxibri, "managed_voice", return_value=0) as voice:
            self.assertEqual(fluxibri.main(["voice", "--profile", "household"]), 0)
            voice.assert_called_once_with(["--profile", "household"],
                                          prog="fluxibri voice")
        with mock.patch.object(fluxibri, "managed_voice", return_value=0) as voice:
            self.assertEqual(fluxibri.main(["talk", "--debug"]), 0)
            voice.assert_called_once_with(["--debug"], prog="fluxibri talk")

    def test_photo_commands_never_go_through_ask(self):
        with mock.patch.object(fluxibri, "photo_booth", return_value=0) as booth, \
                mock.patch.object(fluxibri, "run_harness") as harness:
            for command in (["/cheese"], ["ask", "📸"], ["photo"]):
                self.assertEqual(fluxibri.main(command), 0)
                booth.assert_called_with([])
            harness.assert_not_called()

    def test_photo_preview_passes_explicit_source_and_socket_to_the_native_client(self):
        from fluxibri import photo_booth

        with mock.patch.object(photo_booth, "_client_binary", return_value=Path("/example/Fluxibri")), \
                mock.patch.object(photo_booth.sys, "platform", "darwin"), \
                mock.patch.object(photo_booth.subprocess, "call", return_value=0) as call:
            self.assertEqual(photo_booth.main(["--preview", "Family photo.jpg"],
                                             socket_path=Path("/tmp/photo-test.sock")), 0)
        binary, mode, payload = call.call_args.args[0]
        self.assertEqual((binary, mode), ("/example/Fluxibri", "--photo-terminal"))
        request = json.loads(payload)
        self.assertEqual(request["preview"], str(Path("Family photo.jpg").absolute()))
        self.assertEqual(request["socket"], "/tmp/photo-test.sock")
        self.assertFalse(request["interactive"])

    def test_photo_shirt_can_use_the_photo_without_a_style_argument(self):
        from fluxibri import photo_booth

        with mock.patch.object(photo_booth, "_client_binary", return_value=Path("/example/Fluxibri")), \
                mock.patch.object(photo_booth.sys, "platform", "darwin"), \
                mock.patch.object(photo_booth.subprocess, "call", return_value=0) as call:
            result = photo_booth.main(["--input", "Cup.jpg", "--shirt", "--output", "Print.png"])
        self.assertEqual(result, 0)
        request = json.loads(call.call_args.args[0][-1])
        self.assertTrue(request["shirt"])
        self.assertIsNone(request["style"])
        self.assertEqual(request["output"], str(Path("Print.png").absolute()))

    def test_terminal_camera_selects_a_bundle_with_camera_handoff(self):
        from fluxibri import photo_booth

        with tempfile.TemporaryDirectory() as directory:
            bundles = [Path(directory) / name for name in ("Installed.app", "Development.app")]
            binaries = []
            for bundle, metadata in zip(bundles, (
                    {"photoTerminal": True}, {"photoTerminal": True, "photoCameraHandoff": True})):
                contents = bundle / "Contents"
                binary = contents / "MacOS" / "Fluxibri"
                binary.parent.mkdir(parents=True)
                binary.touch()
                binary.chmod(0o700)
                config = contents / "Resources" / "config.json"
                config.parent.mkdir()
                config.write_text(json.dumps(metadata), encoding="utf-8")
                binaries.append(binary)
            with mock.patch.object(photo_booth, "app_bundles", return_value=bundles):
                self.assertEqual(photo_booth._client_binary(camera=True), binaries[1])
                self.assertEqual(photo_booth._client_binary(), binaries[0])

    def test_service_start_uses_installed_user_agent_and_socket_override(self):
        socket_path = "/tmp/fluxibri-test/session.sock"
        with mock.patch.dict(os.environ, {"FLUXIBRI_SESSION_SOCKET": socket_path}), \
                mock.patch.object(fluxibri.subprocess, "call", return_value=0) as call:
            self.assertEqual(fluxibri.service(["start"]), 0)
        command = call.call_args.args[0]
        self.assertEqual(command[-1], "--start-session")
        self.assertEqual(call.call_args.kwargs["env"]["FLUXIBRI_SESSION_SOCKET"],
                         socket_path)

    def test_service_restart_and_stop_map_to_setup_actions(self):
        for action, setup_action in (("restart", "--restart-session"),
                                     ("stop", "--stop-session")):
            with mock.patch.object(fluxibri.subprocess, "call", return_value=0) as call, \
                    mock.patch.dict(os.environ, {}, clear=True):
                self.assertEqual(fluxibri.service([action]), 0)
                self.assertEqual(call.call_args.args[0][-1], setup_action)
                self.assertNotIn("FLUXIBRI_SESSION_SOCKET", call.call_args.kwargs["env"])


class TuiTest(unittest.TestCase):
    def setUp(self):
        from fluxibri import tui

        patcher = mock.patch.object(
            tui, "read_text", side_effect=lambda prompt="": input(prompt)
        )
        patcher.start()
        self.addCleanup(patcher.stop)

    def test_photo_shortcut_opens_from_the_ask_prompt_without_a_model_turn(self):
        from fluxibri import tui

        client = mock.Mock(path=Path("/tmp/photo-test.sock"))
        with mock.patch.object(tui, "read_text", return_value="/cheese"), \
                mock.patch.object(tui, "photo_booth", return_value=0) as booth, \
                mock.patch.object(tui.subprocess, "Popen") as ask:
            self.assertEqual(tui._text(client), 0)
        booth.assert_called_once_with([], socket_path=client.path)
        ask.assert_not_called()

    def test_text_uses_harness_script_entrypoint_from_repository(self):
        from fluxibri import tui

        def finish(command, **_kwargs):
            path = Path(command[command.index("--result-receipt") + 1])
            path.write_text('{"answer":"Fixture answer"}', encoding="utf-8")
            return mock.Mock(wait=mock.Mock(return_value=0))

        with mock.patch("builtins.input", return_value="Frage aus dem TUI"), \
                mock.patch.object(tui.subprocess, "Popen",
                                  side_effect=finish) as popen:
            self.assertEqual(tui._text(object()), 0)
        command = popen.call_args.args[0]
        self.assertEqual(command[0], sys.executable)
        self.assertEqual(Path(command[1]), ROOT / "harness" / "ask.py")
        self.assertEqual(command[2:4], ["--progress", "--result-receipt"])
        self.assertEqual(command[-2:], ["--", "Frage aus dem TUI"])
        self.assertEqual(popen.call_args.kwargs["cwd"], str(ROOT))

    def test_weather_follows_up_in_questions_and_keeps_the_time(self):
        from fluxibri import tui
        def finish(command, **_kwargs):
            path = Path(command[command.index("--result-receipt") + 1])
            if command[-1] == "Wie wird das Wetter morgen?":
                receipt = {"clarification": {"prompt": "Für welchen Ort?", "field": "Ort"}}
            else:
                receipt = {"answer": "Fixture weather"}
            path.write_text(json.dumps(receipt), encoding="utf-8")
            child = mock.Mock()
            child.wait.return_value = 0
            return child

        with mock.patch("builtins.input", return_value="Hamburg"), \
                mock.patch.object(tui.subprocess, "Popen", side_effect=finish) as popen:
            self.assertEqual(tui._text(object(), "Wie wird das Wetter morgen?"), 0)
        self.assertEqual(popen.call_count, 2)
        self.assertEqual(popen.call_args.args[0][-1], "Wie wird das Wetter morgen?\nOrt: Hamburg")

    def test_text_missing_receipt_leaves_the_current_conversation_selected(self):
        from fluxibri import tui

        select = mock.Mock()
        with mock.patch.object(tui.subprocess, "Popen") as popen:
            popen.return_value.wait.return_value = 0
            self.assertEqual(tui._text(object(), "Fixture", on_context=select), 1)
        select.assert_not_called()

    def test_note_receipt_offers_the_exact_written_file(self):
        from fluxibri import chat_view, tui

        def finish(command, **_kwargs):
            path = Path(command[command.index("--result-receipt") + 1])
            path.write_text('{"notes":["test.md"]}')
            child = mock.Mock()
            child.wait.return_value = 0
            return child

        with tempfile.TemporaryDirectory() as directory:
            note = Path(directory) / "test.md"
            note.write_text("# Eine Testnotiz\n")
            with mock.patch.object(chat_view, "notes_dir", return_value=note.parent), \
                    mock.patch.object(chat_view, "read_or_open_note") as read, \
                    mock.patch.object(tui.subprocess, "Popen", side_effect=finish), \
                    mock.patch.object(tui.sys.stdin, "isatty", return_value=True), \
                    mock.patch.object(tui.sys.stdout, "isatty", return_value=True), \
                    mock.patch("builtins.input", return_value="o"):
                self.assertEqual(tui._text(object(), "Schreib eine Notiz."), 0)
        read.assert_called_once_with(note, open_in_app=True)

    def test_continue_uses_the_work_id_instead_of_starting_the_microphone(self):
        from fluxibri import tui
        client = mock.Mock()
        client.call.return_value = {"work_checkpoint": {"stage": "researched", "id": "s_demo/t1"}}
        with mock.patch("builtins.input", return_value="a"), \
                mock.patch.object(tui, "_text", return_value=0) as text, \
                mock.patch.object(tui, "_voice") as voice:
            self.assertEqual(tui._continue_chat(client, {"id": "s_demo", "kind": "voice"}, None), 0)
        text.assert_called_once_with(client, work_id="s_demo/t1", on_answer=None)
        voice.assert_not_called()

    def test_interrupted_question_can_be_corrected_before_retry(self):
        from fluxibri import tui
        client = mock.Mock()
        client.call.return_value = {"unanswered": {"turn_id": "t1", "user": "Alte Frage"}}
        with mock.patch("builtins.input", side_effect=("e", "Korrigierte Frage")), \
                mock.patch.object(tui, "_text", return_value=0) as text:
            self.assertEqual(tui._continue_chat(client, {"id": "s_demo"}, None), 0)
        text.assert_called_once_with(client, "Korrigierte Frage", on_answer=None)

    def test_reopening_a_saved_memory_question_never_retries_it_as_a_regular_question(self):
        from fluxibri import tui

        session_id = "s_0123456789ab"
        pending = {"turn_id": "t1", "user": "Alte Frage", "memory_only": True}
        failed = {**pending, "failure": {"message": "Try later", "retryable": True}}
        for draft in ({"unanswered": pending}, {"turns": [failed]}):
            with self.subTest(draft=draft):
                client = mock.Mock()
                client.call.return_value = {**draft, "work_checkpoint": {
                    "id": f"{session_id}/older", "stage": "researched"}}
                with mock.patch("builtins.input", side_effect=("e", "Korrigierte Frage")), \
                        mock.patch.object(tui, "_text", return_value=0) as text:
                    self.assertEqual(tui._continue_chat(client, {"id": session_id, "kind": "text"}, None), 0)
                text.assert_called_once_with(client, "Korrigierte Frage", on_answer=None,
                                             context_session=session_id, memory_only=True)

    def test_voice_offers_new_notes_before_feedback(self):
        from fluxibri import tui
        client = mock.Mock()
        client.call.return_value = {
            "turns": [{"turn_id": "new", "at": 5.0}],
            "notes": [{"turn_id": "old", "file": "old.md"},
                      {"turn_id": "new", "file": "new.md"}],
        }

        def finish(_client, *, on_session, **_kwargs):
            on_session("s_current")
            return 0

        with mock.patch.object(tui, "run_session", side_effect=finish), \
                mock.patch.object(tui.time, "time", return_value=4.0), \
                mock.patch.object(tui, "_offer_notes", return_value=True) as offer, \
                mock.patch.object(tui, "_rate_last_turn") as feedback:
            self.assertEqual(tui._voice(client, None), 0)
        client.call.assert_called_once_with("session.history", session_id="s_current")
        offer.assert_called_once_with(["new.md"])
        feedback.assert_not_called()

    def test_text_question_ctrl_c_stops_the_child_and_returns_130(self):
        from fluxibri import tui

        class Process:
            returncode = None
            terminated = False

            def terminate(self):
                self.terminated = True

            def wait(self, timeout=None):
                if timeout is None:
                    raise KeyboardInterrupt
                return 0

        process = Process()
        with mock.patch.object(tui.subprocess, "Popen", return_value=process):
            self.assertEqual(tui._text(object(), "Frage"), 130)
        self.assertTrue(process.terminated)

    def test_doctor_ctrl_c_is_a_cancel_not_a_traceback(self):
        from fluxibri import tui
        with mock.patch.object(tui.subprocess, "call",
                               side_effect=KeyboardInterrupt):
            self.assertEqual(tui._doctor(), 130)

    def test_the_resume_picker_survives_ctrl_d(self):
        from fluxibri import tui
        saved = [{"id": "s_1"}, {"id": "s_2"}]
        with mock.patch.object(tui, "input", side_effect=EOFError, create=True):
            self.assertIsNone(tui._choose_session(saved))

    def test_one_optional_label_per_conversation_and_enter_skips(self):
        from fluxibri import tui
        with mock.patch("fluxibri.feedback.last_turn",
                        return_value={"turn_id": "t_1"}), \
                mock.patch("fluxibri.feedback.record") as record, \
                mock.patch.object(tui.sys, "stdin",
                                  mock.Mock(isatty=lambda: True)), \
                mock.patch("builtins.input", return_value=""):
            tui._rate_last_turn()
        record.assert_not_called()

    def test_a_voice_label_is_recorded_for_the_last_turn(self):
        from fluxibri import tui
        with mock.patch("fluxibri.feedback.last_turn",
                        return_value={"turn_id": "t_1"}), \
                mock.patch("fluxibri.feedback.record") as record, \
                mock.patch.object(tui.sys, "stdin",
                                  mock.Mock(isatty=lambda: True)), \
                mock.patch("builtins.input", return_value="s"):
            tui._rate_last_turn()
        record.assert_called_once_with("schlecht")

    def test_interrupted_voice_turn_does_not_prompt_for_an_earlier_answer(self):
        from fluxibri import tui
        with mock.patch("fluxibri.feedback.last_turn",
                        return_value={"turn_id": "t_prior", "at": 10.0}), \
                mock.patch.object(tui.sys, "stdin", mock.Mock(isatty=lambda: True)), \
                mock.patch("builtins.input") as ask:
            tui._rate_last_turn(since=11.0)
        ask.assert_not_called()

    def test_pi_snapshot_places_the_note_after_the_turn_that_saved_it(self):
        from fluxibri.chat_view import _snapshot
        from tempfile import TemporaryDirectory

        with TemporaryDirectory() as directory:
            path = Path(directory) / "chat.jsonl"
            (path.parent / "note.md").write_text("# Dachbegrünung\n", encoding="utf-8")
            turns = [{"turn_id": "t1", "user": "Hallo", "assistant": "Hallo"},
                     {"turn_id": "t2", "user": "Schreibe ein Dossier", "assistant": "Gespeichert"},
                     {"turn_id": "t3", "user": "Danke", "assistant": "Gerne"}]
            _snapshot(path, turns, [{"turn_id": "t2", "file": "note.md"}], path.parent)
            entries = [json.loads(line) for line in path.read_text().splitlines()]
        self.assertEqual(entries[4]["message"]["content"][0]["text"], "Gespeichert")
        self.assertEqual(entries[5]["customType"], "fluxibri-saved-note")
        self.assertEqual(entries[5]["data"], {"title": "Dachbegrünung", "file": "note.md"})
        self.assertEqual(entries[5]["parentId"], entries[4]["id"])
        self.assertEqual(entries[6]["message"]["content"][0]["text"], "Danke")

    def test_the_resume_picker_defaults_to_the_newest_and_can_cancel(self):
        from fluxibri import tui
        saved = [{"id": "s_new", "history_turns": 2,
                  "last_turn": {"user": "neu"}},
                 {"id": "s_old", "history_turns": 1,
                  "last_turn": {"user": "alt"}}]
        for typed, expected in (("", "s_new"), ("1", "s_new"),
                                ("2", "s_old"), ("q", None)):
            with self.subTest(typed=typed), \
                    mock.patch("builtins.input", return_value=typed), \
                    mock.patch("sys.stdout", io.StringIO()):
                chosen = tui._choose_session(saved)
            self.assertEqual(chosen["id"] if chosen else None, expected)
        with mock.patch("builtins.input",
                        side_effect=AssertionError("must not prompt")), \
                mock.patch("sys.stdout", io.StringIO()):
            self.assertEqual(tui._choose_session([saved[0]])["id"], "s_new")

    def test_voice_refusal_is_not_reported_as_a_completed_conversation(self):
        from fluxibri import tui
        class Client:
            def call(self, method):
                self.asserted_method = method
                return {"protocol": 1}

        client = Client()
        input_values = iter(("1", "q"))
        output = io.StringIO()
        with mock.patch("builtins.input", side_effect=lambda _prompt="": next(input_values)), \
                mock.patch.object(tui, "_client", return_value=client), \
                mock.patch.object(tui, "_voice", return_value=1), \
                mock.patch("sys.stdout", output):
            self.assertEqual(tui.run(Path("/unused.sock")), 0)
        self.assertNotIn("Conversation ended.", output.getvalue())
        self.assertIn("Main menu · [d] Diagnostics", output.getvalue())

    def test_resume_line_falls_back_to_the_last_turn_text(self):
        from fluxibri import tui

        class Client(tui.ControlClient):
            def call(self, method, **params):
                if method == "workspace.status":
                    raise tui.ApiError("method_not_found", "older session service")
                if method == "status.get":
                    return {"power": {}, "sessions": [{
                        "id": "s_1", "kind": "voice", "lifecycle": "closed",
                        "history_turns": 3, "updated_at": 1.0,
                        "transcript": "", "answer": "",
                        "last_turn": {"user": "Was ist mit der AfD?",
                                      "assistant": "Die Suche fand nichts."}}]}
                return {"protocol": 1}

        output = io.StringIO()
        with mock.patch("builtins.input", return_value="q"), \
                mock.patch.object(tui, "_client", return_value=Client("/unused.sock")), \
                mock.patch("sys.stdout", output):
            tui.run(Path("/unused.sock"))
        self.assertIn("Was ist mit der AfD?", output.getvalue())
        self.assertIn("3 turns", output.getvalue())

    def test_dynamic_session_fields_never_crash_the_household_text(self):
        from fluxibri import tui, voice_client
        # Records from older versions may miss fields or carry None.
        self.assertEqual(tui._rounds(None), "0 turns")
        self.assertEqual(tui._rounds(1), "1 turn")
        self.assertEqual(tui._rounds("3"), "3 turns")
        self.assertEqual(tui._rounds("kaputt"), "0 turns")
        self.assertEqual(tui._excerpt(None), "")
        excerpt = tui._excerpt("wort " * 100)
        self.assertLessEqual(len(excerpt), 48)
        self.assertIn("wort", excerpt)
        self.assertTrue(excerpt.endswith("…"))

        line = voice_client._summary({"id": "s_abc", "lifecycle": "closed",
                                      "history_turns": 1, "updated_at": None,
                                      "transcript": "Frage"})
        self.assertIn("Ended", line)
        self.assertIn("1 turn", line)
        self.assertNotIn("turns", line)
        unknown = voice_client._summary({"id": "s_x"})
        self.assertIn("0 turns", unknown)

    def test_resume_entry_lists_finished_conversations_newest_first(self):
        from fluxibri import tui
        status = {"sessions": [
            {"id": "live", "kind": "voice", "lifecycle": "active", "updated_at": 9},
            {"id": "old", "kind": "voice", "lifecycle": "closed", "updated_at": 1},
            {"id": "new", "kind": "voice", "lifecycle": "failed", "updated_at": 5},
            {"id": "text", "kind": "text", "lifecycle": "closed", "updated_at": 9},
        ]}
        self.assertEqual([item["id"] for item in tui._saved_sessions(status)],
                         ["new", "old"])
        self.assertEqual([item["id"] for item in tui._saved_sessions(status, voice_only=False)],
                         ["text", "new", "old"])
        self.assertEqual(tui._saved_sessions(None), [])

    def test_status_view_is_plain_english(self):
        from fluxibri import tui
        status = {
            "power": {
                "reachable": True,
                "signals": {"pv_w": 0.0, "load_w": 180.0, "battery_soc": 28.0},
                "decision": {
                    "allowed": False, "tier": "idle", "surplus_w": -280.0,
                    "reason": "no production, battery below floor", "retry_after_s": 300,
                },
                "voice": {
                    "allowed": False,
                    "reason": "surplus -280 W does not cover a 300 W voice session",
                    "seconds": 0,
                },
                "vision": {
                    "allowed": False,
                    "reason": "not enough surplus for vision",
                    "code": "insufficient_surplus",
                    "surplus_w": -280.0,
                    "min_surplus_w": 150.0,
                    "retry_after_s": 120,
                },
                "energy": {"budget_wh": 40.0, "used_wh": 0.5},
            },
            "sessions": [],
        }
        banner = tui._render_banner(status)
        self.assertIn("Waiting for power", banner)
        self.assertIn("No solar production", banner)
        menu = tui._render_menu(status, {"pending": 1, "finished": 2}, [], "Fluxibri Voice", "", False)
        self.assertIn("1 queued", menu)
        view = tui._render_status_view(status, pending_count=1, result_count=2)
        self.assertIn("Solar installation & home", view)
        self.assertIn("Available now", view)
        self.assertIn("Vision:", view)
        self.assertIn("Not enough solar surplus", view)
        self.assertNotIn('"battery_soc"', view)

    def test_first_run_shows_setup_separately_from_solar_admission(self):
        from fluxibri import tui

        power = {"reachable": True, "mode": "on", "source": "simulated",
                 "decision": {"allowed": True, "tier": "large"}}
        status = {"power": power, "setup": {"pi_runner_available": False}}
        queue = {"pending": 0, "finished": 0}
        menu = tui._render_menu(status, queue, [], "Fluxibri Voice", "", False)
        self.assertIn("Power for Ask", menu)
        self.assertIn("Ask and Voice need Pi", menu)
        self.assertNotIn("dinner ideas", menu)
        self.assertNotIn("Waiting for power", menu)
        status["setup"]["pi_runner_available"] = True
        menu = tui._render_menu(status, queue, [], "Fluxibri Voice", "", False)
        self.assertIn("Voice needs setup", menu)
        self.assertIn("dinner ideas", menu)
        power["decision"]["allowed"] = False
        self.assertIn("Queue a question", tui._render_menu(status, queue, [], "Fluxibri Voice", "", False))

    def test_terminal_chrome_keeps_task_status_and_conversation_rows_in_the_viewport(self):
        from fluxibri import tui

        model_id = "m3-0123456789abcdef01234567"
        chats = [{"id": "s1", "title": "会議の記録 über den Energieverbrauch", "history_turns": 2},
                 {"id": "s2", "title": "Einkauf und Essensplan", "history_turns": 1}]
        snapshot = {
            "scheduler": {"message": "Scheduler stopped · run 'fluxibri scheduler start' to process queued tasks."},
            "pending": [{"id": "001", "prompt": "Compare receipts · Kitchen invoice.pdf",
                         "detail": "1 of 2 receipts checked"}],
            "finished": [{"id": "002", "prompt": "Lange Antwort zum Stromverbrauch des Hauses",
                          "detail": "Needs review"}],
            "model3d": [{"id": model_id, "kind": "model3d",
                         "state": "rendering", "prompt": "Preview for the support plate"}],
        }
        for width in (28, 62):
            for color in (True, False):
                with self.subTest(width=width, color=color):
                    with mock.patch.dict(os.environ, {"COLUMNS": str(width)}), \
                            mock.patch.object(tui, "_use_color", return_value=color), \
                            mock.patch("sys.stdout", io.StringIO()) as output, \
                            mock.patch("builtins.input", return_value="q") as prompt:
                        home = tui._render_menu({}, {"pending": 1, "finished": 2}, chats, "Fluxibri Voice", "", True)
                        tasks = tui._render_task_list(snapshot)
                        tui._choose_session(chats)
                        screens = [home, tasks, output.getvalue(), prompt.call_args.args[0].rstrip()]
                    for screen in screens:
                        plain = re.sub(r"\x1b\[[0-9;]*m", "", screen)
                        self.assertTrue(all(tui._cells(line) <= width for line in plain.splitlines()), plain)
                    self.assertIn(model_id, tasks)
                    self.assertIn("Needs review", tasks)
                    self.assertIn("receipts checked", tasks)
                    self.assertIn("Voice · Enter", home)
                    self.assertIn("会議", output.getvalue())

    def test_terminal_dumb_and_no_color_preserve_the_same_controls(self):
        from fluxibri import tui

        tty = mock.Mock(isatty=lambda: True)
        with mock.patch.object(tui.sys, "stdout", tty):
            for environment in ({"TERM": "dumb"}, {"NO_COLOR": "1", "TERM": "xterm"}):
                with mock.patch.dict(os.environ, environment, clear=True):
                    self.assertEqual(tui._action("n", "New task"), "  [n] New task")

    def test_enter_starts_voice_and_direct_question_routes_to_text(self):
        from fluxibri import tui
        class Client:
            def call(self, method):
                return {"protocol": 1}

        inputs = iter(("", "Was koche ich heute?", "5", "q"))
        output = io.StringIO()
        with mock.patch("builtins.input", side_effect=lambda _prompt="": next(inputs)), \
                mock.patch.object(tui, "_client", return_value=Client()), \
                mock.patch.object(tui, "_voice", return_value=0) as voice, \
                mock.patch.object(tui, "_text", return_value=0) as ask, \
                mock.patch("sys.stdout", output):
            self.assertEqual(tui.run(Path("/unused.sock")), 0)
        voice.assert_called_once()
        ask.assert_called_once_with(mock.ANY, question="Was koche ich heute?", on_answer=mock.ANY,
                                    context_session="", on_context=mock.ANY)
        self.assertIn("Fluxibri quick guide", output.getvalue())

    def test_text_copy_uses_the_answer_and_preserves_line_breaks(self):
        from fluxibri import tui

        answer = "Erste Zeile\n\n    eingerückter Code\n"

        for field, status in (("answer", 0), ("partial_answer", 1)):
            with self.subTest(field=field):
                def finish(command, **_kwargs):
                    receipt = Path(command[command.index("--result-receipt") + 1])
                    receipt.write_text(json.dumps({field: answer}), encoding="utf-8")
                    return mock.Mock(wait=mock.Mock(return_value=status))

                output = io.StringIO()
                with mock.patch.object(tui, "_client") as client, \
                        mock.patch.object(tui.subprocess, "Popen", side_effect=finish), \
                        mock.patch.object(tui, "show_copy_status") as copy, \
                        mock.patch("builtins.input", side_effect=["Was ist das Ergebnis?", "k", "q"]), \
                        mock.patch("sys.stdout", output):
                    client.return_value.call.return_value = {"protocol": 1}
                    self.assertEqual(tui.run(Path("/unused.sock")), 0)
                copy.assert_called_once_with(answer)
                self.assertNotIn("Main menu · [d] Diagnostics", output.getvalue())

    def test_memory_menu_selects_one_read_only_question_and_keeps_its_answer_copyable(self):
        from fluxibri import tui

        answer = "Abholung am Dienstag [M1]."
        commands = []

        def finish(command, **_kwargs):
            commands.append(command)
            receipt = Path(command[command.index("--result-receipt") + 1])
            receipt.write_text(json.dumps({"answer": answer}), encoding="utf-8")
            return mock.Mock(wait=mock.Mock(return_value=0))

        output = io.StringIO()
        with mock.patch.object(tui, "_client") as client, \
                mock.patch.object(tui, "list_tasks", return_value=([], [])), \
                mock.patch.object(tui.subprocess, "Popen", side_effect=finish), \
                mock.patch.object(tui, "photo_booth") as photo, \
                mock.patch.object(tui, "show_copy_status") as copy, \
                mock.patch("builtins.input", side_effect=["m", "a", "/cheese", "k", "Wie spät ist es?", "q"]), \
                mock.patch("sys.stdout", output):
            client.return_value.call.return_value = {"protocol": 1}
            self.assertEqual(tui.run(Path("/unused.sock")), 0)
        self.assertIn("Ask saved memories", output.getvalue())
        self.assertEqual(len(commands), 2)
        self.assertIn("--memory-only", commands[0])
        self.assertEqual(commands[0][-1], "/cheese")
        self.assertNotIn("--memory-only", commands[1])
        photo.assert_not_called()
        copy.assert_called_once_with(answer)

    def test_terminal_clipboard_uses_native_mac_command_without_pi(self):
        from fluxibri import terminal

        payload = "Größe 📋\n\n    code\n"
        with mock.patch.object(terminal.sys, "platform", "darwin"), \
                mock.patch.dict(os.environ, {}, clear=True), \
                mock.patch.object(terminal, "_helper") as helper, \
                mock.patch.object(terminal.subprocess, "run",
                                  return_value=mock.Mock(returncode=0)) as run:
            self.assertTrue(terminal.copy_text(payload))
        helper.assert_not_called()
        run.assert_called_once_with(["/usr/bin/pbcopy"], input=payload, encoding="utf-8",
                                    stderr=subprocess.DEVNULL, timeout=3)

    def test_terminal_clipboard_keeps_pi_fallback_for_remote_sessions(self):
        from fluxibri import terminal

        with mock.patch.object(terminal.sys, "platform", "darwin"), \
                mock.patch.dict(os.environ, {"SSH_CONNECTION": "remote"}), \
                mock.patch.object(terminal, "_helper", return_value=["pi-copy"]) as helper, \
                mock.patch.object(terminal.subprocess, "run",
                                  return_value=mock.Mock(returncode=0)) as run:
            self.assertTrue(terminal.copy_text("Answer"))
        helper.assert_called_once_with("copy")
        self.assertEqual(run.call_args.args[0], ["pi-copy"])

    def test_saved_answer_is_copyable_on_tui_start(self):
        from fluxibri import tui

        client = mock.Mock()
        answer = "Saved\nanswer " * 60
        client.call.side_effect = [
            {"protocol": 1},
            {"turns": [{"assistant": answer}, {"failure": {"code": "brain_timeout"}}]},
        ]
        client.workspace_status.side_effect = [
            {"sessions": [{"id": "s_demo", "lifecycle": "closed", "history_turns": 2}]},
            {"sessions": []},
        ]
        with mock.patch.object(tui, "_client", return_value=client), \
                mock.patch.object(tui, "task_queue_summary", return_value={"pending": 0, "finished": 0}), \
                mock.patch.object(tui, "show_copy_status") as copy, \
                mock.patch("builtins.input", side_effect=["k", "q"]), \
                mock.patch("sys.stdout", io.StringIO()):
            self.assertEqual(tui.run(Path("/unused.sock")), 0)
        copy.assert_called_once_with(answer)
        client.call.assert_any_call("session.history", session_id="s_demo")

    def test_pi_editor_pastes_one_multiline_question_until_enter(self):
        import fcntl
        import pty
        import select
        import struct
        import termios
        from fluxibri import terminal

        if not terminal._helper("compose"):
            self.skipTest("the Pi editor requires Node and Pi")
        master, slave = pty.openpty()
        fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack("HHHH", 24, 90, 0, 0))
        with tempfile.TemporaryDirectory() as directory:
            result = Path(directory) / "input"
            command = [*terminal._helper("compose"), "Fluxibri test input", str(result)]
            process = subprocess.Popen(command, stdin=slave, stdout=slave, stderr=slave,
                                       env=dict(os.environ, TERM="xterm-256color"))
            self.addCleanup(os.close, master)
            os.close(slave)
            try:
                rendered = b""
                deadline = time.monotonic() + 6
                while b"Fluxibri test input" not in rendered and time.monotonic() < deadline:
                    if select.select([master], [], [], max(0, deadline - time.monotonic()))[0]:
                        try:
                            chunk = os.read(master, 8192)
                        except OSError:
                            break
                        if not chunk:
                            break
                        rendered += chunk
                self.assertIn(b"Fluxibri test input", rendered, rendered[-500:])
                self.assertNotIn(("─" * 24).encode(), rendered)
                paste = "Erste Zeile\n\n" + "    Größe nachmessen\n" * 24 + "Ende"
                os.write(master, ("\033[200~" + paste + "\033[201~").encode())
                with self.assertRaises(subprocess.TimeoutExpired):
                    process.wait(timeout=0.15)
                self.assertFalse(result.exists())
                os.write(master, b"\r")
                end = time.monotonic() + 6
                while process.poll() is None and time.monotonic() < end:
                    if select.select([master], [], [], 0.1)[0]:
                        try:
                            if not os.read(master, 8192):
                                break
                        except OSError:
                            break
                self.assertEqual(process.wait(timeout=1), 0)
                self.assertEqual(result.read_text(encoding="utf-8"), paste)
            finally:
                if process.poll() is None:
                    process.kill()
                    process.wait(timeout=5)

    def test_tasks_menu_creates_task_and_reads_finished_result(self):
        from fluxibri import tui
        with tempfile.TemporaryDirectory() as tmp:
            tdir = Path(tmp) / "tasks"
            (tdir / "results").mkdir(parents=True)
            (tdir / "done").mkdir(parents=True)
            (tdir / "done" / "001.json").write_text(
                json.dumps({"prompt": "Wochenplan erstellen"}), encoding="utf-8")
            (tdir / "results" / "001.json").write_text(
                json.dumps({"answer": "Montag Pasta, Dienstag Suppe.", "seconds": 4.2}),
                encoding="utf-8")
            inputs = iter(("n", "Einkaufsliste schreiben", "1", "k", "2", ""))
            output = io.StringIO()
            with mock.patch("builtins.input", side_effect=lambda _prompt="": next(inputs)), \
                    mock.patch.object(tui, "show_copy_status") as copy, \
                    mock.patch("sys.stdout", output):
                self.assertEqual(tui._tasks_menu(tdir), 0)
            self.assertTrue((tdir / "002.json").is_file())
            created = json.loads((tdir / "002.json").read_text(encoding="utf-8"))
            self.assertEqual(created["prompt"], "Einkaufsliste schreiben")
            rendered = output.getvalue()
            self.assertIn("Task 002 added to the queue", rendered)
            self.assertIn("Scheduler stopped", rendered)
            self.assertIn("Montag Pasta, Dienstag Suppe.", rendered)
            result_view, pending_view = rendered.split("Montag Pasta, Dienstag Suppe.", 1)[1].split("Task 002", 1)
            self.assertNotIn("Scheduler stopped", result_view)
            self.assertNotIn("Copy result", pending_view)
            copy.assert_called_once_with("Montag Pasta, Dienstag Suppe.")


class WorkerPathTest(unittest.TestCase):
    def test_apple_workers_resolve_the_repository_after_the_move(self):
        import importlib.util
        root = Path(__file__).resolve().parents[1]
        for name in ("server.py",):
            path = root / "workers" / "apple-text" / name
            spec = importlib.util.spec_from_file_location("worker_" + name[:-3], path)
            module = importlib.util.module_from_spec(spec)
            spec.loader.exec_module(module)
            self.assertEqual(module.REPO, root)
            self.assertEqual(module.MODELS, root / "models")


class LocalInstallProfileTest(unittest.TestCase):
    def test_managed_services_share_the_queue_and_memory(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            plist = root / "scheduler.plist"
            session_plist = root / "sessiond.plist"
            queue = root / "queue"
            memory = root / "memory"
            with mock.patch.multiple(setup, SCHEDULER_PLIST=plist,
                                     SCHEDULER_LOG=root / "scheduler.log",
                                     SESSIOND_PLIST=session_plist, SESSIOND_CONFIG=root / "config.json",
                                     SESSIOND_LOG=root / "sessiond.log"), \
                    mock.patch.dict(os.environ, {"FLUXIBRI_TASKS_DIR": str(queue), "FLUXIBRI_MEMORY": str(memory)}), \
                    mock.patch.object(setup, "run") as run:
                args = mock.Mock(dry_run=False)
                self.assertEqual(setup.install_scheduler(args, start=False), 0)
                self.assertEqual(setup.install_session_service(args, start=False), 0)
            record = plistlib.loads(plist.read_bytes())
            self.assertEqual(record["ProgramArguments"][1:3], ["-m", "harness.scheduler"])
            env = plistlib.loads(session_plist.read_bytes())["EnvironmentVariables"]
            self.assertEqual(env["FLUXIBRI_TASKS_DIR"], str(queue.resolve()))
            self.assertEqual(env["FLUXIBRI_MEMORY"], str(memory.resolve()))
            self.assertIn(env["FLUXIBRI_TASKS_DIR"], record["ProgramArguments"])
            self.assertIn(env["FLUXIBRI_MEMORY"], record["ProgramArguments"])
            run.assert_not_called()

    def test_vision_agent_downloads_only_with_approval(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            plist = root / "vision.plist"
            args = mock.Mock(dry_run=False, no_start=True)
            with mock.patch.multiple(setup, PLIST_DIR=root, VISION_PLIST=plist,
                                     VISION_LOG=root / "vision.log"), \
                    mock.patch.object(setup, "vision_ready", return_value=True):
                for allow_download, offline in ((False, "1"), (True, "0")):
                    with self.subTest(allow_download=allow_download):
                        self.assertEqual(setup.install_vision(
                            args, "example/local-model", allow_download), 0)
                        generated = plistlib.loads(plist.read_bytes())
                        self.assertEqual(generated["EnvironmentVariables"]["HF_HUB_OFFLINE"],
                                         offline)
                        self.assertIn("example/local-model", generated["ProgramArguments"])
                with mock.patch.dict(os.environ, {"PREFILL_STEP_SIZE": "768"}):
                    self.assertEqual(setup.install_vision(args, "example/local-model"), 0)
                self.assertEqual(setup.install_vision(args, "example/local-model"), 0)
                self.assertEqual(plistlib.loads(plist.read_bytes())["EnvironmentVariables"]
                                 ["PREFILL_STEP_SIZE"], "768")

    def test_workstation_launch_agents_parse_with_strict_plist_readers(self):
        templates = ROOT / "deploy" / "hosts" / "workstation"
        workdir = "/tmp/local & <scratch> -- bench"
        for template in sorted(templates.glob("*.plist.template")):
            with self.subTest(template=template.name):
                rendered = setup.plist_text(template, {"@WORKDIR@": workdir})
                record = plistlib.loads(rendered.encode("utf-8"))
                self.assertIn("ProgramArguments", record)
                if "@WORKDIR@" in template.read_text(encoding="utf-8"):
                    self.assertEqual(record["WorkingDirectory"], workdir)

    def test_legacy_bonsai_installer_entry_is_retired(self):
        source = (Path(__file__).resolve().parents[1] / "scripts" / "setup.py").read_text()
        self.assertNotIn("bonsai-serve", source)
        self.assertNotIn("workers/apple-text", source)
        self.assertNotIn('add_argument("--install",', source)
        self.assertFalse(hasattr(setup, "install"))
        self.assertFalse(hasattr(setup, "LABEL"))
        self.assertIn("--install-gate", source)
        # The retained worker remains importable for manual compatibility.
        self.assertTrue((ROOT / "workers" / "apple-text" / "server.py").is_file())

    def test_voice_lives_in_this_checkout(self):
        voice = fluxibri.REPO / "voice"
        self.assertTrue((voice / "fluxibri_voice.py").is_file())
        self.assertFalse((voice / "talk.sh").exists())

    def test_local_profile_has_no_reference_lan(self):
        path = Path(__file__).resolve().parents[1] / "deploy/hosts/workstation/powergate.local.env.example"
        values = config.read_env_file(str(path))
        self.assertNotRegex(values["CHANNELS_JSON"],
                            r"(?:192\.168\.|10\.\d+\.|172\.(?:1[6-9]|2\d|3[01])\.)")
        self.assertNotIn("100.", values["CHANNELS_JSON"])
        settings = config.load(dict(values, POWERGATE_MODE="off"))
        self.assertEqual(set(settings.channels), {"text"})

    def test_operator_channel_example_uses_placeholders_not_private_addresses(self):
        path = ROOT / "deploy/hosts/workstation/powergate.env.example"
        text = path.read_text()
        self.assertNotRegex(text, r"(?:192\.168\.|10\.\d+\.|172\.(?:1[6-9]|2\d|3[01])\.)")
        values = config.read_env_file(str(path))
        settings = config.load(dict(values, POWERGATE_MODE="off"))
        self.assertEqual(settings.default_channel().name, "mac-text")
        self.assertIn("mac-code", settings.channels)
        self.assertIn("gpu-text", settings.channels)
        self.assertIn("jetson-text", settings.channels)
        self.assertIn("t14s-npu", settings.channels)
        self.assertIn("t14s-3d", settings.channels)
        self.assertIn("pi-vision", settings.channels)
        self.assertEqual(settings.channels["pi-voice"].io_host_group, "pi")
        self.assertEqual(settings.channels["pi-voice"].physical_group, "local")
        self.assertIn("pi-worker-cpu", settings.channels)
        self.assertIn("code", settings.model_aliases)
        self.assertEqual(settings.policy.large_max_tokens, 4096)
        self.assertNotIn("pi", settings.channels)

    def test_microtier_direct_worker_path_is_retired(self):
        root = ROOT
        self.assertFalse((root / "workers" / "asm-relay").exists())
        self.assertFalse((root / "workers" / "apple-text" / "ask_local.py").exists())
        for path in (root / "docs" / "models.md",
                     root / "docs" / "harness-acp-bridge.md",
                     root / "workers" / "README.md"):
            text = path.read_text()
            self.assertNotIn("asm-relay", text)
            self.assertNotIn("Micro tier", text)

    @unittest.skipUnless(HAS_GIT_CHECKOUT, "this check requires a Git checkout")
    def test_gitignore_covers_private_artifacts_but_not_project_json(self):
        paths = {
            ".env.local": True,
            "deploy/hosts/workstation/powergate.env.local": True,
            "deploy/hosts/workstation/powergate.env.example": False,
            "voice/voice-server.jsonl.1": True,
            "tasks/memory/facts.jsonl": True,
            ".run/voice_reply.wav": True,
            "deploy/placement.example.json": False,
            "tasks/examples/digest.json.example": False,
        }
        for path, ignored in paths.items():
            result = subprocess.run(
                ["git", "check-ignore", "-q", "--no-index", path], cwd=ROOT)
            self.assertEqual(result.returncode == 0, ignored, path)

    def test_public_examples_and_docs_have_no_personal_or_lan_identifiers(self):
        files = [
            ROOT / "deploy/hosts/workstation/powergate.env.example",
            ROOT / "deploy/hosts/workstation/powergate.local.env.example",
            ROOT / "deploy/hosts/jetson/powergate.env.example",
            ROOT / "deploy/hosts/pi5/README.md",
            ROOT / "deploy/placement.example.json",
        ]
        text = "\n".join(path.read_text() for path in files)
        self.assertNotRegex(text, r"(?:192\.168\.|10\.\d+\.|172\.(?:1[6-9]|2\d|3[01])\.)")
        self.assertNotIn("matthias" + ".fluxibri", text.casefold())
        self.assertNotRegex(text, r"/home/[A-Za-z0-9._-]+")
        self.assertNotRegex(text, r"\b[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\b")

    @unittest.skipUnless(HAS_GIT_CHECKOUT, "this check requires a Git checkout")
    def test_tracked_tree_has_no_forbidden_private_artifact_names(self):
        from subprocess import check_output
        tracked = check_output(["git", "ls-files"], cwd=ROOT, text=True)
        forbidden = re.compile(
            r"(?:^|/)(?:[^/]*\.env(?:\.local)?|[^/]*\.log(?:\.\d+)?|"
            r"[^/]*\.jsonl(?:\.\d+)?|[^/]*\.(?:gguf|safetensors|wav|mp3|m4a|flac))$",
            re.IGNORECASE | re.MULTILINE)
        self.assertNotRegex(tracked, forbidden)
        self.assertNotIn("deploy/hosts/workstation/powergate.env.local", tracked)

    def test_gate_env_is_created_private_and_existing_content_is_preserved(self):
        sys.path.insert(0, str(ROOT / "scripts"))
        import setup
        with tempfile.TemporaryDirectory() as tmp:
            home = Path(tmp)
            env = home / ".fluxibri" / "powergate.env"
            env_dir = env.parent
            with mock.patch.multiple(setup, GATE_ENV=env, GATE_ENV_DIR=env_dir,
                                    REPO=ROOT, PLANT_PORT_DEFAULT=9123):
                self.assertTrue(setup.gate_env_ready())
                self.assertEqual(env.stat().st_mode & 0o777, 0o600)
                self.assertIn('CHANNELS_JSON={"text":', env.read_text())
                original = env.read_text()
                env.chmod(0o644)
                self.assertTrue(setup.gate_env_ready())
                self.assertEqual(env.stat().st_mode & 0o777, 0o600)
                self.assertEqual(env.read_text(), original)

    def test_install_uses_local_profile(self):
        source = (Path(__file__).resolve().parents[1] / "scripts/setup.py").read_text()
        self.assertIn('powergate.local.env.example', source)
        self.assertNotIn('example = REPO / "deploy/hosts/workstation/powergate.env.example"',
                         source)

    def test_path_is_updated_once_when_needed(self):
        sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "scripts"))
        import setup
        with tempfile.TemporaryDirectory() as tmp:
            home = Path(tmp)
            old = os.environ.get("PATH", "")
            os.environ["PATH"] = "/usr/bin"
            try:
                with mock.patch.object(setup, "BIN_DIR", home / ".local/bin"), \
                     mock.patch.object(setup.Path, "home", return_value=home):
                    self.assertTrue(setup.ensure_command_path())
                    self.assertFalse(setup.ensure_command_path())
            finally:
                os.environ["PATH"] = old
            text = (home / ".zshrc").read_text()
            self.assertEqual(text.count(setup.PATH_MARKER), 1)

    def test_app_bundle_has_no_web_or_cloud_dependency(self):
        root = Path(__file__).resolve().parents[1]
        rust = (root / "app/src/main.rs").read_text()
        plist = (root / "app/Info.plist").read_text()
        self.assertIn("NSStatusBar", rust)
        self.assertNotIn("WKWebView", rust)
        self.assertNotIn("https://", rust)
        self.assertNotIn("http://192.", rust)
        self.assertNotIn("http://100.", rust)
        self.assertIn("LSUIElement", plist)

    def test_bootstrap_reenables_a_disabled_service(self):
        source = (Path(__file__).resolve().parents[1] / "scripts/setup.py").read_text()
        self.assertIn('["launchctl", "enable", "gui/%d/%s" % (uid, label)]',
                      source)
        # A kickstart alone would keep the previously loaded program args.
        self.assertIn('["launchctl", "bootout", "gui/%d/%s" % (uid, label)]',
                      source)
        self.assertIn('["launchctl", "bootstrap", "gui/%d" % uid,',
                      source)

    def test_bootstrap_waits_for_explicit_model_readiness(self):
        response = mock.MagicMock()
        response.__enter__.return_value.read.side_effect = [
            b'{"model_ready":false}', b'{"model_ready":true}',
        ]
        with mock.patch.object(setup, "loaded", return_value=False), \
                mock.patch.object(setup, "run", return_value=mock.Mock(returncode=0)), \
                mock.patch.object(setup.urllib.request, "urlopen", return_value=response) as probe, \
                mock.patch.object(setup.time, "sleep"):
            result = setup.bootstrap_label("test", "http://localhost/health", Path("test.log"),
                                           readiness_key="model_ready")
        self.assertEqual(result, 0)
        self.assertEqual(probe.call_count, 2)

    def test_slow_launch_agent_unload_has_time_to_finish(self):
        with mock.patch.object(setup, "loaded", side_effect=[True, False]), \
                mock.patch.object(setup.time, "monotonic", side_effect=[0, 6]), \
                mock.patch.object(setup.time, "sleep"):
            self.assertTrue(setup.wait_for_unload("test", wait_s=10))

    def test_demo_installer_preserves_start_conditions_and_rejects_bad_overrides(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            plist = root / "plant.plist"
            plist.write_bytes(plistlib.dumps({"ProgramArguments": [
                "plant_sim.py", "--start-hour", "18", "--start-soc", "45", "--bind", "127.0.0.1",
            ]}))
            args = mock.Mock(dry_run=True)
            with mock.patch.multiple(setup, PLANT_PLIST=plist,
                                     SCHEDULER_PLIST=root / "scheduler.plist",
                                     SESSIOND_CONFIG=root / "config.json",
                                     GATE_ENV=root / "gate.env"), \
                    mock.patch.object(setup, "install_session_service", return_value=0), \
                    mock.patch.object(setup, "install_launcher", return_value=0), \
                    mock.patch.object(setup, "render_plist_generic") as render, \
                    mock.patch.dict(os.environ, {}, clear=True):
                self.assertEqual(setup.install_gate(args), 0)
                plant_fields = render.call_args.args[2]
                self.assertEqual((plant_fields["@START_HOUR@"], plant_fields["@START_SOC@"]), ("18", "45"))
                self.assertEqual(plant_fields["@BIND@"], "127.0.0.1")
                os.environ["FLUXIBRI_PLANT_BIND"] = "0.0.0.0"
                self.assertEqual(setup.install_gate(args), 0)
                self.assertEqual(render.call_args.args[2]["@BIND@"], "0.0.0.0")
                render.reset_mock()
                os.environ["FLUXIBRI_PLANT_START_SOC"] = "101"
                self.assertEqual(setup.install_gate(args), 1)
                render.assert_not_called()
                os.environ.clear()
                with mock.patch.object(setup, "PLANT_PLIST", root / "new-plant.plist"):
                    self.assertEqual(setup.demo_start_values()["@BIND@"], "127.0.0.1")

    def test_core_install_uses_configured_listener_without_starting_optional_workers(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            gate_env = root / "powergate.env"
            gate_env.write_text('export POWERGATE_PORT="19091"\n'
                                'POWERGATE_BIND=127.0.0.1\n'
                                'ENERGY_ENDPOINT=http://localhost:19123/energy\n')
            args = mock.Mock(core=True, dry_run=False, no_start=False, prepare_model=False)
            with mock.patch.multiple(setup, GATE_ENV=gate_env,
                                     SCHEDULER_PLIST=root / "scheduler.plist",
                                     SESSIOND_CONFIG=root / "config.json"), \
                    mock.patch.object(setup, "install_session_service", return_value=0) as sessions, \
                    mock.patch.object(setup, "install_launcher", return_value=0), \
                    mock.patch.object(setup, "install_vision") as vision, \
                    mock.patch.object(setup, "bootstrap_label", return_value=0) as bootstrap, \
                    mock.patch.object(setup, "build_gate_binary", return_value=0) as build, \
                    mock.patch.object(setup, "GATE_BINARY", root / "fluxibri-gate"), \
                    mock.patch.object(setup, "render_plist_generic") as render, \
                    mock.patch.dict(os.environ, {"POWERGATE_PORT": "28091"}, clear=True):
                (root / "fluxibri-gate").write_text("binary", encoding="utf-8")
                self.assertEqual(setup.install_gate(args), 0)
            render.assert_called_once()
            fields = render.call_args.args[2]
            self.assertEqual(fields["@GATE_BIN@"], str(root / "fluxibri-gate"))
            self.assertEqual(fields["@ENV@"], str(gate_env))
            build.assert_called_once()
            bootstrap.assert_called_once_with(setup.GATE_LABEL, "http://127.0.0.1:19091/power", setup.GATE_LOG)
            vision.assert_not_called()
            sessions.assert_called_once_with(args, start=True, gate_url="http://127.0.0.1:19091")

    def test_gate_install_rejects_bad_operator_values_before_editing_services(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            gate_env = root / "powergate.env"
            gate_env.write_text("POWERGATE_PORT=free\nENERGY_ENDPOINT=http://localhost:9123/energy\n")
            with mock.patch.multiple(setup, GATE_ENV=gate_env, SESSIOND_CONFIG=root / "config.json"), \
                    mock.patch.object(setup, "render_plist_generic") as render, \
                    mock.patch.object(setup, "bootstrap_label") as bootstrap, \
                    mock.patch("sys.stderr", new_callable=io.StringIO) as output:
                self.assertEqual(setup.install_gate(mock.Mock(dry_run=False)), 1)
                self.assertIn("POWERGATE_PORT must be a number", output.getvalue())
            render.assert_not_called()
            bootstrap.assert_not_called()

    def test_development_energy_is_generous_and_restorable(self):
        sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "scripts"))
        import setup
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            env = root / "powergate.env"
            original = ('# household\nexport POWERGATE_PORT="19091"\nexport POWERGATE_MODE="on"\n'
                        'POLICY_JSON={"voice_max_minutes": 10, "reserve_w": 100}\n'
                        "ENERGY_ENDPOINT=http://127.0.0.1:9123/energy\n")
            env.write_text(original)
            marker = root / "development-mode.json"
            backup = root / "powergate.env.before-development"
            with mock.patch.multiple(
                    setup,
                    GATE_ENV=env,
                    DEV_MODE_MARKER=marker,
                    DEV_ENV_BACKUP=backup), \
                    mock.patch.object(setup, "loaded", return_value=True), \
                    mock.patch.object(setup, "bootstrap_label", return_value=0) as bootstrap:
                self.assertEqual(setup.set_development_mode(True), 0)
                enabled = env.read_text()
                self.assertIn("POWERGATE_MODE=off", enabled)
                self.assertIn('"voice_max_minutes":120', enabled)
                self.assertIn('"voice_min_surplus_w":0', enabled)
                self.assertIn("ENERGY_ENDPOINT=http://127.0.0.1:9123/energy", enabled)
                self.assertEqual(backup.read_text(), original)
                # Operator edits made during development are not rolled back.
                env.write_text(enabled + "NEW_SETTING=kept\n")
                self.assertEqual(setup.set_development_mode(False), 0)
                restored = env.read_text()
                self.assertIn("POWERGATE_MODE=on", restored)
                self.assertIn('"voice_max_minutes":10', restored)
                self.assertIn("NEW_SETTING=kept", restored)
                self.assertFalse(marker.exists())
                self.assertEqual(bootstrap.call_args_list, [
                    mock.call(setup.GATE_LABEL, "http://127.0.0.1:19091/power", setup.GATE_LOG),
                    mock.call(setup.GATE_LABEL, "http://127.0.0.1:19091/power", setup.GATE_LOG),
                ])

    def test_optional_app_build_failure_leaves_the_cli_installed(self):
        with tempfile.TemporaryDirectory() as directory:
            bin_dir = Path(directory) / "bin"
            link = bin_dir / "fluxibri"
            with mock.patch.multiple(setup, BIN_DIR=bin_dir, BIN_LINK=link), \
                    mock.patch.object(setup, "ensure_command_path"), \
                    mock.patch.object(setup.shutil, "which", return_value="tool"), \
                    mock.patch.object(setup.subprocess, "call", return_value=1) as build:
                self.assertEqual(setup.install_launcher(start=False), 0)
                self.assertEqual(link.resolve(), ROOT / "bin" / "fluxibri.py")
                self.assertIn("--no-start", build.call_args.args[0])

    def test_dev_off_preserves_backup_and_marker_when_gate_env_write_fails(self):
        sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "scripts"))
        import setup
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            env = root / "powergate.env"
            env.write_text(
                'POWERGATE_PORT="19091"\nPOWERGATE_MODE="off"\n'
                'POLICY_JSON={"voice_max_minutes":120}\n'
                "ENERGY_ENDPOINT=http://127.0.0.1:9123/energy\n",
                encoding="utf-8",
            )
            marker = root / "development-mode.json"
            backup = root / "powergate.env.before-development"
            marker.write_text(json.dumps({"POWERGATE_MODE": "on", "POLICY_JSON": {}}), encoding="utf-8")
            backup.write_text("POWERGATE_MODE=on\n", encoding="utf-8")
            with mock.patch.multiple(
                    setup, GATE_ENV=env, DEV_MODE_MARKER=marker, DEV_ENV_BACKUP=backup), \
                    mock.patch.object(setup, "_atomic_write_private", side_effect=OSError("disk full")):
                with self.assertRaises(OSError):
                    setup.set_development_mode(False)
            self.assertTrue(marker.exists())
            self.assertTrue(backup.exists())

    def test_doctor_check_memory_ignores_invalid_json_and_null_ts(self):
        from scripts import doctor
        with tempfile.TemporaryDirectory() as tmp:
            journal = Path(tmp) / "journal.jsonl"
            journal.write_text(
                "not-json\n"
                '{"ts": null, "answer": "ok"}\n'
                '{"ts": 1700000000, "answer": "good"}\n',
                encoding="utf-8",
            )
            report = doctor.Report()
            doctor.check_memory(tmp, report)
            self.assertEqual(len(report.rows), 1)
            self.assertIn("2 episodes", report.rows[0][2])

    def test_browser_cli_returns_nonzero_for_english_tool_error(self):
        with mock.patch("fluxibri.tools.FluxibriToolbox.run_tool",
                        return_value="tool-error: blocked"):
            with mock.patch("sys.stdout", io.StringIO()):
                self.assertEqual(fluxibri.browser(["https://example.com"]), 1)


if __name__ == "__main__":
    unittest.main()
