---
title: "Use Case: Lead Finder"
summary: Collect business contacts and compile outreach lists offline.
updated: 2025-07-09
---

A hummingbird darts through digital address books, gathering new connections.
A small sales team wants to curate a list of potential customers without relying on cloud CRM tools. Fluxibri indexes local contact databases and scraped directories to deliver a ready-to-call lead sheet.

## Workflow

1. Export contact lists from local CRM or spreadsheets.
2. Import the files:
   ```bash
   go run ./cmd/import_documents /path/to/contacts
   ```
3. Start the stack:
   ```bash
   fluxibri devstack
   ```
`scripts/fluxi.sh` remains available as a compatibility wrapper, but `fluxibri` is the recommended command.
4. Query the assistant to filter prospects or compose short outreach drafts.

## Key Variables

| Variable | Purpose |
| --- | --- |
| `CTX_DOC_DIR` | Folder with exported contact records |
| `EMBEDDING_MODEL_NAME` | Embedding model for contact lookup |

Fluxibri keeps sensitive business info offline while providing search and summarisation. Schedule heavy imports when solar power peaks so your hummingbird thrives on sunshine.
