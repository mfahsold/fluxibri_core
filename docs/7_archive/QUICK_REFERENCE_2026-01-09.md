---
title: "Fluxibri Quick Reference Card (DRY/KISS/SOTA)"
summary: "One-page reference for all common operations"
updated: 2026-01-06
---

# Fluxibri Quick Reference Card

**Configuration:** `deploy/k3s/config-global.yaml` (SINGLE SOURCE OF TRUTH)  
**Makefile:** `deploy/k3s/Makefile` (ALL OPERATIONS)  
**Documentation:** `AGENTS_V2.md` (CANONICAL GUIDE)

---

## 🚀 Deployment (One-Liners)

```bash
cd deploy/k3s

# Quick deploy (core + inference)
make quick-deploy

# Full production deploy
make deploy

# Deploy specific components
make deploy-core      # Monitoring, networking, storage
make deploy-apps      # Open WebUI, n8n
make deploy-exo       # Inference (DaemonSet)
make deploy-kepler    # Energy monitoring
make deploy-zrok      # Public ingress

# Bootstrap new cluster
make bootstrap        # Labels + GPU + DNS
```

---

## 🔍 Status & Health

```bash
# Full status
make status

# Health check
make health

# Metrics
make metrics

# Quick health
make quick-health     # Health + registry check
```

---

## 📦 Registry

```bash
# Status
make registry-status

# List images
curl 192.168.1.12:5000/v2/_catalog | jq

# Cleanup
make registry-cleanup

# Backup
kubectl exec -n registry deployment/registry -- \
  tar czf - /var/lib/registry > registry-backup-$(date +%Y%m%d).tar.gz
```

---

## 🏗️ Building Images (Multi-Arch)

```bash
# One-time setup
bash scripts/setup-distributed-buildkit.sh

# Build example (exo)
bash scripts/build-example-multiarch.sh

# Manual build
docker buildx build \
  --platform linux/amd64,linux/arm64 \
  -t 192.168.1.12:5000/myapp:latest \
  --push \
  .
```

---

## 🐳 Kubernetes Operations

```bash
# Nodes
kubectl get nodes -o wide

# Pods
kubectl get pods -A
kubectl get pods -l app=exo -o wide

# Logs
kubectl logs -f <pod-name>
kubectl logs -l app=exo --tail=50

# Restart
kubectl rollout restart deployment/<name>
kubectl rollout restart daemonset/exo

# Scale
kubectl scale deployment <name> --replicas=3

# Status
kubectl rollout status deployment/<name>
```

---

## 🔧 Maintenance

```bash
# Cleanup failed resources
make clean-failed

# Restart Exo
make restart-exo

# View logs
make logs-exo
make logs-prometheus
make logs-kepler
```

---

## 🧪 Validation & Testing

```bash
# Validate YAML
make validate

# Dry-run
make diff

# Pre-commit checks
make precommit

# Test API
curl http://192.168.1.12:8000/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model": "llama-3.2-3b", "messages": [{"role": "user", "content": "test"}]}'
```

---

## 📊 Monitoring

```bash
# Top resources
kubectl top nodes
kubectl top pods -A --sort-by=memory | head -20

# Prometheus
kubectl port-forward -n kube-system svc/prometheus 9090:9090

# Grafana
kubectl port-forward -n kube-system svc/grafana 3000:3000

# Kepler
kubectl get pods -n kepler
```

---

## 🗂️ Key Files (DRY)

| File | Purpose |
|------|---------|
| `deploy/k3s/config-global.yaml` | Master config (all settings) |
| `deploy/k3s/Makefile` | All operations |
| `AGENTS_V2.md` | Agent guidelines |
| `.github/copilot-instructions.md` | AI assistant rules |
| `CHANGELOG.md` | Change history |

---

## 🏷️ Configuration Hierarchy

```
1. Environment variables (highest)
2. .env.local (local overrides, gitignored)
3. config.toml (service-specific)
4. deploy/k3s/config-global.yaml (cluster-wide)
5. .env (defaults, tracked)
```

---

## 🔒 Security

```bash
# GDPR audit
bash scripts/ops/audit_gdpr.sh

# Network policies
kubectl get networkpolicies -A

# Pod security
kubectl get ns -o yaml | grep pod-security
```

---

## 📚 Documentation

```
docs/
├── 1_tutorials/       # Learning
├── 2_how-to/          # Tasks
├── 3_reference/       # Commands
├── 4_explanation/     # Concepts
├── 5_development/     # Dev guides
└── 7_archive/         # History
```

---

## 🚨 Emergency

```bash
# Cluster unresponsive
kubectl get nodes
ssh codeai@192.168.1.12 "sudo systemctl status k3s"

# Pod crash loop
kubectl logs -f <pod-name>
kubectl describe pod <pod-name>
kubectl delete pod <pod-name>

# Registry down
kubectl rollout restart deployment/registry -n registry
curl http://192.168.1.12:5000/v2/_catalog
```

---

## 📞 Quick Commands

```bash
# Help
make help

# Info
make info

# Docs
make docs

# All status
make status
```

---

## 🎯 Cluster Endpoints

| Service | URL |
|---------|-----|
| **Registry** | http://192.168.1.12:5000 |
| **Exo API** | http://192.168.1.12:8000 |
| **Prometheus** | http://192.168.1.12:9090 |
| **Grafana** | http://192.168.1.12:3000 |
| **API Server** | https://192.168.1.12:6443 |

---

## 📝 Cheat Codes

```bash
# View all resources
kubectl api-resources

# Watch pods
watch kubectl get pods -A

# Get YAML
kubectl get deployment exo -o yaml

# Edit live
kubectl edit deployment exo

# Force delete
kubectl delete pod <name> --force --grace-period=0

# Debug pod
kubectl run debug --rm -it --image=alpine -- sh
```

---

**Printed:** 2026-01-06  
**Version:** DRY/KISS/SOTA Edition  
**Keep with:** `AGENTS_V2.md`, `config-global.yaml`, `Makefile`
