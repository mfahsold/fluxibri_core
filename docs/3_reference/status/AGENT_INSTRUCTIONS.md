---
title: "Agent instructions (status-related)"
summary: "Where to record status and how agents should behave with status files and status folder policies."
updated: 2026-01-09
---

# Agent instructions (status-related)

This document defines how humans and automated agents (including CI bots and AI assistants) should interact with status documents.

## Where to place status files

- Active status files MUST be placed in `docs/3_reference/status/`.
- Historical snapshots are archived on branch `archive/docs-7_archive-2026-01`.
- Root-level status files are disallowed.

## When to create a status update

- Create or update a status file when there is a material change to system state (deploys, incidents, production readiness, completion of major phases).
- For routine CI runs or small changes, update the canonical project docs instead of creating a new status file.

## Naming & Front-matter

- Front-matter must include `title`, `updated` (YYYY-MM-DD), and `summary`.
- Use concise titles e.g. `GPU_DEPLOYMENT_STATUS.md`.

## Agent behavior rules

- Bots that generate status reports should:
  - Create files directly under `docs/3_reference/status/` if they are active status reports.
  - NOT write to root or other top-level directories.
  - Respect `TODO_BACKLOG.md` and create issues for long-running tasks rather than leaving them as ad-hoc notes.
