"""Comprehensive integration tests for M3 Slice 2 (sessiond Capsule/Memory RPCs & Clients).

Covers:
- All 10 sessiond Capsule & Memory RPCs over a real AF_UNIX socket
- Live ``memory.changed`` event streaming
- Fail-closed credential rejection and parameter validation
- Scope isolation (``private`` vs ``household`` vs ``project:<id>``)
- Soft-tombstone ``forget`` + ``undo`` and irreversible ``hard_delete``
- Snapshot-backed ``memory.dream.run`` + ``memory.dream.rollback``
- Principle 1 Carrier SHA-256 invariance across clock/date rollovers & varying recall
- Pi extension (``fluxibri-tools.ts``), Ask, Tools, Voice, ACP, memory_cli, and scheduler wiring
"""

from __future__ import annotations

import contextlib
import datetime
import hashlib
import io
import json
import os
from pathlib import Path
import queue
import shutil
import stat
import subprocess
import sys
import tempfile
import threading
import time
import unittest
from unittest import mock

from fluxibri.api import ApiError, ControlClient, ControlServer
from fluxibri.memory_capsule import verify_capsule_integrity
from fluxibri.memory_store import DEFAULT_DB_FILENAME, MemoryStore
from fluxibri.prompts import (
    carrier_sha256,
    compose_carrier_prompt,
    compose_residual_turn_block,
)
from fluxibri.service import SessionService
from fluxibri.tools import FluxibriToolbox

ROOT = Path(__file__).resolve().parents[2]
if str(ROOT / "harness") not in sys.path:
    sys.path.insert(0, str(ROOT / "harness"))
if str(ROOT / "bridges" / "acp") not in sys.path:
    sys.path.insert(0, str(ROOT / "bridges" / "acp"))
if str(ROOT / "voice") not in sys.path:
    sys.path.insert(0, str(ROOT / "voice"))


def _short_tempdir(prefix: str = "flx-m3-") -> str:
    """Keep AF_UNIX socket paths well under macOS's 104-byte sun_path limit."""
    return tempfile.mkdtemp(prefix=prefix, dir="/tmp")


class _LiveSessiondMixin:
    """Spin up a real SessionService + ControlServer on a real AF_UNIX socket."""

    def start_sessiond(self, *, legacy_facts=None, legacy_journal=None):
        self.tmp = _short_tempdir()
        self.addCleanup(shutil.rmtree, self.tmp, True)
        root = Path(self.tmp) / "repo"
        runtime_dir = Path(self.tmp) / "run"
        state_dir = Path(self.tmp) / "state"
        tasks_mem = root / "tasks" / "memory"
        tasks_mem.mkdir(parents=True, exist_ok=True)
        if legacy_facts:
            (tasks_mem / "facts.jsonl").write_text(
                "\n".join(json.dumps(row, ensure_ascii=False) for row in legacy_facts) + "\n",
                encoding="utf-8",
            )
        if legacy_journal:
            (tasks_mem / "journal.jsonl").write_text(
                "\n".join(json.dumps(row, ensure_ascii=False) for row in legacy_journal) + "\n",
                encoding="utf-8",
            )
        sock_path = Path(self.tmp) / "s.sock"
        cfg = {
            "runtime": {
                "gate_url": "http://127.0.0.1:8091",
                "control_socket": str(sock_path),
            },
            "persona": "default",
            "voice": {"brain": "voice:chain"},
        }
        # Ensure FLUXIBRI_MEMORY doesn't divert migration away from the isolated temp repo.
        env_patch = mock.patch.dict(os.environ, {"FLUXIBRI_MEMORY": ""})
        env_patch.start()
        self.addCleanup(env_patch.stop)

        self.service = SessionService(
            root,
            config=cfg,
            runtime_dir=runtime_dir,
            state_dir=state_dir,
            power_required=False,
        )
        self.server = ControlServer(sock_path, self.service)
        self.server_thread = threading.Thread(
            target=self.server.serve_forever,
            kwargs={"poll_interval": 0.05},
            daemon=True,
        )
        self.server_thread.start()

        def _cleanup():
            self.server.shutdown()
            self.server.server_close()
            self.server_thread.join(timeout=3.0)
            self.service.shutdown()

        self.addCleanup(_cleanup)
        self.socket_path = sock_path
        self.state_dir = state_dir
        self.client = ControlClient(sock_path, timeout=5.0)
        return self.client


class MemoryCapsuleRpcTest(_LiveSessiondMixin, unittest.TestCase):
    def test_capabilities_migration_and_db_permissions(self):
        client = self.start_sessiond(
            legacy_facts=[
                {"text": "Der Batteriespeicher hat 10 kWh Kapazität.", "valid_from": 1_700_000_000.0, "trust": "user"},
            ],
            legacy_journal=[
                {"ts": 1_700_000_100.0, "kind": "ask", "prompt": "Wie groß ist der Speicher?", "summary": "10 kWh"},
            ],
        )
        hello = client.call("system.hello")
        self.assertIn("memory_capsule", hello["capabilities"])
        caps = client.call("system.capabilities")
        self.assertTrue(caps["memory_capsule"])

        listed = client.call("memory.facts.list", scope="household")
        self.assertEqual(listed["total"], 1)
        self.assertIn("Batteriespeicher", listed["facts"][0]["text"])

        db_path = self.state_dir / DEFAULT_DB_FILENAME
        self.assertTrue(db_path.is_file())
        self.assertEqual(stat.S_IMODE(db_path.stat().st_mode), 0o600)

        # Compound German search finds migrated fact over real Unix socket.
        search = client.call("memory.facts.search", query="Speicher", scope="household")
        self.assertTrue(any("Batteriespeicher" in h["text"] for h in search["hits"]))

    def test_all_rpcs_events_forget_undo_and_hard_delete(self):
        client = self.start_sessiond()

        # Subscribe to live memory.changed events on a background thread.
        events: "queue.Queue[dict]" = queue.Queue()
        sub_ready = threading.Event()
        stop_sub = threading.Event()

        def _subscriber():
            gen = ControlClient(self.socket_path, timeout=5.0).subscribe()
            sub_ready.set()
            try:
                for ev in gen:
                    if ev.get("event") == "memory.changed":
                        events.put(ev["data"])
                    if stop_sub.is_set():
                        break
            except Exception:
                return
            finally:
                gen.close()

        sub_thread = threading.Thread(target=_subscriber, daemon=True)
        sub_thread.start()
        sub_ready.wait(timeout=3.0)
        time.sleep(0.05)

        def _next_event(expected_action: str) -> dict:
            deadline = time.monotonic() + 3.0
            while time.monotonic() < deadline:
                try:
                    ev = events.get(timeout=0.2)
                except queue.Empty:
                    continue
                if ev.get("action") == expected_action:
                    return ev
            self.fail(f"Did not receive memory.changed event for action={expected_action!r}")

        # 1. Add fact
        added = client.call(
            "memory.facts.add",
            text="Unser Stromtarif kostet 31 Cent pro kWh.",
            scope="household",
            category="fact",
            source_kind="user_explicit",
            source_ref="ask:t1",
        )
        self.assertTrue(added["added"])
        fid = added["fact"]["fact_id"]
        ev_add = _next_event("add")
        self.assertEqual(ev_add["fact_id"], fid)
        self.assertEqual(ev_add["capsule_rev"], added["capsule_rev"])
        self.assertEqual(ev_add["scope"], "household")

        # 2. Pin / unpin
        pinned = client.call("memory.facts.pin", fact_id=fid, pinned=True)
        self.assertTrue(pinned["pinned_carrier"])
        ev_pin = _next_event("pin")
        self.assertEqual(ev_pin["fact_id"], fid)

        # 3. Inspect provenance & health
        inspected = client.call("memory.inspect", fact_id=fid)
        self.assertTrue(inspected["quote_sha256_valid"])
        self.assertTrue(inspected["fact_id_valid"])
        self.assertEqual(inspected["fact"]["fact_id"], fid)
        self.assertGreaterEqual(inspected["index_health"]["facts_live"], 1)

        # 4. Soft forget (tombstone) + undo restores exact fact and capsule_rev
        rev_before_forget = pinned["capsule_rev"]
        forgot = client.call("memory.forget", fact_id=fid, reason="temporary test")
        self.assertTrue(forgot["forgotten"])
        self.assertFalse(forgot["hard_delete"])
        _next_event("forget")
        listed_after_forget = client.call("memory.facts.list", scope="household")
        self.assertEqual(listed_after_forget["total"], 0)

        undone = client.call("memory.undo")
        self.assertTrue(undone["undone"])
        self.assertEqual(undone["undone_action"], "forget")
        self.assertEqual(undone["capsule_rev"], rev_before_forget)
        _next_event("undo")
        listed_after_undo = client.call("memory.facts.list", scope="household")
        self.assertEqual(listed_after_undo["total"], 1)
        self.assertEqual(listed_after_undo["facts"][0]["fact_id"], fid)

        # 5. Hard delete purges fact & cannot be undone
        purged = client.call("memory.forget", fact_id=fid, hard_delete=True, reason="privacy erasure")
        self.assertTrue(purged["forgotten"])
        self.assertTrue(purged["hard_delete"])
        _next_event("hard_delete")
        with self.assertRaises(ApiError) as ctx:
            client.call("memory.inspect", fact_id=fid)
        self.assertEqual(ctx.exception.code, "not_found")
        with self.assertRaises(ApiError) as ctx_undo:
            client.call("memory.undo", event_id=purged["event_id"])
        self.assertEqual(ctx_undo.exception.code, "not_reversible")
        stop_sub.set()

    def test_credential_rejection_and_bad_request_fail_closed(self):
        client = self.start_sessiond()
        for secret in (
            "Mein GitHub Token ist ghp_1234567890abcdef1234567890abcdef",
            "API key sk-proj-abcdef1234567890abcdef1234",
            "-----BEGIN RSA PRIVATE KEY-----\nMIIEowIBAAKCAQEA",
        ):
            with self.assertRaises(ApiError) as ctx:
                client.call("memory.facts.add", text=secret)
            self.assertEqual(ctx.exception.code, "credential_rejected")
        self.assertEqual(client.call("memory.facts.list")["total"], 0)

        # Unknown RPC field rejected fail-closed.
        with self.assertRaises(ApiError) as bad:
            client.call("capsule.get", bogus_field=123)
        self.assertEqual(bad.exception.code, "bad_request")

    def test_scope_isolation_and_capsule_integrity(self):
        client = self.start_sessiond()
        hh = client.call(
            "memory.facts.add",
            text="Der Solarwechselrichter liefert bis zu 6 kW.",
            scope="household",
            category="fact",
            pinned_carrier=True,
        )["fact"]
        priv = client.call(
            "memory.facts.add",
            text="Privater Arzttermin am Freitag beim Zahnarzt.",
            scope="private",
            category="profile",
            pinned_carrier=True,
        )["fact"]
        proj_a = client.call(
            "memory.facts.add",
            text="Projekt Alpha nutzt Port 8091 für Powergate.",
            scope="project:alpha0000001",
            category="fact",
            pinned_carrier=True,
        )["fact"]
        proj_b = client.call(
            "memory.facts.add",
            text="Projekt Beta kompiliert mit Cargo locked.",
            scope="project:beta00000002",
            category="fact",
            pinned_carrier=True,
        )["fact"]
        # Unpinned extra fact that won't be forced into tight carrier -> appears in residual.
        extra = client.call(
            "memory.facts.add",
            text="Der Fahrradanhänger steht in der linken Garage neben den Werkzeugen.",
            scope="household",
            category="fact",
            pinned_carrier=False,
        )["fact"]

        # Household capsule (include_private=False) must NOT leak private or project facts.
        cap_hh = client.call(
            "capsule.get",
            scope="household",
            include_private=False,
            query="Zahnarzt Fahrradanhänger",
            carrier_budget_tokens=450,
            residual_budget_tokens=450,
        )
        self.assertTrue(verify_capsule_integrity(cap_hh))
        self.assertIn(hh["fact_id"], cap_hh["carrier_fact_ids"])
        self.assertNotIn(priv["fact_id"], cap_hh["carrier_fact_ids"])
        self.assertNotIn(proj_a["fact_id"], cap_hh["carrier_fact_ids"])
        self.assertNotIn("Zahnarzt", cap_hh["carrier_text"])
        self.assertNotIn("Zahnarzt", cap_hh["residual"]["residual_text"])

        # Project Alpha includes household + project:alpha, NEVER private or project:beta.
        cap_a = client.call(
            "capsule.get",
            scope="project:alpha0000001",
            include_private=False,
            query="Cargo Zahnarzt",
        )
        self.assertTrue(verify_capsule_integrity(cap_a))
        self.assertIn(proj_a["fact_id"], cap_a["carrier_fact_ids"])
        self.assertIn(hh["fact_id"], cap_a["carrier_fact_ids"])
        self.assertNotIn(proj_b["fact_id"], cap_a["carrier_fact_ids"])
        self.assertNotIn(priv["fact_id"], cap_a["carrier_fact_ids"])
        self.assertNotIn("Cargo", cap_a["carrier_text"])
        self.assertNotIn("Cargo", cap_a["residual"]["residual_text"])

        # Tight carrier budget forces unpinned fact into residual with zero duplication.
        cap_tight = client.call(
            "capsule.get",
            scope="household",
            include_private=False,
            query="Fahrradanhänger Garage",
            carrier_budget_tokens=60,
            residual_budget_tokens=300,
        )
        self.assertTrue(verify_capsule_integrity(cap_tight))
        self.assertNotIn(extra["fact_id"], cap_tight["carrier_fact_ids"])
        residual_ids = {h.get("fact_id") for h in cap_tight["residual"]["hits"]}
        self.assertIn(extra["fact_id"], residual_ids)
        self.assertFalse(set(cap_tight["carrier_fact_ids"]) & residual_ids)

    def test_dream_run_and_dream_rollback_over_rpc(self):
        client = self.start_sessiond()
        first = client.call(
            "memory.facts.add",
            text="Der Stromtarif beträgt 29 Cent.",
            scope="household",
            pinned_carrier=True,
        )
        pre_rev = first["capsule_rev"]

        dream = client.call("memory.dream.run", keep_days=30, label="rpc-test")
        self.assertTrue(dream["committed"])
        self.assertFalse(dream["rolled_back"])
        snap_id = dream["snapshot_id"]
        self.assertTrue(snap_id.startswith("snap_"))

        # Mutate state after snapshot, then roll back to exact pre-dream snapshot.
        second = client.call(
            "memory.facts.add",
            text="Temporärer Testeintrag nach dem Snapshot.",
            scope="household",
            pinned_carrier=True,
        )
        self.assertNotEqual(second["capsule_rev"], pre_rev)
        self.assertEqual(client.call("memory.facts.list", scope="household")["total"], 2)

        rb = client.call("memory.dream.rollback", snapshot_id=snap_id, reason="verify rollback")
        self.assertTrue(rb["rolled_back"])
        self.assertEqual(rb["snapshot_id"], snap_id)
        self.assertEqual(rb["capsule_rev"], pre_rev)
        after = client.call("memory.facts.list", scope="household")
        self.assertEqual(after["total"], 1)
        self.assertEqual(after["facts"][0]["fact_id"], first["fact"]["fact_id"])


class CarrierInvarianceAndClientsTest(_LiveSessiondMixin, unittest.TestCase):
    def test_carrier_sha256_invariant_across_clock_date_rollovers_and_varying_recall(self):
        client = self.start_sessiond()
        client.call(
            "memory.facts.add",
            text="Antworte mir immer kurz und auf Deutsch.",
            scope="household",
            category="preference",
            pinned_carrier=True,
        )
        client.call(
            "memory.facts.add",
            text="Die Wärmepumpenheizung läuft im Eco-Modus.",
            scope="household",
            category="fact",
            pinned_carrier=False,
        )
        client.call(
            "memory.facts.add",
            text="Der Fahrradanhänger steht in der linken Garage.",
            scope="household",
            category="fact",
            pinned_carrier=False,
        )

        # Simulate 10 turns spanning minute ticks and a midnight date rollover + varying recall queries.
        base_dt = datetime.datetime(2026, 12, 31, 23, 55)
        queries = [
            "Heizung Eco-Modus",
            "Fahrrad Garage",
            "Wetter heute",
            "Solarüberschuss",
            "Heizung",
            "Fahrradanhänger",
            "Einkaufsliste",
            "Stromtarif",
            "Garage",
            "Wärmepumpe",
        ]
        carrier_hashes = []
        residual_blocks = []
        for idx, query in enumerate(queries):
            turn_now = base_dt + datetime.timedelta(minutes=idx * 2)
            cap = client.call(
                "capsule.get",
                scope="household",
                include_private=False,
                query=query,
                carrier_budget_tokens=40,
                residual_budget_tokens=300,
            )
            self.assertTrue(verify_capsule_integrity(cap))
            carrier = compose_carrier_prompt(
                mode="ask",
                workspace_note="",
                capsule_carrier=cap["carrier_text"],
            )
            residual = compose_residual_turn_block(
                turn_now,
                location={"city": "Freiburg"},
                skills=f"[Skill #{idx}]" if idx % 2 == 0 else "",
                document_grounding=(idx % 3 == 0),
                residual_recall=cap["residual"]["residual_text"],
            )
            # Zero wall-clock timestamps/dates in Carrier!
            self.assertNotIn("23:5", carrier)
            self.assertNotIn("00:0", carrier)
            self.assertNotIn("31.12.2026", carrier)
            self.assertNotIn("01.01.2027", carrier)
            self.assertNotIn("Lokale Uhr", carrier)
            # Residual carries the live clock for each turn!
            self.assertIn(turn_now.strftime("%H:%M"), residual)
            self.assertIn(turn_now.strftime("%d.%m.%Y"), residual)
            carrier_hashes.append(carrier_sha256(carrier))
            residual_blocks.append(residual)

        self.assertEqual(len(set(carrier_hashes)), 1, "Carrier SHA-256 drifted across clock/date/recall changes!")
        self.assertGreater(len(set(residual_blocks)), 5)

    def test_pi_extension_attaches_turn_instructions_to_user_not_system(self):
        node = shutil.which("node")
        if not node:
            self.skipTest("node binary unavailable")
        ts_path = ROOT / "harness" / "pi" / "fluxibri-tools.ts"
        driver = """
const fs = require("node:fs");
const path = require("node:path");
const mod = require("node:module");
const url = require("node:url");
if (typeof mod.stripTypeScriptTypes !== "function") {
  console.log(JSON.stringify({ skipped: true }));
  process.exit(0);
}
const filePath = path.resolve(process.argv[1]);
const src = fs.readFileSync(filePath, "utf8");
const js = mod.stripTypeScriptTypes(src)
  .replace(/^import .*$/gm, "")
  .replace(/^export default /m, "")
  .replace(/import\\.meta\\.url/g, JSON.stringify(url.pathToFileURL(filePath).href));
const fluxibriTools = new Function("createHash", "existsSync", "readFileSync", "connect", "Type", js + "\\nreturn fluxibriTools;")(
  require("node:crypto").createHash, fs.existsSync, fs.readFileSync, require("node:net").connect, { Unsafe: (x) => x }
);
const handlers = new Map();
fluxibriTools({ on(n, fn) { handlers.set(n, fn); }, appendEntry() {}, registerTool() {} });
const ctx = { sessionManager: { getBranch: () => [] }, ui: { setStatus() {} }, getThinkingLevel: () => "off" };
const b64 = Buffer.from("Lokale Uhr: 14:22 Uhr", "utf8").toString("base64");
handlers.get("input")({ text: `[fluxibri-turn-instructions:${b64}]\\n[fluxibri-end-plan]\\nWie spät ist es?` }, ctx);
const out = handlers.get("before_provider_request")({
  payload: {
    model: "agent",
    messages: [
      { role: "system", content: "STATIC_CARRIER_SYSTEM_PROMPT" },
      { role: "user", content: "Wie spät ist es?" },
    ],
  },
}, ctx);
console.log(JSON.stringify({ sys: out.messages[0].content, user: out.messages[1].content }));
"""
        proc = subprocess.run([node, "-e", driver, str(ts_path)], capture_output=True, text=True, check=True, timeout=15)
        data = json.loads(proc.stdout.strip().splitlines()[-1])
        if data.get("skipped"):
            self.skipTest("Node lacks stripTypeScriptTypes")
        self.assertEqual(data["sys"], "STATIC_CARRIER_SYSTEM_PROMPT")
        self.assertIn("Lokale Uhr: 14:22 Uhr", data["user"])

    def test_ask_post_chat_keeps_messages_0_invariant(self):
        import ask

        captured = {}

        class _FakeResp:
            status = 200
            headers = {"Content-Type": "application/json"}

            def read(self):
                return json.dumps({"choices": [{"message": {"content": "OK"}, "finish_reason": "stop"}]}).encode()

            def __enter__(self):
                return self

            def __exit__(self, *a):
                return False

        def _fake_urlopen(req, timeout=0):
            captured["body"] = json.loads(req.data.decode("utf-8"))
            return _FakeResp()

        with mock.patch("urllib.request.urlopen", side_effect=_fake_urlopen):
            status, _, _ = ask.post_chat(
                "http://127.0.0.1:8091",
                "Wie viel Solarstrom?",
                system_prompt="CARRIER_PROMPT_ONLY",
                turn_instructions="Lokale Uhr: 10:15 Uhr",
            )
        self.assertEqual(status, 200)
        msgs = captured["body"]["messages"]
        self.assertEqual(msgs[0], {"role": "system", "content": "CARRIER_PROMPT_ONLY"})
        self.assertEqual(msgs[1]["role"], "user")
        self.assertIn("Lokale Uhr: 10:15 Uhr", msgs[1]["content"])
        self.assertIn("Wie viel Solarstrom?", msgs[1]["content"])

    def test_tools_stage1_bilingual_capture_routes_through_sessiond(self):
        client = self.start_sessiond()
        toolbox = FluxibriToolbox(control_socket=self.socket_path, source_label="ask")

        # English preference capture -> pinned_carrier=True via sessiond RPC
        res = toolbox.run_tool(
            "memory_save",
            {"text": "Always answer concisely in plain English."},
            heard="Always answer concisely in plain English.",
        )
        self.assertEqual(res, "gemerkt")

        # German correction capture -> user_correction via sessiond RPC
        res_de = toolbox.run_tool(
            "memory_save",
            {"text": "Unser Stromtarif kostet 33 Cent pro kWh"},
            heard="Korrektur: Unser Stromtarif kostet 33 Cent pro kWh.",
        )
        self.assertEqual(res_de, "gemerkt")

        # Credential fails closed!
        cred_res = toolbox.run_tool(
            "memory_save",
            {"text": "Token ghp_1234567890abcdef1234567890abcdef"},
            heard="Remember: Token ghp_1234567890abcdef1234567890abcdef",
        )
        self.assertTrue(cred_res.startswith("werkzeug-fehler:"))

        listed = client.call("memory.facts.list", scope="household")
        self.assertEqual(listed["total"], 2)
        by_text = {f["text"]: f for f in listed["facts"]}
        self.assertTrue(by_text["Always answer concisely in plain English."]["pinned_carrier"])
        self.assertEqual(by_text["Unser Stromtarif kostet 33 Cent pro kWh"]["source_kind"], "user_correction")

        # Search routes through sessiond
        found = toolbox.run_tool("memory_search", {"query": "Stromtarif"}, heard="Wie hoch ist der Stromtarif?")
        self.assertIn("33 Cent", found)

    def test_voice_prompt_cache_keys_by_pi_guard_and_capsule_rev(self):
        from voice import fluxibri_voice as chain

        client = self.start_sessiond()
        client.call(
            "memory.facts.add",
            text="Sprich bitte immer kurz und freundlich.",
            scope="household",
            category="preference",
            pinned_carrier=True,
        )
        server = chain.ChainServer("/unused")
        server.control_socket = str(self.socket_path)
        server._load_capsule()
        rev1 = server._capsule_rev
        self.assertTrue(rev1)

        with mock.patch("fluxibri.edgeever_bridge.workspace_system_note", return_value=""):
            p1 = server._system_prompt(pi_guard=False)
            p1_again = server._system_prompt(pi_guard=False)
            p1_guard = server._system_prompt(pi_guard=True)
            self.assertEqual(p1, p1_again)
            self.assertIn((False, rev1), server._prompt_cache)
            self.assertIn((True, rev1), server._prompt_cache)
            self.assertIn("Sprich bitte immer kurz und freundlich.", p1)
            self.assertNotEqual(p1, p1_guard)

            # Mutate via sessiond and notify voice server of memory.changed -> new capsule_rev invalidates key.
            added = client.call(
                "memory.facts.add",
                text="Wir haben einen 10 kWh Batteriespeicher.",
                scope="household",
                pinned_carrier=True,
            )
            server.on_memory_changed({"capsule_rev": added["capsule_rev"]})
            rev2 = server._capsule_rev
            self.assertNotEqual(rev1, rev2)
            p2 = server._system_prompt(pi_guard=False)
            self.assertIn((False, rev2), server._prompt_cache)
            self.assertIn("10 kWh Batteriespeicher", p2)

    def test_acp_binds_project_scoped_carrier_and_fails_safe_without_sessiond(self):
        import bridge

        client = self.start_sessiond()
        proj_dir = Path(self.tmp) / "workspace-a"
        proj_dir.mkdir()
        pid = bridge.derive_project_id(str(proj_dir))
        self.assertEqual(
            pid,
            hashlib.sha256(os.path.realpath(str(proj_dir)).encode("utf-8")).hexdigest()[:12],
        )

        client.call(
            "memory.facts.add",
            text="Projekt A nutzt pytest für schnelle Tests.",
            scope=f"project:{pid}",
            pinned_carrier=True,
        )
        client.call(
            "memory.facts.add",
            text="Streng geheime private Notiz.",
            scope="private",
            pinned_carrier=True,
        )
        client.call(
            "memory.facts.add",
            text="Anderes Projekt B Fakt.",
            scope="project:other0000000",
            pinned_carrier=True,
        )

        conn = bridge.Connection(io.StringIO(), io.StringIO())
        agent = bridge.Agent(conn, mock.Mock(), session_socket=str(self.socket_path))
        sid = agent.session_new({"cwd": str(proj_dir)})["sessionId"]
        sys_msg = agent.sessions[sid]["messages"][0]["content"]
        self.assertIn(bridge.SYSTEM_PROMPT, sys_msg)
        self.assertIn("[FLUXIBRI_CAPSULE v1", sys_msg)
        self.assertIn("pytest", sys_msg)
        self.assertNotIn("Streng geheime private Notiz", sys_msg)
        self.assertNotIn("Anderes Projekt B", sys_msg)

        # Unreachable sessiond -> fails safely to base SYSTEM_PROMPT!
        offline_agent = bridge.Agent(
            conn, mock.Mock(), session_socket=str(Path(self.tmp) / "missing.sock")
        )
        sid_off = offline_agent.session_new({"cwd": str(proj_dir)})["sessionId"]
        self.assertEqual(offline_agent.sessions[sid_off]["messages"][0]["content"], bridge.SYSTEM_PROMPT)

    def test_memory_cli_and_scheduler_dream_over_sessiond(self):
        import memory_cli
        import scheduler

        self.start_sessiond()
        sock = str(self.socket_path)

        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            rc = memory_cli.main(["add", "Der Wechselrichter sitzt im Keller.", "--pin", "--socket", sock])
        self.assertEqual(rc, 0)
        self.assertIn("Saved f_", out.getvalue())

        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            rc = memory_cli.main(["list", "--socket", sock])
        self.assertEqual(rc, 0)
        self.assertIn("Wechselrichter sitzt im Keller", out.getvalue())

        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            rc = memory_cli.main(["capsule", "--socket", sock])
        self.assertEqual(rc, 0)
        self.assertIn("[FLUXIBRI_CAPSULE v1", out.getvalue())

        # Scheduler run_memory_dream via sessiond RPC
        report = scheduler.run_memory_dream(socket_path=self.socket_path)
        self.assertTrue(report["committed"])
        self.assertTrue(report["snapshot_id"].startswith("snap_"))

        # Scheduler run_memory_dream directly on a standalone MemoryStore
        standalone_db = Path(self.tmp) / "standalone.db"
        with MemoryStore(standalone_db) as store:
            store.add_fact("Standalone Testfakt für Dream.")
            rep2 = scheduler.run_memory_dream(store)
            self.assertTrue(rep2["committed"])
            self.assertTrue(rep2["snapshot_id"].startswith("snap_"))


if __name__ == "__main__":
    unittest.main()
