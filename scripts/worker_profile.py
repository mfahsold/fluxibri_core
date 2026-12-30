#!/usr/bin/env python3
"""Declarative worker profile validator and zero-overhead exec launcher.

Replaces hand-maintained per-model systemd units with one shared template
(`deploy/templates/fluxibri-worker@.service`) driven by small JSON profiles
under `~/.config/fluxibri/workers/<name>.json`.

Safety invariants:
  * strict schema validation (unknown keys rejected, exit code 78 on config error)
  * absolute paths required for proxy, backend binary, and model weights
  * `release_urls` must be loopback HTTP URLs (no cross-host unload triggers)
  * direct `execvpe` argv launch (never passes through a shell)
  * optional fail-closed GPU probe (`--list-devices` regex) before starting proxy
"""

from __future__ import annotations

import argparse
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import time
from typing import Any, Dict, List, Mapping, Optional, Sequence
from urllib.parse import urlsplit

REPO = Path(__file__).resolve().parents[1]
if str(REPO) not in sys.path:
    sys.path.insert(0, str(REPO))

from fluxibri.artifact_promotion import CANONICAL_RUNTIMES, normalize_runtime  # noqa: E402

ALLOWED_RUNTIMES = frozenset(CANONICAL_RUNTIMES)
ALLOWED_KEYS = frozenset({
    "name",
    "runtime",
    "proxy_bin",
    "backend_bin",
    "model",
    "alias",
    "host",
    "port",
    "backend_host",
    "backend_port",
    "idle_seconds",
    "start_timeout",
    "release_urls",
    "gpu_probe",
    "args",
    "env",
    "require_model_file",
    "working_dir",
})
_NAME_RE = re.compile(r"^[a-z0-9][a-z0-9._-]{0,47}$")
_ENV_KEY_RE = re.compile(r"^[A-Z_][A-Z0-9_]*$")
CONFIG_EXIT = 78  # EX_CONFIG: matches systemd RestartPreventExitStatus


class ProfileError(ValueError):
    """Raised when a worker profile fails validation."""


def _require_str(data: Mapping[str, Any], key: str, *, allow_empty: bool = False) -> str:
    value = data.get(key)
    if not isinstance(value, str):
        raise ProfileError(f"{key} must be a string")
    value = value.strip()
    if not value and not allow_empty:
        raise ProfileError(f"{key} must not be empty")
    return value


def _require_abs_path(value: str, key: str) -> str:
    expanded = os.path.expanduser(value) if value.startswith("~/") else value
    if not expanded.startswith("/"):
        raise ProfileError(f"{key} must be an absolute path (got {value!r})")
    if "\x00" in expanded:
        raise ProfileError(f"{key} must not contain NUL bytes")
    return expanded


def _require_port(data: Mapping[str, Any], key: str, default: Optional[int] = None) -> int:
    value = data.get(key, default)
    if type(value) is not int or not (1 <= value <= 65535):
        raise ProfileError(f"{key} must be an integer port between 1 and 65535")
    return value


def _validate_release_urls(raw: Any) -> List[str]:
    if raw is None:
        return []
    if not isinstance(raw, list) or not all(isinstance(item, str) for item in raw):
        raise ProfileError("release_urls must be a list of loopback HTTP URLs")
    urls: List[str] = []
    for item in raw:
        url = item.strip()
        parsed = urlsplit(url)
        if parsed.scheme != "http" or parsed.hostname not in ("127.0.0.1", "localhost", "::1"):
            raise ProfileError(f"release_urls entry must be loopback http:// (got {url!r})")
        if not parsed.port:
            raise ProfileError(f"release_urls entry must include an explicit port (got {url!r})")
        urls.append(url)
    return urls


def _validate_gpu_probe(raw: Any) -> Optional[Dict[str, Any]]:
    if raw is None:
        return None
    if not isinstance(raw, Mapping):
        raise ProfileError("gpu_probe must be an object")
    unknown = sorted(set(raw) - {"pattern", "retries", "interval_s"})
    if unknown:
        raise ProfileError(f"gpu_probe has unknown keys: {', '.join(unknown)}")
    pattern = _require_str(raw, "pattern")
    try:
        re.compile(pattern)
    except re.error as error:
        raise ProfileError(f"gpu_probe.pattern is invalid regex: {error}") from error
    retries = raw.get("retries", 30)
    if type(retries) is not int or not (1 <= retries <= 120):
        raise ProfileError("gpu_probe.retries must be between 1 and 120")
    interval_s = raw.get("interval_s", 2.0)
    if type(interval_s) not in (int, float) or not (0.1 <= float(interval_s) <= 30.0):
        raise ProfileError("gpu_probe.interval_s must be between 0.1 and 30")
    return {"pattern": pattern, "retries": retries, "interval_s": float(interval_s)}


def load_profile(path: Path) -> Dict[str, Any]:
    """Load and strictly validate a declarative worker profile JSON file."""
    try:
        raw = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, ValueError) as error:
        raise ProfileError(f"{path}: unreadable JSON ({error})") from error
    if not isinstance(raw, dict):
        raise ProfileError(f"{path}: profile must be a JSON object")
    return validate_profile(raw)


def validate_profile(raw: Mapping[str, Any]) -> Dict[str, Any]:
    """Validate an in-memory profile dict and return its normalized form."""
    unknown = sorted(set(raw) - ALLOWED_KEYS)
    if unknown:
        raise ProfileError(f"unknown keys: {', '.join(unknown)}")

    name = _require_str(raw, "name")
    if not _NAME_RE.match(name):
        raise ProfileError(f"invalid profile name: {name!r}")

    raw_runtime = _require_str(raw, "runtime")
    runtime = normalize_runtime(raw_runtime)
    if runtime not in ALLOWED_RUNTIMES:
        raise ProfileError(
            f"runtime must be one of {', '.join(sorted(ALLOWED_RUNTIMES))} (got {raw_runtime!r})"
        )

    proxy_bin = _require_abs_path(_require_str(raw, "proxy_bin"), "proxy_bin")
    backend_bin = _require_abs_path(_require_str(raw, "backend_bin"), "backend_bin")
    model = _require_abs_path(_require_str(raw, "model"), "model")
    alias = _require_str(raw, "alias")
    host = str(raw.get("host") or "127.0.0.1").strip()
    backend_host = str(raw.get("backend_host") or "127.0.0.1").strip()
    port = _require_port(raw, "port")
    backend_port = _require_port(raw, "backend_port")
    if port == backend_port:
        raise ProfileError(f"port and backend_port must differ (both {port})")

    idle_seconds = raw.get("idle_seconds", 900)
    if type(idle_seconds) is not int or not (0 <= idle_seconds <= 86400):
        raise ProfileError("idle_seconds must be an integer between 0 and 86400")
    start_timeout = raw.get("start_timeout", 180)
    if type(start_timeout) is not int or not (10 <= start_timeout <= 900):
        raise ProfileError("start_timeout must be an integer between 10 and 900")

    release_urls = _validate_release_urls(raw.get("release_urls"))
    gpu_probe = _validate_gpu_probe(raw.get("gpu_probe"))

    raw_args = raw.get("args", [])
    if not isinstance(raw_args, list) or not all(isinstance(item, str) for item in raw_args):
        raise ProfileError("args must be a list of strings")

    raw_env = raw.get("env", {})
    if not isinstance(raw_env, Mapping):
        raise ProfileError("env must be an object mapping variable names to strings")
    env: Dict[str, str] = {}
    for key, value in raw_env.items():
        if not isinstance(key, str) or not _ENV_KEY_RE.match(key):
            raise ProfileError(f"invalid env variable name: {key!r}")
        if not isinstance(value, str):
            raise ProfileError(f"env[{key!r}] must be a string")
        env[key] = value

    require_model_file = raw.get("require_model_file", True)
    if type(require_model_file) is not bool:
        raise ProfileError("require_model_file must be a boolean")

    working_dir = ""
    if raw.get("working_dir") is not None:
        working_dir = _require_abs_path(_require_str(raw, "working_dir"), "working_dir")

    return {
        "name": name,
        "runtime": runtime,
        "proxy_bin": proxy_bin,
        "backend_bin": backend_bin,
        "model": model,
        "alias": alias,
        "host": host,
        "port": port,
        "backend_host": backend_host,
        "backend_port": backend_port,
        "idle_seconds": idle_seconds,
        "start_timeout": start_timeout,
        "release_urls": release_urls,
        "gpu_probe": gpu_probe,
        "args": list(raw_args),
        "env": env,
        "require_model_file": require_model_file,
        "working_dir": working_dir,
    }


def build_backend_argv(profile: Mapping[str, Any]) -> List[str]:
    """Build the runtime-specific backend argv list without shell expansion."""
    runtime = profile["runtime"]
    argv = [profile["backend_bin"]]
    if runtime == "tarkh":
        argv.extend([
            "--serve",
            "--host", profile["backend_host"],
            "--port", str(profile["backend_port"]),
            "--model", profile["model"],
            "--alias", profile["alias"],
        ])
    elif runtime == "unsloth-mlx":
        argv.extend([
            "--model", profile["model"],
            "--model-name", profile["alias"],
            "--host", profile["backend_host"],
            "--port", str(profile["backend_port"]),
        ])
    else:
        # llama-cpp (including legacy "dust" alias) accepts standard llama-server flags.
        argv.extend([
            "--model", profile["model"],
            "--alias", profile["alias"],
            "--host", profile["backend_host"],
            "--port", str(profile["backend_port"]),
        ])
    argv.extend(profile["args"])
    return argv


def build_proxy_argv(profile: Mapping[str, Any]) -> List[str]:
    """Build the full `fluxibri-on-demand ... -- <backend>` argv list."""
    argv = [
        profile["proxy_bin"],
        "--host", profile["host"],
        "--port", str(profile["port"]),
        "--backend-host", profile["backend_host"],
        "--backend-port", str(profile["backend_port"]),
        "--idle-seconds", str(profile["idle_seconds"]),
        "--start-timeout", str(profile["start_timeout"]),
    ]
    for url in profile["release_urls"]:
        argv.extend(["--release-url", url])
    argv.append("--")
    argv.extend(build_backend_argv(profile))
    return argv


def find_port_collisions(profiles: Sequence[Mapping[str, Any]]) -> List[str]:
    """Detect duplicate proxy or backend ports across profiles on one host."""
    seen: Dict[int, str] = {}
    problems: List[str] = []
    for profile in profiles:
        for role in ("port", "backend_port"):
            port = profile[role]
            owner = f"{profile['name']}.{role}"
            if port in seen:
                problems.append(f"port {port} used by both {seen[port]} and {owner}")
            else:
                seen[port] = owner
    return problems


def run_gpu_probe(profile: Mapping[str, Any], env: Mapping[str, str],
                  *, runner=subprocess.run, sleeper=time.sleep) -> None:
    """Wait for the expected GPU device line from `--list-devices`, else fail closed."""
    probe = profile.get("gpu_probe")
    if not probe:
        return
    pattern = re.compile(probe["pattern"])
    for attempt in range(probe["retries"]):
        result = runner(
            [profile["backend_bin"], "--list-devices"],
            capture_output=True, text=True, timeout=15, env=dict(env),
        )
        output = (result.stdout or "") + "\n" + (result.stderr or "")
        if result.returncode == 0 and pattern.search(output):
            return
        if attempt + 1 < probe["retries"]:
            sleeper(probe["interval_s"])
    raise ProfileError(
        f"GPU probe /{probe['pattern']}/ did not match after {probe['retries']} attempts"
    )


def check_runtime_paths(profile: Mapping[str, Any]) -> None:
    for key in ("proxy_bin", "backend_bin"):
        path = Path(profile[key])
        if not (path.is_file() and os.access(path, os.X_OK)):
            raise ProfileError(f"{key} is not executable: {path}")
    if profile["require_model_file"]:
        model = Path(profile["model"])
        if not (model.is_file() and model.stat().st_size > 0):
            raise ProfileError(f"model file missing or empty: {model}")
    if profile["working_dir"]:
        wd = Path(profile["working_dir"])
        if not wd.is_dir():
            raise ProfileError(f"working_dir is not a directory: {wd}")


def main(argv: Optional[Sequence[str]] = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    sub = parser.add_subparsers(dest="command", required=True)

    p_val = sub.add_parser("validate", help="validate one or more worker JSON profiles")
    p_val.add_argument("profiles", nargs="+", type=Path)

    p_argv = sub.add_parser("argv", help="print the resolved proxy+backend argv JSON")
    p_argv.add_argument("profile", type=Path)

    p_exec = sub.add_parser("exec", help="verify paths/GPU probe and exec fluxibri-on-demand")
    p_exec.add_argument("profile", type=Path)

    args = parser.parse_args(argv)
    try:
        if args.command == "validate":
            loaded = [load_profile(path) for path in args.profiles]
            collisions = find_port_collisions(loaded)
            if collisions:
                raise ProfileError("; ".join(collisions))
            print(f"profiles ok ({len(loaded)})")
            return 0
        profile = load_profile(args.profile)
        if args.command == "argv":
            print(json.dumps(build_proxy_argv(profile), indent=2))
            return 0
        check_runtime_paths(profile)
        env = dict(os.environ)
        def _expand_env(val: str) -> str:
            return ":".join(os.path.expanduser(part) if part.startswith("~/") else part
                            for part in val.split(":"))
        env.update({k: _expand_env(v) for k, v in profile["env"].items()})
        if profile["working_dir"]:
            os.chdir(profile["working_dir"])
        run_gpu_probe(profile, env)
        cmd = build_proxy_argv(profile)
        os.execvpe(cmd[0], cmd, env)
    except ProfileError as error:
        print(f"worker_profile: {error}", file=sys.stderr)
        return CONFIG_EXIT
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
