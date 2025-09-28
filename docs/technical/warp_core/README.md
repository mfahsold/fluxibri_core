---
title: "Warp-Core"
summary: Entry point and cross-links for Warp-Core docs (overview, architecture, model, energy, usage)
updated: 2025-09-27
---

A concise hub for Warp-Core documentation. Use this page to navigate the concept notes and guides without hunting through folders.

## Quick Links

- Short overview: docs/technical/concepts/Warp_Core_Short_Overview.md
- Architecture: docs/technical/concepts/Warp_Core_Architecture.md
- Formal model & validation: docs/technical/concepts/Warp_Core_Formal_Model_and_Validation.md
- Energy integration: docs/technical/concepts/Warp_Core_Energy_Integration.md
- Retriever usage and flags: docs/technical/guides/Retriever.md

## Build/Run Pointers

- Compile with the warp tag where needed: `-tags warp_core`
- Prefer `CTX_STORE=warp` to activate the Warp backend when available; fallback order remains warp → memvid → redissearch
- For environment and quickstart details, see AGENTS.md and the repository README

## Status

Warp-Core is under active development with a conservative rollout plan. See the repository changelog under [Unreleased] for progress notes.

