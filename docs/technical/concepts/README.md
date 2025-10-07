---
title: Concepts Overview
summary: Short summaries of technical concept papers.
updated: 2025-10-07
---

# Concepts Overview

This folder collects technical concept papers for Fluxibri. Each document explores a potential feature or architectural approach. The papers are lightweight design notes rather than final specifications.

Use this overview to scan what ideas exist before diving into a specific file.


 - [Fluxibri Pull](Fluxibri_Pull.md) – vision for a simple model downloader that
   works without Git LFS.
 - [Scheduler](Scheduler.md) – hardware-aware worker selection logic.
- [CPU/GPU Interplay](CPU_GPU_Interplay.md) – balancing energy use with dynamic scheduling.
- [Dual Backend Strategy](Dual_Backend_Strategy.md) – why CPU and GPU workers coexist.
- [Mixer Workflow](Mixer_Workflow.md) – querying Memvid before merging LoRA adapters.
- [P2P Token Marketplace](P2PTokenMarketplace.md) – offer surplus compute for tokens or donations.
- [Google Wire and go-json](GoogleWire_GoJson.md) – compile-time DI and faster JSON handling.
 - [ONNX Runtime INT4](ONNX_Runtime_Notes.md) – benefits of 4-bit models with links to benchmarks.
 - [LLM Backend Modularity](LLM_Backend_Modularity.md) – default ONNX runtime with optional alternatives.
- [Interactive Doc Assistant](Interactive_Doc_Assistant.md) – retrieval-augmented Q&A and future agent loops.
- [Model Metrics](Model_Metrics.md) – measuring latency, energy and quality per model.
- [gRPC CPU Pipeline](GRPC_CPU_Pipeline.md) – serving light LLMs over gRPC with memvid context.
- [Warp-Core Foundations and Implementation](Warp_Core_Foundations_and_Implementation.md) – canonical 2025-10 foundations, tuning guidance, and status.
- [Warp-Core Architecture](Warp_Core_Architecture.md) – *(archived)* early pipeline snapshot kept for provenance.
- [Warp-Core v2 – Parallele Flügel](Warp_Core_v2.md) – *(archived)* concurrency spike notes.
- [Warp-Core Short Overview](Warp_Core_Short_Overview.md) – 120-word primer on the pipeline.
- [Warp-Core Deeper Dive](Warp_Core_Deeper_Dive.md) – expanded explanation of the 120-word summary.
- [Graph-RAG YCbCr MVP](Graph_RAG_YCbCr_Architecture.md) – compressed embeddings with Memvid storage.
- [Warp-Core × Memvid](Warp_Core_Memvid.md) – math compendium for compressed embeddings.
- [Warp-Core Competitive Landscape](Warp_Core_Competitive_Landscape.md) – survey of rival approaches.
- [Sqrt-Space Retrieval Tree](Sqrt_Space_Retrieval_Tree.md) – memory efficient context scheduling.
- [Fluxibri MVP Extension v0.3](Fluxibri_MVP_Extension_v0.3.md) – QoS governor and traceable retrieval.
- [Honey Badger Negotiator](Honey_Badger_Component.md) – power-budget auctioneer inspired by BFT logic.

For practical how-to guides, see [../guides/README.md](../guides/README.md).
