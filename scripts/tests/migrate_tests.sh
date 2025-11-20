#!/usr/bin/env bash
# Migrate test files to the new test strategy
# Usage: scripts/migrate_tests.sh [--dry-run] <package-path>
#
# Example: scripts/migrate_tests.sh pkg/orchestrator
# Example: scripts/migrate_tests.sh --dry-run pkg/retriever

set -euo pipefail

DRY_RUN=0
PACKAGE=""

# Parse arguments
while [[ $# -gt 0 ]]; do
  case $1 in
    --dry-run)
      DRY_RUN=1
      shift
      ;;
    *)
      PACKAGE="$1"
      shift
      ;;
  esac
done

if [[ -z "$PACKAGE" ]]; then
  echo "Usage: $0 [--dry-run] <package-path>"
  echo "Example: $0 pkg/orchestrator"
  exit 1
fi

if [[ ! -d "$PACKAGE" ]]; then
  echo "Error: Package directory '$PACKAGE' does not exist"
  exit 1
fi

# Find all test files in the package
TEST_FILES=$(find "$PACKAGE" -name "*_test.go" -type f)

if [[ -z "$TEST_FILES" ]]; then
  echo "No test files found in $PACKAGE"
  exit 0
fi

echo "Found test files in $PACKAGE:"
echo "$TEST_FILES" | while read -r file; do
  echo "  - $file"
done
echo ""

# Python script to migrate test files
MIGRATION_SCRIPT=$(cat << 'PYTHON_EOF'
import sys
import os
import re

def migrate_test_file(filepath, dry_run=False):
    """Migrate a single test file to the new test strategy."""
    
    with open(filepath, 'r') as f:
        content = f.read()
    
    original_content = content
    changes = []
    
    # 1. Add build tag at the top if not present
    if not content.startswith('//go:build'):
        content = '//go:build unit\n\n' + content
        changes.append("Added //go:build unit tag")
    
    # 2. Add testutil import if not present
    if 'testutil' not in content:
        # Find the import block and add testutil
        import_pattern = r'(import \((?:[^)])*\))'
        match = re.search(import_pattern, content, re.DOTALL)
        if match:
            import_block = match.group(1)
            # Add testutil import before the closing paren
            new_import = import_block.rstrip(')')
            new_import += '\n\t"github.com/mfahsold/fluxibri_core/pkg/testutil"\n)'
            content = content.replace(import_block, new_import)
            changes.append("Added testutil import")
    
    # 3. Add testutil.RunOnly(t, "unit") to each test function
    def add_runonly(match):
        func_def = match.group(0)
        # Check if RunOnly is already present in the next few lines
        # We'll check the next 200 characters
        start_pos = match.end()
        next_chunk = content[start_pos:start_pos + 200] if start_pos < len(content) else ""
        if 'testutil.RunOnly' in next_chunk:
            return func_def  # Already has RunOnly
        # Add RunOnly after the opening brace
        return func_def + '\n\ttestutil.RunOnly(t, "unit")\n'
    
    new_content = re.sub(
        r'func Test\w+\(t \*testing\.T\) \{',
        add_runonly,
        content
    )
    
    if new_content != content:
        changes.append("Added testutil.RunOnly calls to test functions")
        content = new_content
    
    # Check if anything changed
    if content != original_content:
        if dry_run:
            print(f"\n{'='*60}")
            print(f"WOULD UPDATE: {filepath}")
            print(f"{'='*60}")
            for change in changes:
                print(f"  - {change}")
            return True
        else:
            with open(filepath, 'w') as f:
                f.write(content)
            print(f"\n{'='*60}")
            print(f"✓ UPDATED: {filepath}")
            print(f"{'='*60}")
            for change in changes:
                print(f"  - {change}")
            return True
    else:
        print(f"✓ SKIP: {filepath} (already migrated)")
        return False

if __name__ == '__main__':
    if len(sys.argv) < 2:
        print("Usage: python migrate_script.py <file1> [file2] ...")
        sys.exit(1)
    
    dry_run = '--dry-run' in sys.argv
    files = [arg for arg in sys.argv[1:] if arg != '--dry-run']
    
    total_changed = 0
    for filepath in files:
        if migrate_test_file(filepath, dry_run):
            total_changed += 1
    
    print(f"\n{'='*60}")
    if dry_run:
        print(f"DRY RUN: Would update {total_changed} file(s)")
    else:
        print(f"SUCCESS: Updated {total_changed} file(s)")
    print(f"{'='*60}")
PYTHON_EOF
)

# Run the migration
if [[ $DRY_RUN -eq 1 ]]; then
  echo "Running in DRY RUN mode - no files will be modified"
  echo ""
  echo "$MIGRATION_SCRIPT" | python3 - --dry-run $TEST_FILES
else
  echo "Running migration - files will be modified"
  echo ""
  echo "$MIGRATION_SCRIPT" | python3 - $TEST_FILES
fi

echo ""
echo "Migration complete!"
echo ""
echo "Next steps:"
echo "  1. Review the changes with: git diff $PACKAGE"
echo "  2. Run tests: make test-quick QUICK_TEST_FORCE=1"
echo "  3. Commit if all tests pass: git add $PACKAGE && git commit -m 'test: migrate $PACKAGE to new test strategy'"
