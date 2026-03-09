---
title: "Docling and Cognee Product Boundary"
summary: "Why Fluxibri stops at a chat-first document and memory experience for the current phase"
updated: 2026-03-09
---

# Docling and Cognee Product Boundary

Fluxibri deliberately treats Docling and Cognee as infrastructure behind a chat-first user experience.

## Why this boundary exists

Without a clear stop line, the project drifts into three different products at once:

- a document ingestion system
- a graph exploration product
- a memory operations console

That would increase surface area, operator burden, and enduser confusion before the core workflow is stable.

## Current product promise

For the current phase, Fluxibri promises only this:

- users can upload documents
- documents are parsed into usable knowledge
- the assistant can answer questions against that knowledge
- answers stay grounded in retrieved context
- important context can persist across chats

## What remains optional

- graph visualization
- graph traversal as a primary interaction model
- manual entity and relationship editing
- specialist UIs for chunking, parsing, or retrieval tuning

These capabilities can be useful later, but they should not redefine the main enduser workflow.

## Persona impact

- **Enduser:** gets one obvious interaction model: chat.
- **Developer:** builds against one ingestion and memory contract, not parallel feature branches.
- **Operator:** supports one observable document-to-answer path.

## Design rule

If a proposed Docling or Cognee enhancement does not improve:

- upload reliability
- ingest clarity
- answer quality
- source grounding
- memory continuity

then it should usually wait until after the current product phase is stable.
