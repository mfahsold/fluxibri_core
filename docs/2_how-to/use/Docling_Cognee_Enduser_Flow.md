---
title: "Docling + Cognee Enduser Flow"
summary: "Canonical chat-first usage path for document parsing, memory, and source-backed Q&A"
updated: 2026-03-09
---

# Docling + Cognee Enduser Flow

This is the canonical enduser flow for Fluxibri's document intelligence features.

## Goal

Use one simple interaction model:

1. Upload a document in chat.
2. Wait for visible parsing and ingest progress.
3. Ask questions against one or more documents.
4. Receive source-backed answers.
5. Reuse remembered context in later chats.

## What each component does

- **Open WebUI** is the visible interface.
- **Docling** extracts structured text from uploaded documents.
- **Cognee** stores and retrieves the resulting knowledge with memory-aware GraphRAG.
- **LiteLLM** routes the model call and tool access.

Endusers should not need to choose between these components manually.

## Supported core outcomes

- Ask for a summary of one uploaded file.
- Compare multiple uploaded files in one answer.
- Ask follow-up questions that depend on earlier document context.
- Ask the assistant to remember user context across chats.
- Get answers with visible source grounding where available.

## Not part of the required base flow

- Dedicated graph-first navigation.
- Manual graph editing.
- Separate parsing workbench for Docling stages.
- Separate memory admin UI for normal endusers.

These may exist as operator or power-user tools, but they are not required to consider the enduser feature set complete.

## Verification checklist

- Upload status is visible and understandable.
- Failed ingest states are visible to the user.
- A finished upload can be queried in the same chat.
- Two uploaded documents can be compared in one answer.
- Memory can be demonstrated across chat boundaries.

## Related docs

- [UI_Feature_Guide.md](/home/codeai/fluxibri_core/docs/1_tutorials/UI_Feature_Guide.md)
- [Product_Requirements_Document.md](/home/codeai/fluxibri_core/docs/6_business/Product_Requirements_Document.md)
- [Cognee_Integration_Strategy.md](/home/codeai/fluxibri_core/docs/4_explanation/Cognee_Integration_Strategy.md)
- [ENDUSER_FEATURE_BLOCKERS.md](/home/codeai/fluxibri_core/docs/3_reference/ENDUSER_FEATURE_BLOCKERS.md)
