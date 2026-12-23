#!/usr/bin/env python3
"""Build a local Unsloth SFT dataset from Fluxibri's durable sessions.

This is the central, opt-in export point for household fine-tuning data on the
workstation. Remote workers are stateless and send their results back into the
Mac's Sessiond, so every conversation and explicit feedback label already
lives in one local state directory. Nothing here contacts a worker, a cloud
service or Unsloth Hub; it reads local JSON records and writes local JSONL.

Privacy and safety boundaries:
- prompts and answers are written only into train.jsonl/eval.jsonl under the
  local training directory, never into logs or the manifest;
- bad-labelled, failed, empty and memory-only turns are excluded by default;
- the manifest contains counts and file hashes only;
- outputs live outside Git with directory mode 0700 and file mode 0600.
"""

from __future__ import annotations

import argparse
import hashlib
import json
import os
from pathlib import Path
import sys
import time
from typing import Any, Dict, List, Mapping, Optional, Sequence, Tuple

REPO = Path(__file__).resolve().parents[1]
if str(REPO) not in sys.path:
    sys.path.insert(0, str(REPO))

from fluxibri.config import default_state_dir  # noqa: E402

SCHEMA = 1
DEFAULT_TRAINING_ROOT = Path.home() / ".fluxibri" / "training"


class DatasetError(ValueError):
    """An operator-visible dataset export problem."""


def _load_feedback(path: Path) -> Dict[Tuple[str, str], str]:
    labels: Dict[Tuple[str, str], str] = {}
    if not path.is_file():
        return labels
    try:
        lines = path.read_text(encoding="utf-8").splitlines()
    except OSError as error:
        raise DatasetError("could not read feedback labels: %s" % path) from error
    for line in lines:
        line = line.strip()
        if not line:
            continue
        try:
            row = json.loads(line)
        except ValueError:
            continue
        if not isinstance(row, Mapping):
            continue
        turn_id = row.get("turn_id")
        label = row.get("label")
        if not isinstance(turn_id, str) or not turn_id or label not in ("good", "bad"):
            continue
        session_id = row.get("session_id")
        key = (session_id if isinstance(session_id, str) else "", turn_id)
        labels[key] = label
    return labels


def _label_for(feedback: Mapping[Tuple[str, str], str], session_id: str,
               turn_id: str) -> Optional[str]:
    return feedback.get((session_id, turn_id), feedback.get(("", turn_id)))


def _iter_sessions(state_dir: Path):
    directory = Path(state_dir) / "sessions"
    if not directory.is_dir():
        return
    for path in sorted(directory.glob("s_*.json")):
        try:
            record = json.loads(path.read_text(encoding="utf-8"))
        except (OSError, ValueError):
            continue
        if not isinstance(record, Mapping):
            continue
        conversation = record.get("conversation")
        if not isinstance(conversation, Mapping):
            conversation = record
        session_id = str(conversation.get("id") or path.stem)
        kind = str(conversation.get("kind") or "unknown")
        turns = conversation.get("turns")
        if isinstance(turns, list):
            yield session_id, kind, turns


def build_examples(state_dir: Path, *, labels: str = "good",
                   include_memory_only: bool = False,
                   context_turns: int = 0,
                   max_examples: int = 0) -> Tuple[List[Dict[str, Any]], Dict[str, Any]]:
    """Return (examples, content-free stats) from local session records."""
    if labels not in ("good", "all"):
        raise DatasetError("labels must be 'good' or 'all'")
    if context_turns < 0:
        raise DatasetError("context-turns must be non-negative")
    if max_examples < 0:
        raise DatasetError("max-examples must be non-negative")
    state_dir = Path(state_dir)
    feedback = _load_feedback(state_dir / "feedback.jsonl")
    examples: List[Dict[str, Any]] = []
    seen = set()
    stats: Dict[str, Any] = {
        "sessions_scanned": 0,
        "turns_seen": 0,
        "exported": 0,
        "labels": {"good": 0, "bad": 0, "unlabeled": 0},
        "kinds": {},
        "skipped": {
            "failure": 0,
            "empty": 0,
            "memory_only": 0,
            "bad_label": 0,
            "label_filter": 0,
            "duplicate": 0,
        },
    }
    for session_id, kind, turns in _iter_sessions(state_dir):
        stats["sessions_scanned"] += 1
        history: List[Tuple[str, str]] = []
        for turn in turns:
            if not isinstance(turn, Mapping):
                continue
            stats["turns_seen"] += 1
            turn_id = str(turn.get("turn_id") or "")
            user = turn.get("user") if isinstance(turn.get("user"), str) else ""
            assistant = (turn.get("assistant")
                         if isinstance(turn.get("assistant"), str) else "")
            label = _label_for(feedback, session_id, turn_id)
            stats["labels"][label or "unlabeled"] += 1
            failure = turn.get("failure")
            memory_only = turn.get("memory_only") is True
            if failure:
                stats["skipped"]["failure"] += 1
                history = []
                continue
            if memory_only and not include_memory_only:
                stats["skipped"]["memory_only"] += 1
                continue
            if not turn_id or not user.strip() or not assistant.strip():
                stats["skipped"]["empty"] += 1
                history = []
                continue
            if label == "bad":
                stats["skipped"]["bad_label"] += 1
                history = []
                continue
            if labels == "good" and label != "good":
                stats["skipped"]["label_filter"] += 1
                history.append((user, assistant))
                continue
            messages: List[Dict[str, str]] = []
            for previous_user, previous_assistant in history[-context_turns:] if context_turns else []:
                messages.append({"role": "user", "content": previous_user})
                messages.append({"role": "assistant", "content": previous_assistant})
            messages.extend([
                {"role": "user", "content": user},
                {"role": "assistant", "content": assistant},
            ])
            digest = hashlib.sha256(json.dumps(
                messages, ensure_ascii=False, sort_keys=True, separators=(",", ":")
            ).encode("utf-8")).hexdigest()
            if digest in seen:
                stats["skipped"]["duplicate"] += 1
                history.append((user, assistant))
                continue
            seen.add(digest)
            examples.append({
                "_session_id": session_id,
                "_turn_id": turn_id,
                "_kind": kind,
                "messages": messages,
            })
            history.append((user, assistant))
            if max_examples and len(examples) >= max_examples:
                break
        if max_examples and len(examples) >= max_examples:
            break

    counts: Dict[str, int] = {}
    for example in examples:
        kind = example["_kind"]
        counts[kind] = counts.get(kind, 0) + 1
    stats["kinds"] = counts
    stats["exported"] = len(examples)
    return examples, stats


def split_examples(examples: Sequence[Mapping[str, Any]],
                   eval_ratio: float) -> Tuple[List[Dict[str, Any]], List[Dict[str, Any]]]:
    if not 0.0 <= eval_ratio < 1.0:
        raise DatasetError("eval-ratio must be in [0, 1)")
    train: List[Dict[str, Any]] = []
    evaluation: List[Dict[str, Any]] = []
    for example in examples:
        key = "%s:%s" % (example.get("_session_id", ""), example.get("_turn_id", ""))
        bucket = int(hashlib.sha256(key.encode("utf-8")).hexdigest()[:8], 16) / 4294967296.0
        (evaluation if bucket < eval_ratio else train).append(dict(example))
    if not train and evaluation:
        train.append(evaluation.pop(0))
    return train, evaluation


def _public_example(example: Mapping[str, Any]) -> Dict[str, Any]:
    return {"messages": list(example["messages"])}


def _file_summary(path: Path) -> Dict[str, Any]:
    digest = hashlib.sha256()
    size = 0
    with path.open("rb") as handle:
        while True:
            chunk = handle.read(1024 * 1024)
            if not chunk:
                break
            size += len(chunk)
            digest.update(chunk)
    return {"bytes": size, "sha256": digest.hexdigest()}


def _write_jsonl(path: Path, examples: Sequence[Mapping[str, Any]]):
    temporary = path.with_name("." + path.name + ".tmp")
    descriptor = os.open(temporary, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
    try:
        with os.fdopen(descriptor, "w", encoding="utf-8") as handle:
            for example in examples:
                handle.write(json.dumps(
                    _public_example(example), ensure_ascii=False, separators=(",", ":")
                ) + "\n")
        os.chmod(temporary, 0o600)
        os.replace(temporary, path)
    except Exception:
        try:
            temporary.unlink(missing_ok=True)
        except OSError:
            pass
        raise


def _ensure_outside_repository(output: Path):
    resolved = output.resolve()
    if resolved == REPO or REPO in resolved.parents:
        raise DatasetError("dataset output must stay outside the Git repository")


def export_dataset(state_dir: Path, output: Path, *, labels: str = "good",
                   include_memory_only: bool = False, context_turns: int = 0,
                   max_examples: int = 0, eval_ratio: float = 0.1,
                   overwrite: bool = False, dry_run: bool = False) -> Dict[str, Any]:
    output = Path(output).expanduser()
    if not output.is_absolute():
        output = (Path.cwd() / output).resolve()
    _ensure_outside_repository(output)
    examples, stats = build_examples(
        state_dir, labels=labels, include_memory_only=include_memory_only,
        context_turns=context_turns, max_examples=max_examples,
    )
    if not examples:
        raise DatasetError("no eligible turns found; add explicit 'fluxibri feedback gut' "
                           "labels or pass --labels all")
    train, evaluation = split_examples(examples, eval_ratio)
    manifest: Dict[str, Any] = {
        "schema": SCHEMA,
        "kind": "fluxibri-unsloth-dataset",
        "created_at": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
        "labels": labels,
        "context_turns": context_turns,
        "include_memory_only": bool(include_memory_only),
        "eval_ratio": eval_ratio,
        "stats": stats,
        "examples": {"train": len(train), "eval": len(evaluation)},
        "dry_run": bool(dry_run),
        "files": [],
    }
    if dry_run:
        return manifest
    if output.exists() and not output.is_dir():
        raise DatasetError("output path exists and is not a directory: %s" % output)
    if output.exists() and any(output.iterdir()) and not overwrite:
        raise DatasetError("output directory already exists and is not empty: %s" % output)
    output.mkdir(parents=True, exist_ok=True, mode=0o700)
    try:
        output.chmod(0o700)
    except OSError:
        pass
    train_path = output / "train.jsonl"
    eval_path = output / "eval.jsonl"
    _write_jsonl(train_path, train)
    if evaluation:
        _write_jsonl(eval_path, evaluation)
    else:
        eval_path.unlink(missing_ok=True)
    for name, path in (("train.jsonl", train_path), ("eval.jsonl", eval_path)):
        if path.is_file():
            manifest["files"].append({"name": name, **_file_summary(path)})
    manifest_path = output / "manifest.json"
    descriptor = os.open(manifest_path, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
    with os.fdopen(descriptor, "w", encoding="utf-8") as handle:
        json.dump(manifest, handle, ensure_ascii=False, indent=2, sort_keys=True)
        handle.write("\n")
    os.chmod(manifest_path, 0o600)
    manifest["output"] = str(output)
    return manifest


def parse_args(argv: Optional[Sequence[str]] = None):
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--state-dir", default=None,
                        help="local Fluxibri state directory (default ~/.fluxibri/state)")
    parser.add_argument("--output", default=None,
                        help="dataset directory outside Git (default ~/.fluxibri/training/dataset-*)")
    parser.add_argument("--labels", choices=("good", "all"), default="good",
                        help="good: only explicit 'fluxibri feedback gut' turns; "
                             "all: all successful clean turns except explicitly bad ones")
    parser.add_argument("--include-memory-only", action="store_true")
    parser.add_argument("--context-turns", type=int, default=0,
                        help="include up to N preceding clean turns as conversation context")
    parser.add_argument("--max-examples", type=int, default=0,
                        help="stop after N exported examples (0 = all)")
    parser.add_argument("--eval-ratio", type=float, default=0.1,
                        help="deterministic validation split ratio in [0, 1)")
    parser.add_argument("--overwrite", action="store_true")
    parser.add_argument("--dry-run", action="store_true")
    args = parser.parse_args(argv)
    if args.context_turns < 0:
        parser.error("--context-turns must be non-negative")
    if args.max_examples < 0:
        parser.error("--max-examples must be non-negative")
    if not 0.0 <= args.eval_ratio < 1.0:
        parser.error("--eval-ratio must be in [0, 1)")
    return args


def main(argv: Optional[Sequence[str]] = None):
    args = parse_args(argv)
    state_dir = (Path(args.state_dir).expanduser() if args.state_dir
                 else default_state_dir())
    if args.output:
        output = Path(args.output).expanduser()
    else:
        stamp = time.strftime("%Y%m%d-%H%M%S", time.gmtime())
        output = DEFAULT_TRAINING_ROOT / ("dataset-" + stamp)
    try:
        manifest = export_dataset(
            state_dir, output, labels=args.labels,
            include_memory_only=args.include_memory_only,
            context_turns=args.context_turns, max_examples=args.max_examples,
            eval_ratio=args.eval_ratio, overwrite=args.overwrite,
            dry_run=args.dry_run,
        )
    except DatasetError as error:
        print("unsloth_dataset: %s" % error, file=sys.stderr)
        return 2
    print(json.dumps(manifest, ensure_ascii=False, indent=2, sort_keys=True))
    return 0


if __name__ == "__main__":
    sys.exit(main())
