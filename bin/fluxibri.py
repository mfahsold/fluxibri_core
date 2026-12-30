#!/usr/bin/env python3
"""Fluxibri's front door: ask, diagnose, queue and talk from any directory.

    fluxibri             # terminal menu and quick guide (press 5)
    fluxibri "Was ist der Plan für heute?"
    fluxibri ask --resume [WORK_ID]
    fluxibri ask --memory-only "Wie heißt unser Fahrradanhänger?"
    fluxibri doctor
    fluxibri network show|check|mode|map|unmap|apply
    fluxibri status [--json]
    fluxibri fleet      # live health, models and latency across all nodes
    fluxibri dev on|off|status
    fluxibri hosts      # list the channels: host:port, capability, models
    fluxibri task "Fasse meine Notizen zusammen"
    fluxibri task --receipts FIRST SECOND
    fluxibri tasks [TASK_ID]   # list waiting work or read one result
    fluxibri scheduler [status|start|stop]
    fluxibri chats [SESSION_ID]  # list or read saved conversations
    fluxibri memory search|review|export
    fluxibri browser https://example.com/
    fluxibri photo       # camera, preview and local portrait rendering on the Mac
    fluxibri 3d          # create, inspect and export a local 3D design
    fluxibri map PLACE [PLACE]  # locate places in the installed local map
    fluxibri mcp         # read-only status tools over MCP stdio
    fluxibri acp         # editor integration over ACP stdio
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
import shutil
import subprocess
import sys
import urllib.error
import urllib.parse
import urllib.request

REPO = Path(__file__).resolve().parents[1]
# The script's directory can otherwise shadow the package when PYTHONPATH
# already contains the checkout farther down the import path.
if sys.path[:1] != [str(REPO)]:
    sys.path.insert(0, str(REPO))

from fluxibri.api import ApiError, ControlClient
from fluxibri.config import default_gate_url, default_socket, default_tasks_dir
from fluxibri.gate_http import (
    LOCAL_DISPLAY_HOST,
    channel_display_host,
    channel_is_tunneled,
)
from fluxibri.native import control_binary
from fluxibri.photo_booth import is_shortcut as photo_shortcut, main as photo_booth
from fluxibri.power import PowerClient, workspace_power
from fluxibri.presentation import scheduler_summary, summarize_power_state
from fluxibri.tasks import (VALID_TIERS, create_receipt_task, create_task,
                            scheduler_status, task_snapshot)
from fluxibri.terminal import saved_text
from fluxibri.ui_strings import t
from fluxibri.version import VERSION
from fluxibri.voice_client import list_sessions, run_session

SCRIPTS = REPO / "scripts"
HARNESS = REPO / "harness"
DEFAULT_URL = default_gate_url()

# One structured catalogue for `fluxibri --help` and `fluxibri help`. Keep
# the same grouping in docs/integration-guide.md when commands change.
HELP_SECTIONS = (
    ("Ask and voice", (
        ('fluxibri "<question>"', "ask through Powergate (short form)"),
        ("fluxibri ask [--model M] [--context-session ID] <question>", "ask with options"),
        ("fluxibri voice [--resume] [--list-sessions]", "managed voice session"),
        ("fluxibri feedback gut|schlecht", "label the last turn for routing"),
    )),
    ("Status and fleet", (
        ("fluxibri status [--json] [--url URL]", "power, vision, voice and queue summary"),
        ("fluxibri fleet", "live probe of gate, workers, channels and services"),
        ("fluxibri nodes [list|check|register|deploy]", "guided onboarding and rollout for nodes"),
        ("fluxibri doctor", "diagnose the installed chain"),
        ("fluxibri hosts [--url URL]", "list configured channels by host"),
        ("fluxibri models [list|bench|rank|route|swap|unload|rollback]", "inspect, benchmark, route, and swap local models"),
        ("fluxibri dev on|off|status", "temporary development energy override"),
    )),
    ("Work and memory", (
        ("fluxibri task [--tier T] <prompt>", "queue background work for solar surplus"),
        ("fluxibri task --receipts FIRST SECOND", "queue a receipt comparison"),
        ("fluxibri tasks [ID] [--json]", "list queued work or read one result"),
        ("fluxibri scheduler [status|start|stop]", "inspect or control the scheduler"),
        ("fluxibri chats [ID] [--note FILE] [--json]", "list or read saved conversations"),
        ("fluxibri memory search|review|export", "search, review or export local memories"),
        ("fluxibri browser URL", "open a public page in the local browser"),
    )),
    ("Media and maps", (
        ("fluxibri photo", "Photo Booth capture, preview and rendering on macOS"),
        ("fluxibri 3d create|list|status|export|share|unshare", "durable 3D design and export"),
        ("fluxibri map PLACE...", "locate places in the installed local map"),
    )),
    ("Clients and integrations", (
        ("fluxibri acp", "ACP editor bridge over stdio"),
        ("fluxibri mcp [--socket PATH]", "read-only status and queue tools over MCP stdio"),
        ("fluxibri desktop status|setup|doctor|config|run|ui|mcp", "DeskDive desktop bridge through Powergate"),
        ("fluxibri workspace status|install|login|resolve", "optional EdgeEver collaborative workspace"),
        ("fluxibri tui", "start the terminal menu explicitly"),
    )),
    ("Service and configuration", (
        ("fluxibri service status|start|stop|restart|config|reload|validate", "manage the local session service"),
        ("fluxibri network show|check|mode|map|unmap|apply", "inspect or change network settings"),
        ("fluxibri version", "print the installed version"),
    )),
)


def render_help() -> str:
    lines = [
        "Fluxibri — solar-powered local AI",
        "",
        "Usage:",
        "  fluxibri                 # voice-first terminal menu",
        '  fluxibri "<question>"    # ask through Powergate',
        "  fluxibri <command> [options]",
    ]
    for heading, rows in HELP_SECTIONS:
        lines.extend(["", heading])
        width = min(52, max(len(usage) for usage, _summary in rows))
        for usage, summary in rows:
            if len(usage) <= width:
                lines.append("  %-*s  %s" % (width, usage, summary))
            else:
                lines.append("  %s" % usage)
                lines.append("    %s" % summary)
    lines.extend([
        "",
        "Docs: docs/index.md · Integrator guide: docs/integration-guide.md",
        "Every command also accepts --help for its own options.",
    ])
    return "\n".join(lines)


def run_script(name, *args):
    return subprocess.call([sys.executable, str(SCRIPTS / name), *args])


def run_harness(name, *args):
    return subprocess.call([sys.executable, str(HARNESS / name), *args])


def ask(argv):
    parser = argparse.ArgumentParser(prog="fluxibri", description="Ask a question through Powergate.")
    parser.add_argument("question", nargs="+")
    parser.add_argument("--url", default=DEFAULT_URL)
    parser.add_argument("--model")
    parser.add_argument("--context-session", metavar="SESSION_ID")
    args = parser.parse_args(argv)
    command = ["--url", args.url]
    if args.model:
        command += ["--model", args.model]
    if args.context_session:
        command += ["--context-session", args.context_session]
    command.append(" ".join(args.question))
    return run_harness("ask.py", *command)


def browser(argv):
    parser = argparse.ArgumentParser(prog="fluxibri browser",
                                     description=t("cli.browser.command"))
    parser.add_argument("url")
    args = parser.parse_args(argv)
    from fluxibri.i18n import is_tool_error
    from fluxibri.tools import BROWSER_TOOL, FluxibriToolbox

    result = FluxibriToolbox(browser_enabled=True).run_tool(BROWSER_TOOL, {"url": args.url})
    print(result)
    return 1 if is_tool_error(result) else 0


def doctor(argv):
    return run_script("doctor.py", *argv)


def status(argv):
    parser = argparse.ArgumentParser(prog="fluxibri status")
    parser.add_argument("--url", help=t("cli.status.url"))
    parser.add_argument("--json", action="store_true", help=t("cli.status.json"))
    args = parser.parse_args(argv)
    if args.json and args.url is None:
        binary = control_binary()
        if binary:
            result = subprocess.run([str(binary), "status", str(default_socket())], capture_output=True, text=True)
            if result.returncode == 0:
                print(result.stdout, end="")
                return 0
        try:
            print(json.dumps(ControlClient(default_socket()).workspace_status(), ensure_ascii=False))
            return 0
        except (ApiError, OSError, ValueError):
            pass
    power = PowerClient(args.url or DEFAULT_URL).status()
    if args.json:
        print(json.dumps({"power": workspace_power(power)}, ensure_ascii=False))
        return 0 if power["reachable"] else 1
    if not power["reachable"]:
        print(t("cli.status.unreachable", error=power.get("error", "")))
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
    if summary["vision_configured"]:
        vision_wait = (t("cli.status.next_attempt", wait=summary["vision_wait"])
                       if not summary["vision_ok"] and summary["vision_wait"] else "")
        print(t("cli.status.vision",
                decision=(t("cli.status.allowed") if summary["vision_ok"]
                          else t("cli.status.not_now")),
                reason=(summary["vision_reason"] if not summary["vision_ok"]
                        else t("power.reason.enough")),
                wait=vision_wait))
    if summary.get("dev_mode"):
        print(t("cli.status.dev_mode"))
    elif summary["simulated"]:
        print(t("power.source.simulated"))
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
            body = json.loads(response.read(2 * 1024 * 1024))
    except (urllib.error.URLError, OSError, ValueError) as error:
        print(t("cli.channels.unreachable", error=error))
        return 1
    table = body.get("channels") or []
    if not table:
        print(t("cli.channels.empty"))
        return 1
    # Group by logical host (io_host_group for voice, host_group otherwise).
    by_host: dict = {}
    for c in table:
        host = channel_display_host(c)
        by_host.setdefault(host, []).append(c)
    print("Fluxibri-Gate @ %s — %d Channels:" % (args.url, len(table)))
    for host in sorted(by_host, key=lambda h: (0 if h == LOCAL_DISPLAY_HOST else 1, h)):
        print("\n  %s" % host)
        for c in sorted(by_host[host], key=lambda x: (x["name"])):
            parsed = urllib.parse.urlparse(c["base"])
            port = parsed.port or (443 if parsed.scheme == "https" else 80)
            port_str = "%s (tunnel)" % port if channel_is_tunneled(c) else str(port)
            models = c.get("models") or []
            model_str = ", ".join(models) if models else "-"
            mode = "on-demand" if c.get("on_demand") else "resident"
            if c.get("circuit_open"):
                mode += ",circuit-open"
            last = c.get("last_outcome") or "-"
            print("    %-14s %-8s %-7s %-11s port %-14s draw %-5sW last=%-14s models: %s" % (
                c.get("name", "?"), c.get("capability", "?"),
                c.get("energy_class", "?"), mode, port_str, c.get("draw_w", 0),
                last, model_str))
    return 0


def task(argv):
    parser = argparse.ArgumentParser(prog="fluxibri task")
    parser.add_argument("prompt", nargs="*")
    parser.add_argument("--tier", choices=VALID_TIERS)
    parser.add_argument("--receipts", nargs=2, metavar=("FIRST", "SECOND"),
                        help="compare two local receipt files when solar power is available")
    args = parser.parse_args(argv)
    if args.receipts and (args.prompt or args.tier):
        parser.error("--receipts uses the two files and waits for background power")
    if not (args.receipts or args.prompt):
        parser.error("provide a prompt or --receipts FIRST SECOND")
    directory = default_tasks_dir(REPO)
    try:
        path = (create_receipt_task([os.path.abspath(os.path.expanduser(path)) for path in args.receipts],
                                    tasks_dir=directory) if args.receipts
                else create_task(" ".join(args.prompt), tasks_dir=directory, tier=args.tier or "small"))
    except (OSError, ValueError) as error:
        print(str(error), file=sys.stderr)
        return 1
    print(t("cli.task.queued", name=path.name))
    return 0


def _show_saved_text(value):
    print(saved_text(value))


def _stdout_is_tty() -> bool:
    try:
        return bool(sys.stdout.isatty())
    except Exception:
        return False


def _format_cli_answer(value) -> str:
    cleaned = saved_text(value)
    if (
        not cleaned
        or "```" not in cleaned
        or "openui" not in cleaned.lower()
        or not _stdout_is_tty()
    ):
        return cleaned
    from fluxibri.openui import render_answer_terminal

    cols = shutil.get_terminal_size((78, 24)).columns
    width = max(44, min(96, cols)) if cols >= 44 else max(28, cols)
    use_color = not (os.environ.get("NO_COLOR") or os.environ.get("TERM") == "dumb")
    return render_answer_terminal(cleaned, width=width, color=use_color)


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
    elif args.id and data.get("kind") == "model3d":
        from fluxibri.model3d_cli import show
        show(data)
    elif args.id:
        _show_saved_text(t("cli.tasks.entry", **data))
        if data.get("state") == "pending":
            _show_saved_text(data["scheduler"]["message"])
            if data.get("detail"):
                _show_saved_text(data["detail"])
        if data.get("answer"):
            print(_format_cli_answer(data["answer"]))
    else:
        _show_saved_text(data["scheduler"]["message"])
        rows = data["pending"] + data["finished"] + data.get("model3d", [])
        if not rows:
            print(t("cli.tasks.empty"))
        for row in rows:
            _show_saved_text(t("cli.tasks.entry", **row))
    return 0


def scheduler(argv):
    parser = argparse.ArgumentParser(prog="fluxibri scheduler")
    parser.add_argument("action", choices=("status", "start", "stop"), nargs="?", default="status")
    parser.add_argument("--model3d-only", action="store_true", help=t("model3d.scheduler_only"))
    args = parser.parse_args(argv)
    if args.model3d_only and args.action != "start":
        parser.error(t("model3d.scheduler_start_only"))
    if args.action == "status":
        print(scheduler_summary(scheduler_status(default_tasks_dir(REPO))))
        return 0
    if sys.platform != "darwin":
        print(t("tasks.scheduler.manual"), file=sys.stderr)
        return 1
    options = ["--model3d-only"] if args.model3d_only else []
    return run_script("setup.py", "--" + args.action + "-scheduler", *options)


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
        print(_format_cli_answer(data["text"]))
        if data["truncated"]:
            print(t("cli.chats.note_truncated"))
    elif args.id:
        for turn in data["turns"]:
            if failure := turn.get("failure"):
                _show_saved_text(t("cli.chats.failed_turn", user=turn["user"], message=failure["message"]))
            else:
                rendered_turn = {
                    **turn,
                    "user": saved_text(turn["user"]),
                    "assistant": _format_cli_answer(turn["assistant"]),
                }
                print(t("cli.chats.turn", **rendered_turn))
        if data.get("unanswered"):
            _show_saved_text(t("cli.chats.unanswered", **data["unanswered"]))
        work = data.get("work_checkpoint")
        if work:
            from fluxibri.presentation import format_work_status
            status = format_work_status(work)
            if status:
                _show_saved_text(status)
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


def desktop(argv):
    """Configure and launch the DeskDive desktop bridge through Powergate."""
    from fluxibri import desktop as desktop_bridge

    args = list(argv)
    config_arg = None
    if "--config" in args:
        index = args.index("--config")
        if index + 1 >= len(args):
            print("--config requires a path", file=sys.stderr)
            return 2
        config_arg = Path(args[index + 1])
        del args[index:index + 2]
    if not args or args[0] in ("-h", "--help"):
        print(t("cli.desktop.help"))
        print("  fluxibri desktop status [--json]")
        print("  fluxibri desktop setup [--force]")
        print("  fluxibri desktop doctor [--json]")
        print("  fluxibri desktop config [--write] [--force]")
        print("  fluxibri desktop mcp [--print-config] [--with-hud]")
        print("  fluxibri desktop run|ui|daemon|session [options]")
        print(t("cli.desktop.mcp_hint"))
        return 0
    action, rest = args[0], args[1:]
    try:
        if action == "status":
            summary = desktop_bridge.status(gate_url=DEFAULT_URL, config=config_arg)
            if "--json" in rest:
                print(json.dumps(summary, ensure_ascii=False, indent=2))
                return 0 if summary["installed"] else 1
            if summary["installed"]:
                print(t("cli.desktop.installed", version=summary["version"],
                        binary=summary["binary"]))
            else:
                print(t("cli.desktop.not_installed",
                        release=desktop_bridge.PINNED_RELEASE))
            print(t("cli.desktop.config", path=summary["config"],
                    state=("exists" if summary["config_exists"] else "missing")))
            doctored = summary.get("doctor") or {}
            if doctored:
                print(t("cli.desktop.doctor",
                        status=("ok" if doctored.get("status") == "ok" else
                                doctored.get("error") or doctored.get("status") or "failed")))
            daemon = summary.get("daemon") or {}
            if daemon:
                print(t("cli.desktop.daemon",
                        state=("available" if daemon.get("ok") else
                               daemon.get("error") or "unavailable")))
            session = summary.get("session") or {}
            if session:
                print(t("cli.desktop.session",
                        state=("available" if session.get("ok") else
                               session.get("error") or "unavailable")))
            power = summary.get("power") or {}
            if power:
                decision = power.get("decision") or {}
                print(t("cli.desktop.powergate",
                        state=("reachable" if power.get("reachable") and
                               decision.get("allowed") else
                               "limited" if power.get("reachable") else "unreachable")))
            if summary["installed"]:
                print(t("cli.desktop.run_hint"))
            return 0 if summary["installed"] else 1
        if action == "setup":
            path = desktop_bridge.write_config(config_arg, gate_url=DEFAULT_URL,
                                               force="--force" in rest)
            print(t("cli.desktop.config_written", path=path))
            if desktop_bridge.find_binary():
                payload = desktop_bridge.doctor(path)
                print(t("cli.desktop.doctor",
                        status=("ok" if payload.get("status") == "ok" else
                                payload.get("error") or payload.get("status") or "failed")))
            else:
                print(t("cli.desktop.not_installed",
                        release=desktop_bridge.PINNED_RELEASE))
            return 0
        if action == "doctor":
            binary = desktop_bridge.find_binary()
            if not binary:
                print(t("cli.desktop.not_installed",
                        release=desktop_bridge.PINNED_RELEASE), file=sys.stderr)
                return 1
            path = Path(config_arg).expanduser() if config_arg else desktop_bridge.default_config_path()
            payload = desktop_bridge.doctor(path if path.exists() else None, binary)
            if "--json" in rest:
                print(json.dumps(payload, ensure_ascii=False, indent=2))
                return 0 if payload.get("status") == "ok" else 1
            if payload.get("error"):
                print(payload["error"], file=sys.stderr)
                return 1
            for check in payload.get("checks") or []:
                marker = "ok" if check.get("ok") else "FAIL"
                line = "  [%s] %s: %s" % (marker, check.get("name", "?"),
                                         check.get("detail", ""))
                print(line)
                if not check.get("ok") and check.get("fix"):
                    print("        fix: %s" % check["fix"])
            status_text = payload.get("status", "unknown")
            print(t("cli.desktop.doctor", status=status_text))
            return 0 if status_text == "ok" else 1
        if action == "config":
            if "--write" in rest or "--force" in rest:
                path = desktop_bridge.write_config(config_arg, gate_url=DEFAULT_URL,
                                                   force="--force" in rest)
                print(t("cli.desktop.config_written", path=path))
                return 0
            path = Path(config_arg).expanduser() if config_arg else desktop_bridge.default_config_path()
            if path.exists():
                print(path.read_text(encoding="utf-8"), end="")
            else:
                print(desktop_bridge.config_text(DEFAULT_URL), end="")
            return 0
        if action == "mcp":
            headless = "--with-hud" not in rest
            extra = [item for item in rest if item not in
                     ("--print-config", "--with-hud", "--headless")]
            if "--print-config" in rest:
                print(json.dumps(desktop_bridge.mcp_config(config_arg, headless=headless),
                                 ensure_ascii=False, indent=2))
                return 0
            path = desktop_bridge.ensure_config(config_arg, gate_url=DEFAULT_URL)
            command = desktop_bridge.mcp_argv(config=path, headless=headless, extra=extra)
            os.execv(command[0], command)
        if action in ("run", "ui", "daemon", "session"):
            path = desktop_bridge.ensure_config(config_arg, gate_url=DEFAULT_URL)
            command = desktop_bridge.launch_argv(action, rest, config=path)
            os.execv(command[0], command)
        print("unknown desktop action: %s" % action, file=sys.stderr)
        return 2
    except desktop_bridge.DesktopError as error:
        print(str(error), file=sys.stderr)
        return 1


def service(argv):
    parser = argparse.ArgumentParser(prog="fluxibri service")
    parser.add_argument("action", choices=("status", "start", "stop", "restart",
                                            "config", "reload", "validate"))
    parser.add_argument("--socket", type=Path)
    args = parser.parse_args(argv)
    if args.action in ("status", "config", "reload"):
        socket_path = args.socket.expanduser() if args.socket is not None else default_socket()
        method = {"status": "system.hello", "config": "config.effective",
                  "reload": "config.reload"}[args.action]
        try:
            fields = {"include_document_roots": True} if args.action == "config" else {}
            result = ControlClient(socket_path).call(method, **fields)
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
        if args.socket is not None:
            environment["FLUXIBRI_SESSION_SOCKET"] = str(args.socket.expanduser().absolute())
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
        print(render_help())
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
    if command == "acp":
        os.execv(sys.executable, [sys.executable, str(REPO / "bridges" / "acp" / "bridge.py"), *rest])
    if command == "mcp":
        parser = argparse.ArgumentParser(prog="fluxibri mcp", description=t("cli.mcp.help"))
        parser.add_argument("--socket", type=Path, default=default_socket())
        args = parser.parse_args(rest)
        binary = control_binary()
        if not binary:
            print(t("cli.mcp.build"), file=sys.stderr)
            return 1
        os.execv(str(binary), [str(binary), "mcp", str(args.socket.expanduser()), VERSION])
    if command == "photo":
        return photo_booth(rest)
    if command == "desktop":
        return desktop(rest)
    if command == "3d":
        from fluxibri.model3d_cli import main as model3d_main
        return model3d_main(rest)
    if command == "map":
        from fluxibri.map_cli import main as map_main
        return map_main(rest)
    from fluxibri.map_cli import shortcut as map_shortcut
    if (places := map_shortcut(" ".join(rest) if command == "ask" else " ".join(argv))) is not None:
        from fluxibri.map_cli import show as show_map
        return show_map(places)
    if ((len(argv) == 1 and photo_shortcut(command))
            or (command == "ask" and len(rest) == 1 and photo_shortcut(rest[0]))):
        return photo_booth([])
    if command == "ask":
        return run_harness("ask.py", *rest)
    if command == "doctor":
        return doctor(rest)
    if command == "network":
        from fluxibri.network import main as network_main
        return network_main(rest)
    if command == "status":
        return status(rest)
    if command == "fleet":
        return fleet(rest)
    if command == "nodes":
        return run_script("onboard_node.py", *rest)
    if command == "workspace":
        sub = rest[0] if rest else "status"
        if sub == "install":
            return run_script("install_edgeever.py", *rest[1:])
        return subprocess.call([sys.executable, "-m", "fluxibri.edgeever_bridge", sub, *rest[1:]], cwd=str(REPO))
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
    if command == "models":
        from fluxibri.models_ctl import main as models_main
        return models_main(rest)
    if command == "voice":
        return managed_voice(rest, prog="fluxibri voice")
    if command == "talk":
        return managed_voice(rest, prog="fluxibri talk")
    return ask(argv)


if __name__ == "__main__":
    sys.exit(main())
