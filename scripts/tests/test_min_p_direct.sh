#!/bin/bash
# SPDX-FileCopyrightText: 2025 The Fluxibri Authors
# SPDX-License-Identifier: AGPL-3.0-or-later

# Direct test of min-p sampling by sending query directly to API server
# Bypasses orchestrator scheduler to avoid GPU detection issues

set -e

echo "========================================"
echo "Direct Min-P Sampling Test"
echo "========================================"
echo

# Test 1: Creative writing (should show diversity from min-p)
echo "[TEST 1] Creative Writing - Haiku"
echo "Expected: Diverse, creative output demonstrating min-p quality"
echo "---"

curl -s http://localhost:8100/v1/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "default",
    "prompt": "Write a creative haiku about quantum computing:",
    "max_tokens": 50,
    "temperature": 0.7
  }' | jq -r '.choices[0].text' || echo "FAILED: Could not reach API server"

echo
echo "---"
echo

# Test 2: Simple factual (should maintain accuracy)
echo "[TEST 2] Factual Q&A"
echo "Expected: Accurate, concise answer"
echo "---"

curl -s http://localhost:8100/v1/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "default",
    "prompt": "What is 2+2?",
    "max_tokens": 10,
    "temperature": 0.1
  }' | jq -r '.choices[0].text' || echo "FAILED"

echo
echo "---"
echo

# Test 3: Longer generation (repetition control test)
echo "[TEST 3] Long-form Generation"
echo "Expected: No repetition, maintains coherence"
echo "---"

curl -s http://localhost:8100/v1/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "default",
    "prompt": "Explain the concept of latent space in 2-3 sentences:",
    "max_tokens": 100,
    "temperature": 0.6
  }' | jq -r '.choices[0].text' || echo "FAILED"

echo
echo "========================================"
echo "Test Complete"
echo "========================================"
echo
echo "Configuration in use:"
echo "  MIN_P: $(grep MIN_P /app/.env 2>/dev/null || echo '0.05 (default)')"
echo "  FREQUENCY_PENALTY: $(grep FREQUENCY_PENALTY /app/.env 2>/dev/null || echo '0.0 (default)')"
echo "  PRESENCE_PENALTY: $(grep PRESENCE_PENALTY /app/.env 2>/dev/null || echo '0.0 (default)')"
echo "  TEMPERATURE_LAST: $(grep TEMPERATURE_LAST /app/.env 2>/dev/null || echo 'false (default)')"
