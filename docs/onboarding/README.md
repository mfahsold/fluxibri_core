---
title: Onboarding Overview
summary: Short intro for new collaborators combining tech and business perspectives.
updated: 2026-04-30
---

# Welcome to Fluxibri

*A swift hummingbird greets each newcomer with a neon flare.*

Fluxibri keeps all documentation under version control so every contributor can browse it locally. Start the internal doc server and you will see the same structure mirrored online.

```bash
go run ./cmd/gen_doc_index
go run ./cmd/internal_doc_server
```

Open [http://127.0.0.1:8090/](http://127.0.0.1:8090/) and explore the **Onboarding** section first. The short guides introduce both the technical setup and our business vision.

- [Technical Onboarding](Collaborator_Onboarding.md) – local environment and doc server usage
- [Business Onboarding](Business_Onboarding.md) – brand mission and marketing plans
- [GitHub & VS Code Setup](GitHub_VSCode_Setup.pdf) – how to create an account, install the editor and fetch the doc server dependencies

The German translation of the business intro lives in [Business_Onboarding_de](Business_Onboarding_de.md).

Once comfortable, flutter over to the **Technical** and **Business** sections for detailed guides. If a file doesn't fit either category yet, you'll find it under **General**.

**Takeaway:** keep the doc server running while you work so new pages appear instantly. Pull updates regularly and all contributors stay in sync.
