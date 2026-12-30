"""Focused unit tests for Fluxibri's Studio Glossy TUI header card and interactive submenus."""

from __future__ import annotations

import contextlib
import io
import json
import os
from pathlib import Path
import re
import tempfile
import unittest
from unittest import mock

from fluxibri import tui
from fluxibri.api import ApiError
from fluxibri.tasks import TaskActiveError, create_task
from fluxibri.ui_strings import t

ANSI_RE = re.compile(r"\033\[[0-9;]*m")


def _sample_status(
    *,
    pv_w: float = 1800.0,
    load_w: float = 380.0,
    surplus_w: float = 1420.0,
    soc: float | None = 85.0,
    allowed: bool = True,
    tier: str = "large",
    voice_ok: bool = True,
    dev_mode: bool = False,
) -> dict:
    return {
        "power": {
            "reachable": True,
            "mode": "off" if dev_mode else "on",
            "source": "live",
            "signals": {"pv_w": pv_w, "load_w": load_w, "battery_soc": soc},
            "decision": {
                "allowed": allowed,
                "tier": tier,
                "surplus_w": surplus_w,
                "reason": "high solar surplus" if allowed else "not enough surplus",
                "retry_after_s": 0 if allowed else 180,
            },
            "voice": {
                "allowed": voice_ok,
                "busy": False,
                "seconds": 900 if voice_ok else 0,
                "reason": "ok" if voice_ok else "insufficient surplus",
            },
        },
        "system": {
            "cluster": {
                "ok": True,
                "totals": {"online": 4, "devices": 5, "inflight": 1, "waiting": 0},
            }
        },
        "sessions": [],
    }


def _sample_inventory() -> dict:
    return {
        "gate_reachable": True,
        "gate_mode": "on",
        "power_source": "live",
        "busy": False,
        "busy_reason": "",
        "tiers": {"small": "t14s-npu:qwen-small", "large": "gpu-text:qwen-32b", "vision": "", "voice": ""},
        "client_prefs": {"runtime_model": "fleet", "dossier_swarm_model": "swarm"},
        "channels": [
            {
                "name": "gpu-text",
                "capability": "text",
                "models": ["qwen-32b", "gemma-27b"],
                "on_demand": False,
                "backend_running": True,
                "inflight": 1,
                "circuit_open": False,
            },
            {
                "name": "mac-text",
                "capability": "text",
                "models": ["gemma4"],
                "on_demand": True,
                "backend_running": False,
                "inflight": 0,
                "circuit_open": False,
            },
            {
                "name": "t14s-npu",
                "capability": "text",
                "models": ["qwen-small"],
                "on_demand": False,
                "backend_running": True,
                "inflight": 0,
                "circuit_open": True,
            },
        ],
        "aliases": {
            "fleet": [
                {"model": "gpu-text:qwen-32b", "quality_rank": 0},
                {"model": "mac-text:gemma4", "quality_rank": 1},
            ],
            "swarm": [
                {"model": "gpu-text:qwen-32b", "quality_rank": 0},
                {"model": "t14s-npu:qwen-small", "quality_rank": 1},
            ],
        },
    }


class HeaderCardAndMenuTest(unittest.TestCase):
    def test_header_card_renders_solar_bar_devices_and_active_chat_across_widths(self):
        status = _sample_status()
        for width in (28, 44, 62, 76):
            for color in (False, True):
                with self.subTest(width=width, color=color):
                    with mock.patch.dict(os.environ, {"COLUMNS": str(width)}), \
                            mock.patch.object(tui, "_use_color", return_value=color):
                        card = tui._render_banner(
                            status,
                            conversation="s_123456789abc",
                            conversation_label="Solar dinner plan",
                        )
                    plain = ANSI_RE.sub("", card)
                    if color:
                        self.assertIn("\033[", card)
                    else:
                        self.assertNotIn("\033[", card)
                    for line in plain.splitlines():
                        self.assertLessEqual(tui._cells(line), width, line)
                    self.assertIn("╭─ ☀ Fluxibri", plain)
                    self.assertIn("╰", plain)
                    self.assertIn("╯", plain)
                    self.assertIn("█", plain)
                    self.assertIn("░", plain)
                    self.assertIn("1800 W", plain)
                    self.assertIn("+1420 W", plain)
                    joined_inner = " ".join(
                        line.strip("│ ").strip() for line in plain.splitlines()[2:-1]
                    )
                    self.assertIn("Burst ready", joined_inner)
                    self.assertIn("4/5 devices ready", joined_inner)
                    self.assertIn("Active chat", joined_inner)

    def test_header_card_honors_no_color_and_dev_mode(self):
        status = _sample_status(dev_mode=True)
        with mock.patch.dict(os.environ, {"NO_COLOR": "1", "COLUMNS": "72"}):
            card = tui._render_banner(status)
        self.assertNotIn("\033[", card)
        self.assertIn("Development mode", card)

    def test_menu_shows_two_zones_and_discoverable_prompt(self):
        status = _sample_status()
        chats = [{"id": "s_123456789abc", "title": "Solar overview", "history_turns": 2}]
        with mock.patch.dict(os.environ, {"NO_COLOR": "1", "COLUMNS": "76"}):
            menu = tui._render_menu(status, {"pending": 1, "finished": 2}, chats, "Fluxibri Voice", "", True)
        self.assertIn("[1] Voice · Enter", menu)
        self.assertIn("[2] Ask", menu)
        self.assertIn("[c] Conversations", menu)
        self.assertIn("[4] Tasks", menu)
        self.assertIn("[3] Energy", menu)
        self.assertIn("[f] Fleet", menu)
        self.assertIn("[o] Models", menu)
        self.assertIn("[?] Help", menu)
        self.assertIn("[q] Quit", menu)
        self.assertIn("Ask directly, or choose [1-4, c, o, f, ?]: ", t("tui.menu.prompt"))


class ConversationsSubmenuTest(unittest.TestCase):
    def _sessions(self):
        return [
            {
                "id": "s_aaaaaaaaaaaa",
                "kind": "text",
                "lifecycle": "closed",
                "title": "Solar surplus dashboard",
                "history_turns": 2,
                "updated_at": 1735540000.0,
            },
            {
                "id": "s_bbbbbbbbbbbb",
                "kind": "voice",
                "lifecycle": "closed",
                "title": "Grocery list ideas",
                "history_turns": 1,
                "updated_at": 1735530000.0,
            },
        ]

    def test_search_filter_and_openui_view_and_raw_copy(self):
        raw_answer = (
            "Solar status:\n\n"
            "```openui\n"
            'Badge("Burst Ready", "ok")\n'
            "```"
        )
        client = mock.Mock()
        client.call.return_value = {
            "turns": [{"turn_id": "t1", "user": "Solar?", "assistant": raw_answer}],
            "notes": [],
        }
        copied = []
        out = io.StringIO()
        # Filter to /solar, view #1 (OpenUI rendered), press k to copy raw text, then Enter to exit.
        with mock.patch("builtins.input", side_effect=["/solar", "1", "k", ""]), \
                mock.patch.dict(os.environ, {"NO_COLOR": "1", "COLUMNS": "72"}), \
                mock.patch.object(tui, "show_copy_status", side_effect=copied.append), \
                contextlib.redirect_stdout(out):
            self.assertEqual(tui._conversations_menu(client, self._sessions()), 0)
        rendered = out.getvalue()
        self.assertIn("Filter: solar", rendered)
        self.assertIn("Solar surplus dashboard", rendered)
        self.assertNotIn("Grocery list ideas", rendered.split("Filter: solar", 1)[1])
        self.assertIn("[ Burst Ready ]", rendered)
        self.assertNotIn("```openui", rendered)
        # Clipboard copy preserves the original Markdown + OpenUI block verbatim.
        self.assertEqual(copied, [raw_answer])

    def test_delete_requires_confirmation_and_clears_active_context(self):
        client = mock.Mock()
        client.call.return_value = {"ok": True, "deleted": True, "session_id": "s_aaaaaaaaaaaa"}
        cleared = []
        out = io.StringIO()
        # First decline deletion ("n"), then confirm ("y"), then exit.
        with mock.patch("builtins.input", side_effect=["x 1", "n", "x 1", "y", ""]), \
                mock.patch.dict(os.environ, {"NO_COLOR": "1", "COLUMNS": "72"}), \
                contextlib.redirect_stdout(out):
            self.assertEqual(
                tui._conversations_menu(
                    client,
                    self._sessions(),
                    on_context=cleared.append,
                    active_conversation="s_aaaaaaaaaaaa",
                ),
                0,
            )
        client.call.assert_called_once_with("conversations.delete", session_id="s_aaaaaaaaaaaa")
        self.assertEqual(cleared, [""])
        self.assertIn("Deleted conversation", out.getvalue())

    def test_delete_active_session_refusal_is_reported_and_kept(self):
        client = mock.Mock()
        client.call.side_effect = ApiError("session_active", "Cannot delete an active voice or Ask session.")
        out = io.StringIO()
        with mock.patch("builtins.input", side_effect=["x 1", "y", ""]), \
                mock.patch.dict(os.environ, {"NO_COLOR": "1", "COLUMNS": "72"}), \
                contextlib.redirect_stdout(out):
            self.assertEqual(tui._conversations_menu(client, self._sessions()), 0)
        rendered = out.getvalue()
        self.assertIn("Cannot delete an active voice or Ask session.", " ".join(rendered.split()))
        # Still listed after refused delete.
        after_refusal = rendered.split("Cannot delete an active", 1)[1]
        self.assertIn("Solar surplus dashboard", after_refusal)

    def test_resume_from_conversations_submenu_calls_continue_chat(self):
        client = mock.Mock()
        selected_ctx = []
        with mock.patch("builtins.input", side_effect=["r 2"]), \
                mock.patch.object(tui, "_continue_chat", return_value=0) as cont, \
                contextlib.redirect_stdout(io.StringIO()):
            self.assertEqual(
                tui._conversations_menu(client, self._sessions(), on_context=selected_ctx.append),
                0,
            )
        self.assertEqual(selected_ctx, ["s_bbbbbbbbbbbb"])
        cont.assert_called_once()
        self.assertEqual(cont.call_args.args[1]["id"], "s_bbbbbbbbbbbb")


class TasksMenuEnhancementsTest(unittest.TestCase):
    def _seed_tasks(self, tasks_dir: Path) -> None:
        create_task("Waiting solar summary", tasks_dir=tasks_dir)
        (tasks_dir / "done").mkdir(exist_ok=True)
        (tasks_dir / "results").mkdir(exist_ok=True)
        (tasks_dir / "done" / "002.json").write_text(
            json.dumps({"prompt": "Finished grocery plan"}), encoding="utf-8"
        )
        (tasks_dir / "results" / "002.json").write_text(
            json.dumps({"answer": "Done list.", "seconds": 1.5}), encoding="utf-8"
        )

    def test_status_filter_cycles_all_waiting_done(self):
        with tempfile.TemporaryDirectory() as tmp:
            tasks_dir = Path(tmp)
            self._seed_tasks(tasks_dir)
            out = io.StringIO()
            with mock.patch("builtins.input", side_effect=["f", "f", "f", ""]), \
                    mock.patch.dict(os.environ, {"NO_COLOR": "1", "COLUMNS": "72"}), \
                    contextlib.redirect_stdout(out):
                self.assertEqual(tui._tasks_menu(tasks_dir), 0)
            rendered = out.getvalue()
            self.assertIn("Tasks · waiting", rendered)
            self.assertIn("Tasks · done", rendered)
            waiting_section = rendered.split("Tasks · waiting", 1)[1].split("Tasks · done", 1)[0]
            self.assertIn("Waiting solar summary", waiting_section)
            self.assertNotIn("Finished grocery plan", waiting_section)
            done_section = rendered.split("Tasks · done", 1)[1].split("Tasks\n", 1)[0]
            self.assertIn("Finished grocery plan", done_section)
            self.assertNotIn("Waiting solar summary", done_section)

    def test_delete_uses_rpc_when_client_present_and_local_fallback_otherwise(self):
        with tempfile.TemporaryDirectory() as tmp:
            tasks_dir = Path(tmp)
            self._seed_tasks(tasks_dir)
            # 1) RPC path via ControlClient (declined once, then confirmed)
            client = mock.Mock()
            client.call.return_value = {"ok": True, "deleted": True, "id": "001", "removed": ["pending"]}
            out = io.StringIO()
            with mock.patch("builtins.input", side_effect=["x 001", "n", "x 001", "y", ""]), \
                    contextlib.redirect_stdout(out):
                self.assertEqual(tui._tasks_menu(tasks_dir, client=client), 0)
            client.call.assert_called_once_with("tasks.delete", id="001")
            self.assertIn("Removed task 001", out.getvalue())

            # 2) Local fallback path when client is None actually removes disk file
            out_local = io.StringIO()
            with mock.patch("builtins.input", side_effect=["x 001", "y", ""]), \
                    contextlib.redirect_stdout(out_local):
                self.assertEqual(tui._tasks_menu(tasks_dir), 0)
            self.assertFalse((tasks_dir / "001.json").exists())
            self.assertIn("Removed task 001", out_local.getvalue())

    def test_delete_running_task_reports_active_error(self):
        with tempfile.TemporaryDirectory() as tmp:
            tasks_dir = Path(tmp)
            self._seed_tasks(tasks_dir)
            out = io.StringIO()
            with mock.patch("builtins.input", side_effect=["x 001", "y", ""]), \
                    mock.patch.object(tui, "delete_task", side_effect=TaskActiveError("running")), \
                    contextlib.redirect_stdout(out):
                self.assertEqual(tui._tasks_menu(tasks_dir), 0)
            self.assertIn("currently running", out.getvalue())
            self.assertTrue((tasks_dir / "001.json").exists())


class ModelsViewAndAliasesTest(unittest.TestCase):
    def test_models_view_renders_openui_summary_and_fits_narrow_and_wide(self):
        inventory = _sample_inventory()
        for width in (44, 76):
            for color in (False, True):
                with self.subTest(width=width, color=color):
                    rendered = tui._render_models_view(inventory, width=width, color=color)
                    plain = ANSI_RE.sub("", rendered)
                    for line in plain.splitlines():
                        self.assertLessEqual(tui._cells(line), width, line)
                    self.assertIn("Models & Routing", plain)
                    self.assertIn("fleet", plain)
                    self.assertIn("gpu-text", plain)
                    self.assertIn("mac-text", plain)
                    self.assertIn("standby", plain)
                    if width >= 58:
                        self.assertIn("circuit-open", plain)
                    else:
                        self.assertIn("circuit-", plain)
                    self.assertIn("fluxibri models", plain)

    def test_models_view_handles_rpc_failure_gracefully(self):
        client = mock.Mock()
        client.call.side_effect = ApiError("method_not_found", "unknown method models.inventory")
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            self.assertEqual(tui._models_view(client), 0)
        self.assertIn("fluxibri models list", out.getvalue())

    def test_run_routes_new_c_and_o_shortcuts_and_preserves_legacy_aliases(self):
        class FakeClient:
            def __init__(self):
                self.calls = []

            def call(self, method, **params):
                self.calls.append((method, params))
                if method == "system.hello":
                    return {"protocol": 1}
                if method == "models.inventory":
                    return _sample_inventory()
                return {}

            def workspace_status(self, **_kwargs):
                return _sample_status()

        client = FakeClient()
        inputs = iter(("o", "c", "", "?", "q"))
        out = io.StringIO()
        with mock.patch.object(tui, "_client", return_value=client), \
                mock.patch.object(tui, "read_text", side_effect=lambda _prompt="": next(inputs)), \
                mock.patch("builtins.input", side_effect=lambda _prompt="": next(inputs)), \
                mock.patch.dict(os.environ, {"NO_COLOR": "1", "COLUMNS": "76"}), \
                contextlib.redirect_stdout(out):
            self.assertEqual(tui.run(Path("/unused.sock")), 0)
        rendered = out.getvalue()
        self.assertIn("Models & Routing", rendered)
        self.assertIn("Conversations", rendered)
        self.assertIn("Fluxibri quick guide", rendered)
        self.assertTrue(any(method == "models.inventory" for method, _ in client.calls))


if __name__ == "__main__":
    unittest.main()
