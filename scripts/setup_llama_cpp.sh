#!/usr/bin/env bash
# ----------------------------------------------------------------------------
#  setup_llama_cpp.sh  –  build (or reuse) go-llama.cpp / libbinding.a
#
#  Host-Aufruf        :  scripts/setup_llama_cpp.sh [--verbose|--dry-run]
#  Ko-Container-Aufruf:  source <(scripts/setup_llama_cpp.sh --export)
# ----------------------------------------------------------------------------

set -uo pipefail
shopt -s inherit_errexit 2>/dev/null || true

is_sourced=0; [[ "${BASH_SOURCE[0]}" != "$0" ]] && is_sourced=1
trap '_ec=$?; echo "❌ Fehler @${BASH_SOURCE[0]}:$LINENO (exit $_ec)" >&2;
      [[ $is_sourced -eq 1 ]] && return $_ec || exit $_ec' ERR

# ── Optionen ────────────────────────────────────────────────────────────────
DRY_RUN=0 VERBOSE=0 MODE_EXPORT=0
while [[ $# -gt 0 ]]; do
  case "$1" in
    --dry-run)  DRY_RUN=1 ;;
    --verbose)  VERBOSE=1 ;;
    --export)   MODE_EXPORT=1 ;;
    *) echo "Unbekannte Option $1"; exit 2 ;;
  esac; shift
done
[[ $VERBOSE -eq 1 ]] && set -x

# ── Konstanten ──────────────────────────────────────────────────────────────
LLAMA_DIR="third_party/go-llama.cpp"
BUILD_DIR="$LLAMA_DIR/build"
TOOLS=(git make cc g++ file)

# ── Werkzeug-Check ──────────────────────────────────────────────────────────
echo "🔍 prüfe erforderliche Tools …"
for t in "${TOOLS[@]}"; do
  command -v "$t" &>/dev/null || {
    echo "❌ $t nicht gefunden – bitte installieren" >&2; exit 1; }
done                                           # :contentReference[oaicite:0]{index=0}:contentReference[oaicite:1]{index=1}

# ── --export-Modus (nur Variablen ausgeben) ─────────────────────────────────
if [[ $MODE_EXPORT -eq 1 ]]; then
  if [[ -n ${KO_DATA_PATH:-} ]]; then
    prefix="/ko_app/src/github.com/mfahsold/llm_local"
  else
    prefix="$(pwd)"
  fi
  inc="$prefix/$LLAMA_DIR/llama.cpp"
  echo "export CGO_CFLAGS=\"-I$inc\""
  echo "export CGO_CXXFLAGS=\"\$CGO_CFLAGS\""
  # LDFLAGS wird in der aufrufenden Build-Stufe je Arch ergänzt
  exit 0
fi

# ── Sub-Modul sicherstellen ────────────────────────────────────────────────
if [[ ! -d "$LLAMA_DIR" ]]; then
  echo "➕ hole Sub-Module $LLAMA_DIR"
  git submodule update --init --depth=1 "$LLAMA_DIR"      # :contentReference[oaicite:2]{index=2}
fi
go mod edit -replace=github.com/go-skynet/go-llama.cpp="./$LLAMA_DIR"  # :contentReference[oaicite:3]{index=3}

mkdir -p "$BUILD_DIR"

# ── Hilfsfunktionen ────────────────────────────────────────────────────────
needs_rebuild() { [[ ! -f $1 ]] || ! file "$1" | grep -q "$2"; }  # :contentReference[oaicite:4]{index=4}
do_or_echo() { [[ $DRY_RUN -eq 1 ]] && echo "$*" || eval "$*"; }

build_lib() {
  local arch=$1 cc=$2 cxx=$3 magic=$4
  local out="$BUILD_DIR/$arch/libbinding.a"
  if needs_rebuild "$out" "$magic"; then
    echo "🔨 baue libbinding.a ($arch)"
    do_or_echo "( cd \"$LLAMA_DIR\" && \
      make clean NO_CUDA=1 CC=$cc CXX=$cxx || true; \
      make libbinding.a NO_CUDA=1 CC=$cc CXX=$cxx )"          # :contentReference[oaicite:5]{index=5}
    do_or_echo "mkdir -p \"$BUILD_DIR/$arch\""
    do_or_echo "mv -f \"$LLAMA_DIR/libbinding.a\" \"$out\""
  else
    echo "✅ $out ist aktuell"
  fi
}

# ── Build-Matrix (derzeit nur amd64) ───────────────────────────────────────
build_lib amd64 cc g++       "Intel 80386"    # Marker-String im Archiv :contentReference[oaicite:6]{index=6}
# Für ARM64 später: build_lib arm64 aarch64-linux-gnu-gcc aarch64-linux-gnu-g++ "ARM aarch64"

echo "🎉 libbinding.a fertig – nutze im Build:"
echo "   CGO_LDFLAGS=\"-L\$(pwd)/$BUILD_DIR/amd64 -lbinding -pthread\""

# Bei Sourcing-Aufruf return statt exit
[[ $is_sourced -eq 1 ]] && return 0 || true
