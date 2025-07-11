---
title: Collaborator Onboarding
summary: Where to find all documentation and how to access the internal server.
updated: 2025-11-30
---

# Collaborator Onboarding

Welcome to the Fluxibri repository.
Fluxibri keeps every piece of documentation in this repository. Both the technical guides and the business planning now live under the `docs` folder. The **DocQA Desktop** application mirrors the repository for offline browsing.

Run a MkDocs preview instead when you cannot build the desktop app:

```bash
scripts/run_doc_server.sh mkdocs
```
(the preview defaults to `http://127.0.0.1:8000/`)
The landing page opens with a simple logo so new contributors recognise the project immediately.

Use this preview as the single entry point when sharing information with new team members. The contents mirror the repository and update automatically after each merge.

All documentation is maintained in **English**. Only translations of outreach posts or other marketing materials are kept in additional language files. Please submit new guides and concepts in English so everyone can reference the same version. Automated agents are expected to read [AGENTS.md](../../AGENTS.md) before making changes and to follow the expanded test policy.

## Getting Started

1. Clone the repository from the internal Git server.
   If `./fluxibri` is missing, see [Onboarding Overview](README.md) for the build guide.
2. Start the **MkDocs preview** to browse the guides and business docs locally:
   ```bash
   scripts/run_doc_server.sh mkdocs --watch
   ```
   The installer keeps `sudo` active so you only enter your password once. Check
   your access beforehand with `sudo -l`.
   If `go.work` references modules that are missing, prefix the command with
   `GOWORK=off`.
  Then open `http://127.0.0.1:8000/` (or the printed port) in your browser.
3. Follow the [Quickstart section](../README.md#quickstart) to set up your development environment.
4. Business and marketing contributors can start with the
   [Business Onboarding](Business_Onboarding.md) for a guided tour.

Public-facing documentation will be prepared later. Until then, rely on the internal server for the most recent materials. Once the Fiber-based static site with Bleve search is live it will reuse the same Markdown files so links stay stable. The snapshot will appear on **fluxibri.com**.

## Business & Marketing

A swift flutter in the sidebar leads you to the Business section.
Key documents there include:

 - [Fluxibri Business Vision](../business/strategy/Fluxibri_Business_Vision.md) – the overall mission
 - [Fluxibri Brand Vision](../business/marketing/Flux_Brand_Vision.md) – tone and imagery
 - [Marketing Playbook](../business/marketing/Marketing_Playbook.md) – personas and outreach
 - [Flux Design Strategy](../business/marketing/Flux_Design_Strategy.md) – colours and fonts

These pages provide a gentle introduction before diving into technical guides.

## Customizing the look

A faint neon glow greets every visitor. You can tune the palette by editing `docs/internal_docs.html`—swap fonts, adjust the gradient or reshape the new header wave to match your local vibe. Restart the server after modifications to see the changes.

## Takeaway

The MkDocs preview or DocQA Desktop are your entry points to the repository. Browse the Business section for marketing and planning docs, or dive into the guides when you are ready for the technical steps.


