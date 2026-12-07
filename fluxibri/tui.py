"""Minimal voice-first terminal client for the local session service."""

from __future__ import annotations

import argparse
import json
from pathlib import Path
import subprocess
import sys
from typing import Any, Dict, Optional

from .api import ApiError, ControlClient
from .config import default_socket
from .voice_client import run_session

REPO = Path(__file__).resolve().parents[1]


def _client(socket_path: Path) -> ControlClient:
    return ControlClient(socket_path, timeout=10.0)


def _display_session(session: Dict[str, Any]) -> None:
    profile = session.get("profile") or {}
    voice = profile.get("voice") or {}
    audio = profile.get("audio") or {}
    power = session.get("power", "unknown")
    activity = session.get("activity", "idle")
    print("Fluxibri · {} · {} · {}".format(
        profile.get("persona", "Günther"), voice.get("name", "DE-F"),
        voice.get("mode", "half_duplex")))
    print("Energie: {}{}".format(power,
          " · {} min".format(max(1, session.get("seconds_left", 0) // 60))
          if session.get("seconds_left") else ""))
    if audio.get("input") or audio.get("output"):
        print("Audio: {} → {}".format(audio.get("input") or "Systemeingang",
                                      audio.get("output") or "Systemausgang"))
    if session.get("failure"):
        failure = session["failure"]
        print("⚠ [{}] {}".format(failure.get("code"), failure.get("message")))
        if failure.get("hint"):
            print("  Tipp: " + failure["hint"])
    else:
        print("Status: {} · {}".format(session.get("lifecycle"), activity))
    if session.get("transcript"):
        print("du: " + session["transcript"])
    if session.get("answer"):
        print("Günther: " + session["answer"])


def _voice(client: ControlClient, profile: Optional[str]) -> int:
    try:
        return run_session(client, profile=profile)
    except (OSError, RuntimeError, ValueError) as error:
        print("Fluxibri Voice: %s" % error, file=sys.stderr)
        return 1


def _text(client: ControlClient) -> int:
    question = input("Frage: ").strip()
    if not question:
        return 0
    # Text goes through the existing power-gated harness entry point. Invoke
    # the script as the CLI does so harness-local imports (for example,
    # ``memory``) resolve when Fluxibri itself was launched from any directory.
    return subprocess.call([sys.executable, str(REPO / "harness" / "ask.py"),
                            question], cwd=str(REPO))


def run(socket_path: Path, profile: Optional[str] = None) -> int:
    client = _client(socket_path)
    try:
        hello = client.call("system.hello")
    except (OSError, ConnectionError) as error:
        print("Fluxibri Session-Dienst ist nicht erreichbar: %s" % error,
              file=sys.stderr)
        print("Starte den Benutzerdienst mit: fluxibri service start", file=sys.stderr)
        return 1
    if hello.get("protocol") != 1:
        print("Nicht unterstützte Session-API-Version.", file=sys.stderr)
        return 1
    while True:
        try:
            print("\nFluxibri")
            print("  [1] Stimme")
            print("  [2] Text")
            print("  [3] Status")
            print("  [4] Aufgaben")
            print("  [q] Beenden")
            choice = input("> ").strip().lower()
        except (EOFError, KeyboardInterrupt):
            print()
            return 0
        try:
            if choice in ("q", "quit", "exit"):
                return 0
            if choice == "1":
                result = _voice(client, profile)
                if result == 0:
                    print("\nGespräch beendet.")
            elif choice == "2":
                result = _text(client)
            elif choice == "3":
                status = client.call("status.get")
                print(json.dumps(status, ensure_ascii=False, indent=2))
                result = 0
            elif choice == "4":
                print("Aufgaben werden weiterhin über `fluxibri task` angelegt.")
                result = 0
            else:
                print("Bitte 1–4 oder q wählen.")
                continue
            if result:
                print("Aktion beendet mit Status %s." % result)
        except ApiError as error:
            print("⚠ [{}] {}".format(error.code, error.message), file=sys.stderr)
        except (OSError, ValueError) as error:
            print("Fluxibri: %s" % error, file=sys.stderr)


def main(argv=None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--socket", type=Path, default=default_socket())
    parser.add_argument("--profile")
    args = parser.parse_args(argv)
    return run(args.socket, args.profile)


if __name__ == "__main__":
    raise SystemExit(main())
