---
title: Developer Log 2025-07-18
summary: Raspberry Pi build and devstack outcome
updated: 2025-07-18
---

_A buzzing hummingbird checks the stack on a Raspberry Pi._

## Starting Point
- `fluxibri` compiled on the Pi via `CGO_ENABLED=1 go build -tags llama`.
- Buildx builder created with host networking and a local registry on port 5000.
- Model setup confirmed Phi‑1.5 and Gemma‑3n repositories.

## Build Steps
1. `./bin/fluxibri check` downloaded the models and performed a dry run.
2. `./bin/fluxibri devstack --build-images` compiled all images with Buildx.
3. After the build, `./bin/fluxibri devstack` attempted to start Redis.

## Result
The stack aborted with `no such file or directory` for `/opt/redis-stack/bin/redis-stack-server`.
The binary was missing even though the images built successfully.

**Takeaway:** Switching to the official Docker image avoids this error.
`fluxibri devstack` now starts `redis/redis-stack-server` when the local
binary is absent.
