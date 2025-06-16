#!/usr/bin/env python
"""Generate docs_index.json for LLM ingestion."""
import json
from pathlib import Path
import yaml

BASE_DIR = Path(__file__).resolve().parents[1]
DOCS_DIR = BASE_DIR / "docs"


def collect_docs() -> list[dict[str, str]]:
    """Return a list with doc path, title, summary and updated date."""
    index = []
    for path in sorted(DOCS_DIR.rglob("*.md")):
        rel = path.relative_to(BASE_DIR)
        metadata: dict[str, str] = {}
        with path.open("r", encoding="utf-8") as f:
            first = f.readline()
            if first.strip() == "---":
                yaml_lines = []
                for line in f:
                    if line.strip() == "---":
                        break
                    yaml_lines.append(line)
                try:
                    metadata = yaml.safe_load("".join(yaml_lines)) or {}
                    metadata = {k: str(v) for k, v in metadata.items()}
                except yaml.YAMLError:
                    metadata = {}
            else:
                metadata["title"] = first.lstrip("# ").strip()
        title = metadata.get("title") or path.stem
        summary = metadata.get("summary", "")
        updated = metadata.get("updated", "")
        index.append({"path": str(rel), "title": title, "summary": summary, "updated": updated})
    return index


def main() -> None:
    """Write docs_index.json in repo root."""
    out_path = BASE_DIR / "docs_index.json"
    out_path.write_text(json.dumps(collect_docs(), indent=2), encoding="utf-8")
    print("Wrote", out_path)


if __name__ == "__main__":
    main()
