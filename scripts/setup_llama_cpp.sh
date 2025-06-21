#!/usr/bin/env bash
# =============================================================================
# scripts/setup_llama_cpp.sh
#
# Lädt und baut die go-llama.cpp-Bindings für Fluxibri.
# - Prüft, ob third_party/go-llama.cpp/llama.cpp korrekt ausgecheckt ist
# - Clont falls nötig go-llama.cpp und den llama.cpp-Submodule
# - Wendet CUDA-Patch mit Whitespace-Ignore an
# - Baut libbinding.a für die definierten ARCHES (amd64, arm64)
# =============================================================================

set -euo pipefail
shopt -s inherit_errexit 2>/dev/null || true

# Default-Werte
DRY=0
VERBOSE=0
EXPORT=0
ARCHES=""
LOCAL_SRC=""
LLAMA_DIR="third_party/go-llama.cpp"
BUILD_DIR="$LLAMA_DIR/build"

usage() {
  cat <<EOF
Usage: $(basename "$0") [OPTIONS]

Options:
  --arch <list>        Komma-separierte Ziel-Architekturen (z.B. amd64,arm64)
  --export             Drucke nur CGO-Flags (für scripts/build_everything.sh)
  --verbose            Zeige alle Befehle (set -x)
  --dry-run            Simuliere Aktionen, führe nichts aus
  --local-src <path>   Nutze lokalen go-llama.cpp Quellcode statt Clone
  -h, --help           Hilfe anzeigen
EOF
}

# -------------------------------------------------------------------
# Parameter parsen
# -------------------------------------------------------------------
while [[ $# -gt 0 ]]; do
  case $1 in
    -h|--help) usage; exit 0 ;;
    --dry-run) DRY=1 ;;
    --verbose) VERBOSE=1 ;;
    --export)  EXPORT=1 ;;
    --arch)    ARCHES=$2; shift ;;
    --local-src) LOCAL_SRC=$2; shift ;;
    *) echo "Unbekannte Option: $1" >&2; exit 1 ;;
  esac
  shift
done

[[ $VERBOSE -eq 1 ]] && set -x
ARCHES="${ARCHES//,/ }"

# Falls ARCHES nicht gesetzt, aus Host-Maschine ableiten
if [[ -z "$ARCHES" ]]; then
  case $(uname -m) in
    x86_64) ARCHES="amd64" ;;
    aarch64|arm64) ARCHES="arm64" ;;
    *) ARCHES="amd64" ;;
  esac
fi

# -------------------------------------------------------------------
# EXPORT-Modus: nur CGO-Flags zurückgeben
# -------------------------------------------------------------------
if (( EXPORT )); then
  root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
  inc="$root/$LLAMA_DIR/llama.cpp"
  cat <<EOF
# CGO-CFLAGS / CXXFLAGS
export CGO_CFLAGS="-I${inc} -I${inc}/include -I${inc}/common"
export CGO_CXXFLAGS="\${CGO_CFLAGS}"
# CGO_LDFLAGS wird arch-spezifisch von build_everything gesetzt
EOF
  exit 0
fi

# -------------------------------------------------------------------
# Validierung: llama.cpp Submodule muss da sein
# -------------------------------------------------------------------
if [[ ! -d "$LLAMA_DIR/llama.cpp" ]] || [[ ! -f "$LLAMA_DIR/llama.cpp/CMakeLists.txt" ]]; then
  echo "❌ Error: '$LLAMA_DIR/llama.cpp' fehlt oder unvollständig." >&2
  echo "   Führe: git submodule update --init third_party/llama.cpp" >&2
  exit 1
fi

# -------------------------------------------------------------------
# Falls LOCAL_SRC übergeben, kopieren statt clonen
# -------------------------------------------------------------------
if [[ -n "$LOCAL_SRC" ]]; then
  if [[ ! -d "$LOCAL_SRC" ]]; then
    echo "❌ Lokal angegebener Ordner '$LOCAL_SRC' existiert nicht." >&2
    exit 1
  fi
  if (( DRY )); then
    echo "+ rm -rf $LLAMA_DIR && cp -a $LOCAL_SRC $LLAMA_DIR"
  else
    rm -rf "$LLAMA_DIR"
    cp -a "$LOCAL_SRC" "$LLAMA_DIR"
  fi
fi

# -------------------------------------------------------------------
# Clone go-llama.cpp, wenn noch nicht vorhanden
# -------------------------------------------------------------------
if [[ ! -f "$LLAMA_DIR/go.mod" ]]; then
  echo "▶ Cloning go-llama.cpp into $LLAMA_DIR"
  if (( DRY )); then
    echo "+ git clone --depth=1 --branch cuda-patch https://github.com/mfahsold/go-llama.cpp.git $LLAMA_DIR"
  else
    rm -rf "$LLAMA_DIR"
    git clone --depth=1 --branch cuda-patch https://github.com/mfahsold/go-llama.cpp.git "$LLAMA_DIR"
  fi
fi

# init & update llama.cpp submodule
git -C "$LLAMA_DIR" submodule update --init --depth=1

# -------------------------------------------------------------------
# Patches anwenden
# -------------------------------------------------------------------
apply_cuda_patch() {
  local patch_file="patches/1902-cuda.patch"
  echo "▶ Applying CUDA patch"
  if (( DRY )); then
    echo "+ git -C $LLAMA_DIR/llama.cpp apply --ignore-whitespace -p1 $patch_file || true"
  else
    git -C "$LLAMA_DIR/llama.cpp" apply --ignore-whitespace -p1 "$patch_file" || true
  fi
  touch "$LLAMA_DIR/prepare"
}

# -------------------------------------------------------------------
# Architektur-spezifischer Build
# -------------------------------------------------------------------
need_rebuild() {
  local lib=$1 magic=$2
  [[ ! -f $lib ]] && return 0
  if command -v file &>/dev/null; then
    file "$lib" | grep -q "$magic" && return 1
  fi
  return 0
}

build_arch() {
  local arch=$1 CC CXX EXTRA
  case $arch in
    amd64) CC=cc;        CXX=g++;                   EXTRA=() ;;
    arm64) CC=aarch64-linux-gnu-gcc; CXX=aarch64-linux-gnu-g++; EXTRA=(
      LLAMA_NO_SIMD=1
      CMAKE_ARGS="-DLLAMA_NO_SIMD=ON -DLLAMA_NATIVE=OFF -DLLAMA_AVX=OFF \
                  -DLLAMA_FMA=OFF -DLLAMA_AVX2=OFF -DLLAMA_F16C=OFF"
    ) ;;
    *) echo "‼️ Unsupported arch: $arch"; exit 1 ;;
  esac

  echo "▶ Building libbinding.a for $arch"
  if (( DRY )); then
    echo "+ (cd $LLAMA_DIR && make clean NO_CUDA=1 CC=$CC CXX=$CXX ${EXTRA[*]})"
    echo "+ (cd $LLAMA_DIR && make libbinding.a NO_CUDA=1 CC=$CC CXX=$CXX ${EXTRA[*]})"
    echo "+ mv $LLAMA_DIR/libbinding.a $BUILD_DIR/$arch/"
    return 0
  fi

  apply_cuda_patch
  mkdir -p "$BUILD_DIR/$arch"
  (
    cd "$LLAMA_DIR"
    make clean NO_CUDA=1 CC="$CC" CXX="$CXX" "${EXTRA[@]}" || true
    make libbinding.a NO_CUDA=1 CC="$CC" CXX="$CXX" "${EXTRA[@]}"
    mv -f libbinding.a "$BUILD_DIR/$arch/"
  )
  echo "✅ Finished $arch build"
}

# -------------------------------------------------------------------
# Für jede gewünschte Architektur bauen, falls nötig
# -------------------------------------------------------------------
for arch in $ARCHES; do
  magic="${arch/amd64/Intel 80386}"
  magic="${magic/arm64/aarch64}"
  lib="$BUILD_DIR/$arch/libbinding.a"
  if need_rebuild "$lib" "$magic"; then
    build_arch "$arch"
  fi
done

echo "🎉 libbinding.a ready (paths: $BUILD_DIR/{${ARCHES// /,}})"
