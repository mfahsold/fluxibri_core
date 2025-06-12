#!/usr/bin/env bash
# -----------------------------------------------------------------------------
#  scripts/setup_llama_cpp.sh
#
#  Bereitet das lokale go-llama.cpp-Submodul für CGO-Builds vor:
#    1. Submodul initialisieren, falls nötig
#    2. Optionalen LLAMA_REF (Tag/Branch) auschecken
#    3. go.mod –replace eintragen, damit Go lokal baut
#    4. (Optional) CUDA-Patch aus Submodul anwenden
#    5. libbinding.a via make kompilieren
#
#  Vorteile:
#    • Kein fest verdrahteter Commit-SHA mehr
#    • Funktioniert offline
#    • Patch wird direkt im Submodul gefunden und korrekt angewendet
# -----------------------------------------------------------------------------
set -euo pipefail
trap 'echo "❌ llama.cpp setup failed at line $LINENO: $BASH_COMMAND" >&2' ERR

MODULE_DIR="third_party/go-llama.cpp"
MODULE_IMPORT="github.com/go-skynet/go-llama.cpp"

echo "🔧 Preparing ${MODULE_IMPORT} → ${MODULE_DIR}"

# -----------------------------------------------------------------------------
# 1) Submodul sicherstellen
# -----------------------------------------------------------------------------
if [[ ! -d "${MODULE_DIR}/.git" ]]; then
    echo "→ Initializing Git submodule…"
    git submodule update --init "${MODULE_DIR}"
else
    echo "→ Submodule already initialized, skipping"
fi

# -----------------------------------------------------------------------------
# 2) Optional: spezifische Ref (Tag/Branch) auschecken
# -----------------------------------------------------------------------------
if [[ -n "${LLAMA_REF:-}" ]]; then
    echo "→ Checking out LLAMA_REF=${LLAMA_REF}"
    git -C "${MODULE_DIR}" fetch origin --tags
    git -C "${MODULE_DIR}" checkout "${LLAMA_REF}"
else
    echo "→ Using current HEAD of submodule"
fi

# -----------------------------------------------------------------------------
# 3) go.mod replace eintragen (lokaler Import-Pfad)
# -----------------------------------------------------------------------------
echo "→ Adding go.mod replace: ${MODULE_IMPORT} → ${MODULE_DIR}"
go mod edit -replace "${MODULE_IMPORT}=./${MODULE_DIR}"
go mod tidy

# -----------------------------------------------------------------------------
# 4) Optional: CUDA-Patch anwenden, falls vorhanden und noch nicht appliziert
# -----------------------------------------------------------------------------
PATCH_PATH="$(ls "${MODULE_DIR}/patches/"*cuda*.patch 2>/dev/null | head -n1 || true)"
if [[ -n "${PATCH_PATH}" && ! -f "${MODULE_DIR}/.patch_applied" ]]; then
    echo "→ Applying patch: $(basename "${PATCH_PATH}")"
    # Erst versuchen, im llama.cpp-Unterordner die Pfade zu matchen
    if patch -d "${MODULE_DIR}/llama.cpp" -p1 < "${PATCH_PATH}"; then
        echo "   • Patch applied in llama.cpp/"
    # Fallback: Strip-Level 2 am Modul-Root
    elif patch -d "${MODULE_DIR}" -p2 < "${PATCH_PATH}"; then
        echo "   • Patch applied at module root"
    else
        echo "❌ Failed to apply patch" >&2
        exit 1
    fi
    # Markierung setzen, damit wir den Patch nicht erneut einspielen
    touch "${MODULE_DIR}/.patch_applied"
else
    echo "→ No CUDA patch needed or already applied"
fi

# -----------------------------------------------------------------------------
# 5) libbinding.a bauen
# -----------------------------------------------------------------------------
echo "→ Building static binding library"
export CGO_CFLAGS="-I./${MODULE_DIR}/llama.cpp"
export CGO_CXXFLAGS="${CGO_CFLAGS}"
export CGO_LDFLAGS="-L./${MODULE_DIR}/build -lbinding"

# Run make in submodule – erzeugt libbinding.a im build-Verzeichnis
make -C "${MODULE_DIR}"

echo "✅  llama.cpp ready (using local module replace)"
