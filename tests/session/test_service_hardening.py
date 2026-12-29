"""Focused security, bounded-input, and resource-hygiene tests."""

from __future__ import annotations

import ast
import importlib.util
import json
import os
from pathlib import Path
import socket
import stat
import sys
import tempfile
import threading
import unittest
from unittest import mock

from fluxibri import config as fluxibri_config
from fluxibri.domain import Conversation, Session, SessionKind
from fluxibri.edgeever_bridge import (
    EdgeEverClient,
    EdgeEverError,
    _write_login_file,
    load_edgeever_config,
)
from fluxibri.service import SessionService
from fluxibri.store import MAX_SESSION_RECORDS, SessionStore
from fluxibri import tools as fluxibri_tools
from fluxibri.voice_runtime import VoiceRuntime

ROOT = Path(__file__).resolve().parents[2]


class ServiceLocksEvictionTests(unittest.TestCase):
    def test_pruned_sessions_evict_locks_and_stay_bounded(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            service = SessionService(root, runtime_dir=root / "runtime")
            self.addCleanup(service.shutdown)
            created_ids = []
            total = MAX_SESSION_RECORDS + 15
            for _ in range(total):
                row = service.create_session(kind="text")
                sid = row["id"]
                created_ids.append(sid)
                service.end(sid)
            # Trigger one more create/prune so all excess terminal sessions are pruned.
            tail = service.create_session(kind="text")["id"]
            service.end(tail)

            self.assertLessEqual(len(service._sessions), MAX_SESSION_RECORDS)
            self.assertLessEqual(len(service._locks), MAX_SESSION_RECORDS)
            self.assertTrue(set(service._locks).issubset(set(service._sessions)))
            pruned_ids = set(created_ids) - set(service._sessions)
            self.assertGreaterEqual(len(pruned_ids), 15)
            for pruned_id in pruned_ids:
                self.assertNotIn(pruned_id, service._locks)

    def test_cleanup_evicts_orphan_lock_when_session_absent(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            service = SessionService(root, runtime_dir=root / "runtime")
            self.addCleanup(service.shutdown)
            service._lock_for("s_000000000000")
            self.assertIn("s_000000000000", service._locks)
            service._cleanup("s_000000000000", release=False)
            self.assertNotIn("s_000000000000", service._locks)


class VoiceRuntimeStartupCleanupTests(unittest.TestCase):
    def _profile(self, root: Path) -> dict:
        cfg = fluxibri_config.default_config()
        profile = fluxibri_config.resolve(cfg)
        profile["session_id"] = "s_testcleanup1"
        profile["state_dir"] = str(root / "state")
        profile["control_socket"] = str(root / "control.sock")
        return profile

    def test_start_closes_log_handle_and_cleans_process_on_early_exit(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            runtime = VoiceRuntime(root, root / "voice.sock", self._profile(root), grant_id="g_1")
            exited_proc = mock.Mock()
            exited_proc.poll.return_value = 7
            exited_proc.returncode = 7
            log_path = root / "voice.log"
            with mock.patch("fluxibri.network.voice_runtime", return_value=runtime.profile["runtime"]), \
                    mock.patch("fluxibri.voice_runtime.subprocess.Popen", return_value=exited_proc), \
                    mock.patch.dict(os.environ, {"FLUXIBRI_VOICE_LOG": str(log_path)}):
                with self.assertRaises(RuntimeError):
                    runtime.start(timeout=0.5)
            self.assertIsNone(runtime.process)
            self.assertIsNone(runtime._log_handle)

    def test_start_terminates_process_and_closes_log_handle_on_timeout(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            runtime = VoiceRuntime(root, root / "voice.sock", self._profile(root), grant_id="g_2")
            hanging_proc = mock.Mock()
            hanging_proc.poll.return_value = None
            hanging_proc.pid = None  # force terminate() path without touching real PIDs
            log_path = root / "voice.log"
            with mock.patch("fluxibri.network.voice_runtime", return_value=runtime.profile["runtime"]), \
                    mock.patch("fluxibri.voice_runtime.subprocess.Popen", return_value=hanging_proc), \
                    mock.patch.dict(os.environ, {"FLUXIBRI_VOICE_LOG": str(log_path)}):
                with self.assertRaises(TimeoutError):
                    runtime.start(timeout=0.05)
            hanging_proc.terminate.assert_called_once()
            hanging_proc.wait.assert_called()
            self.assertIsNone(runtime.process)
            self.assertIsNone(runtime._log_handle)


class AtomicPrivateFileAndSchemeTests(unittest.TestCase):
    def test_session_store_creates_0600_temp_before_replace(self):
        with tempfile.TemporaryDirectory() as tmp:
            store = SessionStore(Path(tmp))
            session = Session(
                conversation=Conversation(
                    id="s_abcdef012345",
                    kind=SessionKind.TEXT,
                    profile={},
                )
            )
            seen_modes = []
            real_replace = os.replace

            def spy_replace(src, dst):
                seen_modes.append(stat.S_IMODE(os.stat(src).st_mode))
                return real_replace(src, dst)

            with mock.patch("fluxibri.store.os.replace", side_effect=spy_replace):
                self.assertTrue(store.save(session))
            self.assertEqual(seen_modes, [0o600])
            self.assertEqual(stat.S_IMODE(os.stat(store.record_path(session.id)).st_mode), 0o600)

    def test_edgeever_login_and_installer_config_create_0600_temp_before_replace(self):
        from scripts import install_edgeever as inst

        with tempfile.TemporaryDirectory() as tmp:
            login_path = Path(tmp) / "edgeever.login.json"
            cfg_path = Path(tmp) / "edgeever.json"
            seen_modes = []
            real_replace = os.replace

            def spy_replace(src, dst):
                seen_modes.append(stat.S_IMODE(os.stat(src).st_mode))
                return real_replace(src, dst)

            with mock.patch("fluxibri.edgeever_bridge.os.replace", side_effect=spy_replace), \
                    mock.patch.object(inst.os, "replace", side_effect=spy_replace):
                _write_login_file("admin", "pw-secret", login_path)
                inst.write_edgeever_config(
                    url="http://127.0.0.1:8787", token="tok-1", path=cfg_path
                )
            self.assertEqual(seen_modes, [0o600, 0o600])
            self.assertEqual(stat.S_IMODE(os.stat(login_path).st_mode), 0o600)
            self.assertEqual(stat.S_IMODE(os.stat(cfg_path).st_mode), 0o600)

    def test_edgeever_config_rejects_non_http_schemes(self):
        for bad_url in ("file:///etc/passwd", "ftp://example.local/mcp", "javascript:alert(1)", "http://"):
            with self.subTest(bad_url=bad_url):
                with mock.patch.dict(
                    os.environ,
                    {"EDGEEVER_URL": bad_url, "EDGEEVER_TOKEN": "tok", "FLUXIBRI_EDGEEVER": "1"},
                    clear=False,
                ):
                    self.assertIsNone(load_edgeever_config())
                with tempfile.TemporaryDirectory() as tmp:
                    cfg_path = Path(tmp) / "edgeever.json"
                    cfg_path.write_text(
                        json.dumps({"url": bad_url, "token": "tok", "enabled": True}),
                        encoding="utf-8",
                    )
                    with mock.patch.dict(
                        os.environ,
                        {"EDGEEVER_URL": "", "EDGEEVER_TOKEN": "", "FLUXIBRI_EDGEEVER": "1"},
                        clear=False,
                    ):
                        self.assertIsNone(load_edgeever_config(cfg_path))
                with self.assertRaises(EdgeEverError):
                    EdgeEverClient._urllib_post(bad_url, {"jsonrpc": "2.0"}, {}, 1.0)


class BoundedToolsAndWorkerHttpTests(unittest.TestCase):
    def test_tools_caps_oversized_bing_and_wikipedia_responses(self):
        class OversizedResp:
            def read(self, n=-1):
                cap = fluxibri_tools.MAX_SEARCH_RESPONSE_BYTES + 1
                return b"x" * (cap if n < 0 else n)

            def __enter__(self):
                return self

            def __exit__(self, *_exc):
                return False

        with mock.patch.object(fluxibri_tools, "searxng_url", return_value=""), \
                mock.patch("urllib.request.urlopen", return_value=OversizedResp()):
            self.assertEqual(fluxibri_tools.web_search("Wetter Hamburg"), "suche: unlesbare antwort")
            self.assertEqual(fluxibri_tools.wikipedia_search("Hamburg"), "")

    def test_apple_text_handler_rejects_bad_and_oversized_content_length(self):
        from http.server import ThreadingHTTPServer

        spec = importlib.util.spec_from_file_location(
            "apple_text_server_mod", ROOT / "workers" / "apple-text" / "server.py"
        )
        mod = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(mod)

        self.assertEqual(mod.Handler.timeout, 60.0)
        self.assertEqual(mod.MAX_BODY_BYTES, 32 * 1024 * 1024)

        server = ThreadingHTTPServer(("127.0.0.1", 0), mod.Handler)
        server.daemon_threads = True
        thread = threading.Thread(target=server.serve_forever, kwargs={"poll_interval": 0.02}, daemon=True)
        thread.start()
        self.addCleanup(lambda: (server.shutdown(), server.server_close(), thread.join(timeout=2)))
        port = server.server_address[1]

        for raw_len, expected in (("not-a-number", b"400"), (str(mod.MAX_BODY_BYTES + 1), b"413")):
            with self.subTest(raw_len=raw_len), socket.create_connection(("127.0.0.1", port), timeout=5) as conn:
                req = (
                    "POST /v1/chat/completions HTTP/1.1\r\n"
                    "Host: 127.0.0.1\r\n"
                    f"Content-Length: {raw_len}\r\n"
                    "Connection: close\r\n\r\n"
                ).encode("ascii")
                conn.sendall(req)
                reply = conn.recv(4096)
                self.assertIn(expected, reply)

    def test_pi_tts_handler_guards_content_length_and_body_cap(self):
        from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

        source = (ROOT / "deploy" / "hosts" / "pi5" / "pi-tts.py").read_text(encoding="utf-8")
        tree = ast.parse(source)
        wanted_nodes = [
            node for node in tree.body
            if (isinstance(node, ast.Assign) and any(
                isinstance(t, ast.Name) and t.id in ("MAX_BODY_BYTES", "CLIENT_TIMEOUT_S")
                for t in node.targets
            )) or (isinstance(node, ast.ClassDef) and node.name == "Handler")
        ]
        ns = {
            "BaseHTTPRequestHandler": BaseHTTPRequestHandler,
            "VOICES": {"DE-F": 0},
            "VERSION": {"code": "v0.1.2"},
            "json": json,
            "socket": socket,
            "sys": sys,
            "synth": lambda *_a: b"RIFF",
        }
        exec(compile(ast.Module(body=wanted_nodes, type_ignores=[]), "pi-tts.py", "exec"), ns)
        handler_cls = ns["Handler"]
        self.assertEqual(ns["MAX_BODY_BYTES"], 16 * 1024 * 1024)
        self.assertEqual(handler_cls.timeout, 30.0)

        server = ThreadingHTTPServer(("127.0.0.1", 0), handler_cls)
        server.daemon_threads = True
        thread = threading.Thread(target=server.serve_forever, kwargs={"poll_interval": 0.02}, daemon=True)
        thread.start()
        self.addCleanup(lambda: (server.shutdown(), server.server_close(), thread.join(timeout=2)))
        port = server.server_address[1]

        cases = [
            ("POST /tts HTTP/1.1\r\nHost: 127.0.0.1\r\nConnection: close\r\n\r\n", b"400"),
            ("POST /tts HTTP/1.1\r\nHost: 127.0.0.1\r\nContent-Length: nope\r\nConnection: close\r\n\r\n", b"400"),
            (
                f"POST /tts HTTP/1.1\r\nHost: 127.0.0.1\r\nContent-Length: {ns['MAX_BODY_BYTES'] + 1}\r\nConnection: close\r\n\r\n",
                b"413",
            ),
        ]
        for raw_req, expected in cases:
            with self.subTest(expected=expected), socket.create_connection(("127.0.0.1", port), timeout=5) as conn:
                conn.sendall(raw_req.encode("ascii"))
                reply = conn.recv(4096)
                self.assertIn(expected, reply)


class UiContractPassThroughTests(unittest.TestCase):
    def test_workspace_power_forwards_burst_verdict_and_drops_extras(self):
        from fluxibri.power import workspace_power

        projected = workspace_power({
            "reachable": True,
            "mode": "on",
            "source": "exporter",
            "burst": {"allowed": True, "min_surplus_w": 500.0, "internal": "drop"},
        })
        self.assertEqual(projected["burst"], {"allowed": True, "min_surplus_w": 500.0})

        without_burst = workspace_power({"reachable": True, "mode": "on"})
        self.assertNotIn("burst", without_burst)

    def test_models_inventory_forwards_declarative_channel_metadata(self):
        import io
        from fluxibri import models_ctl

        live_channels = {
            "channels": [
                {
                    "name": "rocm",
                    "capability": "text",
                    "energy_class": "burst",
                    "host_group": "gpu",
                    "base": "http://127.0.0.1:8188/v1",
                    "models": ["qwen-9b"],
                    "draw_w": 45.0,
                    "context_window": 16384,
                    "max_inflight": 2,
                    "on_demand": False,
                    "backend_running": True,
                    "family": "qwen",
                    "accelerator": "gpu",
                    "size_class": "medium",
                },
                {
                    "name": "legacy",
                    "capability": "text",
                    "energy_class": "base",
                    "host_group": "local",
                    "base": "http://127.0.0.1:8090/v1",
                    "models": ["tiny"],
                    "draw_w": 15.0,
                },
            ]
        }

        class _FakeResp(io.BytesIO):
            def __init__(self, payload):
                super().__init__(json.dumps(payload).encode("utf-8"))
                self.status = 200
                self.headers = {"Content-Type": "application/json"}

            def __enter__(self):
                return self

            def __exit__(self, *_exc):
                self.close()

        class _FakeOpener:
            def open(self, req, timeout=5.0):
                url = req.full_url if hasattr(req, "full_url") else str(req)
                if url.endswith("/channels"):
                    return _FakeResp(live_channels)
                return _FakeResp({"mode": "on", "decision": {"allowed": True}})

        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            inv = models_ctl.collect_inventory(
                gate_url="http://127.0.0.1:8091",
                env_path=root / "absent.env",
                config_path=root / "absent.json",
                plist_dir=root / "plists",
                backup_dir=root / "backups",
                hf_cache_dir=root / "hf",
                opener=_FakeOpener(),
            )
        by_name = {ch["name"]: ch for ch in inv["channels"]}
        self.assertEqual(by_name["rocm"]["family"], "qwen")
        self.assertEqual(by_name["rocm"]["accelerator"], "gpu")
        self.assertEqual(by_name["rocm"]["size_class"], "medium")
        for key in ("family", "accelerator", "size_class"):
            self.assertNotIn(key, by_name["legacy"])


if __name__ == "__main__":
    unittest.main()
