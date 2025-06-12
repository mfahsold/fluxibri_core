#!/usr/bin/env bash
# -----------------------------------------------------------------------------
#  scripts/setup_llama_cpp.sh
#
#  Macht das go-llama.cpp-Submodul startklar für den CGO-Build:
#    1) Holt das Submodul, wenn nötig
#    2) (Optional) Checkt einen bestimmten Tag/Branch aus
#    3) Sorgt dafür, dass Go den lokalen Code nutzt
#    4) Wendet einmalig einen CUDA-Patch an (still, ohne Rückfragen)
#    5) Baut libbinding.a – und überspringt dabei interne Patch-Schritte
# -----------------------------------------------------------------------------
set -euo pipefail
trap 'echo "❌ Fehler in Zeile $LINENO: $BASH_COMMAND" >&2' ERR

# Wo liegt das Submodul und wie heißt der Import-Pfad im Code?
MODULE_DIR="third_party/go-llama.cpp"
MODULE_IMPORT="github.com/go-skynet/go-llama.cpp"

echo "🔧 richte go-llama.cpp in ${MODULE_DIR} ein …"

# 1) Submodul initialisieren (nur beim ersten Mal)
if [[ ! -d "${MODULE_DIR}/.git" ]]; then
  echo "→ Git-Submodul holen…"
  git submodule update --init "${MODULE_DIR}"
else
  echo "→ Submodul bereits da, überspringe…"
fi

# 2) Optional: LLAMA_REF setzen, wenn eine Umgebungsvariable übergeben wurde
if [[ -n "${LLAMA_REF:-}" ]]; then
  echo "→ wechsle zu ${LLAMA_REF} im Submodul…"
  git -C "${MODULE_DIR}" fetch origin --tags
  git -C "${MODULE_DIR}" checkout "${LLAMA_REF}"
else
  echo "→ verwende aktuellen Stand des Submoduls"
fi

# 3) go.mod anpassen, damit Go den lokalen Ordner statt Remote nimmt
echo "→ go.mod: ersetze ${MODULE_IMPORT} durch ./${MODULE_DIR}"
go mod edit -replace "${MODULE_IMPORT}=./${MODULE_DIR}"
go mod tidy

# 4) Patch anwenden
if [[ -n "$PATCH_PATH" && ! -f "${MODULE_DIR}/.patched" ]]; then
  echo "→ Applying CUDA patch…"
  patch -d "${MODULE_DIR}/llama.cpp" -p1 --batch -s < "$PATCH_PATH" \
    && touch "${MODULE_DIR}/.patched" \
    || echo "   ⚠️ Patch hunks skipped (evtl. schon angewendet)"
else
  echo "→ No CUDA patch needed"
fi

# 5) statische Bibliothek bauen, interne Patch-Routine überspringen
echo "→ baue libbinding.a (NO_CUDA=1)"
export CGO_CFLAGS="-I./${MODULE_DIR}/llama.cpp"
export CGO_CXXFLAGS="$CGO_CFLAGS"
export CGO_LDFLAGS="-L./${MODULE_DIR}/build -lbinding"
make -C "$MODULE_DIR" NO_CUDA=1

echo "✅ fertig: llama.cpp ist einsatzbereit"
