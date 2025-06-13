---
title: Development Principles
summary: Core guidelines for coding and build processes.
updated: 2025-06-13
---

# Development Principles

This project follows a few simple rules to keep the codebase robust and easy to understand:

1. **Test-driven development** – Whenever you add a feature or fix a bug, create or update tests first. Automated checks run in CI; local runs are optional.
2. **Clear feedback** – Build scripts like `build_everything.sh` print progress messages and stop on errors, so you immediately know which step failed.
3. **Platform-specific compilation** – Cross-compiling to ARM64 uses the `aarch64-linux-gnu-gcc` toolchain only for that platform. The script skips the ARM build if the compiler is missing, so AMD64 builds still succeed.

These principles help new contributors navigate the repository and make troubleshooting easier.
