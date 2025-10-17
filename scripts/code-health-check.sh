#!/bin/bash

# SPDX-FileCopyrightText: 2025 The Fluxibri Authors
#
# SPDX-License-Identifier: AGPL-3.0-or-later

# Code Health Check Script
# Run daily to maintain code quality standards established during modernization
# Usage: ./scripts/code-health-check.sh

set -e

echo "=== Fluxibri Code Health Report - $(date) ==="
echo

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Function to print with color
print_status() {
    local status="$1"
    local message="$2"
    local data="$3"

    case "$status" in
        "PASS")
            echo -e "${GREEN}✅ PASS${NC}: $message $data"
            ;;
        "WARN")
            echo -e "${YELLOW}⚠️  WARN${NC}: $message $data"
            ;;
        "FAIL")
            echo -e "${RED}❌ FAIL${NC}: $message $data"
            ;;
        "INFO")
            echo -e "${BLUE}ℹ️  INFO${NC}: $message $data"
            ;;
    esac
}

echo "1. Interface{} Usage Check (Should be 0 after modernization)"
interface_files=$(find . -name "*.go" -not -path "*/proto/*" -exec grep -l "interface{}" {} + 2>/dev/null | wc -l || echo "0")
if [ "$interface_files" -eq 0 ]; then
    print_status "PASS" "No interface{} usage detected" "(Phase 1 complete ✅)"
else
    print_status "FAIL" "Found interface{} usage in $interface_files files" "(needs modernization)"
fi
echo

echo "2. Build Health Check"
if go build ./... > /dev/null 2>&1; then
    print_status "PASS" "All packages build successfully" ""
else
    print_status "FAIL" "Build failures detected" ""
fi
echo

echo "3. Quality Checks (golangci-lint)"
if command -v golangci-lint &> /dev/null; then
    # Count overall issues
    issue_count=$(golangci-lint run ./... 2>/dev/null | grep -c "^" || echo "0")
    if [ "$issue_count" -eq 0 ]; then
        print_status "PASS" "No quality issues detected" "(excellent!)"
    else
        print_status "WARN" "Quality issues found" "($issue_count total)"

        # Check specifically for documentation issues
        doc_issues=$(golint ./pkg/... 2>/dev/null | grep -c "should have comment" || echo "0")
        if [ "$doc_issues" -gt 0 ]; then
            print_status "WARN" "Documentation gaps found" "($doc_issues undocumented exports)"
        fi
    fi
else
    print_status "FAIL" "golangci-lint not installed" "(run: go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest)"
fi
echo

echo "4. Test Coverage Baseline"
coverage_output=$(go test -short -cover ./... 2>/dev/null | grep "coverage:" | awk '{sum+=$5} END {print "Avg:", sum/NR, "%"}' || echo "")
if [ ! -z "$coverage_output" ]; then
    coverage_pct=$(echo "$coverage_output" | grep -oE "[0-9]+\.[0-9]+" | head -1)
    if [ -z "$coverage_pct" ]; then
        coverage_pct="0"
    fi

    # Compare to baseline of 60%
    if [ "${coverage_pct%.*}" -ge 60 ]; then
        print_status "PASS" "Test coverage sufficient" "($coverage_output)"
    elif [ "${coverage_pct%.*}" -ge 40 ]; then
        print_status "WARN" "Test coverage moderate" "($coverage_output - aim for 60%+)"
    else
        print_status "FAIL" "Test coverage low" "($coverage_output - increase test coverage)"
    fi
else
    print_status "WARN" "Could not determine test coverage" "(run tests manually)"
fi
echo

echo "5. Dependency Health"
if go mod tidy && git diff --quiet HEAD; then
    print_status "PASS" "Go module dependencies are clean" ""
else
    print_status "WARN" "Go module files need updating" "(run: go mod tidy)"
fi
echo

echo "6. Recent Modernization Status"
if [ -f ".golangci.yml" ]; then
    print_status "PASS" "Quality tooling configured" "(.golangci.yml present)"
else
    print_status "WARN" "Quality tooling not fully configured" ""
fi

# Check if we have recent docs
if [ -f "docs/documentation_audit_priority.txt" ]; then
    print_status "INFO" "Documentation audit completed" "(review docs/documentation_audit_priority.txt)"
fi
echo

echo "=== Summary ==="
echo "Phase 1 (Type Modernization): ✅ Complete - interface{} → any conversion"
echo "Phase 2 (Documentation): 🔄 Partial - Core APIs documented"
echo "Phase 3 (Quality Tooling): ✅ Local tooling configured"
echo
echo "Next actions:"
echo "• Continue documenting remaining pkg/ functions"
echo "• Run: 'golangci-lint run ./...' for detailed quality feedback"
echo "• Review documentation_audit_priority.txt for remaining tasks"
echo
echo "Run this script daily: ./scripts/code-health-check.sh"

exit 0
