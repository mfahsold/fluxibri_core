---
title: "Legacy Deployment Guides Archive (2026-01-09)"
summary: "Archived deployment documentation from 2025-11 that has been superseded or consolidated"
archived_date: 2026-01-09
reason: "Documentation consolidation to DRY/KISS principles; these guides reference experimental or deprecated infrastructure"
---

# Legacy Deployment Guides Archive

**Archived:** 2026-01-09  
**Reason:** Documentation consolidation and DRY principle enforcement

This directory contains deployment guides archived during the January 2026 documentation cleanup. These guides were written in late 2025 and reference infrastructure that has since been replaced, consolidated, or determined to be experimental.

## 📌 Why These Were Archived

1. **Superseded by 2026-01 Guides**
   - `GPU_INFERENCE_DEPLOYMENT.md` (2026-01-09) is the canonical source for all inference deployment
   - Old K3s guides replaced by `DEPLOYMENT_SYSTEM_OVERVIEW.md` (2026-01-06)
   - MCP deployment covered by `MCP_Multiarch_Deployment.md` (2026-01-07)

2. **KubeAI References**
   - `Add_Second_Pi5_to_KubeAI_Cluster.md` - KubeAI was experimental, replaced by Exo
   - `OPEN_WEBUI_KubeAI_Configuration.md` - Referenced deprecated KubeAI gateway

3. **Experimental Hardware/Services**
   - `Axera_Benchmark_Matrix.md` - Axera NPU integration was experimental
   - `Depth_Anything_V3_Helm_Setup.md` - Customer project, not core infrastructure
   - `Qdrant_Helm_Setup.md` - Vector DB not part of current stack

4. **Consolidated Into SOTA Docs**
   - `K3s_Best_Practices.md` → See `AGENTS_V2.md` (sections on SOTA practices)
   - `K3s_Worker_Quick_Start.md` → See `Raspberry_Pi_5_Quick_Setup.md` (current)
   - `Multinode_Quick_Reference.md` → See `DEPLOYMENT_SYSTEM_OVERVIEW.md` (current)

## 🔗 Canonical Sources (Use These Instead)

| Purpose | Current Document |
|---------|-----------------|
| **GPU Inference** | [GPU_INFERENCE_DEPLOYMENT.md](../../2_how-to/deploy/GPU_INFERENCE_DEPLOYMENT.md) (2026-01-09) |
| **MCP Deployment** | [MCP_Multiarch_Deployment.md](../../2_how-to/deploy/MCP_Multiarch_Deployment.md) (2026-01-07) |
| **Deployment Overview** | [DEPLOYMENT_SYSTEM_OVERVIEW.md](../../2_how-to/deploy/DEPLOYMENT_SYSTEM_OVERVIEW.md) (2026-01-06) |
| **Agent Guidelines** | [AGENTS_V2.md](../../../AGENTS_V2.md) (2026-01-06) |
| **Developer Workflows** | [DX_Quick_Reference.md](../../2_how-to/dev/DX_Quick_Reference.md) (2026-01-07) |
| **Raspberry Pi Setup** | [Raspberry_Pi_5_Quick_Setup.md](../../2_how-to/deploy/Raspberry_Pi_5_Quick_Setup.md) |

## 📂 Files in This Archive

- `Add_Second_Pi5_to_KubeAI_Cluster.md` - KubeAI setup (deprecated)
- `Axera_Benchmark_Matrix.md` - NPU benchmarks (experimental)
- `Depth_Anything_V3_Helm_Setup.md` - Customer project
- `Fluxibri_Platform_Services_Overview.md` - Superseded by DEPLOYMENT_SYSTEM_OVERVIEW.md
- `K3s_Best_Practices.md` - See AGENTS_V2.md for current best practices
- `K3s_GitOps_Guide.md` - Experimental, not core workflow
- `K3s_Production_Deployment_Guide.md` - Superseded by GPU_INFERENCE_DEPLOYMENT.md
- `K3s_Worker_Node_Setup.md` - Superseded by more specific guides
- `K3s_Worker_Quick_Start.md` - See Raspberry_Pi_5_Quick_Setup.md
- `Multinode_Quick_Reference.md` - See DEPLOYMENT_SYSTEM_OVERVIEW.md
- `OPEN_WEBUI_KubeAI_Configuration.md` - KubeAI deprecated
- `Open_WebUI_Community_Tools_Guide.md` - Legacy Open WebUI guide
- `Open_WebUI_UX_Optimization_Settings.md` - Legacy UI optimization
- `Qdrant_Helm_Setup.md` - Vector DB not in current stack
- `Repository_Idempotency_Guide.md` - Idempotency covered in current docs
- `Service_Worker_Onboarding.md` - Legacy service onboarding

## ✅ What to Do If You Need Content From These Files

1. **Search current docs first** - Most content has been consolidated into newer guides
2. **Check Git history** - `git log --follow docs/2_how-to/deploy/FILE.md` to see what changed
3. **Look for canonical sources** - See table above
4. **File an issue** - If you find missing content, let us know so we can integrate it into current docs

## 🔄 Recovery

To recover an archived file:

```bash
git mv docs/7_archive/deployment_guides_legacy_2026-01-09/FILENAME.md docs/2_how-to/deploy/FILENAME.md
```

---

**Archive Created:** 2026-01-09  
**DRY/KISS Initiative:** Consolidating documentation to single sources of truth
