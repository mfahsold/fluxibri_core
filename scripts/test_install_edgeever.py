import io
import json
import os
import stat
import sys
import tempfile
import unittest
from contextlib import redirect_stdout
from pathlib import Path
from unittest import mock

SCRIPTS = Path(__file__).resolve().parent
if str(SCRIPTS) not in sys.path:
    sys.path.insert(0, str(SCRIPTS))

import install_edgeever as inst


class InstallEdgeEverTest(unittest.TestCase):
    def test_kernel_version_parsing_and_minimum(self):
        self.assertEqual(inst.parse_kernel_version("6.18.65+rpt-rpi-2712"), (6, 18))
        self.assertEqual(inst.parse_kernel_version("7.0.0-56-generic"), (7, 0))
        self.assertTrue(inst.is_kernel_supported("5.6.0"))
        self.assertTrue(inst.is_kernel_supported("6.18.65+rpt-rpi-2712"))
        self.assertFalse(inst.is_kernel_supported("5.4.0-190-generic"))
        self.assertFalse(inst.is_kernel_supported("unknown"))

    def test_validators(self):
        self.assertEqual(inst.validate_mem_limit("512M"), "512m")
        self.assertEqual(inst.validate_mem_limit("1g"), "1g")
        for bad in ("", "0m", "512", "512mb", "-1m", "512m;rm -rf /"):
            with self.assertRaises(ValueError):
                inst.validate_mem_limit(bad)

        self.assertEqual(inst.validate_port(8787), 8787)
        for bad_port in (0, 70000, -1):
            with self.assertRaises(ValueError):
                inst.validate_port(bad_port)

        self.assertEqual(inst.validate_version("v2.43.0"), "v2.43.0")
        with self.assertRaises(ValueError):
            inst.validate_version("v1; whoami")

        self.assertEqual(inst.validate_ssh_target("op@node.local"), "op@node.local")
        with self.assertRaises(ValueError):
            inst.validate_ssh_target("op@node; id")

        self.assertEqual(inst.validate_bind("127.0.0.1"), "127.0.0.1")
        self.assertEqual(inst.validate_bind("0.0.0.0"), "0.0.0.0")
        self.assertEqual(inst.validate_bind("192.0.2.42"), "192.0.2.42")
        self.assertEqual(inst.validate_bind("::1"), "::1")
        self.assertEqual(inst.validate_bind("[2001:db8::10]"), "2001:db8::10")
        for bad_bind in ("", "   ", "localhost", "node.example", "0.0.0.0; id", "192.0.2.1/24", "999.1.1.1"):
            with self.assertRaises(ValueError):
                inst.validate_bind(bad_bind)

    def test_default_remote_bind_prefers_literal_ip_else_loopback(self):
        self.assertEqual(inst.default_remote_bind("op@192.0.2.42"), "192.0.2.42")
        self.assertEqual(inst.default_remote_bind("192.0.2.42"), "192.0.2.42")
        self.assertEqual(inst.default_remote_bind("op@2001:db8::10"), "2001:db8::10")
        self.assertEqual(inst.default_remote_bind("op@[2001:db8::10]"), "2001:db8::10")
        self.assertEqual(inst.default_remote_bind("op@node.example"), "127.0.0.1")
        self.assertEqual(inst.default_remote_bind("fluxibri-server"), "127.0.0.1")
        self.assertEqual(inst.default_remote_bind(""), "127.0.0.1")

    def test_recommend_device_uses_declarative_install_json_priority(self):
        self.assertFalse(hasattr(inst, "PREFERRED_DEVICES"))
        self.assertEqual(
            inst.preferred_devices(),
            ("fluxibri-server", "pi", "pi-worker", "t14s", "jetson"),
        )
        self.assertEqual(
            inst.recommend_device({"pi": "u@p", "fluxibri-server": "u@s"}),
            "fluxibri-server",
        )
        self.assertEqual(
            inst.recommend_device({"jetson": "u@j", "pi": "u@p"}),
            "pi",
        )
        self.assertIsNone(inst.recommend_device({}))

    def test_macos_docker_warning_recommends_linux_node(self):
        warn = inst.macos_docker_warning(
            system="Darwin", hosts={"fluxibri-server": "u@s"}
        )
        self.assertIn("2–4+", warn)
        self.assertIn("fluxibri-server", warn)
        self.assertEqual(inst.macos_docker_warning(system="Linux", hosts={}), "")

    def test_render_env_contains_memory_limit_and_password(self):
        env = inst.render_env(
            password="secret-value",
            bind="0.0.0.0",
            port=8787,
            mem_limit="512M",
            version="v2.43.0",
        )
        self.assertIn("EDGE_EVER_BIND=0.0.0.0\n", env)
        self.assertIn("EDGE_EVER_PORT=8787\n", env)
        self.assertIn("EDGE_EVER_MEM_LIMIT=512m\n", env)
        self.assertIn("EDGE_EVER_AUTH_PASSWORD=secret-value\n", env)

    def test_write_edgeever_config_sets_0600(self):
        with tempfile.TemporaryDirectory() as tmp:
            cfg = Path(tmp) / "edgeever.json"
            inst.write_edgeever_config(
                url="http://example.local:8787/",
                token="tok_scoped",
                notebook="Fluxibri Workspace",
                path=cfg,
            )
            data = json.loads(cfg.read_text(encoding="utf-8"))
            self.assertEqual(data["url"], "http://example.local:8787")
            self.assertEqual(data["token"], "tok_scoped")
            self.assertTrue(data["enabled"])
            mode = stat.S_IMODE(os.stat(cfg).st_mode)
            self.assertEqual(mode, 0o600)

    def test_parse_probe_output(self):
        sample = "\n".join([
            "OS=Linux",
            "KERNEL=7.0.0-56-generic",
            "ARCH=x86_64",
            "MEM_AVAIL_MB=42179",
            "DISK_AVAIL_GB=1740.5",
            "DOCKER=0",
            "COMPOSE=0",
            "DAEMON=0",
        ])
        probe = inst.parse_probe_output(sample)
        self.assertTrue(probe.ok)
        self.assertEqual(probe.os_name, "Linux")
        self.assertEqual(probe.mem_avail_mb, 42179)
        self.assertFalse(probe.has_docker)

    def test_store_login_and_report_never_prints_password(self):
        buf = io.StringIO()
        with mock.patch.object(inst, "save_edgeever_login", return_value="keychain") as save_mock, \
             redirect_stdout(buf):
            inst._store_login_and_report("admin", "very-secret-pw")
        save_mock.assert_called_once_with("admin", "very-secret-pw")
        out = buf.getvalue()
        self.assertIn("macOS-Schlüsselbund", out)
        self.assertIn("Login kopieren", out)
        self.assertNotIn("very-secret-pw", out)

        buf_dry = io.StringIO()
        with mock.patch.object(inst, "save_edgeever_login") as save_mock, \
             redirect_stdout(buf_dry):
            inst._store_login_and_report("admin", "very-secret-pw", dry_run=True)
        save_mock.assert_not_called()
        self.assertIn("dry-run", buf_dry.getvalue())
        self.assertNotIn("very-secret-pw", buf_dry.getvalue())

    def test_remote_dry_run_does_not_spawn_ssh(self):
        buf = io.StringIO()
        with tempfile.TemporaryDirectory() as tmp, \
             mock.patch.object(inst, "DEFAULT_CONFIG_PATH", Path(tmp) / "edgeever.json"), \
             mock.patch.object(inst, "load_hosts", return_value={}), \
             mock.patch("subprocess.run") as run_mock, redirect_stdout(buf):
            rc = inst.main([
                "--device", "fluxibri-server",
                "--host", "op@node.example",
                "--memory-limit", "384m",
                "--dry-run",
                "--yes",
            ])
        self.assertEqual(rc, 0)
        run_mock.assert_not_called()
        out = buf.getvalue()
        self.assertIn("Dry-Run", out)
        self.assertIn("mem_limit=384m", out)
        self.assertIn("bind=127.0.0.1", out)
        self.assertNotIn("bind=0.0.0.0", out)

    def test_remote_dry_run_binds_literal_host_ip_by_default_and_honors_explicit_bind(self):
        with tempfile.TemporaryDirectory() as tmp, \
             mock.patch.object(inst, "DEFAULT_CONFIG_PATH", Path(tmp) / "edgeever.json"), \
             mock.patch.object(inst, "load_hosts", return_value={}):
            buf = io.StringIO()
            with mock.patch("subprocess.run") as run_mock, redirect_stdout(buf):
                rc = inst.main([
                    "--device", "fluxibri-server",
                    "--host", "op@192.0.2.42",
                    "--dry-run",
                    "--yes",
                ])
            self.assertEqual(rc, 0)
            run_mock.assert_not_called()
            out = buf.getvalue()
            self.assertIn("bind=192.0.2.42", out)
            self.assertNotIn("bind=0.0.0.0", out)

            buf_override = io.StringIO()
            with mock.patch("subprocess.run") as run_mock, redirect_stdout(buf_override):
                rc = inst.main([
                    "--device", "fluxibri-server",
                    "--host", "op@192.0.2.42",
                    "--bind", "0.0.0.0",
                    "--dry-run",
                    "--yes",
                ])
            self.assertEqual(rc, 0)
            run_mock.assert_not_called()
            self.assertIn("bind=0.0.0.0", buf_override.getvalue())

    def test_invalid_bind_cli_flag_exits_with_code_2(self):
        err_buf = io.StringIO()
        with mock.patch("subprocess.run") as run_mock, \
             mock.patch("sys.stderr", err_buf):
            rc = inst.main([
                "--device", "fluxibri-server",
                "--host", "op@192.0.2.42",
                "--bind", "not-an-ip",
                "--dry-run",
                "--yes",
            ])
        self.assertEqual(rc, 2)
        run_mock.assert_not_called()
        self.assertIn("invalid bind address", err_buf.getvalue())

    def test_local_dry_run_warns_and_does_not_spawn_docker(self):
        buf = io.StringIO()
        with tempfile.TemporaryDirectory() as tmp, \
             mock.patch.object(inst, "DEFAULT_CONFIG_PATH", Path(tmp) / "edgeever.json"), \
             mock.patch.object(inst, "load_hosts", return_value={}), \
             mock.patch("subprocess.run") as run_mock, \
             mock.patch("platform.system", return_value="Darwin"), \
             redirect_stdout(buf):
            rc = inst.main(["--local", "--dry-run", "--yes"])
        self.assertEqual(rc, 0)
        run_mock.assert_not_called()
        out = buf.getvalue()
        self.assertIn("lokaler Dry-Run", out)
        self.assertIn("Docker Desktop", out)
        self.assertIn("bind=127.0.0.1", out)

    def test_auto_provision_mcp_creates_notebook_scoped_token_and_0600_config(self):
        calls = []

        class _FakeResp:
            def __init__(self, body):
                self._raw = json.dumps(body).encode("utf-8")
            def read(self):
                return self._raw
            def __enter__(self):
                return self
            def __exit__(self, *_exc):
                return False

        class _FakeOpener:
            def open(self, req, timeout=10.0):
                payload = json.loads(req.data.decode("utf-8")) if req.data else None
                calls.append((req.get_method(), req.full_url, payload))
                if req.full_url.endswith("/api/v1/auth/login"):
                    return _FakeResp({"authenticated": True})
                if req.full_url.endswith("/api/v1/notebooks") and req.get_method() == "GET":
                    return _FakeResp({"notebooks": []})
                if req.full_url.endswith("/api/v1/notebooks") and req.get_method() == "POST":
                    return _FakeResp({"notebook": {"id": "nb_1", "name": "Fluxibri Workspace"}})
                if req.full_url.endswith("/api/v1/api-tokens") and req.get_method() == "GET":
                    return _FakeResp({"apiTokens": []})
                if req.full_url.endswith("/api/v1/api-tokens") and req.get_method() == "POST":
                    return _FakeResp({"apiToken": {"id": "tok_1", "token": "eev_scoped_test"}})
                if req.full_url.endswith("/api/v1/auth/logout"):
                    return _FakeResp({"ok": True})
                raise AssertionError(f"unexpected call {req.full_url}")

        with tempfile.TemporaryDirectory() as tmp:
            cfg = Path(tmp) / "edgeever.json"
            out = inst.auto_provision_mcp(
                "http://node.local:8787",
                password="pw",
                notebook="Fluxibri Workspace",
                config_path=cfg,
                opener=_FakeOpener(),
            )
            self.assertEqual(out, cfg)
            saved = json.loads(cfg.read_text(encoding="utf-8"))
            self.assertEqual(saved["token"], "eev_scoped_test")
            self.assertEqual(stat.S_IMODE(os.stat(cfg).st_mode), 0o600)
        tok_call = next(p for m, u, p in calls if u.endswith("/api/v1/api-tokens") and m == "POST")
        self.assertEqual(tok_call["notebookAccess"], [{"notebookId": "nb_1", "read": True, "write": True}])
        self.assertEqual(tok_call["notebookAccessLevel"], "write")
        self.assertTrue(any(u.endswith("/api/v1/auth/logout") for _, u, _ in calls))

    def test_auto_provision_mcp_returns_none_when_mfa_required(self):
        class _FakeResp:
            def read(self):
                return b'{"mfaRequired": true}'
            def __enter__(self):
                return self
            def __exit__(self, *_exc):
                return False

        class _FakeOpener:
            def open(self, req, timeout=10.0):
                return _FakeResp()

        with tempfile.TemporaryDirectory() as tmp:
            cfg = Path(tmp) / "edgeever.json"
            self.assertIsNone(inst.auto_provision_mcp(
                "http://node.local:8787", password="pw", config_path=cfg, opener=_FakeOpener()))
            self.assertFalse(cfg.exists())


if __name__ == "__main__":
    unittest.main()
