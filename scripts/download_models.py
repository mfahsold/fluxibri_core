"""Download local copies of required models via Hugging Face Hub."""

from __future__ import annotations

import argparse
from pathlib import Path

from huggingface_hub import snapshot_download
import logging


def _download(repo_id: str, dest: Path) -> None:
    """Download ``repo_id`` into ``dest`` and report progress."""
    logging.info("Fetching %s to %s", repo_id, dest)
    dest.mkdir(parents=True, exist_ok=True)
    snapshot_download(repo_id, local_dir=str(dest), local_dir_use_symlinks=False)
    logging.info("Done: %s", dest)


def main() -> None:
    parser = argparse.ArgumentParser(description="Fetch models from Hugging Face")
    parser.add_argument(
        "repo",
        help=(
            "Model repository name, e.g. mistralai/"
            "Mistral-7B-Instruct-v0.2"
        ),
    )
    parser.add_argument("dest", help="Target directory for the model files")
    args = parser.parse_args()
    logging.basicConfig(level=logging.INFO, format="%(message)s")
    _download(args.repo, Path(args.dest))


if __name__ == "__main__":
    main()
