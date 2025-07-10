---
title: LLM Emulator How-To
summary: Launch the ARM emulator to test Fluxibri on x86 machines.
updated: 2026-10-15
---

# LLM Emulator How-To

*A tiny hummingbird peers into a virtual nest.*

This guide explains how to run Fluxibri's ARM builds through the QEMU emulator. It pairs with the short tip in the main [README](../../../README.md#cross-platform-builds).

## Launch the emulator

Docker registers the necessary binary formats with a single command:

```bash
docker run --rm --privileged tonistiigi/binfmt:latest
```

Run this once on the host. Docker will then automatically start the emulator whenever you execute an ARM binary or container.

## Verify

With the emulator active you can run the example from the README directly:

```bash
./fluxibri --help
```

The command should print the CLI usage without manual flags.

---
