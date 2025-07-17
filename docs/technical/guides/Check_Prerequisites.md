---
title: Check Prerequisites
summary: Verify llama.cpp and Redis Stack before running tests.
updated: 2026-12-15
---

*A nimble hum checks that our tools are in place.*

`config.CheckPrerequisites` confirms the compiled `llama.cpp` archives and waits for the Redis Stack container to report a healthy status. Use the helper script to run this check from any shell or invoke the Makefile target:

```bash
scripts/check_prereqs.sh
# or
make check-prereqs
```

The script builds the `check_prereqs` binary on first run and exits with `0` when all dependencies are present. A non-zero exit code hints that either the libraries are missing or Redis isn't available.

**Takeaway:** run `scripts/check_prereqs.sh` or `make check-prereqs` whenever your environment changes to ensure tests and services start smoothly.
