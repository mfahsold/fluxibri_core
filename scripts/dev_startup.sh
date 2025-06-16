#!/usr/bin/env bash
set -euo pipefail

# Absoluter Pfad zu Go-Binary, falls PATH umgangen wird
export PATH="/usr/local/go/bin:${PATH:-/usr/bin:/bin:/usr/local/bin}"

cd "$(dirname "$0")/.."

# --- .env laden -------------------------------------------------------
if [[ -f .env ]]; then
  set -a
  source .env
  set +a
fi

# --- Dependencies prüfen ---
if ! command -v go &>/dev/null; then
  echo "❌ 'go' not found. Bitte installiert Go oder führt scripts/install_go_local.sh aus." >&2
  exit 1
fi

if ! command -v poetry &>/dev/null; then
  echo "❌ 'poetry' not found. Bitte installiert Poetry vor dem Ausführen." >&2
  exit 1
fi

# --- Modellpfade prüfen / ggf. herunterladen --------------------------
need_download=0
if [ -z "${SMALL_MODEL_PATH:-}" ] || [ ! -f "$SMALL_MODEL_PATH" ]; then
  echo "ℹ️  SMALL_MODEL_PATH fehlt – starte Download" >&2
  need_download=1
fi
if [ -n "${BIG_MODEL_REPO:-}" ] && { [ -z "${BIG_MODEL_PATH:-}" ] || [ ! -f "$BIG_MODEL_PATH" ]; }; then
  echo "ℹ️  BIG_MODEL_PATH fehlt – starte Download" >&2
  need_download=1
fi
if (( need_download )); then
  if ! go run ./cmd/download_models_env; then
    echo "❌ Modelldownload fehlgeschlagen" >&2
    exit 1
  fi
fi
if [ -z "${SMALL_MODEL_PATH:-}" ] || [ ! -f "$SMALL_MODEL_PATH" ]; then
  echo "❌ SMALL_MODEL_PATH nicht gesetzt oder Datei fehlt: '$SMALL_MODEL_PATH'" >&2
  echo "    Bitte .env anpassen und auf ein gültiges GGUF-Modell verweisen." >&2
  exit 1
fi
if [ -n "${BIG_MODEL_PATH:-}" ] && [ ! -f "$BIG_MODEL_PATH" ]; then
  echo "❌ BIG_MODEL_PATH zeigt auf eine nicht vorhandene Datei: '$BIG_MODEL_PATH'" >&2
  exit 1
fi

# --- Modellpfade prüfen / ggf. herunterladen --------------------------
need_download=0
if [ -z "${SMALL_MODEL_PATH:-}" ] || [ ! -f "$SMALL_MODEL_PATH" ]; then
  echo "ℹ️  SMALL_MODEL_PATH fehlt – starte Download" >&2
  need_download=1
fi
if [ -n "${BIG_MODEL_REPO:-}" ] && { [ -z "${BIG_MODEL_PATH:-}" ] || [ ! -f "$BIG_MODEL_PATH" ]; }; then
  echo "ℹ️  BIG_MODEL_PATH fehlt – starte Download" >&2
  need_download=1
fi
if (( need_download )); then
  if ! go run ./cmd/download_models_env; then
    echo "❌ Modelldownload fehlgeschlagen" >&2
    exit 1
  fi
fi
if [ -z "${SMALL_MODEL_PATH:-}" ] || [ ! -f "$SMALL_MODEL_PATH" ]; then
  echo "❌ SMALL_MODEL_PATH nicht gesetzt oder Datei fehlt: '$SMALL_MODEL_PATH'" >&2
  echo "    Bitte .env anpassen und auf ein gültiges GGUF-Modell verweisen." >&2
  exit 1
fi
if [ -n "${BIG_MODEL_PATH:-}" ] && [ ! -f "$BIG_MODEL_PATH" ]; then
  echo "❌ BIG_MODEL_PATH zeigt auf eine nicht vorhandene Datei: '$BIG_MODEL_PATH'" >&2
  exit 1
fi

# --- libbinding.a sicherstellen ---------------------------------------
source <(scripts/setup_llama_cpp.sh --export)
case $(uname -m) in
  x86_64) arch=amd64 ;;
  aarch64|arm64) arch=arm64 ;;
  *) arch=amd64 ;;
esac
lib="third_party/go-llama.cpp/build/${arch}/libbinding.a"
if [[ ! -f $lib ]]; then
  echo "🔨 baue libbinding.a für $arch"
  scripts/setup_llama_cpp.sh --arch "$arch"
fi
libdir=$(realpath "third_party/go-llama.cpp/build/${arch}")
export CGO_LDFLAGS="-L${libdir} -lbinding -pthread"

# --- Doc‑Index generieren ---
echo "🔍 Generiere docs_index mit Go"
go run ./cmd/gen_doc_index

# --- Entwicklungs-Services starten ---
echo "🚀 Starte Fluxibri-Dev-Server"
exec go run ./cmd/fluxibri dev-up "$@"
