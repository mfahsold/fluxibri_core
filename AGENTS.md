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

## Start / Run (developer quick reference)

Add a short, authoritative start/run section so agents and contributors know the canonical commands and environment expectations.

- Dev quickstart (local):
  - Prepare environment: create or update `.env` in the repo root. Ensure `HF_TOKEN` (or `HUGGINGFACE_TOKEN`) is set for private model downloads.
  - Build & launch minimal dev services:
    - `bash scripts/quickstart.sh` — full local setup (installs deps, builds `llama.cpp`, runs tests, may start Docker compose).
    - Or run the project CLI: `./fluxibri up` (starts the dev stack in plain mode). If `fluxibri` does not expose `up`, use `make run-dev-stack` or `docker compose -f deploy/compose/docker-compose.yml up -d`.

- Notes on Hugging Face tokens:
  - Put your token in `.env` as `HF_TOKEN=hf_xxx` and also set `HUGGINGFACE_TOKEN=${HF_TOKEN}` if you want compatibility.
  - Many scripts and the `huggingface-cli` expect a cached token from the CLI. If you get `401 Unauthorized` when the orchestrator tries to download a model, run:
    - `huggingface-cli login` (or `hf auth login`) and paste the token when prompted.
    - `huggingface-cli whoami` / `hf auth whoami` to verify the active account.

- Troubleshooting common failures:
  - `401 Unauthorized` during model download: check `.env`, then run `huggingface-cli whoami`. If the CLI shows a different/expired token, re-run `huggingface-cli login` using the token from your `.env`.
  - CGO / llama.cpp errors: run `bash scripts/setup_llama_cpp.sh` and `source local_env/llama_env.sh` before building Go binaries that use the `llama` tag.
  - If `./fluxibri up` fails with "unknown command \"up\"": use the binary in `bin/fluxibri` or run via the Makefile target (e.g., `make run-dev-stack`). Confirm `./fluxibri --help` for available subcommands.
  - Worker TLS fatal in dev (`no TLS credentials; pass --insecure`): start workers with `--insecure` in local setups or configure `GRPC_CERT_FILE`/`GRPC_KEY_FILE` for TLS.

When updating these steps, put short examples and expected outputs and add a changelog entry mentioning `AGENTS.md` was updated.
