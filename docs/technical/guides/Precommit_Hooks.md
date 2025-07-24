---
title: Precommit Hooks
summary: How automated checks keep the repository tidy.
updated: 2026-12-17
---

*A quick flutter sweeps across your keyboard, keeping stray crumbs away.*

Fluxibri relies on a set of **precommit hooks** to keep the codebase tidy. Each commit triggers a small swarm of checks that format Go code and verify documentation so contributions land smoothly.

## Prerequisites

Install `pre-commit` once via `pipx install pre-commit` or your package manager. Go tools such as `gofmt`, `go vet` and `staticcheck` need to be available in `PATH`.

A shared Go cache keeps the flock swift:

```bash
export GOMODCACHE=$HOME/.cache/go-mod
export GOCACHE=$HOME/.cache/go-build
```

`pre-commit` reuses modules and compiled objects from these folders so subsequent flights start instantly.

## Hook overview

- **gofmt** – rewrites Go sources using the canonical layout.
- **go vet** and **staticcheck** – perform static analysis once the `llama.cpp` library is present. `staticcheck` runs with `--exclude SA1019` until the gRPC packages are upgraded (tracked separately in the backlog).
- **check-front-matter** – validates the `title`, `summary` and `updated` fields of staged Markdown files.
- **check-quickstart-snippets** – ensures the README and CLI guide contain the
  same quickstart commands.

## Skipping hooks

During quick experiments you may skip individual hooks by setting the `SKIP` variable:

```bash
SKIP=staticcheck git commit -m "feat: draft"
```

The variable accepts a comma-separated list of hook IDs:

```bash
SKIP=staticcheck pre-commit run
```
### Quick loops with `dev_precommit.sh`

*A quick wingbeat tests the waters without summoning the whole flock.*

Run `scripts/dev_precommit.sh` from the project root to invoke the lightweight hook set.
Alternatively run `make precommit` to execute the full hook suite once.

Install `pre-commit` once via:

```bash
pipx install pre-commit
```

Any extra arguments are passed straight to `pre-commit`. Override `SKIP` if you want to disable a different subset of hooks:

```bash
SKIP=staticcheck scripts/dev_precommit.sh --files pkg/example.go
```


Use `git commit --no-verify` to bypass all hooks entirely. Be sure to run `pre-commit` manually before pushing so CI sees a clean tree.

## Takeaway

These hooks act as gentle guards. Let them flutter over your changes and you will keep the repository lean while still coding at your own pace.
