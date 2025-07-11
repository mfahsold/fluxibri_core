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
   Fehlt `./fluxibri`, findest du den Build-Hinweis im [Onboarding Overview](README.md).
2. Abhängigkeiten installieren und den Server starten:
   ```bash
   ./fluxibri install --yes
   go run ./cmd/internal_doc_server --watch
   # legacy: bash scripts/run_doc_server.sh
   ```
   Der Installer ruft `sudo -v` auf, sodass du dein Passwort nur einmal eingeben musst.
   Wenn `go.work` fehlende Module referenziert, führe die Befehle mit
   `GOWORK=off` aus.
3. Open [http://127.0.0.1:8090/](http://127.0.0.1:8090/) (or the port printed in the terminal) in your browser and explore the docs.

**Takeaway:** keep the server running while you work so new pages appear instantly. Pull updates regularly to stay in sync.

[Back to the main quickstart](Repo_Quickstart.md)
