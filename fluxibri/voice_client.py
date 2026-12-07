"""Foreground native-audio handoff for terminal clients.

The session daemon owns the voice server and Powergate lease. A terminal
frontend owns its foreground Swift/Core Audio client and closes the session
when that client exits.
"""

from __future__ import annotations

import os
from pathlib import Path
import subprocess
import sys
from typing import Any, Dict, Optional

from .api import ControlClient
from .config import default_socket

REPO = Path(__file__).resolve().parents[1]
AUDIO_CLIENT = REPO / "voice" / "client" / ".build" / "fluxibri-voice-client"


def audio_arguments(session: Dict[str, Any], debug: bool = False):
    profile = session.get("profile") or {}
    audio = profile.get("audio") or {}
    voice = profile.get("voice") or {}
    endpoint = (session.get("metadata") or {}).get("audio_socket")
    if not endpoint:
        raise RuntimeError("session has no audio endpoint")
    args = ["--socket", str(endpoint),
            "--buffer-ms", str(audio.get("buffer_ms", 2.0)),
            "--margin-ms", str(audio.get("margin_ms", 15.0))]
    if audio.get("input"):
        args += ["--input", str(audio["input"])]
    if audio.get("output"):
        args += ["--output", str(audio["output"])]
    if voice.get("mode") == "full_duplex":
        args.append("--full-duplex")
    if debug:
        args.append("--debug")
    return args


def run_session(client: Optional[ControlClient] = None,
                profile: Optional[str] = None, debug: bool = False,
                service_started: bool = False) -> int:
    """Create and run one voice session in the current terminal."""
    client = client or ControlClient(default_socket(), timeout=10)
    session = None
    try:
        if not service_started:
            created = client.call("session.create", kind="voice", profile=profile)
            session = client.call("session.start", session_id=created["id"])
            if session.get("lifecycle") != "active":
                failure = session.get("failure") or {}
                print("⚠ [{}] {}".format(
                    failure.get("code", "session_failed"),
                    failure.get("message", "Sitzung konnte nicht starten.")))
                if failure.get("hint"):
                    print("  Tipp: " + failure["hint"])
                return 1
        else:
            session = service_started
        if not AUDIO_CLIENT.is_file():
            print("Der native Audio-Client fehlt. Baue ihn mit `make voice-client`.")
            return 1
        environment = dict(os.environ)
        environment["FLUXIBRI_CLIENT_LOG"] = str(REPO / "voice" / "voice-client.jsonl")
        with client.attach(session["id"]):
            command = [str(AUDIO_CLIENT), *audio_arguments(session, debug=debug)]
            return subprocess.call(command, cwd=str(REPO), env=environment)
    finally:
        if session is not None and not service_started:
            try:
                client.call("session.end", session_id=session["id"])
            except Exception:
                pass
