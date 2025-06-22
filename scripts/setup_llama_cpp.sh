#!/usr/bin/env bash
# =============================================================================
# scripts/setup_llama_cpp.sh
#
# Lädt und baut die go-llama.cpp-Bindings für Fluxibri – optional mit GPU-Support
# (BUILD_TYPE=cublas|hipblas).  Fix 06-2025: Race-free Build durch MAKEFLAGS=-j1
# =============================================================================

set -euo pipefail
shopt -s inherit_errexit 2>/dev/null || true

# ── Defaults ────────────────────────────────────────────────────────────────
DRY=0; VERBOSE=0; EXPORT_ONLY=0
ARCHES=(); LOCAL_SRC=""
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
LLAMA_DIR="$ROOT/third_party/go-llama.cpp"
BUILD_DIR="$LLAMA_DIR/build"
MAKE_JOBS=1                      # << neue einheitliche Job-Obergrenze

usage() { cat <<EOF
Usage: $(basename "$0") [OPTIONS]

  --arch <list>     Komma-separierte Ziel-Architekturen (amd64,arm64)
  --export          Drucke nur CGO-Flags (für 'go env') und beende
  --verbose         Verbose Build (set -x)
  --dry-run         Keine Änderungen, nur ausgeben
  --local-src <p>   Lokales go-llama.cpp nutzen statt Clone
  -h|--help         Diese Hilfe
EOF
}

# ── Argumente parsen ────────────────────────────────────────────────────────
while [[ $# -gt 0 ]]; do
  case $1 in
    --dry-run)  DRY=1 ;;
    --verbose)  VERBOSE=1 ;;
    --export)   EXPORT_ONLY=1 ;;
    --arch)     IFS=, read -r -a ARCHES <<< "${2:-}"; shift ;;
    --local-src) LOCAL_SRC=${2:-}; shift ;;
    -h|--help)  usage; exit 0 ;;
    *) echo "❌ Unbekannte Option: $1"; usage; exit 1 ;;
  esac; shift
done
(( VERBOSE )) && set -x

# ── Fallback-Arch ───────────────────────────────────────────────────────────
[[ ${#ARCHES[@]} -eq 0 ]] && case $(uname -m) in
  x86_64)   ARCHES=(amd64) ;;
  aarch64|arm64) ARCHES=(arm64) ;;
  *)        ARCHES=(amd64) ;;
esac

# ── Export-Modus – nur Pfade ausgeben ───────────────────────────────────────
if (( EXPORT_ONLY )); then
  INC="$LLAMA_DIR/llama.cpp"
  cat <<EOF
export CGO_CFLAGS="-I${INC} -I${INC}/include -I${INC}/common"
export CGO_CXXFLAGS="\$CGO_CFLAGS"
export CGO_LDFLAGS="-L${LLAMA_DIR}/build/\$(go env GOARCH) -lbinding"
EOF
  exit 0
fi

# ── Vorbedingungen ──────────────────────────────────────────────────────────
command -v cmake >/dev/null || { echo "❌ 'cmake' fehlt – bitte installieren"; exit 1; }

# Submodule vorhanden?
[[ -d "$LLAMA_DIR/llama.cpp" ]] || { 
  echo "❌ Submodul fehlend: $LLAMA_DIR/llama.cpp"; 
  echo "   → git submodule update --init --depth=1 third_party/llama.cpp"; exit 1; }

# ggf. lokaler Source
if [[ -n $LOCAL_SRC ]]; then
  (( DRY )) && echo "+ cp -a $LOCAL_SRC -> $LLAMA_DIR" || { rm -rf "$LLAMA_DIR"; cp -a "$LOCAL_SRC" "$LLAMA_DIR"; }
fi

# Haupt-Repo klonen, falls noch nicht vorhanden
if [[ ! -f "$LLAMA_DIR/go.mod" ]]; then
  echo "▶ Klone go-llama.cpp …"
  (( DRY )) || { rm -rf "$LLAMA_DIR"; git clone --depth=1 https://github.com/mfahsold/go-llama.cpp.git "$LLAMA_DIR"; }
fi
git -C "$LLAMA_DIR" submodule update --init --depth=1 llama.cpp

# ── Build-Funktion ─────────────────────────────────────────────────────────
build_arch() {
  local arch=$1 CC CXX EXTRA=""
  case $arch in
    amd64) CC=cc;   CXX=g++ ;;
    arm64) CC=aarch64-linux-gnu-gcc; CXX=aarch64-linux-gnu-g++; EXTRA="LLAMA_NO_SIMD=1 CMAKE_ARGS='-DLLAMA_NO_SIMD=ON -DLLAMA_NATIVE=OFF'" ;;
    *) echo "❌ Unsupported arch $arch"; exit 1 ;;
  esac

  echo "▶ Baue libbinding.a für $arch"; (( DRY )) && return
  export MAKEFLAGS="-j${MAKE_JOBS}"            # << EINHEITLICH: 1 Job
  mkdir -p "$BUILD_DIR/$arch"

  pushd "$LLAMA_DIR" >/dev/null
    if [[ ! -f patches/1902-cuda.patch ]]; then
      mkdir -p patches
      cp "$ROOT/patches/1902-cuda.patch" patches/
      [[ -f "$ROOT/patches/1902-cuda-header.patch" ]] && cp "$ROOT/patches/1902-cuda-header.patch" patches/
    fi
    if [[ -n ${BUILD_TYPE-} ]]; then
      echo "   ▶ GPU-Build (BUILD_TYPE=$BUILD_TYPE)"
      make clean  BUILD_TYPE=$BUILD_TYPE NO_CUDA=0 CC=$CC CXX=$CXX $EXTRA
      make -j${MAKE_JOBS} libbinding.a BUILD_TYPE=$BUILD_TYPE NO_CUDA=0 CC=$CC CXX=$CXX $EXTRA
    else
      make clean  NO_CUDA=1 CC=$CC CXX=$CXX $EXTRA
      make -j${MAKE_JOBS} libbinding.a NO_CUDA=1 CC=$CC CXX=$CXX $EXTRA
    fi
    mv -f libbinding.a "$BUILD_DIR/$arch/"
  popd >/dev/null
}

# ── Build-Loop ──────────────────────────────────────────────────────────────
for a in "${ARCHES[@]}"; do
  [[ -f "$BUILD_DIR/$a/libbinding.a" ]] && { echo "✅ $a schon vorhanden"; continue; }
  build_arch "$a"
done

echo "🎉 Build erfolgreich – libs liegen unter: $BUILD_DIR/{${ARCHES[*]}}/libbinding.a"
