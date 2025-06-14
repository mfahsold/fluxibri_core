---
title: Website Planning
summary: Outline of the marketing website for Fluxibri.
updated: 2025-06-06
---

# Goals

- Present Fluxibri's core benefits: **cloudless operation**, **energy awareness** and **edge first** design.
- Attract developers and small teams who need a privacy‑friendly AI stack.
- Provide a clear path to documentation and support offers.

## Core Messaging

Fluxibri follows the motto **"Cloudless by default – Sustainable by design"**
as stated in the README. The website should reflect these principles:

* **Open-source and transparent** development with a lightweight architecture.
* **Energy-aware orchestration** that starts heavy models only when needed.
* **Local retrieval** with Docling and LlamaIndex so data stays on the device.
* **Privacy by architecture** – optional web search, minimal telemetry.

# Unique Selling Points

Fluxibri differentiates itself through a combination of

1. **Energy‑adaptive mixture‑of‑experts** (Phi‑3 Mini + Mistral 7B) driven by the Energy Manager.
2. Fully offline functionality with optional online integrations.
3. Modular services connected via **Redis Streams** and **gRPC streaming** for low latency.

These aspects are described in more detail in the [README](../README.md).

# Site Structure (Stub)

1. **Landing Page** – short hero statement, quick links to GitHub and docs.
2. **Features** – overview of offline operation, energy management and local retrieval.
3. **Docs Portal** – link to the MkDocs documentation.
4. **Community** – links to GitHub discussions and Matrix chat.
5. **Business** – support packages and future commercial options.

## Audience Engagement

To raise interest in Fluxibri, plan a lightweight newsletter and publish short
blog posts demonstrating real energy savings on a Raspberry Pi or laptop. A
"getting started" video and screenshots of the CLI can act as social proof. The
community page should encourage contributions via GitHub and highlight the
public roadmap from the README.

# Build Approach

A minimal static site can reuse **MkDocs** with the `material` theme for a consistent look. The marketing pages live under `docs/marketing/` and are included in `mkdocs.yml`.

Alternative frameworks (Docusaurus, Astro) are possible but would add new tooling overhead.

# Feasibility Notes

- **Hosting**: Any simple static site service is sufficient for the first iteration. GitHub Pages was used during early tests.
- **Domain**: Check availability for `fluxibri.com` and `fluxibri.org`. No conflicts found during preliminary search (see `Fluxibri.md`).
- **Content**: Reuse existing docs like `Support.md` and highlight the Energy Manager roadmap from the README.
- **CO₂ infographic**: Visualize the ~1 kg monthly savings per node compared to cloud use. This helps visitors grasp the environmental impact at a glance.
- **Edge adoption**: Emphasize plug-and-play nodes and clear privacy gains to win over consumers who hesitate to run home servers.

# Next Steps

1. Draft the landing page content, focusing on the energy‑aware concept.
2. Extend `mkdocs.yml` to include a `Marketing` section.
3. Evaluate a simple contact form (static form provider vs serverless function).
4. Prepare assets (logo variants from `Fluxibri.md`).

