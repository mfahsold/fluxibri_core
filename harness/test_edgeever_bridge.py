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

        text_buf = io.StringIO()
        with mock.patch("fluxibri.edgeever_bridge.load_edgeever_login_meta",
                        return_value={"has_login": True, "username": "admin", "store": "keychain"}), \
             redirect_stdout(text_buf):
            self.assertEqual(main(["login"]), 0)
        rendered = text_buf.getvalue()
        self.assertIn("Username: admin", rendered)
        self.assertIn("macOS Keychain", rendered)
        self.assertNotIn("Benutzername", rendered)
        self.assertNotIn("Schlüsselbund", rendered)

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
        self.assertNotIn("content", update_args)
        self.assertIn("[x] @fluxibri: bitte kürzen — gekürzt", update_args["contentMarkdown"])
        self.assertIn("Kurzfassung.", update_args["contentMarkdown"])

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


    def test_notebook_id_cache_avoids_repeat_rpc(self):
        transport = FakeMcpTransport([
            {"jsonrpc": "2.0", "id": 1, "result": {}},
            {"jsonrpc": "2.0", "id": 2, "result": {"structuredContent": {"notebooks": [{"id": "nb-42", "name": "Fluxibri Workspace"}]}}},
        ])
        client = EdgeEverClient(EdgeEverConfig("http://127.0.0.1:8787", "tok"), transport=transport)
        self.assertEqual(client.find_notebook_id(), "nb-42")
        self.assertEqual(client.find_notebook_id("fluxibri workspace"), "nb-42")
        # Only initialize + one list_notebooks call should have fired.
        self.assertEqual(len(transport.calls), 2)

    def test_export_markdown_receipt_round_trip_and_fail_safe(self):
        from fluxibri.edgeever_bridge import (
            export_markdown_to_edgeever,
            format_workspace_receipt,
            parse_workspace_receipt,
        )

        line = format_workspace_receipt("updated", "m-77", 4, "http://127.0.0.1:8787/memos/m-77")
        parsed = parse_workspace_receipt(line + "\nHinweis: 1 ungeprüfte URL(s) prüfen: https://example.invalid")
        self.assertEqual(parsed, {
            "id": "m-77",
            "memo_id": "m-77",
            "revision": 4,
            "url": "http://127.0.0.1:8787/memos/m-77",
        })
        self.assertIsNone(parse_workspace_receipt("unrelated text"))

        with tempfile.TemporaryDirectory() as tmp:
            log = Path(tmp) / "ee.jsonl"
            transport = FakeMcpTransport([
                {"jsonrpc": "2.0", "id": 1, "result": {}},
                {"jsonrpc": "2.0", "id": 2, "result": {"structuredContent": {"notebooks": [{"id": "nb-1", "name": "Fluxibri Workspace"}]}}},
                {"jsonrpc": "2.0", "id": 3, "result": {"structuredContent": {"memo": {"id": "m-88", "title": "Dossier", "revision": 1}}}},
            ])
            ok_client = EdgeEverClient(EdgeEverConfig("http://127.0.0.1:8787", "tok"), transport=transport)
            with mock.patch.dict(os.environ, {"FLUXIBRI_EDGEEVER_LOG": str(log)}):
                meta = export_markdown_to_edgeever("Dossier", "# Bericht", tags=("fluxibri", "dossier"), client=ok_client)
            self.assertEqual(meta["id"], "m-88")
            self.assertEqual(meta["memo_id"], "m-88")
            self.assertEqual(meta["url"], "http://127.0.0.1:8787/memos/m-88")

            failing = EdgeEverClient(
                EdgeEverConfig("http://127.0.0.1:8787", "tok"),
                transport=lambda *_a: (_ for _ in ()).throw(EdgeEverError("offline")),
            )
            with mock.patch.dict(os.environ, {"FLUXIBRI_EDGEEVER_LOG": str(log)}):
                self.assertIsNone(export_markdown_to_edgeever("Dossier", "# Bericht", client=failing))
            self.assertIn('"ok": false', log.read_text(encoding="utf-8"))

    def test_workspace_write_validation_and_url_warning(self):
        from fluxibri.tools import FluxibriToolbox

        with tempfile.TemporaryDirectory() as tmp:
            log = Path(tmp) / "ee.jsonl"
            transport = FakeMcpTransport([
                {"jsonrpc": "2.0", "id": 1, "result": {}},
                {"jsonrpc": "2.0", "id": 2, "result": {"structuredContent": {"notebooks": [{"id": "nb-1", "name": "Fluxibri Workspace"}]}}},
                {"jsonrpc": "2.0", "id": 3, "result": {"structuredContent": {"memo": {"id": "m-55", "title": "Plan", "revision": 1}}}},
            ])
            fake_client = EdgeEverClient(EdgeEverConfig("http://127.0.0.1:8787", "tok"), transport=transport)
            toolbox = FluxibriToolbox()
            with mock.patch("fluxibri.edgeever_bridge.EdgeEverClient.from_env", return_value=fake_client), \
                 mock.patch.dict(os.environ, {"FLUXIBRI_EDGEEVER_LOG": str(log)}):
                bad_rev = toolbox.run_tool("workspace_write", {"memo_id": "m-1", "content": "hi", "expected_revision": True})
                self.assertIn("nicht-negative Ganzzahl", bad_rev)
                neg_rev = toolbox.run_tool("workspace_write", {"memo_id": "m-1", "content": "hi", "expected_revision": -1})
                self.assertIn("nicht-negative Ganzzahl", neg_rev)
                bad_limit = toolbox.run_tool("workspace_list", {"limit": True})
                self.assertIn("Ganzzahl", bad_limit)
                created = toolbox.run_tool(
                    "workspace_write",
                    {"title": "Plan", "content": "Siehe https://example.org/unverified"},
                    heard="erstelle eine notiz",
                )
            self.assertTrue(created.startswith("EdgeEver-Notiz erstellt: m-55 (Rev 1)"))
            self.assertIn("ungeprüfte URL", created)

    def test_burst_swarm_export_includes_memo_id_parity(self):
        result = BurstResult(
            answer="OK",
            model="qwen",
            channel="rocm",
            workers_used=[],
            queries=[],
            evidence_count=0,
            verified_by="",
            surplus_w=5000.0,
            elapsed_ms=100,
        )
        transport = FakeMcpTransport([
            {"jsonrpc": "2.0", "id": 1, "result": {}},
            {"jsonrpc": "2.0", "id": 2, "result": {"structuredContent": {"notebooks": [{"id": "nb-9", "name": "Fluxibri Workspace"}]}}},
            {"jsonrpc": "2.0", "id": 3, "result": {"structuredContent": {"memo": {"id": "m-9", "title": "Frage", "revision": 1}}}},
        ])
        with tempfile.TemporaryDirectory() as tmp:
            log = Path(tmp) / "ee.jsonl"
            ok_client = EdgeEverClient(EdgeEverConfig("http://127.0.0.1:8787", "tok"), transport=transport)
            with mock.patch.dict(os.environ, {"FLUXIBRI_EDGEEVER_LOG": str(log)}):
                meta = export_to_edgeever("Frage?", result, [], client=ok_client)
            self.assertEqual(meta["id"], "m-9")
            self.assertEqual(meta["memo_id"], "m-9")

    def test_tool_timeouts_are_aligned(self):
        from harness.pi_tool_bridge import DEFAULT_TOOL_TIMEOUT_S
        ts = Path("harness/pi/fluxibri-tools.ts").read_text(encoding="utf-8")
        self.assertGreaterEqual(DEFAULT_TOOL_TIMEOUT_S, 60.0)
        self.assertIn("TOOL_TIMEOUT_MS = 62000", ts)


    def test_mcp_create_update_read_use_content_markdown(self):
        from fluxibri.edgeever_bridge import memo_content
        from fluxibri.tools import FluxibriToolbox

        transport = FakeMcpTransport([
            {"jsonrpc": "2.0", "id": 1, "result": {}},
            {"jsonrpc": "2.0", "id": 2, "result": {"structuredContent": {"memo": {"id": "m-md", "revision": 0}}}},
            {"jsonrpc": "2.0", "id": 3, "result": {"structuredContent": {"memo": {"id": "m-md", "title": "MD Test", "revision": 0, "contentMarkdown": "- [ ] @fluxibri: prüfen"}}}},
            {"jsonrpc": "2.0", "id": 4, "result": {"structuredContent": {"memo": {"id": "m-md", "revision": 1}}}},
            {"jsonrpc": "2.0", "id": 5, "result": {"structuredContent": {"memo": {"id": "t-1"}}}},
        ])
        client = EdgeEverClient(EdgeEverConfig("http://127.0.0.1:8787", "tok"), transport=transport)
        client.create_memo("MD Test", "# Hallo", notebook_id="nb-1")
        create_args = transport.calls[1][1]["params"]["arguments"]
        self.assertEqual(create_args["contentMarkdown"], "# Hallo")
        self.assertNotIn("content", create_args)

        with tempfile.TemporaryDirectory() as tmp:
            log = Path(tmp) / "ee.jsonl"
            with mock.patch("fluxibri.edgeever_bridge.EdgeEverClient.from_env", return_value=client), \
                 mock.patch.dict(os.environ, {"FLUXIBRI_EDGEEVER_LOG": str(log)}):
                out = FluxibriToolbox().run_tool("workspace_read", {"memo_id": "m-md"})
        self.assertIn("- [ ] @fluxibri: prüfen", out)
        self.assertIn("Offene @fluxibri-Kommentare: 1", out)
        self.assertEqual(memo_content({"contentMarkdown": "neu", "content": "alt"}), "neu")
        self.assertEqual(memo_content({"content": "legacy"}), "legacy")

        client.update_memo("m-md", "# Neu", expected_revision=0)
        update_args = transport.calls[3][1]["params"]["arguments"]
        self.assertEqual(update_args["contentMarkdown"], "# Neu")
        self.assertNotIn("content", update_args)

        client.create_table_memo("Tabelle", [{"name": "Ort"}], notebook_id="nb-1")
        table_args = transport.calls[4][1]["params"]["arguments"]
        self.assertNotIn("trackHistory", table_args)


    def test_tolerant_fluxibri_comments_and_code_fence_guard(self):
        md = (
            "# Notiz\n"
            "- [ ] @fluxibri: bitte kürzen\n"
            "@fluxibri test\n"
            "- [x] @fluxibri: schon erledigt\n"
            "```markdown\n"
            "@fluxibri im codeblock ignorieren\n"
            "```\n"
            "Normaler Text erwähnt @fluxibri mitten im Satz.\n"
        )
        found = parse_fluxibri_comments(md)
        self.assertEqual([c.instruction for c in found], ["bitte kürzen", "test"])
        updated = resolve_fluxibri_comment(md, found[1], resolution="geprüft")
        self.assertIn("[x] @fluxibri: test — geprüft", updated)
        self.assertIn("@fluxibri im codeblock ignorieren", updated)

    def test_export_image_and_model3d_uploads(self):
        from fluxibri.edgeever_bridge import export_image_to_edgeever, export_model3d_to_edgeever

        with tempfile.TemporaryDirectory() as tmp:
            log = Path(tmp) / "ee.jsonl"
            transport = FakeMcpTransport([
                {"jsonrpc": "2.0", "id": 1, "result": {}},
                {"jsonrpc": "2.0", "id": 2, "result": {"structuredContent": {"notebooks": [{"id": "nb-1", "name": "Fluxibri Workspace"}]}}},
                {"jsonrpc": "2.0", "id": 3, "result": {"structuredContent": {"memo": {"id": "m-img", "title": "Sonne", "revision": 0}}}},
                {"jsonrpc": "2.0", "id": 4, "result": {"structuredContent": {"resource": {"id": "res-1"}}}},
                {"jsonrpc": "2.0", "id": 5, "result": {"structuredContent": {"memo": {"id": "m-3d", "title": "3D: Halter", "revision": 0}}}},
                {"jsonrpc": "2.0", "id": 6, "result": {"structuredContent": {"resource": {"id": "res-2"}}}},
                {"jsonrpc": "2.0", "id": 7, "result": {"structuredContent": {"resource": {"id": "res-3"}}}},
                {"jsonrpc": "2.0", "id": 8, "result": {"structuredContent": {"resource": {"id": "res-4"}}}},
            ])
            client = EdgeEverClient(EdgeEverConfig("http://127.0.0.1:8787", "tok"), transport=transport)
            with mock.patch.dict(os.environ, {"FLUXIBRI_EDGEEVER_LOG": str(log)}):
                img_meta = export_image_to_edgeever(
                    "Sonne", b"\x89PNGfake", prompt="Haus bei Sonnenuntergang", client=client,
                )
            self.assertEqual(img_meta["memo_id"], "m-img")
            self.assertEqual(transport.calls[3][1]["params"]["name"], "upload_memo_image")
            self.assertEqual(transport.calls[3][1]["params"]["arguments"]["memoId"], "m-img")

            task_dir = Path(tmp) / "task1"
            asset_dir = task_dir / "asset"
            asset_dir.mkdir(parents=True)
            (asset_dir / "preview.png").write_bytes(b"\x89PNGpreview")
            (asset_dir / "model.glb").write_bytes(b"glTFfake")
            (task_dir / "source.py").write_text("print('cube')\n", encoding="utf-8")
            with mock.patch.dict(os.environ, {"FLUXIBRI_EDGEEVER_LOG": str(log)}):
                m3d_meta = export_model3d_to_edgeever(
                    {"id": "t-3d", "prompt": "Halter für Kabel", "model": "qwen"},
                    asset_dir,
                    client=client,
                )
            self.assertEqual(m3d_meta["memo_id"], "m-3d")
            called_tools = [c[1]["params"]["name"] for c in transport.calls[4:]]
            self.assertEqual(
                called_tools,
                ["create_memo", "upload_memo_image", "upload_memo_attachment", "upload_memo_attachment"],
            )

    def test_workspace_system_note_and_compose_disable_demo_seed(self):
        from fluxibri.edgeever_bridge import workspace_system_note

        compose = Path("deploy/optional/edgeever/compose.yaml").read_text(encoding="utf-8")
        self.assertIn("EDGE_EVER_LOCAL_DEMO_SEED", compose)
        with mock.patch("fluxibri.edgeever_bridge.load_edgeever_config", return_value=None):
            self.assertEqual(workspace_system_note(), "")
        with mock.patch("fluxibri.edgeever_bridge.load_edgeever_config", return_value=EdgeEverConfig("http://127.0.0.1:8787", "tok", notebook="Mein Raum")):
            note = workspace_system_note()
            self.assertIn("Mein Raum", note)
            self.assertIn("3D-Modelle", note)


    def test_process_notebook_comments_scans_all_notes(self):
        from fluxibri.edgeever_bridge import process_notebook_comments

        transport = FakeMcpTransport([
            {"jsonrpc": "2.0", "id": 1, "result": {}},
            {"jsonrpc": "2.0", "id": 2, "result": {"structuredContent": {"notebooks": [{"id": "nb-1", "name": "Fluxibri Workspace"}]}}},
            {"jsonrpc": "2.0", "id": 3, "result": {"structuredContent": {"memos": [{"id": "m-empty"}, {"id": "m-todo"}]}}},
            {"jsonrpc": "2.0", "id": 4, "result": {"structuredContent": {"memo": {"id": "m-empty", "revision": 0, "contentMarkdown": "Normaler Text"}}}},
            {"jsonrpc": "2.0", "id": 5, "result": {"structuredContent": {"memo": {"id": "m-todo", "revision": 6, "contentMarkdown": "- [ ] @fluxibri schweden route planen"}}}},
            {"jsonrpc": "2.0", "id": 6, "result": {"structuredContent": {"memo": {"id": "m-todo", "revision": 6, "contentMarkdown": "- [ ] @fluxibri schweden route planen"}}}},
            {"jsonrpc": "2.0", "id": 7, "result": {"structuredContent": {"memo": {"id": "m-todo", "revision": 7}}}},
        ])
        client = EdgeEverClient(EdgeEverConfig("http://127.0.0.1:8787", "tok"), transport=transport)
        res = process_notebook_comments(
            client,
            resolver_fn=lambda md, _c: (md + "\nTag 1: Malmö -> Göteborg\n", "Route ergänzt"),
        )
        self.assertEqual(res["notes_scanned"], 2)
        self.assertEqual(res["notes_updated"], 1)
        self.assertEqual(res["handled"], 1)
        update_args = transport.calls[6][1]["params"]["arguments"]
        self.assertEqual(update_args["expectedRevision"], 6)
        self.assertIn("[x] @fluxibri: schweden route planen — Route ergänzt", update_args["contentMarkdown"])


    def test_ask_routes_edgeever_requests_to_large_workspace_tools(self):
        from fluxibri.task_profile import plan_turn
        from fluxibri.tool_catalog import PREPARATION_TOOLS
        from fluxibri.tool_intent import ToolIntent
        from fluxibri.tools import FLUXIBRI_TOOL_NAMES

        # Workspace read tools must never use the tiny 2B preparation model.
        self.assertNotIn("workspace_list", PREPARATION_TOOLS)
        self.assertNotIn("workspace_read", PREPARATION_TOOLS)

        intent = ToolIntent()
        self.assertEqual(intent._tool_for_turn("liste meine notizen in edgeever"), "workspace_list")
        plan_list = plan_turn("liste meine notizen in edgeever", tools=FLUXIBRI_TOOL_NAMES,
                              required_tool="workspace_list")
        self.assertEqual(plan_list.floor, "large")
        self.assertEqual(plan_list.tools, ("workspace_list",))
        self.assertFalse(plan_list.prepare)
        self.assertIn("note_list", plan_list.denied_tools)

        resolve_q = "bearbeite den @fluxibri kommentar in edgeever"
        self.assertEqual(intent._tool_for_turn(resolve_q), "workspace_list")
        plan_resolve = plan_turn(resolve_q, tools=FLUXIBRI_TOOL_NAMES,
                                 required_tool="workspace_list")
        self.assertEqual(plan_resolve.floor, "large")
        self.assertNotIn("workspace_write", plan_resolve.denied_tools)
        self.assertIn("note_write", plan_resolve.denied_tools)
        self.assertGreaterEqual(plan_resolve.tool_budget, 4)

        create_q = "erstelle eine notiz im edgeever workspace über schweden"
        self.assertEqual(intent._tool_for_turn(create_q), "workspace_write")
        plan_create = plan_turn(create_q, tools=FLUXIBRI_TOOL_NAMES,
                                required_tool="workspace_write")
        self.assertEqual(plan_create.floor, "large")
        self.assertEqual(plan_create.tools, ("workspace_write",))
        self.assertIn("note_write", plan_create.denied_tools)

        memo_q = "lies memo_eba7421a2bdc404ca318a3f7f2b50354 in edgeever"
        self.assertEqual(intent._tool_for_turn(memo_q), "workspace_read")
        plan_memo = plan_turn(memo_q, tools=FLUXIBRI_TOOL_NAMES,
                              required_tool="workspace_read")
        self.assertEqual(plan_memo.floor, "large")
        self.assertEqual(plan_memo.tools, ("workspace_read",))


    def test_modal_note_write_and_short_confirmation_offer(self):
        from fluxibri.task_profile import (
            assistant_offered_note_tool,
            intent_text,
            is_short_confirmation,
            write_intents,
        )

        q1 = "ich will eine tour nach schweden machen mit einem t4 camper nächstes ja für 14 tage. Westküste. kannst du du mir dafür einen vorschlag machen und eine notiz anlegen?"
        self.assertTrue(any(tool == "note_write" for _, tool in write_intents(intent_text(q1))))
        self.assertTrue(is_short_confirmation("ja gerne"))
        self.assertFalse(is_short_confirmation("ja gerne aber ohne schweden"))
        self.assertEqual(
            assistant_offered_note_tool("Ich kann dir die Route als Notiz im EdgeEver-Workspace anlegen."),
            "workspace_write",
        )
        self.assertEqual(
            assistant_offered_note_tool("Soll ich dir dazu eine Notiz anlegen?"),
            "note_write",
        )
        self.assertEqual(assistant_offered_note_tool("Gute Reise!"), "")

    def test_resolve_comment_strips_new_self_mentions(self):
        from fluxibri.edgeever_bridge import _resolve_comment_via_powergate

        md = "- [ ] @fluxibri schweden route planen\n"
        comment = parse_fluxibri_comments(md)[0]
        fake_resp = mock.MagicMock()
        fake_resp.__enter__.return_value.read.return_value = json.dumps({
            "choices": [{"message": {"content": json.dumps({
                "updated_markdown": md + "\n- @fluxibri Route: Göteborg -> Smögen\n",
                "note": "Route ergänzt",
            })}}]
        }).encode("utf-8")
        fake_opener = mock.Mock()
        fake_opener.open.return_value = fake_resp
        with mock.patch("fluxibri.edgeever_bridge.local_opener", return_value=fake_opener):
            updated, note = _resolve_comment_via_powergate(md, comment, gate_url="http://127.0.0.1:8091")
        self.assertEqual(note, "Route ergänzt")
        # Only the original open comment line should remain matchable; the added reply must be stripped.
        self.assertEqual(len(parse_fluxibri_comments(updated)), 1)
        self.assertIn("- Route: Göteborg -> Smögen", updated)

if __name__ == "__main__":
    unittest.main()
