#!/usr/bin/env python
"""Compute SHA256 hashes of local model files."""

from __future__ import annotations

import hashlib
import logging
import os
from pathlib import Path

ALIAS = {
    "SMALL_MODEL_PATH": "PHI3_PATH",
    "BIG_MODEL_PATH": "MISTRAL_PATH",
}

try:
    from dotenv import load_dotenv
except ModuleNotFoundError:  # pragma: no cover - optional dependency
    load_dotenv = None


def _hash_file(path: Path) -> str:
    """Return the SHA256 hex digest of ``path``."""
    h = hashlib.sha256()
    with path.open("rb") as fh:
        for chunk in iter(lambda: fh.read(8192), b""):
            h.update(chunk)
    return h.hexdigest()


def _check_model(var: str) -> None:
    path = os.environ.get(var) or os.environ.get(ALIAS.get(var, ""))
    if not path:
        logging.warning("%s not configured", var)
        return

    file = Path(path)
    if not file.exists():
        logging.warning("Model file missing: %s", file)
        return

    if file.is_dir():
        logging.warning("%s points to a directory: %s", var, file)
        return

    digest = _hash_file(file)
    print(f"{var} {file}: {digest}")


def main() -> None:
    if load_dotenv:
        load_dotenv(".env", override=False)
    else:
        logging.info("python-dotenv not installed; expecting environment variables to be set")

    logging.basicConfig(level=logging.INFO, format="%(message)s")

    for var in ["SMALL_MODEL_PATH", "BIG_MODEL_PATH"]:
        _check_model(var)


if __name__ == "__main__":  # pragma: no cover - script mode
    main()
