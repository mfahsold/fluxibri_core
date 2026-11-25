#!/usr/bin/env python3
"""Install, start and check the workstation side of Fluxibri.

Everything that used to be manual: the virtualenv, the pinned dependencies,
the model packs, and the LaunchAgent. Each step is idempotent, and every
command is printed before it runs, so --dry-run is an honest preview.

    python3 scripts/setup.py --check        # one table: what is missing
    python3 scripts/setup.py --install      # venv, deps, plist, start
    python3 scripts/setup.py --start        # start what is installed
    python3 scripts/setup.py --stop
    python3 scripts/setup.py --uninstall    # plist only; venv and packs stay

The Jetson is installed by systemd units instead; see deploy/jetson/README.md.
"""

from __future__ import annotations

import argparse
import json
import os
import shutil
import socket
import subprocess
import sys
import time
import urllib.error
import urllib.request
from pathlib import Path

REPO = Path(__file__).resolve().parents[1]
BONSAI = REPO / "scripts/local-llm/bonsai"
VENV = BONSAI / ".venv"
VENV_PYTHON = VENV / "bin/python"
REQUIREMENTS = BONSAI / "requirements.txt"
LABEL = "com.fluxibri.bonsai-serve"
PLIST_DIR = Path.home() / "Library/LaunchAgents"
PLIST = PLIST_DIR / (LABEL + ".plist")
LOG = Path.home() / "Library/Logs/bonsai-serve.log"
TEMPLATE = REPO / "deploy/workstation/com.fluxibri.bonsai-serve.plist.template"
PACKS = {
    "bonsai-25-text": "prism-ml/Ternary-Bonsai-2.5-27B-mlx-2bit",
    "bonsai-9b-mlx": "prism-ml/Ternary-Bonsai-2-9B-mlx-2bit",
}
MIN_PYTHON = (3, 9)
MIN_FREE_GB = 12


def run(command, dry=False, check=True):
    print("$ " + " ".join(str(part) for part in command))
    if dry:
        return subprocess.CompletedProcess(command, 0, "", "")
    return subprocess.run(command, check=check, text=True)


def healthz(port, timeout=1.0):
    try:
        with urllib.request.urlopen("http://127.0.0.1:%d/healthz" % port, timeout=timeout) as response:
            return True, json.loads(response.read().decode("utf-8"))
    except (urllib.error.URLError, OSError, ValueError):
        return False, {}


def port_owner(port):
    """True when something is listening, False when the port is free."""
    with socket.socket() as probe:
        probe.settimeout(0.3)
        return probe.connect_ex(("127.0.0.1", port)) == 0


def loaded():
    if not shutil.which("launchctl"):
        return False
    result = subprocess.run(["launchctl", "print", "%s/%d/%s" % ("gui", os.getuid(), LABEL)],
                            capture_output=True, text=True)
    return result.returncode == 0


class Report:
    def __init__(self):
        self.rows = []

    def add(self, status, name, detail, hint=""):
        self.rows.append((status, name, detail, hint))

    def print(self):
        width = max(len(name) for _, name, _, _ in self.rows)
        for status, name, detail, hint in self.rows:
            print("  %-4s %-*s %s" % (status, width, name, detail))
            if hint:
                print("       %-*s %s" % (width, "", hint))
        failures = [row for row in self.rows if row[0] == "fail"]
        if failures:
            print("\n%d check(s) failed. Hints are above; --install fixes the first three." % len(failures))
        return 1 if failures else 0


def check(port):
    report = Report()

    version = ".".join(str(part) for part in sys.version_info[:3])
    if sys.version_info[:2] >= MIN_PYTHON:
        report.add("ok", "python", "%s at %s" % (version, sys.executable))
    else:
        report.add("fail", "python", version, "need Python >= %s" % ".".join(map(str, MIN_PYTHON)))

    if VENV_PYTHON.exists():
        result = subprocess.run([str(VENV_PYTHON), "-V"], capture_output=True, text=True)
        report.add("ok", "venv", str(VENV), result.stdout.strip() or result.stderr.strip())
    else:
        report.add("fail", "venv", "missing at %s" % VENV, "python3 scripts/setup.py --install")

    probe = (
        "import mlx.core, mlx_lm, transformers;"
        "print('mlx %s, mlx-lm %s, transformers %s' %"
        " (mlx.core.__version__, mlx_lm.__version__, transformers.__version__))"
    )
    if VENV_PYTHON.exists():
        result = subprocess.run([str(VENV_PYTHON), "-c", probe], capture_output=True, text=True)
        if result.returncode == 0:
            report.add("ok", "dependencies", result.stdout.strip())
        else:
            detail = (result.stderr.strip().splitlines() or ["import failed"])[-1]
            report.add("fail", "dependencies", detail,
                       "%s -m pip install -r %s" % (VENV_PYTHON, REQUIREMENTS))
    else:
        report.add("skip", "dependencies", "no venv yet")

    for pack, repo_id in PACKS.items():
        path = REPO / "models" / pack
        if path.is_dir() and any(path.iterdir()):
            report.add("ok", "pack " + pack, str(path))
        else:
            report.add("warn", "pack " + pack, "missing",
                       "%s -m huggingface_hub.commands.huggingface_cli download %s"
                       % (VENV_PYTHON, repo_id))

    if PLIST.exists():
        state = "loaded" if loaded() else "installed, not loaded"
        report.add("ok", "launchagent", "%s (%s)" % (PLIST, state))
    else:
        report.add("warn", "launchagent", "not installed", "python3 scripts/setup.py --install")

    if port_owner(port):
        up, payload = healthz(port)
        if up:
            report.add("ok", "port %d" % port, "answering: %s" % payload.get("model", "unknown"))
        else:
            report.add("warn", "port %d" % port, "occupied by something else",
                       "stop it or pass --port; see lsof -nP -iTCP:%d -sTCP:LISTEN" % port)
    else:
        report.add("ok", "port %d" % port, "free")

    free_gb = shutil.disk_usage(REPO).free / 1e9
    if free_gb >= MIN_FREE_GB:
        report.add("ok", "disk", "%.0f GB free" % free_gb)
    else:
        report.add("warn", "disk", "%.0f GB free" % free_gb,
                   "the 27B pack needs about 10 GB")

    if LOG.exists():
        report.add("info", "log", str(LOG))
    else:
        report.add("info", "log", "no log yet (%s)" % LOG)
    return report.print()


def render_plist(port, host, dry=False):
    if not TEMPLATE.exists():
        raise SystemExit("template missing: %s" % TEMPLATE)
    text = TEMPLATE.read_text(encoding="utf-8")
    replacements = {
        "@LABEL@": LABEL,
        "@PYTHON@": str(VENV_PYTHON),
        "@SERVER@": str(BONSAI / "mlx_server.py"),
        "@HOST@": host,
        "@PORT@": str(port),
        "@WORKDIR@": str(REPO),
        "@LOG@": str(LOG),
        "@MODELS@": str(REPO / "models"),
    }
    for token, value in replacements.items():
        text = text.replace(token, value)
    print("$ write %s" % PLIST)
    if dry:
        return
    PLIST_DIR.mkdir(parents=True, exist_ok=True)
    if PLIST.exists():
        backup = PLIST.with_suffix(".plist.bak")
        shutil.copy2(PLIST, backup)
        print("  (backup: %s)" % backup)
    PLIST.write_text(text, encoding="utf-8")
    PLIST.chmod(0o644)


def bootstrap(port, dry=False, wait_s=90):
    uid = os.getuid()
    if loaded():
        run(["launchctl", "kickstart", "-k", "gui/%d/%s" % (uid, LABEL)], dry=dry)
    else:
        run(["launchctl", "bootstrap", "gui/%d" % uid, str(PLIST)], dry=dry)
    if dry:
        return 0
    print("waiting for http://127.0.0.1:%d/healthz (model load takes a few seconds)" % port)
    deadline = time.time() + wait_s
    while time.time() < deadline:
        up, payload = healthz(port)
        if up:
            print("model server is up: %s" % payload.get("model", "unknown"))
            return 0
        time.sleep(2)
    print("model server did not answer within %ds; check %s" % (wait_s, LOG))
    return 1


PROBE = ("import mlx.core, mlx_lm, transformers;"
         "print('mlx %s, mlx-lm %s, transformers %s' %"
         " (mlx.core.__version__, mlx_lm.__version__, transformers.__version__))")


def deps_ok():
    if not VENV_PYTHON.exists():
        return False
    return subprocess.run([str(VENV_PYTHON), "-c", PROBE],
                          capture_output=True, text=True).returncode == 0


def pip_install(arguments, dry=False):
    """Use the venv's pip, or uv's, or bootstrap pip - in that order."""
    if subprocess.run([str(VENV_PYTHON), "-c", "import pip"],
                      capture_output=True).returncode == 0:
        return run([str(VENV_PYTHON), "-m", "pip", "install", "--quiet"] + arguments, dry=dry)
    uv = shutil.which("uv")
    if uv:
        return run([uv, "pip", "install", "--quiet", "--python", str(VENV_PYTHON)] + arguments,
                   dry=dry)
    run([str(VENV_PYTHON), "-m", "ensurepip", "--upgrade"], dry=dry)
    return run([str(VENV_PYTHON), "-m", "pip", "install", "--quiet"] + arguments, dry=dry)


def install(args):
    if not VENV_PYTHON.exists():
        run([sys.executable, "-m", "venv", str(VENV)], dry=args.dry_run)
    if deps_ok() and not args.force:
        print("dependencies already import; skipping pip (--force re-installs)")
    else:
        pip_install(["-r", str(REQUIREMENTS)], dry=args.dry_run)
        if not args.dry_run and not deps_ok():
            print("dependencies still do not import; see the pip output above")
            return 1
    render_plist(args.port, args.host, dry=args.dry_run)
    for pack, repo_id in PACKS.items():
        path = REPO / "models" / pack
        if not (path.is_dir() and any(path.iterdir())):
            print("missing pack %s; fetch it with:" % pack)
            print("  %s -m huggingface_hub.commands.huggingface_cli download %s"
                  % (VENV_PYTHON, repo_id))
            print("  (the 27B pack becomes models/bonsai-25-text via docs/models.md)")
    if args.no_start:
        print("installed; start it with: python3 scripts/setup.py --start")
        return 0
    return bootstrap(args.port, dry=args.dry_run)


def start(args):
    if not PLIST.exists():
        print("%s is not installed. Run --install first." % PLIST)
        return 1
    return bootstrap(args.port)


def stop(args):
    if not shutil.which("launchctl"):
        print("launchctl not found; this is the macOS path")
        return 1
    if not loaded():
        print("%s is not loaded; nothing to stop" % LABEL)
        return 0
    result = run(["launchctl", "bootout", "gui/%d/%s" % (os.getuid(), LABEL)], check=False)
    return 0 if result.returncode == 0 else 1


def uninstall(args):
    stop(args)
    if PLIST.exists():
        print("$ rm %s" % PLIST)
        if not args.dry_run:
            PLIST.unlink()
    print("kept: %s (venv) and %s (weights); remove them by hand if you want the disk back."
          % (VENV, REPO / "models"))


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    action = parser.add_mutually_exclusive_group()
    action.add_argument("--check", action="store_true", help="report what is missing (default)")
    action.add_argument("--install", action="store_true", help="venv, dependencies, plist, start")
    action.add_argument("--start", action="store_true", help="start the installed agent")
    action.add_argument("--stop", action="store_true", help="stop the agent")
    action.add_argument("--uninstall", action="store_true", help="remove the agent")
    parser.add_argument("--port", type=int, default=8090)
    parser.add_argument("--host", default="127.0.0.1")
    parser.add_argument("--no-start", action="store_true",
                        help="with --install: render the plist but do not start")
    parser.add_argument("--dry-run", action="store_true", help="print commands, change nothing")
    parser.add_argument("--force", action="store_true",
                        help="with --install: reinstall dependencies even if they import")
    args = parser.parse_args(argv)

    if args.check or not (args.install or args.start or args.stop or args.uninstall):
        return check(args.port)
    if args.install:
        return install(args)
    if args.start:
        return start(args)
    if args.stop:
        return stop(args)
    return uninstall(args)


if __name__ == "__main__":
    sys.exit(main())
