#!/bin/bash

# Documentation Consolidation Script
# Moves obsolete status docs to docs/7_archive/ with date suffixes
# Keeps canonical docs in root

set -e  # Exit on error

REPO_ROOT=$(cd "$(dirname "$0")/.." && pwd)
ARCHIVE_DIR="$REPO_ROOT/docs/7_archive"

echo "📚 Starting documentation consolidation..."
echo "Archive directory: $ARCHIVE_DIR"
echo ""

# Ensure archive directory exists
mkdir -p "$ARCHIVE_DIR"

# Array of files to archive (with new names)
declare -a FILES_TO_ARCHIVE=(
    "DOCUMENTATION_CONSOLIDATION_PLAN.md:DOCUMENTATION_CONSOLIDATION_PLAN_2026-01-06.md"
    "DOCUMENTATION_CONSOLIDATION_COMPLETE.md:DOCUMENTATION_CONSOLIDATION_COMPLETE_2026-01-07.md"
    "PRIORITY_2_COMPLETION_SUMMARY.md:PRIORITY_2_COMPLETION_SUMMARY_2026-01-07.md"
    "SESSION_2026_01_07_SUMMARY.md:SESSION_2026_01_07_SUMMARY_2026-01-07.md"
    "DEVELOPER_FEEDBACK_RESOLUTION_2026-01-07.md:DEVELOPER_FEEDBACK_RESOLUTION_2026-01-07.md"
    "PHASE_2B_IMPLEMENTATION_COMPLETE.md:PHASE_2B_IMPLEMENTATION_COMPLETE_2026-01-07.md"
    "MCP_SEARXNG_INTEGRATION_SUCCESS.md:MCP_SEARXNG_INTEGRATION_SUCCESS_2026-01-06.md"
    "MCP_SEARXNG_NAMESPACE_MIGRATION_SUCCESS.md:MCP_SEARXNG_NAMESPACE_MIGRATION_SUCCESS_2026-01-07.md"
    "SECRETS_CLEANUP_ACTION_PLAN.md:SECRETS_CLEANUP_ACTION_PLAN_2026-01-07.md"
    "README_STATUS.md:README_STATUS_2026-01-07.md"
    "DETAILED_DISK_WASTE_ANALYSIS.md:DETAILED_DISK_WASTE_ANALYSIS_2026-01-07.md"
    "GIT_COMMIT_MESSAGE.md:GIT_COMMIT_MESSAGE_2026-01-07.md"
)

# Move files with renaming
for item in "${FILES_TO_ARCHIVE[@]}"; do
    IFS=':' read -r source dest <<< "$item"
    source_path="$REPO_ROOT/$source"
    dest_path="$ARCHIVE_DIR/$dest"
    
    if [ -f "$source_path" ]; then
        echo "📦 Archiving: $source → $dest"
        mv "$source_path" "$dest_path"
    else
        echo "⚠️  Not found: $source (skipped)"
    fi
done

echo ""
echo "✅ Consolidation complete!"
echo ""
echo "📋 Root directory now contains:"
ls -1 "$REPO_ROOT"/*.md 2>/dev/null || echo "  (no .md files)"
echo ""
echo "📦 Archived docs in:"
ls -1 "$ARCHIVE_DIR"/*.md 2>/dev/null | wc -l
echo "   files archived to docs/7_archive/"
echo ""
echo "📝 Next steps:"
echo "  1. Review archived docs for any important information"
echo "  2. Update cross-references in canonical docs"
echo "  3. Run: git add -A && git commit -m 'docs: Archive obsolete status docs'"
