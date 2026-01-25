---
title: "Development Principles"
updated: 2026-01-09
---

# Development Principles

This project follows a few simple rules to keep the codebase robust and
easy to understand. See `CONTRIBUTING.md` for pull-request guidelines:

1.  **Test-driven development** -- Whenever you add a feature or fix a
    bug, create or update tests first. Automated checks run in CI, and
    local runs are required. See [Test Driven
    Workflow](Test_Driven_Workflow.md) for a quick checklist. Follow
    this cycle for each change:

        1.  Describe the expected behaviour.
        2.  Write a failing Go test.
        3.  Run `go test ./...` to confirm the failure.
        4.  Implement the code.
        5.  Update the test as needed.
        6.  Run the tests again until they pass.
        7.  Iterate for the next small task.

2.  **Clear feedback** -- Build commands like `fluxibri build` print
    progress messages and stop on errors, so you immediately know which
    step failed.

3.  **Fail fast** -- Verify prerequisites and the checksums of *every*
    downloaded artifact before a script proceeds. This covers model
    weights, container images and helper snapshots like `llama.cpp`.
    Abort immediately when a file is missing or the digest differs. The
    pragmatic philosophy is described in [The Pragmatic
    Programmer](https://pragprog.com/titles/tpp20/the-pragmatic-programmer/).

4.  **Platform-specific compilation** -- Cross-compiling to ARM64 uses
    the `aarch64-linux-gnu-gcc` toolchain only for that platform. The
    script skips the ARM build if the compiler is missing, so AMD64
    builds still succeed.

5.  **Consistent dependencies** -- Go modules track all third-party
    packages. Run `go get -u ./...` followed by `go mod tidy` to upgrade
    them and clean up unused entries.

6.  **Stay current with stable releases** -- Use the latest stable Go
    version and update module dependencies regularly.
    `scripts/check_module_updates.sh` helps track available upgrades.
    Email notification is currently a stub until a real service is
    integrated.

7.  **Aim for the newest libraries** -- Fluxibri adopts the latest
    stable version of each dependency whenever feasible. Only stick to
    an older release when the update fails on a supported platform or
    breaks essential features.

These principles help new contributors navigate the repository and make
troubleshooting easier.
