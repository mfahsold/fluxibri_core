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

    def test_recommend_device_prefers_fluxibri_server_then_pi(self):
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

    def test_remote_dry_run_does_not_spawn_ssh(self):
        buf = io.StringIO()
        with mock.patch("subprocess.run") as run_mock, redirect_stdout(buf):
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

    def test_local_dry_run_warns_and_does_not_spawn_docker(self):
        buf = io.StringIO()
        with mock.patch("subprocess.run") as run_mock, \
             mock.patch("platform.system", return_value="Darwin"), \
             redirect_stdout(buf):
            rc = inst.main(["--local", "--dry-run", "--yes"])
        self.assertEqual(rc, 0)
        run_mock.assert_not_called()
        out = buf.getvalue()
        self.assertIn("lokaler Dry-Run", out)
        self.assertIn("Docker Desktop", out)


if __name__ == "__main__":
    unittest.main()
