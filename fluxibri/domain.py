"""Domain vocabulary for Fluxibri application sessions.

The session service is the only writer of these states.  Frontends send
intent; workers execute inference; Powergate remains the energy authority.
No module in this package may import a frontend.
"""

from __future__ import annotations

from dataclasses import dataclass, field
from enum import Enum
from typing import Any, Dict, Mapping, Optional


class ConversationSaveError(RuntimeError):
    """A conversation or completed turn could not be committed."""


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

    @classmethod
    def from_public(cls, data: Mapping[str, Any]) -> "Failure":
        raw_detail = str(data.get("detail", ""))
        clean_detail = " ".join(raw_detail.splitlines())[:1000]
        return cls(code=str(data.get("code", "unknown"))[:64],
                   message=str(data.get("message", ""))[:2000],
                   stage=str(data.get("stage", "session"))[:64],
                   retryable=data.get("retryable") is True,
                   hint=str(data.get("hint", ""))[:1000],
                   detail=clean_detail)

    def public(self) -> Dict[str, Any]:
        return {
            "code": self.code,
            "message": self.message,
            "stage": self.stage,
            "retryable": self.retryable,
            "hint": self.hint,
        }


@dataclass
class Conversation:
    """The durable part of a session: identity, profile and said words.

    A conversation outlives every lease.  It is what a restart recovers and
    what a client resumes; nothing in it may grant power.
    """

    id: str
    kind: SessionKind
    profile: Dict[str, Any]
    # Completed (user, assistant) turns plus the one in flight.
    turns: list = field(default_factory=list)
    pending_turn: Optional[Dict[str, Any]] = None
    work_items: Dict[str, Dict[str, Any]] = field(default_factory=dict)
    work_ref: str = ""
    context_session: str = ""
    transcript: str = ""
    answer: str = ""
    created_at: float = 0.0
    updated_at: float = 0.0
    metadata: Dict[str, Any] = field(default_factory=dict)


@dataclass
class Session:
    """One live lease over a conversation; at most one per conversation.

    ``session.id`` stays the conversation id - the stable identity every
    front door, the Pi session file and the durable record already use -
    while ``lease_id`` is new for every start and dies with the process.
    """

    conversation: Conversation
    lease_id: str = ""
    lifecycle: Lifecycle = Lifecycle.CREATED
    power: PowerState = PowerState.UNKNOWN
    activity: VoiceActivity = VoiceActivity.IDLE
    grant_id: str = ""
    seconds_left: int = 0
    tts_tier: str = "standard"
    tts_voice: Optional[Dict[str, str]] = None
    failure: Optional[Failure] = None
    turn: int = 0
    work_turn: str = ""

    def __getattr__(self, name):
        # Durable fields live on the conversation; the lease fields above are
        # found first by normal lookup.  object.__getattribute__ keeps a
        # missing conversation from recursing through __getattr__.
        conversation = object.__getattribute__(self, "conversation")
        return getattr(conversation, name)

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
            # The newest completed exchange, short enough for a menu line.
            # transcript/answer are cleared at every turn boundary, so after
            # an aborted turn they can be empty while the record is not.
            "last_turn": ({
                "turn_id": self.turns[-1].get("turn_id"),
                "user": str(self.turns[-1].get("user", ""))[:120],
                "assistant": str(self.turns[-1].get("assistant", ""))[:120],
            } if self.turns else None),
            "created_at": self.created_at,
            "updated_at": self.updated_at,
            "lease_id": self.lease_id,
            **({"tts_tier": self.tts_tier, "tts_voice": self.tts_voice}
               if self.kind == SessionKind.VOICE else {}),
        }
