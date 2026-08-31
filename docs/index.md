---
title: "Fluxibri Documentation Hub"
summary: "Entry map for native workstation, local application, and K3s workflows"
updated: 2026-08-30
---

# Fluxibri Documentation Hub

Fluxibri is a local-first inference and application stack with one-machine and K3s operating profiles.

## Choose a path

| Goal | Canonical guide |
|---|---|
| Native coding agent on one workstation | [Local Workstation Inference](3_reference/Local_Workstation_Inference.md) |
| Local UI/application integration | [Compose application stack](../deploy/compose/README.md) |
| Cluster operation | [Dynamic cluster state](../deploy/k3s/CLUSTER_STATE.md) |
| Compare all supported profiles | [Supported Runtimes](3_reference/Supported_Runtimes.md) |
| New developer onboarding | [Developer Quickstart](../DEVELOPER_QUICKSTART.md) |
| AI-agent repository policy | [AGENTS.md](../AGENTS.md) |

The native Pi path is partially implemented: contracts, pins, operator foundations, consolidation, the static catalog, and deterministic router/launcher source artifacts exist; source installation, user service, host installation, runtime acceptance, and extensions are pending.

## Documentation structure

| Section | Purpose |
|---|---|
| [Tutorials](1_tutorials/) | learn through a guided scenario |
| [How-to](2_how-to/) | complete an operational task |
| [Reference](3_reference/) | inspect contracts, commands, and APIs |
| [Explanation](4_explanation/) | understand architecture and trade-offs |
| [Development](5_development/) | contribute and verify |
| [Business](6_business/) | product scope and requirements |

## Core non-mutating checks

```bash
bash scripts/checks/check-local-pi-assets.sh docs
docker compose -f deploy/compose/docker-compose.yml config --quiet
make -C deploy/k3s validate
make -C deploy/k3s diff
```

The [documentation ownership map](5_development/Documentation_Sources.md) identifies the source of truth for every changing runtime fact. Historical material is in [the archive](7_archive/) and is not an active runbook.
