# Deprecated Components Archive (2026-01-20)

This directory contains documentation, scripts, and deployment manifests for components that were deprecated and replaced by **llama.cpp/llama-box** as the unified LLM inference stack.

## Migration Summary

| Component | Status | Replacement | Reason |
|-----------|--------|-------------|--------|
| **EXO** | Archived | llama.cpp | EXO v0.3.0+ is MLX-only (Apple Silicon only) |
| **KubeAI** | Archived | llama.cpp | Replaced by native llama.cpp RPC distribution |
| **Ollama** | Archived | llama.cpp | Replaced by llama.cpp with OpenAI-compatible API |
| **vLLM** | Archived | llama.cpp | Replaced by llama.cpp RPC workers |
| **Petals** | Archived | llama.cpp | Never deployed, design-phase only |
| **llmd-\*** model names | Archived | Direct model names | Obsolete naming convention |
| **Headscale** | Archived | Netbird + zrok | V2 "Elegant Stack" migration |
| **N8N KubeAI Workflows** | Archived | - | KubeAI integration deprecated |

## Directory Structure

```
deprecated-2026-01-20/
├── exo/                        # EXO distributed inference
│   ├── deploy-k3s-exo/         # K8s manifests
│   ├── *.sh                    # Operational scripts
│   └── *.md                    # Documentation
├── petals/                     # Petals swarm design (never deployed)
│   └── HETEROGENEOUS_SWARM_DESIGN.md
├── llmd/                       # Legacy model naming/routing
│   ├── Model_Name_Mapping.md
│   └── Model_Tiers_OpenWebUI.md
├── kubeai/                     # KubeAI gateway routing
│   └── Claude_Router_Setup.md
├── github-issue-templates/     # EXO/KubeAI issue templates
│   ├── topology-aware-scheduler.md
│   ├── dynamic-partitioning.md
│   └── node-capability-manifest.md
├── deploy-k3s-monitoring/      # vLLM/Ollama monitoring
│   ├── vllm-podmonitor.yaml
│   ├── ollama-metrics-svc.yaml
│   └── ollama-servicemonitor.yaml
├── infrastructure-headscale/   # Headscale VPN (replaced by Netbird)
│   ├── base/
│   └── README.md
├── infra-n8n-workflows/        # KubeAI-integrated N8N workflows
│   ├── smart-llm-router.json
│   ├── n8n-kubeai-model-monitor.json
│   └── README.md
├── deploy-compose-archive/     # Old Docker Compose files
│   └── docker-compose.*.yml
└── scripts/                    # Deprecated/unused scripts
    ├── install/
    │   └── install_n8n_router.sh
    ├── setup/
    │   ├── robust_health_watchdog.sh
    │   └── network_profiles.sh
    ├── ops/
    │   └── energy_dummy_feed.sh
    ├── checks/
    │   └── check_front_matter.sh
    ├── generate/
    │   └── generate_runtime_env.sh
    └── archive_legacy_code.sh
```

## Scripts Archival Summary

| Script | Original Location | Reason for Archival |
|--------|-------------------|---------------------|
| `install_n8n_router.sh` | `scripts/install/` | References deprecated `kubeai-system` namespace |
| `robust_health_watchdog.sh` | `scripts/setup/` | References deprecated `exo-api.fluxibri.lan` |
| `network_profiles.sh` | `scripts/setup/` | WiFi/NetworkManager setup, not relevant for server cluster |
| `energy_dummy_feed.sh` | `scripts/ops/` | Experimental energy signal testing, unused |
| `check_front_matter.sh` | `scripts/checks/` | Placeholder TODO, never implemented |
| `generate_runtime_env.sh` | `scripts/generate/` | Docker Compose env generator with Ollama/LocalAI refs |
| `archive_legacy_code.sh` | `scripts/` | Outdated archival script (references Exo as current) |

**Also removed (not archived):**
- `scripts/install/install_go_local.sh` - Wrapper delegating to bootstrap version
- `scripts/install/install_cross_compiler.sh` - Wrapper delegating to bootstrap version

## Current LLM Stack

See canonical documentation:
- **[LLM_Inference_Stack_Guide.md](../../3_reference/LLM_Inference_Stack_Guide.md)** - Pointer to current docs
- **[deploy/k3s/llama-box/MIGRATION.md](../../../deploy/k3s/llama-box/MIGRATION.md)** - Authoritative guide

## Why Archived (Not Deleted)

1. **Historical reference** - Understand design decisions
2. **Migration context** - Why current choices were made
3. **Rollback possibility** - If ever needed (unlikely)

---

*Archived: 2026-01-20*
