---
title: Repository Quickstart (step-by-step)
summary: Basic steps to clone the repo and launch the docs locally.
updated: 2025-07-15
---

*A hummingbird briefly hovers to show the way.*

This short guide explains how to clone the Fluxibri repository and browse the documentation locally.

1. Clone the repository and enter the folder:
   ```bash
   git clone https://github.com/mfahsold/fluxibri_core.git
   cd fluxibri_core
   ```
   `scripts/quickstart.sh` baut `fluxibri` automatisch. Siehe [die Quickstart-Notiz](../snippets/quickstart_commands.md#redis-password), falls ein Redis-Passwort gesetzt ist oder Redis manuell gestartet wird.
   Sieh nur bei eigenen Builds ins [Onboarding Overview](README.md).
2. Abhängigkeiten installieren und die Desktop-App öffnen:
   ```bash
   cd FluxiDesk
   task dev
   # installiere das Tool falls nötig
   # go install github.com/go-task/task/v3/cmd/task@latest
   ```
   Ohne Go-Toolchain kannst du `mkdocs serve` verwenden.
3. Öffne die angezeigte Adresse in deinem Browser und erkunde die Docs.

**Takeaway:** Lass die App laufen, damit neue Seiten sofort sichtbar sind. Ziehe regelmäßig Updates, um auf dem neuesten Stand zu bleiben.

[Back to the main quickstart](Repo_Quickstart.md)
