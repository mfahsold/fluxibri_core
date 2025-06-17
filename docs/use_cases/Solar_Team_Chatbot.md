---
title: Use Case: Solar-Powered Team Chatbot
summary: Run Fluxibri as a local assistant for a small company or research group.
updated: 2025-07-18
---

# Use Case: Solar-Powered Team Chatbot

A small team wants a private chat assistant that indexes meeting notes and manuals while running on minimal hardware. Fluxibri orchestrates the LLM workers and adapts to available solar power so the service stays responsive even off-grid.

## Workflow

1. Install Fluxibri on a low-power server, e.g. a Raspberry Pi 5.
2. Copy internal documents into `CTX_DOC_DIR` and run:
   ```bash
   go run ./cmd/import_documents $CTX_DOC_DIR
   ```
3. Optional: create a `docs_index.json` catalogue for retrieval tools with:
   ```bash
   go run ./cmd/gen_doc_index
   ```
4. Launch the stack:
   ```bash
   bash scripts/fluxi.sh up
   ```
   This starts the orchestrator and workers. They pull missing models automatically.
5. Chat with the assistant via `fluxibri workshop` or your own gRPC client. The orchestrator schedules heavy tasks when extra solar power is available.

## Key Variables

| Variable | Purpose |
| --- | --- |
| `SMALL_MODEL_REPO` | Repository or URL of the lightweight chat model |
| `CTX_DOC_DIR` | Directory with the team documents |
| `ENERGY_URL` | Optional endpoint providing solar metrics |

This baseline covers many general scenarios from answering FAQs to summarising meeting minutes. More advanced setups can combine it with a [Shared Model Registry](Shared_Model_Registry.md) or token incentives from the business roadmap.
