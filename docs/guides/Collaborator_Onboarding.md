---
title: Collaborator Onboarding
summary: Where to find all documentation and how to access the internal server.
updated: 2025-09-03
---

# Collaborator Onboarding

Fluxibri keeps every piece of documentation in this repository. Both the technical guides and the business planning now live under the `docs` folder. To make browsing easier, the **internal doc server** mirrors the repository at:

```
http://127.0.0.1:8090/
```
The page opens with a gentle gradient and a little bird fluttering across the header—your first hint at our hummingbird heritage.

Use this server as the single entry point when sharing information with new team members. The contents mirror the repository and update automatically after each merge.

All documentation is maintained in **English**. Only translations of outreach posts or other marketing materials are kept in additional language files. Please submit new guides and concepts in English so everyone can reference the same version. Automated agents are expected to read [AGENTS.md](../../AGENTS.md) before making changes.

## Getting Started

1. Clone the repository from the internal Git server.
2. Start the **internal doc server** to browse the guides and business docs locally:
   ```bash
   go run ./cmd/gen_doc_index
   go run ./cmd/internal_doc_server
   ```
   Then open `http://127.0.0.1:8090/` in your browser.
3. Follow the [Quickstart](Quickstart.md) to set up your development environment.

Public-facing documentation will be prepared later. Until then, rely on the internal server for the most recent materials. Once the fasthttp-based static site is live it will reuse the same Markdown files so links stay stable. The snapshot will appear on **fluxibri.com**.

## Customizing the look

A faint neon glow greets every visitor. You can tune the palette by editing `docs/internal_docs.html`—swap fonts or adjust the gradient to match your local vibe. Restart the server after modifications to see the changes.


