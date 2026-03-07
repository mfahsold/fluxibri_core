---
title: "Test-Driven Workflow"
summary: "Minimal red-green-refactor workflow for implementing and validating changes in Fluxibri."
updated: 2026-01-09
---

*A restless hummingbird fails fast before soaring high.*

Fluxibri relies on a strict test-driven rhythm. Every change starts with
a failing test so we know the code is needed. Follow this loop:

1. **State the intent** -- capture the expected behaviour in an issue
    or comment.
2. **Write a failing Go test** inside the matching package or under
    `tests/`.
3. **Run `go test ./...`** (or `make test`) and watch it fail.
4. **Implement the feature or fix** until the test passes.
5. **Run the tests again** to confirm everything is green.
6. **Refactor** while keeping tests intact.
7. **Commit and repeat** for the next small task.

The Makefile's `test` target compiles with the proper CGO flags and
aborts when prerequisites like `llama.cpp` are missing. Coverage reports
update automatically.

**Takeaway:** small failing tests guide each step so our hummingbird
codebase stays nimble.
