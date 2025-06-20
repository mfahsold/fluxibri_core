---
title: Writing Style Guide
summary: How to weave the Kolibri-Fluxkompensator theme into all public docs.
updated: 2025-08-30
---

# Fluxibri Writing Style Guide

This guide explains how to apply the **Fluxibri Brand Vision** in technical and marketing texts. The goal is a consistent tone across README files, guides and code comments.

Fluxibri's documentation is written **in English by default**. Only outreach articles and other marketing materials may have translated versions or localized snippets. Keep all other files in English so the team shares a single source of truth.

## 1. Start poetic
- Open major sections with a short, imaginative line.
- Reference the hummingbird or the flow of energy ("flux") to set the mood.

## 2. Follow with concrete tech
- Immediately afterwards, describe the real implementation details.
- Keep terminology precise so developers can follow along.

## 3. Close with the takeaway
- Summarise the user benefit in clear language.
- Avoid jargon when explaining value propositions.

### Example
```markdown
Fluxibri is the tiny hummingbird of AI. Under the hood a modular orchestrator manages local workers with just a few watts. Anyone can deploy advanced models without cloud costs.
```

## Code comments
Keep comments short and to the point, but a small nod to the hummingbird image is welcome:
```go
// Initialize Energy Manager – the heart that fuels our hummingbird's flight
```

For extended guidance see [Fluxibri Brand Vision](../business/Flux_Brand_Vision.md).

## Pre-commit checks
The hummingbird guards our nest with quick flutters. Before pushing changes, run `pre-commit` so the `check-front-matter` hook verifies every Markdown file begins with a `title`, `summary`, and `updated` field.
