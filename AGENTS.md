---
title: "Repo Agent Guidelines"
summary: Canonical rules for automated contributors (tests, docs, changelog, configuration)
updated: 2025-12-16
---

# Repo Agent Guidelines

This document is the **single source of truth** for AI/LLM agents contributing to Fluxibri.

## Core Rules

### Before Every Change
1. Run `make precommit` before committing
2. Run `scripts/ops/audit_gdpr.sh` to verify compliance
3. Update `CHANGELOG.md` under `[Unreleased]`
4. Update relevant documentation

### Tests
- Code changes: `make test` (or `make test-quick` for docs-only)
- Static checks: `make static`

### Documentation
- Every Markdown file needs front matter: `title`, `summary`, `updated` (YYYY-MM-DD)
- Follow Diátaxis: Tutorials → How-to → Reference → Explanation

## Development Workflows

### K3s Cluster Deployment (Primary)

Fluxibri runs as a K3s cluster providing LLM APIs and backend services. Users interact via **Open WebUI** or direct API calls.

**Building with Tekton (CI/CD):**
```bash
# Start build
kubectl create -f deploy/k3s/tekton/taskruns/<service>-taskrun.yaml

# Monitor
kubectl get taskrun -n tekton-builds -w

# Deploy (GPU services need scale 0→1 due to single GPU)
kubectl scale deployment <name> -n <namespace> --replicas=0
sleep 5
kubectl scale deployment <name> -n <namespace> --replicas=1
```

**Manual build and deploy:**
```bash
# Build and push to registry
docker build -t 192.168.1.12:5000/<service>:latest .
docker push 192.168.1.12:5000/<service>:latest

# Deploy
kubectl rollout restart deployment/<name> -n <namespace>
```

### Testing APIs

```bash
# KubeAI OpenAI-compatible API
curl -X POST https://kubeai.fluxibri.de/openai/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model": "llama-3.2-3b", "messages": [{"role": "user", "content": "Hello"}]}'

# Check available models
curl https://kubeai.fluxibri.de/openai/v1/models
```

### User Interfaces
- **Open WebUI**: https://chat.fluxibri.de (primary user interface)
- **n8n Automation**: https://n8n.fluxibri.de (workflow automation)

## Configuration

### Environment Files
- `.env` - Production defaults (tracked in git)
- `.env.local` - Local overrides (gitignored)
- `.env.example` - Template for new developers

### Viper Access Pattern
```go
// CORRECT
value := viper.GetString("MY_VAR")

// WRONG - never use os.Getenv for app config
value := os.Getenv("MY_VAR")
```

## Architecture Overview

### Cluster Infrastructure
- **Registry**: 192.168.1.12:5000 (HTTP)
- **K3s Control Plane**: 192.168.1.12
- **GPU Node**: 192.168.1.16 (AMD RX 7900 XTX)
- **Tekton**: `tekton-builds` namespace

### Backend Selection
- **Exo**: Distributed inference engine (primary, replaces KubeAI/Ollama)
- **LanceDB**: Embedded vector store (replaces Warp-Core)
- **Kepler**: eBPF-based energy monitoring (replaces Honey Badger)

### Networking
- **Netbird**: Private mesh network (replaces Tailscale/Headscale)
- **zrok**: Public ingress for secure sharing

## Key Directories

| Directory            | Purpose                  |
| -------------------- | ------------------------ |
| `cmd/`               | Service binaries         |
| `pkg/`               | Core libraries           |
| `deploy/k3s/`        | Kubernetes manifests     |
| `deploy/k3s/exo/`    | Exo inference stack      |
| `deploy/k3s/zrok/`   | Public ingress stack     |
| `docs/`              | Documentation (Diátaxis) |

## Submodules

- **kubeai/** - Legacy/Reference (being replaced by Exo)

## Code Quality

- Error wrapping: `fmt.Errorf("context: %w", err)`
- Max 5 methods per interface
- 80%+ test coverage target
- Table-driven tests with `t.Parallel()`

## Quick Reference

### Useful Commands

```bash
# Deploy Stack Components
make deploy-core      # Monitoring, Networking, Storage
make deploy-exo       # Inference Stack
make deploy-kepler    # Energy Monitoring
make deploy-zrok      # Public Ingress
make deploy-apps-core # Open WebUI, n8n

# Check cluster
kubectl get nodes
kubectl get pods -A

# Registry contents (TLS enabled)
curl -k https://registry.fluxibri.lan/v2/_catalog | jq
```

### Common Issues

| Problem                         | Solution                                          |
| ------------------------------- | ------------------------------------------------- |
| Build fails with registry error | Check `192.168.1.12:5000` is accessible           |
| GPU pod stuck                   | Scale to 0, then to 1 (single GPU constraint)     |
| Container uses old image        | Use `kubectl rollout restart` not `kubectl scale` |
| TLS errors                      | Check certs in `certs/` directory                 |
| DNS not working on node         | Run `make dns-resilience` in `deploy/k3s/`        |
| CoreDNS ImagePullBackOff        | Delete coredns-external svc, redeploy CoreDNS pod |

## Detailed References

For detailed troubleshooting and configuration:

- Configuration: `docs/technical/guides/Config_Pattern_Comparison.md`
- TLS Setup: `docs/how-to/deploy/TLS_Setup.md`
- KubeAI: `docs/how-to/deploy/KubeAI_Quick_Reference.md`
- Tekton CI/CD: `docs/how-to/deploy/Tekton_CI_CD.md`
- DNS Resilience: `deploy/k3s/core/networking/dns-resilience/README.md`

## Documentation Management

### Document Lifecycle

Documents follow a lifecycle: **Active → Outdated → Archived**

**Active**: Current, maintained documentation in `docs/`
**Outdated**: Documents with stale info get `⚠️ OUTDATED` in title
**Archived**: Moved to `archive/docs/` with date suffix

### When to Archive

Archive documents when:

1. Content is >6 months old AND superseded by newer docs
2. References deprecated infrastructure (e.g., old IPs, removed services)
3. Describes workflows that no longer exist

### How to Archive

```bash
# Move to archive with date
mv docs/how-to/old-guide.md archive/docs/old-guide_2025-12-16.md

# Update any links pointing to it
grep -r "old-guide.md" docs/ --files-with-matches | xargs sed -i 's|old-guide.md|../archive/docs/old-guide_2025-12-16.md|g'
```

### Root-Level Markdown Files

Files like `CLUSTER_*.md`, `*_STATUS.md` in repo root are **ephemeral session notes**.

- Keep only the most recent 2-3 status files
- Archive older ones: `mv CLUSTER_STATUS_2025_11_*.md archive/`
- The canonical cluster state is `deploy/k3s/CLUSTER_STATE.md`

### Documentation Update Checklist

When making infrastructure changes:

1. [ ] Update `deploy/k3s/CLUSTER_STATE.md` with new state
2. [ ] Update `AGENTS.md` if workflows changed
3. [ ] Update `.github/copilot-instructions.md` if architecture changed
4. [ ] Archive superseded docs

## Codebase Maintenance

### Deprecated Code

Move deprecated code to `scripts/archive/` with date:

```bash
mkdir -p scripts/archive/deprecated_$(date +%Y_%m_%d)
mv old_script.sh scripts/archive/deprecated_$(date +%Y_%m_%d)/
```

### IaC Structure

Kubernetes manifests follow this structure:

```text
deploy/k3s/
├── core/           # Essential cluster services
│   ├── networking/ # DNS, ingress, network policies
│   ├── monitoring/ # Prometheus, Grafana
│   ├── storage/    # PVs, StorageClasses
│   └── system/     # Node labels, device plugins
├── apps/           # User-facing applications
├── kubeai/         # AI inference platform
└── tekton/         # CI/CD pipelines
```

### Bootstrap New Cluster

```bash
cd deploy/k3s
make bootstrap      # Labels + GPU + DNS resilience
make deploy-core    # Core infrastructure
make deploy-apps    # Applications
make deploy-kubeai  # AI inference
make health         # Verify everything
```
