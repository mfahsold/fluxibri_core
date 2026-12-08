"""Domain vocabulary for Fluxibri application sessions.

The session service is the only writer of these states.  Frontends send
intent; workers execute inference; Powergate remains the energy authority.
No module in this package may import a frontend.
"""

from __future__ import annotations

from dataclasses import dataclass, field
from enum import Enum
from typing import Any, Dict, Optional


class SessionKind(str, Enum):
    VOICE = "voice"
    TEXT = "text"
    TASK = "task"


class Lifecycle(str, Enum):
    CREATED = "created"
    STARTING = "starting"
    ACTIVE = "active"
    STOPPING = "stopping"
    CLOSED = "closed"
    FAILED = "failed"


class PowerState(str, Enum):
    UNKNOWN = "unknown"
    REQUESTING = "requesting"
    GRANTED = "granted"
    REFUSED = "refused"
    REVOKED = "revoked"
    RELEASED = "released"


class VoiceActivity(str, Enum):
    IDLE = "idle"
    LISTENING = "listening"
    TRANSCRIBING = "transcribing"
    THINKING = "thinking"
    SPEAKING = "speaking"


@dataclass(frozen=True)
class Failure:
    """Stable, frontend-safe failure; technical detail stays in the log."""

    code: str
    message: str
    stage: str
    retryable: bool = False
    hint: str = ""
    detail: str = ""

    def public(self) -> Dict[str, Any]:
        return {
            "code": self.code,
            "message": self.message,
            "stage": self.stage,
            "retryable": self.retryable,
            "hint": self.hint,
        }


@dataclass
class Session:
    """One application session, owned by the session service."""

    id: str
    kind: SessionKind
    profile: Dict[str, Any]
    lifecycle: Lifecycle = Lifecycle.CREATED
    power: PowerState = PowerState.UNKNOWN
    activity: VoiceActivity = VoiceActivity.IDLE
    grant_id: str = ""
    seconds_left: int = 0
    failure: Optional[Failure] = None
    turn: int = 0
    transcript: str = ""
    answer: str = ""
    created_at: float = 0.0
    updated_at: float = 0.0
    metadata: Dict[str, Any] = field(default_factory=dict)
    # Completed (user, assistant) turns.  This is conversation record, not
    # lease state: it survives a service restart, the grant never does.
    turns: list = field(default_factory=list)
    pending_turn: Optional[Dict[str, Any]] = None

    def public(self) -> Dict[str, Any]:
        return {
            "id": self.id,
            "kind": self.kind.value,
            "profile": self.profile,
            "lifecycle": self.lifecycle.value,
            "power": self.power.value,
            "activity": self.activity.value,
            "seconds_left": self.seconds_left,
            "turn": self.turn,
            "transcript": self.transcript,
            "answer": self.answer,
            "failure": self.failure.public() if self.failure else None,
            "metadata": self.metadata,
            "history_turns": len(self.turns),
            "created_at": self.created_at,
            "updated_at": self.updated_at,
        }
