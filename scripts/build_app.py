#!/usr/bin/env python3
"""Build the native Rust menu-bar front end and its Core Audio library.

    python3 scripts/build_app.py            # build/menu.noindex/Fluxibri Dev.app
    python3 scripts/build_app.py --install  # stage temporarily and install in ~/Applications
    python3 scripts/build_app.py --check    # source/config sanity, no build
"""
from __future__ import annotations

import argparse
import json
import os
from pathlib import Path
import platform
import plistlib
import re
import signal
import shutil
import subprocess
import sys
import tempfile
import time
from xml.parsers.expat import ExpatError

REPO = Path(__file__).resolve().parents[1]
APP = REPO / "app"
ICON = APP / "Assets" / "AppIcon.icns"
BUILD = REPO / "build"
CACHE = BUILD / "menu.noindex"
TARGET = CACHE / "Fluxibri Dev.app"
LSREGISTER = Path("/System/Library/Frameworks/CoreServices.framework/Frameworks/"
                  "LaunchServices.framework/Support/lsregister")
DESTINATION = Path.home() / "Applications" / "Fluxibri.app"
AUDIO_SOURCES = REPO / "voice" / "client" / "Shared"
AUDIO_EXPORTS = ("microphone_allowed", "audio_create", "audio_stop", "audio_release", "audio_run",
                 "audio_toggle_capture", "audio_set_muted", "audio_inputs", "photo_open", "photo_capture",
                 "photo_close", "photo_process", "photo_open_terminal",
                 "workspace_open", "workspace_set_status", "workspace_set_appearance", "workspace_close")


def check():
    for source in ("Cargo.toml", "Cargo.lock", "VoiceAudio.swift", "PhotoCapture.swift", "EdgeEverPanel.swift", "FluxibriTheme.swift", "Info.plist"):
        assert (APP / source).is_file()
    assert ICON.is_file()
    text = (APP / "src" / "main.rs").read_text(encoding="utf-8")
    assert '"session.ask"' in text
    assert "session::workspace_status" in text
    with (APP / "Info.plist").open("rb") as handle:
        plist = plistlib.load(handle)
    assert plist["CFBundleExecutable"] == "Fluxibri"
    assert plist["CFBundleIconFile"] == "AppIcon"
    assert plist["LSUIElement"] is True
    assert plist["NSMicrophoneUsageDescription"]
    assert plist["NSCameraUsageDescription"]
    return 0


def owns_bundle(bundle, development=False):
    if not bundle.is_dir() or bundle.is_symlink():
        return False
    expected = plistlib.loads((APP / "Info.plist").read_bytes())["CFBundleIdentifier"]
    if development:
        expected += ".dev"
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


def retire_duplicate():
    """Only retire the old build if it matches the installed app byte for byte."""
    legacy = BUILD / DESTINATION.name
    if BUILD.is_symlink() or not owns_bundle(legacy):
        return
    if subprocess.run(["diff", "-qr", str(legacy), str(DESTINATION)],
                      stdout=subprocess.DEVNULL).returncode:
        print("Different legacy build retained for review:", legacy)
        return
    if LSREGISTER.is_file():
        subprocess.run([str(LSREGISTER), "-u", str(legacy)], check=False)
    shutil.rmtree(legacy)


def build(install=False, launch=False, start=True):
    if install and (DESTINATION.exists() or DESTINATION.is_symlink()) and not owns_bundle(DESTINATION):
        print("Existing bundle belongs to another installation: %s" % DESTINATION)
        return 1
    if not shutil.which("swiftc") or not shutil.which("cargo"):
        print("Building the menu-bar app requires Rust (cargo) and the macOS command-line tools (swiftc).")
        return 1
    destination = DESTINATION if install else TARGET
    destination.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(prefix=".fluxibri-", suffix=".noindex",
                                     dir=destination.parent) as directory:
        staged = Path(directory) / destination.name
        compile_bundle(staged, development=not install)
        if not owns_bundle(staged, development=not install):
            raise ValueError("Unexpected staged bundle identity")
        subprocess.run(["codesign", "--verify", "--deep", "--strict", str(staged)], check=True)
        if destination.exists() or destination.is_symlink():
            if not owns_bundle(destination, development=not install):
                print("Refusing to replace unrelated bundle:", destination)
                return 1
            if install and start and not stop_app(destination):
                print("Close the installed Fluxibri app and repeat the install.")
                return 1
            previous = Path(directory) / "previous"
            destination.rename(previous)
            try:
                staged.rename(destination)
            except OSError:
                previous.rename(destination)
                raise
        else:
            staged.rename(destination)
    print("installed:" if install else "built:", destination)
    if install:
        retire_duplicate()
    if install and LSREGISTER.is_file():
        subprocess.run([str(LSREGISTER), "-f", str(destination)], check=True)
    if install and start:
        # A just-terminated instance can still be registered with
        # Launch Services. Launch the replacement bundle explicitly.
        return subprocess.call(["/usr/bin/open", "-n", "-a", str(destination)])
    if launch:
        return subprocess.call(["open", str(destination)])
    return 0


def compile_bundle(target, development):
    macos = target / "Contents" / "MacOS"
    resources = target / "Contents" / "Resources"
    frameworks = target / "Contents" / "Frameworks"
    macos.mkdir(parents=True)
    resources.mkdir(parents=True)
    frameworks.mkdir(parents=True)
    sys.path.insert(0, str(REPO))
    from fluxibri.config import default_socket
    from fluxibri.version import VERSION

    info = plistlib.loads((APP / "Info.plist").read_bytes())
    if development:
        info["CFBundleIdentifier"] += ".dev"
        info["CFBundleName"] = info["CFBundleDisplayName"] = target.stem
    major, minor, patch = (int(part) for part in VERSION.split("."))
    info["CFBundleShortVersionString"] = VERSION
    # macOS requires a positive first component in the build version.
    info["CFBundleVersion"] = f"{major + 1}.{minor}.{patch}"
    (target / "Contents" / "Info.plist").write_bytes(plistlib.dumps(info))
    shutil.copy2(ICON, resources / "AppIcon.icns")

    (resources / "config.json").write_text(json.dumps({
        "sessionSocket": str(default_socket()),
        "photoTerminal": True, "photoCameraHandoff": True}, indent=1) + "\n",
        encoding="utf-8")
    minimum = info["LSMinimumSystemVersion"]
    library = frameworks / "libFluxibriAudio.dylib"
    exports = [argument for name in AUDIO_EXPORTS for argument in
               ("-Xlinker", "-exported_symbol", "-Xlinker", f"_fluxibri_{name}")]
    subprocess.run(["swiftc", str(APP / "VoiceAudio.swift"), str(APP / "PhotoCapture.swift"), str(APP / "EdgeEverPanel.swift"), str(APP / "FluxibriTheme.swift"),
                    *(str(source) for source in sorted(AUDIO_SOURCES.glob("*.swift"))),
                    "-emit-library", "-module-name", "FluxibriAudio", "-o", str(library),
                    "-target", f"{platform.machine()}-apple-macos{minimum}", "-Osize",
                    "-whole-module-optimization", "-Xlinker", "-dead_strip", *exports,
                    "-Xlinker", "-install_name", "-Xlinker", f"@rpath/{library.name}",
                    "-framework", "AVFoundation",
                    "-framework", "Vision", "-framework", "CoreImage", "-framework", "ImageIO",
                    "-framework", "AudioToolbox", "-framework", "CoreAudio", "-framework", "WebKit"], check=True)
    subprocess.run(["strip", "-x", str(library)], check=True)
    rust_build = CACHE / "menu-rust"
    environment = dict(os.environ, MACOSX_DEPLOYMENT_TARGET=minimum)
    subprocess.run(["cargo", "build", "--release", "--locked", "--manifest-path", str(APP / "Cargo.toml"),
                    "--target-dir", str(rust_build)],
                   env=environment, check=True)
    shutil.copy2(rust_build / "release" / "Fluxibri", macos / "Fluxibri")
    control_build = BUILD / "control-rust"
    subprocess.run(["cargo", "build", "--release", "--locked",
                    "--manifest-path", str(REPO / "clients" / "control" / "Cargo.toml"),
                    "--target-dir", str(control_build)], env=environment, check=True)
    shutil.copy2(control_build / "release" / "fluxibri-control", macos / "fluxibri-control")
    if shutil.which("codesign"):
        subprocess.run(["codesign", "--force", "--deep", "--sign", "-",
                        str(target)], check=True, capture_output=True)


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
