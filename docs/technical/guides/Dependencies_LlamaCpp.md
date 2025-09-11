---
title: "Managing llama.cpp Dependency"
summary: "Stable release pinning, update workflow, and local overrides"
updated: 2025-09-11
---

# Managing llama.cpp Dependency

A hummingbird perches on a sturdy branch. We pin llama.cpp to a specific commit for reproducible builds and move to the next branch only after checks.

## Policy

- Pin the submodule `third_party/llama.cpp` to a specific commit.
- Update to the latest upstream stable release via an automated PR (weekly or on demand).
- Validate via CI before merging (build, tests, smoke checks).

Takeaway: Reproducible by default, up‑to‑date on a cadence.

## How Updates Work

- Workflow: `.github/workflows/bump-llama.yml` runs weekly and on demand.
  - Fetches the latest release tag from `ggerganov/llama.cpp`.
  - Checks out the tagged commit inside `third_party/llama.cpp`.
  - Commits the submodule pointer and opens a PR (`deps/llama-cpp-<tag>`).
- Script for local runs: `scripts/update_llama_release.sh --tag <tag>`.
  - Stages and commits the submodule bump locally.
  - You push your branch and open a PR.

## Local Overrides

- Use a different upstream or tag:

  ```bash
  scripts/update_llama_release.sh --repo myfork/llama.cpp --tag vX.Y.Z
  ```

- Switch back to pinned commit by checking out the main branch and running `git submodule update --init --recursive`.

## Notes on Submodule Branches

- Submodules record SHAs, not branches. We choose release tags to ground updates.
- If you prefer a moving branch (e.g., `flux-stable` in a fork), mirror the latest release tag into that branch in your fork and run:

  ```bash
  git -C third_party/llama.cpp fetch myfork flux-stable
  git -C third_party/llama.cpp checkout --detach myfork/flux-stable
  git add third_party/llama.cpp && git commit -m "deps: bump llama.cpp to flux-stable"
  ```

Takeaway: The project pins exact commits; the update workflow keeps them fresh.

