// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package warpanalysis provides gRPC-based MCP tools for analyzing Warp-Core implementation,
// validating energy models, and competitive positioning.
//
// The package exposes three main tools via gRPC:
//   - AnalyzeImplementationRoadmap: Track roadmap progress and estimate remaining effort
//   - ValidateEnergyModel: Validate energy cost assumptions against telemetry
//   - CompetitiveAnalysis: Analyze market positioning vs competitors (FAISS, ScaNN, HNSW, etc.)
//
// These tools are designed for integration with LocalAI+Ollama via MCP protocol,
// enabling LLM-driven analysis of Warp-Core's architecture and performance.
package warpanalysis
