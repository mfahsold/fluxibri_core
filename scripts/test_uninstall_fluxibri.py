import os
import stat
import sys
import tempfile
import unittest
from pathlib import Path

SCRIPTS = Path(__file__).resolve().parent
if str(SCRIPTS) not in sys.path:
    sys.path.insert(0, str(SCRIPTS))

import uninstall_fluxibri as uf


class UninstallFluxibriTest(unittest.TestCase):
    def test_clutter_detection(self):
        self.assertTrue(uf.is_clutter_file("powergate.env.bak-20261225"))
        self.assertTrue(uf.is_clutter_file("config.json.before-neutral"))
        self.assertFalse(uf.is_clutter_file("powergate.env"))
        self.assertFalse(uf.is_clutter_file("hosts.json"))

    def test_build_remote_cleanup_uses_sudo_for_pi_root_owned_tree(self):
        prof = {
            "device": "pi",
            "root": "$HOME/fluxibri_core",
            "scope": "system",
            "sudo": True,
            "units": ["deploy/hosts/pi5/npu-vision.service:npu-vision.service"],
        }
        cmd = uf.build_remote_cleanup_command(prof)
        self.assertIn("sudo -n systemctl disable --now npu-vision.service", cmd)
        self.assertIn("sudo -n rm -rf $HOME/fluxibri_core", cmd)
        self.assertNotIn("models", cmd)

    def test_build_remote_cleanup_user_scope_instances(self):
        prof = {
            "device": "t14s",
            "root": "$HOME/fluxibri_core",
            "scope": "user",
            "sudo": False,
            "units": [
                "deploy/hosts/t14s/fluxibri-cdsprpcd.service:fluxibri-cdsprpcd.service",
                "deploy/templates/fluxibri-worker@.service:fluxibri-worker@.service",
            ],
            "worker_instances": ["lfm3", "npu-8b"],
        }
        cmd = uf.build_remote_cleanup_command(prof)
        self.assertIn("fluxibri-worker@lfm3.service", cmd)
        self.assertIn("fluxibri-worker@npu-8b.service", cmd)
        self.assertNotIn("disable --now fluxibri-worker@.service", cmd)
        self.assertIn("rm -rf $HOME/fluxibri_core", cmd)

    def test_create_backup_copies_config_and_plists_with_0700(self):
        with tempfile.TemporaryDirectory() as tmp:
            base = Path(tmp)
            fx = base / ".fluxibri"
            la = base / "LaunchAgents"
            bk_root = base / "backups"
            fx.mkdir()
            la.mkdir()
            (fx / "config.json").write_text("{}", encoding="utf-8")
            (fx / "session.sock").write_text("", encoding="utf-8")
            (la / "com.fluxibri.powergate.plist").write_text("<plist/>", encoding="utf-8")

            dest = uf.create_backup(fluxibri_dir=fx, launch_agents_dir=la, backup_root=bk_root)
            self.assertEqual(stat.S_IMODE(os.stat(dest).st_mode), 0o700)
            self.assertTrue((dest / "fluxibri" / "config.json").is_file())
            self.assertFalse((dest / "fluxibri" / "session.sock").exists())
            self.assertTrue((dest / "LaunchAgents" / "com.fluxibri.powergate.plist").is_file())


if __name__ == "__main__":
    unittest.main()
