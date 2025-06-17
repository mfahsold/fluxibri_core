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
source scripts/check_go_version.sh


# --- Modellpfade prüfen und ggf. herunterladen ------------------------
need_download=0
if [[ -n ${SMALL_MODEL_REPO:-} ]] && [[ -z ${SMALL_MODEL_PATH:-} || ! -f $SMALL_MODEL_PATH ]]; then
  need_download=1
fi
if [[ -n ${BIG_MODEL_REPO:-} ]] && [[ -z ${BIG_MODEL_PATH:-} || ! -f "$BIG_MODEL_PATH" ]]; then
  need_download=1
fi
if [[ $need_download -eq 1 ]]; then
  echo "🔽 Lade fehlende Modelle ..."
  GOTOOLCHAIN=local go run ./cmd/download_models_env || true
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

# Modell-Header einlesen und Architektur validieren
echo "🔎 Prüfe Modell-Architektur"
if ! GOTOOLCHAIN=local go run ./cmd/verify_models --check-architecture >/dev/null; then
  echo "❌ Unbekannte Modellarchitektur. Bitte go-llama.cpp aktualisieren." >&2
  exit 1
fi

# --- libbinding.a sicherstellen ---------------------------------------
llama_opts=()
if [[ ${VERBOSE:-0} -eq 1 ]]; then
  llama_opts+=(--verbose)
fi
source <(scripts/setup_llama_cpp.sh --export "${llama_opts[@]}")
case $(uname -m) in
  x86_64) arch=amd64 ;;
  aarch64|arm64) arch=arm64 ;;
  *) arch=amd64 ;;
esac
lib="third_party/go-llama.cpp/build/${arch}/libbinding.a"
if [[ ! -f $lib ]]; then
  echo "🔨 baue libbinding.a für $arch"
  scripts/setup_llama_cpp.sh "${llama_opts[@]}" --arch "$arch"
fi
if [[ ! -f $lib ]]; then
  echo "❌ libbinding.a fehlt trotz Setup." >&2
  echo "    Bitte nach Behebung von Netzwerkproblemen 'scripts/setup_llama_cpp.sh --verbose' ausführen." >&2
  exit 1
fi
libdir=$(realpath "third_party/go-llama.cpp/build/${arch}")
export CGO_LDFLAGS="-L${libdir} -lbinding -pthread"

# --- Doc‑Index generieren ---
echo "🔍 Generiere docs_index mit Go"
GOTOOLCHAIN=local go run ./cmd/gen_doc_index

# --- Entwicklungs-Services starten ---
if [[ ${RUN_SMOKE_TESTS:-0} -eq 1 ]]; then
  echo "🚀 Starte Fluxibri-Dev-Server mit Smoke-Tests"
  env GOTOOLCHAIN=local go run ./cmd/fluxibri dev-up "$@" &
  PID=$!
  for _ in {1..10}; do
    [[ -f docs_index.json ]] && break
    sleep 1
  done
  args=(--attach)
  [[ $- == *x* ]] && args+=(--verbose)
  bash scripts/run_smoke_tests.sh "${args[@]}"
  wait $PID
else
  echo "🚀 Starte Fluxibri-Dev-Server"
  exec env GOTOOLCHAIN=local go run ./cmd/fluxibri dev-up "$@"
fi
