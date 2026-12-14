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
import plistlib
import re
import signal
import shutil
import subprocess
import sys
import time
from xml.parsers.expat import ExpatError

REPO = Path(__file__).resolve().parents[1]
APP = REPO / "app"
BUILD = REPO / "build"
TARGET = BUILD / "Fluxibri.app"
DESTINATION = Path.home() / "Applications" / "Fluxibri.app"
SOURCES = ("SessionRequest.swift", "MenuVoiceSession.swift", "WorkspaceView.swift", "FluxibriApp.swift")
AUDIO_SOURCES = REPO / "voice" / "client" / "Shared"


def check():
    assert all((APP / source).is_file() for source in SOURCES)
    assert (APP / "Info.plist").is_file()
    text = (APP / "FluxibriApp.swift").read_text(encoding="utf-8")
    assert '"session.ask"' in text
    assert '"status.get"' in text
    with (APP / "Info.plist").open("rb") as handle:
        plist = plistlib.load(handle)
    assert plist["CFBundleExecutable"] == "Fluxibri"
    assert plist["LSUIElement"] is True
    assert plist["NSMicrophoneUsageDescription"]
    return 0


def owns_bundle(bundle):
    if not bundle.is_dir() or bundle.is_symlink():
        return False
    expected = plistlib.loads((APP / "Info.plist").read_bytes())["CFBundleIdentifier"]
    try:
        info = plistlib.loads((bundle / "Contents" / "Info.plist").read_bytes())
    except (OSError, ValueError, plistlib.InvalidFileException, ExpatError):
        return False
    return isinstance(info, dict) and info.get("CFBundleIdentifier") == expected


def stop_app(bundle):
    """Stop only a running copy of this user's installed bundle."""
    executable = bundle / "Contents" / "MacOS" / "Fluxibri"
    command = ["pgrep", "-x", "-f", "-U", str(os.getuid()), re.escape(str(executable))]
    result = subprocess.run(command, capture_output=True, text=True, check=False)
    if result.returncode:
        return result.returncode == 1
    for pid in result.stdout.split():
        try:
            os.kill(int(pid), signal.SIGTERM)
        except ProcessLookupError:
            continue
    for _ in range(30):
        if subprocess.run(command, capture_output=True, check=False).returncode == 1:
            return True
        time.sleep(0.1)
    return False


def build(install=False, launch=False, start=True):
    if install and (DESTINATION.exists() or DESTINATION.is_symlink()) and not owns_bundle(DESTINATION):
        print("Existing bundle belongs to another installation: %s" % DESTINATION)
        return 1
    if not shutil.which("swiftc"):
        print("The optional menu-bar app requires swiftc (xcode-select --install).")
        return 1
    if TARGET.exists():
        shutil.rmtree(TARGET)
    macos = TARGET / "Contents" / "MacOS"
    resources = TARGET / "Contents" / "Resources"
    macos.mkdir(parents=True)
    resources.mkdir(parents=True)
    sys.path.insert(0, str(REPO))
    from fluxibri.config import default_socket
    from fluxibri.version import VERSION

    info = plistlib.loads((APP / "Info.plist").read_bytes())
    major, minor, patch = (int(part) for part in VERSION.split("."))
    info["CFBundleShortVersionString"] = VERSION
    # macOS requires a positive first component in the build version.
    info["CFBundleVersion"] = f"{major + 1}.{minor}.{patch}"
    (TARGET / "Contents" / "Info.plist").write_bytes(plistlib.dumps(info))

    (resources / "config.json").write_text(json.dumps({
        "sessionSocket": str(default_socket())}, indent=1) + "\n",
        encoding="utf-8")
    subprocess.run(["swiftc", *(str(APP / source) for source in SOURCES),
                    *(str(source) for source in sorted(AUDIO_SOURCES.glob("*.swift"))),
                    "-o", str(macos / "Fluxibri"),
                    "-O", "-framework", "Cocoa", "-framework", "AVFoundation",
                    "-framework", "AudioToolbox", "-framework", "CoreAudio"], check=True)
    if shutil.which("codesign"):
        subprocess.run(["codesign", "--force", "--deep", "--sign", "-",
                        str(TARGET)], check=False, capture_output=True)
    print("built: %s" % TARGET)
    if install:
        DESTINATION.parent.mkdir(parents=True, exist_ok=True)
        if start and not stop_app(DESTINATION):
            print("Close the installed Fluxibri app and repeat the install.")
            return 1
        if DESTINATION.exists():
            shutil.rmtree(DESTINATION)
        shutil.copytree(TARGET, DESTINATION)
        print("installed: %s" % DESTINATION)
    if launch or (install and start):
        return subprocess.call(["open", str(DESTINATION if install else TARGET)])
    return 0


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--install", action="store_true")
    parser.add_argument("--launch", action="store_true")
    parser.add_argument("--check", action="store_true")
    parser.add_argument("--no-start", action="store_true", help="install the bundle without opening it")
    args = parser.parse_args(argv)
    if args.check:
        return check()
    return build(args.install, args.launch, not args.no_start)


if __name__ == "__main__":
    sys.exit(main())
