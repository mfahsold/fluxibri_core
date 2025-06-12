#!/usr/bin/env bash
# -----------------------------------------------------------------------------
# scripts/setup_llama_cpp.sh
#
#  Macht das go-llama.cpp-Submodul startklar für CGO-Builds
# -----------------------------------------------------------------------------
set -euo pipefail
trap 'echo "❌ Fehler in Zeile $LINENO: $BASH_COMMAND" >&2' ERR

MODULE_DIR="third_party/go-llama.cpp"
MODULE_IMPORT="github.com/go-skynet/go-llama.cpp"

echo "🔧 richte go-llama.cpp in ${MODULE_DIR} ein …"

# 1) Submodul initialisieren
if [[ ! -d "${MODULE_DIR}/.git" ]]; then
  echo "→ Git-Submodul holen…"
  git submodule update --init "${MODULE_DIR}"
else
  echo "→ Submodul bereits vorhanden"
fi

# 2) Optionaler Checkout
if [[ -n "${LLAMA_REF:-}" ]]; then
  echo "→ wechsle zu ${LLAMA_REF}"
  git -C "${MODULE_DIR}" fetch origin --tags
  git -C "${MODULE_DIR}" checkout "${LLAMA_REF}"
fi

# 3) Lokales Replace eintragen
echo "→ go.mod: ersetze ${MODULE_IMPORT} → ./${MODULE_DIR}"
go mod edit -replace "${MODULE_IMPORT}=./${MODULE_DIR}"
go mod tidy

# 4) CUDA-Patch suchen & (max. einmal) anwenden
PATCH_PATH="$(ls "${MODULE_DIR}/patches/"*cuda*.patch 2>/dev/null | head -n1 || true)"
if [[ -n "$PATCH_PATH" && ! -f "${MODULE_DIR}/.patched" ]]; then
  echo "→ wende CUDA-Patch $(basename "$PATCH_PATH") an …"
  patch -d "${MODULE_DIR}/llama.cpp" -p1 --batch -s < "$PATCH_PATH" || true
  touch "${MODULE_DIR}/.patched"
else
  echo "→ Kein Patch nötig oder bereits angewendet"
fi

# 5) libbinding.a bauen
echo "→ baue libbinding.a (NO_CUDA=1)"
export CGO_CFLAGS="-I./${MODULE_DIR}/llama.cpp"
export CGO_CXXFLAGS="$CGO_CFLAGS"
export CGO_LDFLAGS="-L./${MODULE_DIR}/build -lbinding"

make -C "$MODULE_DIR" NO_CUDA=1

echo "✅ fertig: llama.cpp einsatzbereit"
