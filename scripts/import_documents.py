#!/usr/bin/env python
"""Copy *.txt files from a source directory into ``CTX_DOC_DIR``."""
import os
import shutil
import sys
from pathlib import Path

BASE_DIR = Path(__file__).resolve().parents[1]
# Target directory matches the Go context builder's ``CTX_DOC_DIR`` variable
TARGET_DIR = Path(os.environ.get("CTX_DOC_DIR", BASE_DIR / "context_builder" / "documents"))


def cli() -> None:
    """Copy ``*.txt`` files from the given directory into the document store."""
    if len(sys.argv) != 2:
        print("Usage: import_documents.py <src_dir>", file=sys.stderr)
        sys.exit(1)
    src = Path(sys.argv[1])
    if not src.is_dir():
        print(f"Source directory '{src}' not found.", file=sys.stderr)
        sys.exit(1)

    TARGET_DIR.mkdir(parents=True, exist_ok=True)
    for path in src.glob("*.txt"):
        dest = TARGET_DIR / path.name
        shutil.copy2(path, dest)
        print(f"Copied {path.name} -> {dest}")
    print("Documents copied to", TARGET_DIR)


if __name__ == "__main__":
    cli()
