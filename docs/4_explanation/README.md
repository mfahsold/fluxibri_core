---
title: "Explanation & Concepts"
summary: Understanding-oriented documentation about Fluxibri's architecture and design
updated: 2026-03-09
---

# Explanation & Concepts

Understanding-oriented documentation that explains concepts, architecture, and design decisions behind Fluxibri.

## Categories

### 🏛️ [Architecture](./architecture/)

Architectural explanations and system design:

- [Conceptual Architecture](./architecture/ARCHITECTURE_CONCEPTUAL.md)
- Energy-aware orchestration
- Multi-arch distributed inference
- Security and networking models

### 💡 [Concepts](./concepts/)

Core concepts and ideas:

- Single Source of Truth
- Distributed P2P Inference
- Local-First Privacy
- Carbon-Aware Scheduling

### 🤔 [Design Decisions](./design_decisions/)

Why we made specific technical choices:

- llama.cpp RPC over legacy backends
- Stdio MCP over HTTP
- ClusterIP Registry for Reliability

### ⚖️ [Comparisons](./comparisons/)

How Fluxibri compares to alternatives:

- Fluxibri vs managed LLM APIs
- Local Cluster vs Cloud GPU

## Philosophy

Fluxibri is designed around these core principles:

- **Sustainability-First**: Focus on energy metrics and steering.
- **Production-Ready**: Battle-tested components (llama.cpp, K3s).
- **Sovereign**: No mandatory cloud dependencies.

## Related Documentation

- [Architecture Reference](../3_reference/architecture/) - Technical specifications
- [How-To Guides](../2_how-to/README.md) - Implementation guides
- [Tutorials](../1_tutorials/README.md) - Getting started
- [Docling and Cognee Product Boundary](./Docling_Cognee_Product_Boundary.md) - Why the current UX stops at chat-first document intelligence
- [Open WebUI Knowledge vs Cognee GraphRAG](./MCP_vs_RAG_Architecture.md) - Why Fluxibri keeps Cognee as the canonical memory plane while still using native Open WebUI capabilities where they fit

---

**Questions about design?** [Open an issue](https://github.com/<user>/fluxibri_core/issues/new?title=Docs:%20Explanation)
