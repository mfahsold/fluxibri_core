"""Central task queue storage for Fluxibri (``tasks/``, ``done/``, ``results/``).

One shared implementation used by the CLI, the terminal menu and the
ambient scheduler (``harness/scheduler.py``), so
slot numbering, file parsing, and result lookups never drift apart.
"""

from __future__ import annotations

import fcntl
import json
import os
from pathlib import Path
import re
import tempfile
from typing import Any, Dict, List, Optional, Sequence, Tuple

from .config import default_tasks_dir

VALID_TIERS = ("small", "large", "background")
SCHEDULER_LOCK = ".scheduler.lock"
SCHEDULER_STATE = ".scheduler.local.json"


def _resolve_dir(tasks_dir: Optional[Path] = None) -> Path:
    return Path(tasks_dir) if tasks_dir is not None else default_tasks_dir()


def next_task_id(tasks_dir: Optional[Path] = None) -> str:
    """Return the lowest unused 3+ digit task ID across pending, done, and results."""
    root = _resolve_dir(tasks_dir)
    used = {
        path.stem
        for folder in (root, root / "done", root / "results")
        if folder.is_dir()
        for path in folder.glob("*.json")
    }
    for number in range(1, 10000):
        candidate = "%03d" % number
        if candidate not in used:
            return candidate
    raise ValueError("the task queue has no unused task ID")


def create_task(prompt: str, *,
                tasks_dir: Optional[Path] = None,
                tier: str = "small") -> Path:
    """Write a new numbered task file without reusing any existing slot ID."""
    cleaned_prompt = str(prompt or "").strip()
    if not cleaned_prompt:
        raise ValueError("task prompt must not be empty")
    if tier not in VALID_TIERS:
        raise ValueError(f"invalid task tier {tier!r}; expected one of {VALID_TIERS}")
    root = _resolve_dir(tasks_dir)
    root.mkdir(parents=True, exist_ok=True)
    lock = os.open(root, os.O_RDONLY | os.O_DIRECTORY)
    try:
        fcntl.flock(lock, fcntl.LOCK_EX)
        path = root / (next_task_id(root) + ".json")
        write_queue_json(path, {"prompt": cleaned_prompt, "min_tier": tier})
        return path
    finally:
        os.close(lock)


def write_queue_json(path: Path, data: Dict[str, Any]) -> None:
    """Publish a complete file before the scheduler or a client can see it."""
    path.parent.mkdir(parents=True, exist_ok=True)
    fd, temp = tempfile.mkstemp(prefix=".task-", dir=path.parent)
    try:
        with os.fdopen(fd, "w", encoding="utf-8") as handle:
            json.dump(data, handle, ensure_ascii=False)
            handle.write("\n")
            handle.flush()
            os.fsync(handle.fileno())
        os.replace(temp, path)
    finally:
        Path(temp).unlink(missing_ok=True)


def scheduler_status(tasks_dir: Optional[Path] = None) -> Dict[str, Any]:
    """Read the status for the process currently holding this queue's lease."""
    root = _resolve_dir(tasks_dir)
    try:
        with (root / SCHEDULER_LOCK).open(encoding="utf-8") as lock:
            try:
                fcntl.flock(lock, fcntl.LOCK_SH | fcntl.LOCK_NB)
            except BlockingIOError:
                owner = lock.read().strip()
            else:
                return {"state": "stopped"}
    except FileNotFoundError:
        return {"state": "stopped"}
    except (OSError, ValueError):
        return {"state": "unknown"}
    try:
        state = json.loads((root / SCHEDULER_STATE).read_text(encoding="utf-8"))
    except (OSError, ValueError):
        return {"state": "checking"}
    if (not isinstance(state, dict) or state.get("owner") != owner
            or not isinstance(state.get("state"), str)):
        return {"state": "checking"}
    return {key: state[key] for key in ("state", "task_id", "retry_at") if key in state}


def list_pending(tasks_dir: Optional[Path] = None) -> List[Dict[str, Any]]:
    """Return pending task records sorted oldest-first by filename."""
    root = _resolve_dir(tasks_dir)
    pending: List[Dict[str, Any]] = []
    if not root.is_dir():
        return pending
    for path in sorted(root.glob("*.json")):
        try:
            obj = json.loads(path.read_text(encoding="utf-8"))
        except (OSError, ValueError):
            continue
        if not isinstance(obj, dict) or not obj.get("prompt"):
            continue
        pending.append({
            "id": path.stem,
            "file": path.name,
            "path": path,
            "prompt": str(obj.get("prompt", "")).strip(),
            "tier": str(obj.get("min_tier", "small")),
            "raw": obj,
        })
    return pending


def list_results(tasks_dir: Optional[Path] = None) -> List[Dict[str, Any]]:
    """Return finished task results sorted newest-first, enriching prompts from ``done/``."""
    root = _resolve_dir(tasks_dir)
    results_dir = root / "results"
    results: List[Dict[str, Any]] = []
    if not results_dir.is_dir():
        return results
    for path in sorted(results_dir.glob("*.json"), reverse=True):
        try:
            obj = json.loads(path.read_text(encoding="utf-8"))
        except (OSError, ValueError):
            continue
        if not isinstance(obj, dict):
            continue
        prompt = str(obj.get("prompt", "")).strip()
        if not prompt:
            done_file = root / "done" / path.name
            if done_file.is_file():
                try:
                    done_obj = json.loads(done_file.read_text(encoding="utf-8"))
                    if isinstance(done_obj, dict):
                        prompt = str(done_obj.get("prompt", "")).strip()
                except (OSError, ValueError):
                    pass
        results.append({
            "id": path.stem,
            "file": path.name,
            "path": path,
            "prompt": prompt,
            "answer": str(obj.get("answer", "")).strip(),
            "tier": str(obj.get("tier", "")),
            "model": str(obj.get("model", "")),
            "seconds": obj.get("seconds"),
            "raw": obj,
        })
    return results


def list_tasks(tasks_dir: Optional[Path] = None) -> Tuple[List[Dict[str, Any]], List[Dict[str, Any]]]:
    """Return ``(pending, results)`` for UI surfaces."""
    root = _resolve_dir(tasks_dir)
    return list_pending(root), list_results(root)


def find_result(query: str, results: Sequence[Dict[str, Any]]) -> Optional[Dict[str, Any]]:
    """Find a result entry by ID (accepts ``1``, ``001``, or ``001.json``)."""
    cleaned = re.sub(r"\.json$", "", str(query or "").strip())
    if not cleaned:
        return None
    padded = ("%03d" % int(cleaned)) if cleaned.isdigit() else None
    for item in results:
        item_id = str(item.get("id", ""))
        if item_id == cleaned or (padded is not None and item_id == padded):
            return item
    return None


def task_snapshot(tasks_dir: Optional[Path] = None, task_id: str = "") -> dict:
    """Return client-facing queue records without paths or scheduler internals."""
    pending, results = list_tasks(tasks_dir)
    finished_ids = {row["id"] for row in results}
    pending = [row for row in pending if row["id"] not in finished_ids]

    scheduler = scheduler_status(tasks_dir)
    from .presentation import scheduler_summary
    scheduler["message"] = scheduler_summary(scheduler)

    def public(row, state):
        return {"id": row["id"], "prompt": row["prompt"], "tier": row["tier"], "state": state}

    if not task_id:
        return {"pending": [public(row, "pending") for row in pending],
                "finished": [public(row, "finished") for row in results], "scheduler": scheduler}
    finished = find_result(task_id, results)
    if finished:
        return {**public(finished, "finished"), "answer": finished["answer"],
                "model": finished["model"], "seconds": finished["seconds"], "scheduler": scheduler}
    waiting = find_result(task_id, pending)
    if waiting:
        return {**public(waiting, "pending"), "scheduler": scheduler}
    raise KeyError("unknown task %s" % task_id)
