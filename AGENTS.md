---
title: "Repo Agent Guidelines"
summary: Canonical rules for automated contributors (tests, docs, changelog)
updated: 2025-09-24
---

## Repo Agent Guidelines

This document is the single source of truth for AI/LLM agents contributing to Fluxibri. Mention `AGENTS.md` in every PR description to confirm you followed these rules.

## Scope and Precedence

- Root `AGENTS.md` applies to the entire repository.
- If a subfolder contains its own `AGENTS.md`, that file governs its directory tree and takes precedence for that scope.
- Direct instructions in an issue/PR always override `AGENTS.md`.
- Third‑party code under `third_party/` must not be modified; propose upstream patches instead.

## Required Workflow

- Tests: For code changes, run the full suite locally. Use `make test` when CGO/llama is available, or `make test-quick` for docs‑only or nocgo validation.
- Pre‑commit: Run `make precommit` (or `pre-commit run --all-files`) before committing. The `check-front-matter` hook validates Markdown and skips gracefully when no Markdown files are staged.
- Static checks: Prefer `make static` for vet + staticcheck; it skips CGO‑gated packages if llama isn’t present.

## Documentation and Style

- Front matter: Every Markdown file must start with YAML front matter containing `title`, `summary`, and `updated` (YYYY-MM-DD). Update `updated` with each substantive edit. The `check-front-matter` pre-commit hook enforces these fields and requires English text.
  - Minimal example:

    ```yaml
    ---
    title: "Page Title"
    summary: One-sentence purpose of the page
    updated: 2025-09-22
    ---
    ```

    - Language: Write all docs in English unless a translation is explicitly required.
- Tone: Follow the Writing Style Guide. Marketing pages may open with a short poetic hook; technical docs should be direct and concise.
- References: See `docs/technical/guides/Writing_Style_Guide.md` and `docs/business/marketing/Flux_Brand_Vision.md`.

## Changelog and Backlog

- Add a concise entry under `[Unreleased]` in `CHANGELOG.md` for any substantive change (code, docs, configs). Group by New/Changed/Fixed when possible and reference ticket IDs (e.g., `RET-03`, `ORC-10`).
- When you complete a backlog item, update `docs/general/backlog.md` (mark with `✔`) and follow the archive policy if used (`docs/general/archive/backlog_archive.md`).
- Keep commit messages scoped and imperative; include the ticket ID when relevant. See `docs/contributing/Commit_Guidelines.md`.

## Pointers for AI Agents

- Canonical instructions: this file (`AGENTS.md`).
- GitHub context: `.github/copilot-instructions.md` mirrors key points for in‑editor assistants and links back here.
- Docs stub: `docs/AGENTS.md` points here so the docs navigation stays tidy.
- Machine‑readable overview: `docs/AGENT_README.xml` captures architecture and CI hooks; treat it as supplemental, not authoritative.

## Takeaway

Document your changes, run tests and pre‑commit, and keep the changelog and backlog in sync. When in doubt, prefer small, scoped PRs with clear notes.
