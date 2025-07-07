#!/usr/bin/env bash
# =============================================================================
# scripts/setup_llama_cpp.sh
#
# Lädt (oder verwendet lokale Quellen) und baut die llama.cpp Bibliothek für
# Fluxibri – optional mit GPU-Support via BUILD_TYPE=cublas|hipblas.
#
# 06-2025-Fixes
#   • Robuste Pfade & Copy-statt-Move
#   • Mehrarch Build-Ordner ($LLAMA_DIR/build/<arch>)
#   • Automatisches ragnarok-Submodul (oder Entfernen)
#   • Zuverlässiger CGO_LDFLAGS-Export
#   • Direktes Übergeben von Build-Flags via -D Optionen
# =============================================================================
set -euo pipefail
shopt -s inherit_errexit 2>/dev/null || true

# ── Projekt-Root & Konstanten ────────────────────────────────────────────────
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
LLAMA_DIR="$ROOT/third_party/llama.cpp"
RAGNA_DIR="$ROOT/third_party/ragnarok"
BUILD_ROOT="$LLAMA_DIR/build"
MAKE_JOBS=1            # immer single job → deterministisch
DRY=0 VERBOSE=0 EXPORT_ONLY=0 FORCE=0
ARCHES=() LOCAL_SRC="" TARGET=""

# ── Optional Model Check ─────────────────────────────────────────────────────
# Skip verifying the large model when BIG_MODEL_PATH is unset (commented out in
# .env). The build itself only needs the sources.
if [[ -n ${BIG_MODEL_PATH:-} ]] && [[ ! -f $BIG_MODEL_PATH ]]; then
  echo "⚠️  BIG_MODEL_PATH '$BIG_MODEL_PATH' not found; continuing" >&2
fi

# ── Hilfe ────────────────────────────────────────────────────────────────────
usage() {
  cat <<EOF
Usage: $(basename "$0") [OPTIONS] [TARGET]

  --arch <list>     Komma-getrennte Ziel-Architekturen (amd64,arm64)
  --local-src <p>   Lokales llama.cpp-Verzeichnis verwenden
  --export          Nur CGO-Umgebungsvariablen ausgeben
  --verbose         Ausführliche Ausgabe (set -x)
  --dry-run         Nichts ausführen, nur Befehle anzeigen
  --force           Vorhandene libllama.a neu erstellen
  -h|--help         Diese Hilfe

TARGET kann "libllama.arm64" sein, um nur das ARM-Archiv zu bauen.

Beispiel:
  scripts/setup_llama_cpp.sh libllama.arm64
EOF
}

# ── Argumente ────────────────────────────────────────────────────────────────
while [[ $# -gt 0 ]]; do
  case $1 in
    --arch)        IFS=, read -r -a ARCHES <<< "${2:-}"; shift ;;
    --local-src)   LOCAL_SRC=${2:-}; shift ;;
    --export)      EXPORT_ONLY=1 ;;
    --verbose)     VERBOSE=1 ;;
    --dry-run)     DRY=1 ;;
    --force)       FORCE=1 ;;
    libllama.arm64)
      TARGET=$1
      ARCHES=(arm64)
      ;;
    libllama.amd64)
      TARGET=$1
      ARCHES=(amd64)
      ;;
    -h|--help)
      usage; exit 0 ;;
    *)
      echo "❌ Unbekannte Option: $1"; usage; exit 1 ;;
  esac
  shift
done
(( VERBOSE )) && set -x

# ── Default-Arch ─────────────────────────────────────────────────────────────
if [[ ${#ARCHES[@]} -eq 0 ]]; then
  case "$(uname -m)" in
    x86_64)  ARCHES=(amd64) ;;
    aarch64|arm64) ARCHES=(arm64) ;;
    *)       ARCHES=(amd64) ;;
  esac
fi

# ── Arch-Alias-Handling ──────────────────────────────────────────────────────
for i in "${!ARCHES[@]}"; do
  case "${ARCHES[$i]}" in
    x86_64)              ARCHES[$i]=amd64 ;;
    aarch64|arm64)       ARCHES[$i]=arm64 ;;
  esac
done

# ── Export-Only-Pfad ─────────────────────────────────────────────────────────
if (( EXPORT_ONLY )); then
  INC="$LLAMA_DIR/llama.cpp"
  echo "export CGO_CFLAGS=\"-I${INC} -I${INC}/common\""
  echo "export CGO_CXXFLAGS=\"\$CGO_CFLAGS\""
  # CGO_LDFLAGS muss arch-spezifisch gesetzt werden → im Build-Script
  exit 0
fi

# ── Vorbedingungen ───────────────────────────────────────────────────────────
for cmd in cmake make git; do
  command -v "$cmd" >/dev/null || { echo "❌ '$cmd' fehlt"; exit 1; }
done

# ── Quellen bereitstellen ────────────────────────────────────────────────────
if [[ -n $LOCAL_SRC ]]; then
  echo "▶ Verwende lokale Quellen: $LOCAL_SRC"
  (( DRY )) || { rm -rf "$LLAMA_DIR"; cp -a "$LOCAL_SRC" "$LLAMA_DIR"; }
elif [[ ! -d "$LLAMA_DIR/.git" ]]; then
  echo "▶ Klone llama.cpp …"
  (( DRY )) || {
    rm -rf "$LLAMA_DIR"
    git clone --depth=1 https://github.com/ggerganov/llama.cpp.git "$LLAMA_DIR"
  }
fi
LLAMA_CPP_REV=${LLAMA_CPP_REV:-master}
git -C "$LLAMA_DIR" fetch origin master
if git -C "$LLAMA_DIR" rev-parse --verify --quiet "$LLAMA_CPP_REV"; then
  git -C "$LLAMA_DIR" checkout -q "$LLAMA_CPP_REV"
else
  echo "‼️  Warnung: Commit/Tag $LLAMA_CPP_REV existiert nicht – nutze origin/master" >&2
  git -C "$LLAMA_DIR" checkout -q master
fi

# ensure common.h exists for the bindings
common_h="$LLAMA_DIR/llama.cpp/common/common.h"

# overwrite binding.cpp with vendored version
# no binding sources needed

# ── ragnarok-Submodul (falls benötigt) ───────────────────────────────────────
if grep -qr "third_party/ragnarok" "$ROOT/pkg" && [[ ! -d $RAGNA_DIR ]]; then
  echo "▶ Holen des ragnarok-Submoduls …"
  (( DRY )) || {
    git -C "$ROOT" submodule add --depth=1 https://github.com/mfahsold/ragnarok.git third_party/ragnarok || true
    git -C "$ROOT" submodule update --init --depth=1 third_party/ragnarok
  }
fi

# ── Build-Funktion ───────────────────────────────────────────────────────────
build_arch() {
  local arch=$1
  local CC CXX MARCH
  local -a CMAKE_FLAGS=(
    -DLLAMA_BUILD_EXAMPLES=OFF
    -DLLAMA_BUILD_TESTS=OFF
    -DLLAMA_BUILD_TOOLS=OFF
    -DLLAMA_BUILD_COMMON=ON
    -DLLAMA_CURL=ON
    -DBUILD_SHARED_LIBS=OFF
    -DCMAKE_POSITION_INDEPENDENT_CODE=ON
  )
  case $arch in
    amd64)
      CC=cc
      CXX=g++
      MARCH="-march=native"
      ;;
    arm64)
      CC=aarch64-linux-gnu-gcc
      CXX=aarch64-linux-gnu-g++
      MARCH="-march=armv8-a"
      CMAKE_FLAGS+=(
        -DCMAKE_SYSTEM_NAME=Linux
        -DCMAKE_SYSTEM_PROCESSOR=aarch64
        -DGGML_NATIVE=OFF
        -DGGML_F16C=OFF
        -DGGML_FMA=OFF
        -DGGML_AVX=OFF
        -DGGML_AVX2=OFF
      )
      ;;
    *)
      echo "❌ Unsupported arch $arch"
      exit 1
      ;;
  esac

  echo "▶ Baue libllama.a"
  local build_dir="$BUILD_ROOT/$arch"
  local stamp="$build_dir/.stamp"
  mkdir -p "$build_dir"
  local rev="unknown"
  if git -C "$LLAMA_DIR" rev-parse HEAD &>/dev/null; then
    rev=$(git -C "$LLAMA_DIR" rev-parse HEAD)
  fi
  if (( FORCE == 0 )) && [[ -f "$build_dir/libllama.a" ]] && [[ -f "$stamp" ]] && [[ $(cat "$stamp") == "$rev" ]]; then
    echo "▶ libllama.a bereits aktuell – überspringe Build (use --force to rebuild)"
    return
  fi
  (( DRY )) && return

  pushd "$LLAMA_DIR" >/dev/null
    rm -rf "build/$arch"
    cmake -B "build/$arch" "${CMAKE_FLAGS[@]}" \
      -DCMAKE_C_FLAGS="$MARCH" -DCMAKE_CXX_FLAGS="$MARCH" \
      -DCMAKE_C_COMPILER="$CC" -DCMAKE_CXX_COMPILER="$CXX" \
      -DCMAKE_BUILD_TYPE=Release
    cmake --build "build/$arch" --config Release
  popd >/dev/null
  cp "$LLAMA_DIR/build/$arch/src/libllama.a" "$build_dir/libllama.a"
  echo "$rev" > "$stamp"
}

# ── Build-Schleife ───────────────────────────────────────────────────────────
build_arch "${ARCHES[0]}"

# ── CGO-Flags ausgeben ───────────────────────────────────────────────────────
echo
echo "🎉 Build abgeschlossen – folgende Flags in deine Shell übernehmen:"
echo "-----------------------------------------------------------------"
INC="$LLAMA_DIR/llama.cpp"
for a in "${ARCHES[@]}"; do
  echo "export CGO_CFLAGS=\"-I${INC} -I${INC}/common\""
  echo "export CGO_CXXFLAGS=\"\$CGO_CFLAGS\""
  echo "export CGO_LDFLAGS=\"-L${BUILD_ROOT}/${a} -lllama -lcurl\"  # für $a"
done
echo "-----------------------------------------------------------------"
