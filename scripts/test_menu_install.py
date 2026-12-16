"""Regression checks for the menu-bar installer and macOS app discovery."""

import os
from pathlib import Path
import plistlib
import re
import shutil
import subprocess
import tempfile
import unittest
from unittest.mock import patch

import build_app as menu


class MenuInstall(unittest.TestCase):
    def test_repeat_install(self):
        def compile_fixture(target, development):
            contents = target / "Contents"
            contents.mkdir(parents=True)
            info = plistlib.loads((menu.APP / "Info.plist").read_bytes())
            if development:
                info["CFBundleIdentifier"] += ".dev"
            (contents / "Info.plist").write_bytes(plistlib.dumps(info))

        with tempfile.TemporaryDirectory(suffix=".noindex") as root:
            base = Path(root)
            build = base / "build"
            installed = base / "Applications" / "Fluxibri.app"
            dev = build / "menu.noindex" / "Fluxibri Dev.app"
            compile_fixture(build / installed.name, False)
            real_run = subprocess.run
            with patch.multiple(menu, DESTINATION=installed, BUILD=build, TARGET=dev,
                                LSREGISTER=base / "missing", compile_bundle=compile_fixture), \
                    patch.object(shutil, "which", return_value="tool"), \
                    patch.object(subprocess, "run", wraps=subprocess.run) as run:
                run.side_effect = lambda cmd, **kw: (None if cmd[0] == "codesign"
                                                     else real_run(cmd, **kw))
                self.assertEqual(menu.build(), 0)
                for _ in range(2):
                    self.assertEqual(menu.build(install=True, start=False), 0)
                    self.assertEqual([p for p in base.rglob("*.app") if menu.owns_bundle(p)],
                                     [installed])
                    self.assertTrue(menu.owns_bundle(dev, development=True))
                    self.assertEqual(list(installed.parent.iterdir()), [installed])
                with patch.object(menu, "stop_app", return_value=True) as stop, \
                        patch.object(subprocess, "call", return_value=0) as open_app:
                    self.assertEqual(menu.build(install=True), 0)
                stop.assert_called_once_with(installed)
                open_app.assert_called_once_with(["/usr/bin/open", "-n", "-a", str(installed)])


@unittest.skipUnless(os.getenv("FLUXIBRI_CHECK_INSTALLED") == "1", "requires installed macOS app")
class InstalledMenu(unittest.TestCase):
    def test_discovery(self):
        expected = menu.DESTINATION
        self.assertTrue(menu.owns_bundle(expected))
        subprocess.run(["codesign", "--verify", "--deep", "--strict", str(expected)], check=True)
        info = plistlib.loads((menu.APP / "Info.plist").read_bytes())
        identifier = info["CFBundleIdentifier"]
        query = f'kMDItemCFBundleIdentifier == "{identifier}" || kMDItemFSName == "Fluxibri.app"cd'
        matches = subprocess.check_output(["mdfind", query], text=True).splitlines()
        self.assertEqual(matches, [str(expected)])
        dump = subprocess.check_output([str(menu.LSREGISTER), "-dump"], text=True, errors="replace")
        paths = []
        path = None
        for line in dump.splitlines():
            if line.startswith("path:"):
                path = re.sub(r" \(0x[0-9a-fA-F]+\)$", "", line.partition(":")[2].strip())
            if line.startswith("identifier:") and line.partition(":")[2].strip() == identifier:
                paths.append(path)
        self.assertEqual(paths, [str(expected)])
