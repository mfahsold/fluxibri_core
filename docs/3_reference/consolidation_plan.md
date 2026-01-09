---
title: "Consolidation plan for duplicate-title groups"
summary: "Proposed canonical files and actions to consolidate duplicate-title groups."
updated: 2026-01-09
---

# Consolidation plan for duplicate-title groups

This file lists duplicate title groups and a proposed canonical file for each.
Follow-up actions: pick canonical, merge unique content into canonical, archive duplicates with a stub.

## Options
**Proposed canonical:** `./docs/3_reference/generated/cli/fluxibri_install.md`

**Files:**
- ./docs/3_reference/generated/cli/fluxibri_install.md (canonical)
- ./docs/3_reference/generated/cli/fluxibri_self-check.md 
- ./docs/3_reference/generated/cli/fluxibri_api.md 
- ./docs/3_reference/generated/cli/fluxibri_energy_mode.md 
- ./docs/3_reference/generated/cli/fluxibri_completion_bash.md 
- ./docs/3_reference/generated/cli/fluxibri_doctor.md 
- ./docs/3_reference/generated/cli/fluxibri_voice.md 
- ./docs/3_reference/generated/cli/fluxibri_ask.md 
- ./docs/3_reference/generated/cli/fluxibri_dev-up.md 
- ./docs/3_reference/generated/cli/fluxibri_env-info.md 
- ./docs/3_reference/generated/cli/fluxibri_model.md 
- ./docs/3_reference/generated/cli/fluxibri_bootstrap-worker.md 
- ./docs/3_reference/generated/cli/fluxibri_build_schedule.md 
- ./docs/3_reference/generated/cli/fluxibri_voice_status.md 
- ./docs/3_reference/generated/cli/fluxibri_check.md 
- ./docs/3_reference/generated/cli/fluxibri_build_status.md 
- ./docs/3_reference/generated/cli/fluxibri_prompt.md 
- ./docs/3_reference/generated/cli/fluxibri_voice_transcribe.md 
- ./docs/3_reference/generated/cli/fluxibri_env_example.md 
- ./docs/3_reference/generated/cli/fluxibri_model_setup.md 
- ./docs/3_reference/generated/cli/fluxibri_monitor.md 
- ./docs/3_reference/generated/cli/fluxibri_builder_setup.md 
- ./docs/3_reference/generated/cli/fluxibri_tls.md 
- ./docs/3_reference/generated/cli/fluxibri_flight_dump.md 
- ./docs/3_reference/generated/cli/fluxibri_energy.md 
- ./docs/3_reference/generated/cli/fluxibri_model_env.md 
- ./docs/3_reference/generated/cli/fluxibri_model_remove.md 
- ./docs/3_reference/generated/cli/fluxibri_completion_powershell.md 
- ./docs/3_reference/generated/cli/fluxibri_flight.md 
- ./docs/3_reference/generated/cli/fluxibri_builder.md 
- ./docs/3_reference/generated/cli/fluxibri_up.md 
- ./docs/3_reference/generated/cli/fluxibri_model_ensure.md 
- ./docs/3_reference/generated/cli/fluxibri_completion_fish.md 
- ./docs/3_reference/generated/cli/fluxibri_api_server.md 
- ./docs/3_reference/generated/cli/fluxibri_devstack.md 
- ./docs/3_reference/generated/cli/fluxibri_build.md 
- ./docs/3_reference/generated/cli/fluxibri_model_list.md 
- ./docs/3_reference/generated/cli/fluxibri_env_fix.md 
- ./docs/3_reference/generated/cli/fluxibri_model_pull.md 
- ./docs/3_reference/generated/cli/fluxibri_api_chat.md 
- ./docs/3_reference/generated/cli/fluxibri_wol.md 
- ./docs/3_reference/generated/cli/fluxibri_dev-down.md 
- ./docs/3_reference/generated/cli/fluxibri_env.md 
- ./docs/3_reference/generated/cli/fluxibri_completion.md 
- ./docs/3_reference/generated/cli/fluxibri.md 
- ./docs/3_reference/generated/cli/fluxibri_version.md 
- ./docs/3_reference/generated/cli/fluxibri_cleanup.md 
- ./docs/3_reference/generated/cli/fluxibri_tls_doctor.md 
- ./docs/3_reference/generated/cli/fluxibri_energy_budget.md 
- ./docs/3_reference/generated/cli/fluxibri_install_stack.md 
- ./docs/3_reference/generated/cli/fluxibri_logs.md 
- ./docs/3_reference/generated/cli/fluxibri_completion_zsh.md 

**Rationale:** Prefer how-to/tutorial/reference locations; choose non-archive where possible.

**Action:** Merge unique content from duplicates into canonical, then replace duplicates with a short stub redirecting to the canonical.

## Overview
**Proposed canonical:** `./docs/2_how-to/guides/FluxiCollab.md`

**Files:**
- ./docs/4_explanation/architecture/Kubernetes_Architecture.md 
- ./docs/2_how-to/guides/FluxiCollab.md (canonical)
- ./docs/2_how-to/guides/Warp_Core_gRPC_and_WebRTC_Access.md 
- ./docs/2_how-to/guides/Orchestrator_Service_API.md 
- ./docs/2_how-to/guides/Voice_Pipeline_Integration.md 
- ./docs/2_how-to/guides/LLM_Service_API.md 
- ./docs/2_how-to/guides/Honeybadger_Service_API.md 
- ./docs/2_how-to/guides/WebRTC_Audio_Ingest.md 
- ./docs/2_how-to/guides/Warp_Artifact_Management.md 
- ./docs/2_how-to/deploy/AX_LLM_INTEGRATION_GUIDE.md 

**Rationale:** Prefer how-to/tutorial/reference locations; choose non-archive where possible.

**Action:** Merge unique content from duplicates into canonical, then replace duplicates with a short stub redirecting to the canonical.

## Protocol Documentation
**Proposed canonical:** `./docs/3_reference/generated/grpc/llm.md`

**Files:**
- ./docs/3_reference/generated/grpc/llm.md (canonical)
- ./docs/3_reference/generated/grpc/build.md 
- ./docs/3_reference/generated/grpc/honey.md 
- ./docs/3_reference/generated/grpc/voice.md 
- ./docs/3_reference/generated/grpc/grpc_api.md 

**Rationale:** Prefer how-to/tutorial/reference locations; choose non-archive where possible.

**Action:** Merge unique content from duplicates into canonical, then replace duplicates with a short stub redirecting to the canonical.

## Agent Guidelines (Redirect)
**Proposed canonical:** `./AGENTS.md`

**Files:**
- ./AGENTS.md (canonical)
- ./docs/AGENTS.md 

**Rationale:** Prefer how-to/tutorial/reference locations; choose non-archive where possible.

**Action:** Merge unique content from duplicates into canonical, then replace duplicates with a short stub redirecting to the canonical.

## README.md (moved)
**Proposed canonical:** `./pkg/backend/vllm/README.md`

**Files:**
- ./archive/experimental_2026-01-06/search_endpoint/README.md 
- ./pkg/backend/vllm/README.md (canonical)

**Rationale:** Prefer how-to/tutorial/reference locations; choose non-archive where possible.

**Action:** Merge unique content from duplicates into canonical, then replace duplicates with a short stub redirecting to the canonical.

## README (stub)
**Proposed canonical:** `./docs/onboarding/README.md`

**Files:**
- ./archive/consolidation_status_docs/README.md 
- ./docs/onboarding/README.md (canonical)

**Rationale:** Prefer how-to/tutorial/reference locations; choose non-archive where possible.

**Action:** Merge unique content from duplicates into canonical, then replace duplicates with a short stub redirecting to the canonical.

## DX Quick Reference (Redirect)
**Proposed canonical:** `./docs/2_how-to/DX_Quick_Reference.md`

**Files:**
- ./docs/DX_Quick_Reference.md 
- ./docs/2_how-to/DX_Quick_Reference.md (canonical)

**Rationale:** Prefer how-to/tutorial/reference locations; choose non-archive where possible.

**Action:** Merge unique content from duplicates into canonical, then replace duplicates with a short stub redirecting to the canonical.

## Bare Metal Optimization Quick Start
**Proposed canonical:** `./docs/1_tutorials/Bare_Metal_Optimization_Quick_Start.md`

**Files:**
- ./docs/1_tutorials/Bare_Metal_Optimization_Quick_Start.md (canonical)
- ./docs/2_how-to/Bare_Metal_Optimization_Quick_Start.md 

**Rationale:** Prefer how-to/tutorial/reference locations; choose non-archive where possible.

**Action:** Merge unique content from duplicates into canonical, then replace duplicates with a short stub redirecting to the canonical.

## Fluxibri Cluster Architecture (Canonical)
**Proposed canonical:** `./docs/4_explanation/architecture/CLUSTER_TOPOLOGY.md`

**Files:**
- ./docs/4_explanation/architecture/CLUSTER_TOPOLOGY.md (canonical)
- ./docs/4_explanation/architecture/CLUSTER_ARCHITECTURE.md 

**Rationale:** Prefer how-to/tutorial/reference locations; choose non-archive where possible.

**Action:** Merge unique content from duplicates into canonical, then replace duplicates with a short stub redirecting to the canonical.

## Distributed Multi-Architecture Build Guide
**Proposed canonical:** `./docs/2_how-to/DISTRIBUTED_MULTIARCH_BUILD_GUIDE.md`

**Files:**
- ./docs/2_how-to/DISTRIBUTED_MULTIARCH_BUILD_GUIDE.md (canonical)
- ./docs/3_reference/Multi_Arch_Build_Complete_Reference.md 

**Rationale:** Prefer how-to/tutorial/reference locations; choose non-archive where possible.

**Action:** Merge unique content from duplicates into canonical, then replace duplicates with a short stub redirecting to the canonical.

## # Prerequisites
**Proposed canonical:** `./docs/2_how-to/guides/Cline_VSCode_Integration.md`

**Files:**
- ./docs/2_how-to/guides/Cline_VSCode_Integration.md (canonical)
- ./docs/2_how-to/guides/Precommit_Hooks.md 

**Rationale:** Prefer how-to/tutorial/reference locations; choose non-archive where possible.

**Action:** Merge unique content from duplicates into canonical, then replace duplicates with a short stub redirecting to the canonical.

## # Usage
**Proposed canonical:** `./docs/2_how-to/guides/Benchmarking.md`

**Files:**
- ./docs/2_how-to/guides/Benchmarking.md (canonical)
- ./docs/2_how-to/guides/Worker_Batcher.md 

**Rationale:** Prefer how-to/tutorial/reference locations; choose non-archive where possible.

**Action:** Merge unique content from duplicates into canonical, then replace duplicates with a short stub redirecting to the canonical.

