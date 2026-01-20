# Deprecated Components Archive (2026-01-20)

This directory contains documentation, scripts, and deployment manifests for components that were deprecated and replaced by **llama.cpp/llama-box** as the unified LLM inference stack.

## Migration Summary

| Component | Status | Replacement | Reason |
|-----------|--------|-------------|--------|
| **EXO** | Archived | llama.cpp | EXO v0.3.0+ is MLX-only (Apple Silicon only) |
| **KubeAI** | Archived | llama.cpp | Replaced by native llama.cpp RPC distribution |
| **Ollama** | Archived | llama.cpp | Replaced by llama.cpp with OpenAI-compatible API |
| **Petals** | Archived | llama.cpp | Never deployed, design-phase only |
| **llmd-\*** model names | Archived | Direct model names | Obsolete naming convention |

## Directory Structure

```
deprecated-2026-01-20/
├── exo/                    # EXO distributed inference
│   ├── deploy-k3s-exo/     # K8s manifests
│   ├── *.sh                # Operational scripts
│   └── *.md                # Documentation
├── petals/                 # Petals swarm design (never deployed)
│   └── HETEROGENEOUS_SWARM_DESIGN.md
├── llmd/                   # Legacy model naming/routing
│   ├── Model_Name_Mapping.md
│   └── Model_Tiers_OpenWebUI.md
├── kubeai/                 # KubeAI gateway routing
│   └── Claude_Router_Setup.md
└── scripts/                # Deprecated/unused scripts
    ├── install/
    │   └── install_n8n_router.sh    # References kubeai-system
    ├── setup/
    │   ├── robust_health_watchdog.sh # References exo-api
    │   └── network_profiles.sh       # WiFi setup (not cluster-relevant)
    ├── ops/
    │   └── energy_dummy_feed.sh      # Experimental, unused
    ├── checks/
    │   └── check_front_matter.sh     # Placeholder TODO, never implemented
    ├── generate/
    │   └── generate_runtime_env.sh   # Docker Compose env with Ollama/LocalAI refs
    └── archive_legacy_code.sh        # Outdated archival script (mentions Exo as current)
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
