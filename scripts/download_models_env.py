#!/usr/bin/env python
"""Download models referenced in .env via Hugging Face.

The script looks at `SMALL_MODEL_REPO` / `BIG_MODEL_REPO` and stores the
files under the locations defined by `PHI3_PATH` / `MISTRAL_PATH` or the
respective `*_MODEL_PATH` variables. If none of those are set, the models are
placed inside `MODEL_CACHE` (defaults to `models/`). Re-run the script to
update to newer revisions; `snapshot_download()` skips unchanged files.
"""

from __future__ import annotations

import logging
import os
from pathlib import Path

ALIAS = {
    "SMALL_MODEL_PATH": "PHI3_PATH",
    "BIG_MODEL_PATH": "MISTRAL_PATH",
}

try:
    from dotenv import load_dotenv
except ModuleNotFoundError:
    load_dotenv = None

try:
    from huggingface_hub import login, snapshot_download
except ModuleNotFoundError as exc:  # pragma: no cover - helpful error
    raise SystemExit(
        "Missing dependency: huggingface-hub. Install with 'pip install huggingface-hub' "
        "or 'poetry install --extras big-model'."
    ) from exc


logging.basicConfig(level=logging.INFO, format="%(message)s")


def _download(repo: str, dest: Path) -> None:
    """Download ``repo`` into the folder ``dest``."""
    logging.info("Fetching %s to %s", repo, dest)
    token = os.environ.get("HF_TOKEN") or os.environ.get("HUGGINGFACE_TOKEN")
    try:
        login(token=token, add_to_git_credential=False)
    except Exception as exc:  # pragma: no cover - best effort
        logging.warning("HF login failed: %s", exc)
    try:
        dest.mkdir(parents=True, exist_ok=True)
    except PermissionError as exc:  # pragma: no cover - runtime issue
        logging.error("Cannot write to %s: %s", dest, exc)
        return
    snapshot_download(repo, local_dir=str(dest))
    logging.info("Done: %s", dest)
    try:
        guess = next(dest.glob("*.gguf"))
        logging.info("Hint: set *_MODEL_PATH to %s", guess)
    except StopIteration:
        pass


def _target_path(path_var: str, repo: str) -> Path:
    """Return a directory under which ``repo`` should be stored."""

    path = os.environ.get(path_var) or os.environ.get(ALIAS.get(path_var, ""))
    if path:
        p = Path(path)
        return p.parent if p.suffix else p
    cache = os.environ.get("MODEL_CACHE", "models")
    return Path(cache) / Path(repo).name
          # Environment variables may point directly to a .gguf file. In that case
        # place the downloaded repo next to it so the user can update the path
        # afterwards.
        return p.parent if p.suffix else p
    cache = os.environ.get("MODEL_CACHE", "models")
    return Path(cache) / Path(repo).name


def main() -> None:
    if load_dotenv:
        load_dotenv(".env", override=False)
    else:
        logging.info("python-dotenv not installed; expecting environment variables to be set")

    if hasattr(os, "geteuid") and os.geteuid() == 0:  # pragma: no cover - runtime check
        logging.warning("Running as root is discouraged; avoid sudo.")

    models: list[tuple[str, Path]] = []

    repo = os.environ.get("SMALL_MODEL_REPO")
    if repo:
        models.append((repo, _target_path("SMALL_MODEL_PATH", repo)))
    repo = os.environ.get("BIG_MODEL_REPO")
    if repo:
        models.append((repo, _target_path("BIG_MODEL_PATH", repo)))

    if not models:
        logging.error("No model variables found. Set SMALL_MODEL_REPO or BIG_MODEL_REPO")
        if Path(".env").exists():
            logging.error("Did you forget to 'set -a; source .env; set +a'?")
        return

    for repo, dest in models:
        _download(repo, dest)


if __name__ == "__main__":  # pragma: no cover - script mode
    main()
    if not models:
        logging.error("No model variables found. Set SMALL_MODEL_REPO or BIG_MODEL_REPO")
        if Path(".env").exists():
            logging.error("Did you forget to 'set -a; source .env; set +a'?")
        return

    for repo, dest in models:
        _download(repo, dest)


if __name__ == "__main__":  # pragma: no cover - script mode
    main()
