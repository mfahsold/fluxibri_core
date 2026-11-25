---
title: "How-To Guides"
summary: "Current task-oriented entry points for Fluxibri's supported runtime profiles"
updated: 2026-08-30
---

# How-To Guides

Choose the runtime owner before following a task guide. Fluxibri has two
runtime families—Local and Cluster—and three profiles; a local workflow is
not a substitute for a Cluster operation.

## Start with the owning profile

| Need | Current guide |
|---|---|
| Choose a profile and set up a development checkout | [Developer Quickstart](../../DEVELOPER_QUICKSTART.md) |
| Compare Local and Cluster ownership | [Supported Runtimes](../3_reference/Supported_Runtimes.md) |
| Work on the native Pi plus loopback llama.cpp contract | [Local Workstation Inference](../3_reference/Local_Workstation_Inference.md) |
| Run a ternary 27B model on an Apple Silicon workstation | [Bonsai 2.5 on Apple Silicon](hardware/APPLE_SILICON_BONSAI_MLX.md) |
| Run the local application stack or its UI | [Open WebUI Deployment](deploy/Open_WebUI_Deployment.md) and the [Compose README](../../deploy/compose/README.md) |
| Deploy or operate shared K3s services | [Canonical Deployment](deploy/CANONICAL_DEPLOYMENT.md) and current [Cluster State](../../deploy/k3s/CLUSTER_STATE.md) |
| Build or package a Cluster service | [Advanced Build and Deployment Boundaries](dev/Advanced_Build_Workflows.md) |
| Check the user-facing MCP boundary | [MCP Integration Test Guide](testing/MCP_Integration_Test_Guide.md) |

## Runtime boundary at a glance

- **Native workstation** is the private, loopback-only Pi and llama.cpp path.
  Its current implementation status is partial; do not present its design or
  pending lifecycle commands as a runnable installation.
- **Local Compose** is the application and integration surface. The `ui`
  profile provides Open WebUI and built-in document RAG. The `cognee` profile
  is backend-only and does not make web search or persistent-memory tools
  available in the local UI.
- **Cluster K3s** owns shared services and accepted end-user integrations.
  Read current state and validate the selected context before any mutation.

Specialized pages that do not state a current owner and verification boundary
are historical or exploratory context, not an alternative operational path.

**Back to:** [Documentation Hub](../index.md)
