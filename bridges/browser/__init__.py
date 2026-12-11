"""Open and read a visible tab in Fluxibri's dedicated Chromium profile."""

import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
from urllib.parse import urlsplit


_ENGINE = Path(__file__).resolve().with_name("read-tab.mjs")
_MAC_BROWSERS = ("Google Chrome", "Chromium")
_LINUX_BROWSERS = ("google-chrome", "google-chrome-stable", "chromium", "chromium-browser")


def _browser_binary() -> str:
    override = os.environ.get("FLUXIBRI_BROWSER_BINARY", "").strip()
    if override:
        executable = shutil.which(os.path.expanduser(override))
        if not executable:
            raise FileNotFoundError("FLUXIBRI_BROWSER_BINARY is not executable")
        return executable
    if sys.platform == "darwin":
        for root in (Path("/Applications"), Path.home() / "Applications"):
            for name in _MAC_BROWSERS:
                path = root / (name + ".app") / "Contents" / "MacOS" / name
                if path.is_file() and os.access(path, os.X_OK):
                    return str(path)
    if sys.platform.startswith("linux"):
        for name in _LINUX_BROWSERS:
            if executable := shutil.which(name):
                return executable
    raise FileNotFoundError("Google Chrome or Chromium is required")


def _profile_directory() -> Path:
    override = os.environ.get("FLUXIBRI_BROWSER_PROFILE_DIR", "").strip()
    home = Path.home()
    path = (Path(override).expanduser() if override
            else home / ".fluxibri" / "browser-profile").resolve()
    default_profiles = [home / ".config" / name for name in _LINUX_BROWSERS]
    mac_support = home / "Library" / "Application Support"
    default_profiles += [mac_support / "Chromium"]
    default_profiles += [mac_support / "Google" / name
                         for name in ("Chrome", "Chrome Beta", "Chrome Dev", "Chrome Canary")]
    if any(path.is_relative_to(default.resolve()) for default in default_profiles):
        raise ValueError("the Fluxibri browser profile must be separate from the usual browser profile")
    path.mkdir(parents=True, exist_ok=True, mode=0o700)
    if path.stat().st_mode & 0o077:
        raise ValueError("the Fluxibri browser profile directory must be private")
    return path


def open_tab(url: str) -> dict:
    """Return bounded rendered text from a visible, independent HTTP(S) tab.

    Requires a local graphical session, Chrome or Chromium, and Node.js 22+.
    The tab remains open and the private loopback debugger is available until
    the dedicated browser instance exits.
    """
    if (not isinstance(url, str) or "\\" in url
            or any(ord(char) < 33 or ord(char) == 127 for char in url)):
        raise ValueError("a complete HTTP(S) URL is required")
    parsed = urlsplit(url)
    if (parsed.scheme not in ("http", "https") or not parsed.hostname
            or parsed.username is not None or parsed.password is not None):
        raise ValueError("a complete HTTP(S) URL without credentials is required")
    node = shutil.which("node")
    if not node:
        raise FileNotFoundError("Node.js 22+ is required for browser readback")
    request = {"binary": _browser_binary(), "profile": str(_profile_directory()), "url": url}
    try:
        received = subprocess.run(
            [node, str(_ENGINE)], input=json.dumps(request), encoding="utf-8",
            capture_output=True, timeout=27, check=False)
    except subprocess.TimeoutExpired as error:
        raise OSError("the browser did not respond in time") from error
    if received.returncode:
        raise OSError(received.stderr.strip()[:500] or "the browser could not read the page")
    try:
        result = json.loads(received.stdout)
    except ValueError as error:
        raise OSError("invalid browser response") from error
    if (not isinstance(result, dict)
            or not all(isinstance(result.get(field), str) for field in ("url", "title", "text"))
            or not result["text"].strip()):
        raise OSError("the browser returned no readable page")
    return {field: result[field] for field in ("url", "title", "text")}
