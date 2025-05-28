#!/usr/bin/env bash
set -euo pipefail

echo "⚙️  Entferne alte ANN-Backends …"
pip uninstall -y scann || true
pip uninstall -y faiss-cpu || true

echo "⚙️  Aktualisiere lock-Files …"
pip-compile -o requirements.txt requirements.in
pip-compile -o dev-requirements.txt dev-requirements.in

echo "⚙️  Sync Umgebung …"
pip-sync dev-requirements.txt

echo "✅  Fertig – neue Backends:"
python - <<'PY'
import platform, importlib, sys
for pkg in ("nmslib","scann","faiss"):
    try:
        mod = importlib.import_module(pkg)
        print(f"  • {pkg}  →  {mod.__version__}")
    except Exception:
        pass
PY
