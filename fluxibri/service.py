"""Application use cases.  This module is the single session-state writer."""

from __future__ import annotations

import json
import logging
import os
from pathlib import Path
import re
import shutil
import threading
import time
import uuid
from typing import Any, Callable, Dict, Mapping, Optional

from . import config as config_module
from .domain import Failure, Lifecycle, PowerState, Session, SessionKind, VoiceActivity
from .events import EventBus
from .power import PowerClient
from .voice_runtime import VoiceRuntime

log = logging.getLogger("fluxibri.session")

RuntimeFactory = Callable[[Path, Path, dict, str], VoiceRuntime]
PowerFactory = Callable[[dict], PowerClient]

# Conversation records outlive the process; leases never do.  A record is
# small, but it is written on every state change, so keep the format flat and
# the retention bounded.
STATE_SCHEMA = 1
MAX_SESSION_RECORDS = 100
MAX_HISTORY_TURNS = 100
TERMINAL_LIFECYCLES = (Lifecycle.CLOSED, Lifecycle.FAILED)
# Runtime-only facts: a restarted service must not inherit a stale audio
# endpoint or a lease it cannot own.
VOLATILE_METADATA = ("audio_socket", "started_at")
SESSION_ID = re.compile(r"s_[0-9a-f]{12}")


def new_id(prefix: str) -> str:
    return prefix + "_" + uuid.uuid4().hex[:12]


def default_runtime_factory(root: Path, socket_path: Path, profile: dict,
                            grant_id: str) -> VoiceRuntime:
    return VoiceRuntime(root, socket_path, profile, grant_id)


def default_power_factory(profile: dict) -> PowerClient:
    return PowerClient(str(profile.get("runtime", {}).get("gate_url", "")),
                       str(profile.get("voice", {}).get("brain", "voice:chain")))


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
        self.config_path = Path(config_path) if config_path else None
        self._config = dict(config) if config is not None else config_module.load(config_path)
        self.runtime_dir = Path(runtime_dir) if runtime_dir else (
            Path.home() / ".fluxibri" / "run")
        self.runtime_dir.mkdir(parents=True, exist_ok=True, mode=0o700)
        self.runtime_dir.chmod(0o700)
        # Sockets are runtime; session records and Pi session files are state.
        self.state_dir = Path(state_dir) if state_dir else (
            self.runtime_dir.parent / "state")
        self._sessions_dir = self.state_dir / "sessions"
        self._sessions_dir.mkdir(parents=True, exist_ok=True, mode=0o700)
        self._sessions_dir.chmod(0o700)
        self.runtime_factory = runtime_factory
        self.power_factory = power_factory
        self.power_required = power_required
        self.events = EventBus()
        self._sessions: Dict[str, Session] = {}
        self._runtimes: Dict[str, VoiceRuntime] = {}
        self._power_clients: Dict[str, PowerClient] = {}
        self._locks: Dict[str, threading.RLock] = {}
        self._attached: Dict[str, int] = {}
        self._lease_deadlines: Dict[str, float] = {}
        self._revocation_deadlines: Dict[str, float] = {}
        self._global_lock = threading.RLock()
        self._shutting_down = False
        self._recover()

    # -- durable records --------------------------------------------------
    def _record_path(self, session_id: str) -> Path:
        return self._sessions_dir / (session_id + ".json")

    def _session_dir(self, session_id: str) -> Path:
        return self._sessions_dir / session_id

    @staticmethod
    def _durable_metadata(metadata: Mapping[str, Any]) -> Dict[str, Any]:
        return {key: value for key, value in metadata.items()
                if key not in VOLATILE_METADATA}

    def _record(self, session: Session) -> Dict[str, Any]:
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
            "metadata": self._durable_metadata(session.metadata),
            "turns": [dict(turn) for turn in session.turns[-MAX_HISTORY_TURNS:]],
        }

    def _persist(self, session: Session) -> None:
        """Atomically write the durable part of one session.

        A full disk or a permission problem must never end a live voice
        session, so persistence failures are logged and dropped.
        """
        try:
            with self._lock_for(session.id):
                path = self._record_path(session.id)
                temp = path.with_name(path.name + ".tmp")
                with open(temp, "w", encoding="utf-8") as handle:
                    json.dump(self._record(session), handle, ensure_ascii=False,
                              separators=(",", ":"))
                os.chmod(temp, 0o600)
                os.replace(temp, path)
        except (OSError, TypeError, ValueError):
            log.warning("could not persist session %s", session.id, exc_info=True)

    def _from_record(self, data: Any) -> Optional[Session]:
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
                metadata=self._durable_metadata(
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

    def _recover(self) -> None:
        """Load conversation records, never leases.

        A record can say what was said; it cannot say that Powergate still
        owes this process a grant.  Interrupted sessions therefore come back
        as failed with no power, ready to be started again through the gate.
        """
        recovered = 0
        interrupted = 0
        for path in sorted(self._sessions_dir.glob("s_*.json")):
            try:
                data = json.loads(path.read_text(encoding="utf-8"))
            except (OSError, ValueError) as error:
                log.warning("ignoring unreadable session record %s: %r",
                            path.name, error)
                continue
            session = self._from_record(data)
            if session is None or path != self._record_path(session.id):
                continue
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
                        "Die Sitzung wurde durch einen Neustart des Dienstes unterbrochen.",
                        "session", retryable=True,
                        hint="Starte die Sitzung erneut, um das Gespräch fortzusetzen."))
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
        with self._global_lock:
            ordered = sorted(self._sessions.values(),
                             key=lambda item: item.updated_at, reverse=True)
        live = [item for item in ordered
                if item.lifecycle not in TERMINAL_LIFECYCLES]
        terminal = [item for item in ordered
                    if item.lifecycle in TERMINAL_LIFECYCLES]
        excess = terminal[max(0, MAX_SESSION_RECORDS - len(live)):]
        for session in excess:
            with self._global_lock:
                self._sessions.pop(session.id, None)
            try:
                self._record_path(session.id).unlink()
            except FileNotFoundError:
                pass
            shutil.rmtree(self._session_dir(session.id), ignore_errors=True)

    # -- configuration ---------------------------------------------------
    def reload_config(self) -> None:
        self._config = config_module.load(self.config_path)

    def effective_config(self, profile: Optional[str] = None) -> Dict[str, Any]:
        return config_module.resolve(self._config, profile)

    # -- state -----------------------------------------------------------
    def list_sessions(self) -> list[dict]:
        with self._global_lock:
            return [self._public(session) for session in self._sessions.values()]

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
        for name, value in changes.items():
            setattr(session, name, value)
        session.updated_at = time.time()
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
                       overrides: Optional[Mapping[str, Any]] = None) -> Dict[str, Any]:
        try:
            session_kind = SessionKind(kind)
        except ValueError:
            raise ValueError("unknown session kind %r" % kind)
        if session_kind != SessionKind.VOICE:
            raise ValueError("only voice sessions are currently supported")
        snapshot = config_module.resolve(self._config, profile, overrides)
        session = Session(
            id=new_id("s"), kind=session_kind, profile=snapshot,
            created_at=time.time(), updated_at=time.time(),
        )
        with self._global_lock:
            self._sessions[session.id] = session
        self._persist(session)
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
            self._update(session, lifecycle=Lifecycle.STARTING,
                         power=PowerState.REQUESTING,
                         failure=None, pending_turn=None)
            try:
                power = self.power_factory(session.profile)
                self._power_clients[session_id] = power
                ok, reason, grant_id, seconds = power.acquire()
                if ok and (not grant_id or seconds <= 0):
                    if grant_id:
                        try:
                            power.release(grant_id)
                        except Exception:
                            log.exception("invalid Powergate grant cleanup failed")
                    ok = False
                    grant_id = ""
                    reason = "Powergate returned an invalid lease"
            except Exception as error:
                self._update(session, power=PowerState.REFUSED)
                self._failure(session, Failure(
                    "power_unavailable", "Die Energie-Freigabe ist nicht erreichbar.",
                    "power", retryable=True,
                    hint="Prüfe Powergate und den aktuellen Energie-Status.",
                    detail=repr(error)))
                self._cleanup(session_id, release=False)
                return self._require(session_id).public()
            if not ok and self.power_required:
                unavailable = str(reason).startswith("powergate_unavailable:")
                self._update(session, power=PowerState.REFUSED)
                self._failure(session, Failure(
                    "power_unavailable" if unavailable else "power_insufficient",
                    "Powergate ist nicht erreichbar." if unavailable
                    else "Die Sonne reicht gerade nicht.",
                    "power", retryable=True,
                    hint="Prüfe den lokalen Powergate-Dienst und seinen Energie-Endpunkt."
                    if unavailable else "Versuche es bei mehr Überschuss noch einmal.",
                    detail=reason))
                self._cleanup(session_id, release=False)
                return self._require(session_id).public()
            if ok:
                self._lease_deadlines[session_id] = time.monotonic() + max(0, seconds)
                self._update(session, power=PowerState.GRANTED,
                             grant_id=grant_id, seconds_left=seconds)
            else:
                # Explicit standalone/test mode only.
                self._update(session, power=PowerState.UNKNOWN)
            if session.kind == SessionKind.VOICE:
                runtime_socket = self.runtime_dir / (session_id + ".voice.sock")
                runtime_profile = dict(session.profile)
                runtime_profile["session_id"] = session.id
                runtime_profile["state_dir"] = str(self.state_dir)
                runtime_profile["grant_seconds"] = seconds
                runtime_profile["control_socket"] = str(
                    session.profile["runtime"].get("control_socket") or
                    (self.runtime_dir.parent / "session.sock"))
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
                        "Die Sprachkette konnte nicht starten.",
                        "voice", retryable=True,
                        hint="Prüfe die Diagnose und die Sprach-Worker.",
                        detail=repr(error)))
                    self._cleanup(session_id)
                    return self._require(session_id).public()
                self._update(
                    session,
                    lifecycle=Lifecycle.ACTIVE,
                    activity=VoiceActivity.LISTENING,
                    metadata={"audio_socket": str(runtime_socket),
                              "started_at": time.time()},
                )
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
                if deadline is not None and time.monotonic() >= deadline:
                    session = self._require(session_id)
                    expired = False
                    with self._lock_for(session_id):
                        current_deadline = self._lease_deadlines.get(session_id)
                        if (session.lifecycle == Lifecycle.ACTIVE
                                and current_deadline is not None
                                and time.monotonic() >= current_deadline):
                            self._revoke(session, Failure(
                                "power_lease_expired",
                                "Die Energiefreigabe ist abgelaufen.",
                                "power", retryable=True))
                            expired = True
                    if expired:
                        return
                time.sleep(0.25)
            session = self._require(session_id)
            with self._lock_for(session_id):
                if session.lifecycle not in (Lifecycle.CLOSED, Lifecycle.FAILED):
                    code = runtime.return_code()
                    if code not in (0, -2, 130, 143):
                        self._failure(session, Failure(
                            "audio_endpoint_failed",
                            "Die Audioverbindung wurde beendet.",
                            "audio", retryable=True,
                            hint="Prüfe Mikrofonberechtigung und Client-Protokoll.",
                            detail="exit=%r" % code))
                    else:
                        self._update(session, lifecycle=Lifecycle.CLOSED,
                                     activity=VoiceActivity.IDLE)
                    self._cleanup(session_id)
                    if session.lifecycle == Lifecycle.CLOSED:
                        self._update(session, power=PowerState.RELEASED)
                else:
                    self._cleanup(session_id, release=False)
        except KeyError:
            return
        except Exception:
            log.exception("runtime monitor failed for %s", session_id)

    def update_transcript(self, session_id: str, transcript: str, turn: str = "") -> Dict[str, Any]:
        session = self._require(session_id)
        with self._lock_for(session_id):
            session.metadata["turn_id"] = turn
            session.pending_turn = {"turn_id": turn,
                                    "user": str(transcript)[:4000],
                                    "at": time.time()}
            self._update(session, transcript=str(transcript)[:4000])
            self.events.publish("transcript.final", {
                "session_id": session_id, "turn_id": turn,
                "text": session.transcript,
            })
            return session.public()

    def update_answer(self, session_id: str, answer: str, turn: str = "") -> Dict[str, Any]:
        session = self._require(session_id)
        with self._lock_for(session_id):
            session.metadata["turn_id"] = turn
            pending = session.pending_turn or {}
            pending_id = str(pending.get("turn_id", ""))
            matches = not turn or not pending_id or pending_id == turn
            session.turns.append({
                "turn_id": turn or pending_id,
                "user": str(pending.get("user", "")) if matches else "",
                "assistant": str(answer)[:8000],
                "at": time.time(),
            })
            del session.turns[:-MAX_HISTORY_TURNS]
            session.pending_turn = None
            self._update(session, answer=str(answer)[:8000])
            self.events.publish("response.text", {
                "session_id": session_id, "turn_id": turn,
                "text": session.answer,
            })
            return session.public()

    def history(self, session_id: str) -> Dict[str, Any]:
        """The durable conversation record, separate from the live lease."""
        session = self._require(session_id)
        with self._lock_for(session_id):
            return {"session_id": session.id,
                    "turns": [dict(turn) for turn in session.turns]}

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
            self._update(session, activity=state)
            return session.public()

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
                    "power_lease_expired", "Die Energiefreigabe ist abgelaufen.",
                    "power", retryable=True))
                return session.public()
            power = self._power_clients.get(session_id)
            if power is None or not session.grant_id:
                return session.public()
            try:
                ok, reason, seconds = power.renew(session.grant_id)
            except Exception as error:
                self._revoke(session, Failure(
                    "power_renewal_failed",
                    "Die Energiefreigabe konnte nicht bestätigt werden.",
                    "power", retryable=True, detail=repr(error)))
                return session.public()
            if ok and seconds <= 0:
                ok, reason = False, "Powergate returned a non-positive lease duration"
            if ok:
                self._lease_deadlines[session_id] = time.monotonic() + max(0, seconds)
                self._update(session, power=PowerState.GRANTED,
                             activity=VoiceActivity.LISTENING,
                             seconds_left=seconds)
                session.turn += 1
                session.transcript = ""
                session.answer = ""
                session.updated_at = time.time()
                self.events.publish("turn.started", session.public())
            else:
                self._revoke(session, Failure(
                    "power_revoked",
                    "Die Sonne reicht nicht mehr. Wir sprechen bald weiter.",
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
            self._update(session, lifecycle=Lifecycle.CLOSED,
                         activity=VoiceActivity.IDLE,
                         power=(PowerState.RELEASED if session.power in
                                (PowerState.GRANTED, PowerState.UNKNOWN)
                                else session.power))
            return session.public()

    def _cleanup(self, session_id: str, release: bool = True,
                 final_power: Optional[PowerState] = None,
                 stop_runtime: bool = True) -> None:
        """The one cleanup path: audio/runtime first, then power lease."""

        with self._global_lock:
            self._attached.pop(session_id, None)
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
            self._update(session, power=final_power or (
                PowerState.RELEASED if released else PowerState.UNKNOWN))
        self.events.publish("session.cleanup", {
            "session_id": session_id,
            "grant_released": released is True,
        })

    def reconcile(self) -> None:
        """Drop orphan runtimes and release sessions left by a dead owner."""

        with self._global_lock:
            ids = list(self._sessions)
        for session_id in ids:
            session = self._sessions[session_id]
            if session.lifecycle in (Lifecycle.CLOSED, Lifecycle.FAILED):
                self._cleanup(session_id)

    def shutdown(self) -> None:
        with self._global_lock:
            self._shutting_down = True
            ids = list(self._sessions)
        for session_id in ids:
            try:
                self.end(session_id)
            except KeyError:
                pass
