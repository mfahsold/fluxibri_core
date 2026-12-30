"""Open and read a public HTTP(S) page via Fluxibri's Chrome or Obscura CDP bridge."""

from __future__ import annotations

import http.client
import json
import os
from pathlib import Path
import re
import shutil
import socket
import subprocess
import sys
import time
from typing import Optional
import urllib.error
from urllib.parse import urlsplit
import urllib.request


_ENGINE = Path(__file__).resolve().with_name("read-tab.mjs")
_MAC_BROWSERS = ("Google Chrome", "Chromium")
_LINUX_BROWSERS = ("google-chrome", "google-chrome-stable", "chromium", "chromium-browser")
_SUPPORTED_BACKENDS = ("chrome", "obscura", "auto")
_SHELL_TRICK_CHARS = frozenset(";|&$`<>\"'")
_CDP_PATH_RE = re.compile(r"^/devtools/[A-Za-z0-9-]+(?:/[A-Za-z0-9-]+)*$")
_OBSCURA_READY_TIMEOUT_S = 5.0
_OBSCURA_POLL_INTERVAL_S = 0.05
_OBSCURA_STOP_TIMEOUT_S = 2.0
_OBSCURA_KILL_TIMEOUT_S = 2.0
_MAX_VERSION_BYTES = 65536

__all__ = ["browser_backend", "open_tab", "read_page", "resolve_obscura_binary"]


class _NoRedirect(urllib.request.HTTPRedirectHandler):
    """Refuse HTTP redirects so loopback CDP readiness checks stay on 127.0.0.1."""

    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


def _loopback_opener() -> urllib.request.OpenerDirector:
    return urllib.request.build_opener(urllib.request.ProxyHandler({}), _NoRedirect())


def browser_backend() -> str:
    """Return the configured browser backend ('chrome', 'obscura', or 'auto')."""
    raw = os.environ.get("FLUXIBRI_BROWSER_BACKEND", "").strip().lower()
    if not raw:
        return "chrome"
    if raw not in _SUPPORTED_BACKENDS:
        raise ValueError(
            "FLUXIBRI_BROWSER_BACKEND must be 'chrome', 'obscura', or 'auto'"
        )
    return raw


def _is_executable_file(path: Path) -> bool:
    try:
        return path.is_file() and os.access(path, os.X_OK)
    except OSError:
        return False


def resolve_obscura_binary() -> Optional[str]:
    """Locate a verified local Obscura binary without downloading anything.

    Checks ``FLUXIBRI_OBSCURA_BIN`` first (must be an absolute path to an
    existing executable file without relative segments or shell metacharacters),
    otherwise searches ``PATH`` for ``obscura``. Returns ``None`` when no
    verified local binary is present.
    """
    override = os.environ.get("FLUXIBRI_OBSCURA_BIN", "").strip()
    if override:
        if (any(ord(ch) < 32 or ord(ch) == 127 for ch in override)
                or any(ch in _SHELL_TRICK_CHARS for ch in override)
                or (os.name != "nt" and "\\" in override)):
            raise ValueError("FLUXIBRI_OBSCURA_BIN must be a plain path to an executable file")
        candidate = Path(override).expanduser()
        if not candidate.is_absolute() or ".." in candidate.parts:
            raise ValueError("FLUXIBRI_OBSCURA_BIN must be an absolute path without relative segments")
        resolved = candidate.resolve()
        if not _is_executable_file(resolved):
            return None
        return str(resolved)
    found = shutil.which("obscura")
    if not found:
        return None
    candidate = Path(found)
    if not candidate.is_absolute() or ".." in candidate.parts:
        return None
    resolved = candidate.resolve()
    if not _is_executable_file(resolved):
        return None
    return str(resolved)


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


def _reserve_loopback_port() -> int:
    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as sock:
        sock.bind(("127.0.0.1", 0))
        return int(sock.getsockname()[1])


def _obscura_serve_command(binary: str, port: int) -> list[str]:
    if not isinstance(port, int) or not (1 <= port <= 65535):
        raise ValueError("a valid loopback port is required")
    return [binary, "serve", "--host", "127.0.0.1", "--port", str(port)]


def _obscura_env() -> dict[str, str]:
    env = os.environ.copy()
    env.pop("OBSCURA_CDP_TOKEN", None)
    return env


def _validate_loopback_cdp_url(raw_url: str, expected_port: int) -> str:
    if not isinstance(raw_url, str) or not raw_url:
        raise OSError("Obscura CDP endpoint did not return a debugger URL")
    parsed = urlsplit(raw_url)
    if (parsed.scheme != "ws"
            or parsed.username is not None or parsed.password is not None
            or parsed.hostname != "127.0.0.1"
            or parsed.port != expected_port
            or parsed.query or parsed.fragment
            or not _CDP_PATH_RE.match(parsed.path)):
        raise OSError("Obscura CDP endpoint advertised a non-loopback or invalid debugger URL")
    return f"ws://127.0.0.1:{expected_port}{parsed.path}"


def _wait_for_obscura_cdp(
    proc: subprocess.Popen,
    port: int,
    timeout_s: Optional[float] = None,
) -> str:
    limit_s = _OBSCURA_READY_TIMEOUT_S if timeout_s is None else timeout_s
    opener = _loopback_opener()
    version_url = f"http://127.0.0.1:{port}/json/version"
    deadline = time.monotonic() + limit_s
    while True:
        exit_code = proc.poll()
        if exit_code is not None:
            raise OSError(f"Obscura exited before CDP became ready (exit code {exit_code})")
        remaining = deadline - time.monotonic()
        if remaining <= 0:
            raise OSError("Obscura CDP endpoint did not become ready in time")
        request = urllib.request.Request(version_url, method="GET")
        try:
            with opener.open(request, timeout=min(0.5, remaining)) as response:
                status = getattr(response, "status", response.getcode())
                raw = response.read(_MAX_VERSION_BYTES + 1)
        except urllib.error.HTTPError as error:
            try:
                if 300 <= error.code < 400:
                    raise OSError(
                        "Obscura CDP readiness check attempted an unexpected redirect"
                    ) from error
                if error.code in (401, 403, 404):
                    raise OSError(
                        f"Obscura CDP readiness check failed with HTTP {error.code}"
                    ) from error
            finally:
                error.close()
        except (urllib.error.URLError, http.client.HTTPException, OSError, TimeoutError):
            pass
        else:
            if status != 200:
                raise OSError(f"Obscura CDP readiness check returned HTTP {status}")
            if len(raw) > _MAX_VERSION_BYTES:
                raise OSError("Obscura CDP readiness response exceeded size limit")
            try:
                payload = json.loads(raw.decode("utf-8"))
            except (UnicodeDecodeError, ValueError) as error:
                raise OSError("Obscura CDP endpoint returned invalid version JSON") from error
            if not isinstance(payload, dict):
                raise OSError("Obscura CDP endpoint returned invalid version JSON")
            return _validate_loopback_cdp_url(payload.get("webSocketDebuggerUrl", ""), port)
        exit_code = proc.poll()
        if exit_code is not None:
            raise OSError(f"Obscura exited before CDP became ready (exit code {exit_code})")
        sleep_s = min(_OBSCURA_POLL_INTERVAL_S, max(0.0, deadline - time.monotonic()))
        if sleep_s <= 0:
            raise OSError("Obscura CDP endpoint did not become ready in time")
        time.sleep(sleep_s)


def _stop_process(proc: subprocess.Popen) -> None:
    if proc.poll() is not None:
        return
    try:
        proc.terminate()
    except OSError:
        pass
    try:
        proc.wait(timeout=_OBSCURA_STOP_TIMEOUT_S)
        return
    except subprocess.TimeoutExpired:
        pass
    try:
        proc.kill()
    except OSError:
        pass
    try:
        proc.wait(timeout=_OBSCURA_KILL_TIMEOUT_S)
    except subprocess.TimeoutExpired:
        pass


def _run_read_tab(node: str, request: dict) -> dict:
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


def _open_tab_obscura(node: str, binary: str, url: str) -> dict:
    port = _reserve_loopback_port()
    command = _obscura_serve_command(binary, port)
    try:
        proc = subprocess.Popen(
            command,
            stdin=subprocess.DEVNULL,
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
            env=_obscura_env(),
        )
    except OSError as error:
        raise OSError(f"could not start Obscura: {error}") from error
    try:
        cdp_url = _wait_for_obscura_cdp(proc, port)
        return _run_read_tab(node, {"cdpUrl": cdp_url, "url": url})
    finally:
        _stop_process(proc)


def open_tab(url: str) -> dict:
    """Return bounded rendered text from a dedicated HTTP(S) browser tab.

    Uses Chrome/Chromium by default (``FLUXIBRI_BROWSER_BACKEND=chrome``), or
    an optional locally installed Obscura binary over an ephemeral loopback CDP
    endpoint (``obscura`` or ``auto``). Requires Node.js 22+. Request
    interception stays active for all resource types until the tab is closed
    after readback.
    """
    if (not isinstance(url, str) or "\\" in url
            or any(ord(char) < 33 or ord(char) == 127 for char in url)):
        raise ValueError("a complete HTTP(S) URL is required")
    parsed = urlsplit(url)
    if (parsed.scheme not in ("http", "https") or not parsed.hostname
            or parsed.username is not None or parsed.password is not None):
        raise ValueError("a complete HTTP(S) URL without credentials is required")
    backend = browser_backend()
    obscura_bin: Optional[str] = None
    if backend in ("obscura", "auto"):
        obscura_bin = resolve_obscura_binary()
        if backend == "obscura" and not obscura_bin:
            if os.environ.get("FLUXIBRI_OBSCURA_BIN", "").strip():
                raise FileNotFoundError(
                    "FLUXIBRI_OBSCURA_BIN is not an existing executable file"
                )
            raise FileNotFoundError(
                "Obscura binary not found; install obscura locally or set FLUXIBRI_OBSCURA_BIN"
            )
    node = shutil.which("node")
    if not node:
        raise FileNotFoundError("Node.js 22+ is required for browser readback")
    if obscura_bin:
        return _open_tab_obscura(node, obscura_bin, url)
    request = {"binary": _browser_binary(), "profile": str(_profile_directory()), "url": url}
    return _run_read_tab(node, request)


def read_page(url: str) -> dict:
    """Read-only page extraction alias for ``open_tab``."""
    return open_tab(url)
