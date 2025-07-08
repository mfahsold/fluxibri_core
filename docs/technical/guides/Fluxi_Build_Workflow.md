---
title: Fluxi Build Workflow
summary: How `fluxi build -v` compiles and starts the stack.
updated: 2026-10-05
---

# Fluxi Build Workflow

A hummingbird flits from script to script, guiding the stack to life.

This short page walks through the main steps behind `fluxi build -v` so you can anticipate each stage.

## 1. Verify prerequisites

Run `scripts/check_prerequisites.sh --strict` to confirm Docker, Buildx and other tools are available. The script also loads `.env` and warns about missing model paths early.

## 2. Download models

Fetch the default weights with:

```bash
go run ./cmd/fluxibri model setup --download
```

`fluxi.sh build` and `scripts/dev_stack.sh` call the same command when required paths are empty, but preloading the models avoids runtime prompts.

## 3. Build and start the stack

Invoke the helper after adding `fluxi` to your `$PATH`:

```bash
fluxi build -v
```

The `-v` flag shows each executed command. Add `--trace` to store a full log under `logs/fluxi.log` for troubleshooting. Behind the scenes the script compiles `llama.cpp`, builds all images and then runs Docker Compose to launch the services.

## Takeaway

Check prerequisites, download the models once and then run `fluxi build -v` for an annotated build. Add `--trace` when you need every detail.
