#!/usr/bin/env bash
# =============================================================================
# scripts/setup_llama_cpp.sh
#
# Lädt (oder verwendet lokale Quellen) und baut die go-llama.cpp-Bindings für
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
LLAMA_DIR="$ROOT/third_party/go-llama.cpp"
RAGNA_DIR="$ROOT/third_party/ragnarok"
BUILD_DIR="$LLAMA_DIR/build"
MAKE_JOBS=1            # immer single job → deterministisch
DRY=0 VERBOSE=0 EXPORT_ONLY=0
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
  --local-src <p>   Lokales go-llama.cpp-Verzeichnis verwenden
  --export          Nur CGO-Umgebungsvariablen ausgeben
  --verbose         Ausführliche Ausgabe (set -x)
  --dry-run         Nichts ausführen, nur Befehle anzeigen
  -h|--help         Diese Hilfe

TARGET kann "libbinding.arm64" sein, um nur das ARM-Archiv zu bauen.

Beispiel:
  scripts/setup_llama_cpp.sh libbinding.arm64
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
    libbinding.arm64)
      TARGET=$1
      ARCHES=(arm64)
      ;;
    libbinding.amd64)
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
  if [[ -f "$ROOT/third_party/go-llama.cpp/binding.cpp" && "$ROOT/third_party/go-llama.cpp" != "$LLAMA_DIR" ]]; then
    cp -f "$ROOT/third_party/go-llama.cpp/binding.cpp" "$LLAMA_DIR/binding.cpp"
  fi
elif [[ ! -f "$LLAMA_DIR/go.mod" || ! -d "$LLAMA_DIR/.git" ]]; then
  echo "▶ Klone go-llama.cpp …"
  (( DRY )) || {
    rm -rf "$LLAMA_DIR"
    git clone --depth=1 https://github.com/go-skynet/go-llama.cpp.git "$LLAMA_DIR"
  }
fi
# Pin the binding to a tested revision unless GO_LLAMA_REV overrides it
GO_LLAMA_REV=${GO_LLAMA_REV:-6a8041ef6b46d4712afc3ae791d1c2d73da0ad1c}
git -C "$LLAMA_DIR" fetch origin "$GO_LLAMA_REV"
git -C "$LLAMA_DIR" checkout "$GO_LLAMA_REV"
git -C "$LLAMA_DIR" submodule update --init --depth=1 llama.cpp
# ensure phi-2 capable llama.cpp revision
LLAMA_CPP_REV=${LLAMA_CPP_REV:-753be377}
git -C "$LLAMA_DIR/llama.cpp" fetch --tags origin
git -C "$LLAMA_DIR/llama.cpp" checkout "$LLAMA_CPP_REV"

# ensure common.h exists for the bindings
common_h="$LLAMA_DIR/llama.cpp/common/common.h"
if [[ ! -f $common_h && -f "$ROOT/third_party/llama.cpp/common/common.h" ]]; then
  echo "▶ Copying common.h from root submodule"
  cp "$ROOT/third_party/llama.cpp/common/common.h" "$common_h"
fi

# overwrite binding.cpp with vendored version
if [[ -f "$ROOT/third_party/go-llama.cpp/binding.cpp" ]]; then
  src=$(realpath "$ROOT/third_party/go-llama.cpp/binding.cpp")
  dst=$(realpath "$LLAMA_DIR/binding.cpp")
  if [[ "$src" != "$dst" ]]; then
    cp -f "$src" "$dst"
  fi
fi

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
  local CC CXX
  local -a CMAKE_FLAGS=(-DLLAMA_BUILD_EXAMPLES=OFF)
  case $arch in
    amd64)
      CC=cc
      CXX=g++
      ;;
    arm64)
      CC=aarch64-linux-gnu-gcc
      CXX=aarch64-linux-gnu-g++
      CMAKE_FLAGS+=(
        -DLLAMA_NO_SIMD=ON
        -DLLAMA_NATIVE=OFF
        -DLLAMA_F16C=OFF
        -DLLAMA_FMA=OFF
        -DLLAMA_AVX=OFF
        -DLLAMA_AVX2=OFF
      )
      ;;
    *)
      echo "❌ Unsupported arch $arch"
      exit 1
      ;;
  esac

  echo "▶ Baue libbinding.a für $arch"
  (( DRY )) && return

  mkdir -p "$BUILD_DIR/$arch"

  pushd "$LLAMA_DIR/llama.cpp" >/dev/null
    cmake -B build "${CMAKE_FLAGS[@]}" \
      -DCMAKE_C_COMPILER="$CC" -DCMAKE_CXX_COMPILER="$CXX"
    cmake --build build --config Release
  popd >/dev/null

  "$CXX" -I"$LLAMA_DIR/llama.cpp" -I"$LLAMA_DIR/llama.cpp/common" \
    -c "$LLAMA_DIR/binding.cpp" -o "$BUILD_DIR/$arch/binding.o"
  ar rcs "$BUILD_DIR/$arch/libbinding.a" \
    "$BUILD_DIR/$arch/binding.o" \
    "$LLAMA_DIR/llama.cpp/build/libllama.a" \
    "$LLAMA_DIR/llama.cpp/build/libggml_static.a"
}

# ── Build-Schleife ───────────────────────────────────────────────────────────
for a in "${ARCHES[@]}"; do
  if [[ -f "$BUILD_DIR/$a/libbinding.a" ]]; then
    echo "✅ libbinding.a für $a existiert bereits"
  else
    build_arch "$a"
  fi
done

# ── CGO-Flags ausgeben ───────────────────────────────────────────────────────
echo
echo "🎉 Build abgeschlossen – folgende Flags in deine Shell übernehmen:"
echo "-----------------------------------------------------------------"
INC="$LLAMA_DIR/llama.cpp"
for a in "${ARCHES[@]}"; do
  echo "export CGO_CFLAGS=\"-I${INC} -I${INC}/common\""
  echo "export CGO_CXXFLAGS=\"\$CGO_CFLAGS\""
  echo "export CGO_LDFLAGS=\"-L${BUILD_DIR}/${a} -lbinding\"  # für $a"
done
echo "-----------------------------------------------------------------"
