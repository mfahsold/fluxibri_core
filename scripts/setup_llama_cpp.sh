#!/usr/bin/env bash
# ╭──────────────────────────────────────────────────────────────────────────────╮
# │  go-llama.cpp Helper                                                        │
# │  – baut libbinding.a für amd64 & arm64                                       │
# │  – legt Artefakte in third_party/go-llama.cpp/build/$arch/                   │
# │  – bei  --export  schreibt es die korrekten CGO-Flags                        │
# ╰──────────────────────────────────────────────────────────────────────────────╯
set -Eeuo pipefail
trap 'echo "❌ setup_llama_cpp failed at line $LINENO" >&2; exit 1' ERR

# ─── Konstanten ────────────────────────────────────────────────────────────────
if [[ -z ${GOARCH:-} ]]; then
  # go env liefert die Host-Architektur (meist amd64)
  GOARCH="$(go env GOARCH 2>/dev/null || echo amd64)"
fi
LLAMA_DIR="third_party/go-llama.cpp"
BUILD_DIR="$LLAMA_DIR/build"
SUBMODULE_URL="github.com/go-skynet/go-llama.cpp"

# ─── Nur Variablen exportieren? ────────────────────────────────────────────────
if [[ ${1:-} == "--export" ]]; then
  # Fallback: falls der Aufrufer GOARCH noch nicht definiert hat
  : "${GOARCH:=$(go env GOARCH)}"

  cat <<EOF
export CGO_CFLAGS="-I$(pwd)/$LLAMA_DIR/llama.cpp"
export CGO_CXXFLAGS="\$CGO_CFLAGS"
export CGO_LDFLAGS="-L$(pwd)/$BUILD_DIR/\${GOARCH} -lbinding"
EOF
  exit 0
fi

echo "🔧 preparing go-llama.cpp in $LLAMA_DIR"

# ─── Submodul initialisieren / aktualisieren ───────────────────────────────────
git submodule update --init --depth=1 "$LLAMA_DIR"

# Upstream-Modul in go.mod lokal ersetzen
go mod edit -replace="$SUBMODULE_URL=./$LLAMA_DIR"

# ─── Helper: libbinding für eine Architektur bauen ─────────────────────────────
build_binding() {
  local arch=$1 cc cxx
  case $arch in
    amd64) cc=cc;                    cxx=g++ ;;
    arm64) cc=aarch64-linux-gnu-gcc; cxx=aarch64-linux-gnu-g++ ;;
    *)     echo "‼️  unsupported arch '$arch' – skipped" >&2; return ;;
  esac

  echo "🔨 building libbinding.a for $arch"
  (
    cd "$LLAMA_DIR"
    make clean libbinding.a NO_CUDA=1 CC="$cc" CXX="$cxx"
  )
  mkdir -p "$BUILD_DIR/$arch"
  mv -f "$LLAMA_DIR/libbinding.a" "$BUILD_DIR/$arch/"
}

# ─── Erforderliche Architekturen aus KO_PLATFORMS ermitteln ────────────────────
IFS=',' read -ra plats <<< "${KO_PLATFORMS:-linux/amd64}"
for p in "${plats[@]}"; do
  arch=${p#linux/}
  if [[ ! -f "$BUILD_DIR/$arch/libbinding.a" ]]; then
    build_binding "$arch"
  else
    echo "✅ libbinding.a for $arch already present"
  fi
done

echo "✅ go-llama.cpp ready – libs in $BUILD_DIR/*"
