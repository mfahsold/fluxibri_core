"""One evidence model behind the stats view and the calibration report.

Both read the same voice JSONL: a turn's classified features, the tiers the
gate granted, the model that answered, and the household's explicit label.
Parsing and aggregation live here once; the CLIs only render.
"""

from __future__ import annotations

import json
from pathlib import Path
from typing import Any, Dict, Iterable, List, Mapping, Optional

from .calibration import bucket_name


def read_rows(paths: Iterable[Path]) -> Iterable[Dict[str, Any]]:
    """Every parseable JSON object from the given JSONL files, in order."""
    for path in paths:
        try:
            with Path(path).open(encoding="utf-8", errors="replace") as handle:
                for line in handle:
                    try:
                        row = json.loads(line)
                    except ValueError:
                        continue
                    if isinstance(row, dict):
                        yield row
        except FileNotFoundError:
            continue  # The writer can rotate or prune a listed file.


def read_labels(path: Optional[Path]) -> Dict[str, str]:
    """turn_id -> good|bad; the last label for a turn wins."""
    labels: Dict[str, str] = {}
    if path is None:
        return labels
    for row in read_rows([Path(path)]):
        if row.get("turn_id") and row.get("label") in ("good", "bad"):
            labels[str(row["turn_id"])] = str(row["label"])
    return labels


def turn_rows(rows: Iterable[Mapping[str, Any]]) -> Dict[str, Dict[str, Any]]:
    """turn_id -> one merged record (features, tiers, switch, served model)."""
    turns: Dict[str, Dict[str, Any]] = {}
    for row in rows:
        if not isinstance(row, Mapping):
            continue
        turn_id = str(row.get("turn_id") or "")
        if not turn_id:
            continue
        entry = turns.setdefault(turn_id, {})
        event = row.get("event")
        if event == "task.requirement":
            raw = str(row.get("features") or "")
            entry["features"] = [item for item in raw.split(",") if item]
            entry["required_tier"] = row.get("required_tier") or ""
            entry["granted_tier"] = row.get("granted_tier") or ""
            entry["switched_model"] = row.get("switched_model") or ""
        elif event == "brain.pi_done":
            entry["served_model"] = row.get("served_model") or ""
            entry["request_id"] = row.get("request_id") or ""
    return turns


def served_tier(turn: Mapping[str, Any]) -> str:
    """The tier that answered, inferred from the grant and the logged switch.

    Not from a model name: a name is routing data, the grant is the decision.
    """
    if not turn.get("served_model") or not turn.get("request_id"):
        return ""
    if turn.get("switched_model"):
        return "large"
    granted = turn.get("granted_tier")
    return granted if granted in ("small", "large") else ""


def bucket(turn: Mapping[str, Any]) -> str:
    return bucket_name(turn.get("features") or [])


def collect(turns: Mapping[str, Mapping[str, Any]],
            labels: Mapping[str, str]) -> Dict[str, Dict[str, Dict[str, int]]]:
    """bucket -> per-tier {"n", "bad"} over the labelled turns."""
    buckets: Dict[str, Dict[str, Dict[str, int]]] = {}
    for turn_id, label in labels.items():
        turn = turns.get(turn_id)
        tier = served_tier(turn) if turn else ""
        if not tier:
            continue
        counts = buckets.setdefault(
            bucket(turn), {"small": {"n": 0, "bad": 0},
                           "large": {"n": 0, "bad": 0}})
        counts[tier]["n"] += 1
        if label == "bad":
            counts[tier]["bad"] += 1
    return buckets


def _bump(mapping: Dict[str, int], key: str, amount: int = 1) -> None:
    mapping[key] = mapping.get(key, 0) + amount


def summary(turns: Mapping[str, Mapping[str, Any]],
            labels: Mapping[str, str]) -> Dict[str, Any]:
    """The compact per-turn view ``make stats`` renders."""
    result: Dict[str, Any] = {
        "turns": 0, "served_models": {}, "required": {}, "granted": {},
        "switched": 0, "limited": 0,
        "feedback": {"good": 0, "bad": 0, "by_bucket": {}},
    }
    for turn_id, turn in turns.items():
        if not any(turn.get(key) for key in
                   ("required_tier", "granted_tier", "switched_model",
                    "served_model")):
            # Older logs know the turn id but carry none of the routing facts.
            continue
        result["turns"] += 1
        if turn.get("served_model"):
            _bump(result["served_models"], str(turn["served_model"]))
        if turn.get("required_tier"):
            _bump(result["required"], str(turn["required_tier"]))
        if turn.get("granted_tier"):
            _bump(result["granted"], str(turn["granted_tier"]))
        if turn.get("switched_model"):
            result["switched"] += 1
        if (turn.get("required_tier") == "large"
                and served_tier(turn) == "small"):
            result["limited"] += 1
        label = labels.get(turn_id)
        if label in ("good", "bad"):
            result["feedback"][label] += 1
            counts = result["feedback"]["by_bucket"].setdefault(
                bucket(turn), {"good": 0, "bad": 0})
            counts[label] += 1
    return result
