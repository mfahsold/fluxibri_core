---
title: Repository Quickstart
summary: Basic steps to clone the repo and view Fluxibri docs locally.
updated: 2025-07-15
---

*A hummingbird's swift dive reveals the heart of Fluxibri.*

This short guide shows how to clone the repository and browse the documentation offline.

1. Clone the project and enter the folder:
   ```bash
   git clone https://github.com/mfahsold/fluxibri_core.git
   cd fluxibri_core
   ```
   `scripts/quickstart.sh` already compiles `fluxibri` for you. Read the [quickstart note](../snippets/quickstart_commands.md#redis-password) if you set a Redis password or start Redis manually.
   See the [Onboarding Overview](README.md) only when you require a custom build.
2. Follow the [Documentation Build Guide](../technical/guides/Documentation_Build.md) to start the internal server.
3. Open [http://127.0.0.1:8090/](http://127.0.0.1:8090/) (or the port shown in the terminal) in your browser and explore the docs.

**Takeaway:** keep the server running while you work so new pages appear instantly. Stay in sync by pulling updates regularly.

[Step-by-step version](Repo_Quickstart_de.md)
