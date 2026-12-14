#!/usr/bin/env python3
"""Fluxibri's front door: ask, diagnose, queue and talk from any directory.

    fluxibri "Was ist der Plan für heute?"
    fluxibri ask --resume [WORK_ID]
    fluxibri doctor
    fluxibri status
    fluxibri fleet      # live health, models and latency across all nodes
    fluxibri dev on|off|status
    fluxibri hosts      # list the channels: host:port, capability, models
    fluxibri task "Fasse meine Notizen zusammen"
    fluxibri tasks [TASK_ID]   # list waiting work or read one result
    fluxibri scheduler [status|start|stop]
    fluxibri chats [SESSION_ID]  # list or read saved conversations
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
import re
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
from fluxibri.presentation import scheduler_summary, summarize_power_state
from fluxibri.tasks import VALID_TIERS, create_task, scheduler_status, task_snapshot
from fluxibri.ui_strings import t
from fluxibri.version import VERSION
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
                                     description=t("cli.browser.command"))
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
        print(t("cli.status.unreachable", error=error))
        print(t("cli.status.unreachable.tip"))
        return 1
    if power.get("error"):
        print(t("cli.status.energy_error", error=power["error"]))
    summary = summarize_power_state(power)
    soc_part = t("cli.status.soc", percent=summary["soc"]) if summary["soc"] is not None else ""
    if not power.get("error"):
        print(t("cli.status.line", icon=summary["icon"], pv=summary["pv_w"],
                load=summary["load_w"], surplus=summary["surplus_w"], soc=soc_part))
    wait_part = (t("cli.status.next_attempt", wait=summary["wait"])
                 if not summary["allowed"] and summary["wait"] else "")
    print(t("cli.status.decision",
            decision=t("cli.status.allowed") if summary["allowed"] else t("cli.status.not_now"),
            reason=summary["reason"], wait=wait_part))
    if summary.get("dev_mode"):
        print(t("cli.status.dev_mode"))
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
        print(t("cli.channels.unreachable", error=error))
        return 1
    table = body.get("channels") or []
    if not table:
        print(t("cli.channels.empty"))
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
    try:
        path = create_task(" ".join(args.prompt), tasks_dir=default_tasks_dir(REPO), tier=args.tier)
    except (OSError, ValueError) as error:
        print(str(error), file=sys.stderr)
        return 1
    print(t("cli.task.queued", name=path.name))
    return 0


def _show_saved_text(value):
    print(re.sub(r"[\x00-\x08\x0b-\x1f\x7f-\x9f]", "", str(value)))


def tasks(argv):
    parser = argparse.ArgumentParser(prog="fluxibri tasks")
    parser.add_argument("id", nargs="?", default="")
    parser.add_argument("--json", action="store_true")
    args = parser.parse_args(argv)
    try:
        data = task_snapshot(default_tasks_dir(REPO), args.id)
    except KeyError:
        print(t("cli.tasks.missing", id=args.id), file=sys.stderr)
        return 1
    if args.json:
        print(json.dumps(data, ensure_ascii=False))
    elif args.id:
        _show_saved_text(t("cli.tasks.entry", **data))
        if data.get("state") == "pending":
            _show_saved_text(data["scheduler"]["message"])
        if data.get("answer"):
            _show_saved_text(data["answer"])
    else:
        _show_saved_text(data["scheduler"]["message"])
        rows = data["pending"] + data["finished"]
        if not rows:
            print(t("cli.tasks.empty"))
        for row in rows:
            _show_saved_text(t("cli.tasks.entry", **row))
    return 0


def scheduler(argv):
    parser = argparse.ArgumentParser(prog="fluxibri scheduler")
    parser.add_argument("action", choices=("status", "start", "stop"), nargs="?", default="status")
    args = parser.parse_args(argv)
    if args.action == "status":
        print(scheduler_summary(scheduler_status(default_tasks_dir(REPO))))
        return 0
    if sys.platform != "darwin":
        print(t("tasks.scheduler.manual"), file=sys.stderr)
        return 1
    return run_script("setup.py", "--" + args.action + "-scheduler")


def chats(argv):
    parser = argparse.ArgumentParser(prog="fluxibri chats")
    parser.add_argument("id", nargs="?")
    parser.add_argument("--note", metavar="FILE")
    parser.add_argument("--json", action="store_true")
    args = parser.parse_args(argv)
    if args.note and not args.id:
        parser.error("--note requires a conversation ID")
    client = ControlClient(default_socket(), timeout=10)
    try:
        if args.note:
            data = client.call("session.note", session_id=args.id, file=args.note)
        elif args.id:
            data = client.call("session.history", session_id=args.id)
        else:
            data = client.call("session.recent")
    except (ApiError, OSError) as error:
        print(t("cli.session.unavailable", error=error), file=sys.stderr)
        return 1
    if args.json:
        print(json.dumps(data, ensure_ascii=False))
    elif args.note:
        _show_saved_text(data["text"])
        if data["truncated"]:
            print(t("cli.chats.note_truncated"))
    elif args.id:
        for turn in data["turns"]:
            if failure := turn.get("failure"):
                _show_saved_text(t("cli.chats.failed_turn", user=turn["user"], message=failure["message"]))
            else:
                _show_saved_text(t("cli.chats.turn", **turn))
        if data.get("unanswered"):
            _show_saved_text(t("cli.chats.unanswered", **data["unanswered"]))
        for note in data.get("notes", ()):
            _show_saved_text(t("cli.chats.note", **note))
    else:
        if not data["sessions"]:
            print(t("cli.chats.empty"))
        for row in data["sessions"]:
            _show_saved_text(t("cli.chats.entry", **row))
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
    print(t("cli.feedback.saved", turn=row["turn_id"], label=row["label"]))
    return 0


def voice(argv, prog="fluxibri voice"):
    parser = argparse.ArgumentParser(prog=prog)
    parser.add_argument("--voice-dir", default=os.environ.get(
        "FLUXIBRI_VOICE_DIR", str(VOICE)))
    args = parser.parse_args(argv)
    voice_dir = Path(args.voice_dir).expanduser()
    script = voice_dir / "talk.sh"
    if not script.exists():
        print(t("cli.voice.not_set_up", script=script))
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
        print(t("cli.session.unavailable", error=error))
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
            print(t("cli.session.unreachable", error=error))
            return 1
        print(json.dumps(result, ensure_ascii=False, indent=2))
        return 0
    if args.action == "validate":
        from fluxibri.config import load
        try:
            effective = load()
        except ValueError as error:
            print(t("cli.config.invalid", error=error))
            return 1
        print(t("cli.config.valid", profiles=len(effective["profiles"])))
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
            print(t("cli.service.start_failed", error=error))
            return 1
        if result:
            print(t("cli.service.action_failed"))
        return result
    print(t("cli.service.unknown", action=args.action))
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
    if argv[0] in ("--version", "version"):
        print("Fluxibri " + VERSION)
        return 0
    if argv[0] in ("tui", "ui"):
        from fluxibri.tui import main as tui_main
        return tui_main(argv[1:])
    if argv[0] == "service":
        return service(argv[1:])
    command, rest = argv[0], argv[1:]
    if command == "ask":
        return run_harness("ask.py", *rest)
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
    if command == "tasks":
        return tasks(rest)
    if command == "scheduler":
        return scheduler(rest)
    if command == "chats":
        return chats(rest)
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
