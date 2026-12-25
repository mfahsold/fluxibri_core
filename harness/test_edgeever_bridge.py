"""Tests for the optional MIT-clean EdgeEver MCP bridge and @fluxibri comments."""

from contextlib import redirect_stdout
import io
import json
import os
from pathlib import Path
import stat
import subprocess
import sys
import tempfile
import unittest
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from fluxibri.edgeever_bridge import (
    EdgeEverClient,
    EdgeEverConfig,
    EdgeEverError,
    _extract_memo_id,
    load_edgeever_config,
    load_edgeever_login,
    load_edgeever_login_meta,
    main,
    parse_fluxibri_comments,
    process_note_comments,
    resolve_fluxibri_comment,
    save_edgeever_login,
)
from harness.burst_swarm import BurstResult, export_to_edgeever, format_workspace_note


class FakeMcpTransport:
    def __init__(self, responses):
        self.responses = list(responses)
        self.calls = []

    def __call__(self, url, payload, headers, timeout_s):
        self.calls.append((url, payload, headers, timeout_s))
        if not self.responses:
            raise AssertionError(f"unexpected MCP call: {payload}")
        item = self.responses.pop(0)
        if isinstance(item, tuple):
            return item
        return json.dumps(item), "application/json", {"mcp-session-id": "sess-1"}


class EdgeEverBridgeTest(unittest.TestCase):
    def test_load_config_from_env_and_file_and_opt_out(self):
        with mock.patch.dict("os.environ", {
            "EDGEEVER_URL": "http://pi5.local:8787/",
            "EDGEEVER_TOKEN": "tok-123",
            "EDGEEVER_NOTEBOOK": "Reisen",
        }, clear=False):
            cfg = load_edgeever_config()
            self.assertIsNotNone(cfg)
            self.assertEqual(cfg.base_url, "http://pi5.local:8787")
            self.assertEqual(cfg.mcp_url, "http://pi5.local:8787/mcp")
            self.assertEqual(cfg.notebook, "Reisen")

        with mock.patch.dict("os.environ", {"FLUXIBRI_EDGEEVER": "0"}, clear=False):
            self.assertIsNone(load_edgeever_config())

        with tempfile.TemporaryDirectory() as tmp:
            cfg_path = Path(tmp) / "edgeever.json"
            cfg_path.write_text(json.dumps({
                "url": "http://127.0.0.1:8787",
                "token": "file-tok",
                "notebook": "Fluxibri Workspace",
                "enabled": True,
            }), encoding="utf-8")
            with mock.patch.dict("os.environ", {"EDGEEVER_URL": "", "EDGEEVER_TOKEN": ""}, clear=False):
                cfg = load_edgeever_config(cfg_path)
                self.assertEqual(cfg.token, "file-tok")

    def test_save_and_load_login_file_fallback_sets_0600(self):
        with tempfile.TemporaryDirectory() as tmp:
            login_file = Path(tmp) / "edgeever.login.json"
            store = save_edgeever_login("admin", "s3cr3t-test", login_path=login_file, use_keychain=False)
            self.assertEqual(store, str(login_file))
            self.assertEqual(stat.S_IMODE(os.stat(login_file).st_mode), 0o600)
            self.assertEqual(load_edgeever_login_meta(login_path=login_file, use_keychain=False), {
                "has_login": True,
                "username": "admin",
                "store": str(login_file),
            })
            self.assertEqual(load_edgeever_login(login_path=login_file, use_keychain=False), ("admin", "s3cr3t-test"))

    def test_save_and_load_login_keychain_via_stdin(self):
        calls = []

        def fake_run(cmd, input=None, text=None, capture_output=None):
            calls.append((cmd, input))
            if cmd == ["security", "-i"]:
                return subprocess.CompletedProcess(cmd, 0, "", "")
            if cmd == ["security", "find-generic-password", "-s", "fluxibri-edgeever"]:
                return subprocess.CompletedProcess(cmd, 0, '    "acct"<blob>="owner"\n', "")
            if cmd == ["security", "find-generic-password", "-s", "fluxibri-edgeever", "-w"]:
                return subprocess.CompletedProcess(cmd, 0, "pw-from-kc\n", "")
            raise AssertionError(f"unexpected command: {cmd}")

        with mock.patch("fluxibri.edgeever_bridge.subprocess.run", side_effect=fake_run):
            self.assertEqual(save_edgeever_login("owner", 'pw"\\1', use_keychain=True), "keychain")
            self.assertNotIn('pw"\\1', " ".join(calls[0][0]))
            self.assertIn('add-generic-password -U -s "fluxibri-edgeever" -a "owner" -w "pw\\"\\\\1"\n', calls[0][1])

            meta = load_edgeever_login_meta(use_keychain=True)
            self.assertEqual(meta, {"has_login": True, "username": "owner", "store": "keychain"})
            self.assertTrue(all("-w" not in c[0] for c in calls))

            self.assertEqual(load_edgeever_login(use_keychain=True), ("owner", "pw-from-kc"))

    def test_cli_login_copy_and_json_never_prints_password(self):
        buf = io.StringIO()
        copied = []
        with mock.patch("fluxibri.edgeever_bridge.load_edgeever_login_meta",
                        return_value={"has_login": True, "username": "admin", "store": "keychain"}), \
             mock.patch("fluxibri.edgeever_bridge.load_edgeever_login",
                        return_value=("admin", "super-secret-pw")), \
             mock.patch("fluxibri.edgeever_bridge._copy_to_clipboard",
                        side_effect=lambda s: copied.append(s) or True), \
             redirect_stdout(buf):
            code = main(["login", "--copy", "--json"])
        self.assertEqual(code, 0)
        self.assertEqual(copied, ["super-secret-pw"])
        raw = buf.getvalue()
        self.assertNotIn("super-secret-pw", raw)
        parsed = json.loads(raw)
        self.assertEqual(parsed, {"ok": True, "has_login": True, "username": "admin", "store": "keychain", "copied": True})

    def test_sse_and_json_mcp_roundtrip_and_expected_revision(self):
        transport = FakeMcpTransport([
            {"jsonrpc": "2.0", "id": 1, "result": {"protocolVersion": "2025-03-26"}},
            (
                'event: message\ndata: {"jsonrpc":"2.0","id":2,"result":{"content":[{"type":"text","text":"{\\"notebooks\\":[{\\"id\\":\\"nb-1\\",\\"name\\":\\"Fluxibri Workspace\\"}]}"}]}}\n\n',
                "text/event-stream",
                {"mcp-session-id": "sess-1"},
            ),
            {"jsonrpc": "2.0", "id": 3, "result": {"structuredContent": {"memo": {"id": "m-42", "title": "Schweden", "revision": 1}}}},
        ])
        client = EdgeEverClient(EdgeEverConfig("http://127.0.0.1:8787", "tok"), transport=transport)
        self.assertEqual(client.find_notebook_id(), "nb-1")
        memo = client.create_memo("Schweden", "Inhalt", notebook_id="nb-1")
        self.assertEqual(memo["id"], "m-42")
        self.assertEqual(client.note_url("m-42"), "http://127.0.0.1:8787/memos/m-42")
        # Session header and bearer token are forwarded on follow-up calls
        self.assertEqual(transport.calls[2][2]["Mcp-Session-Id"], "sess-1")
        self.assertEqual(transport.calls[2][2]["Authorization"], "Bearer tok")

    def test_parse_and_resolve_fluxibri_comments(self):
        markdown = (
            "# Route\n"
            "- [ ] @fluxibri: kürzere Etappen ab Tag 5\n"
            "- [x] @fluxibri: schon erledigt\n"
            "  * [ ] @fluxibri: Sauna-Tipp bei Göteborg ergänzen\n"
            "- [ ] normale Einkaufsliste (kein Kommentar)\n"
        )
        comments = parse_fluxibri_comments(markdown)
        self.assertEqual(len(comments), 2)
        self.assertEqual(comments[0].instruction, "kürzere Etappen ab Tag 5")
        self.assertEqual(comments[1].instruction, "Sauna-Tipp bei Göteborg ergänzen")

        updated = resolve_fluxibri_comment(markdown, comments[0], resolution="angepasst")
        self.assertIn("- [x] @fluxibri: kürzere Etappen ab Tag 5 — angepasst", updated)
        self.assertIn("- [ ] normale Einkaufsliste (kein Kommentar)", updated)

    def test_process_note_comments_uses_expected_revision(self):
        initial = "# Plan\n- [ ] @fluxibri: bitte kürzen\n"
        transport = FakeMcpTransport([
            {"jsonrpc": "2.0", "id": 1, "result": {}},
            {"jsonrpc": "2.0", "id": 2, "result": {"structuredContent": {
                "memo": {"id": "m-1", "content": initial, "revision": 7}
            }}},
            {"jsonrpc": "2.0", "id": 3, "result": {"structuredContent": {
                "memo": {"id": "m-1", "revision": 8}
            }}},
        ])
        client = EdgeEverClient(EdgeEverConfig("http://127.0.0.1:8787", "tok"), transport=transport)
        outcome = process_note_comments(
            client,
            "m-1",
            resolver_fn=lambda md, c: (md + "\nKurzfassung.\n", "gekürzt"),
        )
        self.assertEqual(outcome["handled"], 1)
        self.assertEqual(outcome["revision"], 8)
        update_args = transport.calls[2][1]["params"]["arguments"]
        self.assertEqual(update_args["expectedRevision"], 7)
        self.assertIn("[x] @fluxibri: bitte kürzen — gekürzt", update_args["content"])
        self.assertIn("Kurzfassung.", update_args["content"])

    def test_export_to_edgeever_formats_note_and_is_fail_safe(self):
        result = BurstResult(
            answer="Route in Bohuslän [1].",
            model="qwen3.5-9b-unimerge",
            channel="rocm",
            workers_used=[
                {"stage": "draft", "channel": "rocm", "model": "qwen3.5-9b-unimerge", "duration_ms": 4200},
                {"stage": "verify", "channel": "text", "model": "mlx-community/gemma-4-12B-it-4bit", "duration_ms": 11000},
            ],
            queries=["Südwestschweden"],
            evidence_count=1,
            verified_by="text:mlx-community/gemma-4-12B-it-4bit",
            surplus_w=9900.0,
            elapsed_ms=15200,
        )
        cards = [{"number": 1, "title": "West Sweden", "url": "https://www.vastsverige.com/", "excerpt": "Bohuslän coast"}]
        md = format_workspace_note("Camper Südwestschweden?", result, cards)
        self.assertIn("Route in Bohuslän [1].", md)
        self.assertIn("https://www.vastsverige.com/", md)
        self.assertIn("Cross-Family-Check durch `text:mlx-community/gemma-4-12B-it-4bit`", md)
        self.assertIn("@fluxibri:", md)

        # Offline / erroring client returns None without breaking the chat answer
        failing = EdgeEverClient(
            EdgeEverConfig("http://127.0.0.1:8787", "tok"),
            transport=lambda *_a: (_ for _ in ()).throw(EdgeEverError("offline")),
        )
        self.assertIsNone(export_to_edgeever("Camper Südwestschweden?", result, cards, client=failing))

        # Successful client returns workspace metadata
        transport = FakeMcpTransport([
            {"jsonrpc": "2.0", "id": 1, "result": {}},
            {"jsonrpc": "2.0", "id": 2, "result": {"structuredContent": {"notebooks": [{"id": "nb-9", "name": "Fluxibri Workspace"}]}}},
            {"jsonrpc": "2.0", "id": 3, "result": {"structuredContent": {"memo": {"id": "m-9", "title": "Camper Südwestschweden?", "revision": 1}}}},
        ])
        ok_client = EdgeEverClient(EdgeEverConfig("http://127.0.0.1:8787", "tok"), transport=transport)
        meta = export_to_edgeever("Camper Südwestschweden?", result, cards, client=ok_client)
        self.assertEqual(meta["url"], "http://127.0.0.1:8787/memos/m-9")
        self.assertEqual(meta["notebook"], "Fluxibri Workspace")

    def test_cli_status_and_extract_memo_id(self):
        self.assertEqual(_extract_memo_id("http://127.0.0.1:8787/memos/abc-123"), "abc-123")
        self.assertEqual(_extract_memo_id("http://127.0.0.1:8787/"), "")
        buf = io.StringIO()
        with mock.patch("fluxibri.edgeever_bridge.load_edgeever_config", return_value=None), \
             mock.patch("fluxibri.edgeever_bridge.load_edgeever_login_meta",
                        return_value={"has_login": True, "username": "admin", "store": "keychain"}), \
             redirect_stdout(buf):
            code = main(["status"])
        self.assertEqual(code, 0)
        parsed = json.loads(buf.getvalue())
        self.assertFalse(parsed["configured"])
        self.assertFalse(parsed["reachable"])
        self.assertTrue(parsed["has_login"])
        self.assertEqual(parsed["username"], "admin")
        self.assertNotIn("password", parsed)


    def test_emit_edgeever_event_redacts_and_writes_0600(self):
        from fluxibri.edgeever_bridge import emit_edgeever_event
        with tempfile.TemporaryDirectory() as tmp:
            log = Path(tmp) / "edgeever-events.jsonl"
            emit_edgeever_event("edgeever.export", ok=False, duration_ms=123.4, error_type="http_403", source="burst_swarm", log_path=log)
            self.assertEqual(stat.S_IMODE(os.stat(log).st_mode), 0o600)
            row = json.loads(log.read_text(encoding="utf-8").strip())
            self.assertEqual(row["event"], "edgeever.export")
            self.assertFalse(row["ok"])
            self.assertEqual(row["duration_ms"], 123)
            self.assertEqual(row["error_type"], "http_403")
            self.assertEqual(row["source"], "burst_swarm")

    def test_workspace_tools_and_task_profile_gating(self):
        from fluxibri.task_profile import plan_turn, select_tools, workspace_requested, workspace_write_requested
        from fluxibri.tools import FLUXIBRI_TOOL_NAMES, FluxibriToolbox

        self.assertFalse(workspace_requested("wie wird das wetter morgen"))
        self.assertTrue(workspace_requested("zeige meine notizen in edge ever"))
        self.assertFalse(workspace_write_requested("zeige meine notizen in edge ever"))
        self.assertTrue(workspace_write_requested("erstelle eine notiz im edgeever workspace"))

        unrelated = select_tools("wie wird das wetter morgen", available=FLUXIBRI_TOOL_NAMES)
        self.assertNotIn("workspace_list", unrelated)
        self.assertNotIn("workspace_read", unrelated)
        self.assertNotIn("workspace_write", unrelated)

        read_sel = select_tools("liste alle memos im edgeever workspace", available=FLUXIBRI_TOOL_NAMES)
        self.assertIn("workspace_list", read_sel)
        self.assertIn("workspace_read", read_sel)
        self.assertNotIn("workspace_write", read_sel)

        write_sel = select_tools("erstelle eine notiz im edgeever workspace", available=FLUXIBRI_TOOL_NAMES)
        self.assertIn("workspace_write", write_sel)

        plan = plan_turn("wie spaet ist es", tools=FLUXIBRI_TOOL_NAMES)
        self.assertIn("workspace_list", plan.denied_tools)

        with tempfile.TemporaryDirectory() as tmp:
            log = Path(tmp) / "ee.jsonl"
            transport = FakeMcpTransport([
                {"jsonrpc": "2.0", "id": 1, "result": {}},
                {"jsonrpc": "2.0", "id": 2, "result": {"structuredContent": {"notebooks": [{"id": "nb-1", "name": "Fluxibri Workspace"}]}}},
                {"jsonrpc": "2.0", "id": 3, "result": {"structuredContent": {"memos": [{"id": "m-7", "title": "Schweden", "revision": 2}]}}},
            ])
            fake_client = EdgeEverClient(EdgeEverConfig("http://127.0.0.1:8787", "tok"), transport=transport)
            with mock.patch("fluxibri.edgeever_bridge.EdgeEverClient.from_env", return_value=fake_client), \
                 mock.patch.dict(os.environ, {"FLUXIBRI_EDGEEVER_LOG": str(log)}):
                out = FluxibriToolbox().run_tool("workspace_list", {"query": "Schweden"})
            self.assertIn("m-7: Schweden", out)
            self.assertIn("Rev 2", out)
            self.assertIn("edgeever.list", log.read_text(encoding="utf-8"))

if __name__ == "__main__":
    unittest.main()
