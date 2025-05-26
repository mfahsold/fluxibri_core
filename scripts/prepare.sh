#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

echo "⟲ 1  veraltete Build-Artefakte entfernen"
rm -rf *.egg-info .venv build dist

echo "⟲ 2  fehlende __init__.py anlegen"
find src -type d ! -path "*/__pycache__*" -exec bash -c \
    '[ -e "$0/__init__.py" ] || touch "$0/__init__.py"' {} \;

echo "⟲ 3  Projekt editable installieren"
python -m venv .venv && source .venv/bin/activate
pip install -U pip pip-tools
pip-compile -q requirements.in  && pip-compile -q dev-requirements.in
pip install -e '.[dev]'
pip check

echo "⟲ 4  Smoke-Imports"
python - <<'PY'
import importlib, sys
for m in ("context_builder.cli.main", "orchestrator.main"):
    importlib.import_module(m)
    print("✓ import", m)
print("✓ Python", sys.version)
PY

echo "✅  Projekt ist installier- & importierbar"