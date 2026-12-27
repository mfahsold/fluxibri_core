import json
import os
import stat
import sys
import tempfile
import unittest
from pathlib import Path

SCRIPTS = Path(__file__).resolve().parent
if str(SCRIPTS) not in sys.path:
    sys.path.insert(0, str(SCRIPTS))

import onboard_node as ob


class OnboardNodeTest(unittest.TestCase):
    def test_discover_profiles_finds_repo_hosts_and_declarative_roles(self):
        profiles = {p.device: p for p in ob.discover_profiles()}
        self.assertIn("fluxibri-server", profiles)
        self.assertIn("pi", profiles)
        self.assertIn("jetson", profiles)
        self.assertIn("ROCm", profiles["fluxibri-server"].role)
        self.assertIn("Hexagon", profiles["t14s"].role)
        self.assertFalse(hasattr(ob, "ROLE_HINTS"))

    def test_register_host_validates_and_writes_0600(self):
        with tempfile.TemporaryDirectory() as tmp:
            hosts_file = Path(tmp) / "hosts.json"
            path = ob.register_host("pi", "op@pi.example", hosts_path=hosts_file)
            self.assertEqual(path, hosts_file)
            data = json.loads(hosts_file.read_text(encoding="utf-8"))
            self.assertEqual(data, {"pi": "op@pi.example"})
            self.assertEqual(stat.S_IMODE(os.stat(hosts_file).st_mode), 0o600)

            with self.assertRaises(ValueError):
                ob.register_host("unknown-device", "op@host", hosts_path=hosts_file)
            with self.assertRaises(ValueError):
                ob.register_host("pi", "op@host; rm -rf /", hosts_path=hosts_file)

    def test_build_deploy_command(self):
        cmd = ob.build_deploy_command(
            device="fluxibri-server",
            host="op@server.example",
            dry_run=True,
            restart=True,
        )
        self.assertEqual(cmd[0], "bash")
        self.assertTrue(cmd[1].endswith("scripts/install_remote.sh"))
        self.assertIn("--device", cmd)
        self.assertIn("fluxibri-server", cmd)
        self.assertIn("--dry-run", cmd)
        self.assertIn("--restart", cmd)


if __name__ == "__main__":
    unittest.main()
