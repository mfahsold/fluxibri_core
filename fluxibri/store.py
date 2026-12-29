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
import tempfile
from typing import Any, Dict, Iterable, List, Mapping, Optional

from .answer_sources import clean_sources
from .documents import clean_version
from .domain import (Conversation, Failure, Lifecycle, PowerState, Session,
                     SessionKind, VoiceActivity)
from .work_checkpoint import MAX_WORK_PER_CONVERSATION, checkpoint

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
        # Last bytes this process wrote per record.  Activity updates change
        # nothing durable, and rewriting the whole record (up to 100 turns)
        # for them is write amplification, not durability.
        self._written = {}

    def record_path(self, session_id: str) -> Path:
        return self.sessions_dir / (session_id + ".json")

    def session_dir(self, session_id: str) -> Path:
        return self.sessions_dir / session_id

    @staticmethod
    def durable_metadata(metadata: Mapping[str, Any]) -> Dict[str, Any]:
        return {key: value for key, value in metadata.items()
                if key not in VOLATILE_METADATA}

    def record(self, session: Session) -> Dict[str, Any]:
        conversation = session.conversation
        failure = session.failure
        return {
            "schema": STATE_SCHEMA,
            # Words and identity outlive the process ...
            "conversation": {
                "id": conversation.id,
                "kind": conversation.kind.value,
                "profile": conversation.profile,
                "transcript": conversation.transcript,
                "answer": conversation.answer,
                "created_at": conversation.created_at,
                "updated_at": conversation.updated_at,
                "metadata": self.durable_metadata(conversation.metadata),
                "turns": [dict(turn)
                          for turn in conversation.turns[-MAX_HISTORY_TURNS:]],
                **({"work_items": list(conversation.work_items.values())}
                   if conversation.work_items else {}),
                **({"work_ref": conversation.work_ref} if conversation.work_ref else {}),
                **({"context_session": conversation.context_session} if conversation.context_session else {}),
            },
            # ... the lease does not, and reading it back never grants one.
            # `activity` is deliberately absent: it is live display state
            # (recovery sets it to idle anyway), and persisting it turned
            # every "thinking"/"speaking" update into a full record rewrite.
            "lease": {
                "lease_id": session.lease_id,
                "lifecycle": session.lifecycle.value,
                "power": session.power.value,
                "turn": session.turn,
                "failure": None if failure is None else {
                    "code": failure.code, "message": failure.message,
                    "stage": failure.stage, "retryable": failure.retryable,
                    "hint": failure.hint,
                },
            },
        }

    def save(self, session: Session) -> bool:
        """Atomically write the durable part of one session.

        Identical bytes are not written twice: the invariant is "the file
        holds this payload", not "the file was touched".  A full disk or a
        permission problem must never end a live voice session. A failed
        write is logged and returns False so callers requiring a durable
        acknowledgement can leave the pending turn or work step intact.
        """
        path = self.record_path(session.id)
        temp: Optional[Path] = None
        try:
            payload = json.dumps(self.record(session), ensure_ascii=False,
                                 separators=(",", ":"))
            if path.exists() and self._written.get(path) == payload:
                return True
            fd, tmp_name = tempfile.mkstemp(
                prefix=f".{path.name}.", suffix=".tmp", dir=str(path.parent)
            )
            temp = Path(tmp_name)
            with os.fdopen(fd, "w", encoding="utf-8") as handle:
                os.fchmod(handle.fileno(), 0o600)
                handle.write(payload)
            os.replace(temp, path)
            self._written[path] = payload
            return True
        except (OSError, TypeError, ValueError):
            log.warning("could not persist session %s", session.id, exc_info=True)
            if temp is not None:
                try:
                    temp.unlink(missing_ok=True)
                except OSError:
                    log.warning("could not remove the temporary session record %s", session.id,
                                exc_info=True)
            return False

    def from_record(self, data: Any) -> Optional[Session]:
        if not isinstance(data, dict):
            return None
        # Before the conversation/lease split a record was one flat object.
        # Reading it is the migration: no separate tool, no data loss.
        conversation_data = data.get("conversation")
        if isinstance(conversation_data, dict):
            lease = data.get("lease") if isinstance(data.get("lease"), dict) else {}
        else:
            conversation_data = data
            lease = data
        try:
            session_id = str(conversation_data["id"])
            if not SESSION_ID.fullmatch(session_id):
                raise ValueError("invalid session id")
            profile = conversation_data.get("profile")
            if not isinstance(profile, dict):
                raise ValueError("profile is not an object")
            conversation = Conversation(
                id=session_id,
                kind=SessionKind(str(conversation_data["kind"])),
                profile=profile,
                transcript=str(conversation_data.get("transcript", ""))[:4000],
                answer=str(conversation_data.get("answer", ""))[:8000],
                created_at=float(conversation_data.get("created_at", 0.0)),
                updated_at=float(conversation_data.get("updated_at", 0.0)),
                metadata=self.durable_metadata(
                    conversation_data.get("metadata")
                    if isinstance(conversation_data.get("metadata"), dict) else {}),
            )
            session = Session(
                conversation=conversation,
                lease_id=str(lease.get("lease_id", "")),
                lifecycle=Lifecycle(str(lease.get("lifecycle", "failed"))),
                power=PowerState(str(lease.get("power", "unknown"))),
                activity=VoiceActivity(str(lease.get("activity", "idle"))),
                turn=int(lease.get("turn", 0)),
            )
        except (KeyError, TypeError, ValueError) as error:
            log.warning("ignoring unreadable session record: %s", error)
            return None
        items = conversation_data.get("work_items")
        if isinstance(items, list):
            for value in items[-MAX_WORK_PER_CONVERSATION:]:
                item = checkpoint(value, session_id)
                if item:
                    conversation.work_items[item["id"]] = item
        elif "work_checkpoint" in conversation_data:
            item = checkpoint(conversation_data["work_checkpoint"], session_id)
            if item:
                conversation.work_items[item["id"]] = item
                conversation.work_ref = item["id"]
        ref = conversation_data.get("work_ref")
        if isinstance(ref, str):
            conversation.work_ref = ref[:97]
        parent = conversation_data.get("context_session")
        if isinstance(parent, str) and SESSION_ID.fullmatch(parent):
            conversation.context_session = parent
        failure = lease.get("failure")
        if isinstance(failure, dict):
            session.failure = Failure.from_public(failure)
        turns = conversation_data.get("turns")
        if isinstance(turns, list):
            for turn in turns[-MAX_HISTORY_TURNS:]:
                if not isinstance(turn, dict):
                    continue
                row = {
                    "turn_id": str(turn.get("turn_id", ""))[:64],
                    "user": str(turn.get("user", ""))[:4000],
                    "assistant": str(turn.get("assistant", ""))[:8000],
                    "at": float(turn.get("at", 0.0)),
                }
                if isinstance(turn.get("failure"), dict):
                    row["failure"] = Failure.from_public(turn["failure"]).public()
                    if isinstance(turn.get("work_id"), str):
                        row["work_id"] = turn["work_id"][:97]
                if turn.get("memory_only") is True:
                    row["memory_only"] = True
                if turn.get("private_context") is True and "failure" not in row:
                    row["private_context"] = True
                document = turn.get("document")
                if isinstance(document, str) and len(document) <= 4096 and "failure" not in row:
                    row["document"] = document
                    if version := clean_version(turn.get("document_version")):
                        row["document_version"] = version
                if "failure" not in row and (sources := clean_sources(turn.get("sources"))):
                    row["sources"] = sources
                conversation.turns.append(row)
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
            # Seed the write cache with the canonical form: the first update
            # after a restart does not rewrite what is already there.
            self._written[path] = json.dumps(
                self.record(session), ensure_ascii=False, separators=(",", ":"))
            sessions.append(session)
        return sessions

    def delete(self, session_id: str) -> bool:
        """Atomically remove one durable session record and its auxiliary directory.

        Validates the session ID strictly (fail-closed against traversal/symlinks)
        and returns True if any on-disk artifact existed and was removed.
        """
        if not isinstance(session_id, str) or not SESSION_ID.fullmatch(session_id):
            raise ValueError("invalid session id")
        record = self.record_path(session_id)
        directory = self.session_dir(session_id)
        if record.is_symlink() or directory.is_symlink():
            raise ValueError("invalid session record path")
        self._written.pop(record, None)
        removed = False
        try:
            record.unlink()
            removed = True
        except FileNotFoundError:
            pass
        if os.path.lexists(directory):
            if directory.is_dir():
                staged = self.sessions_dir / f".deleting-{session_id}-{os.getpid()}"
                try:
                    os.replace(directory, staged)
                    shutil.rmtree(staged, ignore_errors=True)
                except OSError:
                    shutil.rmtree(directory, ignore_errors=True)
            else:
                try:
                    directory.unlink()
                except FileNotFoundError:
                    pass
            removed = True
        for stale_tmp in self.sessions_dir.glob(f".{record.name}.*.tmp"):
            if not stale_tmp.is_symlink():
                stale_tmp.unlink(missing_ok=True)
        return removed

    def prune(self, sessions: Iterable[Session], protected=()) -> List[str]:
        """Delete the oldest terminal records beyond the cap.

        Returns the ids that are gone, so the caller can drop them from its
        live table too.  Non-terminal sessions are never pruned.
        """
        ordered = sorted(sessions, key=lambda item: item.updated_at, reverse=True)
        live = [item for item in ordered
                if item.lifecycle not in TERMINAL_LIFECYCLES]
        live.extend(item for item in ordered if item.id in protected
                    and item.lifecycle in TERMINAL_LIFECYCLES)
        terminal = [item for item in ordered if item.lifecycle in TERMINAL_LIFECYCLES
                    and item.id not in protected]
        excess = terminal[max(0, MAX_SESSION_RECORDS - len(live)):]
        removed = []
        for session in excess:
            removed.append(session.id)
            self._written.pop(self.record_path(session.id), None)
            try:
                self.record_path(session.id).unlink()
            except FileNotFoundError:
                pass
            shutil.rmtree(self.session_dir(session.id), ignore_errors=True)
        return removed
