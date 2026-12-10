"""Explicit labels for the last model turn: gut or schlecht.

A router can only learn from outcomes it can see. This records the household's
own verdict next to the turn it judges, keyed by the turn id the voice runtime
already logs. Nothing of the question or answer is copied into the label.
"""

from __future__ import annotations

import json
import os
from pathlib import Path
import time
from typing import Any, Dict, Optional

LABELS = {"gut": "good", "schlecht": "bad"}


def state_dir() -> Path:
    return Path(os.environ.get("FLUXIBRI_STATE_DIR")
                or Path.home() / ".fluxibri" / "state").expanduser()


def feedback_path(root: Optional[Path] = None) -> Path:
    return Path(root or state_dir()) / "feedback.jsonl"


def last_turn(root: Optional[Path] = None) -> Optional[Dict[str, Any]]:
    """The newest completed turn across the durable session records."""
    directory = Path(root or state_dir()) / "sessions"
    newest = None
    for path in directory.glob("s_*.json"):
        try:
            record = json.loads(path.read_text(encoding="utf-8"))
        except (OSError, ValueError):
            continue
        conversation = (record.get("conversation")
                        if isinstance(record.get("conversation"), dict) else record)
        turns = conversation.get("turns") or []
        if not turns:
            continue
        turn = turns[-1]
        if not isinstance(turn, dict) or not turn.get("turn_id"):
            continue
        stamp = float(conversation.get("updated_at") or 0.0)
        if newest is None or stamp >= newest[0]:
            newest = (stamp, {
                "session_id": str(conversation.get("id") or ""),
                "turn_id": str(turn["turn_id"]),
                "at": turn.get("at"),
            })
    return newest[1] if newest else None


def record(label: str, root: Optional[Path] = None,
           now: Optional[float] = None) -> Dict[str, Any]:
    """Append one label for the last turn; returns the written row."""
    key = LABELS.get(str(label or "").strip().lower())
    if key is None:
        raise ValueError("label must be one of: %s"
                         % ", ".join(sorted(LABELS)))
    turn = last_turn(root)
    if turn is None:
        raise ValueError("no completed turn to label yet")
    row = {"turn_id": turn["turn_id"], "session_id": turn["session_id"],
           "label": key, "at": time.time() if now is None else now}
    path = feedback_path(root)
    path.parent.mkdir(parents=True, exist_ok=True)
    with path.open("a", encoding="utf-8") as handle:
        handle.write(json.dumps(row, ensure_ascii=False) + "\n")
    return row
