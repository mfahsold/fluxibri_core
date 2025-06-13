---
title: Open Source Strategy
summary: Plan for publishing parts of Fluxibri while keeping the main repo private.
updated: 2025-06-20
---

Fluxibri will remain the private upstream repository. A trimmed **Fluxibri Lite** repository will expose the gRPC gateway, CLI and a small worker so the community can run basic features and contribute.

Public modules:
- gRPC gateway and CLI
- small worker with retrieval components
- base Dockerfiles and a minimal Compose setup

Closed modules:
- Energy Manager Pro and advanced orchestration logic
- Big worker images and premium plugins

The public repository will include CI for linting and tests plus MkDocs documentation. Proprietary parts stay here and are consumed via submodules or GitHub Actions artifacts.

Monthly update slots keep both repos in sync. Issues and pull requests are managed openly in Fluxibri Lite.
