#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2025 The Fluxibri Authors
#
# SPDX-License-Identifier: AGPL-3.0-or-later

set -euo pipefail

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
CYAN='\033[0;36m'
NC='\033[0m' # No Color

# Configuration
REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
CTX_DIR="${REPO_ROOT}/context_builder"
REBUILD=0
VERBOSE=0
DRY_RUN=0

# Usage information
usage() {
    cat <<EOF
Usage: $(basename "$0") [OPTIONS]

Delete all Warp-Core artifacts to force a fresh rebuild.

OPTIONS:
    -r, --rebuild       Rebuild context after cleanup
    -v, --verbose       Show verbose output
    -n, --dry-run       Show what would be deleted without removing files
    -h, --help          Show this help message

EXAMPLES:
    # Just delete artifacts:
    ./scripts/reset_warp_core.sh

    # Delete and rebuild immediately:
    ./scripts/reset_warp_core.sh --rebuild

    # Verbose mode with rebuild:
    ./scripts/reset_warp_core.sh -v -r
EOF
    exit 0
}

# Parse command-line arguments
while [[ $# -gt 0 ]]; do
    case $1 in
        -r|--rebuild)
            REBUILD=1
            shift
            ;;
        -v|--verbose)
            VERBOSE=1
            shift
            ;;
        -n|--dry-run)
            DRY_RUN=1
            shift
            ;;
        -h|--help)
            usage
            ;;
        *)
            echo -e "${RED}Error: Unknown option: $1${NC}"
            usage
            ;;
    esac
done

# Logging functions
info() {
    echo -e "${BLUE}ℹ${NC} $*"
}

success() {
    echo -e "${GREEN}✓${NC} $*"
}

warn() {
    echo -e "${YELLOW}⚠${NC} $*"
}

error() {
    echo -e "${RED}✗${NC} $*" >&2
}

verbose() {
    if [[ $VERBOSE -eq 1 ]]; then
        echo -e "${CYAN}→${NC} $*"
    fi
}

# Check if context_builder directory exists
if [[ ! -d "$CTX_DIR" ]]; then
    error "Directory not found: $CTX_DIR"
    exit 1
fi

info "Resetting Warp-Core artifacts in: $CTX_DIR"
echo

# Find and count artifacts
declare -a artifacts=(
    "*.warp.gob"
    "*.warp.mp4"
    "*.warp.warp.mp4"
    "*_segments"
    "*.y_index"
    "*.y_index.ivf"
    "*.y_index.pq"
    "llama_index.json"  # Also clean old index files
)

total_size=0
total_files=0
human_size=""
declare -a found_files=()

for pattern in "${artifacts[@]}"; do
    while IFS= read -r -d '' file; do
        if [[ -f "$file" ]] || [[ -d "$file" ]]; then
            size=$(du -sb "$file" 2>/dev/null | cut -f1 || echo 0)
            total_size=$((total_size + size))
            total_files=$((total_files + 1))
            found_files+=("$file")
            verbose "Found: $(basename "$file") ($(numfmt --to=iec-i --suffix=B "$size" 2>/dev/null || echo "${size}B"))"
        fi
    done < <(find "$CTX_DIR" -maxdepth 1 -name "$pattern" -print0 2>/dev/null || true)
done

if [[ $total_files -eq 0 ]]; then
    warn "No Warp-Core artifacts found. Already clean?"
    echo
else
    human_size=$(numfmt --to=iec-i --suffix=B "$total_size" 2>/dev/null || echo "${total_size} bytes")
    info "Found ${CYAN}${total_files}${NC} artifacts totaling ${CYAN}${human_size}${NC}"
    echo
fi

# Delete artifacts
info "Deleting artifacts..."

deleted=0
if [[ $DRY_RUN -eq 1 ]]; then
    for file in "${found_files[@]}"; do
        verbose "Would delete: $(basename "$file")"
    done
    if [[ $total_files -gt 0 ]]; then
        success "Dry run complete - would delete ${total_files} artifacts totaling ${human_size}"
    else
        success "Dry run complete - no artifacts to delete"
    fi
    echo
    info "Skipping verification and rebuild because dry run mode is enabled"
    exit 0
fi

for file in "${found_files[@]}"; do
    if [[ -f "$file" ]] || [[ -d "$file" ]]; then
        verbose "Deleting: $(basename "$file")"
        rm -rf "$file"
        deleted=$((deleted + 1))
    fi
done

if [[ $deleted -gt 0 ]]; then
    success "Deleted ${deleted} artifacts"
else
    success "No artifacts to delete"
fi

echo

# Verify cleanup
remaining=0
for pattern in "${artifacts[@]}"; do
    count=$(find "$CTX_DIR" -maxdepth 1 -name "$pattern" 2>/dev/null | wc -l)
    remaining=$((remaining + count))
done

if [[ $remaining -gt 0 ]]; then
    warn "Warning: ${remaining} artifacts still present after cleanup"
    exit 1
else
    success "Cleanup complete - all Warp-Core artifacts removed"
fi

# Rebuild if requested
if [[ $REBUILD -eq 1 ]]; then
    echo
    info "Rebuilding context with metadata extraction..."
    echo

    if [[ -x "${REPO_ROOT}/build/context_builder" ]]; then
        BUILDER="${REPO_ROOT}/build/context_builder"
    elif [[ -x "${REPO_ROOT}/context_builder" ]]; then
        BUILDER="${REPO_ROOT}/context_builder"
    else
        error "context_builder binary not found. Build it first:"
        echo "  cd ${REPO_ROOT}"
        echo "  make build-context-builder"
        exit 1
    fi

    verbose "Using builder: $BUILDER"

    # Run context builder
    if "$BUILDER"; then
        echo
        success "Context rebuilt successfully!"
        echo
        info "New artifacts:"
        find "$CTX_DIR" -maxdepth 1 \( -name "*.warp.gob" -o -name "*.warp.mp4" -o -name "*_segments" -o -name "*.y_index*" \) -exec ls -lh {} \; 2>/dev/null | while read -r line; do
            verbose "  $line"
        done
    else
        error "Context build failed"
        exit 1
    fi
fi

echo
info "Done! You can now test with:"
echo "  ${CYAN}./fluxibri ask 'test query'${NC}"
