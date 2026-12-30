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

    def test_rejects_unsafe_root_unit_and_ssh_target(self):
        for bad_root in ("/", "/etc", "/opt", "$HOME", "$HOME/", "$HOME/../etc", "$HOME/a;rm -rf /", "relative/dir"):
            with self.subTest(root=bad_root), self.assertRaises(ValueError):
                uf.build_remote_cleanup_command({"root": bad_root, "scope": "user", "units": []})
        for bad_unit in ("foo;rm -rf /.service", "../evil.service", "not-a-unit"):
            with self.subTest(unit=bad_unit), self.assertRaises(ValueError):
                uf.build_remote_cleanup_command({"root": "$HOME/fluxibri_core", "scope": "user", "units": [f"src:{bad_unit}"]})
        with self.assertRaises(ValueError):
            uf.build_remote_cleanup_command({
                "root": "$HOME/fluxibri_core", "scope": "user",
                "units": [], "worker_instances": ["ok;whoami"],
            })

        from unittest import mock
        with mock.patch("uninstall_fluxibri.subprocess.run") as run:
            rc = uf.uninstall_remote_nodes(
                ["pi"],
                hosts={"pi": "-oProxyCommand=evil"},
                profiles={"pi": {"root": "$HOME/fluxibri_core", "scope": "user", "units": []}},
            )
        self.assertEqual(rc, 1)
        run.assert_not_called()

    def test_uninstall_local_removes_local_bin_and_checks_bundle_ownership(self):
        from unittest import mock
        with tempfile.TemporaryDirectory() as tmp:
            home = Path(tmp)
            la = home / "Library" / "LaunchAgents"
            fx = home / ".fluxibri"
            local_bin = home / ".local" / "bin"
            old_bin = home / "bin"
            app = home / "Applications" / "Fluxibri.app"
            for d in (la, fx, local_bin, old_bin, app / "Contents"):
                d.mkdir(parents=True)
            (local_bin / "fluxibri").write_text("#!/bin/sh\n", encoding="utf-8")
            (old_bin / "fluxibri").write_text("unrelated", encoding="utf-8")
            (app / "Contents" / "Info.plist").write_text("<plist/>", encoding="utf-8")
            zshrc = home / ".zshrc"
            zshrc.write_text("# keep\n\n# Added by Fluxibri\nexport PATH=\"$HOME/.local/bin:$PATH\"\n", encoding="utf-8")

            with mock.patch("uninstall_fluxibri.subprocess.run"), \
                    mock.patch("uninstall_fluxibri.owns_bundle", return_value=False):
                uf.uninstall_local(launch_agents_dir=la, fluxibri_dir=fx, home_dir=home)
            self.assertFalse((local_bin / "fluxibri").exists())
            self.assertTrue((old_bin / "fluxibri").exists())
            self.assertTrue(app.exists())
            self.assertEqual(zshrc.read_text(encoding="utf-8"), "# keep\n")

            with mock.patch("uninstall_fluxibri.subprocess.run"), \
                    mock.patch("uninstall_fluxibri.owns_bundle", return_value=True):
                uf.uninstall_local(launch_agents_dir=la, fluxibri_dir=fx, home_dir=home)
            self.assertFalse(app.exists())


if __name__ == "__main__":
    unittest.main()
