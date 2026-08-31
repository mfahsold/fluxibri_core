---
title: "Developer Workflow Hub"
summary: "Current entry points for native workstation, Compose, and K3s development"
updated: 2026-08-31
---

# Developer Workflow Hub

Start with the runtime profile that owns the change. The [Developer
Quickstart](../../../DEVELOPER_QUICKSTART.md) is the canonical onboarding and
repository-development loop; this page is a short routing bridge.

## Choose the current path

| Task | Current guide |
|---|---|
| Select the intended runtime profile | [Supported Runtimes](../../3_reference/Supported_Runtimes.md) |
| Set up a checkout and follow the standard development loop | [Developer Quickstart](../../../DEVELOPER_QUICKSTART.md) |
| Work on private Pi and loopback llama.cpp contracts | [Local Workstation Inference](../../3_reference/Local_Workstation_Inference.md) |
| Develop the local application/UI surface | [Open WebUI Deployment](../deploy/Open_WebUI_Deployment.md) and the [Compose README](../../../deploy/compose/README.md) |
| Build or package a Cluster service | [Advanced Build and Deployment Boundaries](Advanced_Build_Workflows.md) |
| Deploy a Cluster service | [Canonical Deployment](../deploy/CANONICAL_DEPLOYMENT.md) |
| Verify the user-facing MCP boundary | [MCP Integration Test Guide](../testing/MCP_Integration_Test_Guide.md) |

## Keep the boundaries explicit

- `native-workstation` is a host-native, loopback-only coding-agent path. Its
  deterministic router/launcher artifacts and Task 5 user-service source
  contract are implemented, including the strict private runtime-file and
  committed catalog-pair gate. Host dependency/build/model materialization and
  runtime acceptance remain pending; source integration is not runtime success
  evidence. `make local-pi-preflight` and `make local-pi-check` are read-only;
  installation, enablement, start, stop, and narrow enable-link rollback remain
  separate operator actions described in the canonical native guide.
- `compose-apps` owns local application development. Its `ui` profile includes
  Open WebUI and built-in document RAG. Local Cognee components are
  backend-only, so do not add retired UI MCP or web-search configuration.
- `cluster-k3s` owns shared services, fleet operations, and accepted end-user
  integrations. Consult [Cluster State](../../../deploy/k3s/CLUSTER_STATE.md)
  rather than copied topology, endpoints, or health claims.

Cluster mutation begins only after the selected context, render validation,
and diff review. Use `make -C deploy/k3s ...`; root-level deployment aliases
are not supported contracts.

Older specialized pages may be useful as historical context, but are not
operational instructions unless they explicitly align with the current guides
above.
