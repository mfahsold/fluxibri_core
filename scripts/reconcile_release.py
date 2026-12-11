#!/usr/bin/env python3
"""Reconcile retired files that still match the previously deployed Git tree."""

import hashlib
import json
from pathlib import Path
import re
import subprocess
import sys


def plan(repo, previous, current):
    if not re.fullmatch(r"[0-9a-f]{4,64}", previous or ""):
        return []
    prefix = ["git", "-C", repo]
    verified = subprocess.run([*prefix, "rev-parse", "--verify", f"{previous}^{{commit}}"],
                              capture_output=True, text=True)
    if verified.returncode != 0:
        print("Previous deployment is unavailable in this Git checkout.", file=sys.stderr)
        return []
    prior = verified.stdout.strip()
    retired = subprocess.check_output(
        [*prefix, "diff", "--diff-filter=D", "--no-renames", "--name-only", "-z",
         prior, current]).split(b"\0")
    names = {path for path in retired if path}
    if not names:
        return []
    rows = subprocess.check_output([*prefix, "ls-tree", "-r", "-z", prior]).split(b"\0")
    manifest = []
    for row in rows:
        metadata, _, name = row.partition(b"\t")
        if name in names:
            mode, kind, digest = metadata.decode().split()
            if kind == "blob":
                manifest.append((name.decode("utf-8"), mode, digest))
    return manifest


def prune(root, manifest):
    root = Path(root).resolve()
    removed = kept = 0
    for name, mode, digest in manifest:
        relative = Path(name)
        if relative.is_absolute() or ".." in relative.parts or relative == Path("."):
            raise ValueError(f"invalid managed path: {name}")
        path = root / relative
        if not path.parent.is_dir() or path.parent.resolve() != path.parent:
            continue
        if mode == "120000" and path.is_symlink():
            contents = str(path.readlink()).encode("utf-8")
        elif mode.startswith("100") and not path.is_symlink() and path.is_file():
            contents = path.read_bytes()
        else:
            if path.exists() or path.is_symlink():
                kept += 1
            continue
        algorithm = "sha256" if len(digest) == 64 else "sha1"
        actual = hashlib.new(algorithm, f"blob {len(contents)}\0".encode() + contents)
        if actual.hexdigest() != digest:
            kept += 1
            continue
        path.unlink()
        removed += 1
        parent = path.parent
        while parent != root:
            try:
                parent.rmdir()
            except OSError:
                break
            parent = parent.parent
    return removed, kept


if __name__ == "__main__":
    action, *args = sys.argv[1:]
    if action == "plan":
        print(json.dumps(plan(*args)))
    elif action == "prune":
        removed, kept = prune(args[0], json.load(sys.stdin))
        print(f"Retired files removed: {removed}; locally changed paths kept: {kept}")
    else:
        raise SystemExit("expected plan or prune")
