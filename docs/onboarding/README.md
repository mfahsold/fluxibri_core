---
title: Onboarding Overview
summary: Short intro for new collaborators combining tech and business perspectives.
updated: 2026-09-27
---

# Welcome to Fluxibri

*A swift hummingbird greets each newcomer with a neon flare.*

Fluxibri keeps all documentation under version control so every contributor can browse it locally. Clone the repository and run the desktop app or MkDocs to see the same structure mirrored online. The commands below are pulled from `../snippets/quickstart_commands.md`, which is our single source of truth for the setup steps.

--8<-- "../snippets/quickstart_commands.md"
The installer reuses your sudo session so the password is required only once.
The Bash helper remains for convenience when the Go toolchain is unavailable.
`scripts/quickstart.sh` builds the `fluxibri` binary automatically. See [the quickstart note](../snippets/quickstart_commands.md#redis-password) if you use a Redis password or launch Redis manually.
Run `go build -ldflags "-s -w" -o fluxibri ./cmd/fluxibri` only when you need a custom build or cross‑compile.

Open [http://127.0.0.1:8000/](http://127.0.0.1:8000/) after running `mkdocs serve` and explore the **Onboarding** section first. The short guides introduce both the technical setup and our business vision.

- [Technical Onboarding](Collaborator_Onboarding.md) – local environment and doc server usage
- [Business Onboarding](Business_Onboarding.md) – brand mission and marketing plans
- [GitHub & VS Code Setup](GitHub_VSCode_Setup.pdf) – how to create an account, install the editor and fetch the doc server dependencies

A step-by-step variant lives in [Business_Onboarding_de](Business_Onboarding_de.md).

Once comfortable, flutter over to the **Technical** and **Business** sections for detailed guides. If a file doesn't fit either category yet, you'll find it under **General**.

**Takeaway:** keep the MkDocs preview running while you work so new pages appear instantly. Pull updates regularly and all contributors stay in sync.
