---
title: "Concept: Creative naming workshop with game theory"
summary: Outline for collaborative name generation using LLM workers and gRPC.
updated: 2025-06-06
---

# Concept: Creative naming workshop with game theory

This proposal sketches how the **workshop feature** of `Fluxibri` could be expanded. The goal is to let multiple small LLM workers collaborate on name ideas. gRPC streams act as a lightweight communication layer.

## Starting point
- The project uses local quantized models (Phi-3 Mini as the default worker).
- The README already describes a simple workshop stub with four personas and random suggestions from the marketing ideas file.

- `init_logging_and_metrics()` centralizes logging and metrics. The CLI starts the workshop via `Fluxibri workshop`; with `--stream` the answers are streamed token by token.


## Extended idea
1. **Multi-stage game**
   - Each worker acts as a persona (e.g. tech lead, marketing, ops, design).
   - After each round the agents rate the name suggestions and receive points.
   - A simple cooperation game inspired by Nash equilibria ensures common favourites emerge.
2. **gRPC streaming**
   - The orchestrator distributes prompt snippets via streams.
   - Workers return token-wise responses, keeping latency minimal.
3. **Game theory rules**
   - Inspiration comes from the Nobel prize winning mechanism design research of Hurwicz, Maskin and Myerson (2007).
   - The scoring system can include elements of the "Public Goods Game" to reward cooperation.
4. **Evaluation**
   - After several rounds a ranking of promising names emerges.
   - This list can automatically be written to a Markdown log.

## Possible research links
- **Cooperative Multi-Agent Systems**: Current work explores how LLM agents can solve tasks collaboratively.
- **Game-Theoretic Prompting**: Early papers combine LLMs with game theoretic strategies to achieve more stable results.
- **Human-AI Collaboration**: Studies on creative brainstorming show that LLMs can provide impulses while humans make the final choice.
- **Self-reflective RAG**: Recent work on CRAG and SELF-RAG adds feedback loops to check retrieval quality during generation.
- **Cross-Encoder Scoring**: Small ranking models such as MiniLM can rate candidate names for clarity or uniqueness.

## Outlook
This concept paper serves as a starting point for a side project. The goal is a minimal yet comprehensible implementation that combines game theory with local LLM workers. The workshop feature can help structure creative decisions within the team while showcasing Fluxibri's gRPC-based infrastructure.
