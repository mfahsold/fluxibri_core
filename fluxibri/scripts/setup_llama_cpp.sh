#!/usr/bin/env bash
# ----------------------------------------------------------------------------
#  Build (or reuse) libbinding.a from third_party/go-llama.cpp
#
#  • Auf dem Host direkt ausführen (baut Bibliothek + setzt Variablen optional)
#  • Im ko-Container via source <(scripts/setup_llama_cpp.sh --export) 
#    nur CGO-Variablen exportieren (kein Neu-Bauen).
# ----------------------------------------------------------------------------

set -Eeuo pipefail
trap 'echo "❌ llama-setup failed @ $LINENO" >&2; exit 1' ERR

LLAMA_DIR="third_party/go-llama.cpp"
BUILD_DIR="$LLAMA_DIR/build"

# --export  ⇒  nur CGO-Variablen ausgeben, keine Kompilierung
if [[ ${1:-} == "--export" ]]; then
  if [[ -n ${KO_DATA_PATH:-} ]]; then   # Erkennung: läuft im ko-Container
    prefix="/ko_app/src/github.com/mfahsold/llm_local"
  else                                  # läuft auf dem Host
    prefix="$(pwd)"
  fi
  inc="${prefix}/third_party/go-llama.cpp/llama.cpp"
  export CGO_CFLAGS="-I${inc}"
  export CGO_CXXFLAGS="${CGO_CFLAGS}"
  # LDFLAGS werden pro Arch in .ko.yaml oder vom Host gesetzt (siehe BUILD_DIR)
  : "${CGO_LDFLAGS:=}"
  exit 0
fi

echo "🔧 preparing go-llama.cpp"

<<<<<<< HEAD
# 1) Submodul initialisieren/aktualisieren (holt Wrapper + internes llama.cpp)
git submodule update --init --recursive --depth=1 "$LLAMA_DIR"
=======
# 1) Submodule initialisieren (tiefe Klon reicht)
# git submodule update --init --depth=1 "$LLAMA_DIR"
>>>>>>> 9ae9708 (rebase)

# 2) Go-Modul lokalen Pfad zuweisen (Replace in go.mod für go-llama.cpp)
go mod edit -replace=github.com/go-skynet/go-llama.cpp="./$LLAMA_DIR"

# Hilfsfunktionen 
needs_rebuild() {
  local lib="$1" magic="$2"
  [[ ! -f "$lib" ]] || ! file "$lib" | grep -q "$magic"
}

build_one() {
  local arch="$1" cc cxx
  case "$arch" in
    amd64) cc="cc";                      cxx="g++"  ;; 
    arm64) cc="aarch64-linux-gnu-gcc";   cxx="aarch64-linux-gnu-g++" ;;
    *) echo "‼️ unsupported arch $arch" >&2; return ;;
  esac
  echo "🔨 (re)building libbinding.a for $arch"
  (
    cd "$LLAMA_DIR"
    # Clean aufrufen, aber Fehler ignorieren, falls nicht definiert
    make clean NO_CUDA=1 CC="$cc" CXX="$cxx" || echo "ℹ️  'clean' nicht vorhanden, überspringe Clean-Schritt"
    make libbinding.a NO_CUDA=1 CC="$cc" CXX="$cxx"
  )
  mkdir -p "$BUILD_DIR/$arch"
  mv -f "$LLAMA_DIR/libbinding.a" "$BUILD_DIR/$arch/"
}

# Build-Matrix  (nur amd64; arm64 vorerst deaktiviert)
for spec in "amd64:Intel 80386"; do
  IFS=":" read -r arch magic <<< "$spec"
  lib="$BUILD_DIR/$arch/libbinding.a"
  if needs_rebuild "$lib" "$magic"; then
    build_one "$arch"
  else
    echo "✅ $arch-library already up-to-date"
  fi
done
