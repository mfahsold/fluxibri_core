"""Durable session records: the words, never the lease.

The session service is the only writer of live state; this module owns its
on-disk form.  A record is small and rewritten on every state change, so the
format is flat, the write is atomic, and retention is bounded.

Nothing here may restore power: ``from_record`` parses lifecycle, turns and
metadata only, and the service decides that an interrupted session comes back
failed with no lease.
"""

from __future__ import annotations

import json
import logging
import os
from pathlib import Path
import re
import shutil
from typing import Any, Dict, Iterable, List, Mapping, Optional

from .domain import Failure, Lifecycle, PowerState, Session, SessionKind, VoiceActivity

log = logging.getLogger("fluxibri.session")

STATE_SCHEMA = 1
MAX_SESSION_RECORDS = 100
MAX_HISTORY_TURNS = 100
TERMINAL_LIFECYCLES = (Lifecycle.CLOSED, Lifecycle.FAILED)
# Runtime-only facts: a restarted service must not inherit a stale audio
# endpoint or a lease it cannot own.
VOLATILE_METADATA = ("audio_socket", "started_at")
SESSION_ID = re.compile(r"s_[0-9a-f]{12}")


class SessionStore:
    """One JSON file per session, one directory for its Pi session files."""

    def __init__(self, state_dir: Path):
        self.state_dir = Path(state_dir)
        self.sessions_dir = self.state_dir / "sessions"
        self.sessions_dir.mkdir(parents=True, exist_ok=True, mode=0o700)
        self.sessions_dir.chmod(0o700)

    def record_path(self, session_id: str) -> Path:
        return self.sessions_dir / (session_id + ".json")

    def session_dir(self, session_id: str) -> Path:
        return self.sessions_dir / session_id

    @staticmethod
    def durable_metadata(metadata: Mapping[str, Any]) -> Dict[str, Any]:
        return {key: value for key, value in metadata.items()
                if key not in VOLATILE_METADATA}

    def record(self, session: Session) -> Dict[str, Any]:
        failure = session.failure
        return {
            "schema": STATE_SCHEMA,
            "id": session.id,
            "kind": session.kind.value,
            "profile": session.profile,
            "lifecycle": session.lifecycle.value,
            "power": session.power.value,
            "activity": session.activity.value,
            "turn": session.turn,
            "transcript": session.transcript,
            "answer": session.answer,
            "created_at": session.created_at,
            "updated_at": session.updated_at,
            "failure": None if failure is None else {
                "code": failure.code, "message": failure.message,
                "stage": failure.stage, "retryable": failure.retryable,
                "hint": failure.hint,
            },
            "metadata": self.durable_metadata(session.metadata),
            "turns": [dict(turn) for turn in session.turns[-MAX_HISTORY_TURNS:]],
        }

    def save(self, session: Session) -> bool:
        """Atomically write the durable part of one session.

        A full disk or a permission problem must never end a live voice
        session, so persistence failures are logged and dropped.
        """
        try:
            path = self.record_path(session.id)
            temp = path.with_name(path.name + ".tmp")
            with open(temp, "w", encoding="utf-8") as handle:
                json.dump(self.record(session), handle, ensure_ascii=False,
                          separators=(",", ":"))
            os.chmod(temp, 0o600)
            os.replace(temp, path)
            return True
        except (OSError, TypeError, ValueError):
            log.warning("could not persist session %s", session.id, exc_info=True)
            return False

    def from_record(self, data: Any) -> Optional[Session]:
        if not isinstance(data, dict):
            return None
        try:
            session_id = str(data["id"])
            if not SESSION_ID.fullmatch(session_id):
                raise ValueError("invalid session id")
            profile = data.get("profile")
            if not isinstance(profile, dict):
                raise ValueError("profile is not an object")
            session = Session(
                id=session_id,
                kind=SessionKind(str(data["kind"])),
                profile=profile,
                lifecycle=Lifecycle(str(data.get("lifecycle", "failed"))),
                power=PowerState(str(data.get("power", "unknown"))),
                activity=VoiceActivity(str(data.get("activity", "idle"))),
                turn=int(data.get("turn", 0)),
                transcript=str(data.get("transcript", ""))[:4000],
                answer=str(data.get("answer", ""))[:8000],
                created_at=float(data.get("created_at", 0.0)),
                updated_at=float(data.get("updated_at", 0.0)),
                metadata=self.durable_metadata(
                    data.get("metadata") if isinstance(data.get("metadata"), dict) else {}),
            )
        except (KeyError, TypeError, ValueError) as error:
            log.warning("ignoring unreadable session record: %s", error)
            return None
        failure = data.get("failure")
        if isinstance(failure, dict):
            session.failure = Failure(
                code=str(failure.get("code", "unknown")),
                message=str(failure.get("message", "")),
                stage=str(failure.get("stage", "session")),
                retryable=bool(failure.get("retryable", False)),
                hint=str(failure.get("hint", "")))
        turns = data.get("turns")
        if isinstance(turns, list):
            for turn in turns[-MAX_HISTORY_TURNS:]:
                if not isinstance(turn, dict):
                    continue
                session.turns.append({
                    "turn_id": str(turn.get("turn_id", ""))[:64],
                    "user": str(turn.get("user", ""))[:4000],
                    "assistant": str(turn.get("assistant", ""))[:8000],
                    "at": float(turn.get("at", 0.0)),
                })
        return session

    def load(self) -> List[Session]:
        sessions = []
        for path in sorted(self.sessions_dir.glob("s_*.json")):
            try:
                data = json.loads(path.read_text(encoding="utf-8"))
            except (OSError, ValueError) as error:
                log.warning("ignoring unreadable session record %s: %r",
                            path.name, error)
                continue
            session = self.from_record(data)
            if session is None or path != self.record_path(session.id):
                continue
            sessions.append(session)
        return sessions

    def prune(self, sessions: Iterable[Session]) -> List[str]:
        """Delete the oldest terminal records beyond the cap.

        Returns the ids that are gone, so the caller can drop them from its
        live table too.  Non-terminal sessions are never pruned.
        """
        ordered = sorted(sessions, key=lambda item: item.updated_at, reverse=True)
        live = [item for item in ordered
                if item.lifecycle not in TERMINAL_LIFECYCLES]
        terminal = [item for item in ordered
                    if item.lifecycle in TERMINAL_LIFECYCLES]
        excess = terminal[max(0, MAX_SESSION_RECORDS - len(live)):]
        removed = []
        for session in excess:
            removed.append(session.id)
            try:
                self.record_path(session.id).unlink()
            except FileNotFoundError:
                pass
            shutil.rmtree(self.session_dir(session.id), ignore_errors=True)
        return removed
