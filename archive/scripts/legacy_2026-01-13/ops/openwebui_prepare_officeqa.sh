#!/usr/bin/env bash
set -euo pipefail

# Prepare the OfficeQA benchmark for Open WebUI manual testing.
# - Downloads the dataset CSV and parsed Treasury Bulletin text files
# - Builds an Open WebUI-ready docs bundle (.tar.gz) for Knowledge uploads
# - Emits a JSONL with questions/answers/metadata for manual validation

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
DATA_ROOT="${REPO_ROOT}/data/benchmarks/officeqa"
DOCS_DIR="${DATA_ROOT}/treasury_bulletins_parsed"
OUTPUT_DOCS="${DATA_ROOT}/openwebui_docs"
TARBALL="${DATA_ROOT}/openwebui_officeqa_docs.tar.gz"
QUESTIONS_JSONL="${DATA_ROOT}/officeqa_questions.jsonl"
CSV_PATH="${DATA_ROOT}/officeqa.csv"

RAW_BASE="https://raw.githubusercontent.com/databricks/officeqa/main"
API_BASE="https://api.github.com/repos/databricks/officeqa/contents"

require_cmd() {
  command -v "$1" >/dev/null 2>&1 || {
    echo "Missing dependency: $1" >&2
    exit 1
  }
}

download_csv() {
  echo "Fetching OfficeQA CSV..."
  curl -fsSL "${RAW_BASE}/officeqa.csv" -o "${CSV_PATH}"
}

download_parsed_texts() {
  echo "Fetching parsed Treasury Bulletin text files (skips existing)..."
  DOCS_DIR="${DOCS_DIR}" API_BASE="${API_BASE}" python3 - <<'PY'
import os
import sys
import requests

docs_dir = os.environ["DOCS_DIR"]
api_base = os.environ["API_BASE"]
os.makedirs(docs_dir, exist_ok=True)

resp = requests.get(f"{api_base}/treasury_bulletins_parsed", timeout=20)
resp.raise_for_status()
items = resp.json()

for item in items:
    if item.get("type") != "file":
        continue
    name = item.get("name", "")
    if not name.endswith(".txt"):
        continue
    path = os.path.join(docs_dir, name)
    if os.path.exists(path):
        continue
    url = item.get("download_url")
    print(f"  - downloading {name}")
    r = requests.get(url, timeout=30)
    r.raise_for_status()
    with open(path, "wb") as fh:
        fh.write(r.content)
print("Parsed texts ready.")
PY
}

build_jsonl_and_docs() {
  echo "Building JSONL and Open WebUI doc bundle..."
  rm -rf "${OUTPUT_DOCS}"
  mkdir -p "${OUTPUT_DOCS}"

  CSV_PATH="${CSV_PATH}" DOCS_DIR="${DOCS_DIR}" OUTPUT_DOCS="${OUTPUT_DOCS}" QUESTIONS_JSONL="${QUESTIONS_JSONL}" python3 - <<'PY'
import csv
import json
import os
import pathlib
import re

csv_path = os.environ["CSV_PATH"]
docs_dir = pathlib.Path(os.environ["DOCS_DIR"])
output_docs = pathlib.Path(os.environ["OUTPUT_DOCS"])
jsonl_path = pathlib.Path(os.environ["QUESTIONS_JSONL"])

def split_multi(value: str):
    value = (value or "").replace("\n", ";")
    parts = re.split(r"[;,|]", value)
    parts = [p.strip() for p in parts if p.strip()]
    return parts

with open(csv_path, newline="", encoding="utf-8") as fh:
    rows = list(csv.DictReader(fh))

source_urls_by_file = {}
for row in rows:
    files = split_multi(row.get("source_files", ""))
    urls = split_multi(row.get("source_docs", ""))
    for file_name in files:
        if not file_name:
            continue
        source_urls_by_file.setdefault(file_name, set()).update(urls)

with open(jsonl_path, "w", encoding="utf-8") as out_f:
    for row in rows:
        entry = {
            "uid": row.get("uid"),
            "question": row.get("question"),
            "answer": row.get("answer"),
            "difficulty": row.get("difficulty"),
            "source_urls": split_multi(row.get("source_docs", "")),
            "source_files": split_multi(row.get("source_files", "")),
        }
        out_f.write(json.dumps(entry, ensure_ascii=False) + "\n")

for txt_path in docs_dir.glob("*.txt"):
    name = txt_path.name
    urls = sorted(source_urls_by_file.get(name, []))
    header_lines = [
        f"OfficeQA source file: {name}",
        f"Source URLs: {'; '.join(urls) if urls else 'not mapped in officeqa.csv'}",
        "Origin: https://github.com/databricks/officeqa",
    ]
    content = txt_path.read_text(encoding="utf-8", errors="ignore")
    out_path = output_docs / f"{txt_path.stem}.md"
    out_path.write_text(
        "# Treasury Bulletin Source\n"
        + "\n".join(header_lines)
        + "\n\n"
        + content,
        encoding="utf-8",
        errors="ignore",
    )

print(f"Wrote {jsonl_path} and {len(list(output_docs.glob('*.md')))} docs.")
PY
}

package_docs() {
  echo "Packaging docs for Open WebUI Knowledge upload..."
  rm -f "${TARBALL}"
  tar -czf "${TARBALL}" -C "${OUTPUT_DOCS}" .
}

print_summary() {
  local txt_count md_count
  txt_count=$(find "${DOCS_DIR}" -maxdepth 1 -type f -name "*.txt" | wc -l | tr -d " ")
  md_count=$(find "${OUTPUT_DOCS}" -maxdepth 1 -type f -name "*.md" | wc -l | tr -d " ")
  echo ""
  echo "OfficeQA prep complete:"
  echo "  - CSV: ${CSV_PATH}"
  echo "  - Parsed texts: ${DOCS_DIR} (${txt_count} files)"
  echo "  - JSONL (questions/answers): ${QUESTIONS_JSONL}"
  echo "  - Open WebUI docs: ${OUTPUT_DOCS} (${md_count} files)"
  echo "  - Bundle for Knowledge upload: ${TARBALL}"
}

main() {
  require_cmd curl
  require_cmd python3
  require_cmd tar

  mkdir -p "${DATA_ROOT}" "${DOCS_DIR}"

  download_csv
  download_parsed_texts
  build_jsonl_and_docs
  package_docs
  print_summary
}

main "$@"
