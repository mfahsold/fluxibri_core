#!/usr/bin/env bash
# =============================================================================
# archive_legacy_code.sh - Archive legacy v1 components to clean up for v2
# =============================================================================
# This script moves legacy llama.cpp CGO components and old deployment
# configs to the archive/ directory to focus the repo on v2 stack.
#
# Usage:
#   ./scripts/archive_legacy_code.sh [--dry-run]
#
# =============================================================================

set -euo pipefail

DRY_RUN=false
if [[ "${1:-}" == "--dry-run" ]]; then
    DRY_RUN=true
    echo "🔍 DRY RUN MODE - No changes will be made"
fi

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$REPO_ROOT"

ARCHIVE_BASE="archive/legacy_v1_cleanup_$(date +%Y%m%d)"

log_info() {
    echo -e "\e[32m[INFO]\e[0m $*"
}

log_warn() {
    echo -e "\e[33m[WARN]\e[0m $*"
}

archive_item() {
    local src="$1"
    local category="$2"
    local dest="$ARCHIVE_BASE/$category/$(basename "$src")"

    if [[ ! -e "$src" ]]; then
        log_warn "Skipping $src (doesn't exist)"
        return
    fi

    if [[ "$DRY_RUN" == "true" ]]; then
        echo "  [DRY-RUN] Would move: $src -> $dest"
        return
    fi

    mkdir -p "$(dirname "$dest")"
    git mv "$src" "$dest" 2>/dev/null || mv "$src" "$dest"
    log_info "Archived: $src -> $dest"
}

create_readme() {
    local category="$1"
    local description="$2"
    local readme="$ARCHIVE_BASE/$category/README.md"

    if [[ "$DRY_RUN" == "true" ]]; then
        echo "  [DRY-RUN] Would create README: $readme"
        return
    fi

    mkdir -p "$(dirname "$readme")"
    cat > "$readme" <<EOF
# $category - Archived Legacy Code

**Archived:** $(date +%Y-%m-%d)
**Reason:** Migration to Fluxibri v2 stack

## Description

$description

## What Was Archived

EOF

    # List archived files
    if [[ -d "$ARCHIVE_BASE/$category" ]]; then
        find "$ARCHIVE_BASE/$category" -type f -o -type d | sed "s|$ARCHIVE_BASE/$category/|  - |" >> "$readme"
    fi

    log_info "Created README: $readme"
}

echo "╔══════════════════════════════════════════════════════════════╗"
echo "║     Fluxibri v1 Legacy Code Archiving                       ║"
echo "╚══════════════════════════════════════════════════════════════╝"
echo ""

# =============================================================================
# 1. Archive llama.cpp CGO Components
# =============================================================================

log_info "1. Archiving llama.cpp CGO components..."

archive_item "pkg/llm_service" "llamacpp"
archive_item "pkg/simpleworker" "llamacpp"
archive_item "pkg/backends/llamacpp" "llamacpp"
archive_item "pkg/worker/backend_adapter" "llamacpp"

# Archive llama-related tests
archive_item "tests/check_llama_env_test.go" "llamacpp"
archive_item "tests/llama_env.go" "llamacpp"
archive_item "tests/llama_flags_cmd_test.go" "llamacpp"
archive_item "tests/setup_llama_deps_test.go" "llamacpp"
archive_item "tests/worker_integration_harness_test.go" "llamacpp"
archive_item "tests/check_llama_env_all_test.go" "llamacpp"

create_readme "llamacpp" "llama.cpp CGO bindings, workers, and related infrastructure. Replaced by Exo distributed inference in v2."

# =============================================================================
# 2. Archive Legacy Scripts
# =============================================================================

log_info "2. Archiving legacy scripts..."

archive_item "scripts/generate/generate_llama_pkgconfig.sh" "scripts"
archive_item "scripts/setup/setup_worker_node.sh" "scripts"
archive_item "scripts/setup/setup_coordinator_multinode.sh" "scripts"

# Archive quickstart if it's llama.cpp specific
if grep -q "llama.cpp" scripts/quickstart.sh 2>/dev/null; then
    archive_item "scripts/quickstart.sh" "scripts"
    archive_item "scripts/quickstart" "scripts"
fi

create_readme "scripts" "Legacy setup and generation scripts for llama.cpp workers and CGO builds."

# =============================================================================
# 3. Archive Legacy Deployment Configs
# =============================================================================

log_info "3. Archiving legacy deployment configs..."

# Keep docker-compose for local dev, but archive helm
if [[ -d "deploy/helm" ]]; then
    archive_item "deploy/helm" "deployment"
fi

# Archive old compose files if they're worker-specific
if [[ -d "deploy/compose" ]]; then
    for f in deploy/compose/docker-compose.worker*.yml deploy/compose/docker-compose.multinode.yml; do
        [[ -e "$f" ]] && archive_item "$f" "deployment"
    done
fi

create_readme "deployment" "Legacy Helm charts and worker-specific Docker Compose configurations. Replaced by K3s manifests in v2."

# =============================================================================
# 4. Archive Legacy Documentation
# =============================================================================

log_info "4. Archiving outdated documentation..."

# Archive hybrid worker docs
archive_item "docs/2_how-to/deploy/HYBRID_WORKER_README.md" "docs"
archive_item "docs/2_how-to/deploy/HYBRID_WORKER_TESTING_GUIDE.md" "docs"
archive_item "docs/2_how-to/deploy/Fluxibri_Axera_Hybrid_Worker.md" "docs"

# Archive LocalAI/llama.cpp setup docs
archive_item "docs/2_how-to/integrate/backend-selection.md" "docs"
archive_item "docs/2_how-to/deploy/setup-workflows.md" "docs"

create_readme "docs" "Documentation for llama.cpp CGO workers, hybrid worker setups, and legacy backend selection. No longer applicable in v2."

# =============================================================================
# 5. Summary
# =============================================================================

echo ""
echo "╔══════════════════════════════════════════════════════════════╗"
echo "║     Archiving Summary                                        ║"
echo "╚══════════════════════════════════════════════════════════════╝"
echo ""

if [[ "$DRY_RUN" == "true" ]]; then
    echo "DRY RUN - No files were actually moved"
    echo ""
    echo "To execute the archiving, run:"
    echo "  ./scripts/archive_legacy_code.sh"
else
    echo "✅ Legacy code archived to: $ARCHIVE_BASE"
    echo ""
    echo "Next steps:"
    echo "  1. Update Makefile to remove legacy targets"
    echo "  2. Update go.mod if packages were removed"
    echo "  3. Run 'make test' to verify v2 stack still works"
    echo "  4. Commit changes: git add . && git commit -m 'Archive legacy v1 code'"
fi

echo ""
