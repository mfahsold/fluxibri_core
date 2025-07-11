---
title: Onboarding Overview
summary: Short intro for new collaborators combining tech and business perspectives.
updated: 2026-04-30
---

# Welcome to Fluxibri

*A swift hummingbird greets each newcomer with a neon flare.*

Fluxibri keeps all documentation under version control so every contributor can browse it locally. Clone the repository and start the internal doc server to see the same structure mirrored online.

```bash
git clone https://github.com/mfahsold/llm_local.git
cd llm_local
./fluxibri install --yes
go run ./cmd/internal_doc_server --watch
# legacy: scripts/run_internal_doc_server.sh --watch
```
The installer reuses your sudo session so the password is required only once.
The Bash helper remains for convenience when the Go toolchain is unavailable.

Open [http://127.0.0.1:8090/](http://127.0.0.1:8090/) and explore the **Onboarding** section first. The short guides introduce both the technical setup and our business vision.

- [Technical Onboarding](Collaborator_Onboarding.md) – local environment and doc server usage
- [Business Onboarding](Business_Onboarding.md) – brand mission and marketing plans
- [GitHub & VS Code Setup](GitHub_VSCode_Setup.pdf) – how to create an account, install the editor and fetch the doc server dependencies

A step-by-step variant lives in [Business_Onboarding_de](Business_Onboarding_de.md).

Once comfortable, flutter over to the **Technical** and **Business** sections for detailed guides. If a file doesn't fit either category yet, you'll find it under **General**.

**Takeaway:** keep the doc server running while you work so new pages appear instantly. Pull updates regularly and all contributors stay in sync.
