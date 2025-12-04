---
title: "Repo Agent Guidelines"
summary: Canonical rules for automated contributors (tests, docs, changelog, configuration)
updated: 2025-12-04
---

# Repo Agent Guidelines

This document is the **single source of truth** for AI/LLM agents contributing to Fluxibri.

## Core Rules

### Before Every Change
1. Run `make precommit` before committing
2. Update `CHANGELOG.md` under `[Unreleased]`
3. Update relevant documentation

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
- **Default**: Ollama HTTP backend
- **KubeAI**: Kubernetes-native inference (production)
- **Petals**: Distributed P2P inference (experimental)

## Key Directories

| Directory            | Purpose                  |
| -------------------- | ------------------------ |
| `cmd/`               | Service binaries         |
| `pkg/`               | Core libraries           |
| `deploy/compose/`    | Docker Compose stack     |
| `deploy/k3s/`        | Kubernetes manifests     |
| `deploy/k3s/tekton/` | CI/CD pipelines          |
| `docs/`              | Documentation (Diátaxis) |

## Code Quality

- Error wrapping: `fmt.Errorf("context: %w", err)`
- Max 5 methods per interface
- 80%+ test coverage target
- Table-driven tests with `t.Parallel()`

## Quick Reference

### Useful Commands
```bash
# Check cluster
kubectl get nodes
kubectl get pods -A

# Registry contents
curl -s http://192.168.1.12:5000/v2/_catalog | jq

# Service logs
kubectl logs -n <namespace> deployment/<name> -f

# Build status
kubectl get taskrun -n tekton-builds
```

### Common Issues

| Problem                         | Solution                                          |
| ------------------------------- | ------------------------------------------------- |
| Build fails with registry error | Check `192.168.1.12:5000` is accessible           |
| GPU pod stuck                   | Scale to 0, then to 1 (single GPU constraint)     |
| Container uses old image        | Use `kubectl rollout restart` not `kubectl scale` |
| TLS errors                      | Check certs in `certs/` directory                 |

## Detailed References

For detailed troubleshooting and configuration:
- Configuration: `docs/technical/guides/Config_Pattern_Comparison.md`
- TLS Setup: `docs/how-to/deploy/TLS_Setup.md`
- KubeAI: `docs/how-to/deploy/KubeAI_Quick_Reference.md`
- Tekton CI/CD: `docs/how-to/deploy/Tekton_CI_CD.md`
