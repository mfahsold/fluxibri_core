---
title: Repository Quickstart (step-by-step)
summary: Basic steps to clone the repo and start the internal doc server.
updated: 2025-07-09
---

*A hummingbird briefly hovers to show the way.*

This short guide explains how to clone the Fluxibri repository and browse the documentation locally.

1. Clone the repository and enter the folder:
   ```bash
   git clone https://github.com/mfahsold/llm_local.git
   cd llm_local
   ```
2. Generate the document index and start the server:
   ```bash
   scripts/run_internal_doc_server.sh --watch
   ```
   If `go.work` references modules that are missing, run the commands with `GOWORK=off`.
   On macOS/Linux you can also run:
   ```bash
   bash scripts/run_doc_server.sh
   ```
   which regenerates the index and forwards all arguments to the server.
3. Open [http://127.0.0.1:8090/](http://127.0.0.1:8090/) (or the port printed in the terminal) in your browser and explore the docs.

**Takeaway:** keep the server running while you work so new pages appear instantly. Pull updates regularly to stay in sync.

[Back to the main quickstart](Repo_Quickstart.md)
