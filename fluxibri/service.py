"""Application use cases.  This module is the single session-state writer."""

from __future__ import annotations

from dataclasses import dataclass, field, replace
import heapq
import logging
import os
from pathlib import Path
import stat
import threading
import time
import uuid
from typing import Any, Callable, Dict, Mapping, Optional

from . import config as config_module
from . import tasks as tasks_module
from .documents import clean_version
from .domain import (Conversation, ConversationSaveError, Failure, Lifecycle, PowerState, Session,
                     SessionKind, VoiceActivity)
from .events import EventBus
from .image_queue import ImageQueue
from .memory_capsule import (
    DEFAULT_CARRIER_BUDGET_TOKENS,
    DEFAULT_RESIDUAL_BUDGET_TOKENS,
    build_capsule,
)
from .memory_store import (
    DEFAULT_DB_FILENAME,
    DEFAULT_SCOPE,
    DEFAULT_USER_ID,
    MemoryStore,
)
from .power import PowerAdmission, PowerClient
from .store import MAX_HISTORY_TURNS, SESSION_ID, TERMINAL_LIFECYCLES, SessionStore

CONTEXT_TURNS = 8
DEFAULT_VOICE_IDLE_SECONDS = 180.0
EDGEEVER_STATUS_TIMEOUT_S = 2.0
EDGEEVER_RESOLVE_TIMEOUT_S = 90.0
from .text_runtime import TextRuntime
from .ui_strings import refusal, t
from .voice_runtime import VoiceRuntime
from .work_checkpoint import MAX_WORK_PER_CONVERSATION, advance_work, checkpoint
from .work_recall import recall_work

log = logging.getLogger("fluxibri.session")


class SessionActiveError(RuntimeError):
    """Raised when refusing to delete an actively running voice or Ask session."""


@dataclass
class _EdgeEverFlight:
    is_notebook: bool
    done: threading.Event = field(default_factory=threading.Event)
    result: Optional[Dict[str, Any]] = None


def _redact_token(message: str, token: str) -> str:
    cleaned = str(message or "")
    if token:
        cleaned = cleaned.replace(token, "[redacted]")
    return cleaned


def _clean_edgeever_result(raw: Mapping[str, Any]) -> Dict[str, Any]:
    out: Dict[str, Any] = {"ok": True, "handled": int(raw.get("handled") or 0)}
    for key in ("memo_id", "url", "notebook"):
        if key in raw and isinstance(raw[key], str):
            out[key] = raw[key]
    for key in ("revision", "skipped", "notes_scanned", "notes_updated"):
        if key in raw and isinstance(raw[key], int) and not isinstance(raw[key], bool):
            out[key] = raw[key]
    if isinstance(raw.get("updated"), list):
        out["updated"] = [
            {
                k: item[k]
                for k in ("memo_id", "revision", "handled", "url")
                if k in item and isinstance(item[k], (str, int)) and not isinstance(item[k], bool)
            }
            for item in raw["updated"]
            if isinstance(item, Mapping)
        ]
    return out


RuntimeFactory = Callable[[Path, Path, dict, str], VoiceRuntime]
PowerFactory = Callable[[dict], PowerClient]

_POWER_REFUSALS = {
    code: (refusal(code), refusal(code, "tip"))
    for code in ("power_unavailable", "power_busy", "power_contention",
                 "power_insufficient")
}


def new_id(prefix: str) -> str:
    return prefix + "_" + uuid.uuid4().hex[:12]


def default_runtime_factory(root: Path, socket_path: Path, profile: dict,
                            grant_id: str) -> VoiceRuntime:
    return VoiceRuntime(root, socket_path, profile, grant_id)


def default_power_factory(profile: dict) -> PowerClient:
    runtime = profile.get("runtime", {})
    return PowerClient(str(runtime.get("gate_url", "")),
                       str(profile.get("voice", {}).get("brain", "voice:chain")),
                       adaptive_tts=bool(runtime.get("tts_profiles")))


class SessionService:
    """Own sessions and their resource cleanup across frontend disconnects."""

    def __init__(
        self,
        root: Path,
        config_path: Optional[Path] = None,
        *,
        config: Optional[Mapping[str, Any]] = None,
        runtime_dir: Optional[Path] = None,
        state_dir: Optional[Path] = None,
        runtime_factory: RuntimeFactory = default_runtime_factory,
        power_factory: PowerFactory = default_power_factory,
        power_required: bool = True,
    ) -> None:
        self.root = Path(root)
        self.tasks_dir = config_module.default_tasks_dir(self.root)
        self.config_path = Path(config_path) if config_path else None
        self._config = dict(config) if config is not None else config_module.load(config_path)
        self.runtime_dir = Path(runtime_dir) if runtime_dir else (
            Path.home() / ".fluxibri" / "run")
        self.runtime_dir.mkdir(parents=True, exist_ok=True, mode=0o700)
        self.runtime_dir.chmod(0o700)
        # Sockets are runtime; session records and Pi session files are state.
        self.state_dir = Path(state_dir) if state_dir else (
            self.runtime_dir.parent / "state")
        runtime_config = self._config.get("runtime", {})
        self.control_socket = Path(runtime_config.get("control_socket")
                                   or self.runtime_dir.parent / "session.sock")
        self.text_runtime = TextRuntime(self.root, self.control_socket, self.state_dir,
                                        self.config_path)
        self.store = SessionStore(self.state_dir)
        self.runtime_factory = runtime_factory
        self.power_factory = power_factory
        self.power_required = power_required
        self.events = EventBus()
        self.images = ImageQueue()
        self._sessions: Dict[str, Session] = {}
        self._runtimes: Dict[str, VoiceRuntime] = {}
        self._power_clients: Dict[str, PowerClient] = {}
        self._locks: Dict[str, threading.RLock] = {}
        self._attached: Dict[str, int] = {}
        self._lease_deadlines: Dict[str, float] = {}
        self._revocation_deadlines: Dict[str, float] = {}
        self._voice_idle_since: Dict[str, float] = {}
        self._global_lock = threading.RLock()
        # Acquire before any session lock when resolving work across sessions.
        self._work_lock = threading.RLock()
        self._memory_lock = threading.RLock()
        self._memory_store: Optional[MemoryStore] = None
        self._edgeever_cond = threading.Condition()
        self._edgeever_flights: Dict[str, _EdgeEverFlight] = {}
        self._shutting_down = False
        self._recover()

    # -- durable records --------------------------------------------------

    @property
    def model3d_enabled(self) -> bool:
        return bool(self._config.get("model3d"))

    def map_scene(self, places) -> dict:
        from .maps import preview

        return preview(self._config.get("maps", {}), places)

    @property
    def maps_enabled(self) -> bool:
        return bool(self._config.get("maps"))

    def _persist(self, session: Session) -> None:
        with self._lock_for(session.id):
            self.store.save(session)

    def _recover(self) -> None:
        """Load conversation records, never leases.

        A record can say what was said; it cannot say that Powergate still
        owes this process a grant.  Interrupted sessions therefore come back
        as failed with no power, ready to be started again through the gate.
        """
        recovered = 0
        interrupted = 0
        for session in self.store.load():
            with self._global_lock:
                self._sessions[session.id] = session
            recovered += 1
            if session.lifecycle not in TERMINAL_LIFECYCLES:
                interrupted += 1
                self._update(
                    session, lifecycle=Lifecycle.FAILED,
                    power=PowerState.UNKNOWN, activity=VoiceActivity.IDLE,
                    grant_id="", seconds_left=0,
                    failure=Failure(
                        "session_owner_restarted",
                        refusal("session_owner_restarted"),
                        "session", retryable=True,
                        hint=refusal("session_owner_restarted", "tip")))
            elif session.grant_id or session.power in (
                    PowerState.REQUESTING, PowerState.GRANTED):
                # Defensive: a terminal record must never look like a lease.
                self._update(session, power=PowerState.UNKNOWN,
                             grant_id="", seconds_left=0)
        if recovered:
            log.info("recovered %d session record(s), %d interrupted",
                     recovered, interrupted)
        self._prune()

    def _prune(self) -> None:
        with self._work_lock:
            with self._global_lock:
                sessions = list(self._sessions.values())
            protected = {session.work_ref.partition("/")[0] for session in sessions
                         if session.lifecycle == Lifecycle.ACTIVE}
            for session_id in self.store.prune(sessions, protected):
                with self._global_lock:
                    self._sessions.pop(session_id, None)
                    self._locks.pop(session_id, None)
                    self._attached.pop(session_id, None)
                    self._lease_deadlines.pop(session_id, None)
                    self._revocation_deadlines.pop(session_id, None)
                    self._voice_idle_since.pop(session_id, None)

    # -- configuration ---------------------------------------------------
    def reload_config(self) -> None:
        self._config = config_module.load(self.config_path)

    def effective_config(self, profile: Optional[str] = None) -> Dict[str, Any]:
        return config_module.resolve(self._config, profile)

    # -- state -----------------------------------------------------------
    def list_sessions(self) -> list[dict]:
        with self._global_lock:
            return [self._public(session) for session in self._sessions.values()]

    def workspace_sessions(self, recent_limit: int) -> list[dict]:
        """Return menu rows. Conversation bodies are read after a selection."""
        with self._global_lock:
            sessions = self._sessions.values()
            active = [item for item in sessions if item.lifecycle not in TERMINAL_LIFECYCLES]
            saved = heapq.nlargest(recent_limit,
                                   (item for item in sessions if item.lifecycle in TERMINAL_LIFECYCLES),
                                   key=lambda item: item.updated_at)
            rows = []
            for item in (*active, *saved):
                last = item.turns[-1] if item.turns else {}
                title = item.transcript or item.answer or last.get("user") or last.get("assistant") or ""
                rows.append({"id": item.id, "kind": item.kind.value, "lifecycle": item.lifecycle.value,
                             "updated_at": item.updated_at, "history_turns": len(item.turns),
                             "title": " ".join(title[:240].split())[:120],
                             "unanswered": bool(item.pending_turn and item.pending_turn.get("user"))})
            return rows

    def recent_conversations(self) -> list[dict]:
        sessions = sorted(self.list_sessions(), key=lambda row: row["updated_at"], reverse=True)
        recent = []
        for row in sessions:
            question = (row.get("last_turn") or {}).get("user") or row.get("transcript")
            if question:
                recent.append({key: row[key] for key in ("id", "kind", "lifecycle", "updated_at")})
                recent[-1]["title"] = " ".join(question.split())[:120]
        return recent

    def get(self, session_id: str) -> Dict[str, Any]:
        return self._public(self._require(session_id))

    def _public(self, session: Session) -> Dict[str, Any]:
        result = session.public()
        deadline = self._lease_deadlines.get(session.id)
        if deadline is not None:
            result["seconds_left"] = max(0, int(deadline - time.monotonic()))
        return result

    def _require(self, session_id: str) -> Session:
        with self._global_lock:
            try:
                return self._sessions[session_id]
            except KeyError:
                raise KeyError("unknown session %s" % session_id)

    def _update(self, session: Session, **changes: Any) -> None:
        # Durable names belong to the conversation, lease names to the
        # session; the caller should not have to know which is which.
        durable = False
        for name, value in changes.items():
            if hasattr(session.conversation, name):
                setattr(session.conversation, name, value)
                durable = True
            else:
                setattr(session, name, value)
        if durable:
            # The record's clock follows durable change only: an activity
            # update must not extend retention or force a rewrite.
            session.conversation.updated_at = time.time()
        self._persist(session)
        self.events.publish("session.changed", self._public(session))

    def _lock_for(self, session_id: str) -> threading.RLock:
        with self._global_lock:
            return self._locks.setdefault(session_id, threading.RLock())

    def _failure(self, session: Session, failure: Failure) -> None:
        log.error("session %s failed at %s: %s (%s)",
                  session.id, failure.stage, failure.code, failure.detail)
        self._update(session, lifecycle=Lifecycle.FAILED, failure=failure)

    # -- lifecycle -------------------------------------------------------
    def create_session(self, kind: str = "voice", profile: Optional[str] = None,
                       overrides: Optional[Mapping[str, Any]] = None, *,
                       context_session: str = "") -> Dict[str, Any]:
        try:
            session_kind = SessionKind(kind)
        except ValueError:
            raise ValueError("unknown session kind %r" % kind)
        if session_kind not in (SessionKind.VOICE, SessionKind.TEXT):
            raise ValueError("unsupported session kind %r" % kind)
        if context_session:
            self._require(context_session)
        snapshot = config_module.resolve(self._config, profile, overrides)
        now = time.time()
        conversation = Conversation(
            id=new_id("s"), kind=session_kind, profile=snapshot,
            created_at=now, updated_at=now, context_session=context_session)
        session = Session(conversation=conversation)
        if not self.store.save(session):
            raise ConversationSaveError(t("session.create_save_failed"))
        with self._global_lock:
            self._sessions[session.id] = session
        self._prune()
        self.events.publish("session.created", self._public(session))
        return self._public(session)

    def start(self, session_id: str) -> Dict[str, Any]:
        session = self._require(session_id)
        with self._lock_for(session_id):
            if self._shutting_down:
                raise RuntimeError("session service is shutting down")
            # CLOSED is resumable: the conversation record survives, the old
            # lease does not, so starting again goes through Powergate anew.
            if session.lifecycle not in (Lifecycle.CREATED, Lifecycle.FAILED,
                                         Lifecycle.CLOSED):
                return session.public()
            if session.kind == SessionKind.TEXT:
                # The text client makes its own model requests through Powergate.
                self._update(session, lifecycle=Lifecycle.ACTIVE, pending_turn=None,
                             failure=None, work_turn="")
                return session.public()
            # A new lease id per start: the conversation id survives, the
            # lease identity never does.
            self._update(session, lifecycle=Lifecycle.STARTING,
                         power=PowerState.REQUESTING, lease_id=new_id("l"),
                         failure=None, pending_turn=None, work_turn="",
                         tts_tier="standard", tts_voice=None)
            try:
                power = self.power_factory(session.profile)
                self._power_clients[session_id] = power
                admission = power.acquire()
                if admission.grant_id and admission.seconds <= 0:
                    try:
                        power.release(admission.grant_id)
                    except Exception:
                        log.exception("invalid Powergate grant cleanup failed")
                    admission = PowerAdmission(
                        code="power_insufficient", reason="Powergate returned an invalid lease")
            except Exception as error:
                self._update(session, power=PowerState.REFUSED)
                self._failure(session, Failure(
                    "power_unavailable", refusal("power_unavailable_direct"),
                    "power", retryable=True,
                    hint=refusal("power_unavailable_direct", "tip"),
                    detail=repr(error)))
                self._cleanup(session_id, release=False)
                return self._require(session_id).public()
            grant_id, seconds = admission.grant_id, admission.seconds
            if not grant_id and self.power_required:
                code = admission.code or "power_insufficient"
                message, hint = _POWER_REFUSALS.get(
                    code, (refusal(code), refusal(code, "tip")))
                self._update(session, power=PowerState.REFUSED)
                self._failure(session, Failure(
                    code, message, "power", retryable=True, hint=hint, detail=admission.reason))
                self._cleanup(session_id, release=False)
                return self._require(session_id).public()
            if grant_id:
                self._lease_deadlines[session_id] = time.monotonic() + max(0, seconds)
                self._update(session, power=PowerState.GRANTED,
                             grant_id=grant_id, seconds_left=seconds,
                             tts_tier=admission.tts_tier)
            else:
                # Explicit standalone/test mode only.
                self._update(session, power=PowerState.UNKNOWN)
            if session.kind == SessionKind.VOICE:
                runtime_socket = self.runtime_dir / (session_id + ".voice.sock")
                runtime_profile = dict(session.profile)
                runtime_profile["session_id"] = session.id
                runtime_profile["state_dir"] = str(self.state_dir)
                runtime_profile["grant_seconds"] = seconds
                runtime_profile["control_socket"] = str(self.control_socket)
                try:
                    runtime = self.runtime_factory(
                        self.root, runtime_socket, runtime_profile, grant_id)
                    self._runtimes[session_id] = runtime
                    runtime.start()
                except Exception as error:
                    # start() may have spawned a process before readiness
                    # failed; retain it in the cleanup registry so the common
                    # path can stop the process and close its log handle.
                    self._failure(session, Failure(
                        "voice_runtime_start_failed",
                        refusal("voice_runtime_start_failed"),
                        "voice", retryable=True,
                        hint=refusal("voice_runtime_start_failed", "tip"),
                        detail=repr(error)))
                    self._cleanup(session_id)
                    return self._require(session_id).public()
                self._voice_idle_since[session_id] = time.monotonic()
                self._update(
                    session,
                    lifecycle=Lifecycle.ACTIVE,
                    activity=VoiceActivity.LISTENING,
                    metadata={"audio_socket": str(runtime_socket),
                              "started_at": time.time()},
                )
                log.info("voice.started session=%s grant=%s seconds=%d tts_tier=%s",
                         session_id, grant_id[:8] if grant_id else "-", seconds, admission.tts_tier)
                threading.Thread(target=self._watch_runtime,
                                 args=(session_id, runtime), daemon=True).start()
            else:
                self._update(session, lifecycle=Lifecycle.ACTIVE)
            return session.public()

    def _watch_runtime(self, session_id: str, runtime: VoiceRuntime) -> None:
        """Collect endpoint termination and enforce the grant deadline."""

        try:
            while runtime.is_alive():
                session = self._require(session_id)
                revoke_deadline = self._revocation_deadlines.get(session_id)
                if (session.lifecycle == Lifecycle.FAILED
                        and revoke_deadline is not None
                        and time.monotonic() >= revoke_deadline):
                    with self._lock_for(session_id):
                        self._cleanup(session_id, release=False, stop_runtime=True)
                    return
                deadline = self._lease_deadlines.get(session_id)
                now_mono = time.monotonic()
                if deadline is not None and now_mono >= deadline:
                    session = self._require(session_id)
                    expired = False
                    with self._lock_for(session_id):
                        current_deadline = self._lease_deadlines.get(session_id)
                        if (session.lifecycle == Lifecycle.ACTIVE
                                and current_deadline is not None
                                and time.monotonic() >= current_deadline):
                            self._revoke(session, Failure(
                                "power_lease_expired",
                                refusal("power_lease_expired"),
                                "power", retryable=True))
                            expired = True
                    if expired:
                        return
                idle_limit = self._voice_idle_limit_s()
                if (idle_limit > 0.0
                        and session.lifecycle == Lifecycle.ACTIVE
                        and session.activity == VoiceActivity.LISTENING
                        and session.pending_turn is None
                        and now_mono - self._voice_idle_since.get(session_id, now_mono) >= idle_limit):
                    ended_idle = False
                    with self._lock_for(session_id):
                        idle_s = time.monotonic() - self._voice_idle_since.get(session_id, time.monotonic())
                        if (session.lifecycle == Lifecycle.ACTIVE
                                and session.activity == VoiceActivity.LISTENING
                                and session.pending_turn is None
                                and idle_s >= idle_limit):
                            log.info("voice.idle_release session=%s grant=%s idle_s=%.1f",
                                     session_id, session.grant_id[:8] if session.grant_id else "-", idle_s)
                            self.end(session_id)
                            ended_idle = True
                    if ended_idle:
                        return
                time.sleep(0.25)
            session = self._require(session_id)
            with self._lock_for(session_id):
                if session.lifecycle not in (Lifecycle.CLOSED, Lifecycle.FAILED):
                    code = runtime.return_code()
                    if code in (0, -2, 130, 143):
                        self.end(session_id)
                    else:
                        self._failure(session, Failure(
                            "audio_endpoint_failed",
                            refusal("audio_endpoint_failed"),
                            "audio", retryable=True,
                            hint=refusal("audio_endpoint_failed", "tip"),
                            detail="exit=%r" % code))
                        self._cleanup(session_id)
                else:
                    self._cleanup(session_id, release=False)
        except KeyError:
            return
        except Exception:
            log.exception("runtime monitor failed for %s", session_id)

    def update_transcript(self, session_id: str, transcript: str, turn: str = "", *,
                          memory_only: bool = False) -> Dict[str, Any]:
        session = self._require(session_id)
        with self._lock_for(session_id):
            if memory_only and session.kind != SessionKind.TEXT:
                raise ValueError("a memory-only transcript requires a text session")
            session.metadata["turn_id"] = turn
            scope = {"memory_only": True} if memory_only else {}
            session.metadata.pop("memory_only", None)
            session.metadata.update(scope)
            self._voice_idle_since[session_id] = time.monotonic()
            session.conversation.pending_turn = {"turn_id": turn,
                                                 "user": str(transcript)[:4000],
                                                 "at": time.time(), **scope}
            self._update(session, transcript=str(transcript)[:4000])
            self.events.publish("transcript.final", {
                "session_id": session_id, "turn_id": turn,
                "text": session.transcript,
            })
            return session.public()

    def update_answer(self, session_id: str, answer: str, turn: str = "", *,
                      document: str = "", document_version: str = "", sources=None,
                      private_context: bool = False) -> Dict[str, Any]:
        session = self._require(session_id)
        with self._lock_for(session_id):
            fields = {}
            if private_context and turn and (session.pending_turn or {}).get("turn_id") == turn:
                fields["private_context"] = True
            if document and len(document) <= 4096 and turn and (session.pending_turn or {}).get("turn_id") == turn:
                fields["document"] = document
                if version := clean_version(document_version):
                    fields["document_version"] = version
            if sources and turn and (session.pending_turn or {}).get("turn_id") == turn:
                from .answer_sources import clean_sources

                if cards := clean_sources(sources):
                    fields["sources"] = cards
            self._record_turn(session, turn, str(answer)[:8000], **fields)
            self.events.publish("response.text", {
                "session_id": session_id, "turn_id": turn,
                "text": session.answer,
            })
            return session.public()

    def _record_turn(self, session: Session, turn: str, answer: str, *,
                     activity: Optional[VoiceActivity] = None, **fields) -> None:
        pending = session.pending_turn or {}
        pending_id = str(pending.get("turn_id", ""))
        matches = not turn or not pending_id or pending_id == turn
        record = {
            "turn_id": turn or pending_id,
            "user": str(pending.get("user", "")) if matches else "",
            "assistant": answer,
            "at": time.time(),
            **({"memory_only": True} if matches and pending.get("memory_only") is True else {}),
            **fields,
        }
        conversation = replace(
            session.conversation,
            turns=([*session.turns, record])[-MAX_HISTORY_TURNS:],
            metadata={**session.metadata, "turn_id": turn or pending_id},
            pending_turn=None,
            answer=answer,
            updated_at=time.time(),
        )
        if not self.store.save(replace(session, conversation=conversation)):
            raise ConversationSaveError(t("ask.conversation_save_failed"))
        session.conversation = conversation
        if activity is not None:
            session.activity = activity
        self._voice_idle_since[session.id] = time.monotonic()
        self.events.publish("session.changed", self._public(session))

    def fail_turn(self, session_id: str, turn: str, failure: Failure, work_id: str = "") -> bool:
        """Record a terminal result for the active transcript without ending voice."""
        session = self._require(session_id)
        with self._work_lock, self._lock_for(session_id):
            pending = session.pending_turn or {}
            if (session.kind != SessionKind.VOICE or session.lifecycle != Lifecycle.ACTIVE
                    or not turn or pending.get("turn_id") != turn):
                return False
            log.error("turn.failed session=%s turn=%s stage=%s code=%s detail=%s",
                      session_id, turn, failure.stage, failure.code, failure.detail or failure.message)
            work = self._focused_work(session)
            fields = {"failure": failure.public()}
            if work and work_id == work["id"]:
                fields["work_id"] = work_id
            self._record_turn(session, turn, "", activity=VoiceActivity.LISTENING, **fields)
            return True

    def history(self, session_id: str) -> Dict[str, Any]:
        """The durable conversation record, separate from the live lease."""
        from .answer_sources import answer_cards, map_places
        from .task_profile import answer_map_allowed

        session = self._require(session_id)
        with self._work_lock, self._lock_for(session_id):
            work = self._focused_work(session)
            with self._global_lock:
                owners = tuple(self._sessions.values())
            notes = []
            for owner in owners:
                for item in owner.work_items.values():
                    written_in = item["note_session_id"] or owner.id
                    if not item["note"] or session.id not in (owner.id, written_in):
                        continue
                    write_turn = item["note_turn"] if written_in == session.id else ""
                    notes.append({"turn_id": write_turn or item["origin_turn"], "file": item["note"]})
            turn_id = session.metadata.get("turn_id")
            last_turn = session.turns[-1].get("turn_id") if session.turns else None
            unanswered = session.pending_turn
            if not unanswered and turn_id and turn_id != last_turn and session.transcript:
                unanswered = {"turn_id": turn_id, "user": session.transcript,
                              "at": session.updated_at,
                              **({"memory_only": True} if session.metadata.get("memory_only") is True else {})}
            turns = []
            for turn in session.turns:
                record = dict(turn)
                if sources := record.get("sources"):
                    answer = record.get("assistant", "")
                    record["sources"] = answer_cards(sources, answer)
                    if answer_map_allowed(record.get("user", "")):
                        if places := map_places(sources, answer):
                            record["map_places"] = places
                turns.append(record)
            status = None
            status_text = ""
            if work:
                from .work_checkpoint import work_status as _work_status
                from .presentation import format_work_status
                status = _work_status(work)
                status_text = format_work_status(work)
            return {"session_id": session.id,
                    "turns": turns,
                    **({"context_session": session.conversation.context_session}
                       if session.conversation.context_session else {}),
                    **({"unanswered": dict(unanswered)} if unanswered else {}),
                    **({"notes": notes} if notes else {}),
                    **({"work_checkpoint": dict(work)} if work else {}),
                    **({"work_status": status} if status else {}),
                    **({"work_status_text": status_text} if status_text else {})}

    def context(self, session_id: str, *, inherited_only: bool = False) -> dict:
        """Completed dialogue from this conversation and its explicit parents."""
        session = self._require(session_id)
        turns = []
        seen = set()
        before = float("inf")
        for _ in range(CONTEXT_TURNS):
            if session.id in seen:
                break
            seen.add(session.id)
            with self._lock_for(session.id):
                if not inherited_only or session.id != session_id:
                    for turn in reversed(session.turns):
                        if (not turn.get("failure") and turn.get("user") and turn.get("assistant")
                                and turn["at"] <= before):
                            turns.append(dict(turn))
                            if len(turns) == CONTEXT_TURNS:
                                return {"turns": list(reversed(turns))}
                before = min(before, session.conversation.created_at)
                parent = session.conversation.context_session
            with self._global_lock:
                session = self._sessions.get(parent)
            if session is None:
                break
        return {"turns": list(reversed(turns))}

    def read_session_note(self, session_id: str, filename: str) -> dict:
        from .chat_view import note_path, notes_dir

        if not any(item["file"] == filename for item in self.history(session_id).get("notes", ())):
            raise KeyError("no confirmed note with that name in this conversation")
        path = note_path(notes_dir(), filename)
        if path is None:
            raise KeyError("the confirmed note file is no longer available")
        try:
            with os.fdopen(os.open(path, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK),
                           encoding="utf-8", errors="replace") as handle:
                if not stat.S_ISREG(os.fstat(handle.fileno()).st_mode):
                    raise OSError("the note is not a regular file")
                limit = 262144
                text = handle.read(limit + 1)
        except OSError as error:
            raise ValueError("the confirmed note could not be opened") from error
        return {"file": filename, "text": text[:limit], "truncated": len(text) > limit}

    def _focused_work(self, session: Session) -> Optional[dict]:
        with self._global_lock:
            origin = self._sessions.get(session.work_ref.partition("/")[0])
        return origin.work_items.get(session.work_ref) if origin else None

    @staticmethod
    def _require_work_turn(session: Session, turn: str) -> None:
        if (session.lifecycle != Lifecycle.ACTIVE or not 1 <= len(turn) <= 64
                or (session.pending_turn or {}).get("turn_id") != turn):
            raise ValueError("work progress requires the current active turn")

    @staticmethod
    def _claimed_by_other(work_id: str, session: Session, sessions) -> bool:
        return any(other.id != session.id and other.lifecycle == Lifecycle.ACTIVE
                   and other.work_ref == work_id and other.work_turn
                   and (other.pending_turn or {}).get("turn_id") == other.work_turn
                   for other in sessions)

    def _save_work_state(self, session: Session, *, items=None, ref=None) -> None:
        conversation = session.conversation
        previous = conversation.work_items, conversation.work_ref, conversation.updated_at
        if items is not None:
            conversation.work_items = items
        if ref is not None:
            conversation.work_ref = ref
        conversation.updated_at = time.time()
        if not self.store.save(session):
            conversation.work_items, conversation.work_ref, conversation.updated_at = previous
            raise ValueError("work progress could not be saved")

    def recall_work(self, session_id: str, turn: str, topic: str, candidate_ids=None) -> dict:
        session = self._require(session_id)
        if candidate_ids is not None and (not isinstance(candidate_ids, list)
                or not 1 <= len(candidate_ids) <= 3
                or any(not isinstance(key, str) or not 1 <= len(key) <= 97
                       for key in candidate_ids)):
            raise ValueError("invalid work candidates")
        with self._work_lock, self._lock_for(session_id):
            self._require_work_turn(session, turn)
            with self._global_lock:
                sessions = list(self._sessions.values())
            candidates = [item for origin in sorted(sessions, key=lambda s: s.updated_at, reverse=True)
                          if origin.profile.get("profile") == session.profile.get("profile")
                          for item in reversed(origin.work_items.values())
                          if candidate_ids is None or item["id"] in candidate_ids]
            result = recall_work(candidates, topic[:4000],
                                 self._focused_work(session) if candidate_ids is None else None)
            if result["status"] == "match":
                work = result["work"]
                if (work["stage"] != "saved"
                        and self._claimed_by_other(work["id"], session, sessions)):
                    return {"status": "busy"}
                if session.work_ref != work["id"]:
                    self._save_work_state(session, ref=work["id"])
                session.work_turn = "" if work["stage"] == "saved" else turn
                return {"status": "match", "work": dict(work)}
            if result["status"] == "ambiguous":
                return {"status": "ambiguous", "choices": [
                    {"id": item["id"], "request": item["request"][:240], "stage": item["stage"]}
                    for item in result["choices"]]}
            return result

    def release_work(self, session_id: str, turn: str) -> None:
        session = self._require(session_id)
        with self._work_lock, self._lock_for(session_id):
            if session.work_turn == turn:
                session.work_turn = ""

    def update_work_checkpoint(self, session_id: str, turn: str, value) -> Optional[dict]:
        session = self._require(session_id)
        with self._work_lock, self._lock_for(session_id):
            self._require_work_turn(session, turn)
            if value is None:
                if session.work_ref:
                    self._save_work_state(session, ref="")
                session.work_turn = ""
                return None
            work = checkpoint(value)
            if work is None:
                raise ValueError("invalid work checkpoint")

            current = self._focused_work(session)
            if not current or work["origin_turn"] != current["origin_turn"]:
                if (work["origin_turn"] != turn or work["stage"] != "requested"
                        or work["session_id"] not in ("", session_id)):
                    raise ValueError("new work must start at the current request")
                work = checkpoint({"origin_turn": turn, "request": work["request"],
                                   "steps": work["steps"]}, session_id)
                items = dict(session.work_items)
                if work["id"] in items:
                    raise ValueError("work for this turn already exists")
                if len(items) >= MAX_WORK_PER_CONVERSATION:
                    with self._global_lock:
                        sessions = list(self._sessions.values())
                    oldest = next((key for key in items
                                   if not self._claimed_by_other(key, session, sessions)), None)
                    if oldest is None:
                        raise ValueError("all saved work in this conversation is in use")
                    del items[oldest]
                items[work["id"]] = work
                self._save_work_state(session, items=items, ref=work["id"])
                session.work_turn = turn
                return dict(work)

            if (session.work_turn != turn or work["id"] != current["id"]
                    or work["request"] != current["request"]):
                raise ValueError("work progress requires the selected work and active turn")
            work = advance_work(current, work, session_id, turn)
            if work is current:
                return dict(current)
            origin = self._require(work["session_id"])
            with self._lock_for(origin.id):
                self._save_work_state(origin, items={**origin.work_items, work["id"]: work})
            return dict(work)

    def set_activity(self, session_id: str, activity: str) -> Dict[str, Any]:
        """Update user-visible activity without making an energy decision."""
        session = self._require(session_id)
        with self._lock_for(session_id):
            if session.lifecycle != Lifecycle.ACTIVE:
                return session.public()
            try:
                state = VoiceActivity(activity)
            except ValueError:
                raise ValueError("unknown voice activity %r" % activity)
            self._voice_idle_since[session_id] = time.monotonic()
            self._update(session, activity=state)
            return session.public()

    def set_voice_output(self, session_id: str, tier: str) -> Dict[str, Any]:
        """Publish the speech worker that returned audio for this voice session."""
        session = self._require(session_id)
        with self._lock_for(session_id):
            profiles = session.profile["runtime"].get("tts_profiles", {})
            if (session.lifecycle == Lifecycle.ACTIVE and tier in profiles
                    and (tier == session.tts_tier or tier == "economy")):
                speech = {"tier": tier, "model": profiles[tier]["model"]}
                if session.tts_voice != speech:
                    self._update(session, tts_voice=speech)
            return self._public(session)

    def renew(self, session_id: str) -> Dict[str, Any]:
        """Renew the lease at a turn boundary; Powergate decides yes or no."""

        session = self._require(session_id)
        with self._lock_for(session_id):
            if session.lifecycle != Lifecycle.ACTIVE:
                return session.public()
            if session.power == PowerState.REVOKED:
                return session.public()
            deadline = self._lease_deadlines.get(session_id)
            if session.power == PowerState.GRANTED and (
                    deadline is None or time.monotonic() >= deadline):
                self._revoke(session, Failure(
                    "power_lease_expired", refusal("power_lease_expired"),
                    "power", retryable=True))
                return session.public()
            power = self._power_clients.get(session_id)
            if power is None or not session.grant_id:
                return session.public()
            try:
                admission = power.renew(session.grant_id)
            except Exception as error:
                self._revoke(session, Failure(
                    "power_renewal_failed",
                    refusal("power_renewal_failed"),
                    "power", retryable=True, detail=repr(error)))
                return session.public()
            if admission.grant_id and admission.seconds > 0:
                self._lease_deadlines[session_id] = time.monotonic() + admission.seconds
                self._update(session, power=PowerState.GRANTED,
                             activity=VoiceActivity.LISTENING,
                             seconds_left=admission.seconds, tts_tier=admission.tts_tier)
                session.turn += 1
                session.transcript = ""
                session.answer = ""
                session.updated_at = time.time()
                self.events.publish("turn.started", session.public())
            else:
                reason = admission.reason or "Powergate returned a non-positive lease duration"
                self._revoke(session, Failure(
                    "power_revoked",
                    refusal("power_revoked"),
                    "power", retryable=True, detail=reason), stop_runtime=False)
            return session.public()

    def _revoke(self, session: Session, failure: Failure,
                stop_runtime: bool = True) -> None:
        """Fail closed and release the grant after lease expiry or refusal.

        During a turn-boundary renewal, let the voice server receive the
        refusal and close its audio connection before the runtime monitor
        reaps it. Expiry outside a request shuts the runtime down immediately.
        """
        self._update(session, lifecycle=Lifecycle.FAILED,
                     power=PowerState.REVOKED, activity=VoiceActivity.IDLE,
                     seconds_left=0, failure=failure)
        self.events.publish("power.revoked", self._public(session))
        if not stop_runtime:
            with self._global_lock:
                self._revocation_deadlines[session.id] = time.monotonic() + 2.0
        self._cleanup(session.id, final_power=PowerState.REVOKED,
                      stop_runtime=stop_runtime)

    def attach(self, session_id: str) -> None:
        session = self._require(session_id)
        with self._lock_for(session_id):
            if session.lifecycle != Lifecycle.ACTIVE:
                raise ValueError("only active sessions can be attached")
            with self._global_lock:
                self._attached[session_id] = self._attached.get(session_id, 0) + 1

    def detach(self, session_id: str) -> Dict[str, Any]:
        with self._global_lock:
            count = self._attached.get(session_id, 0)
            if count <= 1:
                self._attached.pop(session_id, None)
                last = True
            else:
                self._attached[session_id] = count - 1
                last = False
        if last:
            return self.end(session_id)
        return self.get(session_id)

    def end(self, session_id: str) -> Dict[str, Any]:
        session = self._require(session_id)
        with self._lock_for(session_id):
            if session.lifecycle in (Lifecycle.CLOSED, Lifecycle.FAILED):
                self._cleanup(session_id)
                return session.public()
            self._update(session, lifecycle=Lifecycle.STOPPING)
            self._cleanup(session_id)
            self._update(session, lifecycle=Lifecycle.CLOSED, activity=VoiceActivity.IDLE)
            return session.public()

    def _cleanup(self, session_id: str, release: bool = True,
                 final_power: Optional[PowerState] = None,
                 stop_runtime: bool = True) -> None:
        """The one cleanup path: audio/runtime first, then power lease."""

        with self._global_lock:
            self._attached.pop(session_id, None)
            self._voice_idle_since.pop(session_id, None)
            if final_power is not None or stop_runtime:
                self._lease_deadlines.pop(session_id, None)
            if stop_runtime:
                self._revocation_deadlines.pop(session_id, None)
        runtime = self._runtimes.get(session_id)
        if runtime is not None and (stop_runtime or not runtime.is_alive()):
            self._runtimes.pop(session_id, None)
            try:
                # stop() is also responsible for closing adapter resources
                # (for example, the child log handle) after an unexpected exit.
                runtime.stop()
            except Exception as error:
                log.warning("runtime cleanup failed for %s: %r", session_id, error)
        session = self._sessions.get(session_id)
        if session is None:
            with self._global_lock:
                self._locks.pop(session_id, None)
            return
        power = self._power_clients.pop(session_id, None)
        grant_id, session.grant_id = session.grant_id, ""
        released = None
        if release and power is not None and grant_id:
            try:
                released = power.release(grant_id)
            except Exception:
                log.exception("power lease release failed for %s", session_id)
                released = False
            else:
                if not released:
                    log.warning("Powergate did not confirm lease release for %s", session_id)
            self._update(session, power=final_power or (
                PowerState.RELEASED if released else PowerState.UNKNOWN), seconds_left=0)
        if grant_id:
            log.info("voice.lease_released session=%s grant=%s confirmed=%s",
                     session_id, grant_id[:8], released is True)
        self.events.publish("session.cleanup", {
            "session_id": session_id,
            "grant_released": released is True,
        })

    def shutdown(self) -> None:
        with self._global_lock:
            self._shutting_down = True
            ids = list(self._sessions)
        self.text_runtime.close()
        self.images.close()
        for session_id in ids:
            try:
                self.end(session_id)
            except KeyError:
                pass
        with self._global_lock:
            self._locks.clear()
        with self._memory_lock:
            if self._memory_store is not None:
                self._memory_store.close()
                self._memory_store = None

    # -- durable memory & context capsule (single authority) -------------

    def _legacy_memory_dir(self) -> Path:
        env_dir = os.environ.get("FLUXIBRI_MEMORY", "").strip()
        if env_dir:
            return Path(env_dir).expanduser()
        return self.tasks_dir / "memory"

    def memory_store(self) -> MemoryStore:
        """Lazily open the single WAL SQLite memory store for this sessiond."""
        with self._memory_lock:
            if self._memory_store is None:
                self._memory_store = MemoryStore(
                    self.state_dir / DEFAULT_DB_FILENAME,
                    legacy_dir=self._legacy_memory_dir(),
                    auto_migrate=True,
                )
            return self._memory_store

    def _emit_memory_changed(
        self,
        *,
        capsule_rev: str,
        user_id: str,
        scope: str,
        action: str,
        fact_id: str = "",
    ) -> None:
        self.events.publish("memory.changed", {
            "capsule_rev": capsule_rev,
            "user_id": user_id,
            "scope": scope,
            "action": action,
            "fact_id": fact_id,
        })

    def capsule_get(
        self,
        *,
        user_id: str = DEFAULT_USER_ID,
        scope: str = DEFAULT_SCOPE,
        include_private: bool = False,
        project_id: str = "",
        query: str = "",
        carrier_budget_tokens: int = DEFAULT_CARRIER_BUDGET_TOKENS,
        residual_budget_tokens: int = DEFAULT_RESIDUAL_BUDGET_TOKENS,
        as_of: Any = None,
        include_episodes: bool = False,
        residual_k: int = 6,
    ) -> Dict[str, Any]:
        return build_capsule(
            self.memory_store(),
            user_id=user_id,
            scope=scope,
            include_private=include_private,
            project_id=project_id,
            query=query,
            carrier_budget_tokens=carrier_budget_tokens,
            residual_budget_tokens=residual_budget_tokens,
            as_of=as_of,
            include_episodes=include_episodes,
            residual_k=residual_k,
        )

    def memory_facts_list(
        self,
        *,
        user_id: str = DEFAULT_USER_ID,
        scope: Optional[str] = None,
        include_retired: bool = False,
        include_private: Optional[bool] = None,
        category: Optional[str] = None,
        limit: int = 100,
        offset: int = 0,
        as_of: Any = None,
    ) -> Dict[str, Any]:
        return self.memory_store().list_facts(
            user_id=user_id,
            scope=scope,
            include_retired=include_retired,
            include_private=include_private,
            category=category,
            limit=limit,
            offset=offset,
            as_of=as_of,
        )

    def memory_facts_add(
        self,
        *,
        text: str,
        user_id: str = DEFAULT_USER_ID,
        scope: str = DEFAULT_SCOPE,
        category: str = "fact",
        source_kind: str = "user_explicit",
        trust: Optional[str] = None,
        confidence: Optional[float] = None,
        source_ref: str = "",
        source_sha256: Optional[str] = None,
        evidence_span: Optional[Mapping[str, Any]] = None,
        pinned_carrier: Optional[bool] = None,
        actor: str = "user",
        supersede_fact_ids: Optional[list[str]] = None,
        allow_heuristic_supersede: bool = True,
    ) -> Dict[str, Any]:
        result = self.memory_store().add_fact(
            text,
            user_id=user_id,
            scope=scope,
            category=category,
            source_kind=source_kind,
            trust=trust,
            confidence=confidence,
            source_ref=source_ref,
            source_sha256=source_sha256,
            evidence_span=evidence_span,
            pinned_carrier=pinned_carrier,
            actor=actor,
            supersede_fact_ids=supersede_fact_ids,
            allow_heuristic_supersede=allow_heuristic_supersede,
        )
        if result.get("added"):
            fact = result["fact"]
            if result.get("superseded"):
                action = "correct" if source_kind == "user_correction" else "supersede"
            else:
                action = "add"
            self._emit_memory_changed(
                capsule_rev=result["capsule_rev"],
                user_id=fact["user_id"],
                scope=fact["scope"],
                action=action,
                fact_id=fact["fact_id"],
            )
        return result

    def memory_facts_search(
        self,
        *,
        query: str,
        user_id: str = DEFAULT_USER_ID,
        scope: str = DEFAULT_SCOPE,
        include_private: bool = False,
        project_id: str = "",
        k: int = 6,
        max_tokens: Optional[int] = None,
        as_of: Any = None,
        include_episodes: bool = False,
        exclude_fact_ids: tuple[str, ...] = (),
    ) -> Dict[str, Any]:
        return self.memory_store().search(
            query,
            user_id=user_id,
            scope=scope,
            include_private=include_private,
            project_id=project_id,
            k=k,
            max_tokens=max_tokens,
            as_of=as_of,
            include_episodes=include_episodes,
            exclude_fact_ids=exclude_fact_ids,
        )

    def memory_facts_pin(
        self,
        *,
        fact_id: str,
        pinned: bool = True,
        actor: str = "user",
    ) -> Dict[str, Any]:
        store = self.memory_store()
        existing = store.get_fact(fact_id)
        result = store.pin_fact(fact_id, pinned=pinned, actor=actor)
        uid = existing["user_id"] if existing else DEFAULT_USER_ID
        sc = existing["scope"] if existing else DEFAULT_SCOPE
        self._emit_memory_changed(
            capsule_rev=result["capsule_rev"],
            user_id=uid,
            scope=sc,
            action="pin",
            fact_id=fact_id,
        )
        return result

    def memory_forget(
        self,
        *,
        fact_id: str,
        reason: str = "",
        hard_delete: bool = False,
        actor: str = "user",
    ) -> Dict[str, Any]:
        store = self.memory_store()
        existing = store.get_fact(fact_id)
        result = store.forget_fact(
            fact_id,
            reason=reason,
            hard_delete=hard_delete,
            actor=actor,
        )
        uid = existing["user_id"] if existing else DEFAULT_USER_ID
        sc = existing["scope"] if existing else DEFAULT_SCOPE
        self._emit_memory_changed(
            capsule_rev=result["capsule_rev"],
            user_id=uid,
            scope=sc,
            action="hard_delete" if hard_delete else "forget",
            fact_id=fact_id,
        )
        return result

    def memory_undo(
        self,
        *,
        event_id: Optional[int] = None,
        actor: str = "user",
    ) -> Dict[str, Any]:
        store = self.memory_store()
        result = store.undo(event_id=event_id, actor=actor)
        uid = DEFAULT_USER_ID
        sc = DEFAULT_SCOPE
        probe_id = result.get("fact_id") or (
            (result.get("restored_fact_ids") or [None])[0]
        )
        if isinstance(probe_id, str) and probe_id:
            fact = store.get_fact(probe_id)
            if fact is not None:
                uid = fact["user_id"]
                sc = fact["scope"]
        self._emit_memory_changed(
            capsule_rev=result["capsule_rev"],
            user_id=uid,
            scope=sc,
            action="undo",
            fact_id=str(result.get("fact_id") or ""),
        )
        return result

    def memory_inspect(
        self,
        *,
        fact_id: Optional[str] = None,
        user_id: str = DEFAULT_USER_ID,
        scope: str = DEFAULT_SCOPE,
        include_private: bool = False,
        capsule_rev: Optional[str] = None,
        event_limit: int = 50,
    ) -> Dict[str, Any]:
        return self.memory_store().inspect(
            fact_id=fact_id,
            user_id=user_id,
            scope=scope,
            include_private=include_private,
            capsule_rev=capsule_rev,
            event_limit=event_limit,
        )

    def memory_dream_run(
        self,
        *,
        keep_days: int = 30,
        actor: str = "dream",
        label: str = "dream",
        eval_gate: Optional[Callable[[Any], Any]] = None,
    ) -> Dict[str, Any]:
        from harness.memory_dream import consolidate_store

        result = consolidate_store(
            self.memory_store(),
            keep_days=keep_days,
            actor=actor,
            label=label,
            eval_gate=eval_gate,
        )
        self._emit_memory_changed(
            capsule_rev=result["capsule_rev"],
            user_id=DEFAULT_USER_ID,
            scope=DEFAULT_SCOPE,
            action="dream_commit" if result.get("committed") else "dream_rollback",
            fact_id="",
        )
        return result

    def memory_dream_rollback(
        self,
        *,
        snapshot_id: Optional[str] = None,
        actor: str = "dream",
        reason: str = "",
    ) -> Dict[str, Any]:
        result = self.memory_store().rollback_snapshot(
            snapshot_id=snapshot_id,
            actor=actor,
            reason=reason,
        )
        self._emit_memory_changed(
            capsule_rev=result["capsule_rev"],
            user_id=DEFAULT_USER_ID,
            scope=DEFAULT_SCOPE,
            action="dream_rollback",
            fact_id="",
        )
        return result

    # -- ergonomics: cancel ask, delete conversation/task, EdgeEver RPC --

    def cancel_ask(self, *, session_id: str = "", request_id: str = "") -> Dict[str, Any]:
        """Idempotently cancel in-flight Ask subprocess group(s)."""
        return self.text_runtime.cancel(session_id=session_id, request_id=request_id)

    def delete_conversation(self, session_id: str) -> Dict[str, Any]:
        """Idempotently delete a saved conversation, refusing active sessions (fail-closed)."""
        if not isinstance(session_id, str) or not SESSION_ID.fullmatch(session_id):
            raise ValueError("invalid session_id")
        with self._work_lock, self._lock_for(session_id):
            with self._global_lock:
                if (
                    self.text_runtime.is_session_active(session_id)
                    or session_id in self._runtimes
                    or self._attached.get(session_id, 0) > 0
                ):
                    raise SessionActiveError("Cannot delete an active voice or Ask session.")
                session = self._sessions.get(session_id)
                if session is not None and session.lifecycle not in TERMINAL_LIFECYCLES:
                    raise SessionActiveError("Cannot delete an active voice or Ask session.")
                for other in self._sessions.values():
                    if other.id == session_id or other.lifecycle in TERMINAL_LIFECYCLES:
                        continue
                    if (
                        other.conversation.context_session == session_id
                        or other.work_ref.partition("/")[0] == session_id
                    ):
                        raise SessionActiveError(
                            "Cannot delete a conversation used by an active session."
                        )
                removed_disk = self.store.delete(session_id)
                existed = session is not None or removed_disk
                self._sessions.pop(session_id, None)
                self._locks.pop(session_id, None)
                self._attached.pop(session_id, None)
                self._lease_deadlines.pop(session_id, None)
                self._revocation_deadlines.pop(session_id, None)
                self._voice_idle_since.pop(session_id, None)
        if existed:
            self.events.publish("session.deleted", {"session_id": session_id})
        return {"ok": True, "deleted": existed, "session_id": session_id}

    def delete_task(self, task_id: str) -> Dict[str, Any]:
        """Idempotently delete a queued or completed task record."""
        result = tasks_module.delete_task(task_id, tasks_dir=self.tasks_dir)
        if result.get("deleted"):
            self.events.publish("task.deleted", {"id": result["id"]})
        return result

    def edgeever_status(self) -> Dict[str, Any]:
        """Check EdgeEver configuration and health via bridge without exposing secrets."""
        from .edgeever_bridge import (
            DEFAULT_NOTEBOOK,
            check_health,
            emit_edgeever_event,
            load_edgeever_config,
            load_edgeever_login_meta,
        )

        cfg = load_edgeever_config()
        login_meta = load_edgeever_login_meta()
        raw_store = str(login_meta.get("store") or "")
        login_store = "keychain" if raw_store == "keychain" else ("file" if raw_store else "")
        base = {
            "has_login": bool(login_meta.get("has_login")),
            "username": str(login_meta.get("username") or ""),
            "login_store": login_store,
        }
        if cfg is None:
            return {
                "configured": False,
                "reachable": False,
                "url": "",
                "notebook": DEFAULT_NOTEBOOK,
                **base,
            }
        t0 = time.monotonic()
        reachable = check_health(cfg.base_url, timeout_s=EDGEEVER_STATUS_TIMEOUT_S)
        elapsed_ms = (time.monotonic() - t0) * 1000.0
        emit_edgeever_event(
            "edgeever.status",
            ok=reachable,
            duration_ms=elapsed_ms,
            error_type="" if reachable else "unreachable",
            source="rpc",
        )
        return {
            "configured": True,
            "reachable": bool(reachable),
            "url": cfg.base_url,
            "notebook": cfg.notebook,
            **base,
        }

    def edgeever_resolve(
        self,
        *,
        memo_id: str = "",
        url: str = "",
        timeout_s: float = EDGEEVER_RESOLVE_TIMEOUT_S,
    ) -> Dict[str, Any]:
        """Resolve open ``@fluxibri`` comments with single-flight serialization and bounded timeout."""
        from .edgeever_bridge import (
            EdgeEverClient,
            EdgeEverError,
            _classify_error,
            _extract_memo_id,
            _resolve_comment_via_powergate,
            emit_edgeever_event,
            load_edgeever_config,
            process_note_comments,
            process_notebook_comments,
        )

        if not isinstance(memo_id, str) or not isinstance(url, str):
            raise ValueError("memo_id and url must be strings")
        clean_memo = memo_id.strip()
        clean_url = url.strip()
        if (
            len(clean_memo) > 256
            or len(clean_url) > 2048
            or any(ord(ch) < 32 for ch in clean_memo)
            or any(ord(ch) < 32 for ch in clean_url)
        ):
            raise ValueError("invalid EdgeEver memo_id or url")
        cfg = load_edgeever_config()
        if cfg is None:
            emit_edgeever_event(
                "edgeever.resolve", ok=False, error_type="not_configured", source="rpc"
            )
            return {
                "ok": False,
                "error": "EdgeEver is not configured (~/.fluxibri/edgeever.json missing).",
            }
        target_memo = clean_memo or _extract_memo_id(clean_url)
        is_notebook = not bool(target_memo)
        target_key = f"notebook:{cfg.notebook}" if is_notebook else f"memo:{target_memo}"
        bounded_timeout = max(1.0, min(float(timeout_s), 180.0))
        deadline = time.monotonic() + bounded_timeout

        flight: Optional[_EdgeEverFlight] = None
        existing: Optional[_EdgeEverFlight] = None
        with self._edgeever_cond:
            while True:
                existing = self._edgeever_flights.get(target_key)
                if existing is not None:
                    break
                # Serialize notebook-wide scans against single-note resolves so they never overlap.
                conflicts = any(
                    active.is_notebook or is_notebook
                    for active in self._edgeever_flights.values()
                )
                if not conflicts:
                    flight = _EdgeEverFlight(is_notebook=is_notebook)
                    self._edgeever_flights[target_key] = flight
                    break
                remaining = deadline - time.monotonic()
                if remaining <= 0:
                    return {
                        "ok": False,
                        "error": "Timed out waiting for another comment resolution to finish.",
                    }
                self._edgeever_cond.wait(timeout=remaining)

        if existing is not None:
            remaining = max(0.1, deadline - time.monotonic())
            if not existing.done.wait(timeout=remaining):
                return {"ok": False, "error": "Timed out waiting for comment resolution."}
            shared = dict(existing.result or {"ok": False, "error": "Comment resolution failed."})
            shared["deduplicated"] = True
            return shared

        assert flight is not None
        gate_url = str(self.effective_config()["runtime"].get("gate_url", ""))
        t0 = time.monotonic()
        result: Dict[str, Any] = {"ok": False, "error": "Comment resolution failed."}
        try:
            http_timeout = min(15.0, max(1.0, deadline - time.monotonic()))
            client = EdgeEverClient(cfg, timeout_s=http_timeout)

            def resolver(markdown, comment):
                remaining = deadline - time.monotonic()
                if remaining <= 0.5:
                    raise EdgeEverError("EdgeEver comment resolution timed out.")
                return _resolve_comment_via_powergate(
                    markdown,
                    comment,
                    gate_url=gate_url,
                    timeout_s=min(60.0, remaining),
                )

            if target_memo:
                raw = process_note_comments(client, target_memo, resolver_fn=resolver)
            else:
                raw = process_notebook_comments(client, resolver_fn=resolver)
            result = _clean_edgeever_result(raw)
            emit_edgeever_event(
                "edgeever.resolve",
                ok=True,
                duration_ms=(time.monotonic() - t0) * 1000.0,
                handled=int(result.get("handled") or 0),
                source="rpc",
            )
            return dict(result)
        except (EdgeEverError, OSError, ValueError) as error:
            emit_edgeever_event(
                "edgeever.resolve",
                ok=False,
                duration_ms=(time.monotonic() - t0) * 1000.0,
                error_type=_classify_error(error),
                source="rpc",
            )
            result = {"ok": False, "error": _redact_token(str(error), cfg.token)[:240]}
            return dict(result)
        finally:
            flight.result = result
            flight.done.set()
            with self._edgeever_cond:
                self._edgeever_flights.pop(target_key, None)
                self._edgeever_cond.notify_all()


    @staticmethod
    def _voice_idle_limit_s() -> float:
        raw = os.environ.get("FLUXIBRI_VOICE_IDLE_SECONDS", "").strip()
        if not raw:
            return DEFAULT_VOICE_IDLE_SECONDS
        try:
            val = float(raw)
        except ValueError:
            return DEFAULT_VOICE_IDLE_SECONDS
        return val if val > 0.0 else 0.0
