---
title: Collaborator Onboarding
summary: Where to find all documentation and how to browse it locally.
updated: 2025-11-30
---

# Collaborator Onboarding

Welcome to the Fluxibri repository.
Fluxibri keeps every piece of documentation in this repository. Both the technical guides and the business planning now live under the `docs` folder. Browse them through the **desktop app** or with MkDocs when Go is unavailable.

All documentation is maintained in **English**. Only translations of outreach posts or other marketing materials are kept in additional language files. Please submit new guides and concepts in English so everyone can reference the same version. Automated agents are expected to read [AGENTS.md](../../AGENTS.md) before making changes and to follow the expanded test policy.

## Getting Started

1. Clone the repository from the internal Git server.
   `scripts/quickstart.sh` compiles `fluxibri` before launching the stack. See [the quickstart note](../snippets/quickstart_commands.md#redis-password) if you set a Redis password or start Redis manually.
   Consult [Onboarding Overview](README.md) only when crafting a custom build.
2. Launch the **desktop app** for a local docs browser:
   ```bash
    cd FluxiDesk
    task dev
    # install the runner if it is missing
    # go install github.com/go-task/task/v3/cmd/task@latest
    ```
    If Go isn't installed, run `mkdocs serve` instead. Both options show the same pages.
3. Follow the [Quickstart section](../README.md#quickstart) to set up your development environment.
4. Business and marketing contributors can start with the
   [Business Onboarding](Business_Onboarding.md) for a guided tour.

Public-facing documentation will be prepared later. Until then, rely on the desktop app or MkDocs for the most recent materials. Once the Fiber-based static site with Bleve search is live it will reuse the same Markdown files so links stay stable. The snapshot will appear on **fluxibri.com**.

## Business & Marketing

A swift flutter in the sidebar leads you to the Business section.
Key documents there include:

 - [Fluxibri Business Vision](../business/strategy/Fluxibri_Business_Vision.md) – the overall mission
 - [Fluxibri Brand Vision](../business/marketing/Flux_Brand_Vision.md) – tone and imagery
 - [Marketing Playbook](../business/marketing/Marketing_Playbook.md) – personas and outreach
 - [Flux Design Strategy](../business/marketing/Flux_Design_Strategy.md) – colours and fonts

These pages provide a gentle introduction before diving into technical guides.

## Customizing the look

A faint neon glow greets every visitor. You can tune the palette by editing `docs/assets/css/custom.css`—swap fonts, adjust the gradient or reshape the new header wave to match your local vibe. Restart MkDocs after modifications to see the changes.

## Takeaway

The desktop app or MkDocs preview is your single source of truth. Browse the Business section for marketing and planning docs, or dive into the guides when you are ready for the technical steps.


