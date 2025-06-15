#!/usr/bin/env python
"""Download local copies of required models via Hugging Face Hub."""

from __future__ import annotations

import argparse
from pathlib import Path

try:
    from huggingface_hub import login, snapshot_download
except ModuleNotFoundError as exc:  # pragma: no cover - helpful error
    raise SystemExit(
        "Missing dependency: huggingface-hub. Install with 'pip install huggingface-hub' "
        "or 'poetry install --extras big-model'."
    ) from exc

from urllib.parse import urlparse

import logging
import os


def _download(repo_id: str, dest: Path) -> None:
    """Download ``repo_id`` into ``dest`` and report progress."""
    logging.info("Fetching %s to %s", repo_id, dest)
    token = os.environ.get("HF_TOKEN") or os.environ.get("HUGGINGFACE_TOKEN")
    try:
        # "login" reads an existing token from disk if available and
        # falls back to an interactive prompt when ``token`` is ``None``.
        login(token=token, add_to_git_credential=False)
    except Exception as exc:  # pragma: no cover - best effort
        logging.warning("HF login failed: %s", exc)
    try:
        dest.mkdir(parents=True, exist_ok=True)
    except OSError as exc:  # pragma: no cover - missing permission or invalid path
        logging.error("Cannot create %s: %s", dest, exc)
        logging.error("Ensure the target directory is writable")
        return
    snapshot_download(repo_id, local_dir=str(dest))
    logging.info("Done: %s", dest)


def _normalize_repo(repo: str) -> str:
    """Return a repo ID even if ``repo`` is a full URL."""
    if repo.startswith(("http://", "https://")):
        return urlparse(repo).path.strip("/")
    return repo


def main() -> None:
    parser = argparse.ArgumentParser(description="Fetch models from Hugging Face")
    parser.add_argument(
        "repo", help="Model repository name, e.g. mistralai/Mistral-7B-Instruct-v0.2"
    )
    parser.add_argument(
        "dest",
        nargs="?",
        help="Target directory for the model files. Defaults to models/<repo>",
    )
    args = parser.parse_args()
    logging.basicConfig(level=logging.INFO, format="%(message)s")

    repo_id = _normalize_repo(args.repo)
    dest = Path(args.dest) if args.dest else Path("models") / Path(repo_id).name
    _download(repo_id, dest)


if __name__ == "__main__":
    main()
