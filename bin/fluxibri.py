#!/usr/bin/env python3
"""Fluxibri's front door: ask, diagnose, queue and talk from any directory.

    fluxibri "Was ist der Plan für heute?"
    fluxibri doctor
    fluxibri status
    fluxibri fleet      # live health, models and latency across all nodes
    fluxibri dev on|off|status
    fluxibri hosts      # list the channels: host:port, capability, models
    fluxibri task "Fasse meine Notizen zusammen"
    fluxibri memory review|export
    fluxibri browser https://example.com/
    fluxibri feedback gut|schlecht   # label the last turn for the router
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
import urllib.parse
import urllib.request

REPO = Path(__file__).resolve().parents[1]
if str(REPO) not in sys.path:
    sys.path.insert(0, str(REPO))

from fluxibri.api import ApiError, ControlClient
from fluxibri.config import default_gate_url, default_socket, default_tasks_dir
from fluxibri.presentation import summarize_power_state
from fluxibri.tasks import VALID_TIERS, create_task
from fluxibri.voice_client import list_sessions, run_session

SCRIPTS = REPO / "scripts"
HARNESS = REPO / "harness"
VOICE = REPO / "voice"
DEFAULT_URL = default_gate_url()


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


def browser(argv):
    parser = argparse.ArgumentParser(prog="fluxibri browser",
                                     description="Öffne eine öffentliche Seite im Fluxibri-Browser.")
    parser.add_argument("url")
    args = parser.parse_args(argv)
    from fluxibri.tools import BROWSER_TOOL, FluxibriToolbox

    result = FluxibriToolbox(browser_enabled=True).run_tool(BROWSER_TOOL, {"url": args.url})
    print(result)
    return 1 if result.startswith("werkzeug-fehler:") else 0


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
    if power.get("error"):
        print("Energiemessung: %s" % power["error"])
    summary = summarize_power_state(power)
    soc_part = " | Akku %.0f %%" % summary["soc"] if summary["soc"] is not None else ""
    if not power.get("error"):
        print("%s  Sonne %.0f W | Haus %.0f W | Überschuss %.0f W%s" % (
            summary["icon"], summary["pv_w"], summary["load_w"],
            summary["surplus_w"], soc_part))
    wait_part = " — nächster Versuch in %s" % summary["wait"] if (not summary["allowed"] and summary["wait"]) else ""
    print("Entscheidung: %s (%s%s)" % (
        "erlaubt" if summary["allowed"] else "gerade nicht",
        summary["reason"], wait_part))
    if summary.get("dev_mode"):
        print("Hinweis: Testmodus aktiv (POWERGATE_MODE=off) — beenden mit 'fluxibri dev off'.")
    return 0


def fleet(argv):
    from fluxibri.fleet import main as fleet_main
    return fleet_main(argv)


def dev(argv):
    parser = argparse.ArgumentParser(prog="fluxibri dev")
    parser.add_argument("action", choices=("on", "off", "status"))
    args = parser.parse_args(argv)
    flag = {"on": "--dev-on", "off": "--dev-off", "status": "--dev-status"}[args.action]
    return run_script("setup.py", flag)


def hosts(argv):
    """Print the gate's channel table, grouped by host.

    Every channel has a host:port; the table makes the port convention
    (workstation gate :8091, MLX :8090, Jetson llama.cpp :8080,
    Pi NPU :8082 + voice :8085/:8086, T14s Hexagon :8087) readable in one pass.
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
    parser.add_argument("--tier", choices=VALID_TIERS, default="small")
    args = parser.parse_args(argv)
    tasks_dir = REPO / "tasks" if REPO != default_tasks_dir().parent else default_tasks_dir()
    path = create_task(" ".join(args.prompt), tasks_dir=tasks_dir, tier=args.tier)
    print("Aufgabe %s wartet auf Sonne. Ergebnis später in tasks/results/." % path.name)
    return 0


def feedback(argv):
    parser = argparse.ArgumentParser(prog="fluxibri feedback")
    parser.add_argument("label", choices=("gut", "schlecht"))
    parser.add_argument("--state-dir", default=None)
    args = parser.parse_args(argv)
    from fluxibri.feedback import record
    try:
        row = record(args.label,
                     Path(args.state_dir) if args.state_dir else None)
    except ValueError as error:
        print(error)
        return 1
    print("Notiert: Turn %s als %s bewertet." % (row["turn_id"], args.label))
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
        return 130


def managed_voice(argv, prog="fluxibri voice"):
    parser = argparse.ArgumentParser(prog=prog)
    parser.add_argument("--profile")
    parser.add_argument("--debug", action="store_true")
    parser.add_argument("--resume", nargs="?", const="last", metavar="SESSION_ID",
                        help="continue a saved conversation (default: the last one)")
    parser.add_argument("--list-sessions", action="store_true",
                        help="show saved conversations and exit")
    args = parser.parse_args(argv)
    socket_path = default_socket()
    try:
        client = ControlClient(socket_path, timeout=10)
        hello = client.call("system.hello")
        if hello.get("protocol") != 1:
            raise RuntimeError("unsupported session protocol")
        if args.list_sessions:
            return list_sessions(client)
        return run_session(client, profile=args.profile, debug=args.debug,
                           resume=args.resume or "")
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
    if command == "fleet":
        return fleet(rest)
    if command == "dev":
        return dev(rest)
    if command == "task":
        return task(rest)
    if command == "memory":
        from harness.memory_cli import main as memory_main
        return memory_main(rest)
    if command == "browser":
        return browser(rest)
    if command == "feedback":
        return feedback(rest)
    if command == "hosts":
        return hosts(rest)
    if command == "voice":
        return managed_voice(rest, prog="fluxibri voice")
    if command == "talk":
        return managed_voice(rest, prog="fluxibri talk")
    return ask(argv)


if __name__ == "__main__":
    sys.exit(main())
