#!/usr/bin/env python
"""Generate docs_index.json for LLM ingestion."""
import json
from pathlib import Path

BASE_DIR = Path(__file__).resolve().parents[1]
DOCS_DIR = BASE_DIR / "docs"


def collect_docs() -> list[dict[str, str]]:
    """Return a list with doc path and title."""
    index = []
    for path in DOCS_DIR.rglob("*.md"):
        rel = path.relative_to(BASE_DIR)
        with path.open("r", encoding="utf-8") as f:
            first = f.readline().strip()
        title = first.lstrip("# ").strip() or path.stem
        index.append({"path": str(rel), "title": title})
    return index


def main() -> None:
    """Write docs_index.json in repo root."""
    out_path = BASE_DIR / "docs_index.json"
    out_path.write_text(json.dumps(collect_docs(), indent=2), encoding="utf-8")
    print("Wrote", out_path)


if __name__ == "__main__":
    main()
