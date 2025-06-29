---
title: Precommit Hooks
summary: How automated checks keep the repository tidy.
updated: 2025-12-08
---

*A quick flutter sweeps across your keyboard, keeping stray crumbs away.*

Fluxibri relies on a set of **precommit hooks** to maintain a clean codebase. Each commit triggers a small swarm of checks. They format Go code, verify documentation and run tests so that contributions land smoothly.

## Hook overview

- **gofmt** – rewrites Go sources using the canonical layout.
- **go vet** and **staticcheck** – perform static analysis when `third_party/go-llama.cpp` is available.
- **go test with coverage** – runs `go test ./...` and writes `coverage.xml`.
- **check-coverage** – fails if `coverage.xml` is older than recent test output.
 - **check-docs-index** – reminds you to regenerate `docs_index.json` and `search_index.json`.
  `docs_index.json` stays untracked while `search_index.json` is versioned. Run the generator locally and commit the search index only when updating the published docs.
- **check-front-matter** – validates the `title`, `summary` and `updated` fields of staged Markdown files.

## Skipping hooks

During quick experiments you may skip individual hooks by setting the `SKIP` variable:

```bash
SKIP=go-test git commit -m "feat: draft"
```

Use `git commit --no-verify` to bypass all hooks entirely. Be sure to run `pre-commit` manually before pushing so CI sees a clean tree.

## Takeaway

These hooks act as gentle guards. Let them flutter over your changes and you will keep the repository lean while still coding at your own pace.
