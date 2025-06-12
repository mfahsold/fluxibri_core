#!/usr/bin/env bash
# -----------------------------------------------------------------------------
#  scripts/setup_llama_cpp.sh  –  bereitet das Fork-Submodul für CGO vor
# -----------------------------------------------------------------------------
set -Eeuo pipefail
trap 'echo "❌ llama.cpp setup failed at $LINENO → $BASH_COMMAND" >&2' ERR

MODULE_DIR="third_party/go-llama.cpp"
MODULE_IMPORT="github.com/go-skynet/go-llama.cpp"

echo "🔧 richte go-llama.cpp in ${MODULE_DIR} ein …"

# 1 Submodul holen
[[ -d "${MODULE_DIR}/.git" ]] || git submodule update --init "$MODULE_DIR"

# 2 (optional) Referenz wechseln
if [[ -n "${LLAMA_REF:-}" ]]; then
  git -C "$MODULE_DIR" fetch origin --tags
  git -C "$MODULE_DIR" checkout "$LLAMA_REF"
fi

# 3 replace-Eintrag
go mod edit -replace "${MODULE_IMPORT}=./${MODULE_DIR}"
go mod tidy

# 4 CUDA-Patch (wenn vorhanden)
PATCH_PATH=$(ls "$MODULE_DIR"/patches/*cuda*.patch 2>/dev/null | head -n1 || true)
if [[ -n "$PATCH_PATH" && ! -f "$MODULE_DIR/.patched" ]]; then
  patch -d "$MODULE_DIR/llama.cpp" -p1 --batch -s <"$PATCH_PATH" || true
  touch "$MODULE_DIR/.patched"
fi

# 5 Bibliothek **gezielt** bauen
echo "→ compiling libbinding.a"
make -C "$MODULE_DIR" libbinding.a

# 6 CGO-Umgebung für nachfolgende Builds
export CGO_CFLAGS="-I${PWD}/${MODULE_DIR}/llama.cpp"
export CGO_CXXFLAGS="$CGO_CFLAGS"
export CGO_LDFLAGS="-L${PWD}/${MODULE_DIR} -lbinding"
echo "CGO_LDFLAGS=$CGO_LDFLAGS"

echo "✅ llama.cpp einsatzbereit (Archiv vorhanden)"
