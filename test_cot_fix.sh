#!/bin/bash
# SPDX-FileCopyrightText: 2025 The Fluxibri Authors
# SPDX-License-Identifier: AGPL-3.0-or-later

# CoT Truncation Fix Regression Test Suite
# Tests 10 reasoning queries to verify complete outputs (>50 tokens each)
# Expected behavior: Full reasoning through to conclusion, not stopping after "1. 2. 3..."

set -euo pipefail

RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

echo "🧪 CoT Truncation Fix - Regression Test Suite"
echo "=============================================="
echo ""

# Test queries requiring reasoning (should trigger CoT)
declare -a queries=(
  "What is 2 plus 2?"
  "Calculate 15% of 840"
  "Explain why the sky is blue"
  "How many days until Christmas from October 13?"
  "Compare Python and Go for web development"
  "Solve: If x + 5 = 12, what is x?"
  "Calculate compound interest on \$1000 at 5% for 3 years"
  "Why does ice float on water?"
  "How many weeks are in a year?"
  "Analyze the benefits of test-driven development"
)

PASS=0
FAIL=0
MIN_TOKENS=50  # Minimum tokens for a complete answer

for i in "${!queries[@]}"; do
  query="${queries[$i]}"
  num=$((i + 1))
  
  echo -e "${YELLOW}Test $num/${#queries[@]}:${NC} $query"
  
  # Run query and capture output
  output=$(./fluxibri ask "$query" 2>/dev/null | grep -v "^{" | grep -v "session:" || true)
  
  # Count words (approximate token count)
  word_count=$(echo "$output" | wc -w)
  
  # Check if output meets minimum threshold
  if [ "$word_count" -ge "$MIN_TOKENS" ]; then
    echo -e "  ${GREEN}✓ PASS${NC} - Output: $word_count words"
    PASS=$((PASS + 1))
  else
    echo -e "  ${RED}✗ FAIL${NC} - Output: $word_count words (expected ≥$MIN_TOKENS)"
    echo -e "  ${RED}Truncated output:${NC} ${output:0:100}..."
    FAIL=$((FAIL + 1))
  fi
  echo ""
done

echo "=============================================="
echo "Test Results:"
echo -e "  ${GREEN}Passed: $PASS${NC}"
echo -e "  ${RED}Failed: $FAIL${NC}"
echo "  Total:  ${#queries[@]}"
echo ""

if [ "$FAIL" -eq 0 ]; then
  echo -e "${GREEN}✅ All tests passed! CoT fix working correctly.${NC}"
  exit 0
else
  echo -e "${RED}❌ Some tests failed. CoT truncation still occurring.${NC}"
  exit 1
fi
