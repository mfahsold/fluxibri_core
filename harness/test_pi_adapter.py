import json
import os
from pathlib import Path
import re
import stat
import tempfile
import textwrap
import unittest

from pi_adapter import PiError, PiProfile, PiRpcSession
from pi_tool_bridge import PiToolBridge


class PiProfileTests(unittest.TestCase):
    def setUp(self):
        self.root = Path(tempfile.mkdtemp(prefix="fluxibri-pi-test-"))
        self.addCleanup(lambda: __import__("shutil").rmtree(self.root, ignore_errors=True))

    def test_profile_is_private_and_selects_matching_job_class(self):
        profile = PiProfile(gate_url="http://127.0.0.1:8091", job_class="background",
                            model="bonsai-27b", tools=("bash",),
                            runtime_dir=self.root, load_fluxibri_tools=False)
        self.addCleanup(profile.close)
        self.assertEqual(stat.S_IMODE(profile.directory.stat().st_mode), 0o700)
        self.assertEqual(stat.S_IMODE((profile.directory / "settings.json").stat().st_mode), 0o600)
        settings = json.loads((profile.directory / "settings.json").read_text())
        self.assertFalse(settings["retry"]["enabled"])
        self.assertEqual(settings["defaultTools"], ["bash"])
        config = json.loads((profile.directory / "models.json").read_text())
        self.assertEqual(config["providers"]["fluxibri-background"]["headers"]["X-Job-Class"],
                         "background")
        command = profile.command(tools=("bash",))
        self.assertIn("--mode", command)
        self.assertIn("--no-extensions", command)
        self.assertIn("--no-mcp", command)
        self.assertIn("--tools", command)
        self.assertNotIn("--print", command)

    def test_durable_session_replaces_the_ephemeral_flag(self):
        profile = PiProfile(gate_url="http://127.0.0.1:8091", job_class="interactive",
                            model="agent", runtime_dir=self.root,
                            session_id="s_001122334455",
                            session_dir=self.root / "sessions")
        self.addCleanup(profile.close)
        command = profile.command()
        self.assertIn("--session-id", command)
        self.assertIn("s_001122334455", command)
        self.assertIn("--session-dir", command)
        self.assertNotIn("--no-session", command)
        ephemeral = PiProfile(gate_url="http://127.0.0.1:8091",
                              job_class="interactive", model="agent",
                              runtime_dir=self.root)
        self.addCleanup(ephemeral.close)
        self.assertIn("--no-session", ephemeral.command())

    def test_profile_rejects_a_class_mismatched_provider(self):
        with self.assertRaisesRegex(ValueError, "X-Job-Class"):
            PiProfile(gate_url="http://127.0.0.1:8091", job_class="interactive",
                      provider="fluxibri-background", model="agent",
                      runtime_dir=self.root)


class PiRpcSessionTests(unittest.TestCase):
    def setUp(self):
        self.root = Path(tempfile.mkdtemp(prefix="fluxibri-pi-rpc-test-"))
        self.addCleanup(lambda: __import__("shutil").rmtree(self.root, ignore_errors=True))
        self.script = self.root / "pi-stub.py"
        self.log = self.root / "rpc.jsonl"
        self.script.write_text(textwrap.dedent("""\
            #!/usr/bin/env python3
            import json, os, sys, time
            log = os.environ["FAKE_PI_LOG"]
            def emit(obj):
                print(json.dumps(obj), flush=True)
            for line in sys.stdin:
                request = json.loads(line)
                with open(log, "a", encoding="utf-8") as f:
                    f.write(json.dumps(request) + "\\n")
                if request["type"] == "set_auto_retry":
                    emit({"type": "response", "id": request["id"], "success": True})
                elif request["type"] == "set_model":
                    emit({"type": "response", "id": request["id"], "success": True,
                          "data": {"provider": request["provider"],
                                   "id": request["modelId"]}})
                elif request["type"] == "prompt":
                    if os.environ.get("FAKE_PI_STATUS") == "503":
                        with open(os.environ["FLUXIBRI_PI_RESPONSE_FILE"], "w") as f:
                            json.dump({"status": 503, "retry_after": "3600"}, f)
                        emit({"type": "message_end", "message": {
                            "role": "assistant", "content": "refused",
                            "stopReason": "error", "errorMessage": "gate refused"}})
                    else:
                        with open(os.environ["FLUXIBRI_PI_RESPONSE_FILE"], "w") as f:
                            json.dump({"status": 200, "model": "gate-served",
                                       "request_id": "r_live"}, f)
                        emit({"type": "message_end", "message": {
                            "role": "assistant", "content": [{"type": "text", "text": "local answer"}],
                            "stopReason": "stop"}})
                    emit({"type": "agent_settled", "aborted": False})
                    emit({"type": "response", "id": request["id"], "success": True})
            """))
        self.script.chmod(0o700)
        self.previous_log = os.environ.get("FAKE_PI_LOG")
        os.environ["FAKE_PI_LOG"] = str(self.log)
        self.addCleanup(self._restore_env)

    def _restore_env(self):
        if self.previous_log is None:
            os.environ.pop("FAKE_PI_LOG", None)
        else:
            os.environ["FAKE_PI_LOG"] = self.previous_log
        os.environ.pop("FAKE_PI_STATUS", None)

    def session(self, **kwargs):
        return PiRpcSession(gate_url="http://127.0.0.1:8091", job_class="interactive",
                            model="agent", binary=str(self.script), runtime_dir=self.root,
                            load_fluxibri_tools=False, timeout=3, **kwargs)

    def test_disables_retries_waits_for_settlement_and_cleans_up(self):
        events = []
        with self.session() as session:
            directory = session.profile.directory
            result = session.prompt("hello", on_event=events.append)
            process = session.process
        self.assertEqual(result["text"], "local answer")
        # The return channel from the gate travels with the answer.
        self.assertEqual(result["served_model"], "gate-served")
        self.assertEqual(result["request_id"], "r_live")
        self.assertTrue(any(event.get("type") == "agent_settled" for event in events))
        requests = [json.loads(line) for line in self.log.read_text().splitlines()]
        retry = next(request for request in requests if request["type"] == "set_auto_retry")
        self.assertIs(retry["enabled"], False)
        self.assertEqual([r["type"] for r in requests].count("prompt"), 1)
        self.assertIsNotNone(process.poll())
        self.assertFalse(directory.exists())

    def test_required_tier_marker_and_model_switch_are_rpc_contract(self):
        with self.session() as session:
            session.prompt("hello", required_tier="large", tool_budget=2)
            switched = session.set_model("fluxibri", "gemma4-e2b")
            with self.assertRaises(ValueError):
                session.prompt("hello", required_tier="riesig")
            with self.assertRaises(ValueError):
                session.prompt("hello", tool_budget=99)
        self.assertEqual(switched["id"], "gemma4-e2b")
        requests = [json.loads(line) for line in self.log.read_text().splitlines()]
        prompt = next(r for r in requests if r["type"] == "prompt")
        self.assertIn("[fluxibri-required-tier:large]\n", prompt["message"])
        self.assertTrue(prompt["message"].startswith("[fluxibri-tool-budget:2]\n"))
        self.assertTrue(prompt["message"].endswith("\nhello"))
        switch = next(r for r in requests if r["type"] == "set_model")
        self.assertEqual((switch["provider"], switch["modelId"]),
                         ("fluxibri", "gemma4-e2b"))

    def test_propagates_gate_retry_after_without_another_prompt(self):
        os.environ["FAKE_PI_STATUS"] = "503"
        with self.session() as session:
            with self.assertRaises(PiError) as caught:
                session.prompt("do not retry")
            self.assertEqual(caught.exception.status, 503)
            self.assertEqual(caught.exception.retry_after, "3600")
        requests = [json.loads(line) for line in self.log.read_text().splitlines()]
        self.assertEqual([r["type"] for r in requests].count("prompt"), 1)


class PiToolBridgeTests(unittest.TestCase):
    def setUp(self):
        self.root = Path(tempfile.mkdtemp(prefix="fluxibri-tool-test-"))
        self.addCleanup(lambda: __import__("shutil").rmtree(self.root, ignore_errors=True))
        self.path = self.root / "tools.sock"
        self.calls = []
        self.bridge = PiToolBridge(
            self.path, lambda name, args, heard: self.calls.append((name, args, heard)) or "ok")
        self.bridge.start()
        self.addCleanup(self.bridge.close)

    def request(self, payload):
        import socket
        with socket.socket(socket.AF_UNIX, socket.SOCK_STREAM) as conn:
            conn.settimeout(2)
            conn.connect(str(self.path))
            conn.sendall(payload)
            data = bytearray()
            while b"\n" not in data:
                chunk = conn.recv(4096)
                if not chunk:
                    break
                data.extend(chunk)
        return json.loads(bytes(data).split(b"\n", 1)[0])

    def test_socket_is_private_and_tool_call_is_forwarded(self):
        self.assertEqual(stat.S_IMODE(self.path.stat().st_mode), 0o600)
        result = self.request(b'{"name":"memory_search","args":{"query":"x"},"heard":"hello"}\n')
        self.assertEqual(result["result"], "ok")
        self.assertEqual(self.calls, [("memory_search", {"query": "x"}, "hello")])

    def test_unknown_tool_is_rejected_at_the_bridge(self):
        result = self.request(b'{"name":"shell","args":{}}\n')
        self.assertTrue(result["is_error"])
        self.assertEqual(self.calls, [])

    def test_oversized_request_is_rejected(self):
        payload = b'{"name":"note_write","args":{"text":"' + b"x" * (128 * 1024) + b'"}}\n'
        result = self.request(payload)
        self.assertTrue(result["is_error"])
        self.assertEqual(self.calls, [])


class ToolCatalogSyncTest(unittest.TestCase):
    def test_pi_extension_registers_every_catalog_tool(self):
        root = Path(__file__).resolve().parents[1]
        specs = json.loads(
            (root / "fluxibri" / "tools.json").read_text(encoding="utf-8"))
        extension = (root / "harness" / "pi" / "fluxibri-tools.ts").read_text(
            encoding="utf-8")
        registered = set(re.findall(r'tool\("([a-z_]+)"', extension))
        self.assertEqual({spec["name"] for spec in specs}, registered)

    def test_tool_round_budget_is_a_parameter_not_a_constant(self):
        root = Path(__file__).resolve().parents[1]
        extension = (root / "harness" / "pi" / "fluxibri-tools.ts").read_text(
            encoding="utf-8")
        self.assertIn("FLUXIBRI_PI_TOOL_ROUNDS", extension)
        self.assertIn("toolRounds >= maxToolRounds", extension)
        ask = (root / "harness" / "ask.py").read_text(encoding="utf-8")
        self.assertIn('FLUXIBRI_PI_TOOL_ROUNDS", "3"', ask)

    def test_required_tier_becomes_a_per_turn_gate_header(self):
        root = Path(__file__).resolve().parents[1]
        extension = (root / "harness" / "pi" / "fluxibri-tools.ts").read_text(
            encoding="utf-8")
        self.assertIn("fluxibri-required-tier", extension)
        self.assertIn('event.headers["X-Required-Tier"] = requiredTier', extension)
        self.assertIn("fluxibri-tool-budget", extension)

    def test_a_successful_forced_tool_releases_one_follow_up_round(self):
        # A forced voice turn must be able to search AND write the note.
        root = Path(__file__).resolve().parents[1]
        extension = (root / "harness" / "pi" / "fluxibri-tools.ts").read_text(
            encoding="utf-8")
        self.assertIn("event.toolName === forcedTool && !event.isError", extension)
        self.assertIn(
            "maxToolRounds = Math.max(maxToolRounds, toolRounds + 1)", extension)
        # the extra round belongs to that turn, not to the rest of the session
        self.assertIn("maxToolRounds = configuredToolRounds", extension)


if __name__ == "__main__":
    unittest.main()
