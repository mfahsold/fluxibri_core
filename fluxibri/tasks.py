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
import time
from typing import Any, Dict, List, Optional, Sequence, Tuple

from .config import default_tasks_dir
from .receipt_work import KIND as RECEIPTS_KIND, STAGES, read_sources, source_version
from .ui_strings import t

VALID_TIERS = ("small", "large", "background")
SCHEDULER_LOCK = ".scheduler.lock"
SCHEDULER_STATE = ".scheduler.local.json"
RECEIPT_CHECKPOINT_DIR = ".receipts"
TASK_ID_RE = re.compile(r"[A-Za-z0-9][A-Za-z0-9_-]{0,79}")


class TaskActiveError(RuntimeError):
    """Raised when attempting to delete a task currently executed by the scheduler."""


def _resolve_dir(tasks_dir: Optional[Path] = None) -> Path:
    return Path(tasks_dir) if tasks_dir is not None else default_tasks_dir()


def next_task_id(tasks_dir: Optional[Path] = None) -> str:
    """Return the lowest unused 3+ digit task ID across pending, done, and results."""
    root = _resolve_dir(tasks_dir)
    used = {
        path.stem
        for folder in (root, root / "done", root / "results", root / RECEIPT_CHECKPOINT_DIR)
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
    return _create({"prompt": cleaned_prompt, "min_tier": tier}, tasks_dir)


def create_receipt_task(paths, *, tasks_dir: Optional[Path] = None) -> Path:
    sources = read_sources(paths)
    label = " · ".join(source["name"][:64] for source in sources)
    return _create({"prompt": t("receipts.title") + " · " + label, "min_tier": "background",
                    "kind": RECEIPTS_KIND, "sources": sources,
                    "version": source_version(sources), "created_at": time.time()}, tasks_dir)


def receipt_checkpoint(root: Path, task_id: str) -> Path:
    return root / RECEIPT_CHECKPOINT_DIR / (task_id + ".json")


def _create(data, tasks_dir):
    root = _resolve_dir(tasks_dir)
    root.mkdir(parents=True, exist_ok=True)
    lock = os.open(root, os.O_RDONLY | os.O_DIRECTORY)
    try:
        fcntl.flock(lock, fcntl.LOCK_EX)
        path = root / (next_task_id(root) + ".json")
        write_queue_json(path, data)
        return path
    finally:
        os.close(lock)


def delete_task(task_id: str, *, tasks_dir: Optional[Path] = None) -> Dict[str, Any]:
    """Safely and idempotently remove a queued or finished task record.

    Rejects missing/malformed IDs, path traversal, symlinks, and tasks currently
    being executed by the ambient scheduler. Never creates ``tasks_dir`` and never
    returns host filesystem paths.
    """
    if not isinstance(task_id, str):
        raise ValueError("invalid task ID")
    cleaned = task_id.strip()
    if not cleaned or not TASK_ID_RE.fullmatch(cleaned):
        raise ValueError("invalid task ID")
    if cleaned.startswith("m3-"):
        raise ValueError("use task.cancel for 3D tasks")
    root = _resolve_dir(tasks_dir)
    if not root.is_dir():
        return {"ok": True, "deleted": False, "id": cleaned, "removed": []}
    lock = os.open(root, os.O_RDONLY | os.O_DIRECTORY)
    try:
        fcntl.flock(lock, fcntl.LOCK_EX)
        status = scheduler_status(root)
        if status.get("state") == "running" and status.get("task_id") == cleaned:
            raise TaskActiveError(f"Task {cleaned} is currently running.")
        resolved_root = root.resolve()
        locations = (
            ("pending", root, root / (cleaned + ".json")),
            ("done", root / "done", root / "done" / (cleaned + ".json")),
            ("results", root / "results", root / "results" / (cleaned + ".json")),
            ("receipt_checkpoint", root / RECEIPT_CHECKPOINT_DIR,
             root / RECEIPT_CHECKPOINT_DIR / (cleaned + ".json")),
        )
        # Validate every candidate before unlinking anything (fail-closed).
        targets: List[Tuple[str, Path]] = []
        for label, folder, candidate in locations:
            if not os.path.lexists(candidate):
                continue
            if candidate.is_symlink() or not candidate.is_file():
                raise ValueError("invalid task path")
            expected_parent = folder.resolve()
            if expected_parent != resolved_root and resolved_root not in expected_parent.parents:
                raise ValueError("invalid task path")
            if candidate.resolve().parent != expected_parent:
                raise ValueError("invalid task path")
            targets.append((label, candidate))
        removed: List[str] = []
        for label, candidate in targets:
            try:
                candidate.unlink()
                removed.append(label)
            except FileNotFoundError:
                pass
        return {"ok": True, "deleted": bool(removed), "id": cleaned, "removed": removed}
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
    return {key: state[key] for key in ("state", "task_id", "retry_at", "scope") if key in state}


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


def _queue_entries(tasks_dir):
    pending, results = list_tasks(tasks_dir)
    finished_ids = {row["id"] for row in results}
    return [row for row in pending if row["id"] not in finished_ids], results


def task_queue_summary(tasks_dir: Optional[Path] = None) -> dict:
    """Expose queue counts and scheduler state without prompts, paths or answers."""
    pending, results = _queue_entries(tasks_dir)
    state = scheduler_status(tasks_dir)
    return {"pending": len(pending), "finished": len(results),
            "scheduler": {key: state[key] for key in ("state", "retry_at", "scope") if key in state}}


def task_snapshot(tasks_dir: Optional[Path] = None, task_id: str = "", *, model3d_enabled=False) -> dict:
    """Return client-facing queue records without paths or scheduler internals."""
    from .model3d import ID as MODEL3D_ID, Model3DTasks
    designs = Model3DTasks(_resolve_dir(tasks_dir))
    if MODEL3D_ID.fullmatch(task_id):
        return designs.public(designs.read(task_id))
    pending, results = _queue_entries(tasks_dir)
    scheduler = scheduler_status(tasks_dir)
    from .presentation import scheduler_summary
    scheduler["message"] = scheduler_summary(scheduler)

    def public(row, state):
        item = {"id": row["id"], "prompt": row["prompt"], "tier": row["tier"], "state": state}
        raw = row["raw"]
        if raw.get("kind") == RECEIPTS_KIND:
            if state == "pending":
                accepted = 0
                try:
                    work = json.loads(receipt_checkpoint(_resolve_dir(tasks_dir), row["id"]).read_text(
                        encoding="utf-8"))
                    if work.get("version") == raw.get("version"):
                        accepted = sum(stage.get("state") == "accepted" for stage in work["stages"])
                except (OSError, ValueError, TypeError, KeyError, AttributeError):
                    pass
                item["detail"] = t("receipts.progress", accepted=min(accepted, STAGES), total=STAGES)
                item["progress"] = {"accepted": min(accepted, STAGES), "total": STAGES}
            elif raw.get("outcome") == "needs_review":
                item["state"] = "needs_review"
                item["detail"] = t("receipts.needs_review")
            item["kind"] = RECEIPTS_KIND
        return item

    if not task_id:
        snapshot = {"pending": [public(row, "pending") for row in pending],
                    "finished": [public(row, "finished") for row in results], "scheduler": scheduler}
        rows = designs.entries()
        if rows or model3d_enabled:
            snapshot["model3d"] = [designs.public(row) for row in reversed(rows)]
        return snapshot
    finished = find_result(task_id, results)
    if finished:
        result = {**public(finished, "finished"), "answer": finished["answer"],
                  "model": finished["model"], "seconds": finished["seconds"], "scheduler": scheduler}
        if finished["raw"].get("kind") == RECEIPTS_KIND and "comparison" in finished["raw"]:
            result["comparison"] = finished["raw"]["comparison"]
        return result
    waiting = find_result(task_id, pending)
    if waiting:
        return {**public(waiting, "pending"), "scheduler": scheduler}
    raise KeyError("unknown task %s" % task_id)
