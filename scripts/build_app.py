#!/usr/bin/env python3
"""Build the tiny menu-bar front end. No Xcode project, no dependencies.

    python3 scripts/build_app.py            # build/Fluxibri.app
    python3 scripts/build_app.py --install  # also copy to ~/Applications
    python3 scripts/build_app.py --check    # source/config sanity, no build
"""
from __future__ import annotations

import argparse
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import time

REPO = Path(__file__).resolve().parents[1]
APP = REPO / "app"
BUILD = REPO / "build"
TARGET = BUILD / "Fluxibri.app"
DESTINATION = Path.home() / "Applications" / "Fluxibri.app"
URL = os.environ.get("FLUXIBRI_URL", "http://127.0.0.1:8091")


def check():
    assert (APP / "FluxibriApp.swift").is_file()
    assert (APP / "Info.plist").is_file()
    text = (APP / "FluxibriApp.swift").read_text(encoding="utf-8")
    assert '"harness/ask.py"' in text
    assert '"/power"' in text
    import plistlib
    with (APP / "Info.plist").open("rb") as handle:
        plist = plistlib.load(handle)
    assert plist["CFBundleExecutable"] == "Fluxibri"
    assert plist["LSUIElement"] is True
    return 0


def build(install=False, launch=False, url=URL):
    if not shutil.which("swiftc"):
        print("swiftc fehlt (xcode-select --install); die App ist optional.")
        return 1
    if TARGET.exists():
        shutil.rmtree(TARGET)
    macos = TARGET / "Contents" / "MacOS"
    resources = TARGET / "Contents" / "Resources"
    macos.mkdir(parents=True)
    resources.mkdir(parents=True)
    shutil.copy2(APP / "Info.plist", TARGET / "Contents" / "Info.plist")
    (resources / "config.json").write_text(json.dumps({
        "repo": str(REPO), "url": url.rstrip("/"),
        "piBin": os.environ.get("FLUXIBRI_PI_BIN") or shutil.which("pi")}, indent=1) + "\n",
        encoding="utf-8")
    subprocess.run(["swiftc", str(APP / "FluxibriApp.swift"),
                    "-o", str(macos / "Fluxibri"),
                    "-O", "-framework", "Cocoa"], check=True)
    if shutil.which("codesign"):
        subprocess.run(["codesign", "--force", "--deep", "--sign", "-",
                        str(TARGET)], check=False, capture_output=True)
    print("gebaut: %s" % TARGET)
    if install:
        DESTINATION.parent.mkdir(parents=True, exist_ok=True)
        if DESTINATION.exists():
            shutil.rmtree(DESTINATION)
        shutil.copytree(TARGET, DESTINATION)
        print("installiert: %s" % DESTINATION)
        # an update should replace the old menu-bar process, otherwise the
        # user keeps clicking yesterday's binary
        subprocess.run(["pkill", "-x", "Fluxibri"], check=False,
                       capture_output=True)
        # pkill is async: wait until the old process is gone, or LaunchServices
        # may just reactivate it instead of starting the new bundle
        for _ in range(30):
            if subprocess.run(["pgrep", "-x", "Fluxibri"],
                              capture_output=True).returncode != 0:
                break
            time.sleep(0.1)
        subprocess.run(["open", str(DESTINATION)], check=False)
    if launch:
        subprocess.run(["open", str(DESTINATION if install else TARGET)], check=False)
    return 0


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--install", action="store_true")
    parser.add_argument("--launch", action="store_true")
    parser.add_argument("--check", action="store_true")
    parser.add_argument("--url", default=URL)
    args = parser.parse_args(argv)
    if args.check:
        return check()
    return build(args.install, args.launch, args.url)


if __name__ == "__main__":
    sys.exit(main())
