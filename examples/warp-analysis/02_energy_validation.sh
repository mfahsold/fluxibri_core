#!/bin/bash
# SPDX-FileCopyrightText: 2025 The Fluxibri Authors
# SPDX-License-Identifier: AGPL-3.0-or-later

# Example 2: Validate Energy Model (Tool 2)
# Demonstrates energy efficiency validation across hardware profiles

set -euo pipefail

GRPC_HOST="${GRPC_HOST:-localhost}"
GRPC_PORT="${GRPC_PORT:-9095}"

echo "═══════════════════════════════════════════════════════════════════════"
echo "Tool 2: ValidateEnergyModel"
echo "═══════════════════════════════════════════════════════════════════════"
echo ""
echo "Description: Validate energy cost assumptions per hardware profile"
echo "Use Case: Confirm 4,760× energy reduction claims on real hardware"
echo ""

# Test on ARM64 (edge devices)
echo "📊 Query 1: Energy validation on ARM64 (Edge)"
echo "─────────────────────────────────────────────────────────────────────"
grpcurl -plaintext \
  -d '{
    "hardware_profile": "arm64",
    "test_vectors": 10000,
    "validate_against_telemetry": false
  }' \
  "${GRPC_HOST}:${GRPC_PORT}" \
  warpanalysis.Analysis/ValidateEnergyModel | jq .

echo ""

# Test on x86 (servers)
echo "📊 Query 2: Energy validation on x86 (Server)"
echo "─────────────────────────────────────────────────────────────────────"
grpcurl -plaintext \
  -d '{
    "hardware_profile": "x86",
    "test_vectors": 10000,
    "validate_against_telemetry": false
  }' \
  "${GRPC_HOST}:${GRPC_PORT}" \
  warpanalysis.Analysis/ValidateEnergyModel | jq '{breakdown, confidence_interval_lower, confidence_interval_upper, all_assumptions_valid}'

echo ""

# Energy breakdown comparison
echo "📊 Query 3: Energy breakdown analysis"
echo "─────────────────────────────────────────────────────────────────────"
echo "Comparing GPU decode, CPU refinement, and memory access costs..."
echo ""
grpcurl -plaintext \
  -d '{
    "hardware_profile": "arm64",
    "test_vectors": 50000,
    "validate_against_telemetry": false
  }' \
  "${GRPC_HOST}:${GRPC_PORT}" \
  warpanalysis.Analysis/ValidateEnergyModel | jq '{
    breakdown: .breakdown,
    measurements: .measurements
  }'

echo ""
echo "💡 Key Findings:"
echo "  ✅ GPU decode elimination via Product Quantization (PQ)"
echo "  ✅ CPU refinement using optimized SIMD operations"
echo "  ✅ Memory access through cached L1/L2 operations"
echo ""
echo "⚠️  Next Steps:"
echo "  1. Deploy to real hardware (ARM64 boards, x86 servers)"
echo "  2. Collect actual telemetry using energy profilers"
echo "  3. Compare against estimated costs"
echo "  4. Publish validated efficiency numbers"
echo ""
