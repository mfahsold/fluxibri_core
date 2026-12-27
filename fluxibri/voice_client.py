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
import time
from typing import Any, Callable, Dict, Optional

from .api import ApiError, ControlClient
from .config import default_socket
from .ui_strings import t
from .voice_runtime import voice_client_turn_args, voice_turn_env

REPO = Path(__file__).resolve().parents[1]
AUDIO_CLIENT = REPO / "voice" / "client" / ".build" / "fluxibri-voice-client"
TERMINAL = ("closed", "failed")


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
    args.extend(voice_client_turn_args(profile))
    if debug:
        args.append("--debug")
    return args


def _voice_sessions(client: ControlClient) -> list:
    sessions = client.call("session.list").get("sessions") or []
    return [item for item in sessions
            if item.get("kind", "voice") == "voice" and "id" in item]


LIFECYCLE_STATES = frozenset(("created", "starting", "active", "stopping", "closed", "failed"))


def _summary(session: Dict[str, Any]) -> str:
    stamp = time.strftime("%Y-%m-%d %H:%M",
                          time.localtime(session.get("updated_at") or 0))
    last = (session.get("answer") or session.get("transcript") or "")
    last = " ".join(last.split())
    if len(last) > 60:
        last = last[:57] + "..."
    rounds = int(session.get("history_turns") or 0)
    state = str(session.get("lifecycle", ""))
    label = t("voice_client.state." + state) if state in LIFECYCLE_STATES else "?"
    turns = t("tui.rounds" if rounds == 1 else "tui.rounds_many", count=rounds)
    return "%s  %-12s %s  %s  %s" % (session["id"], label, turns, stamp, last)


def list_sessions(client: Optional[ControlClient] = None,
                  limit: int = 20) -> int:
    """Show the durable conversations, newest first."""
    client = client or ControlClient(default_socket(), timeout=10)
    sessions = sorted(_voice_sessions(client),
                      key=lambda item: item.get("updated_at") or 0,
                      reverse=True)
    if not sessions:
        print(t("voice_client.no_conversation"))
        return 0
    for session in sessions[:limit]:
        print(_summary(session))
    return 0


def _resume_target(client: ControlClient, wanted: str) -> str:
    sessions = _voice_sessions(client)
    if wanted and wanted != "last":
        if not any(item["id"] == wanted for item in sessions):
            raise RuntimeError("unknown conversation %s" % wanted)
        return wanted
    candidates = [item for item in sessions
                  if item.get("lifecycle") in TERMINAL]
    if not candidates:
        raise RuntimeError("no finished conversation to resume")
    return max(candidates,
               key=lambda item: item.get("updated_at") or 0)["id"]


def _wait_for_client(process) -> int:
    """Wait for the audio client; Ctrl+C is an exit, not a traceback.

    The child receives the same SIGINT and shuts its audio down; the parent
    only has to reap it without letting KeyboardInterrupt escape through the
    launcher.
    """
    try:
        return process.wait()
    except KeyboardInterrupt:
        try:
            process.wait(timeout=5)
        except subprocess.TimeoutExpired:
            process.terminate()
            try:
                process.wait(timeout=5)
            except subprocess.TimeoutExpired:
                process.kill()
        return 130


def run_session(client: Optional[ControlClient] = None,
                profile: Optional[str] = None, debug: bool = False,
                service_started: bool = False,
                resume: str = "",
                context_session: str = "",
                on_session: Optional[Callable[[str], None]] = None) -> int:
    """Create and run one voice session in the current terminal.

    With ``resume`` (a session id or ``"last"``) an existing conversation is
    started again: Powergate issues a fresh lease, the turn record and Pi's
    session file provide the memory.
    """
    client = client or ControlClient(default_socket(), timeout=10)
    session = None
    status = 1
    try:
        if not service_started:
            if resume:
                session = client.call("session.start",
                                      session_id=_resume_target(client, resume))
            else:
                context = {"context_session": context_session} if context_session else {}
                created = client.call("session.create", kind="voice", profile=profile, **context)
                session = client.call("session.start", session_id=created["id"])
            if session.get("lifecycle") != "active":
                failure = session.get("failure") or {}
                print("⚠ [{}] {}".format(
                    failure.get("code", "session_failed"),
                    failure.get("message", t("voice_client.start_failed"))))
                if failure.get("hint"):
                    print(t("tui.error.tip", tip=failure["hint"]))
                return 1
        else:
            session = service_started
        if on_session is not None:
            on_session(session["id"])
        if not AUDIO_CLIENT.is_file():
            print(t("voice_client.no_audio_client"))
            return 1
        environment = dict(os.environ)
        environment["FLUXIBRI_CLIENT_LOG"] = str(REPO / "voice" / "voice-client.jsonl")
        environment.update(voice_turn_env(session.get("profile") or {}))
        with client.attach(session["id"]):
            command = [str(AUDIO_CLIENT), *audio_arguments(session, debug=debug)]
            process = subprocess.Popen(command, cwd=str(REPO), env=environment)
            status = _wait_for_client(process)
    finally:
        if session is not None and not service_started:
            try:
                client.call("session.end", session_id=session["id"])
            except (ApiError, OSError, ValueError) as error:
                print(t("voice_client.end_unconfirmed", error=error), file=sys.stderr)
                if status == 0:
                    status = 1
    return status
