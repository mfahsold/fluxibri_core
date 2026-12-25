"""One evidence model behind the stats view and the calibration report.

Both read the same voice and ask JSONL events: a turn's classified features,
the tiers the gate granted, the model and channel that answered, optional
swarm-burst / honesty-guard / workspace-note telemetry, and the household's
explicit label. Prompt text, answers, and URLs are never stored here.
Parsing and aggregation live here once; the CLIs only render.
"""

from __future__ import annotations

import json
import math
import os
import statistics
from datetime import datetime, timezone
from pathlib import Path
from typing import Any, Dict, Iterable, List, Mapping, Optional

from .calibration import bucket_name
from .config import default_state_dir


def default_ask_log(state_dir: Optional[Path] = None) -> Path:
    """Path to the prompt-free ask telemetry JSONL file."""
    override = os.environ.get("FLUXIBRI_ASK_LOG", "").strip()
    if override and override != "0":
        return Path(override).expanduser()
    return Path(state_dir or default_state_dir()) / "ask-events.jsonl"


def append_ask_event(event: Mapping[str, Any], *, state_dir: Optional[Path] = None) -> Optional[Path]:
    """Append one prompt-free ``ask.done`` event (fail-safe; opt-out via FLUXIBRI_ASK_LOG=0)."""
    if os.environ.get("FLUXIBRI_ASK_LOG", "").strip() == "0":
        return None
    path = default_ask_log(state_dir)
    row: Dict[str, Any] = {
        "ts": datetime.now(timezone.utc).isoformat(),
        "event": "ask.done",
    }
    row.update({k: v for k, v in event.items() if k not in ("ts", "event")})
    try:
        path.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
        flags = os.O_WRONLY | os.O_CREAT | os.O_APPEND
        with os.fdopen(os.open(path, flags, 0o600), "a", encoding="utf-8") as handle:
            handle.write(json.dumps(row, ensure_ascii=False, separators=(",", ":")) + "\n")
    except OSError:
        return None
    return path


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


def _features_list(raw: Any) -> List[str]:
    if isinstance(raw, (list, tuple)):
        return [str(item) for item in raw if item]
    return [item for item in str(raw or "").split(",") if item]


def _finite_nonneg(value: Any) -> Optional[float]:
    if isinstance(value, bool) or value is None:
        return None
    try:
        number = float(value)
    except (TypeError, ValueError, OverflowError):
        return None
    return number if math.isfinite(number) and number >= 0 else None


def _nonneg_int(value: Any) -> int:
    if isinstance(value, bool) or value is None:
        return 0
    try:
        number = int(value)
    except (TypeError, ValueError, OverflowError):
        return 0
    return number if number >= 0 else 0


def turn_rows(rows: Iterable[Mapping[str, Any]]) -> Dict[str, Dict[str, Any]]:
    """turn_id -> one merged record (features, tiers, switch, served model, ask telemetry)."""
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
            entry["features"] = _features_list(row.get("features"))
            entry["required_tier"] = row.get("required_tier") or ""
            entry["granted_tier"] = row.get("granted_tier") or ""
            entry["switched_model"] = row.get("switched_model") or ""
        elif event == "brain.pi_done":
            entry["served_model"] = row.get("served_model") or ""
            entry["request_id"] = row.get("request_id") or ""
            if row.get("served_channel"):
                entry["served_channel"] = str(row["served_channel"])
            elapsed = _finite_nonneg(row.get("elapsed_ms"))
            if elapsed is not None:
                entry["elapsed_ms"] = elapsed
        elif event == "ask.done":
            if "features" in row:
                entry["features"] = _features_list(row.get("features"))
            for key in ("required_tier", "granted_tier", "switched_model",
                        "served_model", "served_channel", "served_tier",
                        "request_id", "error_type"):
                if row.get(key):
                    entry[key] = str(row[key])
            elapsed = _finite_nonneg(row.get("elapsed_ms"))
            if elapsed is not None:
                entry["elapsed_ms"] = elapsed
            if isinstance(row.get("swarm_burst"), Mapping):
                entry["swarm_burst"] = dict(row["swarm_burst"])
            if row.get("unverified_urls_count") is not None:
                entry["unverified_urls_count"] = _nonneg_int(row.get("unverified_urls_count"))
            if isinstance(row.get("out_of_range_citations"), list):
                entry["out_of_range_citations"] = [
                    _nonneg_int(item) for item in row["out_of_range_citations"]
                    if not isinstance(item, bool) and _nonneg_int(item) > 0
                ]
            if row.get("workspace_note") is not None:
                entry["workspace_note"] = bool(row.get("workspace_note"))
            if row.get("http_status") is not None:
                entry["http_status"] = _nonneg_int(row.get("http_status"))
            if row.get("tools_ran") is not None and isinstance(row.get("tools_ran"), list):
                entry["tools_ran"] = [str(name) for name in row["tools_ran"] if name]
    return turns


def served_tier(turn: Mapping[str, Any]) -> str:
    """The tier that answered, inferred from the grant and the logged switch.

    Not from a model name: a name is routing data, the grant is the decision.
    """
    if not turn.get("served_model"):
        return ""
    if turn.get("served_tier") in ("small", "large"):
        return str(turn["served_tier"])
    if not turn.get("request_id"):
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
        "turns": 0, "served_models": {}, "served_channels": {},
        "required": {}, "granted": {},
        "switched": 0, "limited": 0,
        "elapsed_ms_p50": None,
        "swarm_burst": {"runs": 0, "verified": 0, "verifier_skipped": 0,
                        "evidence_total": 0},
        "swarm_stages": {},
        "unverified_urls": {"turns": 0, "total": 0},
        "out_of_range_citations": {"turns": 0, "total": 0},
        "tools_ran": {},
        "workspace_notes": 0,
        "feedback": {"good": 0, "bad": 0, "by_bucket": {}},
    }
    latencies: List[float] = []
    stage_samples: Dict[str, List[float]] = {}
    stage_channels: Dict[str, Dict[str, int]] = {}
    for turn_id, turn in turns.items():
        if not any(turn.get(key) for key in
                   ("required_tier", "granted_tier", "switched_model",
                    "served_model", "served_channel", "swarm_burst",
                    "unverified_urls_count", "out_of_range_citations",
                    "tools_ran", "workspace_note")):
            # Older logs know the turn id but carry none of the routing facts.
            continue
        result["turns"] += 1
        if turn.get("served_model"):
            _bump(result["served_models"], str(turn["served_model"]))
        if turn.get("served_channel"):
            _bump(result["served_channels"], str(turn["served_channel"]))
        if turn.get("required_tier"):
            _bump(result["required"], str(turn["required_tier"]))
        if turn.get("granted_tier"):
            _bump(result["granted"], str(turn["granted_tier"]))
        if turn.get("switched_model"):
            result["switched"] += 1
        if (turn.get("required_tier") == "large"
                and served_tier(turn) == "small"):
            result["limited"] += 1
        elapsed = _finite_nonneg(turn.get("elapsed_ms"))
        if elapsed is not None:
            latencies.append(elapsed)
        burst = turn.get("swarm_burst")
        if isinstance(burst, Mapping):
            result["swarm_burst"]["runs"] += 1
            if burst.get("verified_by"):
                result["swarm_burst"]["verified"] += 1
            if burst.get("verifier_skipped"):
                result["swarm_burst"]["verifier_skipped"] += 1
            result["swarm_burst"]["evidence_total"] += _nonneg_int(
                burst.get("evidence_count"))
            stages = burst.get("stages")
            if isinstance(stages, list):
                for item in stages:
                    if not isinstance(item, Mapping):
                        continue
                    stage = str(item.get("stage") or "").strip()
                    if not stage:
                        continue
                    dur = _finite_nonneg(item.get("duration_ms"))
                    if dur is not None:
                        stage_samples.setdefault(stage, []).append(dur)
                    chan = str(item.get("channel") or "").strip()
                    if chan:
                        _bump(stage_channels.setdefault(stage, {}), chan)
        unverified = _nonneg_int(turn.get("unverified_urls_count"))
        if unverified > 0:
            result["unverified_urls"]["turns"] += 1
            result["unverified_urls"]["total"] += unverified
        oor = turn.get("out_of_range_citations")
        if isinstance(oor, list) and oor:
            result["out_of_range_citations"]["turns"] += 1
            result["out_of_range_citations"]["total"] += len(oor)
        tools_ran = turn.get("tools_ran")
        if isinstance(tools_ran, list):
            for name in tools_ran:
                if name:
                    _bump(result["tools_ran"], str(name))
        if turn.get("workspace_note"):
            result["workspace_notes"] += 1
        label = labels.get(turn_id)
        if label in ("good", "bad"):
            result["feedback"][label] += 1
            counts = result["feedback"]["by_bucket"].setdefault(
                bucket(turn), {"good": 0, "bad": 0})
            counts[label] += 1
    if latencies:
        result["elapsed_ms_p50"] = round(float(statistics.median(latencies)), 1)
    for stage, values in sorted(stage_samples.items()):
        result["swarm_stages"][stage] = {
            "count": len(values),
            "p50_ms": round(float(statistics.median(values)), 1),
            "channels": stage_channels.get(stage, {}),
        }
    return result
