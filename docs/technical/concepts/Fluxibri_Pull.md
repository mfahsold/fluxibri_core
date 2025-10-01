---
title: Fluxibri Pull Concept
summary: Vision for a simple HTTP-based model downloader
updated: 2025-07-17
---

The hummingbird seeks only the sweetest nectar, fetching weights without the
overhead of a full clone.

`fluxibri pull` aims to replace Git LFS for model downloads when users want a
minimal setup. Instead of cloning entire repositories, the command fetches the
model file directly via HTTP. Repository IDs like `microsoft/Phi-3-mini-4k-instruct-gguf`
are expanded to URLs using the optional `MODEL_REGISTRY` base URL (defaulting to
`https://huggingface.co`).

The early stub in `pkg/modelpull` supports:

- converting repo IDs and paths into URLs
- resuming interrupted downloads via HTTP range requests
- verifying the SHA256 checksum
- optionally checking GGUF headers when downloading `.gguf` weights
- streaming writes through a reusable 32&nbsp;KiB buffer to keep memory usage low

Planned improvements include a local cache to skip unchanged files, registry
authentication and progress reporting similar to `git lfs`. Once complete, the
command will integrate into the main `fluxibri` CLI, but for now it remains a
hidden feature while container builds take priority.

## Use Case

A local model registry is handy when several nodes share the same network. The
community makerspace persona can host a simple HTTP server and point all devices
to it with `MODEL_REGISTRY`. The `fluxibri pull` stub downloads the model file
directly—whether `.gguf`, `.onnx` or another supported format—and resumes if the
transfer is interrupted.

See [Use Case: Shared Model Registry](../use_cases/Shared_Model_Registry.md) for
a walkthrough.

For the current implementation, see [Model Management](../guides/Model_Management.md).
