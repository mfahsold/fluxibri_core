---
title: "Experimental Components Archive Analysis"
summary: Analysis of experimental/development components for archival in KI-Lab semi-dev deployment
updated: 2025-12-03
---

# Experimental Components Archive Analysis

## Purpose

This document analyzes which components in the Fluxibri repository are experimental/learning tools vs. production-critical for the **KI-Lab semi-dev cluster environment**. Components identified as non-essential should be archived to reduce maintenance burden and improve clarity.

## Production Services (MUST KEEP)

Based on `deploy/k3s/BASE_SERVICES_STATUS.md` and `deploy/k3s/STRATEGY.md`, these are **essential production services**:

### Core Services
- **KubeAI**: Model management and inference (OpenAI-compatible API)
- **Ollama**: LLM backend for lightweight models
- **Open WebUI**: Primary user interface for LLM chat
- **n8n**: Workflow automation platform
- **Traefik**: Ingress controller (routing, SSL/TLS)
- **Prometheus + Grafana**: Monitoring and observability
- **CoreDNS**: Cluster DNS resolution

### AI/ML Workloads
- **ComfyUI**: Image generation workflows (KEDA autoscaling)
- **Montage-AI**: Video editing with LLM creative director
- **SearxNG**: Privacy-preserving web search

### Infrastructure
- **MinIO**: Object storage
- **PostgreSQL**: Database for n8n workflows
- **NFS Storage**: Shared AI model cache (500Gi)
- **Docker Registry**: Local image registry

### Cluster Management
- **K3s**: Kubernetes distribution
- **Flannel/WireGuard**: CNI networking
- **Headscale**: VPN mesh for remote access

## Experimental Components (CANDIDATES FOR ARCHIVAL)

### 1. cmd/experimental/ (33 experimental CLI tools)

**Purpose**: Learning, prototyping, and experimentation during development

**Archive Candidates** (HIGH PRIORITY):
```
cmd/experimental/benchmark_tokens       # Token counting experiments
cmd/experimental/bitnet_cli            # BitNet quantization testing
cmd/experimental/chaos_monkey          # Chaos engineering experiments
cmd/experimental/chatui                # Alternative chat UI prototype
cmd/experimental/config_demo           # Configuration system demo
cmd/experimental/conky_exporter        # Desktop widget exporter
cmd/experimental/detailed_prompt_test  # Prompt engineering tests
cmd/experimental/devstack              # Development environment prototype
cmd/experimental/localai-middleware    # LocalAI integration prototype
cmd/experimental/memvid_*              # Memory video experiments (4 tools)
cmd/experimental/menu                  # CLI menu system prototype
cmd/experimental/mock_ax_llm_server    # Mock Axera LLM server
cmd/experimental/net_watch_exporter    # Network monitoring prototype
cmd/experimental/network_setup         # Network configuration tool
cmd/experimental/npu_prompt            # NPU inference testing
cmd/experimental/orchestrator-status-api # Status API prototype
cmd/experimental/phi_mini_embed_server # Alternative embedding server
cmd/experimental/ragnarok              # RAG system prototype
cmd/experimental/real_inference_server # Inference server experiments
cmd/experimental/real_world_prompts    # Prompt testing suite
cmd/experimental/search_endpoint       # Search API prototype
cmd/experimental/test_latent_*         # Latent reasoning tests (2 tools)
cmd/experimental/test_qwen_*           # Qwen model testing (2 tools)
cmd/experimental/worker_batcher        # Worker batching experiments
```

**Justification**: These are development/learning tools that served their purpose in understanding:
- Alternative architectures (localai-middleware, ragnarok)
- Performance testing (benchmark_tokens, memvid_*)
- Hardware integration (npu_prompt, mock_ax_llm_server)
- Prototype UIs (chatui, menu)

**Production Replacement**:
- `benchmark_tokens` → Use Prometheus metrics
- `chaos_monkey` → Use K8s pod disruption budgets
- `memvid_*` → Montage-AI is production solution
- `search_endpoint` → SearxNG is production solution

**Keep (LOW PRIORITY ARCHIVE)**:
```
cmd/experimental/onnx_inference_server  # May be useful for future ONNX models
```

### 2. deploy/k3s/experimental/ (3 experimental deployments)

**Archive Candidates**:
```
deploy/k3s/experimental/depth-anything/  # Vision model API prototype
deploy/k3s/experimental/mcpo/            # MCPO (alternative UI)
deploy/k3s/experimental/petals/          # Petals P2P LLM swarm
```

**Justification**:
- **Depth Anything**: Listed as "❌ New Requirement" in STRATEGY.md but never deployed
- **MCPO**: Alternative to Open WebUI, no longer needed
- **Petals**: P2P distributed inference experiment, replaced by KubeAI distributed architecture

**Production Replacement**:
- Depth Anything → Can be re-implemented as KubeAI model if needed
- MCPO → Open WebUI is production UI
- Petals → KubeAI + vLLM provides distributed inference

### 3. deploy/k3s/debug/ (3 debug utilities)

**Archive Candidates**:
```
deploy/k3s/debug/config-fixer.yaml      # One-time config fix job
deploy/k3s/debug/config-inspector.yaml  # Configuration inspection pod
deploy/k3s/debug/k3s-restarter.yaml     # K3s restart automation
```

**Justification**: These are emergency repair tools, not production services. Keep in archive for disaster recovery scenarios.

### 4. deploy/k3s/_misc/ (Miscellaneous manifests)

**Review Needed**: Check if these are actively used or legacy configurations.

```
deploy/k3s/_misc/bases/    # Kustomize bases (may be in use)
deploy/k3s/_misc/configs/  # Configuration files
deploy/k3s/_misc/jobs/     # One-time job definitions
deploy/k3s/_misc/overlays/ # Kustomize overlays
```

**Action**: Review contents before archiving.

### 5. examples/ (8 example files)

**Archive Candidates**:
```
examples/example_advanced_inference.py   # Python inference tutorial
examples/example_simple_inference.py     # Python inference tutorial
examples/MINIMAL_SETTINGS.json           # VSCode settings example
examples/cline-vscode-settings.json      # Cline AI assistant config
examples/vscode-settings-ready-to-use.json # VSCode settings template
```

**Keep**:
```
examples/claude-router/                  # May be useful for AI router patterns
examples/warp-analysis/                  # Warp-Core analysis tools
examples/vscode-cline-fluxibri-setup.json # Current setup reference
```

### 6. scripts/examples/ (2 example scripts)

**Archive Candidates**:
```
scripts/examples/curl_api_examples.sh    # API testing examples
scripts/examples/hello_orchestrator.sh   # Basic orchestrator test
```

**Justification**: Basic "Hello World" style examples for learning. Production testing uses `tests/` directory.

### 7. Deprecated K3s Services

**Archive Candidates** (based on STRATEGY.md):
```
deploy/k3s/immich/           # Photo management - CrashLoopBackOff, not core
deploy/k3s/tekton/           # CI/CD pipelines - unused in current setup
deploy/k3s/flux-system/      # GitOps - not currently used
```

**Justification**: 
- **Immich**: Listed as "CrashLoopBackOff (optional service, not core)" in BASE_SERVICES_STATUS.md
- **Tekton**: CI/CD experimentation, not actively used
- **Flux**: GitOps approach not adopted (using manual kubectl apply)

### 8. Third-Party Integrations (Review)

```
third_party/bitnet/          # BitNet quantization library
models/axera/                # Axera NPU models and SDK
```

**Status**:
- **BitNet**: Experimental quantization (keep if actively researching)
- **Axera**: Production NPU models (KEEP - listed in BASE_SERVICES_STATUS.md as `qwen3-axera-1-7b`)

## Archive Strategy

### Phase 1: High-Confidence Archive (Immediate)
Move to `archive/experimental_2025_12/`:
- `cmd/experimental/` (except onnx_inference_server)
- `deploy/k3s/experimental/`
- `deploy/k3s/debug/`
- `examples/` (except claude-router, warp-analysis, vscode-cline-fluxibri-setup.json)
- `scripts/examples/`

### Phase 2: Review and Archive (After Confirmation)
Audit and conditionally archive:
- `deploy/k3s/_misc/` (check for active usage)
- `deploy/k3s/immich/` (confirm not needed)
- `deploy/k3s/tekton/` (confirm not used)
- `deploy/k3s/flux-system/` (confirm not used)
- `third_party/bitnet/` (confirm research status)

### Phase 3: Documentation Update
Update references in documentation:
- Add deprecation notices with archive location
- Update STRATEGY.md to remove archived services
- Update BASE_SERVICES_STATUS.md if services removed

## Archive Directory Structure

```
archive/experimental_2025_12/
├── README.md                           # Archive index with deprecation reasons
├── cmd/
│   └── experimental/                   # 33 experimental CLI tools
├── deploy/
│   ├── k3s/
│   │   ├── debug/                      # Debug utilities
│   │   └── experimental/               # Experimental services
│   ├── immich/                         # Photo management (if confirmed)
│   ├── tekton/                         # CI/CD (if confirmed)
│   └── flux-system/                    # GitOps (if confirmed)
├── examples/                           # Tutorial/learning examples
│   ├── example_advanced_inference.py
│   ├── example_simple_inference.py
│   └── settings/                       # VSCode settings examples
└── scripts/
    └── examples/                       # Basic script examples
```

## Risk Assessment

### Low Risk (Immediate Archive)
- `cmd/experimental/` - No production dependencies
- `scripts/examples/` - Learning material only
- `examples/*.py` - Tutorial code

### Medium Risk (Review Before Archive)
- `deploy/k3s/experimental/` - Check for any lingering references in docs
- `deploy/k3s/_misc/` - May contain active configurations

### High Risk (Keep Until Confirmed)
- `models/axera/` - Active NPU models in production
- `deploy/k3s/kubeai/` - Core inference platform
- Anything referenced in BASE_SERVICES_STATUS.md

## Validation Checklist

Before archiving each component:
- [ ] Grep codebase for references: `grep -r "component_name" --include="*.go" --include="*.sh" --include="*.yaml"`
- [ ] Check if imported by production code: `go mod why <package>`
- [ ] Verify not listed in BASE_SERVICES_STATUS.md
- [ ] Confirm not part of STRATEGY.md deployment plan
- [ ] Check if mentioned in current documentation
- [ ] Test that production services still work after removal

## Recommendations

1. **Immediate Action**: Archive Phase 1 components (high-confidence experimental code)
2. **User Confirmation Needed**: Confirm status of Immich, Tekton, Flux before archiving
3. **Documentation**: Add DEPRECATION_NOTICE.md to each archived directory
4. **Testing**: Run `kubectl get pods -A` before/after to ensure no disruption
5. **Rollback Plan**: Keep git history; easy to restore if needed

## Benefits of Archiving

1. **Reduced Complexity**: Less code to maintain and understand
2. **Clearer Intent**: Production vs. experimental separation
3. **Faster Onboarding**: New developers see only relevant code
4. **Lower Maintenance**: Fewer dependencies to update
5. **Better Focus**: Team focuses on production-critical features
6. **Disk Space**: Remove unused Docker images and builds

## Next Steps

1. **User Decision**: Confirm which components to archive
2. **Create Archive**: Move files to `archive/experimental_2025_12/`
3. **Update Docs**: Add deprecation notices and update guides
4. **Test Cluster**: Verify all production services still operational
5. **Commit**: Single commit with clear message: "Archive experimental development components"
