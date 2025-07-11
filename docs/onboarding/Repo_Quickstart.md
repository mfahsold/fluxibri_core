---
title: Repository Quickstart
summary: Basic steps to clone the repo and view Fluxibri docs locally.
updated: 2025-06-23
---

*A hummingbird's swift dive reveals the heart of Fluxibri.*

This short guide shows how to clone the repository and browse the documentation offline.

1. Clone the project and enter the folder:
   ```bash
   git clone https://github.com/mfahsold/llm_local.git
   cd llm_local
   ```
   If `./fluxibri` is missing, see the [Onboarding Overview](README.md) for CLI build instructions.
2. Generate the document index and start the internal server:
   ```bash
   ./fluxibri install --yes
   go run ./cmd/internal_doc_server --watch
   # legacy: scripts/run_internal_doc_server.sh --watch
   ```
   `sudo -v` is invoked automatically so you won't be asked again during this step.
   If `go.work` references modules you do not have yet, prefix the commands with `GOWORK=off`.
3. Open [http://127.0.0.1:8090/](http://127.0.0.1:8090/) (or the port shown in the terminal) in your browser and explore the docs.

**Takeaway:** keep the server running while you work so new pages appear instantly. Stay in sync by pulling updates regularly.

[Step-by-step version](Repo_Quickstart_de.md)
