---
title: "Dependency Health Workflow"
summary: "Run audits and track version updates for Go and Python dependencies using repo-standard tooling."
updated: 2026-01-05
---

## Purpose
Keep third-party dependencies current and secure with a DRY, repeatable workflow. Covers Go modules, Python requirements, and automated update PRs.

## Prerequisites
- `make`
- Go toolchain with `govulncheck` (`go install golang.org/x/vuln/cmd/govulncheck@latest`)
- Python 3 with `pip-audit` (`python3 -m pip install pip-audit`)

## Commands
- Audit vulnerabilities (Go + Python):
  - `make deps-audit`
- List available version bumps without modifying files:
  - `make deps-outdated`

## Notes
- Audits scan root Go module and `cmd/fluxibri-dashboard`, plus all requirements files under `scripts/` and `deploy/`.
- Automated updates can be enabled with Renovate using [renovate.json5](../../renovate.json5).
- Run audits locally before merging dependency update PRs to verify security posture.
