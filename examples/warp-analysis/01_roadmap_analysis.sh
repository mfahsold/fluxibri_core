#!/bin/bash
# SPDX-FileCopyrightText: 2025 The Fluxibri Authors
# SPDX-License-Identifier: AGPL-3.0-or-later

# Example 1: Analyze Implementation Roadmap (Tool 1)
# This script demonstrates how to query the Warp-Core MCP to analyze the
# implementation roadmap, including task status, completion metrics, and
# estimated effort.

set -euo pipefail

GRPC_HOST="${GRPC_HOST:-localhost}"
GRPC_PORT="${GRPC_PORT:-9095}"

echo "═══════════════════════════════════════════════════════════════════════"
echo "Tool 1: AnalyzeImplementationRoadmap"
echo "═══════════════════════════════════════════════════════════════════════"
echo ""
echo "Description: Analyze the Warp-Core implementation roadmap"
echo "Use Case: Understand task completion status and effort estimates"
echo ""

# Query 1: Get pending tasks with metrics
echo "📊 Query 1: Pending tasks with completion metrics"
echo "─────────────────────────────────────────────────────────────────────"
grpcurl -plaintext \
  -d '{
    "filter": ["pending"],
    "include_metrics": true,
    "estimate_effort": true
  }' \
  "${GRPC_HOST}:${GRPC_PORT}" \
  warpanalysis.Analysis/AnalyzeImplementationRoadmap | jq .

echo ""
echo "💡 Key Metrics:"
echo "  - Overall completion percentage"
echo "  - Total tasks count"
echo "  - Completed, in-progress, pending task counts"
echo "  - Total estimated days"
echo ""

# Query 2: Get tasks by completion status
echo "📊 Query 2: All tasks grouped by status"
echo "─────────────────────────────────────────────────────────────────────"
grpcurl -plaintext \
  -d '{
    "filter": ["completed", "in_progress", "pending"],
    "include_metrics": true
  }' \
  "${GRPC_HOST}:${GRPC_PORT}" \
  warpanalysis.Analysis/AnalyzeImplementationRoadmap | jq '.tasks[] | {id, status, title, estimated_days}'

echo ""
echo "💡 Task Information Includes:"
echo "  - Task ID and title"
echo "  - Current status (completed/in_progress/pending)"
echo "  - Completion percentage"
echo "  - Estimated days"
echo "  - Dependencies"
echo "  - Risk level and notes"
echo ""

# Query 3: Risk analysis
echo "📊 Query 3: High-risk tasks"
echo "─────────────────────────────────────────────────────────────────────"
grpcurl -plaintext \
  -d '{
    "filter": ["pending", "in_progress"],
    "include_metrics": true
  }' \
  "${GRPC_HOST}:${GRPC_PORT}" \
  warpanalysis.Analysis/AnalyzeImplementationRoadmap | \
  jq '.tasks[] | select(.risk_level == "high") | {id, title, risk_level, risk_notes}'

echo ""
echo "✅ Analysis Complete"
echo ""
echo "Next Steps:"
echo "  1. Review pending tasks and their risk levels"
echo "  2. Check task dependencies"
echo "  3. Estimate sprint allocation based on completion metrics"
echo "  4. Run Tool 7 (OptimizeRetrievalPipeline) for specific optimization"
echo ""
