#!/usr/bin/env bash
# retriever_smoke.sh  ───────────────────────────────────────────────
# Führt einen minimalen Smoke-Test für die Retriever-Schicht aus.
#   · optionaler Parameter --reuse-venv lässt ein bereits existierendes
#     .venv unverändert (nützlich in CI, wo das Caching greift).
#   · EXIT-Code 0  → Test erfolgreich
#     EXIT-Code ≠0 → mindestens ein Schritt fehlgeschlagen

set -Eeuo pipefail

VENV=".venv"
REUSE=false
REQ_FILE="requirements.txt"

# ---------- CLI  ----------
while [[ $# -gt 0 ]]; do
  case "$1" in
    --reuse-venv) REUSE=true ;;
    *) echo "Unbekannter Parameter: $1"; exit 2 ;;
  esac
  shift
done

# ---------- 1) Virt-Env ----------
if [[ ! -d "$VENV" || "$REUSE" = false ]]; then
  echo "🌀  (Re)create virtual-env $VENV"
  python3 -m venv "$VENV"
fi
source "$VENV/bin/activate"

# ---------- 2) Dependencies ----------
if [[ ! -f "$REQ_FILE" ]]; then
  echo "❌  $REQ_FILE fehlt – bitte zuerst 'pip-compile' ausführen."
  exit 3
fi
pip install --upgrade pip setuptools wheel > /dev/null
python -m pip install pip-tools > /dev/null
pip-sync "$REQ_FILE"

# ---------- 3) Smoke-Test ----------
echo "🚦  PyTest – retriever_smoke"
pytest -q tests/retriever_smoke.py

# ---------- 4) Ergebnis ----------
echo "✅  Smoke-Test erfolgreich!"
