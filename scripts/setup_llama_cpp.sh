#!/usr/bin/env bash
# =============================================================================
# scripts/setup_llama_cpp.sh
#
# Lädt und baut die go-llama.cpp-Bindings für Fluxibri – mit optionaler
# GPU-Unterstützung über BUILD_TYPE (cublas oder hipblas).
# =============================================================================

set -euo pipefail
shopt -s inherit_errexit 2>/dev/null || true

# ── Defaults ────────────────────────────────────────────────────────────────
DRY=0
VERBOSE=0
EXPORT_ONLY=0
ARCHES=()
LOCAL_SRC=""
LLAMA_DIR="third_party/go-llama.cpp"
BUILD_DIR="$LLAMA_DIR/build"

usage() {
  cat <<EOF
Usage: $(basename "$0") [OPTIONS]

Options:
  --arch <list>        Komma-separierte Ziel-Architekturen (amd64,arm64)
  --export             Drucke nur CGO-Flags und exit
  --verbose            Aktiviere set -x
  --dry-run            Simuliere Aktionen, führe nichts aus
  --local-src <path>   Nutze lokalen go-llama.cpp statt Clone
  -h, --help           Diese Hilfe
EOF
}

# ── Argumente parsen ────────────────────────────────────────────────────────
while [[ $# -gt 0 ]]; do
  case $1 in
    --dry-run)
      DRY=1
      ;;
    --verbose)
      VERBOSE=1
      ;;
    --export)
      EXPORT_ONLY=1
      ;;
    --arch)
      [[ -n ${2-} ]] || { echo "❌ --arch benötigt Argument"; exit 1; }
      IFS=, read -r -a ARCHES <<< "$2"
      shift
      ;;
    --local-src)
      [[ -n ${2-} ]] || { echo "❌ --local-src benötigt Pfad"; exit 1; }
      LOCAL_SRC=$2
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "❌ Unbekannte Option: $1"
      usage
      exit 1
      ;;
  esac
  shift
done
(( VERBOSE )) && set -x

# ── Default-Archs setzen ────────────────────────────────────────────────────
if (( ${#ARCHES[@]} == 0 )); then
  case "$(uname -m)" in
    x86_64)         ARCHES=(amd64) ;;
    aarch64|arm64)  ARCHES=(arm64) ;;
    *)              ARCHES=(amd64) ;;
  esac
fi

# ── Export-Modus ────────────────────────────────────────────────────────────
if (( EXPORT_ONLY )); then
  ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
  INC="$ROOT/$LLAMA_DIR/llama.cpp"
  cat <<EOF
# CGO-Flags für go-llama.cpp
export CGO_CFLAGS="-I${INC} -I${INC}/include -I${INC}/common"
export CGO_CXXFLAGS="\${CGO_CFLAGS}"
# CGO_LDFLAGS wird arch-spezifisch im Build-Script gesetzt
EOF
  exit 0
fi

# ── Submodul-Check ─────────────────────────────────────────────────────────
if [[ ! -d "$LLAMA_DIR/llama.cpp" ]] || [[ ! -f "$LLAMA_DIR/llama.cpp/CMakeLists.txt" ]]; then
  echo "❌ Fehlendes Submodul: $LLAMA_DIR/llama.cpp" >&2
  echo "   git submodule update --init --depth=1 third_party/llama.cpp" >&2
  exit 1
fi

# ── Lokaler Quellcode? ──────────────────────────────────────────────────────
if [[ -n $LOCAL_SRC ]]; then
  if (( DRY )); then
    echo "+ rm -rf $LLAMA_DIR && cp -a $LOCAL_SRC $LLAMA_DIR"
  else
    rm -rf "$LLAMA_DIR"
    cp -a "$LOCAL_SRC" "$LLAMA_DIR"
  fi
fi

# ── Clone go-llama.cpp, falls fehlt ─────────────────────────────────────────
if [[ ! -f "$LLAMA_DIR/go.mod" ]]; then
  echo "▶ Cloning go-llama.cpp into $LLAMA_DIR"
  if (( DRY )); then
    echo "+ git clone --depth=1 https://github.com/mfahsold/go-llama.cpp.git $LLAMA_DIR"
  else
    rm -rf "$LLAMA_DIR"
    git clone --depth=1 https://github.com/mfahsold/go-llama.cpp.git "$LLAMA_DIR"
  fi
fi

# ── Submodul llama.cpp laden ───────────────────────────────────────────────
git -C "$LLAMA_DIR" submodule update --init --depth=1 llama.cpp

# ── Build-Funktion ─────────────────────────────────────────────────────────
build_arch() {
  local arch=$1 CC CXX EXTRA_BUILD
  case "$arch" in
    amd64)
      CC=cc; CXX=g++; EXTRA_BUILD="";;
    arm64)
      CC=aarch64-linux-gnu-gcc; CXX=aarch64-linux-gnu-g++
      EXTRA_BUILD="LLAMA_NO_SIMD=1 CMAKE_ARGS='-DLLAMA_NO_SIMD=ON -DLLAMA_NATIVE=OFF'"
      ;;
    *)
      echo "❌ Unsupported arch: $arch" >&2
      exit 1
      ;;
  esac

  echo "▶ Baue libbinding.a für $arch"
  (( DRY )) && return

  mkdir -p "$BUILD_DIR/$arch"
  pushd "$LLAMA_DIR" >/dev/null

    if [[ -n "${BUILD_TYPE-}" ]]; then
      # GPU-Build via Make-Workflow
      echo "   ▶ GPU Build: BUILD_TYPE=$BUILD_TYPE"
      make clean BUILD_TYPE=$BUILD_TYPE NO_CUDA=0 CC=$CC CXX=$CXX $EXTRA_BUILD
      make libbinding.a BUILD_TYPE=$BUILD_TYPE NO_CUDA=0 CC=$CC CXX=$CXX $EXTRA_BUILD
      mv -f libbinding.a "$BUILD_DIR/$arch/"
    else
      # CPU-only
      make clean NO_CUDA=1 CC=$CC CXX=$CXX $EXTRA_BUILD
      make libbinding.a NO_CUDA=1 CC=$CC CXX=$CXX $EXTRA_BUILD
      mv -f libbinding.a "$BUILD_DIR/$arch/"
    fi

  popd >/dev/null
}

# ── Build-Loop ─────────────────────────────────────────────────────────────
for arch in "${ARCHES[@]}"; do
  lib="$BUILD_DIR/$arch/libbinding.a"
  if [[ ! -f $lib ]]; then
    build_arch "$arch"
  else
    echo "✅ $arch libbinding.a vorhanden"
  fi
done

echo "🎉 Fertig: libbinding.a für [${ARCHES[*]}] bereit"
