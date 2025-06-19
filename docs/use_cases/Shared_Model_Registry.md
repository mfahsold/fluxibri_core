---
title: "Use Case: Shared Model Registry"
summary: Host GGUF models on a local HTTP server for multiple nodes.
updated: 2025-07-18
---

A hummingbird hovers over a single shelf of models, inviting every node to share the same nectar.
A makerspace or small team may run several Fluxibri nodes on the same network.
Keeping large model files in sync is easier when a single machine serves them via
HTTP. The experimental `fluxibri pull` command downloads a `.gguf` file directly
without cloning the entire repository.

## Workflow

1. Host the models under a basic web server, e.g. `nginx` or the registry image
   shipped with the repository.
2. Set `MODEL_REGISTRY` to the base URL:
   ```bash
   MODEL_REGISTRY=http://raspi.local:8080
   ```
3. Download a model on each node:
   ```bash
   go run ./cmd/model_fetcher pull microsoft/Phi-3-mini-4k-instruct-gguf models/phi3.gguf
   ```
   The helper resumes partial downloads when interrupted and can verify the
   SHA256 hash.

This approach saves disk space compared to `git lfs clone` and works well for the
**Community Makerspace Leader** persona who wants stable offline demos. The
**Solar-savvy Freelancer** can also use it to keep machines in sync without
relying on GitHub or Hugging Face bandwidth.

Running a single registry machine also keeps energy demand low. Use a cron job to mirror new weights when your network draws mostly renewable power. The download helper can be triggered from a small Slack bot so everyone refreshes models during sunny hours.

## Success Metrics

- Number of nodes pulling models successfully
- Reduction in bandwidth usage compared to direct git clones

For build commands and container setup, see [../guides/Quickstart.md](../guides/Quickstart.md).
