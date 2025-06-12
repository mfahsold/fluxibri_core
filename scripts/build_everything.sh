#!/usr/bin/env bash
# -----------------------------------------------------------------------------
#  scripts/setup_llama_cpp.sh
#
#  Bereitet das lokale go-llama.cpp-Fork (ggml/llama Binding) für CGO-Builds vor.
#  – holt das Sub-Modul (falls nötig)
#  – sorgt per `go mod edit -replace` dafür, dass Go genau diesen lokalen Stand
#    benutzt (kein Netzwerk-Checkout mehr nötig)
#  – versucht optional den CUDA-Patch anzuwenden (wenn im Sub-Modul vorhanden)
#  – baut anschließend die statische libbinding.a, damit CGO sie linken kann
#
#  Vorteile gegenüber der alten Variante:
#    * kein fest verdrahteter Commit-SHA  ➜ weniger Wartungsaufwand
#    * funktioniert auch offline
#    * Patch-Pfad wird direkt aus dem Sub-Repo gelesen (nicht mehr aus GOPATH)
# -----------------------------------------------------------------------------
set -euo pipefail
trap 'echo "llama.cpp setup failed at line $LINENO: $BASH_COMMAND" >&2' ERR

MODULE_DIR="third_party/go-llama.cpp"
MODULE_IMPORT="github.com/go-skynet/go-llama.cpp"

echo "🔧  Preparing ${MODULE_IMPORT} in ${MODULE_DIR}"

# -----------------------------------------------------------------------------#
# 1. Sub-Modul sicherstellen
# -----------------------------------------------------------------------------#
if [[ ! -d "${MODULE_DIR}/.git" ]]; then
    echo "→ Initialisiere Git-Submodul …"
    git submodule update --init "${MODULE_DIR}"
else
    echo "→ Sub-Modul schon vorhanden – überspringe init"
fi

# Du willst immer den aktuell ausgecheckten HEAD des Forks benutzen.
# Optional kannst du hier einen Tag oder Branch angeben:
#   LLAMA_REF=refs/tags/v0.0.1 ./scripts/setup_llama_cpp.sh
if [[ -n "${LLAMA_REF:-}" ]]; then
    echo "→ Checkout ${LLAMA_REF}"
    git -C "${MODULE_DIR}" fetch origin
    git -C "${MODULE_DIR}" checkout "${LLAMA_REF}"
fi

# -----------------------------------------------------------------------------#
# 2. Go-Mod-Replace eintragen (damit das lokale Verzeichnis verwendet wird)
# -----------------------------------------------------------------------------#
echo "→ Füge go mod replace-Eintrag hinzu"
go mod edit -replace "${MODULE_IMPORT}=${MODULE_DIR}"
go mod tidy

# -----------------------------------------------------------------------------#
# 3. Optionalen CUDA-Patch aus dem Sub-Repo anwenden (falls vorhanden)
# -----------------------------------------------------------------------------#
PATCH_PATH="$(ls "${MODULE_DIR}"/patches/*cuda*.patch 2>/dev/null | head -n1 || true)"
if [[ -n "${PATCH_PATH}" && ! -f "${MODULE_DIR}/.patch_applied" ]]; then
    echo "→ Wende Patch $(basename "${PATCH_PATH}") an"
    patch -d "${MODULE_DIR}" -p1 < "${PATCH_PATH}"
    touch "${MODULE_DIR}/.patch_applied"
else
    echo "→ Kein Patch benötigt oder bereits angewendet"
fi

# -----------------------------------------------------------------------------#
# 4. Bibliothek bauen
# -----------------------------------------------------------------------------#
export CGO_CFLAGS="-I./${MODULE_DIR}"
export CGO_CXXFLAGS="${CGO_CFLAGS}"

echo "→ Starte make im Sub-Modul"
make -C "${MODULE_DIR}"

echo "✅  llama.cpp ready (using local module replace)"
