---
title: "Documentation Sources of Truth"
summary: "Canonical ownership map for local, Compose, and Cluster documentation"
updated: 2026-09-01
---

# Documentation Sources of Truth

Each fact has one owner. Other documents link to it instead of copying changing values.

## Project and runtime ownership

| Topic | Canonical source |
|---|---|
| Project outcome and entry paths | [README.md](../../README.md) |
| Architecture and boundary diagram | [ARCHITECTURE.md](../../ARCHITECTURE.md) |
| Agent policy | [AGENTS.md](../../AGENTS.md) |
| Developer onboarding | [DEVELOPER_QUICKSTART.md](../../DEVELOPER_QUICKSTART.md) |
| Runtime family/profile matrix | [Supported_Runtimes.md](../3_reference/Supported_Runtimes.md) |
| Native workstation contract and status | [Local_Workstation_Inference.md](../3_reference/Local_Workstation_Inference.md) |
| T14s runtime contract (stable 16K, batch 512/ubatch 512, zram 4G, swappiness 10, F16 K/V) | [Local_Workstation_Inference.md](../3_reference/Local_Workstation_Inference.md) |
| 21N1 BIOS vendor capsule (2.28 N42ET98W via USB, LVFS no cab) | [ThinkPad_T14s_Gen6_BIOS_Update_21N1.md](../2_how-to/setup/ThinkPad_T14s_Gen6_BIOS_Update_21N1.md) |
| Local application stack | [deploy/compose/README.md](../../deploy/compose/README.md) |
| Cluster architecture | [deploy/k3s/llama-box/MIGRATION.md](../../deploy/k3s/llama-box/MIGRATION.md) |
| Live nodes, IPs, endpoints, workloads | [deploy/k3s/CLUSTER_STATE.md](../../deploy/k3s/CLUSTER_STATE.md) |
| Cluster configuration | [deploy/k3s/config-global.yaml](../../deploy/k3s/config-global.yaml) |
| Inference API selection | [LLM_API_USAGE.md](../2_how-to/dev/LLM_API_USAGE.md) |
| Measured tuning | [LLM_Performance_Tuning.md](../3_reference/LLM_Performance_Tuning.md) |

## Rules

- Do not copy node counts, IPs, active endpoints, or workload health out of `CLUSTER_STATE.md`.
- Do not copy `21N1` BIOS/BMC/EC versions or `zram`/`swappiness` tunables out of [Local_Workstation_Inference.md](../3_reference/Local_Workstation_Inference.md) / [ThinkPad_T14s_Gen6_BIOS_Update_21N1.md](../2_how-to/setup/ThinkPad_T14s_Gen6_BIOS_Update_21N1.md); link to the owner instead.
- Do not call a planned native component installed or verified before its acceptance evidence exists.
- Do not transfer model IDs, context sizes, or benchmark values between native, Compose, and Cluster profiles.
- Use repository-relative links and commands that exist at the documented scope.
- Root validation commands are root targets; cluster validation commands use `make -C deploy/k3s ...`.
- Optional profiles must be named. In particular, Compose `ui` does not imply `cognee` capabilities.
- Active documentation may link to an archive index for history, but must not use an archived page as its operational source.
- `docs/.index_manifest.json` is generated inventory, not a manually curated runtime index.

## Update checklist

When runtime behavior changes:

1. Update its canonical owner.
2. Update `Supported_Runtimes.md` only if family/profile/status/ownership changes.
3. Update `README.md`, `ARCHITECTURE.md`, and `llms.txt` only if entry paths or product boundaries change.
4. Update `mkdocs.yml` when a canonical page must become navigable.
5. Run the static documentation contract, link checks, and strict MkDocs build.

## Archival policy

Archive only genuinely superseded material under `docs/7_archive/` with a dated name and historical framing. Do not bulk-delete archives, do not create `-v2`/`-old` active variants, and do not retain two active owners for one subject.
