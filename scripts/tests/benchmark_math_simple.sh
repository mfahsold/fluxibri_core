#!/bin/bash
# Simple Math Benchmark - focuses on accuracy testing
# Minimal logging, clean output

echo "=== Math Accuracy Benchmark ==="
echo "Model: Gemma-3n-E2B-it (2B, instruction-tuned)"
echo "Feature: Task-aware confidence scoring"
echo ""

# Test suite
declare -a questions=()
declare -a expected=()
declare -a categories=()

# Simple arithmetic
questions+=("7 * 8"); expected+=("56"); categories+=("simple")
questions+=("15 + 27"); expected+=("42"); categories+=("simple")
questions+=("100 / 5"); expected+=("20"); categories+=("simple")
questions+=("45 - 12"); expected+=("33"); categories+=("simple")

# Edge cases
questions+=("-5 + 10"); expected+=("5"); categories+=("edge")
questions+=("0 * 99"); expected+=("0"); categories+=("edge")

# Complex
questions+=("123 * 456"); expected+=("56088"); categories+=("complex")
questions+=("789 + 321"); expected+=("1110"); categories+=("complex")

# Very complex
questions+=("1234 * 567"); expected+=("699678"); categories+=("very_complex")
questions+=("98765 - 43210"); expected+=("55555"); categories+=("very_complex")

# Run tests
total=${#questions[@]}
passed=0
failed=0
declare -a results=()

for i in $(seq 0 $((total - 1))); do
    q="${questions[$i]}"
    exp="${expected[$i]}"
    cat="${categories[$i]}"
    
    echo -n "Test $((i+1))/$total [$cat]: $q = "
    
    # Run query (filter logs, get last line before session)
    answer=$(./fluxibri ask -q "What is $q?" 2>&1 | grep -v "^{" | grep -v "^2025-" | grep -v "^✓" | grep -v "^\[ask\]" | grep -v "^session:" | grep -v "^$" | tail -1 | tr -d '[:space:]')
    
    # Check result
    exp_clean=$(echo "$exp" | tr -d '[:space:]')
    if [[ "$answer" == "$exp_clean" ]]; then
        echo "✅ $answer (PASS)"
        ((passed++))
        results+=("PASS")
    else
        echo "❌ $answer (expected $exp) FAIL"
        ((failed++))
        results+=("FAIL")
    fi
done

# Summary
echo ""
echo "===================="
echo "RESULTS SUMMARY"
echo "===================="
echo "Total: $total"
echo "Passed: $passed"
echo "Failed: $failed"
accuracy=$(awk "BEGIN {printf \"%.1f\", ($passed * 100.0 / $total)}")
echo "Accuracy: ${accuracy}%"
echo ""

# Category breakdown
for cat in simple edge complex very_complex; do
    cat_total=0
    cat_passed=0
    for i in $(seq 0 $((total - 1))); do
        if [[ "${categories[$i]}" == "$cat" ]]; then
            ((cat_total++))
            if [[ "${results[$i]}" == "PASS" ]]; then
                ((cat_passed++))
            fi
        fi
    done
    if [[ $cat_total -gt 0 ]]; then
        cat_acc=$(awk "BEGIN {printf \"%.1f\", ($cat_passed * 100.0 / $cat_total)}")
        echo "  $cat: $cat_passed/$cat_total (${cat_acc}%)"
    fi
done

# Exit code
if [[ $failed -gt 0 ]]; then
    exit 1
else
    exit 0
fi
