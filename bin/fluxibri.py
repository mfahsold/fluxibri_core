#!/usr/bin/env python3
"""Fluxibri's front door: ask, diagnose, queue and talk from any directory.

    fluxibri "Was ist der Plan für heute?"
    fluxibri doctor
    fluxibri status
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


def main(argv=None):
    argv = list(sys.argv[1:] if argv is None else argv)
    if not argv:
        print(__doc__.strip())
        return 2
    if argv[0] in ("-h", "--help", "help"):
        print(__doc__.strip())
        return 0
    if argv[0] == "tui":
        # The unified voice-first TUI is the target interface. Do not pretend
        # it exists before it does; the direct voice path is usable today.
        print("The unified Fluxibri TUI is not implemented yet.")
        print("Start voice directly with: fluxibri voice")
        return 2
    command, rest = argv[0], argv[1:]
    if command == "doctor":
        return doctor(rest)
    if command == "status":
        return status(rest)
    if command == "task":
        return task(rest)
    if command == "voice":
        return voice(rest)
    if command == "talk":
        return voice(rest, prog="fluxibri talk")
    return ask(argv)


if __name__ == "__main__":
    sys.exit(main())
