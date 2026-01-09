---
title: "Deployment Guides README"
summary: "Quick index of all Fluxibri deployment documentation"
updated: 2026-01-06
---

# Deployment Guides

Welcome! This directory contains everything you need to build, deploy, and operate Fluxibri applications in the K3s cluster.

## 📍 Where to Start?

### 🆕 I'm a new developer
**Start here:** [Developer Deployment Guide](Developer_Deployment_Guide.md) (30 min read)
1. Phase 1: Developer Setup (kubeconfig, tools)
2. Phase 2: Multi-Arch Builds (distributed buildkit)
3. Phase 3: Build Your App
4. Phase 4: Kubernetes Manifests (Kustomize)
5. Phase 5: Deploy to Cluster
6. Phase 6: Advanced Patterns
7. Phase 7: Troubleshooting
8. Phase 8: SOTA Compliance Checklist

### ⚡ I just want a quick command reference
**Check this:** [Developer Cheat Sheet](DEVELOPER_CHEATSHEET.txt) (5 min)

### 🏢 I'm deploying an application
**Read this:** [Application Deployment Guide](Application_Deployment_Guide.md)
- 3-layer architecture (Ingress → Service → Pods)
- SOTA security patterns
- Real examples from Fluxibri

### 🤖 I'm setting up automation
**Check this:** [GitHub Actions CI/CD](GitHub_Actions_CI_CD.md)
- Automated test → build → deploy
- Multi-arch image building
- GitHub Actions workflow

### 📊 I need an overview
**Executive summary:** [Deployment System Overview](DEPLOYMENT_SYSTEM_OVERVIEW.md)
- High-level architecture
- Workflow summary
- Production readiness

---

## 📚 Document Index

| Document | Purpose | Time |
|----------|---------|------|
| **[Developer Deployment Guide](Developer_Deployment_Guide.md)** | Complete workflow from setup to production | 30 min |
| **[Developer Cheat Sheet](DEVELOPER_CHEATSHEET.txt)** | Quick reference for common operations | 5 min |
| **[Application Deployment Guide](Application_Deployment_Guide.md)** | Deep dive into app deployment patterns | 20 min |
| **[GitHub Actions CI/CD](GitHub_Actions_CI_CD.md)** | Automated build & deployment pipeline | 15 min |
| **[Deployment System Overview](DEPLOYMENT_SYSTEM_OVERVIEW.md)** | Executive summary & architecture | 10 min |
| **[Hetzner Backup Integration](../../5_development/HETZNER_BACKUP_INTEGRATION.md)** | Backup & disaster recovery | 10 min |

---

## 🚀 Quick Start (5 Minutes)

```bash
# 1. Setup development environment
bash scripts/setup-developer-environment.sh

# 2. Build multi-arch image (automatic, 2-5 min)
docker buildx build \
  --platform linux/amd64,linux/arm64 \
  -t 192.168.1.12:5000/myapp:1.0.0 \
  --push .

# 3. Deploy to cluster (zero-downtime)
kubectl apply -k deploy/k3s/apps/myapp/overlays/production

# 4. Verify
kubectl rollout status deployment/myapp -n apps -w
curl https://myapp.fluxibri.lan/health
```

**Total: 10 minutes from code change to production**

---

## 🎯 Key Concepts

### Multi-Arch Builds (Distributed Buildkit)

```
Your Dev Machine → K3s Cluster (7 nodes) → Private Registry
                   ├─ buildkit-amd64 (native)
                   └─ buildkit-arm64 (native)
                   → Result: 2-5 min (vs 30+ with emulation)
```

**Why distributed builds?**
- ✅ 10x faster (native compilation, no emulation)
- ✅ Parallel compilation on all 7 nodes
- ✅ Automatic manifest generation
- ✅ SOTA standard for multi-arch support

### Kustomize Deployments (GitOps)

```yaml
deploy/k3s/apps/myapp/
├── base/              # Common configuration
│   ├── deployment.yaml
│   ├── service.yaml
│   └── kustomization.yaml (specify image version here only!)
└── overlays/
    ├── dev/           # 1 replica, no limits
    ├── staging/       # 2 replicas, partial limits
    └── production/    # 5 replicas, strict limits, HA
```

**Why Kustomize?**
- ✅ DRY (Don't Repeat Yourself)
- ✅ No template language (pure YAML)
- ✅ Base + overlays pattern
- ✅ Native Kubernetes (no CRDs needed)

### Zero-Downtime Deployments

```yaml
spec:
  strategy:
    type: RollingUpdate
    rollingUpdate:
      maxSurge: 1           # New version starts while old still running
      maxUnavailable: 0     # Old version only stops when new is ready
```

**Result:** No downtime, no traffic loss, instant rollback if needed

---

## ✅ SOTA Standards (State of the Art 2026)

### Security
- ✅ Non-root user (UID 1000)
- ✅ Read-only root filesystem
- ✅ Network policies (zero-trust)
- ✅ RBAC least-privilege
- ✅ Pod security standards (restricted)

### Reliability
- ✅ Health checks (startup, liveness, readiness)
- ✅ Resource limits (prevent noisy neighbor)
- ✅ Multiple replicas (HA)
- ✅ Zero-downtime deployments
- ✅ Pod disruption budgets

### Operations
- ✅ Everything in Git (infrastructure as code)
- ✅ Kustomize (DRY manifests)
- ✅ Multi-arch support (ARM64 + AMD64)
- ✅ Automated backups
- ✅ Disaster recovery tested

### Observability
- ✅ Prometheus metrics on `/metrics`
- ✅ Logs to stdout (captured automatically)
- ✅ Distributed tracing support
- ✅ Health indicator endpoints

---

## 🛠️ Deployment Scripts

### `scripts/setup-developer-environment.sh`
**One-command setup for new developers**

```bash
bash scripts/setup-developer-environment.sh

# Automatically:
# 1. Checks prerequisites (Docker, kubectl, Git)
# 2. Configures kubeconfig
# 3. Sets up Docker buildx for multi-arch builds
# 4. Configures Git
# 5. Creates quick reference card
# 6. Verifies cluster health
```

**Time:** 5 minutes  
**Output:** `~/.fluxibri-dev-notes.md` (quick reference)

### `scripts/ops/setup-hetzner-backup.sh`
**Automated Hetzner Cloud backup setup**

```bash
bash scripts/ops/setup-hetzner-backup.sh

# Automatically:
# 1. Checks hcloud CLI
# 2. Creates 40Gi volume in Hetzner
# 3. Mounts volume to backup server
# 4. Creates backup CronJob
# 5. Tests backup procedure
```

**Time:** 10 minutes  
**Cost:** €5-7/month  
**Retention:** 10 days

---

## 📊 Cluster Information

| Property | Value |
|----------|-------|
| **Kubernetes Version** | v1.34.3+k3s1 |
| **Nodes** | 7 (ARM64 + AMD64 + GPU) |
| **Container Runtime** | containerd 2.1.5 |
| **Container Registry** | 192.168.1.12:5000 (private) |
| **Ingress Controller** | Traefik |
| **Networking** | Netbird mesh + Traefik ingress |
| **Monitoring** | Prometheus + Grafana |
| **Build System** | Docker buildkit (distributed) |

---

## 🆘 Common Issues

### Build fails
**Solution:** Check buildkit pods
```bash
kubectl get pods -n kube-system -l app=buildkit
kubectl logs -f deployment/buildkit-amd64 -n kube-system
```

### Deployment fails
**Solution:** Check pod events
```bash
kubectl describe pod <pod-name> -n apps
kubectl logs <pod-name> -n apps
```

### Image not found
**Solution:** Verify registry
```bash
curl http://192.168.1.12:5000/v2/_catalog | jq
docker buildx du
```

### Rollout stuck
**Solution:** Force restart
```bash
kubectl rollout restart deployment/myapp -n apps
kubectl rollout status deployment/myapp -n apps -w
```

**For detailed troubleshooting, see:** [Developer Deployment Guide - Phase 7](Developer_Deployment_Guide.md#phase-7-troubleshooting)

---

## 📞 Getting Help

### Documentation
- **Main Index:** [docs/index.md](../index.md)
- **Developer Guide:** [Developer Deployment Guide](Developer_Deployment_Guide.md)
- **App Guide:** [Application Deployment Guide](Application_Deployment_Guide.md)
- **Cheat Sheet:** [Developer Cheat Sheet](DEVELOPER_CHEATSHEET.txt)

### Quick Reference
- Run: `cat ~/.fluxibri-dev-notes.md`
- Contains: Cluster info, useful commands, emergency procedures

### Support
- **Contact:** codeai@fluxibri.lan
- **Issues:** GitHub Issues with `[deployment]` tag

---

## 📝 Next Steps

1. **New developers:** Follow [Developer Deployment Guide](Developer_Deployment_Guide.md)
2. **Teams:** Setup [GitHub Actions CI/CD](GitHub_Actions_CI_CD.md)
3. **Operations:** Setup [Hetzner Backups](../../5_development/HETZNER_BACKUP_INTEGRATION.md)
4. **Reference:** Bookmark [Developer Cheat Sheet](DEVELOPER_CHEATSHEET.txt)

---

**Last Updated:** 2026-01-06  
**Status:** Production-ready ✅  
**Standards:** SOTA 2026 (K3s 1.34+, Kustomize, buildkit, GitOps)
