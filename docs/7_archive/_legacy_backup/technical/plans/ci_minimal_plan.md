# Minimal CI plan --- keep compute off GitHub where possible

Goal: run only inexpensive, high-value checks on GitHub Actions (license
checks, REUSE lint, front-matter validation, fast linters). Heavy
builds, model downloads, image builds and end-to-end tests run on
self-hosted runners or developer machines.

What runs on GitHub (cheap): - Front-matter validation (already
present) - REUSE lint / SPDX header checks - Static linters that are
fast (go vet, golangci-lint quick, eslint quick) - Unit-tests only for
tiny packages (avoid whole repo test-suite) - Security/licensing checks
(reuse, syft SBOM generation *optional* but prefer local)

What must NOT run on GitHub (expensive): - Full integration tests /
smoke tests - Building large C libraries (llama.cpp) or building
models - Building and pushing container images - Long-running
testcontainers-based integration jobs

How to implement: 1. Add lightweight workflow
`.github/workflows/minimal-checks.yml` that runs on PRs and commits. It
performs front-matter, reuse lint, SPDX checks, and quick linters. 2.
Mark heavy steps in release workflows as `if: ${{ false }}` and document
how to run them locally or on self-hosted runners. 3. Provide
`scripts/ci/run_local_release.sh` that performs heavy steps (build
images, syft, cosign) and uploads artifacts to GitHub Releases via `gh`
CLI and OIDC tokens. 4. Document self-hosted runner setup and secrets
management in `docs/self_hosted_runners.md`.

Recommendation: require REUSE/license checks on PRs, but keep
`build-and-publish` as a manual gated job that maintainers run from a
secure host.
---
title: "CI Minimal Plan"
summary: Proposed minimal continuous integration configuration for Fluxibri.
updated: 2025-10-30
---
