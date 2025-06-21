#!/usr/bin/env bash
# =============================================================================
# scripts/setup_llama_cpp.sh
#
# Lädt und baut die go-llama.cpp-Bindings für Fluxibri.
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
  --export             Drucke nur CGO-CFLAGS/CXXFLAGS und exit
  --verbose            Aktiviere set -x
  --dry-run            Simuliere Aktionen, führe nichts aus
  --local-src <path>   Nutze lokalen go-llama.cpp Quellcode statt Clone
  -h, --help           Hilfe anzeigen
EOF
}

# ── Argumente parsen ────────────────────────────────────────────────────────
while [[ $# -gt 0 ]]; do
  case $1 in
    --dry-run) DRY=1 ;;
    --verbose) VERBOSE=1 ;;
    --export)  EXPORT_ONLY=1 ;;
    --arch)
      if [[ -n ${2-} ]]; then
        IFS=, read -r -a ARCHES <<< "$2"
        shift
      else
        echo "❌ --arch erfordert eine Liste" >&2; exit 1
      fi
      ;;
    --local-src)
      if [[ -n ${2-} ]]; then
        LOCAL_SRC=$2; shift
      else
        echo "❌ --local-src erfordert einen Pfad" >&2; exit 1
      fi
      ;;
    -h|--help) usage; exit 0 ;;
    *) echo "❌ Unbekannte Option: $1" >&2; usage; exit 1 ;;
  esac
  shift
done
(( VERBOSE )) && set -x

# ── Standard-Archs setzen, falls nicht angegeben ─────────────────────────────
if (( ${#ARCHES[@]} == 0 )); then
  case "$(uname -m)" in
    x86_64) ARCHES=(amd64) ;;
    aarch64|arm64) ARCHES=(arm64) ;;
    *) ARCHES=(amd64) ;;
  esac
fi

# ── Export-Modus: nur CGO-Flags ausgeben ────────────────────────────────────
if (( EXPORT_ONLY )); then
  ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
  INC="$ROOT/$LLAMA_DIR/llama.cpp"
  cat <<EOF
# CGO-Flags für go-llama.cpp
export CGO_CFLAGS="-I${INC} -I${INC}/include -I${INC}/common"
export CGO_CXXFLAGS="\${CGO_CFLAGS}"
# CGO_LDFLAGS wird arch-spezifisch vom Build-Skript gesetzt
EOF
  exit 0
fi

# ── Validierung: llama.cpp-Submodul muss vorhanden sein ────────────────────
if [[ ! -d "$LLAMA_DIR/llama.cpp" ]] || [[ ! -f "$LLAMA_DIR/llama.cpp/CMakeLists.txt" ]]; then
  echo "❌ Fehlendes Submodul: $LLAMA_DIR/llama.cpp" >&2
  echo "   git submodule update --init --depth=1 third_party/llama.cpp" >&2
  exit 1
fi

# ── Lokale Quelle kopieren (optional) ──────────────────────────────────────
if [[ -n $LOCAL_SRC ]]; then
  if (( DRY )); then
    echo "+ rm -rf $LLAMA_DIR && cp -a $LOCAL_SRC $LLAMA_DIR"
  else
    rm -rf "$LLAMA_DIR"
    cp -a "$LOCAL_SRC" "$LLAMA_DIR"
  fi
fi

# ── Clone go-llama.cpp, falls fehlt ────────────────────────────────────────
if [[ ! -f "$LLAMA_DIR/go.mod" ]]; then
  echo "▶ Cloning go-llama.cpp into $LLAMA_DIR"
  if (( DRY )); then
    echo "+ git clone --depth=1 --branch cuda-patch https://github.com/mfahsold/go-llama.cpp.git $LLAMA_DIR"
  else
    rm -rf "$LLAMA_DIR"
    git clone --depth=1 --branch cuda-patch https://github.com/mfahsold/go-llama.cpp.git "$LLAMA_DIR"
  fi
fi

# ── llama.cpp-Submodul initialisieren ──────────────────────────────────────
git -C "$LLAMA_DIR" submodule update --init --depth=1 llama.cpp

# ── Funktion: CUDA-Patch anwenden ──────────────────────────────────────────
apply_cuda_patch() {
  local patch_file="patches/1902-cuda.patch"
  echo "▶ Wende CUDA-Patch an"
  if (( DRY )); then
    echo "+ git -C $LLAMA_DIR/llama.cpp apply --ignore-whitespace -p1 $patch_file || true"
  else
    git -C "$LLAMA_DIR/llama.cpp" apply --ignore-whitespace -p1 "$patch_file" || true
  fi
}

# ── Funktion: prüfen, ob Rebuild nötig ─────────────────────────────────────
need_rebuild() {
  local lib=$1 magic=$2
  [[ ! -f $lib ]] && return 0
  if command -v file &>/dev/null; then
    file "$lib" | grep -q "$magic" && return 1
  fi
  return 0
}

# ── Funktion: libbinding.a für eine Architektur bauen ─────────────────────
build_arch() {
  local arch=$1 CC CXX extras=()
  case "$arch" in
    amd64)
      CC=cc; CXX=g++;;
    arm64)
      CC=aarch64-linux-gnu-gcc; CXX=aarch64-linux-gnu-g++
      extras=(LLAMA_NO_SIMD=1 CMAKE_ARGS="-DLLAMA_NO_SIMD=ON -DLLAMA_AVX=OFF -DLLAMA_FMA=OFF")
      ;;
    *)
      echo "❌ Unsupported arch: $arch" >&2; exit 1
      ;;
  esac

  echo "▶ Baue libbinding.a für $arch"
  (( DRY )) && return

  apply_cuda_patch
  mkdir -p "$BUILD_DIR/$arch"
  pushd "$LLAMA_DIR" >/dev/null
    make clean NO_CUDA=1 CC="$CC" CXX="$CXX" "${extras[@]}" || true
    make libbinding.a NO_CUDA=1 CC="$CC" CXX="$CXX" "${extras[@]}"
    mv -f libbinding.a "$BUILD_DIR/$arch/"
  popd >/dev/null
}

# ── Loop: für jede Architektur prüfen & bauen ────────────────────────────
for arch in "${ARCHES[@]}"; do
  # Magic-String für 'file' prüfen
  magic=${arch/amd64/Intel 80386}
  magic=${magic/arm64/aarch64}
  lib="$BUILD_DIR/$arch/libbinding.a"

  if need_rebuild "$lib" "$magic"; then
    build_arch "$arch"
  else
    echo "✅ $arch lib up-to-date"
  fi
done

echo "🎉 Fertig: libbinding.a für [${ARCHES[*]}] bereit"
