#!/usr/bin/env python3
"""Fluxibri's front door: ask, diagnose, queue and talk from any directory.

    fluxibri "Was ist der Plan für heute?"
    fluxibri doctor
    fluxibri status
    fluxibri hosts      # list the channels: host:port, capability, models
    fluxibri task "Fasse meine Notizen zusammen"
    fluxibri voice
    fluxibri talk        # compatibility alias for voice

The command resolves its own checkout, so a symlinked ~/bin/fluxibri works
from a Finder-launched terminal as well as from a shell in the repository.
"""
from __future__ import annotations

import argparse
import json
import os
from pathlib import Path
import subprocess
import sys
import urllib.error
import urllib.request

REPO = Path(__file__).resolve().parents[1]
if str(REPO) not in sys.path:
    sys.path.insert(0, str(REPO))

from fluxibri.api import ApiError, ControlClient
from fluxibri.config import default_socket
from fluxibri.voice_client import run_session
SCRIPTS = REPO / "scripts"
HARNESS = REPO / "harness"
VOICE = REPO / "voice"
DEFAULT_URL = os.environ.get("FLUXIBRI_URL", "http://127.0.0.1:8091")


def run_script(name, *args):
    return subprocess.call([sys.executable, str(SCRIPTS / name), *args])


def run_harness(name, *args):
    return subprocess.call([sys.executable, str(HARNESS / name), *args])


def ask(argv):
    parser = argparse.ArgumentParser(prog="fluxibri", description=__doc__)
    parser.add_argument("question", nargs="+")
    parser.add_argument("--url", default=DEFAULT_URL)
    parser.add_argument("--model")
    args = parser.parse_args(argv)
    command = ["--url", args.url]
    if args.model:
        command += ["--model", args.model]
    command.append(" ".join(args.question))
    return run_harness("ask.py", *command)


def doctor(argv):
    parser = argparse.ArgumentParser(prog="fluxibri doctor")
    parser.add_argument("--url", default=DEFAULT_URL)
    args = parser.parse_args(argv)
    return run_script("doctor.py", "--url", args.url)


def status(argv):
    parser = argparse.ArgumentParser(prog="fluxibri status")
    parser.add_argument("--url", default=DEFAULT_URL)
    args = parser.parse_args(argv)
    try:
        with urllib.request.urlopen(args.url + "/power", timeout=5) as response:
            power = json.loads(response.read())
    except (urllib.error.URLError, OSError, ValueError) as error:
        print("Fluxibri ist nicht erreichbar: %s" % error)
        print("Starte die Anmeldung neu oder führe im Projektordner aus: bash install.sh")
        return 1
    signals = power.get("signals") or {}
    decision = power.get("decision") or {}
    if power.get("error"):
        print("Energiemessung: %s" % power["error"])
    else:
        print("Sonne %.0f W | Haus %.0f W | Überschuss %.0f W" % (
            signals.get("pv_w", 0), signals.get("load_w", 0),
            decision.get("surplus_w", 0)))
    print("Entscheidung: %s (%s)" % (
        "erlaubt" if decision.get("allowed") else "gerade nicht",
        decision.get("reason", "unbekannt")))
    return 0


def hosts(argv):
    """Print the gate's channel table, grouped by host.

    Every channel has a host:port; the table makes the port convention
    (workstation gate :8091, MLX :8090, Jetson llama.cpp :8080 + gate :8090,
    Pi text :8083 + NPU :8082 + voice :8085/:8086) readable in one pass.
    """
    parser = argparse.ArgumentParser(prog="fluxibri hosts")
    parser.add_argument("--url", default=DEFAULT_URL)
    args = parser.parse_args(argv)
    try:
        with urllib.request.urlopen(args.url + "/channels", timeout=5) as response:
            body = json.loads(response.read())
    except (urllib.error.URLError, OSError, ValueError) as error:
        print("Fluxibri-Gate nicht erreichbar: %s" % error)
        return 1
    table = body.get("channels") or []
    if not table:
        print("Gate listet keine Channels.")
        return 1
    # Group by (host, scheme) so one host shows up once.
    by_host: dict = {}
    for c in table:
        parsed = urllib.parse.urlparse(c.get("base") or "")
        host = parsed.hostname or "?"
        port = parsed.port or (443 if parsed.scheme == "https" else 80)
        by_host.setdefault(host, []).append(c)
    print("Fluxibri-Gate @ %s — %d Channels:" % (args.url, len(table)))
    for host in sorted(by_host):
        print("\n  %s" % host)
        for c in sorted(by_host[host], key=lambda x: (x["name"])):
            parsed = urllib.parse.urlparse(c["base"])
            port = parsed.port or (443 if parsed.scheme == "https" else 80)
            models = c.get("models") or []
            model_str = ", ".join(models) if models else "-"
            print("    %-12s %-8s %-7s port %-5s draw %-5sW models: %s" % (
                c.get("name", "?"), c.get("capability", "?"),
                c.get("energy_class", "?"), port, c.get("draw_w", 0), model_str))
    return 0


def task(argv):
    parser = argparse.ArgumentParser(prog="fluxibri task")
    parser.add_argument("prompt", nargs="+")
    parser.add_argument("--tier", choices=("small", "large", "background"), default="small")
    args = parser.parse_args(argv)
    tasks = REPO / "tasks"
    tasks.mkdir(exist_ok=True)
    # Never reuse a number whose result is already in the ledger.
    used = {p.stem for folder in (tasks, tasks / "done", tasks / "results")
            for p in folder.glob("*.json")}
    for number in range(1, 10000):
        name = "%03d" % number
        if name not in used:
            break
    path = tasks / (name + ".json")
    path.write_text(json.dumps({"prompt": " ".join(args.prompt),
                                "min_tier": args.tier}, ensure_ascii=False) + "\n",
                    encoding="utf-8")
    print("Aufgabe %s wartet auf Sonne. Ergebnis später in tasks/results/." % path.name)
    return 0


def voice(argv, prog="fluxibri voice"):
    parser = argparse.ArgumentParser(prog=prog)
    parser.add_argument("--voice-dir", default=os.environ.get(
        "FLUXIBRI_VOICE_DIR", str(VOICE)))
    args = parser.parse_args(argv)
    voice_dir = Path(args.voice_dir).expanduser()
    script = voice_dir / "talk.sh"
    if not script.exists():
        print("Die Sprachkette ist noch nicht eingerichtet: %s" % script)
        print("Erwartet wird %s im selben Checkout." % VOICE)
        return 1
    env = dict(os.environ)
    env.setdefault("GATE_URL", DEFAULT_URL)
    try:
        return subprocess.call([str(script)], cwd=str(voice_dir), env=env)
    except KeyboardInterrupt:
        # Ctrl+C belongs to the conversation, not to a Python traceback.
        # The terminal signals the whole foreground process group, so the
        # script and server have already received it too. Return the
        # conventional SIGINT status while talk.sh does its own cleanup.
        return 130


def managed_voice(argv, prog="fluxibri voice"):
    parser = argparse.ArgumentParser(prog=prog)
    parser.add_argument("--profile")
    parser.add_argument("--debug", action="store_true")
    args = parser.parse_args(argv)
    socket_path = default_socket()
    try:
        client = ControlClient(socket_path, timeout=10)
        hello = client.call("system.hello")
        if hello.get("protocol") != 1:
            raise RuntimeError("unsupported session protocol")
        return run_session(client, profile=args.profile, debug=args.debug)
    except (OSError, ConnectionError, ApiError, RuntimeError, ValueError) as error:
        print("Fluxibri Session-Dienst ist nicht verfügbar: %s" % error)
        return 1


def service(argv):
    parser = argparse.ArgumentParser(prog="fluxibri service")
    parser.add_argument("action", choices=("status", "start", "stop", "restart",
                                            "config", "reload", "validate"))
    parser.add_argument("--socket", default=str(default_socket()))
    args = parser.parse_args(argv)
    socket_path = Path(args.socket).expanduser()
    if args.action in ("status", "config", "reload"):
        method = {"status": "system.hello", "config": "config.effective",
                  "reload": "config.reload"}[args.action]
        try:
            result = ControlClient(socket_path).call(method)
        except (OSError, ConnectionError, ApiError) as error:
            print("Fluxibri Session-Dienst ist nicht erreichbar: %s" % error)
            return 1
        print(json.dumps(result, ensure_ascii=False, indent=2))
        return 0
    if args.action == "validate":
        from fluxibri.config import load
        try:
            effective = load()
        except ValueError as error:
            print("Konfiguration ungültig: %s" % error)
            return 1
        print("Konfiguration gültig (%s Profile)." % len(effective["profiles"]))
        return 0
    # Start/restart installs or bootstraps the one per-user LaunchAgent;
    # never launch a second daemon process directly from the CLI.
    setup_action = {
        "start": "--start-session",
        "stop": "--stop-session",
        "restart": "--restart-session",
    }.get(args.action)
    if setup_action:
        environment = dict(os.environ)
        environment["FLUXIBRI_SESSION_SOCKET"] = str(socket_path)
        try:
            result = subprocess.call(
                [sys.executable, str(SCRIPTS / "setup.py"), setup_action],
                cwd=str(REPO), env=environment)
        except OSError as error:
            print("Benutzerdienst konnte nicht über launchd gestartet werden: %s" % error)
            return 1
        if result:
            print("Benutzerdienst-Aktion fehlgeschlagen; prüfe launchd und "
                  "~/Library/Logs/fluxibri-sessiond.log.")
        return result
    print("Unbekannte Aktion: %s" % args.action)
    return 2


def main(argv=None):
    argv = list(sys.argv[1:] if argv is None else argv)
    if not argv:
        try:
            from fluxibri.tui import run as run_tui
            return run_tui(default_socket())
        except KeyboardInterrupt:
            return 130
    if argv[0] in ("-h", "--help", "help"):
        print(__doc__.strip())
        return 0
    if argv[0] in ("tui", "ui"):
        from fluxibri.tui import main as tui_main
        return tui_main(argv[1:])
    if argv[0] == "service":
        return service(argv[1:])
    command, rest = argv[0], argv[1:]
    if command == "doctor":
        return doctor(rest)
    if command == "status":
        return status(rest)
    if command == "task":
        return task(rest)
    if command == "hosts":
        return hosts(rest)
    if command == "voice":
        return managed_voice(rest, prog="fluxibri voice")
    if command == "talk":
        return managed_voice(rest, prog="fluxibri talk")
    return ask(argv)


if __name__ == "__main__":
    sys.exit(main())
