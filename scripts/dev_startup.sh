#!/usr/bin/env bash
set -euo pipefail

# Absoluter Pfad zu Go-Binary, falls PATH umgangen wird
export PATH="/usr/local/go/bin:${PATH:-/usr/bin:/bin:/usr/local/bin}"

cd "$(dirname "$0")/.."

# --- Dependencies prüfen ---
if ! command -v go &>/dev/null; then
  echo "❌ 'go' not found. Bitte installiert Go oder führt scripts/install_go_local.sh aus." >&2
  exit 1
fi

if ! command -v poetry &>/dev/null; then
  echo "❌ 'poetry' not found. Bitte installiert Poetry vor dem Ausführen." >&2
  exit 1
fi

# --- Modellpfade prüfen ---
if [ -z "${SMALL_MODEL_PATH:-}" ] || [ ! -f "$SMALL_MODEL_PATH" ]; then
  echo "❌ SMALL_MODEL_PATH nicht gesetzt oder Datei fehlt: '$SMALL_MODEL_PATH'" >&2
  echo "    Bitte .env anpassen und auf ein gültiges GGUF-Modell verweisen." >&2
  exit 1
fi
if [ -n "${BIG_MODEL_PATH:-}" ] && [ ! -f "$BIG_MODEL_PATH" ]; then
  echo "❌ BIG_MODEL_PATH zeigt auf eine nicht vorhandene Datei: '$BIG_MODEL_PATH'" >&2
  exit 1
fi

# --- Doc‑Index generieren ---
echo "🔍 Generiere docs_index mit Poetry und Python"
poetry run python scripts/gen_doc_index.py

# --- Entwicklungs-Services starten ---
echo "🚀 Starte Fluxibri-Dev-Server"
exec go run ./cmd/fluxibri dev-up "$@"
